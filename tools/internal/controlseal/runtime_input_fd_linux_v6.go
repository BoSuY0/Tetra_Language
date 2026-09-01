//go:build linux

package controlseal

import (
	"bytes"
	"errors"
	"fmt"
	"syscall"
)

const (
	runtimeInputFGetSealsV8     = 1034
	runtimeInputRequiredSealsV8 = 0x0f
)

var runtimeInputMaximumBytesV6 = [...]int64{
	1 << 30,
	1 << 30,
	1 << 30,
	2 << 20,
	16 << 20,
	2 << 20,
	64 << 20,
	16 << 20,
	16 << 20,
	16 << 20,
	2 << 20,
	16 << 20,
	16 << 20,
}

// LoadRuntimeInputClosureV6 reads only the declared regular descriptors. It
// rejects descriptor reuse, write-capable inputs, unstable identities, and
// every digest mismatch before returning any trusted bytes.
func LoadRuntimeInputClosureV6(
	contractFD int,
	fds RuntimeInputFDsV6,
) (RuntimeInputClosureV6, error) {
	contractRaw, inputs, err := loadRuntimeInputBytesV6(contractFD, fds)
	if err != nil {
		return RuntimeInputClosureV6{}, err
	}
	contract, err := ParseCaptureContractV6(contractRaw)
	if err != nil {
		return RuntimeInputClosureV6{}, err
	}
	if err := ValidateRuntimeInputDigestsV6(contract, inputs); err != nil {
		return RuntimeInputClosureV6{}, err
	}
	return RuntimeInputClosureV6{Contract: contract, Inputs: inputs}, nil
}

// LoadRuntimeInputClosureV7 binds the same immutable descriptor set to the
// exact C7 contract before the trace exchange or child launch.
func LoadRuntimeInputClosureV7(
	contractFD int,
	fds RuntimeInputFDsV7,
) (RuntimeInputClosureV7, error) {
	contractRaw, inputs, err := loadRuntimeInputBytesV6(contractFD, fds)
	if err != nil {
		return RuntimeInputClosureV7{}, err
	}
	contract, err := ParseCaptureContractV7(contractRaw)
	if err != nil {
		return RuntimeInputClosureV7{}, err
	}
	if err := ValidateRuntimeInputDigestsV7(contract, inputs); err != nil {
		return RuntimeInputClosureV7{}, err
	}
	return RuntimeInputClosureV7{Contract: contract, Inputs: inputs}, nil
}

// LoadCaptureRuntimeInputClosureV8 reads the exact C8 producer closure. fd19
// must be the non-CLOEXEC, read-only, exactly sealed execveat source whose
// bytes match capture_producer_binding_sha256.
func LoadCaptureRuntimeInputClosureV8(
	contractFD int,
	fds RuntimeInputFDsV8,
) (RuntimeInputClosureV8, error) {
	return loadRuntimeInputClosureV8(contractFD, fds, false)
}

// LoadValidatorRuntimeInputClosureV8 reads the exact C8 validator closure.
// It rejects the capture producer executable or any other fd19 substitution.
func LoadValidatorRuntimeInputClosureV8(
	contractFD int,
	fds RuntimeInputFDsV8,
) (RuntimeInputClosureV8, error) {
	return loadRuntimeInputClosureV8(contractFD, fds, true)
}

func LoadCaptureRuntimeInputClosureV9(
	contractFD int,
	fds RuntimeInputFDsV9,
) (RuntimeInputClosureV9, error) {
	return loadRuntimeInputClosureV9(contractFD, fds, false)
}

func LoadValidatorRuntimeInputClosureV9(
	contractFD int,
	fds RuntimeInputFDsV9,
) (RuntimeInputClosureV9, error) {
	return loadRuntimeInputClosureV9(contractFD, fds, true)
}

func LoadCaptureRuntimeInputClosureV10(
	contractFD int,
	fds RuntimeInputFDsV10,
) (RuntimeInputClosureV10, error) {
	return loadRuntimeInputClosureV10(contractFD, fds, false)
}

