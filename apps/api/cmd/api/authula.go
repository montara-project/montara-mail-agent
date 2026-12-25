package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	authula "github.com/Authula/authula"
	authulaconfig "github.com/Authula/authula/config"
	authulamodels "github.com/Authula/authula/models"
	bearerplugin "github.com/Authula/authula/plugins/bearer"
	emailplugin "github.com/Authula/authula/plugins/email"
	emailpasswordplugin "github.com/Authula/authula/plugins/email-password"
	emailpasswordconstants "github.com/Authula/authula/plugins/email-password/constants"
	emailpasswordplugintypes "github.com/Authula/authula/plugins/email-password/types"
	emailplugintypes "github.com/Authula/authula/plugins/email/types"
	jwtplugin "github.com/Authula/authula/plugins/jwt"
	jwtrepositories "github.com/Authula/authula/plugins/jwt/repositories"
	jwtservices "github.com/Authula/authula/plugins/jwt/services"
	jwtplugintypes "github.com/Authula/authula/plugins/jwt/types"
	magiclinkplugin "github.com/Authula/authula/plugins/magic-link"
	magiclinkplugintypes "github.com/Authula/authula/plugins/magic-link/types"
	oauth2plugin "github.com/Authula/authula/plugins/oauth2"
	oauth2plugintypes "github.com/Authula/authula/plugins/oauth2/types"
	sessionplugin "github.com/Authula/authula/plugins/session"
	totpplugin "github.com/Authula/authula/plugins/totp"
	totpplugintypes "github.com/Authula/authula/plugins/totp/types"
	authulaservices "github.com/Authula/authula/services"

	"montara-mail-agent/api/internal/config"
	"montara-mail-agent/api/internal/handlers"
	"montara-mail-agent/api/internal/lib/apperr"
	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/models"
	"montara-mail-agent/api/internal/passkey"
	"montara-mail-agent/api/internal/repositories"
)

// authBasePath is where the Authula handler is mounted on the Fiber app;
// every Authula route (and route mapping below) lives under it.
const authBasePath = "/v1/auth"

var (
	sessionAuth         = sessionplugin.HookIDSessionAuth.String()
	sessionAuthOptional = sessionplugin.HookIDSessionAuthOptional.String()
	bearerAuthOptional  = bearerplugin.HookIDBearerAuthOptional.String()
	totpIntercept       = totpplugin.HookIDTOTPIntercept.String()
)

// authRouteMappings attaches auth capabilities to Authula's routes. Paths
// are relative to authBasePath. Sign-in style routes take an optional session
// so an already signed-in user is recognised; account routes require either
// a bearer access token or a session: the optional bearer check runs first
// and the session check stands down once it has identified the caller.
var authRouteMappings = []authulamodels.RouteMapping{
	{
		Paths:   []string{"GET:/me", "POST:/sign-out"},
		Plugins: []string{bearerAuthOptional, sessionAuth},
	},
	// Cookie only: with a bearer token, a stolen 15-minute access token could
	// be swapped for fresh pairs for as long as its 7-day session lives.
	{
		Paths:   []string{"POST:/token"},
		Plugins: []string{sessionAuth},
	},
	{
		Paths: []string{
			"POST:/email-password/sign-up",
			"GET:/email-password/verify-email",
			"POST:/email-password/request-password-reset",
			"POST:/email-password/change-password",
		},
		Plugins: []string{sessionAuthOptional},
	},
	// Every way to sign in stops at the second step for a user with
	// two-factor sign-in, so none of them goes around it.
	{
		Paths: []string{
			"POST:/email-password/sign-in",
			"/magic-link/*",
		},
		Plugins: []string{sessionAuthOptional, totpIntercept},
	},
	// No session lookup: with a session cookie in the browser, the callback
	// answers that session as JSON instead of signing in and redirecting.
	{
		Paths:   []string{"/oauth2/*"},
		Plugins: []string{totpIntercept},
	},
	{
		Paths: []string{
			"POST:/email-password/send-email-verification",
			"POST:/email-password/request-email-change",
			"POST:/totp/enable",
			"POST:/totp/disable",
			"POST:/totp/generate-backup-codes",
		},
		Plugins: []string{bearerAuthOptional, sessionAuth},
	},
	// POST /totp/verify and /totp/verify-backup-code carry no mapping on
	// purpose: they identify the user by the pending-token cookie that a
	// sign-in or /totp/enable set, and refuse a caller already signed in.
}

