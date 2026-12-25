package markitdown

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConvert(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/convert" || r.Header.Get("Content-Type") != "application/pdf" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch string(body) {
		case "broken":
			w.WriteHeader(http.StatusUnprocessableEntity)
		case "slow":
			w.WriteHeader(http.StatusGatewayTimeout)
		case "busy":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			_, _ = w.Write([]byte("\n# Dewi\x00\xff\n"))
		}
	}))
	defer server.Close()

	client := New(server.URL + "/")
	if text, err := client.Convert(context.Background(), "application/pdf", []byte("cv")); err != nil || text != "# Dewi" {
		t.Errorf("text %q, err %v", text, err)
	}
	if _, err := client.Convert(context.Background(), "application/pdf", []byte("broken")); !errors.Is(err, ErrUnreadable) {
		t.Errorf("broken file: %v", err)
	}
	if _, err := client.Convert(context.Background(), "application/pdf", []byte("slow")); !errors.Is(err, ErrTooComplex) {
		t.Errorf("slow file: %v", err)
	}
	if _, err := client.Convert(context.Background(), "application/pdf", []byte("busy")); err == nil || errors.Is(err, ErrUnreadable) {
		t.Errorf("busy converter: %v", err)
	}
	if _, err := New("").Convert(context.Background(), "application/pdf", nil); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("no converter: %v", err)
	}
}