func LoadValidatorRuntimeInputClosureV10(
	contractFD int,
	fds RuntimeInputFDsV10,
) (RuntimeInputClosureV10, error) {
	return loadRuntimeInputClosureV10(contractFD, fds, true)
}

func LoadCaptureRuntimeInputClosureV11(
	contractFD int,
	fds RuntimeInputFDsV11,
) (RuntimeInputClosureV11, error) {
	return loadRuntimeInputClosureV11(contractFD, fds, false)
}

func LoadValidatorRuntimeInputClosureV11(
	contractFD int,
	fds RuntimeInputFDsV11,
) (RuntimeInputClosureV11, error) {
	return loadRuntimeInputClosureV11(contractFD, fds, true)
}

func LoadCaptureRuntimeInputClosureV13(
	contractFD int,
	fds RuntimeInputFDsV13,
) (RuntimeInputClosureV13, error) {
	return loadRuntimeInputClosureV13(contractFD, fds, false)
}

func LoadValidatorRuntimeInputClosureV13(
	contractFD int,
	fds RuntimeInputFDsV13,
) (RuntimeInputClosureV13, error) {
	return loadRuntimeInputClosureV13(contractFD, fds, true)
}

func LoadCaptureRuntimeInputClosureV14(
	contractFD int,
	fds RuntimeInputFDsV14,
) (RuntimeInputClosureV14, error) {
	return loadRuntimeInputClosureV14(contractFD, fds, false)
}

func LoadValidatorRuntimeInputClosureV14(
	contractFD int,
	fds RuntimeInputFDsV14,
) (RuntimeInputClosureV14, error) {
	return loadRuntimeInputClosureV14(contractFD, fds, true)
}

func LoadCaptureRuntimeInputClosureV15(
	contractFD int,
	fds RuntimeInputFDsV15,
) (RuntimeInputClosureV15, error) {
	return loadRuntimeInputClosureV15(contractFD, fds, false)
}

func LoadValidatorRuntimeInputClosureV15(
	contractFD int,
	fds RuntimeInputFDsV15,
) (RuntimeInputClosureV15, error) {
	return loadRuntimeInputClosureV15(contractFD, fds, true)
}

func loadRuntimeInputClosureV15(
	contractFD int,
	fds RuntimeInputFDsV15,
	validator bool,
) (RuntimeInputClosureV15, error) {
	baseFDs := runtimeInputFDsV6FromV8(fds)
	if fds.CurrentExecutable < 0 ||
		fds.CurrentExecutable == contractFD ||
		runtimeInputFDIsInV6(fds.CurrentExecutable, baseFDs) {
		return RuntimeInputClosureV15{},
			failure("CSE3001", "C15 current-executable descriptor is absent or aliased")
	}
	contractRaw, baseInputs, err := loadRuntimeInputBytesV6(contractFD, baseFDs)
	if err != nil {
		return RuntimeInputClosureV15{}, err
	}
	currentExecutable, err := readStableSealedExecutableFDV8(fds.CurrentExecutable)
	if err != nil {
		return RuntimeInputClosureV15{}, err
	}
	contract, err := ParseCaptureContractV15(contractRaw)
	if err != nil {
		return RuntimeInputClosureV15{}, err
	}
	inputs := runtimeInputBytesV8FromV6(baseInputs, currentExecutable)
	if validator {
		err = ValidateValidatorRuntimeInputDigestsV15(contract, inputs)
	} else {
		err = ValidateCaptureRuntimeInputDigestsV15(contract, inputs)
	}
	if err != nil {
		return RuntimeInputClosureV15{}, err
	}
	return RuntimeInputClosureV15{Contract: contract, Inputs: inputs}, nil
}

