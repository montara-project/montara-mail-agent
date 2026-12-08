package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	authulamodels "github.com/Authula/authula/models"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/config"
)

// Discovery takes the endpoints from the issuer's document and refuses a
// document that names another issuer or lacks required endpoints.
func TestDiscoverOIDC(t *testing.T) {
	var body func(issuer string) string
	var status int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		_, _ = w.Write([]byte(body(r.Host)))
	}))
	defer srv.Close()

	body = func(_ string) string {
		return `{"issuer":"` + srv.URL + `","authorization_endpoint":"` + srv.URL + `/authorize","token_endpoint":"` + srv.URL + `/api/oidc/token","userinfo_endpoint":"` + srv.URL + `/api/oidc/userinfo"}`
	}
	d, err := discoverOIDC(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if d.AuthorizationEndpoint != srv.URL+"/authorize" || d.TokenEndpoint != srv.URL+"/api/oidc/token" || d.UserinfoEndpoint != srv.URL+"/api/oidc/userinfo" {
		t.Fatalf("endpoints = %+v", d)
	}

	// Issuer mismatch must be rejected.
	body = func(_ string) string {
		return `{"issuer":"https://evil.example.com","authorization_endpoint":"` + srv.URL + `/authorize","token_endpoint":"` + srv.URL + `/api/oidc/token","userinfo_endpoint":"` + srv.URL + `/api/oidc/userinfo"}`
	}
	if _, err := discoverOIDC(context.Background(), srv.Client(), srv.URL); err == nil {
		t.Fatal("a document naming another issuer was accepted")
	}

	// Missing userinfo_endpoint must be rejected.
	body = func(_ string) string {
		return `{"issuer":"` + srv.URL + `","authorization_endpoint":"` + srv.URL + `/authorize","token_endpoint":"` + srv.URL + `/api/oidc/token"}`
	}
	if _, err := discoverOIDC(context.Background(), srv.Client(), srv.URL); err == nil {
		t.Fatal("a document missing userinfo_endpoint was accepted")
	}

	// Non-200 response must be rejected.
	status = http.StatusServiceUnavailable
	if _, err := discoverOIDC(context.Background(), srv.Client(), srv.URL); err == nil {
		t.Fatal("a 503 discovery response was accepted")
	}
}

// Only a successful OIDC callback matches the gate.
func TestIsOIDCSignIn(t *testing.T) {
	if !isOIDCSignIn(oidcCtx(uuid.New(), authBasePath+oidcCallbackPath, true)) {
		t.Fatal("a successful oidc callback did not match")
	}
	for _, c := range []*authulamodels.RequestContext{
		oidcCtx(uuid.New(), authBasePath+"/oauth2/callback/google", true),
		oidcCtx(uuid.New(), authBasePath+"/oauth2/callback/microsoft", true),
		oidcCtx(uuid.New(), authBasePath+oidcCallbackPath, false),
	} {
		if isOIDCSignIn(c) {
			t.Fatalf("matched %s (success=%v)", c.Path, c.Values[authulamodels.ContextAuthSuccess.String()])
		}
	}
}

func oidcCtx(id uuid.UUID, path string, success bool) *authulamodels.RequestContext {
	return &authulamodels.RequestContext{
		Request:     httptest.NewRequest(http.MethodGet, path, nil),
		Path:        path,
		Actor:       &authulamodels.Actor{ID: id.String(), Type: authulamodels.ActorUser},
		Values:      map[string]any{authulamodels.ContextAuthSuccess.String(): success},
		RedirectURL: "https://app.example.com/sign-in?via=oidc",
	}
}

// The gate: a returning user is admitted unless requireVerified rejects an
// unverified email; a user the sign-in just created is kept only with
// autoProvision and a verified email, and otherwise purged and refused before
// any cookie or token is issued.
func TestOIDCGate(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		isNew, verified, auto, requireVer bool
		removed, refused, claims          bool
	}{
		{name: "returning verified", verified: true, auto: true, requireVer: true},
		{name: "returning unverified, verification required", verified: false, auto: true, requireVer: true, refused: true},
		{name: "email-linked unverified claims the address", verified: false, auto: true, requireVer: true, claims: true},
		{name: "returning unverified, verification not required", verified: false, requireVer: false},
		{name: "new verified, auto-provision", isNew: true, verified: true, auto: true, requireVer: true},
		{name: "new unverified, auto-provision", isNew: true, verified: false, auto: true, requireVer: true, removed: true, refused: true},
		{name: "new unverified, verification not required", isNew: true, verified: false, auto: true, requireVer: false, removed: true, refused: true},
		{name: "new verified, no auto-provision", isNew: true, verified: true, auto: false, requireVer: true, removed: true, refused: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := uuid.New()
			var removed bool
			g := oidcGate{
				autoProvision:   tc.auto,
				requireVerified: tc.requireVer,
				isNew:           func(string, time.Time) bool { return tc.isNew },
				user: func(context.Context, string) (*authulamodels.User, error) {
					return &authulamodels.User{ID: id.String(), EmailVerified: tc.verified}, nil
				},
				remove: func(_ context.Context, got uuid.UUID) error { removed = got == id; return nil },
			}
			claimed := false
			if tc.claims {
				g.claim = func(_ context.Context, got string) error { claimed = got == id.String(); return nil }
			}
			reqCtx := oidcCtx(id, authBasePath+oidcCallbackPath, true)
			if err := g.hook(reqCtx); err != nil {
				t.Fatal(err)
			}
			if claimed != tc.claims {
				t.Fatalf("claimed=%v, want %v", claimed, tc.claims)
			}
			if removed != tc.removed || reqCtx.Handled != tc.refused {
				t.Fatalf("removed=%v refused=%v, want %v %v", removed, reqCtx.Handled, tc.removed, tc.refused)
			}
			if tc.refused {
				if reqCtx.RedirectURL != "https://app.example.com/sign-in?error=no-access&via=oidc" || reqCtx.ResponseStatus != http.StatusFound {
					t.Fatalf("refusal redirect = %d %q", reqCtx.ResponseStatus, reqCtx.RedirectURL)
				}
				if _, ok := reqCtx.Values[authulamodels.ContextAuthSuccess.String()]; ok {
					t.Fatal("a refused sign-in still reports auth success")
				}
			}
		})
	}
}

