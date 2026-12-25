package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	authula "github.com/Authula/authula"
	authulamodels "github.com/Authula/authula/models"
	totpservices "github.com/Authula/authula/plugins/totp/services"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/config"
)

// fakeOAuthCallback finishes a sign-in the way Authula's OAuth2 callback does,
// without the provider: a new session, then a redirect marked as handled.
func fakeOAuthCallback(auth *authula.Auth) authulamodels.Route {
	return authulamodels.Route{
		Method: http.MethodGet,
		Path:   "/oauth2/test-callback",
		Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			reqCtx, _ := authulamodels.GetRequestContext(r.Context())
			services := auth.CoreServices()
			token, err := services.TokenService.Generate()
			if err != nil {
				reqCtx.SetJSONResponse(http.StatusInternalServerError, map[string]string{"message": err.Error()})
				return
			}
			userID := r.URL.Query().Get("user")
			session, err := services.SessionService.Create(r.Context(), userID, services.TokenService.Hash(token), nil, nil, time.Hour)
			if err != nil {
				reqCtx.SetJSONResponse(http.StatusInternalServerError, map[string]string{"message": err.Error()})
				return
			}
			reqCtx.SetActorInContext(&authulamodels.Actor{ID: userID, Type: authulamodels.ActorUser})
			reqCtx.Values[authulamodels.ContextSessionID.String()] = session.ID
			reqCtx.Values[authulamodels.ContextSessionToken.String()] = token
			reqCtx.Values[authulamodels.ContextAuthSuccess.String()] = true
			reqCtx.RedirectURL = "http://localhost:3000/sign-in?via=google"
			reqCtx.ResponseStatus = http.StatusFound
			reqCtx.Handled = true
		}),
	}
}