func loadRuntimeInputClosureV14(
	contractFD int,
	fds RuntimeInputFDsV14,
	validator bool,
) (RuntimeInputClosureV14, error) {
	baseFDs := runtimeInputFDsV6FromV8(fds)
	if fds.CurrentExecutable < 0 ||
		fds.CurrentExecutable == contractFD ||
		runtimeInputFDIsInV6(fds.CurrentExecutable, baseFDs) {
		return RuntimeInputClosureV14{},
			failure("CSE3001", "C14 current-executable descriptor is absent or aliased")
	}
	contractRaw, baseInputs, err := loadRuntimeInputBytesV6(contractFD, baseFDs)
	if err != nil {
		return RuntimeInputClosureV14{}, err
	}
	currentExecutable, err := readStableSealedExecutableFDV8(fds.CurrentExecutable)
	if err != nil {
		return RuntimeInputClosureV14{}, err
	}
	contract, err := ParseCaptureContractV14(contractRaw)
	if err != nil {
		return RuntimeInputClosureV14{}, err
	}
	inputs := runtimeInputBytesV8FromV6(baseInputs, currentExecutable)
	if validator {
		err = ValidateValidatorRuntimeInputDigestsV14(contract, inputs)
	} else {
		err = ValidateCaptureRuntimeInputDigestsV14(contract, inputs)
	}
	if err != nil {
		return RuntimeInputClosureV14{}, err
	}
	return RuntimeInputClosureV14{Contract: contract, Inputs: inputs}, nil
}

func loadRuntimeInputClosureV13(
	contractFD int,
	fds RuntimeInputFDsV13,
	validator bool,
) (RuntimeInputClosureV13, error) {
	baseFDs := runtimeInputFDsV6FromV8(fds)
	if fds.CurrentExecutable < 0 ||
		fds.CurrentExecutable == contractFD ||
		runtimeInputFDIsInV6(fds.CurrentExecutable, baseFDs) {
		return RuntimeInputClosureV13{},
			failure("CSE3001", "C13 current-executable descriptor is absent or aliased")
	}
	contractRaw, baseInputs, err := loadRuntimeInputBytesV6(contractFD, baseFDs)
	if err != nil {
		return RuntimeInputClosureV13{}, err
	}
	currentExecutable, err := readStableSealedExecutableFDV8(fds.CurrentExecutable)
	if err != nil {
		return RuntimeInputClosureV13{}, err
	}
	contract, err := ParseCaptureContractV13(contractRaw)
	if err != nil {
		return RuntimeInputClosureV13{}, err
	}
	inputs := runtimeInputBytesV8FromV6(baseInputs, currentExecutable)
	if validator {
		err = ValidateValidatorRuntimeInputDigestsV13(contract, inputs)
	} else {
		err = ValidateCaptureRuntimeInputDigestsV13(contract, inputs)
	}
	if err != nil {
		return RuntimeInputClosureV13{}, err
	}
	return RuntimeInputClosureV13{Contract: contract, Inputs: inputs}, nil
}

func loadRuntimeInputClosureV11(
	contractFD int,
	fds RuntimeInputFDsV11,
	validator bool,
) (RuntimeInputClosureV11, error) {
	baseFDs := runtimeInputFDsV6FromV8(fds)
	if fds.CurrentExecutable < 0 ||
		fds.CurrentExecutable == contractFD ||
		runtimeInputFDIsInV6(fds.CurrentExecutable, baseFDs) {
		return RuntimeInputClosureV11{},
			failure("CSE3001", "C11 current-executable descriptor is absent or aliased")
	}
	contractRaw, baseInputs, err := loadRuntimeInputBytesV6(contractFD, baseFDs)
	if err != nil {
		return RuntimeInputClosureV11{}, err
	}
	currentExecutable, err := readStableSealedExecutableFDV8(fds.CurrentExecutable)
	if err != nil {
		return RuntimeInputClosureV11{}, err
	}
	contract, err := ParseCaptureContractV11(contractRaw)
	if err != nil {
		return RuntimeInputClosureV11{}, err
	}
	inputs := runtimeInputBytesV8FromV6(baseInputs, currentExecutable)
	if validator {
		err = ValidateValidatorRuntimeInputDigestsV11(contract, inputs)
	} else {
		err = ValidateCaptureRuntimeInputDigestsV11(contract, inputs)
	}
	if err != nil {
		return RuntimeInputClosureV11{}, err
	}
	return RuntimeInputClosureV11{Contract: contract, Inputs: inputs}, nil
}

