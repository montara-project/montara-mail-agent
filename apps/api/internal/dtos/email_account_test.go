package dtos

import (
	"testing"

	"montara-mail-agent/api/internal/lib/validator"
)

func TestEmailAccountBodyValidateProton(t *testing.T) {
	cases := []struct {
		name string
		body map[string]any
		ok   bool
	}{
		{
			name: "proton with defaults",
			body: map[string]any{
				"provider": "proton",
				"email":    "alice@proton.me",
				"password": "bridge-password",
			},
			ok: true,
		},
		{
			name: "proton with custom bridge host and ports",
			body: map[string]any{
				"provider":  "proton",
				"email":     "alice@proton.me",
				"password":  "bridge-password",
				"imap_host": "proton-bridge",
				"imap_port": float64(1143),
				"smtp_host": "proton-bridge",
				"smtp_port": float64(1025),
			},
			ok: true,
		},
		{
			name: "proton with loopback IP",
			body: map[string]any{
				"provider":  "proton",
				"email":     "alice@proton.me",
				"password":  "bridge-password",
				"imap_host": "127.0.0.1",
				"imap_port": float64(1143),
				"smtp_host": "127.0.0.1",
				"smtp_port": float64(1025),
			},
			ok: true,
		},
		{
			name: "unknown provider rejected",
			body: map[string]any{
				"provider": "unknown",
				"email":    "alice@example.com",
				"password": "secret",
			},
			ok: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := validator.NewMapValidator()
			EmailAccountBody{}.Validate(v)
			errs, ok := v.Validate(tc.body)
			if tc.ok && !ok {
				t.Fatalf("expected valid, got errors: %v", errs)
			}
			if !tc.ok && ok {
				t.Fatal("expected validation error, got none")
			}
		})
	}
}