// authSchema is the PostgreSQL schema holding Authula's tables. It keeps them
// apart from the application's own, which include a "users" mirror of the
// same name (see migration 000002, which also creates the schema).
const authSchema = "authula"

// authDSN points Authula's connections at authSchema. Its driver (lib/pq)
// passes search_path to the server as a session default.
func authDSN(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme == "" {
		// Not a URL, so a key/value DSN.
		return dsn + " search_path=" + authSchema
	}
	q := u.Query()
	q.Set("search_path", authSchema)
	u.RawQuery = q.Encode()
	return u.String()
}

// mirrorUser returns the function that copies an Authula user into the public
// users table. It is an Authula service hook, which carries no context.
func mirrorUser(repo *repositories.UserRepository) func(*authulamodels.User) error {
	return func(u *authulamodels.User) error {
		id, err := uuid.Parse(u.ID)
		if err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		return repo.Upsert(ctx, models.User{
			Base:  models.Base{ID: id},
			Name:  u.Name,
			Email: u.Email,
			Image: u.Image,
		})
	}
}

// personalOrganization returns the hook that gives a fresh user their own
// workspace: like mirror, an Authula service hook with no context. A failure
// only logs — the organizations list provisions one on demand as a fallback.
func personalOrganization(repo *repositories.OrganizationRepository, logger *slog.Logger) func(*authulamodels.User) error {
	return func(u *authulamodels.User) error {
		id, err := uuid.Parse(u.ID)
		if err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := repo.EnsurePersonalOrganization(ctx, id); err != nil {
			logger.Warn("personal organization provisioning failed; the organizations list will retry it", "error", err)
		}
		return nil
	}
}

// refuseUnverified stops a password sign-in until the email is verified. It
// answers like a wrong password, so it does not reveal which addresses exist.
func refuseUnverified(_ context.Context, u *authulamodels.User) error {
	if !u.EmailVerified {
		return emailpasswordconstants.ErrInvalidCredentials
	}
	return nil
}

// claimVerifiedEmail runs after an OAuth sign-in, which proves the user owns
// the address. Authula links that sign-in to whoever signed up with the
// address, but leaves it unverified. A password set before then came from
// someone who never proved the address, and it would start working once the
// owner clicks the pending verification link. So the password and the link
// go, and the address counts as verified.
func claimVerifiedEmail(ctx context.Context, core *authulaservices.CoreServices, userID string) error {
	user, err := core.UserService.GetByID(ctx, userID)
	if err != nil || user == nil || user.EmailVerified {
		return err
	}
	account, err := core.AccountService.GetByUserIDAndProvider(ctx, userID, authulamodels.AuthProviderEmail.String())
	if err != nil {
		return err
	}
	if account != nil && account.Password != nil {
		account.Password = nil
		if _, err := core.AccountService.Update(ctx, account); err != nil {
			return err
		}
	}
	if err := core.VerificationService.DeleteByUserIDAndType(ctx, userID, authulamodels.TypeEmailVerification); err != nil {
		return err
	}
	user.EmailVerified = true
	_, err = core.UserService.Update(ctx, user)
	return err
}

// tokenLifetime reads the issued-at and expiry times (Unix seconds) from a
// JWT's payload. The token was minted by this process, so it is not verified.
func tokenLifetime(token string) (iat, exp int64, err error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, 0, errors.New("malformed access token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, 0, err
	}
	var claims struct {
		Iat int64 `json:"iat"`
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return 0, 0, err
	}
	return claims.Iat, claims.Exp, nil
}

