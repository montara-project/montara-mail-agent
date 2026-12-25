package anydoc

import "syscall"

const prSetDumpable = 4 // PR_SET_DUMPABLE of prctl(2)

// HideEnvironment closes /proc/<pid>/environ and the memory of this process to
// others of the same user. The converter is one, and the environment holds the
// API's secrets.
func HideEnvironment() error {
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0); errno != 0 {
		return errno
	}
	return nil
}