func loadRuntimeInputClosureV10(
	contractFD int,
	fds RuntimeInputFDsV10,
	validator bool,
) (RuntimeInputClosureV10, error) {
	baseFDs := runtimeInputFDsV6FromV8(fds)
	if fds.CurrentExecutable < 0 ||
		fds.CurrentExecutable == contractFD ||
		runtimeInputFDIsInV6(fds.CurrentExecutable, baseFDs) {
		return RuntimeInputClosureV10{},
			failure("CSE3001", "C10 current-executable descriptor is absent or aliased")
	}
	contractRaw, baseInputs, err := loadRuntimeInputBytesV6(contractFD, baseFDs)
	if err != nil {
		return RuntimeInputClosureV10{}, err
	}
	currentExecutable, err := readStableSealedExecutableFDV8(fds.CurrentExecutable)
	if err != nil {
		return RuntimeInputClosureV10{}, err
	}
	contract, err := ParseCaptureContractV10(contractRaw)
	if err != nil {
		return RuntimeInputClosureV10{}, err
	}
	inputs := runtimeInputBytesV8FromV6(baseInputs, currentExecutable)
	if validator {
		err = ValidateValidatorRuntimeInputDigestsV10(contract, inputs)
	} else {
		err = ValidateCaptureRuntimeInputDigestsV10(contract, inputs)
	}
	if err != nil {
		return RuntimeInputClosureV10{}, err
	}
	return RuntimeInputClosureV10{Contract: contract, Inputs: inputs}, nil
}

func loadRuntimeInputClosureV9(
	contractFD int,
	fds RuntimeInputFDsV9,
	validator bool,
) (RuntimeInputClosureV9, error) {
	baseFDs := runtimeInputFDsV6FromV8(fds)
	if fds.CurrentExecutable < 0 ||
		fds.CurrentExecutable == contractFD ||
		runtimeInputFDIsInV6(fds.CurrentExecutable, baseFDs) {
		return RuntimeInputClosureV9{},
			failure("CSE3001", "C9 current-executable descriptor is absent or aliased")
	}
	contractRaw, baseInputs, err := loadRuntimeInputBytesV6(contractFD, baseFDs)
	if err != nil {
		return RuntimeInputClosureV9{}, err
	}
	currentExecutable, err := readStableSealedExecutableFDV8(fds.CurrentExecutable)
	if err != nil {
		return RuntimeInputClosureV9{}, err
	}
	contract, err := ParseCaptureContractV9(contractRaw)
	if err != nil {
		return RuntimeInputClosureV9{}, err
	}
	inputs := runtimeInputBytesV8FromV6(baseInputs, currentExecutable)
	if validator {
		err = ValidateValidatorRuntimeInputDigestsV9(contract, inputs)
	} else {
		err = ValidateCaptureRuntimeInputDigestsV9(contract, inputs)
	}
	if err != nil {
		return RuntimeInputClosureV9{}, err
	}
	return RuntimeInputClosureV9{Contract: contract, Inputs: inputs}, nil
}

func loadRuntimeInputClosureV8(
	contractFD int,
	fds RuntimeInputFDsV8,
	validator bool,
) (RuntimeInputClosureV8, error) {
	baseFDs := runtimeInputFDsV6FromV8(fds)
	if fds.CurrentExecutable < 0 ||
		fds.CurrentExecutable == contractFD ||
		runtimeInputFDIsInV6(fds.CurrentExecutable, baseFDs) {
		return RuntimeInputClosureV8{},
			failure("CSE3001", "C8 current-executable descriptor is absent or aliased")
	}
	contractRaw, baseInputs, err := loadRuntimeInputBytesV6(contractFD, baseFDs)
	if err != nil {
		return RuntimeInputClosureV8{}, err
	}
	currentExecutable, err := readStableSealedExecutableFDV8(fds.CurrentExecutable)
	if err != nil {
		return RuntimeInputClosureV8{}, err
	}
	contract, err := ParseCaptureContractV8(contractRaw)
	if err != nil {
		return RuntimeInputClosureV8{}, err
	}
	inputs := runtimeInputBytesV8FromV6(baseInputs, currentExecutable)
	if validator {
		err = ValidateValidatorRuntimeInputDigestsV8(contract, inputs)
	} else {
		err = ValidateCaptureRuntimeInputDigestsV8(contract, inputs)
	}
	if err != nil {
		return RuntimeInputClosureV8{}, err
	}
	return RuntimeInputClosureV8{Contract: contract, Inputs: inputs}, nil
}