// addTokensToResponse adds the token pair the jwt plugin minted for a
// successful sign-in to the JSON body the sign-in handler already wrote,
// with the access token's expiry. A sign-in that answers with a redirect
// (Google with redirect_to) has no JSON body and is left alone.
func addTokensToResponse(reqCtx *authulamodels.RequestContext) error {
	access, _ := reqCtx.Values[jwtplugintypes.JWTTokenTypeAccess.String()].(string)
	if access == "" {
		return nil
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(reqCtx.ResponseBody, &body); err != nil || body == nil {
		return nil
	}

	iat, exp, err := tokenLifetime(access)
	if err != nil {
		return err
	}

	for key, value := range map[string]any{
		"access_token":  access,
		"refresh_token": reqCtx.Values[jwtplugintypes.JWTTokenTypeRefresh.String()],
		"expires_at":    time.Unix(exp, 0).UTC(),
		"expires_in":    exp - iat,
	} {
		if body[key], err = json.Marshal(value); err != nil {
			return err
		}
	}

	reqCtx.ResponseBody, err = json.Marshal(body)
	return err
}

// promoteSuperUser returns the seeder's callback: mirror the user here too,
// because Authula only logs a failed after-create hook, then give it the
// super user role.
func promoteSuperUser(repo *repositories.UserRepository, mirror func(*authulamodels.User) error) func(*authulamodels.User) error {
	return func(u *authulamodels.User) error {
		if err := mirror(u); err != nil {
			return err
		}
		id, err := uuid.Parse(u.ID)
		if err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		return repo.SetRole(ctx, id, constant.RoleSuperUser)
	}
}

// refreshTokenTTL is short because the refresh token is returned in a JSON
// body, where a script on the client's page can read it; the session itself
// lasts longer and can always be exchanged for a new pair at POST /token.
const refreshTokenTTL = 24 * time.Hour

// tokenIssuer mints a token pair for a request's own session, the way the jwt
// plugin does after a sign-in. It covers the callers the plugin leaves
// without tokens: a sign-in repeated while a session is active, and a session
// that began with a redirect (Google).
type tokenIssuer struct {
	tokens        jwtservices.TokenService
	refreshTokens jwtservices.RefreshTokenRepository
}

func newTokenIssuer(auth *authula.Auth) (tokenIssuer, error) {
	tokens, ok := auth.ServiceRegistry.Get(authulamodels.ServiceJWT.String()).(jwtservices.TokenService)
	if !ok {
		return tokenIssuer{}, errors.New("jwt plugin is not enabled")
	}
	return tokenIssuer{tokens: tokens, refreshTokens: jwtrepositories.NewRefreshTokenRepository(auth.DB())}, nil
}

// issue stores the pair in the request values, where addTokensToResponse
// picks it up. It does nothing for a request without a user session.
func (i tokenIssuer) issue(reqCtx *authulamodels.RequestContext) error {
	sessionID, _ := reqCtx.Values[authulamodels.ContextSessionID.String()].(string)
	if reqCtx.Actor == nil || reqCtx.Actor.Type != authulamodels.ActorUser || sessionID == "" {
		return nil
	}

	ctx := reqCtx.Request.Context()
	pair, err := i.tokens.GenerateUserToken(ctx, reqCtx.Actor.ID, sessionID, nil)
	if err != nil {
		return err
	}
	if err := i.refreshTokens.StoreRefreshToken(ctx, &jwtplugintypes.RefreshToken{
		ID:        uuid.NewString(),
		SessionID: sessionID,
		TokenHash: jwtservices.HashRefreshToken(pair.RefreshToken),
		ExpiresAt: time.Now().Add(refreshTokenTTL),
		CreatedAt: time.Now(),
	}); err != nil {
		return err
	}

	reqCtx.Values[jwtplugintypes.JWTTokenTypeAccess.String()] = pair.AccessToken
	reqCtx.Values[jwtplugintypes.JWTTokenTypeRefresh.String()] = pair.RefreshToken
	return nil
}

// redirectToTOTPStep keeps a sign-in stopped by totp.intercept a redirect, and
// marks it with totp=1 for the web app, which can't read the HttpOnly pending
// cookie: it then asks for the code instead of trading a session at /token.
func redirectToTOTPStep(reqCtx *authulamodels.RequestContext) error {
	target, err := url.Parse(reqCtx.RedirectURL)
	if err != nil {
		return err
	}
	query := target.Query()
	query.Set("totp", "1")
	target.RawQuery = query.Encode()
	reqCtx.RedirectURL = target.String()
	reqCtx.ResponseStatus = http.StatusFound
	return nil
}

// route is POST /token: a token pair for the caller's current session.
func (i tokenIssuer) route() authulamodels.Route {
	return authulamodels.Route{
		Method: http.MethodPost,
		Path:   "/token",
		Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			reqCtx, _ := authulamodels.GetRequestContext(r.Context())
			if err := i.issue(reqCtx); err != nil {
				reqCtx.SetJSONResponse(http.StatusInternalServerError, map[string]any{"message": "failed to issue tokens"})
				return
			}
			// addTokensToResponse fills the body in.
			reqCtx.SetJSONResponse(http.StatusOK, map[string]any{})
		}),
	}
}

