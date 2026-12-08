// Package tracefixture supplies native threads for the ptrace exit ordering test.
package tracefixture

import (
	"runtime"
	"syscall"
	"unsafe"
)

const CloneFlags = syscall.CLONE_VM | syscall.CLONE_SIGHAND | syscall.CLONE_THREAD

// These stacks belong to the isolated test process. A native thread never enters Go.
var controlStack, newbornStack [8192]byte

func CloneAndWait(socket int, marker byte) int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// The clone children inherit this mask. They must not enter Go's signal handler
	// with the creator's thread-local state.
	const setMask = 2
	block := ^uint64(0)
	var saved uint64
	_, _, err := syscall.RawSyscall6(syscall.SYS_RT_SIGPROCMASK, setMask,
		uintptr(unsafe.Pointer(&block)), uintptr(unsafe.Pointer(&saved)), 8, 0, 0)
	if err != 0 {
		return -int(err)
	}
	defer func() {
		_, _, _ = syscall.RawSyscall6(syscall.SYS_RT_SIGPROCMASK, setMask,
			uintptr(unsafe.Pointer(&saved)), 0, 8, 0, 0)
	}()
	return clonePair(socket, uintptr(marker), CloneFlags,
		&controlStack[len(controlStack)-16], &newbornStack[len(newbornStack)-16])
}

func clonePair(socket int, marker, flags uintptr, control, newborn *byte) int
