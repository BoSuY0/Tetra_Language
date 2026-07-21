//go:build linux && amd64

package broker

import (
	"os"
	"syscall"
	"unsafe"
)

const (
	linuxSysPIDFDOpen = 434
	pollIn            = 0x0001
	pollHup           = 0x0010
)

type pollFD struct {
	FD      int32
	Events  int16
	REvents int16
}

func openCandidatePIDFD(pid int) (*os.File, func() (bool, error), error) {
	fd, _, errno := syscall.Syscall(linuxSysPIDFDOpen, uintptr(pid), 0, 0)
	if errno != 0 {
		return nil, nil, coded("CANDIDATE_PIDFD_UNAVAILABLE", errno)
	}
	file := os.NewFile(fd, "tetra-candidate-pidfd")
	dead := func() (bool, error) {
		row := pollFD{FD: int32(file.Fd()), Events: pollIn}
		count, _, errno := syscall.Syscall(syscall.SYS_POLL, uintptr(unsafe.Pointer(&row)), 1, 0)
		if errno != 0 {
			return false, errno
		}
		return count == 1 && row.REvents&(pollIn|pollHup) != 0, nil
	}
	return file, dead, nil
}
