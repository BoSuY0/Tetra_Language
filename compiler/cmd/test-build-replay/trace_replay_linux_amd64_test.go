//go:build tetra_compiler_gate && tetra_compiler_gate_control

package main

import (
	"errors"
	"syscall"
	"testing"

	"tetra_language/internal/compilergate"
)

func TestCompilerGateReplayTraceRejectsUnboundFD(t *testing.T) {
	fd := uint64(compilergate.ReplayFD)
	p := tracePolicy{replay: &replayTraceFD{}}
	for _, r := range []syscall.PtraceRegs{
		{Orig_rax: syscall.SYS_WRITE, Rdi: fd, Rdx: 4},
		{Orig_rax: syscall.SYS_READ, Rdi: fd, Rdx: 5},
		{Orig_rax: syscall.SYS_READV, Rdi: fd},
		{Orig_rax: syscall.SYS_FCNTL, Rdi: fd, Rsi: syscall.F_DUPFD_CLOEXEC},
		{Orig_rax: syscall.SYS_CLOSE, Rdi: fd},
		{Orig_rax: syscall.SYS_MMAP, R8: fd},
		{Orig_rax: syscall.SYS_EPOLL_CTL, Rdx: fd},
		{Orig_rax: syscall.SYS_SOCKET, Rdi: syscall.AF_UNIX},
		{Orig_rax: syscall.SYS_CONNECT, Rdi: fd},
		{Orig_rax: syscall.SYS_SENDMSG, Rdi: fd},
	} {
		if err := p.check(0, r); err == nil {
			t.Fatalf("replay trace accepted unbound syscall %d", r.Orig_rax)
		}
	}
	if err := p.replay.verifyInitial(t.TempDir(), 0); !errors.Is(err, compilergate.ErrAdmission) {
		t.Fatalf("trace did not reject an unavailable FD inventory: %v", err)
	}
}
