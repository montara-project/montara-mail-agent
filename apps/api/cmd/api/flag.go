package main

import (
	"flag"
	"fmt"
	"log"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	authulaenv "github.com/Authula/authula/env"

	"montara-mail-agent/api/internal/config"
	"montara-mail-agent/api/internal/seeders"
)

// Every flag defaults to its environment variable, so `make run` (which exports
// .env) and the container (which sets ENV) need no argument list; an explicit
// flag still wins over the environment.

func envString(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

// envParse reads key with parse. Unset or empty means fallback; a value parse
// rejects stops the process.
func envParse[T any](key string, fallback T, parse func(string) (T, error)) T {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	out, err := parse(v)
	if err != nil {
		log.Fatalf("env %s: %q is invalid: %v", key, v, err)
	}
	return out
}

// minSecretLen is the shortest APP_SECRET accepted, 256 bits for HS256.
const minSecretLen = 32

func parseFlag(cfg *config.Config) {
	// App
	flag.StringVar(&cfg.App.Env, "env", envString("ENV", config.EnvProduction), "Environment: development, staging or production")
	flag.BoolVar(&cfg.App.Debug, "debug", envParse("DEBUG", false, strconv.ParseBool), "Debug mode (also enabled by DEBUG=true)")
	flag.IntVar(&cfg.App.Port, "port", envParse("PORT", 8080, strconv.Atoi), "Port")
	flag.StringVar(&cfg.App.Name, "app-name", envString("APP_NAME", "montara-mail-agent"), "App Name")
	flag.StringVar(&cfg.App.Secret, "app-secret", envString("APP_SECRET", ""), "App Secret")

	// CORS
	flag.StringVar(&cfg.App.CORSAllowedOrigins, "cors-allowed-origins", envString("CORS_ALLOWED_ORIGINS", ""), "Comma-separated browser origins allowed by CORS (empty disables CORS)")

	// Rate Limit
	flag.StringVar(&cfg.App.RateLimitExemptIPs, "rate-limit-exempt-ips", envString("RATE_LIMIT_EXEMPT_IPS", ""), "Comma-separated client IPs exempt from the rate limiter")

	// Trusted Proxies
	flag.StringVar(&cfg.App.TrustedProxies, "trusted-proxies", envString("TRUSTED_PROXIES", ""), "Comma-separated IPs/CIDRs trusted to supply X-Forwarded-For (e.g. the reverse proxy's address)")

	// Mail
	flag.DurationVar(&cfg.App.MailSyncInterval, "mail-sync-interval", envParse("MAIL_SYNC_INTERVAL", 5*time.Minute, time.ParseDuration), "How often connected mailboxes are synced (0 disables the background sync)")
	flag.BoolVar(&cfg.App.AllowPrivateHosts, "allow-private-hosts", envParse("ALLOW_PRIVATE_HOSTS", false, strconv.ParseBool), "Let IMAP servers and LLM base URLs resolve to loopback or private addresses")

	// CV upload
	flag.StringVar(&cfg.App.MarkitdownURL, "markitdown-url", envString("MARKITDOWN_URL", ""), "Address of the markitdown container that converts uploaded CVs, e.g. http://localhost:8000 (empty turns CV upload off)")

	// Activity log
	flag.DurationVar(&cfg.App.ActivityLogRetention, "activity-log-retention", envParse("ACTIVITY_LOG_RETENTION", 365*24*time.Hour, time.ParseDuration), "How long activity log entries are kept before the daily sweep deletes them (0 keeps them forever)")
	flag.DurationVar(&cfg.App.TokenUsageRetention, "token-usage-retention", envParse("TOKEN_USAGE_RETENTION", 180*24*time.Hour, time.ParseDuration), "How long token usage rows are kept before the daily sweep folds their overflow into balances and deletes them (0 keeps them forever)")

	// Agent
	flag.DurationVar(&cfg.App.AgentAutoDraftInterval, "agent-autodraft-interval", envParse("AGENT_AUTO_DRAFT_INTERVAL", time.Hour, time.ParseDuration), "How often the agent drafts replies for important mail (0 disables the automation)")
	flag.IntVar(&cfg.App.AgentAutoDraftDailyCap, "agent-autodraft-daily-cap", envParse("AGENT_AUTO_DRAFT_DAILY_CAP", 10, strconv.Atoi), "How many drafts the agent may queue per organization per day")

	// Database
	flag.StringVar(&cfg.DB.DSN, "db-dsn", envString("DB_DSN", ""), "Database DSN")
	flag.IntVar(&cfg.DB.MaxOpenConns, "db-max-open-conns", envParse("DB_MAX_OPEN_CONNS", 25, strconv.Atoi), "Database max open connections")
	flag.IntVar(&cfg.DB.MaxIdleConns, "db-max-idle-conns", envParse("DB_MAX_IDLE_CONNS", 25, strconv.Atoi), "Database max idle connections")
	flag.DurationVar(&cfg.DB.MaxIdleTime, "db-max-idle-time", envParse("DB_MAX_IDLE_TIME", 15*time.Minute, time.ParseDuration), "Database max idle time")

	// Boot
	flag.BoolVar(&cfg.App.MigrateOnBoot, "migrate-on-boot", envParse("MIGRATE_ON_BOOT", false, strconv.ParseBool), "Apply embedded migrations before serving")
	flag.BoolVar(&cfg.App.SeedOnBoot, "seed-on-boot", envParse("SEED_ON_BOOT", false, strconv.ParseBool), "Run the idempotent seeders before serving")
	superUser := flag.String("super-user", envString("SUPER_USER", ""), "Super user seeded on boot, as email:password (required with seed-on-boot)")

	// Auth (Authula). The env names match the ones Authula itself reads.
	flag.StringVar(&cfg.Auth.BaseURL, "auth-base-url", envString("AUTH_BASE_URL", ""), "Public URL of this API, used in auth email links and OAuth callbacks (default http://localhost:<port>)")
	flag.StringVar(&cfg.Auth.EmailFrom, "email-from", envString("FROM_ADDRESS", ""), "Sender address for auth emails")
	flag.StringVar(&cfg.Auth.ResendAPIKey, "resend-api-key", envString("RESEND_API_KEY", ""), "Resend API key for auth emails")
	flag.StringVar(&cfg.Auth.GoogleClientID, "google-client-id", envString("GOOGLE_CLIENT_ID", ""), "Google OAuth client ID (empty disables Google sign-in)")
	flag.StringVar(&cfg.Auth.GoogleClientSecret, "google-client-secret", envString("GOOGLE_CLIENT_SECRET", ""), "Google OAuth client secret")
	flag.StringVar(&cfg.Auth.MicrosoftClientID, "microsoft-client-id", envString("MICROSOFT_CLIENT_ID", ""), "Microsoft OAuth client ID (empty disables Microsoft sign-in)")
	flag.StringVar(&cfg.Auth.MicrosoftClientSecret, "microsoft-client-secret", envString("MICROSOFT_CLIENT_SECRET", ""), "Microsoft OAuth client secret")
	// OIDC: generic OpenID Connect single sign-on (Pocket ID, Keycloak, ...).
	flag.StringVar(&cfg.Auth.OIDC.Issuer, "oidc-issuer", envString("OIDC_ISSUER", ""), "OIDC issuer URL for single sign-on (Pocket ID, Keycloak, …); empty disables it")
	flag.StringVar(&cfg.Auth.OIDC.ClientID, "oidc-client-id", envString("OIDC_CLIENT_ID", ""), "OIDC client ID")
	flag.StringVar(&cfg.Auth.OIDC.ClientSecret, "oidc-client-secret", envString("OIDC_CLIENT_SECRET", ""), "OIDC client secret")
	flag.StringVar(&cfg.Auth.OIDC.ProviderName, "oidc-provider-name", envString("OIDC_PROVIDER_NAME", ""), "OIDC provider name on the login button (default \"Pocket ID\")")
	flag.StringVar(&cfg.Auth.OIDC.RedirectURL, "oidc-redirect-url", envString("OIDC_REDIRECT_URL", ""), "OIDC callback URL registered at the provider; derived from auth-base-url when empty")
	flag.BoolVar(&cfg.Auth.OIDC.RequireEmailVerified, "oidc-require-email-verified", envParse("OIDC_REQUIRE_EMAIL_VERIFIED", true, strconv.ParseBool), "Admit only OIDC sign-ins whose email the provider verified")
	flag.BoolVar(&cfg.Auth.OIDC.DisablePasswordLogin, "oidc-disable-password-login", envParse("OIDC_DISABLE_PASSWORD_LOGIN", false, strconv.ParseBool), "Refuse password sign-in while OIDC is configured (makes SSO the only way in)")
	flag.BoolVar(&cfg.Auth.OIDC.AutoProvision, "oidc-auto-provision", envParse("OIDC_AUTO_PROVISION", true, strconv.ParseBool), "Create a user for an OIDC sign-in whose verified email matches no user")
	flag.BoolVar(&cfg.Auth.OIDC.LinkExistingAccounts, "oidc-link-existing-accounts", envParse("OIDC_LINK_EXISTING_ACCOUNTS", true, strconv.ParseBool), "Let an OIDC sign-in attach to an existing user with the same verified email")

	// AI
	flag.StringVar(&cfg.AI.AnthropicAPIKey, "anthropic-api-key", envString("ANTHROPIC_API_KEY", ""), "Fallback Anthropic API key for organizations without their own LLM provider (empty: none)")
	// BorderPay: the pay-as-you-go top-ups. An empty key keeps them off, and the
	// Community Edition ignores it: it takes no payments.
	flag.StringVar(&cfg.BorderPay.APIKey, "borderpay-api-key", envString("BORDERPAY_API_KEY", ""), "BorderPay secret key for token top-ups (empty: top-ups unavailable)")
	flag.StringVar(&cfg.BorderPay.WebhookToken, "borderpay-webhook-token", envString("BORDERPAY_WEBHOOK_TOKEN", ""), "BorderPay webhook verification token (bpt_...)")
	flag.StringVar(&cfg.BorderPay.BaseURL, "borderpay-base-url", envString("BORDERPAY_BASE_URL", "https://borderpay.id"), "BorderPay API base URL")
	flag.StringVar(&cfg.BorderPay.ReturnURL, "borderpay-return-url", envString("BORDERPAY_RETURN_URL", ""), "Where a finished top-up payment sends the user back to")

	// Mail OAuth. Each pair enables that provider's OAuth mailbox sign-in;
	// the callback URL <auth-base-url>/v1/email-accounts/oauth/<provider>/callback
	// must be registered with the provider's client.
	flag.StringVar(&cfg.MailOAuth.GoogleClientID, "oauth-google-client-id", envString("OAUTH_GOOGLE_CLIENT_ID", ""), "Google OAuth client ID that connects Gmail mailboxes (empty disables)")
	flag.StringVar(&cfg.MailOAuth.GoogleClientSecret, "oauth-google-client-secret", envString("OAUTH_GOOGLE_CLIENT_SECRET", ""), "Google OAuth client secret")
	flag.StringVar(&cfg.MailOAuth.MicrosoftClientID, "oauth-microsoft-client-id", envString("OAUTH_MICROSOFT_CLIENT_ID", ""), "Microsoft OAuth client ID that connects Outlook mailboxes (empty disables)")
	flag.StringVar(&cfg.MailOAuth.MicrosoftClientSecret, "oauth-microsoft-client-secret", envString("OAUTH_MICROSOFT_CLIENT_SECRET", ""), "Microsoft OAuth client secret")
	flag.StringVar(&cfg.MailOAuth.YahooClientID, "oauth-yahoo-client-id", envString("OAUTH_YAHOO_CLIENT_ID", ""), "Yahoo OAuth client ID that connects Yahoo mailboxes (empty disables)")
	flag.StringVar(&cfg.MailOAuth.YahooClientSecret, "oauth-yahoo-client-secret", envString("OAUTH_YAHOO_CLIENT_SECRET", ""), "Yahoo OAuth client secret")
	flag.StringVar(&cfg.MailOAuth.ZohoClientID, "oauth-zoho-client-id", envString("OAUTH_ZOHO_CLIENT_ID", ""), "Zoho OAuth client ID that connects Zoho mailboxes (empty disables)")
	flag.StringVar(&cfg.MailOAuth.ZohoClientSecret, "oauth-zoho-client-secret", envString("OAUTH_ZOHO_CLIENT_SECRET", ""), "Zoho OAuth client secret")

	// Sentry
	flag.StringVar(&cfg.Sentry.Dsn, "sentry-dsn", envString("SENTRY_DSN", ""), "Sentry DSN")

	flag.Parse()

	// Cut at the first colon: an email has none, a password may.
	cfg.App.SuperUserEmail, cfg.App.SuperUserPassword, _ = strings.Cut(*superUser, ":")

	if cfg.Auth.BaseURL == "" {
		cfg.Auth.BaseURL = fmt.Sprintf("http://localhost:%d", cfg.App.Port)
	}

	validateFlag(cfg)
}

func validateFlag(cfg *config.Config) {
	if !slices.Contains([]string{config.EnvDevelopment, config.EnvStaging, config.EnvProduction}, cfg.App.Env) {
		log.Fatalf("flag env must be development, staging or production, got %q", cfg.App.Env)
	}

	// Debug logging prints every Authula query with its values, password
	// hashes included.
	if cfg.App.Debug && cfg.App.Env == config.EnvProduction {
		log.Fatal("flag debug must not be enabled in production")
	}

	// Authula prefers this variable over the DSN it is given, which would
	// drop the search_path that keeps its tables in their own schema.
	if os.Getenv(authulaenv.EnvDatabaseURL) != "" {
		log.Fatalf("env %s must not be set: Authula uses db-dsn", authulaenv.EnvDatabaseURL)
	}

	if cfg.App.MailSyncInterval != 0 && cfg.App.MailSyncInterval < time.Minute {
		log.Fatalf("flag mail-sync-interval must be 0 or at least 1m, got %s", cfg.App.MailSyncInterval)
	}

	if cfg.App.Port <= 0 || cfg.App.Port > 65535 {
		log.Fatalf("flag port must be between 1 and 65535, got %d", cfg.App.Port)
	}

	// The secret signs HS256 access tokens; a short one can be brute-forced.
	if len(cfg.App.Secret) < minSecretLen {
		log.Fatalf("flag app-secret must be at least %d characters (try: openssl rand -base64 32)", minSecretLen)
	}

	if cfg.DB.DSN == "" {
		log.Fatal("flag db-dsn must be provided")
	}

	// The Community Edition has no sign-up: its only account is the super
	// user, which the seeder creates.
	if config.Community() && !cfg.App.SeedOnBoot {
		log.Fatal("community edition needs seed-on-boot and super-user: the super user is its only account")
	}

	if cfg.App.SeedOnBoot {
		if err := seeders.ValidateSuperUser(cfg.App.SuperUserEmail, cfg.App.SuperUserPassword); err != nil {
			log.Fatalf("flag super-user %v", err)
		}
	}

	// CORS entries feed fiber's origin allowlist, so each must be an origin
	// (scheme + host [+ port], no path) — never "*" alongside credentials.
	for _, origin := range splitCSV(cfg.App.CORSAllowedOrigins) {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") {
			log.Fatalf("flag cors-allowed-origins: %q must be an origin like https://app.example.com", origin)
		}
	}

	// Authula appends its base path to this URL for email links and OAuth
	// redirects, so it must be a bare origin.
	if u, err := url.Parse(cfg.Auth.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") {
		log.Fatalf("flag auth-base-url: %q must be an origin like https://api.example.com", cfg.Auth.BaseURL)
	}
	cfg.Auth.BaseURL = strings.TrimSuffix(cfg.Auth.BaseURL, "/")

	// Verification, password reset and magic-link sign-in all send email, so
	// the Cloud Edition needs a sender and a Resend key. The Community
	// Edition's one account is seeded verified and SUPER_USER resets its
	// password, so there both may be left out, but not just one.
	if (cfg.Auth.EmailFrom == "") != (cfg.Auth.ResendAPIKey == "") {
		log.Fatal("flags email-from and resend-api-key must be provided together")
	}
	if cfg.Auth.ResendAPIKey == "" && !config.Community() {
		log.Fatal("flags email-from and resend-api-key must be provided")
	}

	if (cfg.Auth.GoogleClientID == "") != (cfg.Auth.GoogleClientSecret == "") {
		log.Fatal("flags google-client-id and google-client-secret must be provided together")
	}
	if (cfg.Auth.MicrosoftClientID == "") != (cfg.Auth.MicrosoftClientSecret == "") {
		log.Fatal("flags microsoft-client-id and microsoft-client-secret must be provided together")
	}

	// OIDC: issuer, client id and secret come together. The issuer is a URL
	// (a path is fine: Keycloak realms have one); its discovery document is
	// read when the auth instance is built.
	oidc := &cfg.Auth.OIDC
	oidcSet := []bool{oidc.Issuer != "", oidc.ClientID != "", oidc.ClientSecret != ""}
	if oidcSet[0] != oidcSet[1] || oidcSet[1] != oidcSet[2] {
		log.Fatal("flags oidc-issuer, oidc-client-id and oidc-client-secret must be provided together")
	}
	if oidc.Configured() {
		if u, err := url.Parse(oidc.Issuer); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			log.Fatalf("flag oidc-issuer: %q must be an absolute http(s) URL like https://id.example.com", oidc.Issuer)
		}
		oidc.Issuer = strings.TrimSuffix(oidc.Issuer, "/")
		if oidc.RedirectURL != "" {
			if u, err := url.Parse(oidc.RedirectURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				log.Fatalf("flag oidc-redirect-url: %q must be an absolute http(s) URL", oidc.RedirectURL)
			}
		}
		// Authula attaches a sign-in to the user with the same verified email
		// and has no switch for it; refusing beats silently linking.
		if !oidc.LinkExistingAccounts {
			log.Fatal("flag oidc-link-existing-accounts=false is not supported: Authula always links a verified email to its existing user")
		}
	}
	if oidc.ProviderName == "" {
		oidc.ProviderName = "Pocket ID"
	}

	// A half-configured OAuth client would fail at consent time, far from
	// where the mistake was made.
	for _, p := range []struct{ id, secret, name string }{
		{cfg.MailOAuth.GoogleClientID, cfg.MailOAuth.GoogleClientSecret, "oauth-google"},
		{cfg.MailOAuth.MicrosoftClientID, cfg.MailOAuth.MicrosoftClientSecret, "oauth-microsoft"},
		{cfg.MailOAuth.YahooClientID, cfg.MailOAuth.YahooClientSecret, "oauth-yahoo"},
		{cfg.MailOAuth.ZohoClientID, cfg.MailOAuth.ZohoClientSecret, "oauth-zoho"},
	} {
		if (p.id == "") != (p.secret == "") {
			log.Fatalf("flags %s-client-id and %s-client-secret must be provided together", p.name, p.name)
		}
	}

	// With top-ups on, a missing webhook token refuses every payment BorderPay
	// reports, and the app's invoice route hangs off the return URL, so both
	// would fail only after a customer has paid.
	if cfg.BorderPay.APIKey != "" && !config.Community() {
		if cfg.BorderPay.WebhookToken == "" {
			log.Fatal("flag borderpay-webhook-token must be provided with borderpay-api-key")
		}
		u, err := url.Parse(cfg.BorderPay.ReturnURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			!strings.HasSuffix(strings.TrimSuffix(u.Path, "/"), "/settings/billing") {
			log.Fatalf("flag borderpay-return-url: %q must be an absolute URL like https://app.example.com/settings/billing", cfg.BorderPay.ReturnURL)
		}
	}

	// Entries feed fiber.TrustProxyConfig.Proxies — a malformed one panics in
	// fiber.New, so reject it here with a readable flag error.
	for _, p := range splitCSV(cfg.App.TrustedProxies) {
		if _, err := netip.ParseAddr(p); err != nil {
			if _, err := netip.ParsePrefix(p); err != nil {
				log.Fatalf("flag trusted-proxies: %q is not an IP address or CIDR", p)
			}
		}
	}
}

// splitCSV splits a comma-separated list, trimming spaces and dropping empty
// entries so an unset or blank value yields no elements.
func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
