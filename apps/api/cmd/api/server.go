package main

import (
	"bytes"
	"context"
	"fmt"
	"net/netip"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/getsentry/sentry-go"
	sentryfiber "github.com/gofiber/contrib/v3/sentry"
	"github.com/valyala/fasthttp"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"github.com/gofiber/fiber/v3/middleware/static"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/config"
	"montara-mail-agent/api/internal/handlers"
	"montara-mail-agent/api/internal/ipblock"
	"montara-mail-agent/api/internal/lib"
	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/mailagent"
	"montara-mail-agent/api/internal/mailsync"
	"montara-mail-agent/api/internal/middlewares"
)

// serve runs the HTTP server until SIGINT/SIGTERM, then drains in-flight
// requests before returning.
func serve(app *app.Application) error {
	server, err := newServer(app)
	if err != nil {
		return err
	}
	// A no-op unless newServer initialised Sentry.
	defer sentry.Flush(5 * time.Second)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Warm the plan catalog before the first request; the daily billing
	// sweep refreshes it. A failure stops the boot: an empty catalog enforces
	// no limit, so a passing database error would lift every quota until the
	// next sweep. The boot seeds the rows, and checkQuota refuses a tier missing
	// from the catalog. The Community Edition never loads it, so no plan limit
	// applies there.
	if !config.Community() {
		loadCtx, cancelLoad := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelLoad()
		if err := app.ReloadPlans(loadCtx); err != nil {
			return fmt.Errorf("load plan catalog: %w", err)
		}
		go sweepBilling(ctx, app)
	}

	if every := app.Config.App.MailSyncInterval; every > 0 {
		go mailsync.New(app).Run(ctx, every)
	}
	if every := app.Config.App.AgentAutoDraftInterval; every > 0 {
		go mailagent.AutoDraftLoop(ctx, app, every, app.Config.App.AgentAutoDraftDailyCap)
	}
	go sweepActivityLogs(ctx, app)
	go sweepMailPrune(ctx, app)
	go sweepTokenUsage(ctx, app)
	go app.IPBlocks.Run(ctx)

	app.Logger.Info("starting server", "port", app.Config.App.Port, "env", app.Config.App.Env, "auth", authBasePath)
	return server.Listen(fmt.Sprintf(":%d", app.Config.App.Port), fiber.ListenConfig{
		GracefulContext: ctx,
		BeforeServeFunc: func(server *fiber.App) error {
			// The agent's SSE answer streams for as long as its tools run,
			// which outlives the fixed write timeout, so that one path's
			// write deadline follows the stream's own limit instead.
			server.Server().HeaderReceived = func(header *fasthttp.RequestHeader) fasthttp.RequestConfig {
				if bytes.HasPrefix(header.RequestURI(), []byte(handlers.AgentChatPath)) {
					return fasthttp.RequestConfig{WriteTimeout: handlers.AgentChatStreamLimit + 30*time.Second}
				}
				return fasthttp.RequestConfig{}
			}
			return nil
		},
	})
}

// sweepTokenUsage runs the token sweep once at boot and then once a day, until
// ctx is canceled.
func sweepTokenUsage(ctx context.Context, app *app.Application) {
	sweep := func() {
		sweepCtx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		sweepTokenUsageOnce(sweepCtx, app)
	}

	sweep()
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sweep()
		}
	}
}

// sweepTokenUsageOnce expires top-ups that never got paid, and with a retention
// configured folds old weeks' overflow into pay-as-you-go balances while
// deleting those usage rows, so a user's effective balance never moves when the
// meter is trimmed.
func sweepTokenUsageOnce(ctx context.Context, app *app.Application) {
	expired, err := app.Repositories.TokenTopup.ExpireStaleTopups(ctx)
	if err != nil {
		app.Logger.Warn("top-up expiry sweep failed", "error", err)
	} else if expired > 0 {
		app.Logger.Info("top-up expiry sweep", "expired", expired)
	}

	retention := app.Config.App.TokenUsageRetention
	if retention <= 0 {
		return
	}
	free := app.WeeklyTokenLimit(constant.PlanFree)
	pro := app.WeeklyTokenLimit(constant.PlanPro)
	enterprise := app.WeeklyTokenLimit(constant.PlanEnterprise)
	deleted, err := app.Repositories.TokenBalance.FoldAndDeleteOldUsage(ctx, time.Now().Add(-retention),
		free, pro, enterprise)
	if err != nil {
		app.Logger.Warn("token usage retention sweep failed", "error", err)
		return
	}
	if deleted > 0 {
		app.Logger.Info("token usage retention sweep", "deleted", deleted, "retention", retention)
	}
}

