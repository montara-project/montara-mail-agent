//go:build !linux

package anydoc

// HideEnvironment does nothing here: only Linux has /proc/<pid>/environ.
func HideEnvironment() error { return nil }
