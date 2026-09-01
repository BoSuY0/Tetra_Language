//go:build linux && amd64

package controlseal

import "syscall"

// ObserveControlChannelBindingV1 derives the fd3 binding from the live
// controller-owned Unix seqpacket endpoint. It trusts no caller-supplied
// socket identity value.
func ObserveControlChannelBindingV1(
	fd int,
	attemptBindingSHA256 [32]byte,
	executionGenerationID [32]byte,
	role uint32,
	childIdentitySHA256 [32]byte,
	controllerIdentitySHA256 [32]byte,
) (ControlChannelBindingV1, error) {
	var result ControlChannelBindingV1
	if fd < 0 || (role != TraceRoleCandidate && role != TraceRoleWorker) {
		return result, failure("CSE3002", "control-channel observation input is invalid")
	}
	fdFlags, err := fcntlGetV6(fd, syscall.F_GETFD)
	if err != nil || fdFlags&syscall.FD_CLOEXEC == 0 {
		return result, failure("CSE3002", "control-channel descriptor flags drifted")
	}
	domain, domainErr := syscall.GetsockoptInt(
		fd,
		bootstrapResourceSOLSocketV11,
		bootstrapResourceSODomainV11,
	)
	socketType, typeErr := syscall.GetsockoptInt(
		fd,
		syscall.SOL_SOCKET,
		syscall.SO_TYPE,
	)
	protocol, protocolErr := syscall.GetsockoptInt(
		fd,
		bootstrapResourceSOLSocketV11,
		bootstrapResourceSOProtocolV11,
	)
	passcred, passcredErr := syscall.GetsockoptInt(
		fd,
		syscall.SOL_SOCKET,
		syscall.SO_PASSCRED,
	)
	if domainErr != nil || typeErr != nil || protocolErr != nil || passcredErr != nil ||
		domain != syscall.AF_UNIX || socketType != syscall.SOCK_SEQPACKET ||
		protocol != 0 || passcred != 1 {
		return result, failure("CSE3002", "control-channel socket profile drifted")
	}
	cookie, err := socketCookieV1(fd)
	if err != nil || cookie == 0 {
		return result, failure("CSE3002", "control-channel socket cookie is invalid")
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil ||
		stat.Mode&syscall.S_IFMT != syscall.S_IFSOCK || stat.Dev == 0 || stat.Ino == 0 {
		return result, failure("CSE3002", "control-channel stat identity is invalid")
	}
	result = ControlChannelBindingV1{
		AttemptBindingSHA256:     attemptBindingSHA256,
		ExecutionGenerationID:    executionGenerationID,
		Role:                     role,
		ChildIdentitySHA256:      childIdentitySHA256,
		ControllerIdentitySHA256: controllerIdentitySHA256,
		SocketCookie:             cookie,
		StDev:                    uint64(stat.Dev),
		StIno:                    uint64(stat.Ino),
		Passcred:                 uint32(passcred),
	}
	if _, err := result.DigestV1(); err != nil {
		return ControlChannelBindingV1{}, err
	}
	return result, nil
}
