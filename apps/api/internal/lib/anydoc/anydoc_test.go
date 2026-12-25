package anydoc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// program writes a shell script that stands in for anydoc-convert.
func program(t *testing.T, script string) *Converter {
	t.Helper()
	path := filepath.Join(t.TempDir(), "convert")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return New(path)
}

func TestConvert(t *testing.T) {
	t.Setenv("APP_SECRET", "hunter2")
	ctx := context.Background()
	for _, tc := range []struct {
		what, script, want string
		err                error
	}{
		{"the text", `echo; echo "# $1"; /bin/cat; printf '\000\377\n'`, "# pdf\ncv", nil},
		{"no secrets", `echo "[$APP_SECRET]"`, "[]", nil},
		{"no text", `echo`, "", nil},
		{"a broken file", `exit 2`, "", ErrUnreadable},
		{"a panic", `exit 101`, "", ErrUnreadable},
		{"a scan", `exit 3`, "", ErrNeedsOCR},
		{"a zip bomb", `exit 4`, "", ErrTooComplex},
		{"out of memory", `kill -ABRT $$`, "", ErrTooComplex},
		{"too much text", `/usr/bin/yes`, "", ErrTooComplex},
	} {
		if text, err := program(t, tc.script).Convert(ctx, "pdf", []byte("cv")); text != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%s: %q, %v", tc.what, text, err)
		}
	}

	if _, err := program(t, "exit 64").Convert(ctx, "pdf", nil); err == nil || errors.Is(err, ErrUnreadable) {
		t.Errorf("wrong use of the program: %v", err)
	}
	if _, err := New("/no/such/program").Convert(ctx, "pdf", nil); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("no program: %v", err)
	}

	slow := program(t, "exec /bin/sleep 30")
	slow.timeout = 200 * time.Millisecond
	start := time.Now()
	if _, err := slow.Convert(ctx, "pdf", nil); !errors.Is(err, ErrTooComplex) || time.Since(start) > 5*time.Second {
		t.Errorf("slow file: %v after %v", err, time.Since(start))
	}

	cancelled, cancel := context.WithCancel(ctx)
	time.AfterFunc(100*time.Millisecond, cancel)
	if _, err := program(t, "exec /bin/sleep 30").Convert(cancelled, "pdf", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled request: %v", err)
	}

	// A file that waited for a slot still gets its full time.
	waiting := program(t, "exec /bin/sleep 0.7")
	waiting.timeout = time.Second
	for range maxProcesses {
		waiting.slots <- struct{}{}
	}
	time.AfterFunc(400*time.Millisecond, func() { <-waiting.slots })
	if _, err := waiting.Convert(ctx, "pdf", nil); err != nil {
		t.Errorf("file that waited: %v", err)
	}

	// The slot of a conversion that was stopped is free again.
	for range maxProcesses {
		slow.slots <- struct{}{}
	}
	if _, err := slow.Convert(ctx, "pdf", nil); !errors.Is(err, ErrBusy) {
		t.Errorf("no free slot: %v", err)
	}
}

// TestProgram converts files with the real program, when there is one:
// ANYDOC_PATH=convert/target/release/anydoc-convert.
func TestProgram(t *testing.T) {
	path := os.Getenv("ANYDOC_PATH")
	if path == "" {
		t.Skip("ANYDOC_PATH is not set")
	}
	for _, tc := range []struct {
		format, name string
		err          error
	}{
		{"pdf", "cv.pdf", nil},
		{"docx", "cv.docx", nil},
		{"docx", "cv.pdf", ErrUnreadable},
		{"docx", "memory.docx", ErrTooComplex},
	} {
		file, err := os.ReadFile("../../../convert/testdata/" + tc.name)
		if err != nil {
			t.Fatal(err)
		}
		text, err := New(path).Convert(context.Background(), tc.format, file)
		if !errors.Is(err, tc.err) || err == nil && !strings.Contains(text, "Go engineer in Jakarta") {
			t.Errorf("%s as %s: %q, %v", tc.name, tc.format, text, err)
		}
	}
}
