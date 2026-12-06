package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	authulamodels "github.com/Authula/authula/models"
	"github.com/gofiber/fiber/v3"

	"montara-mail-agent/server/internal/app"
	"montara-mail-agent/server/internal/config"
	"montara-mail-agent/server/internal/ipblock"
	"montara-mail-agent/server/internal/lib"
	"montara-mail-agent/server/internal/lib/constant"
	"montara-mail-agent/server/internal/repositories"
	"montara-mail-agent/server/internal/seeders"
)

// TestIntegration runs the boot sequence and the auth flow against a real
// PostgreSQL 18. It needs TEST_DB_DSN, pointing at a database it may wipe:
//
//	TEST_DB_DSN=postgres://postgres:postgres@localhost:5432/montara_mail_agent_test?sslmode=disable go test ./cmd/api
func TestIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN not set")
	}

	const (
		superEmail = "admin@example.com"
		superPass  = "super-user-password"
		userEmail  = "user@example.com"
		userPass   = "plain-user-password"
	)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		App: config.ConfigApp{
			Env:    config.EnvDevelopment,
			Port:   8080,
			Name:   "montara-mail-agent-test",
			Secret: "0123456789abcdef0123456789abcdef",
			// Fiber's test connection comes from 0.0.0.0; trusting it lets the
			// test send X-Forwarded-For the way a reverse proxy would.
			TrustedProxies: "0.0.0.0",
			// The flow makes more model and mail-server calls than one
			// minute's budget allows; the rate-limit check sends its own
			// X-Forwarded-For, so it is still counted.
			RateLimitExemptIPs: "0.0.0.0",
			// Authula refuses an OAuth redirect_to outside the trusted origins.
			CORSAllowedOrigins: "http://localhost:3000",
		},
		DB: config.ConfigDB{DSN: dsn, MaxOpenConns: 5, MaxIdleConns: 5},
		Auth: config.ConfigAuth{
			BaseURL:      "http://localhost:8080",
			EmailFrom:    "noreply@example.com",
			ResendAPIKey: "re_test",
			// Turns the OAuth2 routes on; no test finishes a real Google sign-in.
			GoogleClientID:        "test-client",
			GoogleClientSecret:    "test-secret",
			MicrosoftClientID:     "test-client",
			MicrosoftClientSecret: "test-secret",
		},
		BorderPay: config.ConfigBorderPay{WebhookToken: "bpt_test"},
	}

	// Start from nothing; this also runs every down migration.
	migrateDB, err := lib.OpenDB(dsn)
	if err != nil {
		t.Fatal(err)
	}
	m, err := lib.NewMigrator(migrateDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Version(); err == nil {
		if err := m.Down(); err != nil {
			t.Fatalf("down: %v", err)
		}
	}
	m.Close()

	if err := migrateUp(&cfg.DB, logger); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	db, err := connectDB(&cfg.DB)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repos := repositories.New(db)
	mirror := mirrorUser(&repos.User)
	passkeys, err := newPasskeys(cfg, &repos.Passkey)
	if err != nil {
		t.Fatal(err)
	}
	auth := newAuth(cfg, mirror, personalOrganization(&repos.Organization, logger), &repos.User, &repos.ActivityLog, passkeys, logger)
	auth.RegisterRoute(fakeOAuthCallback(auth))
	defer auth.CloseSystems()
	defer auth.ClosePlugins()

	ctx := context.Background()
	superUser := seeders.SuperUserSeeder{
		DB:         db,
		Auth:       auth.CoreServices(),
		Promote:    promoteSuperUser(&repos.User, mirror),
		RevokeKeys: func(ctx context.Context, userID string) error { return revokeCredentials(ctx, auth, passkeys, userID) },
		Email:      superEmail,
		Password:   "the-first-password",
	}
	// Twice: seeding must be repeatable.
	for range 2 {
		if err := seedAll(db, superUser, logger); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	// The quota tests spend past a small allowance: shrink the seeded plans'
	// weekly_tokens to test-sized numbers before the application loads the
	// catalog.
	for _, p := range []struct {
		code   string
		tokens int64
	}{{"free", 1000}, {"pro_monthly", 10_000}, {"pro_yearly", 10_000}} {
		if _, err := db.Exec(`UPDATE plans SET weekly_tokens = $2 WHERE code = $1`, p.code, p.tokens); err != nil {
			t.Fatalf("shrink plan limits: %v", err)
		}
	}

	// A plain user, created the way a verified sign-up ends up.
	services := auth.CoreServices()
	user, err := services.UserService.Create(ctx, "Plain User", userEmail, true, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := services.PasswordService.Hash(userPass)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := services.AccountService.Create(ctx, user.ID, userEmail, authulamodels.AuthProviderEmail.String(), &hash); err != nil {
		t.Fatal(err)
	}

	// Authula's tables live in their own schema, and the mirror follows them.
	var authUsers int
	if err := db.QueryRow(`SELECT count(*) FROM authula.users`).Scan(&authUsers); err != nil || authUsers != 2 {
		t.Fatalf("authula.users: count=%d err=%v", authUsers, err)
	}
	roles := map[string]string{}
	rows, err := db.Query(`SELECT email, role FROM public.users`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var email, role string
		if err := rows.Scan(&email, &role); err != nil {
			t.Fatal(err)
		}
		roles[email] = role
	}
	rows.Close()
	if roles[superEmail] != constant.RoleSuperUser || roles[userEmail] != constant.RoleUser || len(roles) != 2 {
		t.Fatalf("public.users roles = %v", roles)
	}

	// Reconcile restores a mirror row that went missing and keeps the roles.
	if _, err := db.Exec(`DELETE FROM public.users WHERE email = $1`, userEmail); err != nil {
		t.Fatal(err)
	}
	if err := repos.User.Reconcile(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	var role string
	if err := db.QueryRow(`SELECT role FROM public.users WHERE email = $1`, superEmail).Scan(&role); err != nil || role != constant.RoleSuperUser {
		t.Fatalf("super user role after reconcile: %q err=%v", role, err)
	}
	if err := db.QueryRow(`SELECT role FROM public.users WHERE email = $1`, userEmail).Scan(&role); err != nil || role != constant.RoleUser {
		t.Fatalf("plain user after reconcile: %q err=%v", role, err)
	}
	// The mirror-row drill above cascades the user's memberships away (the
	// FK is ON DELETE CASCADE); the drill is not the subject, so the deleted
	// membership is put back the way real data would carry it.
	if _, err := db.Exec(`
		INSERT INTO organization_members (organization_id, user_id, role)
		SELECT o.id, u.id, $2
		FROM organizations o JOIN public.users u ON u.email = $1
		WHERE o.name = $3 AND NOT EXISTS (
			SELECT 1 FROM organization_members m
			WHERE m.organization_id = o.id AND m.user_id = u.id)`,
		userEmail, constant.MemberRoleOwner, "Plain User's Workspace",
	); err != nil {
		t.Fatalf("restore the workspace membership: %v", err)
	}

	// Changing SUPER_USER's password resets the account on the next seed.
	superUser.Password = superPass
	if err := superUser.Seed(); err != nil {
		t.Fatalf("reseed: %v", err)
	}

	secrets, err := lib.NewSecretBox(cfg.App.Secret)
	if err != nil {
		t.Fatal(err)
	}
	// No fallback model at first: AI requests answer 503 until one is set.
	application := &app.Application{Config: cfg, Logger: logger, DB: db, Repositories: repos, Auth: auth, Secrets: secrets, Passkeys: passkeys, HTTPClient: outboundClient(false)}
	if err := application.ReloadPlans(context.Background()); err != nil {
		t.Fatalf("reload plans: %v", err)
	}
	server, err := newServer(application)
	if err != nil {
		t.Fatal(err)
	}

	// cookies holds the Set-Cookie pairs of the last answer.
	var cookies string

	// call sends one request and decodes the JSON answer.
	call := func(method, path, token string, body any, headers ...string) (int, map[string]any) {
		t.Helper()
		var payload io.Reader
		// A []byte body goes as is (a multipart form, with its Content-Type
		// passed in headers); anything else as JSON.
		if raw, ok := body.([]byte); ok {
			payload = bytes.NewReader(raw)
		} else if body != nil {
			raw, _ := json.Marshal(body)
			payload = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, payload)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		resp, err := server.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		cookies = ""
		for _, c := range resp.Cookies() {
			cookies += c.Name + "=" + c.Value + "; "
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// callStream sends one request and returns the raw body: the agent's
	// server-sent events wear no JSON envelope.
	callStream := func(method, path, token string, body any) (int, string) {
		t.Helper()
		var payload io.Reader
		if raw, ok := body.([]byte); ok {
			payload = bytes.NewReader(raw)
		} else if body != nil {
			raw, _ := json.Marshal(body)
			payload = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, payload)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := server.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}

	signIn := func(email, password string) map[string]any {
		t.Helper()
		status, out := call(http.MethodPost, "/api/v1/auth/email-password/sign-in", "", map[string]string{"email": email, "password": password})
		if status != http.StatusOK {
			t.Fatalf("sign in %s: %d %v", email, status, out)
		}
		for _, key := range []string{"user", "session", "access_token", "refresh_token", "expires_at", "expires_in"} {
			if out[key] == nil {
				t.Fatalf("sign in %s: no %q in %v", email, key, out)
			}
		}
		return out
	}

	if status, _ := call(http.MethodPost, "/api/v1/auth/email-password/sign-in", "", map[string]string{"email": superEmail, "password": "the-first-password"}); status == http.StatusOK {
		t.Fatal("the replaced super user password still signs in")
	}
	super := signIn(superEmail, superPass)
	superToken := super["access_token"].(string)
	superCookie := cookies
	if superCookie == "" {
		t.Fatal("sign in set no session cookie")
	}

	// A session without tokens can get a pair: by signing in again, or from
	// POST /token with the session cookie.
	if status, out := call(http.MethodPost, "/api/v1/auth/email-password/sign-in", "", map[string]string{"email": superEmail, "password": superPass}, "Cookie", superCookie); status != http.StatusOK || out["access_token"] == nil || out["refresh_token"] == nil {
		t.Fatalf("repeated sign in: %d %v", status, out)
	}
	status, out := call(http.MethodPost, "/api/v1/auth/token", "", nil, "Cookie", superCookie)
	if status != http.StatusOK || out["access_token"] == nil || out["refresh_token"] == nil || out["expires_in"] == nil {
		t.Fatalf("token with the cookie: %d %v", status, out)
	}
	if status, out := call(http.MethodPost, "/api/v1/auth/token/refresh", "", map[string]any{"refresh_token": out["refresh_token"]}); status != http.StatusOK {
		t.Fatalf("refresh of an issued token: %d %v", status, out)
	}
	// An access token cannot mint new pairs, or a stolen one would outlive its 15 minutes.
	if status, _ := call(http.MethodPost, "/api/v1/auth/token", superToken, nil); status != http.StatusUnauthorized {
		t.Fatalf("token with a bearer only: %d, want 401", status)
	}
	if status, _ := call(http.MethodPost, "/api/v1/auth/token", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("token without a session: %d, want 401", status)
	}

	// Signing up does not sign in, and an unverified address cannot sign in:
	// otherwise anyone could hold a session for someone else's email.
	const strangerEmail = "stranger@example.com"
	status, out = call(http.MethodPost, "/api/v1/auth/email-password/sign-up", "", map[string]string{"name": "Stranger", "email": strangerEmail, "password": "stranger-password"})
	if status != http.StatusCreated || out["access_token"] != nil || cookies != "" {
		t.Fatalf("sign up: %d %v, cookies %q; want 201 without a session", status, out, cookies)
	}
	if status, out := call(http.MethodPost, "/api/v1/auth/email-password/sign-in", "", map[string]string{"email": strangerEmail, "password": "stranger-password"}); status != http.StatusUnauthorized {
		t.Fatalf("unverified sign in: %d %v, want 401", status, out)
	}
	// The real owner then signs in with Google or Microsoft: the stranger's
	// password must not come to life with the verified address.
	var strangerID string
	if err := db.QueryRow(`SELECT id FROM authula.users WHERE email = $1`, strangerEmail).Scan(&strangerID); err != nil {
		t.Fatal(err)
	}
	if err := claimVerifiedEmail(context.Background(), auth.CoreServices(), strangerID); err != nil {
		t.Fatal(err)
	}
	var verified bool
	if err := db.QueryRow(`SELECT email_verified FROM authula.users WHERE id = $1`, strangerID).Scan(&verified); err != nil || !verified {
		t.Fatalf("claimed address: verified %v, err %v", verified, err)
	}
	if status, out := call(http.MethodPost, "/api/v1/auth/email-password/sign-in", "", map[string]string{"email": strangerEmail, "password": "stranger-password"}); status != http.StatusUnauthorized {
		t.Fatalf("planted password after an oauth sign-in: %d %v, want 401", status, out)
	}
	userToken := signIn(userEmail, userPass)["access_token"].(string)

	if status, out := call(http.MethodGet, "/health", "", nil); status != http.StatusOK {
		t.Fatalf("health: %d %v", status, out)
	}
	// Both sign-in clients are set and no mailbox one is: the web app hides
	// the mailbox OAuth buttons.
	if status, out := call(http.MethodGet, "/api/v1/oauth-providers", "", nil); status != http.StatusOK ||
		fmt.Sprint(out["data"]) != "map[mailbox:[] sign_in:[google microsoft]]" {
		t.Fatalf("oauth providers: %d %v", status, out)
	}
	if status, out := call(http.MethodGet, "/api/v1/auth/me", superToken, nil); status != http.StatusOK {
		t.Fatalf("me with bearer: %d %v", status, out)
	}
	if status, out := call(http.MethodPost, "/api/v1/auth/token/refresh", "", map[string]any{"refresh_token": super["refresh_token"]}); status != http.StatusOK || out["access_token"] == nil {
		t.Fatalf("refresh: %d %v", status, out)
	}

	// Organizations: every signed-in user creates their own and sees only those.
	organization := map[string]string{"name": "Integration"}
	if status, _ := call(http.MethodPost, "/api/v1/organizations", "", organization); status != http.StatusUnauthorized {
		t.Fatalf("create without auth: %d, want 401", status)
	}
	if status, _ := call(http.MethodGet, "/api/v1/organizations", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("list without auth: %d, want 401", status)
	}
	status, out = call(http.MethodPost, "/api/v1/organizations", userToken, map[string]string{"name": "User Org"})
	if status != http.StatusCreated {
		t.Fatalf("create as plain user: %d %v", status, out)
	}
	userOrg := out["data"].(map[string]any)["id"].(string)
	status, out = call(http.MethodPost, "/api/v1/organizations", superToken, organization)
	if status != http.StatusCreated {
		t.Fatalf("create as super user: %d %v", status, out)
	}
	superOrg := out["data"].(map[string]any)["id"].(string)

	// Every user signs up into a workspace of their own, so the plain user's
	// list carries the workspace and User Org, and never the super user's.
	status, out = call(http.MethodGet, "/api/v1/organizations", userToken, nil)
	if status != http.StatusOK || len(out["data"].([]any)) != 2 {
		t.Fatalf("plain user lists only their organizations: %d %v", status, out)
	}
	for _, item := range out["data"].([]any) {
		if item.(map[string]any)["id"] == superOrg {
			t.Fatal("a plain user's list leaked another user's organization")
		}
	}
	// The super user sees every organization; member=1 limits even the super
	// user to their own memberships.
	if status, out := call(http.MethodGet, "/api/v1/organizations", superToken, nil); status != http.StatusOK || len(out["data"].([]any)) != 5 {
		t.Fatalf("super user lists all: %d %v", status, out)
	}
	if status, out := call(http.MethodGet, "/api/v1/organizations?member=1", superToken, nil); status != http.StatusOK || len(out["data"].([]any)) != 2 {
		t.Fatalf("member=1 lists only memberships: %d %v", status, out)
	}
	if status, out := call(http.MethodGet, "/api/v1/organizations?search=Integration", superToken, nil); status != http.StatusOK || len(out["data"].([]any)) != 1 {
		t.Fatalf("list: %d %v", status, out)
	}
	for _, req := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/organizations/" + superOrg},
		{http.MethodPut, "/api/v1/organizations/" + superOrg},
		{http.MethodGet, "/api/v1/organizations/" + superOrg + "/stats"},
		{http.MethodGet, "/api/v1/organizations/" + superOrg + "/email-accounts"},
		{http.MethodGet, "/api/v1/organizations/" + superOrg + "/llm-provider"},
		{http.MethodGet, "/api/v1/organizations/" + superOrg + "/activity-logs"},
		{http.MethodGet, "/api/v1/organizations/" + superOrg + "/mcp-servers"},
		{http.MethodGet, "/api/v1/organizations/" + superOrg + "/agent-bots"},
		{http.MethodGet, "/api/v1/organizations/" + superOrg + "/skills"},
		{http.MethodPut, "/api/v1/organizations/" + superOrg + "/restore"},
		{http.MethodDelete, "/api/v1/organizations/" + superOrg + "/force"},
	} {
		if status, _ := call(req.method, req.path, userToken, organization); status != http.StatusNotFound {
			t.Fatalf("%s %s by a non-member: %d, want 404", req.method, req.path, status)
		}
	}
	if status, out := call(http.MethodPut, "/api/v1/organizations/"+userOrg, userToken, map[string]string{"name": "Renamed"}); status != http.StatusOK {
		t.Fatalf("owner renames: %d %v", status, out)
	}
	if status, out := call(http.MethodGet, "/api/v1/organizations/"+userOrg, superToken, nil); status != http.StatusOK {
		t.Fatalf("super user reads any organization: %d %v", status, out)
	}

	// Idempotent create: the same key replays the first answer instead of
	// inserting a second row, and the reply is marked as replayed.
	const idempotencyKey = "8e03978e-40d5-43e8-bc93-6894a57f9324"
	retried := map[string]string{"name": "Retried"}
	firstStatus, firstOut := call(http.MethodPost, "/api/v1/organizations", superToken, retried, "X-Idempotency-Key", idempotencyKey)
	if firstStatus != http.StatusCreated {
		t.Fatalf("idempotent create: %d %v", firstStatus, firstOut)
	}
	retryStatus, retryOut := call(http.MethodPost, "/api/v1/organizations", superToken, retried, "X-Idempotency-Key", idempotencyKey)
	if retryStatus != firstStatus || retryOut["data"].(map[string]any)["id"] != firstOut["data"].(map[string]any)["id"] {
		t.Fatalf("idempotent retry: %d %v, want the first answer %v", retryStatus, retryOut, firstOut)
	}
	if status, out := call(http.MethodGet, "/api/v1/organizations?search=Retried", superToken, nil); status != http.StatusOK || len(out["data"].([]any)) != 1 {
		t.Fatalf("the retry inserted a second row: %d %v", status, out)
	}
	// A malformed key is refused before the write is attempted.
	if status, _ := call(http.MethodPost, "/api/v1/organizations", superToken, map[string]string{"name": "Bad"}, "X-Idempotency-Key", "not-a-uuid"); status != http.StatusBadRequest {
		t.Fatalf("malformed idempotency key: %d, want 400", status)
	}

	// A browser request from another site is refused before it is authenticated.
	if status, _ := call(http.MethodPost, "/api/v1/organizations", superToken, organization, "Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example"); status != http.StatusForbidden {
		t.Fatalf("cross-site create: %d, want 403", status)
	}

	testMailFlow(t, call, application, userToken, userOrg, superOrg)
	testTokenQuota(t, call, application, db, userToken, superToken, userOrg)
	testBilling(t, call, application, db, userToken, userOrg)
	testIMAPSync(t, application, userOrg)
	testAgentFlow(t, call, callStream, application, userToken, userOrg)
	testAgentDrafts(t, call, application, userToken, userOrg)
	testLLMProviderScope(t, call, application, userToken, superToken, userOrg)
	testMCPServers(t, call, callStream, application, userToken, superToken, userOrg)
	testActivityLogs(t, call, userToken, superToken, userOrg, superOrg, userEmail)
	testEmailAccountTransfer(t, call, application, db, userToken, userOrg, superToken, superOrg)
	testMCPEndpoint(t, call, server, application, userToken, superToken, userOrg, superOrg)
	testIPBlocks(t, call, userToken, superToken)
	testOAuthFinish(t, call, application, userToken, userOrg)
	testPasskeys(t, call, userToken, userPass)
	testRecentSignIn(t, call, func() string { return cookies }, auth, db)
	testAccountSettings(t, call, func() string { return cookies }, db, userEmail, userPass)
	testDeleteAccount(t, call, application, db, superToken, superEmail)

	// Signing out revokes the access token.
	if status, out := call(http.MethodPost, "/api/v1/auth/sign-out", superToken, map[string]any{}); status != http.StatusOK {
		t.Fatalf("sign out: %d %v", status, out)
	}
	if status, _ := call(http.MethodPost, "/api/v1/organizations", superToken, organization); status != http.StatusUnauthorized {
		t.Fatalf("create after sign out: %d, want 401", status)
	}

	// Rotating SUPER_USER ends the sessions opened with the old password,
	// and the passkeys added with it.
	superToken = signIn(superEmail, superPass)["access_token"].(string)
	superCookie = cookies
	superPasskey := registerPasskey(t, call, superToken, superPass)
	superUser.Password = "the-rotated-password"
	if err := superUser.Seed(); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if status, _, _ := passkeySignIn(t, call, superPasskey, true); status != http.StatusUnauthorized {
		t.Fatalf("super user passkey after rotation: %d, want 401", status)
	}
	for _, headers := range [][]string{{"Cookie", superCookie}, {"Authorization", "Bearer " + superToken}} {
		if status, _ := call(http.MethodGet, "/api/v1/auth/me", "", nil, headers...); status != http.StatusUnauthorized {
			t.Fatalf("me with %s after rotation: %d, want 401", headers[0], status)
		}
	}

	// Behind a proxy the limits key on the client the proxy saw, not on the
	// header prefix the client chose, so changing it resets nothing: the rate
	// limit counts every request...
	status = 0
	for i := range authRateLimit + 1 {
		status, _ = call(http.MethodGet, "/api/v1/auth/me", "", nil, "X-Forwarded-For", fmt.Sprintf("10.0.0.%d, 198.51.100.9", i))
	}
	if status != http.StatusTooManyRequests {
		t.Fatalf("%d requests with spoofed prefixes: last %d, want 429", authRateLimit+1, status)
	}
	// ...and failed sign-ins block the client before the rate limit would.
	for i := range ipblock.FailedSignInLimit + 1 {
		status, _ = call(http.MethodPost, "/api/v1/auth/email-password/sign-in", "", map[string]string{"email": "nobody@example.com", "password": "wrong-password"},
			"X-Forwarded-For", fmt.Sprintf("10.0.0.%d, 203.0.113.9", i))
	}
	if status != http.StatusForbidden {
		t.Fatalf("%d failed sign-ins with spoofed prefixes: last %d, want 403", ipblock.FailedSignInLimit+1, status)
	}
}
