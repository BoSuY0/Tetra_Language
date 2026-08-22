//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"unsafe"
)

const (
	executableIdentitySYSMemfdCreateV1 = 319
	executableIdentitySYSExecveatV1    = 322
	executableIdentityFAddSealsV1      = 1033
	executableIdentityATEmptyPathV1    = 0x1000
	executableIdentityMFDFlagsV1       = 0x0001 | 0x0002
)

// MaterializeSealedExecutableV1 copies one descriptor-bound executable into a
// new sealable memfd, verifies its digest and exact seals, and returns a
// read-only non-CLOEXEC descriptor. The /proc/self/fd operation only downgrades
// the already-authenticated memfd access mode. It is not an identity or launch
// fallback. ExecSealedExecutableV1 launches the returned object directly.
func MaterializeSealedExecutableV1(
	sourceFD int,
	expectedSHA256 [32]byte,
) (*os.File, error) {
	if sourceFD < 0 || digestIsZero(expectedSHA256) {
		return nil, failure("CSE3001", "sealed executable source or digest is invalid")
	}
	raw, err := readStableRegularFDV6(sourceFD, 1<<30)
	if err != nil || sha256.Sum256(raw) != expectedSHA256 {
		return nil, failure("CSE3001", "sealed executable source digest mismatch")
	}
	name := append([]byte("tetra-control-seal-executable-v1"), 0)
	created, _, errno := syscall.Syscall(
		executableIdentitySYSMemfdCreateV1,
		uintptr(unsafe.Pointer(&name[0])),
		executableIdentityMFDFlagsV1,
		0,
	)
	if errno != 0 {
		return nil, failure("CSE3001", "create sealed executable memfd: %v", errno)
	}
	writableFD := int(created)
	fail := func(cause error) (*os.File, error) {
		_ = syscall.Close(writableFD)
		return nil, cause
	}
	if err := syscall.Fchmod(writableFD, 0o500); err != nil {
		return fail(failure("CSE3001", "mark sealed executable executable: %v", err))
	}
	for offset := 0; offset < len(raw); {
		written, err := syscall.Pwrite(writableFD, raw[offset:], int64(offset))
		if err == syscall.EINTR {
			continue
		}
		if err != nil || written <= 0 {
			return fail(failure("CSE3001", "write sealed executable: %v", err))
		}
		offset += written
	}
	if err := syscall.Fsync(writableFD); err != nil {
		return fail(failure("CSE3001", "sync sealed executable: %v", err))
	}
	if _, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		uintptr(writableFD),
		executableIdentityFAddSealsV1,
		runtimeInputRequiredSealsV8,
	); errno != 0 {
		return fail(failure("CSE3001", "seal executable object: %v", errno))
	}
	seals, err := fcntlGetV6(writableFD, runtimeInputFGetSealsV8)
	if err != nil || seals != runtimeInputRequiredSealsV8 {
		return fail(failure("CSE3001", "sealed executable seal readback mismatch"))
	}
	var writableStat syscall.Stat_t
	if err := syscall.Fstat(writableFD, &writableStat); err != nil ||
		writableStat.Mode&syscall.S_IFMT != syscall.S_IFREG ||
		writableStat.Size != int64(len(raw)) {
		return fail(failure("CSE3001", "sealed executable identity mismatch"))
	}
	readOnlyFD, err := syscall.Open(
		"/proc/self/fd/"+strconv.Itoa(writableFD),
		syscall.O_RDONLY,
		0,
	)
	if err != nil {
		return fail(failure("CSE3001", "rebind sealed executable read-only: %v", err))
	}
	var readOnlyStat syscall.Stat_t
	if err := syscall.Fstat(readOnlyFD, &readOnlyStat); err != nil ||
		!sameRegularIdentityV6(writableStat, readOnlyStat) ||
		writableStat.Size != readOnlyStat.Size {
		_ = syscall.Close(readOnlyFD)
		return fail(failure("CSE3001", "read-only sealed executable identity mismatch"))
	}
	if err := syscall.Close(writableFD); err != nil {
		writableFD = -1
		_ = syscall.Close(readOnlyFD)
		return nil, failure("CSE3001", "close writable sealed executable handle: %v", err)
	}
	writableFD = -1
	verifiedRaw, err := readStableSealedExecutableFDV8(readOnlyFD)
	if err != nil || sha256.Sum256(verifiedRaw) != expectedSHA256 {
		_ = syscall.Close(readOnlyFD)
		return nil, failure("CSE3001", "sealed executable final readback mismatch")
	}
	result := os.NewFile(uintptr(readOnlyFD), "tetra-control-seal-executable-v1")
	if result == nil {
		_ = syscall.Close(readOnlyFD)
		return nil, failure("CSE3001", "sealed executable descriptor is unavailable")
	}
	return result, nil
}

// ExecSealedExecutableV1 verifies and executes only the exact sealed fd19
// object with execveat(AT_EMPTY_PATH). fd19 remains read-only after exec.
func ExecSealedExecutableV1(
	executableFD int,
	expectedSHA256 [32]byte,
	argv []string,
	environment []string,
) error {
	if executableFD != 19 || digestIsZero(expectedSHA256) || len(argv) == 0 || argv[0] == "" {
		return failure("CSE3001", "sealed executable launch authority is invalid")
	}
	raw, err := readStableSealedExecutableFDV8(executableFD)
	if err != nil || sha256.Sum256(raw) != expectedSHA256 {
		return failure("CSE3001", "sealed executable launch digest mismatch")
	}
	argvPointers, err := syscall.SlicePtrFromStrings(argv)
	if err != nil {
		return failure("CSE3001", "sealed executable argv is invalid: %v", err)
	}
	environmentPointers, err := syscall.SlicePtrFromStrings(environment)
	if err != nil {
		return failure("CSE3001", "sealed executable environment is invalid: %v", err)
	}
	emptyPath := []byte{0}
	_, _, errno := syscall.RawSyscall6(
		executableIdentitySYSExecveatV1,
		uintptr(executableFD),
		uintptr(unsafe.Pointer(&emptyPath[0])),
		uintptr(unsafe.Pointer(&argvPointers[0])),
		uintptr(unsafe.Pointer(&environmentPointers[0])),
		executableIdentityATEmptyPathV1,
		0,
	)
	return failure("CSE3001", "sealed executable execveat failed: %s", fmt.Sprint(errno))
}