// sweepActivityLogs deletes activity log entries older than the configured
// retention, once at boot and then once a day; the entries carry IPs and
// mail subjects, so they are not kept forever by default. Retention 0 (or a
// negative value) keeps the log forever and makes this a no-op.
func sweepActivityLogs(ctx context.Context, app *app.Application) {
	retention := app.Config.App.ActivityLogRetention
	if retention <= 0 {
		return
	}

	sweep := func() {
		sweepCtx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		deleted, err := app.Repositories.ActivityLog.DeleteOlderThan(sweepCtx, time.Now().Add(-retention))
		if err != nil {
			app.Logger.Warn("activity log retention sweep failed", "error", err)
			return
		}
		if deleted > 0 {
			app.Logger.Info("activity log retention sweep", "deleted", deleted, "retention", retention)
		}
	}

	sweep()
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sweep()
		}
	}
}

// sweepMailPrune drops the synced mail past its mailbox's prune_days, once at
// boot and then once a day. Nothing is pruned until an owner turns it on.
func sweepMailPrune(ctx context.Context, app *app.Application) {
	pruneMail(ctx, app)
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pruneMail(ctx, app)
		}
	}
}

// pruneMail prunes every account, each on its own, so one that fails does not
// undo or stop the others.
func pruneMail(ctx context.Context, app *app.Application) {
	accounts, err := app.Repositories.EmailAccount.All(ctx)
	if err != nil {
		app.Logger.Warn("mail prune sweep failed", "error", err)
		return
	}
	var total int64
	for _, account := range accounts {
		if ctx.Err() != nil {
			return // shutting down
		}
		pruneCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		deleted, err := app.Repositories.Mail.Prune(pruneCtx, account.ID)
		cancel()
		if err != nil {
			app.Logger.Warn("mail prune failed", "account", account.ID, "error", err)
			continue
		}
		total += deleted
	}
	if total > 0 {
		app.Logger.Info("mail prune sweep", "deleted", total)
	}
}

// sweepBilling renews due subscriptions, expires stale pending checkouts
// and wallet top-ups, and refreshes the plan catalog. It runs once at boot
// and then once a day, until ctx is canceled — the renewal policy is
// charge-at-expiry: a subscription whose balance cannot cover the next
// period expires (and downgrades to free) the day its period ends.
func sweepBilling(ctx context.Context, app *app.Application) {
	sweep := func() {
		sweepCtx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		sweepBillingOnce(sweepCtx, app)
	}

	sweep()
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sweep()
		}
	}
}

// sweepBillingOnce carries one pass: catalog refresh, renewals/expiries, and
// the stale-pending sweeps for unpaid checkouts and wallet top-ups.
func sweepBillingOnce(ctx context.Context, app *app.Application) {
	if err := app.ReloadPlans(ctx); err != nil {
		app.Logger.Warn("plan catalog reload failed", "error", err)
	}
	renewed, expired, err := app.Repositories.Subscription.RenewDue(ctx)
	if err != nil {
		app.Logger.Warn("subscription renewal sweep failed", "error", err)
	} else if renewed > 0 || expired > 0 {
		app.Logger.Info("subscription renewal sweep", "renewed", renewed, "expired", expired)
	}
	staleSubs, err := app.Repositories.Subscription.ExpireStalePending(ctx)
	if err != nil {
		app.Logger.Warn("subscription stale-pending sweep failed", "error", err)
	} else if staleSubs > 0 {
		app.Logger.Info("subscription stale-pending sweep", "expired", staleSubs)
	}
	staleTopups, err := app.Repositories.Wallet.ExpireStaleTopups(ctx)
	if err != nil {
		app.Logger.Warn("wallet top-up expiry sweep failed", "error", err)
	} else if staleTopups > 0 {
		app.Logger.Info("wallet top-up expiry sweep", "expired", staleTopups)
	}
}