// newAuth builds the embedded Authula instance: email & password, Google
// OAuth2 and email magic links on top of cookie sessions, with emails sent
// through Resend. Authula migrates its own tables (users, accounts, sessions,
// verifications) into authSchema of the app database when it starts, and
// mirror runs after every user it creates or updates.
func newAuth(cfg config.Config, mirror, personalOrg func(*authulamodels.User) error, users *repositories.UserRepository, activities *repositories.ActivityLogRepository, passkeys *passkey.Service, logger *slog.Logger) *authula.Auth {
	// Assigned below; the hooks that use it only run once requests arrive.
	var auth *authula.Auth

	// The web app may run on another site (the hosted one in front of a
	// self-hosted API), and Lax keeps the TOTP pending cookie from
	// /totp/verify. None needs Secure, so development stays Lax.
	// CrossOrigin still refuses origins outside CORS_ALLOWED_ORIGINS.
	totpSameSite := "lax"
	if cfg.App.Env != config.EnvDevelopment {
		totpSameSite = "none"
	}

	// created tells the OIDC gate whether a sign-in just made its user.
	created := newCreatedUsers()
	userHooks := &authulamodels.ServiceHooks[authulamodels.User]{}
	userHooks.RegisterAfterCreate(mirror)
	userHooks.RegisterAfterCreate(personalOrg)
	userHooks.RegisterAfterCreate(created.mark)
	userHooks.RegisterAfterUpdate(mirror)

	// Sign-up, magic links and Google all create users through this service,
	// so in the Community Edition only the seeded super user gets made. The
	// email-password plugin also turns sign-up off there (DisableSignUp), so
	// it answers every address alike, before looking it up.
	if config.Community() {
		userHooks.RegisterBeforeCreate(func(u *authulamodels.User) error {
			if !strings.EqualFold(u.Email, cfg.App.SuperUserEmail) {
				return errors.New("sign-up is not available in the community edition")
			}
			return nil
		})
	}

	origins := splitCSV(cfg.App.CORSAllowedOrigins)

	logLevel := "info"
	if cfg.App.Debug {
		logLevel = "debug"
	}

	authConfig := authulaconfig.NewConfig(
		authulaconfig.WithAppName(cfg.App.Name),
		authulaconfig.WithBaseURL(cfg.Auth.BaseURL),
		authulaconfig.WithBasePath(authBasePath),
		authulaconfig.WithSecret(cfg.App.Secret),
		authulaconfig.WithDatabase(authulamodels.DatabaseConfig{
			Provider:     "postgres",
			URL:          authDSN(cfg.DB.DSN),
			MaxOpenConns: authPoolSize(cfg.DB.MaxOpenConns),
			MaxIdleConns: authPoolSize(cfg.DB.MaxIdleConns),
		}),
		authulaconfig.WithLogger(authulamodels.LoggerConfig{Level: logLevel, Logger: logger}),
		authulaconfig.WithSession(authulamodels.SessionConfig{
			CookieName:         config.SessionCookieName,
			ExpiresIn:          7 * 24 * time.Hour,
			UpdateAge:          24 * time.Hour,
			Secure:             cfg.App.Env != config.EnvDevelopment,
			HttpOnly:           true,
			SameSite:           "lax",
			AutoCleanup:        true,
			MaxSessionsPerUser: 5,
		}),
		authulaconfig.WithVerification(authulamodels.VerificationConfig{AutoCleanup: true}),
		// Empty origins leave Authula's CORS at its "*" default, which it never
		// answers with credentials: same-origin only, like the rest of the API.
		authulaconfig.WithSecurity(authulamodels.SecurityConfig{
			TrustedOrigins: origins,
			TrustedProxies: splitCSV(cfg.App.TrustedProxies),
			CORS: authulamodels.CORSConfig{
				AllowCredentials: true,
				AllowedOrigins:   origins,
			},
		}),
		authulaconfig.WithRouteMappings(authRouteMappings),
		authulaconfig.WithPlugins(apiKeyPluginsConfig),
		authulaconfig.WithCoreServiceHooks(&authulamodels.CoreServiceHooksConfig{Users: userHooks}),
	)

	googleEnabled := cfg.Auth.GoogleClientID != ""
	if !googleEnabled {
		logger.Warn("google sign-in disabled: google-client-id is not set")
	}
	oidcEnabled := cfg.Auth.OIDC.Enabled()
	if !oidcEnabled {
		logger.Warn("oidc sign-in disabled: oidc-issuer is not set")
	}

	// Only the Community Edition may run without (see validateFlag). The
	// email-password plugin then sends nothing, and a magic link could not
	// be delivered, so that plugin is off.
	emailEnabled := cfg.Auth.ResendAPIKey != ""
	var plugins []authulamodels.Plugin
	if emailEnabled {
		// Registered first: the email-based plugins look up its mailer.
		plugins = append(plugins, emailplugin.New(emailplugintypes.EmailPluginConfig{
			Enabled:     true,
			Provider:    emailplugintypes.ProviderResend,
			FromAddress: cfg.Auth.EmailFrom,
			Resend:      &emailplugintypes.ResendConfig{ApiKey: cfg.Auth.ResendAPIKey},
		}))
	} else {
		logger.Warn("auth emails disabled: resend-api-key is not set; no password reset or magic-link sign-in, change SUPER_USER to reset the password")
	}
	plugins = append(plugins, apiKeyPlugins()...)

	auth = authula.New(&authula.AuthConfig{
		Config: authConfig,
		Plugins: append(plugins,
			// Mints an access and refresh token on every successful sign-in and
			// serves POST /token/refresh.
			jwtplugin.New(jwtplugintypes.JWTPluginConfig{
				Enabled:          true,
				ExpiresIn:        15 * time.Minute,
				RefreshExpiresIn: refreshTokenTTL,
			}),
			// Accepts that access token as "Authorization: Bearer". Registered
			// before the session plugin: hooks of equal order run in plugin
			// order, and the bearer check has to precede the session one.
			bearerplugin.New(bearerplugin.BearerPluginConfig{Enabled: true}),
			sessionplugin.New(sessionplugin.SessionPluginConfig{Enabled: true}),
			// RequireEmailVerification only sends the email; it lets an
			// unverified user sign in. AutoSignIn off and the BeforeSignIn hook
			// stop anyone holding a session for someone else's address, which
			// Google and magic-link sign-in would later attach to by email.
			emailpasswordplugin.New(emailpasswordplugintypes.EmailPasswordPluginConfig{
				Enabled:                  true,
				DisableSignUp:            config.Community() || !cfg.PasswordLogin(),
				MinPasswordLength:        8,
				MaxPasswordLength:        128,
				RequireEmailVerification: true,
				AutoSignIn:               false,
				SendEmailOnSignUp:        true,
				PasswordResetExpiresIn:   time.Hour,
				ServiceHooks: &emailpasswordplugintypes.EmailPasswordServiceHooksConfig{
					SignIn: &emailpasswordplugintypes.SignInServiceHooksConfig{
						BeforeSignIn: func(ctx context.Context, u *authulamodels.User) error {
							if !cfg.PasswordLogin() {
								return errors.New("password sign-in is disabled")
							}
							return refuseUnverified(ctx, u)
						},
					},
					// A reset password must also lock out whoever stole the old
					// one, and the API keys and passkeys they could have made
					// with it. Authula only logs an error from the after hook,
					// once the reset token is spent, so the revocation runs
					// before the password is written: a failure fails the reset
					// and leaves the link usable for another try.
					PasswordChange: &emailpasswordplugintypes.PasswordChangeServiceHooksConfig{
						BeforeChangePassword: func(ctx context.Context, u *authulamodels.User, _ string) error {
							if err := revokeCredentials(ctx, auth, passkeys, u.ID); err != nil {
								return err
							}
							return auth.CoreServices().SessionService.DeleteAllByUserID(ctx, u.ID)
						},
						// Again, for a session opened with the old password while
						// the new one was being written.
						AfterChangePassword: func(ctx context.Context, u *authulamodels.User) error {
							return auth.CoreServices().SessionService.DeleteAllByUserID(ctx, u.ID)
						},
					},
				},
			}),
			// Two-factor sign-in with an authenticator app. A sign-in of a user
			// who enabled it answers {"totp_redirect": true} and a pending-token
			// cookie instead of a session; POST /totp/verify then completes it.
			// Enabling takes a code too, so a botched scan can't lock anyone out.
			totpplugin.New(totpplugintypes.TOTPPluginConfig{
				Enabled:                   true,
				TrustedDevicesAutoCleanup: true,
				SecureCookie:              cfg.App.Env != config.EnvDevelopment,
				SameSite:                  totpSameSite,
			}),
			magiclinkplugin.New(magiclinkplugintypes.MagicLinkPluginConfig{
				Enabled:   emailEnabled,
				ExpiresIn: 15 * time.Minute,
			}),
			oauth2plugin.New(oauth2plugintypes.OAuth2PluginConfig{
				Enabled: googleEnabled || oidcEnabled,
				Providers: map[string]oauth2plugintypes.ProviderConfig{
					"google": {
						Enabled:      &googleEnabled,
						ClientID:     cfg.Auth.GoogleClientID,
						ClientSecret: cfg.Auth.GoogleClientSecret,
						RedirectURL:  authConfig.BaseURL + authBasePath + "/oauth2/callback/google",
					},
					// Endpoints come from the issuer's discovery document (resolveOIDC).
					// Authula attaches a sign-in to an existing user only when the email
					// is marked verified.
					oidcProvider: {
						Enabled:            &oidcEnabled,
						ClientID:           cfg.Auth.OIDC.ClientID,
						ClientSecret:       cfg.Auth.OIDC.ClientSecret,
						RedirectURL:        oidcRedirectURL(cfg),
						AuthURL:            cfg.Auth.OIDC.AuthURL,
						TokenURL:           cfg.Auth.OIDC.TokenURL,
						UserInfoURL:        cfg.Auth.OIDC.UserInfoURL,
						Scopes:             []string{"openid", "email", "profile"},
						EmailVerifiedField: "email_verified",
					},
				},
			}),
		),
	})

	issuer, err := newTokenIssuer(auth)
	if err != nil {
		// Unreachable while the jwt plugin above stays enabled.
		panic(err)
	}
	auth.RegisterRoute(issuer.route())
	auth.RegisterRoutes(passkeySignInRoutes(auth, authConfig, passkeys, logger))

	if cfg.Auth.MicrosoftClientID != "" || cfg.Auth.MicrosoftClientSecret != "" {
		auth.RegisterRoutes(microsoftSignInRoutes(auth, authConfig, cfg.Auth.MicrosoftClientID, cfg.Auth.MicrosoftClientSecret, logger))
	} else {
		logger.Warn("microsoft sign-in disabled: microsoft-client-id or microsoft-client-secret is not set")
	}

	// Adding an authenticator app is a new way to sign in, and turning it off
	// or replacing the backup codes weakens or hands over the second factor,
	// so the caller confirms who they are first, as for a passkey: a stolen
	// access token alone is not enough. After the session and bearer hooks
	// (10), which set the actor; none of these Authula handlers reads a body.
	auth.RegisterHook(authulamodels.Hook{
		Stage: authulamodels.HookBefore,
		Matcher: func(reqCtx *authulamodels.RequestContext) bool {
			if reqCtx.Request.Method != http.MethodPost {
				return false
			}
			switch reqCtx.Path {
			case authBasePath + "/totp/enable", authBasePath + "/totp/disable", authBasePath + "/totp/generate-backup-codes":
				return true
			}
			return false
		},
		Handler: func(reqCtx *authulamodels.RequestContext) error {
			if reqCtx.Actor == nil || reqCtx.Actor.Type != authulamodels.ActorUser {
				reqCtx.SetJSONResponse(http.StatusUnauthorized, map[string]any{"message": "unauthorized"})
				reqCtx.Handled = true
				return nil
			}
			var body struct {
				Password string `json:"password"`
			}
			_ = json.NewDecoder(io.LimitReader(reqCtx.Request.Body, 4<<10)).Decode(&body)
			sessionID, _ := reqCtx.Values[authulamodels.ContextSessionID.String()].(string)
			if err := handlers.ConfirmIdentity(reqCtx.Request.Context(), auth.CoreServices(), reqCtx.Actor.ID, sessionID, body.Password); err != nil {
				status, message := apperr.From(err)
				reqCtx.SetJSONResponse(status, map[string]any{"message": message})
				reqCtx.Handled = true
			}
			return nil
		},
		Order: 20,
	})

	// GET /totp/get-uri hands out the TOTP secret again after setup; the web
	// app only needs the one /totp/enable returns, so nobody gets it.
	auth.RegisterHook(authulamodels.Hook{
		Stage: authulamodels.HookBefore,
		Matcher: func(reqCtx *authulamodels.RequestContext) bool {
			return reqCtx.Path == authBasePath+"/totp/get-uri"
		},
		Handler: func(reqCtx *authulamodels.RequestContext) error {
			reqCtx.SetJSONResponse(http.StatusNotFound, map[string]any{"message": "not found"})
			reqCtx.Handled = true
			return nil
		},
		Order: 0,
	})

	// The OAuth2 callback marks its redirect as handled before the after hooks,
	// and the router stops at the first hook of a handled request. That is
	// totp.intercept (order 5), so the session cookie (order 10) never came.
	// Clearing the mark runs them all; the router still redirects afterwards,
	// and totp.intercept still stops the cookie for a two-factor user.
	auth.RegisterHook(authulamodels.Hook{
		Stage: authulamodels.HookAfter,
		Matcher: func(reqCtx *authulamodels.RequestContext) bool {
			success, _ := reqCtx.Values[authulamodels.ContextAuthSuccess.String()].(bool)
			return success && reqCtx.Handled && reqCtx.RedirectURL != ""
		},
		Handler: func(reqCtx *authulamodels.RequestContext) error {
			reqCtx.Handled = false
			return nil
		},
		Order: -1,
	})

	// Exchange already created a session. Enforce the role before TOTP, cookies and JWTs.
	auth.RegisterHook(authulamodels.Hook{
		Stage: authulamodels.HookAfter,
		Matcher: func(rc *authulamodels.RequestContext) bool {
			return strings.HasPrefix(rc.Path, authBasePath+"/magic-link/") && rc.Values[authulamodels.ContextAuthSuccess.String()] == true
		},
		Handler: func(rc *authulamodels.RequestContext) error {
			return restrictMagicLink(rc, users.Role, auth.CoreServices().SessionService.Delete)
		},
		Order: 0,
	})

	// Enforce OIDC auto-provisioning and email verification before
	// claimVerifiedEmail (1), totp.intercept (5), session (10) and jwt (15):
	// a refusal leaves neither a session cookie nor tokens.
	auth.RegisterHook(authulamodels.Hook{
		Stage:   authulamodels.HookAfter,
		Matcher: isOIDCSignIn,
		Handler: oidcGate{
			autoProvision:   cfg.Auth.OIDC.AutoProvision,
			requireVerified: cfg.Auth.OIDC.RequireEmailVerified,
			isNew:           created.take,
			user: func(ctx context.Context, id string) (*authulamodels.User, error) {
				return auth.CoreServices().UserService.GetByID(ctx, id)
			},
			remove: users.Purge,
			claim: func(ctx context.Context, id string) error {
				return claimVerifiedEmail(ctx, auth.CoreServices(), id)
			},
		}.hook,
		Order: 0,
	})
	auth.RegisterHook(authulamodels.Hook{
		Stage: authulamodels.HookBefore,
		Matcher: func(reqCtx *authulamodels.RequestContext) bool {
			return strings.HasSuffix(reqCtx.Path, oidcCallbackPath)
		},
		Handler: markOIDCStart,
		Order:   0,
	})

	// An OAuth sign-in proves the address. Runs before totp.intercept (5),
	// which drops the success mark for a two-factor user. OIDC claims the
	// address in oidcGate above, after deciding whether to keep the user.
	auth.RegisterHook(authulamodels.Hook{
		Stage: authulamodels.HookAfter,
		Matcher: func(reqCtx *authulamodels.RequestContext) bool {
			success, _ := reqCtx.Values[authulamodels.ContextAuthSuccess.String()].(bool)
			return success && reqCtx.Actor != nil &&
				strings.HasPrefix(reqCtx.Path, authBasePath+"/oauth2/callback/") &&
				!strings.HasSuffix(reqCtx.Path, oidcCallbackPath)
		},
		Handler: func(reqCtx *authulamodels.RequestContext) error {
			return claimVerifiedEmail(reqCtx.Request.Context(), auth.CoreServices(), reqCtx.Actor.ID)
		},
		Order: 1,
	})

	// totp.intercept answers 200, which would turn that redirect into a blank
	// page on the API.
	auth.RegisterHook(authulamodels.Hook{
		Stage: authulamodels.HookAfter,
		Matcher: func(reqCtx *authulamodels.RequestContext) bool {
			return reqCtx.RedirectURL != "" && reqCtx.ResponseStatus == http.StatusOK
		},
		Handler: redirectToTOTPStep,
		Order:   6,
	})

	// A sign-in repeated while a session is active answers from that session
	// and the jwt plugin skips minting for it, so mint here instead.
	auth.RegisterHook(authulamodels.Hook{
		Stage: authulamodels.HookAfter,
		Matcher: func(reqCtx *authulamodels.RequestContext) bool {
			skipped, _ := reqCtx.Values[authulamodels.ContextAuthIdempotentSkipTokensMint.String()].(bool)
			return skipped
		},
		Handler: issuer.issue,
		Order:   16,
	})

	// Order 20 runs after the jwt plugin's own minting hook (15).
	auth.RegisterHook(authulamodels.Hook{
		Stage:   authulamodels.HookAfter,
		Handler: addTokensToResponse,
		Order:   20,
	})

	// The activity log's sign-in entries: after the minting hooks, so the
	// token pair is already in Values for the matcher to see.
	auth.RegisterHook(authulamodels.Hook{
		Stage: authulamodels.HookAfter,
		Matcher: func(reqCtx *authulamodels.RequestContext) bool {
			access, _ := reqCtx.Values[jwtplugintypes.JWTTokenTypeAccess.String()].(string)
			if access == "" {
				return false
			}
			for _, path := range signInPaths {
				if strings.HasPrefix(reqCtx.Path, path) {
					return true
				}
			}
			return false
		},
		Handler: recordSignIn(activities),
		Order:   30,
	})

	return auth
}