// testAccountSettings walks the settings pages of a signed-in user: profile,
// two-factor sign-in, then the password change, which ends every session.
// cookies returns the Set-Cookie pairs of the last answer.
func testAccountSettings(t *testing.T, call callFunc, cookies func() string, db *sql.DB, email, password string) {
	t.Helper()

	signIn := func(password string) (int, map[string]any) {
		return call(http.MethodPost, "/v1/auth/email-password/sign-in", "", map[string]string{"email": email, "password": password})
	}
	status, out := signIn(password)
	if status != http.StatusOK || out["access_token"] == nil {
		t.Fatalf("sign in: %d %v", status, out)
	}
	token := out["access_token"].(string)

	// An OAuth2 callback leaves the session cookie the web app trades for tokens.
	oauthCallback := "/v1/auth/oauth2/test-callback?user=" + out["user"].(map[string]any)["id"].(string)
	if status, out := call(http.MethodGet, oauthCallback, "", nil); status != http.StatusFound || !strings.Contains(cookies(), config.SessionCookieName+"=") {
		t.Fatalf("oauth callback: %d %v, cookies %q", status, out, cookies())
	}
	session := cookies()
	if status, out := call(http.MethodPost, "/v1/auth/token", "", nil, "Cookie", session); status != http.StatusOK || out["access_token"] == nil {
		t.Fatalf("trade the oauth session: %d %v", status, out)
	}

	// A session cookie left in the browser must not stop the real callback from
	// signing in: it would answer that session as JSON and never redirect. The
	// made-up code fails at Google or on the way there, both a 400.
	status, out = call(http.MethodGet, "/v1/auth/oauth2/authorize/google?redirect_to=http://localhost:3000/sign-in", "", nil)
	if status != http.StatusOK || out["auth_url"] == nil {
		t.Fatalf("oauth authorize: %d %v", status, out)
	}
	authURL, _ := url.Parse(out["auth_url"].(string))
	stateCookies := cookies()
	if status, out := call(http.MethodGet, "/v1/auth/oauth2/callback/google?code=bad&state="+url.QueryEscape(authURL.Query().Get("state")), "", nil, "Cookie", stateCookies+session); status != http.StatusBadGateway {
		t.Fatalf("oauth callback over a session: %d %v, want 502", status, out)
	}

	// Microsoft runs through its own routes with the same handlers and hooks.
	status, out = call(http.MethodGet, "/v1/auth/oauth2/authorize/microsoft?redirect_to=http://localhost:3000/sign-in", "", nil)
	if status != http.StatusOK || !strings.HasPrefix(fmt.Sprint(out["auth_url"]), "https://login.microsoftonline.com/common/") {
		t.Fatalf("microsoft authorize: %d %v", status, out)
	}
	authURL, _ = url.Parse(out["auth_url"].(string))
	if got := authURL.Query().Get("redirect_uri"); got != "http://localhost:8080/v1/auth/oauth2/callback/microsoft" {
		t.Fatalf("microsoft redirect_uri: %q", got)
	}
	stateCookies = cookies()
	if status, out := call(http.MethodGet, "/v1/auth/oauth2/callback/microsoft?code=bad&state="+url.QueryEscape(authURL.Query().Get("state")), "", nil, "Cookie", stateCookies+session); status != http.StatusBadGateway {
		t.Fatalf("microsoft callback with a bad code: %d %v, want 502", status, out)
	}

	if status, out := call(http.MethodGet, "/v1/me/security", token, nil); status != http.StatusOK || data(out)["has_password"] != true || data(out)["has_google"] != false || data(out)["has_microsoft"] != false || data(out)["has_oidc"] != false || data(out)["totp_enabled"] != false {
		t.Fatalf("security: %d %v", status, out)
	}

	// Sessions: the earlier sign-ins too, the caller's marked.
	// Revoking the others ends the OAuth session, so its cookie trades for nothing.
	status, out = call(http.MethodGet, "/v1/me/sessions", token, nil)
	if sessions := list(out); status != http.StatusOK || len(sessions) < 2 {
		t.Fatalf("sessions: %d %v", status, out)
	}
	current := 0
	for _, s := range list(out) {
		if s.(map[string]any)["current"] == true {
			current++
		}
	}
	if current != 1 {
		t.Fatalf("sessions: %d marked current, want 1: %v", current, out)
	}
	if status, _ := call(http.MethodDelete, "/v1/me/sessions/00000000-0000-0000-0000-000000000000", token, nil); status != http.StatusNotFound {
		t.Fatalf("revoke an unknown session: %d, want 404", status)
	}
	if status, out := call(http.MethodDelete, "/v1/me/sessions", token, nil); status != http.StatusOK {
		t.Fatalf("revoke other sessions: %d %v", status, out)
	}
	if status, _ := call(http.MethodPost, "/v1/auth/token", "", nil, "Cookie", session); status == http.StatusOK {
		t.Fatal("a revoked session still trades for tokens")
	}
	if status, out := call(http.MethodGet, "/v1/me/sessions", token, nil); status != http.StatusOK || len(list(out)) != 1 {
		t.Fatalf("sessions after revoking the others: %d %v", status, out)
	}

	// Profile: the change reaches the public mirror through Authula's hooks.
	if status, _ := call(http.MethodPatch, "/v1/me", token, map[string]string{"name": "Renamed", "image": "http://example.com/a.png"}); status != http.StatusUnprocessableEntity {
		t.Fatalf("http avatar: %d, want 422", status)
	}
	if status, out := call(http.MethodPatch, "/v1/me", token, map[string]string{"name": "Renamed", "image": "https://example.com/a.png"}); status != http.StatusOK || data(out)["name"] != "Renamed" {
		t.Fatalf("update profile: %d %v", status, out)
	}
	var name, image string
	if err := db.QueryRow(`SELECT name, image FROM public.users WHERE email = $1`, email).Scan(&name, &image); err != nil || name != "Renamed" || image != "https://example.com/a.png" {
		t.Fatalf("mirror after update: %q %q %v", name, image, err)
	}
	// The timezone is checked against the zone database and kept in the
	// user's metadata; leaving it out keeps it.
	if status, _ := call(http.MethodPatch, "/v1/me", token, map[string]string{"name": "Renamed", "timezone": "Mars/Olympus"}); status != http.StatusBadRequest {
		t.Fatalf("unknown timezone: %d, want 400", status)
	}
	if status, out := call(http.MethodPatch, "/v1/me", token, map[string]string{"name": "Renamed", "timezone": "Asia/Jakarta"}); status != http.StatusOK || data(out)["metadata"].(map[string]any)["timezone"] != "Asia/Jakarta" {
		t.Fatalf("set timezone: %d %v", status, out)
	}
	if _, out := call(http.MethodPatch, "/v1/me", token, map[string]string{"name": "Renamed again"}); data(out)["metadata"].(map[string]any)["timezone"] != "Asia/Jakarta" {
		t.Fatalf("a profile save without a timezone dropped it: %v", data(out))
	}
	// A preference leaves the avatar and the timezone alone, and a profile save leaves it.
	if status, _ := call(http.MethodPatch, "/v1/me", token, map[string]string{"name": "Renamed again", "image": "https://example.com/a.png"}); status != http.StatusOK {
		t.Fatalf("set avatar: %d", status)
	}
	if status, out := call(http.MethodPatch, "/v1/me/preferences", token, map[string]any{"split_inbox": true}); status != http.StatusOK || data(out)["metadata"].(map[string]any)["split_inbox"] != true || data(out)["metadata"].(map[string]any)["timezone"] != "Asia/Jakarta" || data(out)["image"] != "https://example.com/a.png" {
		t.Fatalf("set split inbox: %d %v", status, out)
	}
	if _, out := call(http.MethodPatch, "/v1/me", token, map[string]string{"name": "Renamed again"}); data(out)["metadata"].(map[string]any)["split_inbox"] != true {
		t.Fatalf("a profile save dropped split inbox: %v", data(out))
	}

	// Two-factor: enabling takes the password, then waits for a first code,
	// so a botched scan locks no one out.
	for _, body := range []map[string]any{{}, {"password": "wrong-password"}} {
		if status, out := call(http.MethodPost, "/v1/auth/totp/enable", token, body); status != http.StatusBadRequest {
			t.Fatalf("enable totp with %v: %d %v, want 400", body, status, out)
		}
	}
	status, out = call(http.MethodPost, "/v1/auth/totp/enable", token, map[string]any{"password": password})
	if status != http.StatusOK || out["totp_uri"] == nil || len(out["backup_codes"].([]any)) == 0 {
		t.Fatalf("enable totp: %d %v", status, out)
	}
	pending := cookies()
	uri, _ := url.Parse(out["totp_uri"].(string))
	backupCode := out["backup_codes"].([]any)[0].(string)
	secondBackupCode := out["backup_codes"].([]any)[1].(string)
	code, err := totpservices.NewTOTPService(6, 30).GenerateCode(uri.Query().Get("secret"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if status, out := call(http.MethodGet, "/v1/me/security", token, nil); status != http.StatusOK || data(out)["totp_enabled"] != false {
		t.Fatalf("totp before the first code: %d %v", status, out)
	}
	if status, _ := call(http.MethodPost, "/v1/auth/totp/verify", "", map[string]string{"code": "000000"}, "Cookie", pending); status != http.StatusUnauthorized {
		t.Fatalf("wrong first code: %d, want 401", status)
	}
	if status, out := call(http.MethodPost, "/v1/auth/totp/verify", "", map[string]string{"code": code}, "Cookie", pending); status != http.StatusOK || out["access_token"] == nil {
		t.Fatalf("confirm totp: %d %v", status, out)
	}
	if status, out := call(http.MethodGet, "/v1/me/security", token, nil); status != http.StatusOK || data(out)["totp_enabled"] != true {
		t.Fatalf("totp after the first code: %d %v", status, out)
	}

	// An OAuth2 callback goes no further than the second step either.
	if status, out := call(http.MethodGet, oauthCallback, "", nil); status != http.StatusFound || strings.Contains(cookies(), config.SessionCookieName+"=") {
		t.Fatalf("oauth callback with totp: %d %v, cookies %q", status, out, cookies())
	}
	// The code from its pending cookie finishes the sign-in, without /token.
	if status, out := call(http.MethodPost, "/v1/auth/totp/verify-backup-code", "", map[string]any{"code": secondBackupCode}, "Cookie", cookies()); status != http.StatusOK || out["access_token"] == nil {
		t.Fatalf("backup code after oauth: %d %v", status, out)
	}

	// Now a password alone gets no tokens, only the second step.
	status, out = signIn(password)
	if status != http.StatusOK || out["totp_redirect"] != true || out["access_token"] != nil {
		t.Fatalf("sign in with totp: %d %v", status, out)
	}
	pending = cookies()
	if status, out := call(http.MethodPost, "/v1/auth/totp/verify-backup-code", "", map[string]any{"code": backupCode}, "Cookie", pending); status != http.StatusOK || out["access_token"] == nil {
		t.Fatalf("backup code: %d %v", status, out)
	}

	// Password: the current one is checked, and the change ends every session.
	if status, _ := call(http.MethodPut, "/v1/me/password", token, map[string]string{"current_password": "wrong-password", "new_password": "a-new-password"}); status != http.StatusBadRequest {
		t.Fatalf("wrong current password: %d, want 400", status)
	}
	if status, _ := call(http.MethodPut, "/v1/me/password", token, map[string]string{"current_password": password, "new_password": "short"}); status != http.StatusBadRequest {
		t.Fatalf("short new password: %d, want 400", status)
	}
	// An API key made before the change, which the change must revoke.
	_, out = call(http.MethodPost, "/v1/me/api-keys", token, map[string]any{"name": "Before the change"})
	key, _ := data(out)["key"].(string)
	if status, _ := mcpRPC(call, key, "tools/list", nil); status != http.StatusOK {
		t.Fatalf("new key on /mcp: %d, want 200", status)
	}
	// A passkey too, which signs in past the two-factor step until the change.
	passkey := registerPasskey(t, call, token, password)
	if status, _, _ := passkeySignIn(t, call, passkey, true); status != http.StatusOK {
		t.Fatalf("passkey before the change: %d, want 200", status)
	}
	if status, out := call(http.MethodPut, "/v1/me/password", token, map[string]string{"current_password": password, "new_password": "a-new-password"}); status != http.StatusOK {
		t.Fatalf("change password: %d %v", status, out)
	}
	if status, _, _ := passkeySignIn(t, call, passkey, true); status != http.StatusUnauthorized {
		t.Fatalf("passkey after the change: %d, want 401", status)
	}
	if status, _ := mcpRPC(call, key, "tools/list", nil); status != http.StatusUnauthorized {
		t.Fatalf("API key after the change: %d, want 401", status)
	}
	if status, _ := call(http.MethodGet, "/v1/me/security", token, nil); status != http.StatusUnauthorized {
		t.Fatalf("old token after the change: %d, want 401", status)
	}
	if status, _ := signIn(password); status != http.StatusUnauthorized {
		t.Fatalf("old password after the change: %d, want 401", status)
	}
	if status, out := signIn("a-new-password"); status != http.StatusOK || out["totp_redirect"] != true {
		t.Fatalf("new password: %d %v", status, out)
	}
}

// testDeleteAccount walks DELETE /v1/me: the typed email must be the
// caller's own, the app refuses to remove the last super user, and a real
// deletion takes the account's keys, sessions, workspace and app rows with it.
func testDeleteAccount(t *testing.T, call callFunc, application *app.Application, db *sql.DB, superToken, superEmail string) {
	t.Helper()
	ctx := context.Background()

	const (
		email    = "doomed@example.com"
		password = "doomed-password"
	)
	services := application.Auth.CoreServices()
	user, err := services.UserService.Create(ctx, "Doomed User", email, true, nil, nil)
	if err != nil {
		t.Fatalf("create the doomed user: %v", err)
	}
	hash, err := services.PasswordService.Hash(password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := services.AccountService.Create(ctx, user.ID, email, authulamodels.AuthProviderEmail.String(), &hash); err != nil {
		t.Fatal(err)
	}

	status, out := call(http.MethodPost, "/v1/auth/email-password/sign-in", "", map[string]string{"email": email, "password": password})
	if status != http.StatusOK || out["access_token"] == nil {
		t.Fatalf("doomed sign in: %d %v", status, out)
	}
	token := out["access_token"].(string)

	// A key would outlive the account if the purge forgot it.
	_, out = call(http.MethodPost, "/v1/me/api-keys", token, map[string]any{"name": "Doomed key"})
	key, _ := data(out)["key"].(string)
	if status, _ := mcpRPC(call, key, "tools/list", nil); status != http.StatusOK {
		t.Fatalf("doomed key on /mcp: %d, want 200", status)
	}

	// The confirmation is the account's own address, not any address.
	if status, _ := call(http.MethodDelete, "/v1/me", token, map[string]string{"email": "someone@example.com"}); status != http.StatusBadRequest {
		t.Fatalf("delete with the wrong email: %d, want 400", status)
	}
	if status, _ := call(http.MethodDelete, "/v1/me", token, map[string]string{}); status != http.StatusUnprocessableEntity {
		t.Fatalf("delete without an email: %d, want 422", status)
	}

	// The only super user would leave the platform without one.
	if status, out := call(http.MethodDelete, "/v1/me", superToken, map[string]string{"email": superEmail}); status != http.StatusConflict {
		t.Fatalf("delete the last super user: %d %v, want 409", status, out)
	}

	// A job application they drafted in an organization that outlives them.
	if _, err := db.Exec(`
		WITH org AS (INSERT INTO organizations (name) VALUES ('Outlives Doomed') RETURNING id),
		account AS (
			INSERT INTO email_accounts (organization_id, provider, label, email, imap_host, imap_port, smtp_host, smtp_port, username, password)
			SELECT id, 'gmail', 'Shared', 'shared@example.com', 'h', 1, 'h', 1, 'shared', '' FROM org RETURNING id, organization_id)
		INSERT INTO agent_drafts (organization_id, email_account_id, "to", subject, text, created_by)
		SELECT organization_id, id, '[]', 'Doomed application', 'From my CV', $1 FROM account`, user.ID); err != nil {
		t.Fatalf("seed the application: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO resumes (id, user_id, name, content, file_name, content_type, file)
		VALUES (gen_random_uuid(), $1, 'Doomed CV', 'Go', 'cv.pdf', 'application/pdf', '')`, user.ID); err != nil {
		t.Fatalf("seed the CV: %v", err)
	}

	if status, out := call(http.MethodDelete, "/v1/me", token, map[string]string{"email": strings.ToUpper(email)}); status != http.StatusOK {
		t.Fatalf("delete the account: %d %v", status, out)
	}

	// The token, the key and the password are all gone with it.
	if status, _ := call(http.MethodGet, "/v1/me/security", token, nil); status != http.StatusUnauthorized {
		t.Fatalf("token after the deletion: %d, want 401", status)
	}
	if status, _ := mcpRPC(call, key, "tools/list", nil); status != http.StatusUnauthorized {
		t.Fatalf("API key after the deletion: %d, want 401", status)
	}
	if status, _ := call(http.MethodPost, "/v1/auth/email-password/sign-in", "", map[string]string{"email": email, "password": password}); status != http.StatusUnauthorized {
		t.Fatalf("sign in after the deletion: %d, want 401", status)
	}

	// Nothing of the account is left in either schema, and the workspace it
	// owned went with it.
	for _, q := range []struct {
		name  string
		query string
		arg   any
	}{
		{"mirror user", `SELECT count(*) FROM public.users WHERE email = $1`, email},
		{"authula user", `SELECT count(*) FROM authula.users WHERE email = $1`, email},
		{"job application", `SELECT count(*) FROM agent_drafts WHERE subject = $1`, "Doomed application"},
		{"CV", `SELECT count(*) FROM resumes WHERE name = $1`, "Doomed CV"},
		{"workspace", `SELECT count(*) FROM organizations WHERE name = $1`, "Doomed User's Workspace"},
	} {
		var n int
		if err := db.QueryRow(q.query, q.arg).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s after the deletion: %d, err=%v", q.name, n, err)
		}
	}
}
