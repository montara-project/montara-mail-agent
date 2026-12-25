package anydoc

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
)

func TestHideEnvironment(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every process")
	}
	read := func() error {
		return exec.Command("cat", fmt.Sprintf("/proc/%d/environ", os.Getpid())).Run()
	}
	if err := read(); err != nil {
		t.Fatalf("before: %v", err)
	}
	if err := HideEnvironment(); err != nil {
		t.Fatal(err)
	}
	if err := read(); err == nil {
		t.Error("another process still reads the environment")
	}
}
