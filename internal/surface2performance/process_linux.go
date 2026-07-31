//go:build linux

package surface2performance

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func configureIsolatedProcessGroup(command *exec.Cmd) error {
	if command == nil {
		return errors.New("missing measured command")
	}
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return nil
}

func isolatedProcessGroupID(pid int) (int, error) {
	return syscall.Getpgid(pid)
}

func terminateProcessGroup(processGroupID int) error {
	if processGroupID <= 0 {
		return errors.New("invalid measured process group")
	}
	return syscall.Kill(-processGroupID, syscall.SIGTERM)
}

func processStateTerminatedBySamplerSignal(state *os.ProcessState) bool {
	if state == nil {
		return false
	}
	status, ok := state.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == syscall.SIGTERM
}

func killProcessGroup(processGroupID int) {
	if processGroupID > 0 {
		_ = syscall.Kill(-processGroupID, syscall.SIGKILL)
	}
}

func openPerformanceInputNoFollow(directory *os.File, leaf string) (*os.File, error) {
	if directory == nil || leaf == "" || filepath.Base(leaf) != leaf || leaf == "." {
		return nil, errors.New("invalid performance input leaf")
	}
	fdPath := filepath.Join(fmt.Sprintf("/proc/self/fd/%d", directory.Fd()), leaf)
	return os.OpenFile(fdPath, os.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
}

func processStateMaxRSSBytes(state *os.ProcessState) uint64 {
	if state == nil {
		return 0
	}
	usage, ok := state.SysUsage().(*syscall.Rusage)
	if !ok || usage == nil || usage.Maxrss <= 0 {
		return 0
	}
	return uint64(usage.Maxrss) * 1024
}
