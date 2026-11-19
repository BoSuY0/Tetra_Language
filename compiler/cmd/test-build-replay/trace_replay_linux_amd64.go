package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"tetra_language/internal/compilergate"
)

type replayTraceFD struct {
	file        *os.File
	hook        string
	link        string
	stage       int
	pendingPID  int
	pendingAddr uintptr
}

func openReplayTrace(hook string) (*replayTraceFD, error) {
	var stat syscall.Stat_t
	fd := compilergate.ReplayFD
	typ, err := syscall.GetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_TYPE)
	if hook == "" || err != nil || typ != syscall.SOCK_SEQPACKET ||
		syscall.Fstat(fd, &stat) != nil || stat.Mode&syscall.S_IFMT != syscall.S_IFSOCK {
		return nil, compilergate.ErrAdmission
	}
	addr, err := syscall.Getpeername(fd)
	unix, ok := addr.(*syscall.SockaddrUnix)
	if err != nil || !ok || unix.Name != "" {
		return nil, compilergate.ErrAdmission
	}
	return &replayTraceFD{file: os.NewFile(uintptr(fd), "replay-admission"),
		hook: hook, link: fmt.Sprintf("socket:[%d]", stat.Ino)}, nil
}

func (f *replayTraceFD) verifyInitial(root string, pid int) error {
	dir := fmt.Sprintf("%s/%d/fd", root, pid)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != compilergate.ReplayFD+1 {
		return compilergate.ErrAdmission
	}
	for i, entry := range entries {
		if entry.Name() != fmt.Sprint(i) {
			return compilergate.ErrAdmission
		}
		link, err := os.Readlink(filepath.Join(dir, entry.Name()))
		if err != nil || (link == f.link) != (i == compilergate.ReplayFD) {
			return compilergate.ErrAdmission
		}
	}
	return nil
}

func (f *replayTraceFD) verifyLink(root string, pid int) bool {
	link, err := os.Readlink(fmt.Sprintf("%s/%d/fd/%d", root, pid, compilergate.ReplayFD))
	return err == nil && link == f.link
}

func (p *tracePolicy) checkReplayFD(pid int, r syscall.PtraceRegs) (bool, error) {
	fd := uint64(compilergate.ReplayFD)
	switch r.Orig_rax {
	case syscall.SYS_READ, syscall.SYS_WRITE:
		if r.Rdi != fd {
			return false, nil
		}
		f := p.replay
		reading := r.Orig_rax == syscall.SYS_READ
		size, function := uint64(4), "tetra_language/internal/compilergate.replayWrite"
		if reading {
			size, function = 5, "tetra_language/internal/compilergate.replayRead"
		}
		if f.stage >= 4 || f.pendingPID != 0 || !p.compilerStarted ||
			reading != (f.stage%2 == 1) || r.Rdx != size ||
			!f.verifyLink(p.procRoot, pid) || !p.inFunction(pid, r.Rbp, function) {
			return true, compilergate.ErrAdmission
		}
		f.pendingPID, f.pendingAddr = pid, uintptr(r.Rsi)
		if !reading {
			if !f.checkFrame(pid) {
				return true, compilergate.ErrAdmission
			}
		}
		return true, nil
	case syscall.SYS_PREAD64, syscall.SYS_PWRITE64, syscall.SYS_READV, syscall.SYS_WRITEV,
		syscall.SYS_FSTAT, syscall.SYS_CLOSE, syscall.SYS_FCNTL, syscall.SYS_LSEEK,
		syscall.SYS_GETDENTS, syscall.SYS_GETDENTS64, syscall.SYS_FCHMOD,
		syscall.SYS_FSYNC, syscall.SYS_FDATASYNC:
		if r.Rdi == fd {
			return true, compilergate.ErrAdmission
		}
	case syscall.SYS_MMAP:
		if r.R8 == fd {
			return true, compilergate.ErrAdmission
		}
	case syscall.SYS_EPOLL_CTL:
		if r.Rdi == fd || r.Rdx == fd {
			return true, compilergate.ErrAdmission
		}
	case syscall.SYS_POLL:
		return true, compilergate.ErrAdmission
	case 326:
		if r.Rdi == fd || r.Rdx == fd {
			return true, compilergate.ErrAdmission
		}
	}
	return false, nil
}

func (f *replayTraceFD) checkFrame(pid int) bool {
	var frame [4]byte
	n, err := syscall.PtracePeekData(pid, f.pendingAddr, frame[:])
	return err == nil && n == len(frame) && compilergate.ReplayTraceFrame(f.hook, f.stage, frame)
}

func (f *replayTraceFD) complete(root string, pid int, r syscall.PtraceRegs) error {
	defer func() { f.pendingPID, f.pendingAddr = 0, 0 }()
	if !f.verifyLink(root, pid) {
		return compilergate.ErrAdmission
	}
	if int64(r.Rax) == -int64(syscall.EINTR) {
		return nil
	}
	if r.Rax != 4 || !f.checkFrame(pid) {
		return compilergate.ErrAdmission
	}
	f.stage++
	return nil
}
