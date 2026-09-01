//go:build linux && amd64

package controlseal

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	endpointF_DUPFD_CLOEXECV1 = 1030
	endpointATEmptyPathV1     = 0x1000
	endpointSYSExecveatV1     = 322
)

// LaunchProtectedEndpointV1 launches an exact ELF descriptor through
// execveat(AT_EMPTY_PATH). The target starts with fd0..2 closed and only its
// distinct authenticated fd3 channel live.
func LaunchProtectedEndpointV1(
	executableFD int,
	argv0 string,
) (ProtectedEndpointV1, error) {
	if executableFD < 0 || argv0 == "" {
		return ProtectedEndpointV1{}, failure("CSE3001", "protected endpoint input is invalid")
	}
	if _, err := syscall.BytePtrFromString(argv0); err != nil {
		return ProtectedEndpointV1{}, failure("CSE3001", "protected endpoint argv0 is invalid")
	}
	flags, err := fcntlGetV6(executableFD, syscall.F_GETFL)
	if err != nil || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY ||
		int(flags)&syscall.O_APPEND != 0 {
		return ProtectedEndpointV1{}, failure("CSE3001", "protected endpoint ELF is not read-only")
	}
	var executableStat syscall.Stat_t
	if err := syscall.Fstat(executableFD, &executableStat); err != nil ||
		executableStat.Mode&syscall.S_IFMT != syscall.S_IFREG || executableStat.Size < 1 {
		return ProtectedEndpointV1{}, failure("CSE3001", "protected endpoint ELF is not a regular object")
	}

	execDuplicate, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		uintptr(executableFD),
		endpointF_DUPFD_CLOEXECV1,
		32,
	)
	if errno != 0 {
		return ProtectedEndpointV1{}, failure("CSE3001", "duplicate protected endpoint ELF: %v", errno)
	}
	execFD := int(execDuplicate)
	pair, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC,
		0,
	)
	if err != nil {
		_ = syscall.Close(execFD)
		return ProtectedEndpointV1{}, failure("CSE3001", "create protected endpoint channel: %v", err)
	}
	parentFD, childFD := pair[0], pair[1]
	fail := func(cause error) (ProtectedEndpointV1, error) {
		_ = syscall.Close(parentFD)
		_ = syscall.Close(childFD)
		_ = syscall.Close(execFD)
		return ProtectedEndpointV1{}, cause
	}
	for _, fd := range []int{parentFD, childFD} {
		if err := syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_PASSCRED, 1); err != nil {
			return fail(failure("CSE3001", "enable protected endpoint credentials: %v", err))
		}
		passcred, err := syscall.GetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_PASSCRED)
		if err != nil || passcred != 1 {
			return fail(failure("CSE3001", "protected endpoint credential readback failed"))
		}
	}

	pidfd := -1
	closed := ^uintptr(0)
	pid, _, err := syscall.StartProcess(
		"/proc/self/exe",
		[]string{
			"tetra-control-seal-endpoint-launcher",
			endpointExecHelperArgumentV1,
			argv0,
		},
		&syscall.ProcAttr{
			Env: []string{},
			Files: []uintptr{
				closed,
				closed,
				closed,
				uintptr(childFD),
				uintptr(execFD),
			},
			Sys: &syscall.SysProcAttr{
				Pdeathsig: syscall.SIGKILL,
				Setpgid:   true,
				PidFD:     &pidfd,
			},
		},
	)
	_ = syscall.Close(childFD)
	childFD = -1
	_ = syscall.Close(execFD)
	execFD = -1
	if err != nil || pid <= 0 || pidfd < 0 {
		_ = syscall.Close(parentFD)
		if pidfd >= 0 {
			_ = syscall.Close(pidfd)
		}
		return ProtectedEndpointV1{}, failure("CSE3001", "start protected endpoint: %v", err)
	}
	process, findErr := os.FindProcess(pid)
	peer, peerErr := syscall.GetsockoptUcred(parentFD, syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	if findErr != nil || peerErr != nil || peer.Pid != int32(os.Getpid()) ||
		peer.Uid != uint32(os.Geteuid()) || peer.Gid != uint32(os.Getegid()) {
		if process != nil {
			_ = process.Kill()
			_, _ = process.Wait()
		}
		_ = syscall.Close(parentFD)
		_ = syscall.Close(pidfd)
		return ProtectedEndpointV1{}, failure("CSE3001", "protected endpoint peer identity mismatch")
	}
	return ProtectedEndpointV1{
		Process:   process,
		PIDFD:     pidfd,
		ControlFD: parentFD,
	}, nil
}

