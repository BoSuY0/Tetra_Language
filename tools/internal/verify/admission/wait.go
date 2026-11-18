//go:build linux

package admission

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	pollIn  = 0x001
	pollPri = 0x002
	pollErr = 0x008
	// All Linux architectures supported by this project use this syscall number.
	sysPidfdOpen = 434
)

var errWake = errors.New("admission state already changed")

type pollFD struct {
	fd      int32
	events  int16
	revents int16
}

type watcher struct {
	inotify int
	files   []*os.File
	pids    []int
	fds     []pollFD
}

func (e *Executor) watch() (*watcher, error) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	w := &watcher{inotify: fd, fds: []pollFD{{fd: int32(fd), events: pollIn}}}
	mask := uint32(syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVED_TO |
		syscall.IN_MOVED_FROM | syscall.IN_CLOSE_WRITE | syscall.IN_MODIFY)
	for _, path := range []string{filepath.Join(e.cfg.StateDir, "tickets"), e.cfg.StateDir,
		e.cfg.LegacyDir} {
		if _, err = syscall.InotifyAddWatch(fd, path, mask); err != nil {
			w.close()
			return nil, err
		}
	}
	if _, err = syscall.InotifyAddWatch(fd, e.cgroupBase,
		syscall.IN_DELETE|syscall.IN_DELETE_SELF|syscall.IN_MOVED_FROM); err != nil &&
		!errors.Is(err, os.ErrNotExist) {
		w.close()
		return nil, err
	}
	return w, nil
}

func (w *watcher) add(scopes []scope, tickets []ticket) error {
	for _, s := range scopes {
		f, err := os.Open(filepath.Join(s.path, "cgroup.events"))
		if cgroupGone(s.path, err) {
			return errWake
		}
		if errors.Is(err, syscall.ENODEV) {
			continue
		}
		if err != nil {
			return err
		}
		var data [256]byte
		n, err := f.Read(data[:])
		if err != nil {
			f.Close()
			if cgroupGone(s.path, err) {
				return errWake
			}
			if errors.Is(err, syscall.ENODEV) {
				continue
			}
			return err
		}
		if !containsPopulated(data[:n]) {
			f.Close()
			return errWake
		}
		w.files = append(w.files, f)
		w.fds = append(w.fds, pollFD{fd: int32(f.Fd()), events: pollPri | pollErr})
	}
	seen := map[int]bool{}
	for _, t := range tickets {
		if t.PID == os.Getpid() || seen[t.PID] {
			continue
		}
		seen[t.PID] = true
		fd, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(t.PID), 0, 0)
		if errno == syscall.ESRCH {
			return errWake
		}
		if errno != 0 {
			return errno
		}
		w.pids = append(w.pids, int(fd))
		w.fds = append(w.fds, pollFD{fd: int32(fd), events: pollIn})
		start, err := processStart(t.PID)
		if err != nil || start != t.Start {
			return errWake
		}
	}
	return nil
}

func containsPopulated(data []byte) bool {
	for _, line := range splitLines(data) {
		if line == "populated 1" {
			return true
		}
	}
	return false
}

func splitLines(data []byte) []string {
	var lines []string
	start := 0
	for i, b := range data {
		if b == '\n' {
			lines = append(lines, string(data[start:i]))
			start = i + 1
		}
	}
	return append(lines, string(data[start:]))
}

// Wait on inotify, cgroup events or process death. The bounded kernel timeout
// also rechecks memory and legacy locks held by pre-instrumentation processes.
func (w *watcher) wait(ctx context.Context) error {
	read, write, err := os.Pipe()
	if err != nil {
		return err
	}
	defer read.Close()
	defer write.Close()
	stop := context.AfterFunc(ctx, func() { _, _ = write.Write([]byte{1}) })
	defer stop()
	fds := append(w.fds, pollFD{fd: int32(read.Fd()), events: pollIn})
	for {
		_, _, errno := syscall.Syscall(syscall.SYS_POLL, uintptr(unsafe.Pointer(&fds[0])),
			uintptr(len(fds)), 30000)
		if errno == syscall.EINTR {
			continue
		}
		if errno != 0 {
			return errno
		}
		return ctx.Err()
	}
}

func (w *watcher) close() {
	for _, f := range w.files {
		f.Close()
	}
	for _, fd := range w.pids {
		syscall.Close(fd)
	}
	syscall.Close(w.inotify)
}
