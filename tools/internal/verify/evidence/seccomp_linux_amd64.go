//go:build linux && amd64

package evidence

import (
	"syscall"
	"unsafe"
)

// The launcher installs this only for the recording process. If installation
// fails, the parent continues to use full PTRACE_SYSCALL tracing.
func installTraceFilter() error {
	const (
		bpfLoadWord   = 0x20
		bpfEqual      = 0x15
		bpfGreater    = 0x25
		bpfReturn     = 0x06
		auditAMD64    = 0xc000003e
		returnTrace   = 0x7ff00000
		returnAllow   = 0x7fff0000
		setNoNewPrivs = 38
		setModeFilter = 1
	)
	filters := []syscall.SockFilter{
		{Code: bpfLoadWord, K: 4},
		{Code: bpfEqual, Jt: 1, K: auditAMD64},
		{Code: bpfReturn, K: returnTrace},
		{Code: bpfLoadWord, K: 0},
	}
	for number, policy := range syscallPolicyTable {
		if policy.class != syscallOther {
			filters = append(filters, syscall.SockFilter{Code: bpfEqual, Jf: 1, K: uint32(number)},
				syscall.SockFilter{Code: bpfReturn, K: returnTrace})
		}
	}
	filters = append(filters,
		syscall.SockFilter{Code: bpfGreater, Jf: 1, K: uint32(len(syscallPolicyTable) - 1)},
		syscall.SockFilter{Code: bpfReturn, K: returnTrace},
		syscall.SockFilter{Code: bpfReturn, K: returnAllow})
	program := syscall.SockFprog{Len: uint16(len(filters)), Filter: &filters[0]}
	_, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, setNoNewPrivs, 1, 0, 0, 0, 0)
	if errno != 0 {
		return errno
	}
	_, _, errno = syscall.RawSyscall(sysSeccomp, setModeFilter, 0, uintptr(unsafe.Pointer(&program)))
	if errno != 0 {
		return errno
	}
	return nil
}