// RunEndpointExecHelperV1 handles only the private self-launch mode used
// between fork and the descriptor-bound target exec.
func RunEndpointExecHelperV1(arguments []string) (bool, error) {
	if len(arguments) == 0 || arguments[0] != endpointExecHelperArgumentV1 {
		return false, nil
	}
	if len(arguments) != 2 || arguments[1] == "" {
		return true, failure("CSE3001", "protected endpoint helper argv drifted")
	}
	argv, err := syscall.SlicePtrFromStrings([]string{arguments[1]})
	if err != nil {
		return true, failure("CSE3001", "protected endpoint target argv is invalid")
	}
	environment, err := syscall.SlicePtrFromStrings([]string{})
	if err != nil {
		return true, failure("CSE3001", "protected endpoint environment is invalid")
	}
	emptyPath := []byte{0}

	controlFlags, err := fcntlGetV6(3, syscall.F_GETFL)
	if err != nil || int(controlFlags)&syscall.O_ACCMODE != syscall.O_RDWR {
		return true, failure("CSE3001", "protected endpoint fd3 is not bidirectional")
	}
	controlFDFlags, err := fcntlGetV6(3, syscall.F_GETFD)
	if err != nil || controlFDFlags&syscall.FD_CLOEXEC != 0 {
		return true, failure("CSE3001", "protected endpoint fd3 exec inheritance drifted")
	}
	controlType, err := syscall.GetsockoptInt(3, syscall.SOL_SOCKET, syscall.SO_TYPE)
	if err != nil || controlType != syscall.SOCK_SEQPACKET {
		return true, failure("CSE3001", "protected endpoint fd3 is not SOCK_SEQPACKET")
	}
	passcred, err := syscall.GetsockoptInt(3, syscall.SOL_SOCKET, syscall.SO_PASSCRED)
	if err != nil || passcred != 1 {
		return true, failure("CSE3001", "protected endpoint fd3 lacks SO_PASSCRED")
	}
	execFlags, err := fcntlGetV6(4, syscall.F_GETFL)
	if err != nil || int(execFlags)&syscall.O_ACCMODE != syscall.O_RDONLY {
		return true, failure("CSE3001", "protected endpoint fd4 is not a read-only ELF")
	}
	var executableStat syscall.Stat_t
	if err := syscall.Fstat(4, &executableStat); err != nil ||
		executableStat.Mode&syscall.S_IFMT != syscall.S_IFREG || executableStat.Size < 1 {
		return true, failure("CSE3001", "protected endpoint fd4 identity drifted")
	}
	if _, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		4,
		syscall.F_SETFD,
		syscall.FD_CLOEXEC,
	); errno != 0 {
		return true, failure("CSE3001", "protect endpoint executable descriptor: %v", errno)
	}
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		return true, failure("CSE3001", "protected endpoint descriptor limit is unavailable")
	}
	for fd := 5; uint64(fd) < limit.Cur; fd++ {
		_ = syscall.Close(fd)
	}
	for fd := 0; fd < 3; fd++ {
		_ = syscall.Close(fd)
	}
	_, _, errno := syscall.RawSyscall6(
		endpointSYSExecveatV1,
		4,
		uintptr(unsafe.Pointer(&emptyPath[0])),
		uintptr(unsafe.Pointer(&argv[0])),
		uintptr(unsafe.Pointer(&environment[0])),
		endpointATEmptyPathV1,
		0,
	)
	return true, failure("CSE3001", "protected endpoint execveat failed: %s", fmt.Sprint(errno))
}
