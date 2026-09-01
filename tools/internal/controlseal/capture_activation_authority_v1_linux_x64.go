//go:build linux && amd64

package controlseal

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

const (
	initialWStoppedP_PIDFDV1 = uintptr(3)
	initialWStoppedFlagsV1   = uintptr(0x01000002)
	initialWStoppedCodeV1    = uint32(5)
)

type initialWStoppedKernelObservationV1 struct {
	PID    uint32
	UID    uint32
	Code   uint32
	Status uint32
}

// waitInitialWStoppedPIDFDV1 performs the exact nonconsuming
// waitid(P_PIDFD,...,WSTOPPED|WNOWAIT) call.
func waitInitialWStoppedPIDFDV1(
	pidfd int,
	wantPID uint32,
	wantUID uint32,
) (initialWStoppedKernelObservationV1, error) {
	if pidfd < 0 || wantPID == 0 {
		return initialWStoppedKernelObservationV1{},
			failure("CSE3005", "initial WSTOPPED wait authority is invalid")
	}
	var info [128]byte
	_, _, errno := syscall.RawSyscall6(
		syscall.SYS_WAITID,
		initialWStoppedP_PIDFDV1,
		uintptr(pidfd),
		uintptr(unsafe.Pointer(&info[0])),
		initialWStoppedFlagsV1,
		0,
		0,
	)
	if errno != 0 {
		return initialWStoppedKernelObservationV1{},
			failure("CSE3005", "wait for initial PIDFD WSTOPPED: %v", errno)
	}
	signo := int32(binary.LittleEndian.Uint32(info[0:4]))
	waitErrno := int32(binary.LittleEndian.Uint32(info[4:8]))
	code := int32(binary.LittleEndian.Uint32(info[8:12]))
	pid := int32(binary.LittleEndian.Uint32(info[16:20]))
	uid := binary.LittleEndian.Uint32(info[20:24])
	status := int32(binary.LittleEndian.Uint32(info[24:28]))
	if signo != int32(syscall.SIGCHLD) ||
		waitErrno != 0 ||
		code != int32(initialWStoppedCodeV1) ||
		pid <= 0 ||
		uint32(pid) != wantPID ||
		uid != wantUID ||
		status != int32(syscall.SIGSTOP) {
		return initialWStoppedKernelObservationV1{},
			failure(
				"CSE3005",
				"initial PIDFD WSTOPPED siginfo differs from authority",
			)
	}
	return initialWStoppedKernelObservationV1{
		PID:    uint32(pid),
		UID:    uid,
		Code:   uint32(code),
		Status: uint32(status),
	}, nil
}
