//go:build linux && amd64

package evidence

import (
	"syscall"
	"unsafe"
)

type traceWaitResult struct {
	pid      int
	status   syscall.WaitStatus
	tgid     int
	groupErr error
	err      error
}

// Linux amd64 siginfo_t has its SIGCHLD fields at offsets 16, 20 and 24.
type traceWaitInfo struct {
	signal, errno, code, pad int32
	pid, uid, status         int32
	reserved                 [100]byte
}

// Peek before reaping so an otherwise unknown exiting thread can be identified
// from procfs while its traced zombie still pins its thread-group identity.
func waitTrace(nonblocking bool) traceWaitResult {
	const waitExited = 0x4
	const waitNoReap = 0x01000000
	const childTrapped = 4
	var info traceWaitInfo
	flags := waitAll | waitExited | syscall.WUNTRACED | waitNoReap
	if nonblocking {
		flags |= syscall.WNOHANG
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_WAITID, 0, 0, uintptr(unsafe.Pointer(&info)),
		uintptr(flags), 0, 0)
	if errno != 0 {
		return traceWaitResult{err: errno}
	}
	if info.pid == 0 {
		return traceWaitResult{}
	}
	result := traceWaitResult{}
	if (info.code >= 1 && info.code <= 3) ||
		(info.code == childTrapped && info.status>>8 == ptraceEventStop) {
		result.tgid, result.groupErr = processThreadGroup(int(info.pid))
	}
	result.pid, result.err = syscall.Wait4(int(info.pid), &result.status,
		waitAll|syscall.WNOHANG, nil)
	return result
}

// Another thread can wait for this process's tracees; ptrace requests still
// come from the locked tracer thread. This lets the tracer also receive pidfd
// readiness without adding a signal or descriptor to the test process.
func traceWaitResults(done <-chan struct{}) (chan<- struct{}, <-chan traceWaitResult,
	<-chan struct{}) {
	requests := make(chan struct{})
	results := make(chan traceWaitResult)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-requests:
			case <-done:
				return
			}
			next := waitTrace(false)
			for next.err == syscall.EINTR || (next.err == nil && next.pid == 0) {
				next = waitTrace(false)
			}
			select {
			case results <- next:
			case <-done:
				return
			}
			if next.err != nil {
				return
			}
		}
	}()
	return requests, results, finished
}

type detachedExit struct {
	child *detachedChild
	err   error
}

// A pidfd can be readable at the child's exit stop, before it is reaped.
func waitDetachedExit(child *detachedChild) error {
	poll := struct {
		fd      int32
		events  int16
		revents int16
	}{fd: int32(child.pidfd.Fd()), events: 1}
	for {
		_, _, errno := syscall.Syscall(syscall.SYS_POLL, uintptr(unsafe.Pointer(&poll)), 1,
			^uintptr(0))
		if errno == syscall.EINTR {
			continue
		}
		if errno != 0 {
			return errno
		}
		return nil
	}
}