func runtimeInputFDsV6FromV8(fds RuntimeInputFDsV8) RuntimeInputFDsV6 {
	return RuntimeInputFDsV6{
		CandidateELF:        fds.CandidateELF,
		WorkerELF:           fds.WorkerELF,
		ControllerELF:       fds.ControllerELF,
		PolicyTemplate:      fds.PolicyTemplate,
		CallsiteManifest:    fds.CallsiteManifest,
		CompilerReceipt:     fds.CompilerReceipt,
		SeccompObjectBundle: fds.SeccompObjectBundle,
		CandidatePolicy:     fds.CandidatePolicy,
		WorkerPolicy:        fds.WorkerPolicy,
		ControllerPolicy:    fds.ControllerPolicy,
		SeccompFinal:        fds.SeccompFinal,
		RTMManifest:         fds.RTMManifest,
		RTMLinkEvidence:     fds.RTMLinkEvidence,
	}
}

func runtimeInputFDIsInV6(fd int, fds RuntimeInputFDsV6) bool {
	for _, current := range [...]int{
		fds.CandidateELF,
		fds.WorkerELF,
		fds.ControllerELF,
		fds.PolicyTemplate,
		fds.CallsiteManifest,
		fds.CompilerReceipt,
		fds.SeccompObjectBundle,
		fds.CandidatePolicy,
		fds.WorkerPolicy,
		fds.ControllerPolicy,
		fds.SeccompFinal,
		fds.RTMManifest,
		fds.RTMLinkEvidence,
	} {
		if current == fd {
			return true
		}
	}
	return false
}

func runtimeInputBytesV8FromV6(
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
) RuntimeInputBytesV8 {
	return RuntimeInputBytesV8{
		CandidateELF:        inputs.CandidateELF,
		WorkerELF:           inputs.WorkerELF,
		ControllerELF:       inputs.ControllerELF,
		PolicyTemplate:      inputs.PolicyTemplate,
		CallsiteManifest:    inputs.CallsiteManifest,
		CompilerReceipt:     inputs.CompilerReceipt,
		SeccompObjectBundle: inputs.SeccompObjectBundle,
		CandidatePolicy:     inputs.CandidatePolicy,
		WorkerPolicy:        inputs.WorkerPolicy,
		ControllerPolicy:    inputs.ControllerPolicy,
		SeccompFinal:        inputs.SeccompFinal,
		RTMManifest:         inputs.RTMManifest,
		RTMLinkEvidence:     inputs.RTMLinkEvidence,
		CurrentExecutable:   currentExecutable,
	}
}

func readStableSealedExecutableFDV8(fd int) ([]byte, error) {
	flags, err := fcntlGetV6(fd, syscall.F_GETFL)
	if err != nil || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY ||
		int(flags)&syscall.O_APPEND != 0 {
		return nil, failure("CSE3001", "C8 current-executable fd19 is not read-only")
	}
	fdFlags, err := fcntlGetV6(fd, syscall.F_GETFD)
	if err != nil || fdFlags&syscall.FD_CLOEXEC != 0 {
		return nil, failure("CSE3001", "C8 current-executable fd19 is not preserved across exec")
	}
	seals, err := fcntlGetV6(fd, runtimeInputFGetSealsV8)
	if err != nil || seals != runtimeInputRequiredSealsV8 {
		return nil, failure("CSE3001", "C8 current-executable fd19 lacks exact seals")
	}
	var before syscall.Stat_t
	if err := syscall.Fstat(fd, &before); err != nil ||
		before.Mode&syscall.S_IFMT != syscall.S_IFREG ||
		before.Size < 1 || before.Size > 1<<30 {
		return nil, failure("CSE3001", "C8 current-executable fd19 is not a bounded regular object")
	}
	raw := make([]byte, int(before.Size))
	if err := preadFullV6(fd, raw); err != nil {
		return nil, err
	}
	var after syscall.Stat_t
	if err := syscall.Fstat(fd, &after); err != nil ||
		!sameRegularSnapshotV6(before, after) {
		return nil, failure("CSE3001", "C8 current-executable fd19 changed during read")
	}
	afterSeals, err := fcntlGetV6(fd, runtimeInputFGetSealsV8)
	if err != nil || afterSeals != runtimeInputRequiredSealsV8 {
		return nil, failure("CSE3001", "C8 current-executable fd19 seals changed during read")
	}
	return raw, nil
}

