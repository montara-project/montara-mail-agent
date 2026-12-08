package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	authulamodels "github.com/Authula/authula/models"
	"github.com/google/uuid"

	"montara-mail-agent/api/internal/config"
)

// oidcProvider is the Authula provider name for generic OIDC single sign-on.
const oidcProvider = "oidc"

// oidcCallbackPath is the OAuth callback that finishes an OIDC sign-in
// (relative to authBasePath).
const oidcCallbackPath = "/oauth2/callback/" + oidcProvider

// oidcRedirectURL is the callback registered at the provider:
// OIDC_REDIRECT_URL when set (behind a proxy that rewrites the host), else
// derived from the API's public URL.
func oidcRedirectURL(cfg config.Config) string {
	if cfg.Auth.OIDC.RedirectURL != "" {
		return cfg.Auth.OIDC.RedirectURL
	}
	return cfg.Auth.BaseURL + authBasePath + oidcCallbackPath
}

// oidcDiscovery is the subset of /.well-known/openid-configuration that
// Authula's generic OAuth2 provider needs.
type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

// discoverOIDC reads the issuer's discovery document. The document must name
// the same issuer it was fetched from (OIDC Discovery §4.3), so a typo or a
// hijacked host cannot hand out someone else's endpoints.
func discoverOIDC(ctx context.Context, client *http.Client, issuer string) (oidcDiscovery, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return oidcDiscovery{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return oidcDiscovery{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return oidcDiscovery{}, fmt.Errorf("discovery answered %d", resp.StatusCode)
	}
	var d oidcDiscovery
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		return oidcDiscovery{}, fmt.Errorf("decode discovery: %w", err)
	}
	if strings.TrimSuffix(d.Issuer, "/") != issuer {
		return oidcDiscovery{}, fmt.Errorf("discovery names issuer %q, want %q", d.Issuer, issuer)
	}
	if d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" || d.UserinfoEndpoint == "" {
		return oidcDiscovery{}, fmt.Errorf("discovery lacks the authorization, token or userinfo endpoint")
	}
	return d, nil
}

// resolveOIDC fills the OIDC endpoints from the issuer's discovery document.
// A provider that cannot be reached disables OIDC sign-in instead of failing
// the boot: the API keeps serving and the OIDC button stays hidden until a
// restart finds the provider again.
func resolveOIDC(cfg *config.Config, logger *slog.Logger) {
	if !cfg.Auth.OIDC.Enabled() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d, err := discoverOIDC(ctx, http.DefaultClient, cfg.Auth.OIDC.Issuer)
	if err != nil {
		logger.Error("oidc sign-in disabled: discovery failed", "issuer", cfg.Auth.OIDC.Issuer, "error", err)
		cfg.Auth.OIDC.DiscoveryFailed = true
		return
	}
	cfg.Auth.OIDC.AuthURL = d.AuthorizationEndpoint
	cfg.Auth.OIDC.TokenURL = d.TokenEndpoint
	cfg.Auth.OIDC.UserInfoURL = d.UserinfoEndpoint
}

// isOIDCSignIn matches a successful OIDC callback.
func isOIDCSignIn(reqCtx *authulamodels.RequestContext) bool {
	ok, _ := reqCtx.Values[authulamodels.ContextAuthSuccess.String()].(bool)
	return ok && reqCtx.Actor != nil && reqCtx.Actor.Type == authulamodels.ActorUser &&
		strings.HasSuffix(reqCtx.Path, oidcCallbackPath)
}

// createdUsers remembers the users Authula created in the last minute, so the
// OIDC gate can tell a first sign-in (the callback just created the user) from
// a returning or linked one: Authula's callback does not say.
type createdUsers struct {
	mu  sync.Mutex
	ids map[string]time.Time
}

// createdTTL bounds how long a creation is remembered (and the map's size).
const createdTTL = time.Minute

func newCreatedUsers() *createdUsers { return &createdUsers{ids: map[string]time.Time{}} }

