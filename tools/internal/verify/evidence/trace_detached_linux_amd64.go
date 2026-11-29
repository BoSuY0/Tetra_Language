//go:build linux && amd64

package evidence

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	sysPidfdOpen       = 434
	sysPidfdSendSignal = 424
	openPath           = 0x200000
)

var detachForParent = errors.New("detach child for its parent")

type detachedChild struct {
	pidfd   *os.File
	named   bool
	trusted bool
	program Execution
}

// Keep a process identity that can be checked even if its numeric PID is reused.
func newDetachedChild(pid int) (*detachedChild, error) {
	fd, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(pid), 0, 0)
	if errno != 0 {
		return nil, fmt.Errorf("cannot hold detached child identity: %w", errno)
	}
	return &detachedChild{pidfd: os.NewFile(fd, "detached-child")}, nil
}

func detachedAlive(child *detachedChild) bool {
	poll := struct {
		fd      int32
		events  int16
		revents int16
	}{fd: int32(child.pidfd.Fd()), events: 1}
	for {
		_, _, errno := syscall.Syscall(syscall.SYS_POLL, uintptr(unsafe.Pointer(&poll)), 1, 0)
		if errno == syscall.EINTR {
			continue
		}
		return errno == 0 && poll.revents == 0
	}
}

func killDetached(child *detachedChild) error {
	_, _, errno := syscall.Syscall6(sysPidfdSendSignal, child.pidfd.Fd(),
		uintptr(syscall.SIGKILL), 0, 0, 0, 0)
	if errno != 0 && errno != syscall.ESRCH {
		return errno
	}
	return nil
}

// Bind the created name to the descriptor returned by the observed open. O_PATH
// keeps the inode from being recycled without opening the file for reading.
func pinCreatedFile(pid int, descriptor int64, path string) (os.FileInfo, *os.File) {
	original, err := os.Stat(fmt.Sprintf("/proc/%d/fd/%d", pid, descriptor))
	if err != nil || !original.Mode().IsRegular() {
		return nil, nil
	}
	fd, err := syscall.Open(path, openPath|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, nil
	}
	handle := os.NewFile(uintptr(fd), "observed-created-file")
	info, err := handle.Stat()
	if err != nil || !os.SameFile(original, info) {
		_ = handle.Close()
		return nil, nil
	}
	return info, handle
}

func procStatus(pid int) (map[string]string, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return nil, err
	}
	fields := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if ok {
			fields[key] = strings.TrimSpace(value)
		}
	}
	return fields, nil
}

func processThreadGroup(pid int) (int, error) {
	status, err := procStatus(pid)
	if err != nil {
		return 0, err
	}
	tgid, err := strconv.Atoi(status["Tgid"])
	if err != nil || tgid <= 0 {
		return 0, fmt.Errorf("invalid thread-group identity for %d", pid)
	}
	return tgid, nil
}

func processLeader(pid int) (bool, error) {
	tgid, err := processThreadGroup(pid)
	return err == nil && tgid == pid, err
}

func detachedStoppedBy(pid, tracer int) bool {
	status, err := procStatus(pid)
	return err == nil && strings.HasPrefix(status["State"], "t") &&
		status["TracerPid"] == strconv.Itoa(tracer)
}

// The first request must name a stopped child traced by the requesting thread.
// A path is eligible only when the traced tree created that exact file inode.
func identifyDetached(pid, tracer int, rootInfo os.FileInfo, rootDigest string,
	createdFiles map[string]os.FileInfo) (Execution, string) {
	if !detachedStoppedBy(pid, tracer) {
		return Execution{PID: pid}, "detached child program is unknown"
	}
	program, info, err := executableAt(pid)
	if err != nil {
		return Execution{PID: pid}, "detached child program is unknown"
	}
	if rootInfo != nil && os.SameFile(rootInfo, info) && program.Digest == rootDigest {
		return program, ""
	}
	if created := createdFiles[program.Path]; created != nil && os.SameFile(created, info) {
		return program, ""
	}
	return program, "detached child ran a program the test did not build"
}