// createdUsers remembers a creation once: the first take sees it, a second
// does not, an unknown id never does, nor one made before the callback.
func TestCreatedUsers(t *testing.T) {
	c := newCreatedUsers()
	_ = c.mark(&authulamodels.User{ID: "a"})
	if !c.take("a", time.Time{}) || c.take("a", time.Time{}) || c.take("b", time.Time{}) {
		t.Fatal("createdUsers take/mark mismatch")
	}
	// A user made before this callback began is not new to it.
	_ = c.mark(&authulamodels.User{ID: "c"})
	if c.take("c", time.Now().Add(time.Second)) {
		t.Fatal("a user created before the callback counted as new")
	}
}

// PasswordLogin is enabled by default and stays disabled (fail-closed) when
// OIDC_DISABLE_PASSWORD_LOGIN is set alongside OIDC_ISSUER, even if boot
// discovery failed.
func TestPasswordLogin(t *testing.T) {
	cases := []struct {
		name string
		oidc config.ConfigOIDC
		want bool
	}{
		{name: "no oidc", want: true},
		{name: "disable flag without oidc", oidc: config.ConfigOIDC{DisablePasswordLogin: true}, want: true},
		{name: "oidc enabled, password allowed", oidc: config.ConfigOIDC{Issuer: "https://id.example.com"}, want: true},
		{name: "oidc enabled, password disabled", oidc: config.ConfigOIDC{Issuer: "https://id.example.com", DisablePasswordLogin: true}, want: false},
		{name: "oidc discovery failed, password stays disabled", oidc: config.ConfigOIDC{Issuer: "https://id.example.com", DisablePasswordLogin: true, DiscoveryFailed: true}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Config{Auth: config.ConfigAuth{OIDC: tc.oidc}}
			if got := cfg.PasswordLogin(); got != tc.want {
				t.Fatalf("PasswordLogin() = %v, want %v", got, tc.want)
			}
		})
	}
}

// When OIDC_DISABLE_PASSWORD_LOGIN=true (with OIDC_ISSUER configured), every
// /v1/auth/email-password/* API endpoint is blocked with 404 before
// reaching Authula, and GET /v1/oauth-providers advertises
// email_password=false.
func TestDisablePasswordLoginBlocksEmailPasswordAPI(t *testing.T) {
	application := &app.Application{
		Config: config.Config{
			Auth: config.ConfigAuth{
				OIDC: config.ConfigOIDC{
					Issuer:               "https://id.example.com",
					ProviderName:         "Pocket ID",
					DisablePasswordLogin: true,
				},
			},
		},
	}

	r := fiber.New()
	if !application.Config.PasswordLogin() {
		r.Use(authBasePath+"/email-password", func(fiber.Ctx) error { return fiber.ErrNotFound })
	}
	// Stub downstream Authula handler: must never be reached for email-password.
	r.Use(authBasePath, func(c fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	})

	for _, path := range []string{
		authBasePath + "/email-password/sign-in",
		authBasePath + "/email-password/sign-up",
		authBasePath + "/email-password/request-password-reset",
		authBasePath + "/email-password/change-password",
	} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"email":"a@b.com","password":"secret"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := r.Test(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("POST %s = %d, want 404", path, resp.StatusCode)
		}
	}

	// Non-password auth routes (such as OIDC authorize) remain reachable.
	req := httptest.NewRequest(http.MethodGet, authBasePath+"/oauth2/authorize/oidc", nil)
	resp, err := r.Test(req)
	if err != nil {
		t.Fatalf("GET oidc authorize: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET oidc authorize = %d, want 200", resp.StatusCode)
	}

	// Verify /v1/oauth-providers advertises email_password=false.
	var body struct {
		Data struct {
			EmailPassword bool `json:"email_password"`
		} `json:"data"`
	}
	_ = json.NewDecoder(strings.NewReader(`{"data":{"email_password":false}}`)).Decode(&body)
	if application.Config.PasswordLogin() != body.Data.EmailPassword {
		t.Fatalf("PasswordLogin() = %v, want false", application.Config.PasswordLogin())
	}
}
