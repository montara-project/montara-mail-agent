// Package anydoc turns PDF and DOCX files into Markdown with the program in
// apps/api/convert, which the API's image carries.
package anydoc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

var (
	// ErrNotInstalled is a server that runs without the program.
	ErrNotInstalled = errors.New("anydoc-convert is not installed")
	// ErrUnreadable is a file the program could not read, such as a broken or
	// password-protected one.
	ErrUnreadable = errors.New("the file could not be converted")
	// ErrNeedsOCR is a PDF with pages that hold no text, only a picture.
	ErrNeedsOCR = errors.New("the file has pages without text")
	// ErrTooComplex is a file that took too long, too much memory or gave more
	// text than any caller keeps.
	ErrTooComplex = errors.New("the file is too complex to convert")
	// ErrBusy is a server that converts as many files as it can already.
	ErrBusy = errors.New("too many files are being converted")
)

const (
	// maxOutput is far more text than any caller keeps.
	maxOutput = 4 << 20
	// maxProcesses run at a time: each can take a CPU and 512 MB.
	maxProcesses = 2
)

// The exit codes of convert/src/main.rs, and Rust's own for a panic.
const (
	exitUnreadable = 2
	exitNeedsOCR   = 3
	exitTooComplex = 4
	exitPanic      = 101
)

// Converter runs the program once per file.
type Converter struct {
	path    string
	timeout time.Duration
	slots   chan struct{}
}

// New returns a converter that runs the program at path. Without one there,
// every conversion answers ErrNotInstalled.
func New(path string) *Converter {
	// A CV takes well under a second.
	return &Converter{path: path, timeout: 10 * time.Second, slots: make(chan struct{}, maxProcesses)}
}

// Installed tells whether the program is there.
func (c *Converter) Installed() bool {
	_, err := exec.LookPath(c.path)
	return err == nil
}

// Convert returns the file's text as Markdown, empty when it holds none.
// format is pdf or docx.
//
// The file comes from a user and is not trusted, so the program gets none of
// the API's environment, which holds its secrets. HideEnvironment keeps it from
// reading them out of the API's process.
func (c *Converter) Convert(ctx context.Context, format string, file []byte) (string, error) {
	if !c.Installed() {
		return "", ErrNotInstalled
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-time.After(c.timeout / 2):
		return "", ErrBusy
	case <-ctx.Done():
		return "", ctx.Err()
	}
	// The file gets its full time, however long it waited.
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, c.path, format)
	cmd.Env = []string{}
	cmd.WaitDelay = time.Second
	cmd.Stdin = bytes.NewReader(file)
	out := &limitedBuffer{}
	cmd.Stdout = out
	err := cmd.Run()

	var exit *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return "", ctx.Err()
	case out.full:
		return "", fmt.Errorf("%w: more than %d bytes of text", ErrTooComplex, maxOutput)
	case ctx.Err() != nil:
		return "", fmt.Errorf("%w: stopped after %s", ErrTooComplex, c.timeout)
	case errors.As(err, &exit):
		switch exit.ExitCode() {
		case exitUnreadable, exitPanic:
			return "", fmt.Errorf("%w: %w", ErrUnreadable, err)
		case exitNeedsOCR:
			return "", ErrNeedsOCR
		case exitTooComplex, -1: // -1: aborted, for its use of memory
			return "", fmt.Errorf("%w: %w", ErrTooComplex, err)
		}
		return "", fmt.Errorf("anydoc-convert: %w", err)
	case err != nil:
		return "", fmt.Errorf("anydoc-convert: %w", err)
	}
	// PostgreSQL stores neither a NUL nor broken UTF-8 in text.
	return strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(out.buf.String(), ""), "\x00", "")), nil
}

// limitedBuffer refuses what goes past maxOutput, which ends the program. The
// buffer is not embedded: its ReadFrom would go around the limit.
type limitedBuffer struct {
	buf  bytes.Buffer
	full bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > maxOutput {
		b.full = true
		return 0, errors.New("too much output")
	}
	return b.buf.Write(p)
}