func loadRuntimeInputBytesV6(
	contractFD int,
	fds RuntimeInputFDsV6,
) ([]byte, RuntimeInputBytesV6, error) {
	descriptors := [...]int{
		fds.CandidateELF,
		fds.WorkerELF,
		fds.ControllerELF,
		fds.PolicyTemplate,
		fds.CallsiteManifest,
		fds.CompilerReceipt,
		fds.SeccompObjectBundle,
		fds.CandidatePolicy,
		fds.WorkerPolicy,
		fds.ControllerPolicy,
		fds.SeccompFinal,
		fds.RTMManifest,
		fds.RTMLinkEvidence,
	}
	seen := map[int]struct{}{contractFD: {}}
	if contractFD < 0 {
		return nil, RuntimeInputBytesV6{}, failure(
			"CSE3001",
			"capture contract descriptor is invalid",
		)
	}
	for _, fd := range descriptors {
		if fd < 0 {
			return nil, RuntimeInputBytesV6{}, failure("CSE3001", "runtime descriptor is invalid")
		}
		if _, duplicate := seen[fd]; duplicate {
			return nil, RuntimeInputBytesV6{}, failure("CSE3001", "runtime descriptors are aliased")
		}
		seen[fd] = struct{}{}
	}
	contractRaw, err := readStableRegularFDV6(contractFD, maxCaptureContractBytesV6)
	if err != nil {
		return nil, RuntimeInputBytesV6{}, err
	}
	raw := make([][]byte, len(descriptors))
	for index, fd := range descriptors {
		raw[index], err = readStableRegularFDV6(fd, runtimeInputMaximumBytesV6[index])
		if err != nil {
			return nil, RuntimeInputBytesV6{}, err
		}
	}
	inputs := RuntimeInputBytesV6{
		CandidateELF: raw[0], WorkerELF: raw[1], ControllerELF: raw[2],
		PolicyTemplate: raw[3], CallsiteManifest: raw[4], CompilerReceipt: raw[5],
		SeccompObjectBundle: raw[6], CandidatePolicy: raw[7], WorkerPolicy: raw[8],
		ControllerPolicy: raw[9], SeccompFinal: raw[10],
		RTMManifest: raw[11], RTMLinkEvidence: raw[12],
	}
	return contractRaw, inputs, nil
}

// WriteNewOutputFDV6 publishes one bounded byte string to a new empty regular
// O_RDWR descriptor and verifies exact readback before success.
func WriteNewOutputFDV6(fd int, raw []byte, maximum int64) error {
	if fd < 0 || len(raw) == 0 || int64(len(raw)) > maximum || maximum <= 0 {
		return failure("CSE3001", "C6 output byte bound is invalid")
	}
	flags, err := fcntlGetV6(fd, syscall.F_GETFL)
	if err != nil || int(flags)&syscall.O_ACCMODE != syscall.O_RDWR ||
		int(flags)&syscall.O_APPEND != 0 {
		return failure("CSE3001", "C6 output descriptor is not exact O_RDWR")
	}
	if err := setCloseOnExecV6(fd); err != nil {
		return err
	}
	var before syscall.Stat_t
	if err := syscall.Fstat(fd, &before); err != nil ||
		before.Mode&syscall.S_IFMT != syscall.S_IFREG || before.Size != 0 {
		return failure("CSE3001", "C6 output descriptor is not a new empty regular object")
	}
	for offset := 0; offset < len(raw); {
		written, err := syscall.Pwrite(fd, raw[offset:], int64(offset))
		if err == syscall.EINTR {
			continue
		}
		if err != nil || written <= 0 {
			return failure("CSE3001", "write C6 output: %v", err)
		}
		offset += written
	}
	if err := syscall.Fsync(fd); err != nil {
		return failure("CSE3001", "sync C6 output: %v", err)
	}
	var after syscall.Stat_t
	if err := syscall.Fstat(fd, &after); err != nil ||
		!sameRegularIdentityV6(before, after) || after.Size != int64(len(raw)) {
		return failure("CSE3001", "C6 output identity changed during write")
	}
	replay := make([]byte, len(raw))
	if err := preadFullV6(fd, replay); err != nil || !bytes.Equal(raw, replay) {
		return failure("CSE3001", "C6 output readback mismatch")
	}
	return nil
}