func restrictMagicLink(rc *authulamodels.RequestContext, role func(context.Context, uuid.UUID) (string, error), revoke func(context.Context, string) error) error {
	ctx := rc.Request.Context()
	if rc.Actor != nil && rc.Actor.Type == authulamodels.ActorUser {
		if id, err := uuid.Parse(rc.Actor.ID); err == nil {
			if r, err := role(ctx, id); err == nil && r == constant.RoleUser {
				return nil
			}
		}
	}

	sid, _ := rc.Values[authulamodels.ContextSessionID.String()].(string)
	delete(rc.Values, authulamodels.ContextAuthSuccess.String())
	delete(rc.Values, authulamodels.ContextSessionID.String())
	delete(rc.Values, authulamodels.ContextSessionToken.String())
	rc.Actor = nil
	rc.RedirectURL = ""
	rc.SetJSONResponse(http.StatusForbidden, map[string]any{"message": "Sign-in denied"})
	rc.Handled = true
	if sid != "" {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return revoke(cleanup, sid)
	}
	return nil
}

// signInPaths are the routes that complete a sign-in. reqCtx.Path carries the
// full URL path, so these are built on authBasePath. The sign-in hook records
// an entry only for these, so a token refresh or a TOTP setup never reads as
// a sign-in.
var signInPaths = []string{
	authBasePath + "/email-password/sign-in",
	authBasePath + "/magic-link/verify",
	authBasePath + "/magic-link/exchange",
	authBasePath + "/oauth2/callback/",
	authBasePath + "/passkey/sign-in",
	authBasePath + "/totp/verify",
	authBasePath + "/totp/verify-backup-code",
}

// isSignInPath reports whether path completes a sign-in, so a 401 there is a
// failed one (see ipblock).
func isSignInPath(path string) bool {
	for _, p := range signInPaths {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// recordSignIn returns the after-hook that logs every completed sign-in. The
// matcher lets through only a request the jwt plugin minted a token pair for,
// which a successful sign-in does and a failed one doesn't. The write runs in
// the background, so a slow database never delays the sign-in itself.
func recordSignIn(activities *repositories.ActivityLogRepository) authulamodels.HookHandler {
	return func(reqCtx *authulamodels.RequestContext) error {
		if reqCtx.Actor == nil || reqCtx.Actor.Type != authulamodels.ActorUser {
			return nil
		}
		uid, err := uuid.Parse(reqCtx.Actor.ID)
		if err != nil {
			return nil
		}
		entry := models.ActivityLog{
			UserID:      &uid,
			Action:      constant.ActivityAuthSignIn,
			Description: "Signed in",
			IP:          reqCtx.ClientIP,
			UserAgent:   reqCtx.Request.Header.Get("User-Agent"),
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			activities.Record(ctx, entry)
		}()
		return nil
	}
}
