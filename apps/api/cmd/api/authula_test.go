package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	authulamodels "github.com/Authula/authula/models"
	emailpasswordconstants "github.com/Authula/authula/plugins/email-password/constants"
	"github.com/google/uuid"

	"montara-mail-agent/api/internal/lib/constant"
)

func TestRefuseUnverified(t *testing.T) {
	// Same error as a wrong password, so the answer does not reveal the account.
	if err := refuseUnverified(context.Background(), &authulamodels.User{EmailVerified: false}); !errors.Is(err, emailpasswordconstants.ErrInvalidCredentials) {
		t.Errorf("unverified user: %v, want ErrInvalidCredentials", err)
	}
	if err := refuseUnverified(context.Background(), &authulamodels.User{EmailVerified: true}); err != nil {
		t.Errorf("verified user: %v", err)
	}
}

func TestRedirectToTOTPStep(t *testing.T) {
	reqCtx := &authulamodels.RequestContext{
		RedirectURL:    "http://localhost:3000/sign-in?via=google",
		ResponseStatus: http.StatusOK,
	}
	if err := redirectToTOTPStep(reqCtx); err != nil {
		t.Fatal(err)
	}
	if want := "http://localhost:3000/sign-in?totp=1&via=google"; reqCtx.RedirectURL != want {
		t.Errorf("redirect: %q, want %q", reqCtx.RedirectURL, want)
	}
	if reqCtx.ResponseStatus != http.StatusFound {
		t.Errorf("status: %d, want %d", reqCtx.ResponseStatus, http.StatusFound)
	}
}

func TestPoolSplit(t *testing.T) {
	// The pools share the budget, and each keeps at least one connection.
	for n, want := range map[int][2]int{25: {13, 12}, 2: {1, 1}, 1: {1, 1}, 0: {1, 1}} {
		if api, auth := apiPoolSize(n), authPoolSize(n); api != want[0] || auth != want[1] {
			t.Errorf("split(%d) = api %d, auth %d; want %v", n, api, auth, want)
		}
	}
}

func TestAddTokensToResponse(t *testing.T) {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"iat":1000,"exp":1900}`))
	reqCtx := &authulamodels.RequestContext{
		Values:       map[string]any{"access_token": "h." + payload + ".s", "refresh_token": "r"},
		ResponseBody: []byte(`{"user":{"id":"u1"}}`),
	}
	if err := addTokensToResponse(reqCtx); err != nil {
		t.Fatal(err)
	}

	var got struct {
		User         map[string]string `json:"user"`
		AccessToken  string            `json:"access_token"`
		RefreshToken string            `json:"refresh_token"`
		ExpiresAt    string            `json:"expires_at"`
		ExpiresIn    int64             `json:"expires_in"`
	}
	if err := json.Unmarshal(reqCtx.ResponseBody, &got); err != nil {
		t.Fatal(err)
	}
	if got.User["id"] != "u1" || got.AccessToken != "h."+payload+".s" || got.RefreshToken != "r" ||
		got.ExpiresAt != "1970-01-01T00:31:40Z" || got.ExpiresIn != 900 {
		t.Errorf("unexpected body: %s", reqCtx.ResponseBody)
	}

	// No token minted, or a redirect with no JSON body: left untouched.
	for _, rc := range []*authulamodels.RequestContext{
		{Values: map[string]any{}, ResponseBody: []byte(`{"a":1}`)},
		{Values: map[string]any{"access_token": "h." + payload + ".s"}},
	} {
		before := string(rc.ResponseBody)
		if err := addTokensToResponse(rc); err != nil || string(rc.ResponseBody) != before {
			t.Errorf("body changed to %q (err %v)", rc.ResponseBody, err)
		}
	}
}

func TestRestrictMagicLink(t *testing.T) {
	for _, tc := range []struct {
		role string
		err  error
		deny bool
	}{
		{constant.RoleUser, nil, false},
		{constant.RoleSuperUser, nil, true},
		{constant.RoleUser, errors.New("lookup failed"), true},
	} {
		id := uuid.New()
		rc := &authulamodels.RequestContext{
			Request: &http.Request{},
			Actor:   &authulamodels.Actor{ID: id.String(), Type: authulamodels.ActorUser},
			Values: map[string]any{
				authulamodels.ContextAuthSuccess.String():  true,
				authulamodels.ContextSessionID.String():    "new",
				authulamodels.ContextSessionToken.String(): "dummy",
			},
		}
		revoked := false
		err := restrictMagicLink(rc, func(_ context.Context, uid uuid.UUID) (string, error) {
			if uid != id {
				t.Fatal("wrong user")
			}
			return tc.role, tc.err
		}, func(_ context.Context, sid string) error {
			revoked = sid == "new"
			return nil
		})
		if err != nil || revoked != tc.deny || rc.Handled != tc.deny || (rc.ResponseStatus == http.StatusForbidden) != tc.deny || (rc.Actor == nil) != tc.deny {
			t.Fatalf("role %q lookup %v: unexpected sign-in result: %v", tc.role, tc.err, err)
		}
		if tc.deny && len(rc.Values) != 0 {
			t.Fatal("retained session values")
		}
	}
}