func readStableRegularFDV6(fd int, maximum int64) ([]byte, error) {
	flags, err := fcntlGetV6(fd, syscall.F_GETFL)
	if err != nil || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY {
		return nil, failure("CSE3001", "C6 input descriptor is not read-only")
	}
	if err := setCloseOnExecV6(fd); err != nil {
		return nil, err
	}
	var before syscall.Stat_t
	if err := syscall.Fstat(fd, &before); err != nil ||
		before.Mode&syscall.S_IFMT != syscall.S_IFREG ||
		before.Size < 1 || before.Size > maximum {
		return nil, failure(
			"CSE3001",
			"C6 input descriptor is not the exact bounded regular object",
		)
	}
	raw := make([]byte, int(before.Size))
	if err := preadFullV6(fd, raw); err != nil {
		return nil, err
	}
	var after syscall.Stat_t
	if err := syscall.Fstat(fd, &after); err != nil ||
		!sameRegularSnapshotV6(before, after) {
		return nil, failure("CSE3001", "C6 input descriptor changed during read")
	}
	return raw, nil
}

func preadFullV6(fd int, raw []byte) error {
	for offset := 0; offset < len(raw); {
		read, err := syscall.Pread(fd, raw[offset:], int64(offset))
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return failure("CSE3001", "read C6 descriptor: %v", err)
		}
		if read == 0 {
			return failure("CSE3001", "short C6 descriptor read")
		}
		offset += read
	}
	return nil
}

func fcntlGetV6(fd int, command int) (uintptr, error) {
	value, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), uintptr(command), 0)
	if errno != 0 {
		return 0, errno
	}
	return value, nil
}

func setCloseOnExecV6(fd int) error {
	flags, err := fcntlGetV6(fd, syscall.F_GETFD)
	if err != nil {
		return failure("CSE3001", "read C6 descriptor flags: %v", err)
	}
	if flags&syscall.FD_CLOEXEC == 0 {
		_, _, errno := syscall.Syscall(
			syscall.SYS_FCNTL,
			uintptr(fd),
			uintptr(syscall.F_SETFD),
			flags|syscall.FD_CLOEXEC,
		)
		if errno != 0 {
			return failure("CSE3001", "set C6 descriptor close-on-exec: %v", errno)
		}
	}
	return nil
}

func sameRegularIdentityV6(left, right syscall.Stat_t) bool {
	return left.Dev == right.Dev && left.Ino == right.Ino &&
		left.Mode == right.Mode && left.Nlink == right.Nlink &&
		left.Uid == right.Uid && left.Gid == right.Gid && left.Rdev == right.Rdev
}

func sameRegularSnapshotV6(left, right syscall.Stat_t) bool {
	return sameRegularIdentityV6(left, right) && left.Size == right.Size &&
		left.Mtim == right.Mtim && left.Ctim == right.Ctim
}

func init() {
	if len(runtimeInputMaximumBytesV6) != 13 {
		panic(errors.New(fmt.Sprintf(
			"control-seal runtime input bound count = %d, want 13",
			len(runtimeInputMaximumBytesV6),
		)))
	}
}