// mark is an Authula after-create user hook.
func (c *createdUsers) mark(u *authulamodels.User) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for id, at := range c.ids {
		if now.Sub(at) > createdTTL {
			delete(c.ids, id)
		}
	}
	c.ids[u.ID] = now
	return nil
}

// take reports whether id was created at or after since (and within
// createdTTL), and forgets it. Passing the OIDC callback's start time keeps
// the answer to this request: a user who signed up another way a moment
// before is not mistaken for one the callback just made.
func (c *createdUsers) take(id string, since time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	at, ok := c.ids[id]
	delete(c.ids, id)
	return ok && !at.Before(since) && time.Since(at) <= createdTTL
}

// oidcStartedKey holds, in the request context values, when an OIDC callback
// began (see markOIDCStart).
const oidcStartedKey = "montara.oidc_started_at"

// markOIDCStart is a before hook on the OIDC callback: it records when the
// request began, so the gate counts only users this very request created.
func markOIDCStart(reqCtx *authulamodels.RequestContext) error {
	reqCtx.Values[oidcStartedKey] = time.Now()
	return nil
}

// oidcGate enforces auto-provisioning and email verification on OIDC sign-in:
//   - a user the sign-in just created is kept only with autoProvision AND a
//     verified email; otherwise the user is purged and the sign-in is refused
//     before any session cookie or token is issued;
//   - an email-linked user whose address was unverified claims it: Authula
//     links an existing address only on a verified provider email, so the
//     password someone else may have set on it is dropped (claim);
//   - a returning user is refused when requireVerified is on and their email
//     is still not verified.
type oidcGate struct {
	autoProvision   bool
	requireVerified bool
	isNew           func(id string, since time.Time) bool
	user            func(ctx context.Context, id string) (*authulamodels.User, error)
	remove          func(ctx context.Context, id uuid.UUID) error
	claim           func(ctx context.Context, id string) error
}

func (g oidcGate) hook(reqCtx *authulamodels.RequestContext) error {
	ctx := reqCtx.Request.Context()
	id, err := uuid.Parse(reqCtx.Actor.ID)
	if err != nil {
		return err
	}
	u, err := g.user(ctx, reqCtx.Actor.ID)
	if err != nil {
		return err
	}
	verified := u != nil && u.EmailVerified
	started, _ := reqCtx.Values[oidcStartedKey].(time.Time)

	if g.isNew(reqCtx.Actor.ID, started) {
		if !g.autoProvision || !verified {
			if err := g.remove(ctx, id); err != nil {
				return err
			}
			refuseOIDCSignIn(reqCtx)
			return nil
		}
		return nil
	}
	if !verified && u != nil && g.claim != nil {
		if err := g.claim(ctx, reqCtx.Actor.ID); err != nil {
			return err
		}
		verified = true
	}
	if g.requireVerified && !verified {
		refuseOIDCSignIn(reqCtx)
		return nil
	}
	return nil
}

// refuseOIDCSignIn ends the callback without a session: back to the app's
// redirect target with error=no-access, or a 403 when there is none.
// Setting Handled stops the remaining after-hooks, so no cookie or token is issued.
func refuseOIDCSignIn(reqCtx *authulamodels.RequestContext) {
	delete(reqCtx.Values, authulamodels.ContextAuthSuccess.String())
	delete(reqCtx.Values, authulamodels.ContextSessionToken.String())
	if target, err := url.Parse(reqCtx.RedirectURL); err == nil && reqCtx.RedirectURL != "" {
		q := target.Query()
		q.Set("error", "no-access")
		target.RawQuery = q.Encode()
		reqCtx.RedirectURL = target.String()
		reqCtx.ResponseStatus = http.StatusFound
	} else {
		reqCtx.SetJSONResponse(http.StatusForbidden, map[string]any{"message": "this account is not allowed to sign in with SSO"})
	}
	reqCtx.Handled = true
}
