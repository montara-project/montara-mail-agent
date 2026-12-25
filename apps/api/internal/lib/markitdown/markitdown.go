// Package markitdown turns PDF and DOCX files into Markdown through the
// markitdown container (apps/markitdown).
package markitdown

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var (
	// ErrNotConfigured is a server that runs without the container.
	ErrNotConfigured = errors.New("markitdown is not configured")
	// ErrUnreadable is a file the converter could not read, such as a broken
	// or password-protected one.
	ErrUnreadable = errors.New("the file could not be converted")
	// ErrTooComplex is a file that took the converter too long or too much memory.
	ErrTooComplex = errors.New("the file is too complex to convert")
)

// maxOutput bounds what is read of an answer. It is far more text than any
// caller keeps.
const maxOutput = 4 << 20

// Client calls the container. A nil Client answers ErrNotConfigured.
type Client struct {
	url  string
	http *http.Client
}

// New returns a client for the container's address, nil when it is empty. The
// address comes from the operator, so it may be a private one.
func New(baseURL string) *Client {
	if baseURL == "" {
		return nil
	}
	// The container answers within 15 seconds, also when it is busy or gives up.
	return &Client{url: strings.TrimRight(baseURL, "/") + "/convert", http: &http.Client{Timeout: 20 * time.Second}}
}

// Convert returns the file's text as Markdown, empty when it holds none.
func (c *Client) Convert(ctx context.Context, contentType string, file []byte) (string, error) {
	if c == nil {
		return "", ErrNotConfigured
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(file))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", contentType)
	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, maxOutput))
	if err != nil {
		return "", err
	}
	switch res.StatusCode {
	case http.StatusOK:
		// PostgreSQL stores neither a NUL nor broken UTF-8 in text.
		return strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(string(out), ""), "\x00", "")), nil
	case http.StatusUnprocessableEntity:
		return "", ErrUnreadable
	case http.StatusGatewayTimeout:
		return "", ErrTooComplex
	default:
		return "", fmt.Errorf("markitdown answered %d: %.200s", res.StatusCode, out)
	}
}
