//go:build linux && amd64

package capture

import (
	"os"
	"syscall"
)

// This initializer precedes compiler package initializers in the pinned build.
// The descriptor check keeps this recorder-owned variable from affecting tests.
var _ = markReplayStart()

func markReplayStart() bool {
	const controlName = "TETRA_TEST_REPLAY_WORKER"
	const controlHeader = "tetra-test-replay-worker-v1\n"
	if os.Getenv("TETRA_TEST_ENTRY_LEDGER") == "" || os.Getenv(controlName) != "1" {
		return false
	}
	var header [len(controlHeader)]byte
	n, err := syscall.Pread(3, header[:], 0)
	if err != nil || n != len(header) ||
		(string(header[:]) != controlHeader && string(header[:]) != admittedReplayControlHeader) {
		return false
	}
	if err := os.Unsetenv(controlName); err != nil {
		return false
	}
	_, _, _ = syscall.RawSyscall(syscall.SYS_PRCTL, 0x54455452, 0x41535452, 0)
	return true
}
