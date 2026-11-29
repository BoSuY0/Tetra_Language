//go:build linux && amd64

package entryledger

import (
	"runtime"
	"sync/atomic"
	"syscall"
)

var replayTrace atomic.Bool

// EnableReplayTrace marks recorder-only filesystem operations for the replay tracer.
func EnableReplayTrace() { replayTrace.Store(true) }

func recorderScope() func() {
	if !replayTrace.Load() {
		return func() {}
	}
	runtime.LockOSThread()
	_, _, _ = syscall.RawSyscall(syscall.SYS_PRCTL, 0x54455453, 0x41524543, 0)
	return func() {
		_, _, _ = syscall.RawSyscall(syscall.SYS_PRCTL, 0x54455445, 0x41524543, 0)
		runtime.UnlockOSThread()
	}
}