// newServer builds the Fiber app with its middleware and routes.
func newServer(app *app.Application) (*fiber.App, error) {
	proxies := splitCSV(app.Config.App.TrustedProxies)

	server := fiber.New(fiber.Config{
		AppName:          app.Config.App.Name,
		ErrorHandler:     middlewares.ErrorHandler(app.Logger),
		TrustProxy:       len(proxies) > 0,
		TrustProxyConfig: fiber.TrustProxyConfig{Proxies: proxies},
		ProxyHeader:      fiber.HeaderXForwardedFor,
		// Without it c.IP() is the raw header, which a client prefixes with
		// whatever it likes, so every request gets a fresh rate-limit key.
		EnableIPValidation: true,
		// Bound how long a slow client can hold a connection.
		// Room for a mail's attachments (dtos.MaxAttachmentBytes) and the
		// multipart framing around them; Fiber's default is 4 MB.
		BodyLimit:    20 << 20,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	})

	// Middleware
	server.Use(recover.New())
	server.Use(logger.New())
	server.Use(helmet.New(helmet.Config{
		// The default require-corp blocks cross-origin images, fonts and
		// scripts an SPA loads from a CDN; the API's JSON is unaffected.
		CrossOriginEmbedderPolicy: "unsafe-none",
		// HSTS is ignored by browsers over plain http, so sending it in
		// development is harmless; behind TLS it closes the downgrade door.
		HSTSMaxAge: 31536000,
		// The API serves the SPA (and its user-chosen API server), so the
		// page's own origin plus https covers everything it talks to. The
		// inline script is next-themes' bootstrap; the inline styles are
		// Tailwind's and the component library's. Email HTML renders in a
		// sandboxed srcdoc frame, which inherits this policy, so img-src
		// keeps http: (old newsletters) and font-src keeps https: (remote
		// fonts in email templates); scripts stay blocked in that frame by
		// its sandbox attribute, not by CSP.
		ContentSecurityPolicy: "default-src 'self'; " +
			"script-src 'self' 'unsafe-inline'; " +
			"style-src 'self' 'unsafe-inline'; " +
			"img-src 'self' data: https: http:; " +
			"font-src 'self' data: https:; " +
			"connect-src 'self' https: http://localhost:* http://127.0.0.1:*; " +
			"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'",
	}))
	server.Use(requestid.New())

	// Blocked addresses are refused before anything else runs. The rate
	// limiter's exempt addresses are never blocked: they are the way back in
	// for a super user who blocked their own range.
	app.IPBlocks = ipblock.New(&app.Repositories.IPBlock, app.Logger, clientExempt(app), isSignInPath, autoBlockable(app))
	loadCtx, cancelLoad := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelLoad()
	if err := app.IPBlocks.Reload(loadCtx); err != nil {
		return nil, fmt.Errorf("load ip blocks: %w", err)
	}
	server.Use(app.IPBlocks.Middleware)
	// The agent's SSE route must not pass through the compressor: it buffers
	// the body, which would hold every event back until the stream ends.
	server.Use(compress.New(compress.Config{
		Next: func(c fiber.Ctx) bool { return strings.HasPrefix(c.Path(), handlers.AgentChatPath) },
	}))

	// Sentry reports panics, and only when a DSN is configured.
	if dsn := app.Config.Sentry.Dsn; dsn != "" {
		if err := sentry.Init(sentry.ClientOptions{Dsn: dsn, Environment: app.Config.App.Env}); err != nil {
			return nil, fmt.Errorf("init sentry: %w", err)
		}

		server.Use(sentryfiber.New(sentryfiber.Config{
			Repanic:         true,
			WaitForDelivery: true,
			Timeout:         5 * time.Second,
		}))
	}

	origins := splitCSV(app.Config.App.CORSAllowedOrigins)

	// CSRF: the session cookie is SameSite=Lax, which a sibling subdomain can
	// get around. This covers Authula's routes too, as they are mounted here.
	server.Use(middlewares.CrossOrigin(origins))

	// Authula answers CORS for its own routes from the same origin list, so
	// the Fiber middleware skips them to avoid duplicate headers.
	if len(origins) > 0 {
		server.Use(cors.New(cors.Config{
			Next:             func(c fiber.Ctx) bool { return strings.HasPrefix(c.Path(), authBasePath) },
			AllowOrigins:     origins,
			AllowCredentials: true,
			// Without this a browser client cannot read the marker that says a
			// write was replayed instead of applied (see middlewares.Idempotency).
			ExposeHeaders: []string{middlewares.HeaderIdempotentReplayed},
		}))
	}

	server.Use(static.New("./public"))

	routes(server, app)

	return server, nil
}

// clientExempt is the rule the rate limiters and the IP guard share: the
// addresses in RATE_LIMIT_EXEMPT_IPS, and loopback in development, are never
// counted, limited or blocked.
func clientExempt(app *app.Application) func(ip string) bool {
	exemptIPs := splitCSV(app.Config.App.RateLimitExemptIPs)
	exemptLoopback := app.Config.App.Env == config.EnvDevelopment
	return func(ip string) bool {
		return slices.Contains(exemptIPs, ip) || (exemptLoopback && ip == "127.0.0.1")
	}
}

// autoBlockable keeps automatic blocks to public client addresses: a private
// address or a trusted proxy is what every client looks like when the proxy
// setting is wrong, and blocking it would shut everyone out. Manual blocks
// are unaffected.
func autoBlockable(app *app.Application) func(netip.Addr) bool {
	var proxies []netip.Prefix
	for _, p := range splitCSV(app.Config.App.TrustedProxies) {
		if prefix, err := ipblock.ParseNetwork(p); err == nil {
			proxies = append(proxies, prefix)
		}
	}
	return func(addr netip.Addr) bool {
		return lib.PublicAddr(addr) && !slices.ContainsFunc(proxies, func(p netip.Prefix) bool { return p.Contains(addr) })
	}
}
