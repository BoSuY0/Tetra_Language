//go:build linux

package controlseal

import (
	"bytes"
	"syscall"
)

const (
	rawOutputFAddSealsV1     = 1033
	rawOutputFGetSealsV1     = 1034
	rawOutputRequiredSealsV1 = 0x0f
)

// WriteSealedRawEvidenceOutputFDV1 writes one exact C7 envelope to a new
// sealable object and proves its immutable terminal state.
func WriteSealedRawEvidenceOutputFDV1(fd int, raw []byte) error {
	if fd < 0 || len(raw) != RawEvidenceOutputEnvelopeBytesV1 {
		return failure("CSE3009", "raw-output producer descriptor or extent is invalid")
	}
	contractSHA256 := digestAt(raw, 64)
	if _, err := ParseRawEvidenceOutputEnvelopeV1(raw, contractSHA256); err != nil {
		return err
	}
	flags, err := rawOutputFcntlV1(fd, syscall.F_GETFL, 0)
	if err != nil || int(flags)&syscall.O_ACCMODE != syscall.O_RDWR ||
		int(flags)&syscall.O_APPEND != 0 {
		return failure("CSE3009", "raw-output producer descriptor is not exact O_RDWR")
	}
	if err := rawOutputSetCloseOnExecV1(fd); err != nil {
		return err
	}
	seals, err := rawOutputFcntlV1(fd, rawOutputFGetSealsV1, 0)
	if err != nil || seals != 0 {
		return failure("CSE3009", "raw-output producer object is not newly sealable")
	}
	var before syscall.Stat_t
	if err := syscall.Fstat(fd, &before); err != nil ||
		before.Mode&syscall.S_IFMT != syscall.S_IFREG || before.Size != 0 || before.Nlink != 0 {
		return failure("CSE3009", "raw-output producer object is not new and anonymous")
	}
	written, writeErr := syscall.Pwrite(fd, raw, 0)
	if writeErr != nil || written != len(raw) {
		return failure("CSE3009", "raw-output exact pwrite failed: %v", writeErr)
	}
	if err := syscall.Fsync(fd); err != nil {
		return failure("CSE3009", "raw-output fsync failed: %v", err)
	}
	var afterWrite syscall.Stat_t
	if err := syscall.Fstat(fd, &afterWrite); err != nil ||
		!sameRegularIdentityV6(before, afterWrite) || afterWrite.Size != int64(len(raw)) {
		return failure("CSE3009", "raw-output identity changed during write")
	}
	replay := make([]byte, len(raw))
	if err := rawOutputPreadFullV1(fd, replay); err != nil || !bytes.Equal(raw, replay) {
		return failure("CSE3009", "raw-output readback mismatch")
	}
	if _, err := rawOutputFcntlV1(fd, rawOutputFAddSealsV1, rawOutputRequiredSealsV1); err != nil {
		return failure("CSE3009", "raw-output seal operation failed: %v", err)
	}
	seals, err = rawOutputFcntlV1(fd, rawOutputFGetSealsV1, 0)
	if err != nil || seals != rawOutputRequiredSealsV1 {
		return failure("CSE3009", "raw-output exact seal readback failed")
	}
	if written, err := syscall.Pwrite(fd, raw[:1], 0); err != syscall.EPERM || written != -1 {
		return failure("CSE3009", "raw-output write revocation was not proved")
	}
	var sealed syscall.Stat_t
	if err := syscall.Fstat(fd, &sealed); err != nil ||
		!sameRegularIdentityV6(afterWrite, sealed) || sealed.Size != int64(len(raw)) {
		return failure("CSE3009", "raw-output sealed identity drifted")
	}
	return nil
}

// WriteSealedRawEvidenceOutputFDV8 accepts only an envelope whose Y2 identity
// projection is bound to the exact parsed C8 contract.
func WriteSealedRawEvidenceOutputFDV8(
	fd int,
	contract CaptureContractV8,
	raw []byte,
) error {
	if _, err := ParseRawEvidenceOutputEnvelopeV8(raw, contract); err != nil {
		return err
	}
	return WriteSealedRawEvidenceOutputFDV1(fd, raw)
}

// WriteSealedRawEvidenceOutputFDV10 accepts only an envelope bound to C10.
func WriteSealedRawEvidenceOutputFDV10(
	fd int,
	contract CaptureContractV10,
	raw []byte,
) error {
	if _, err := ParseRawEvidenceOutputEnvelopeV10(raw, contract); err != nil {
		return err
	}
	return WriteSealedRawEvidenceOutputFDV1(fd, raw)
}

// WriteSealedRawEvidenceOutputFDV11 accepts only an envelope bound to C11.
func WriteSealedRawEvidenceOutputFDV11(
	fd int,
	contract CaptureContractV11,
	raw []byte,
) error {
	if _, err := ParseRawEvidenceOutputEnvelopeV11(raw, contract); err != nil {
		return err
	}
	return WriteSealedRawEvidenceOutputFDV1(fd, raw)
}

// WriteSealedRawEvidenceOutputFDV14 accepts only an envelope bound to C14.
func WriteSealedRawEvidenceOutputFDV14(
	fd int,
	contract CaptureContractV14,
	raw []byte,
) error {
	if _, err := ParseRawEvidenceOutputEnvelopeV14(raw, contract); err != nil {
		return err
	}
	return WriteSealedRawEvidenceOutputFDV1(fd, raw)
}

// WriteSealedRawEvidenceOutputFDV15 accepts only an envelope bound to C15.
func WriteSealedRawEvidenceOutputFDV15(
	fd int,
	contract CaptureContractV15,
	raw []byte,
) error {
	if _, err := ParseRawEvidenceOutputEnvelopeV15(raw, contract); err != nil {
		return err
	}
	return WriteSealedRawEvidenceOutputFDV1(fd, raw)
}

// LoadSealedRawEvidenceOutputFDV1 replays one exact sealed fd3 object without
// using a path or inferred container.
func LoadSealedRawEvidenceOutputFDV1(
	fd int,
	contractSHA256 [32]byte,
) (RawEvidenceOutputEnvelopeV1, error) {
	if fd < 0 || digestIsZero(contractSHA256) {
		return RawEvidenceOutputEnvelopeV1{}, failure(
			"CSE3009",
			"raw-output validator descriptor is invalid",
		)
	}
	flags, err := rawOutputFcntlV1(fd, syscall.F_GETFL, 0)
	access := int(flags) & syscall.O_ACCMODE
	if err != nil || (access != syscall.O_RDONLY && access != syscall.O_RDWR) ||
		int(flags)&syscall.O_APPEND != 0 {
		return RawEvidenceOutputEnvelopeV1{}, failure(
			"CSE3009",
			"raw-output validator descriptor access drifted",
		)
	}
	if err := rawOutputSetCloseOnExecV1(fd); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	seals, err := rawOutputFcntlV1(fd, rawOutputFGetSealsV1, 0)
	if err != nil || seals != rawOutputRequiredSealsV1 {
		return RawEvidenceOutputEnvelopeV1{}, failure(
			"CSE3009",
			"raw-output validator seal set drifted",
		)
	}
	var before syscall.Stat_t
	if err := syscall.Fstat(fd, &before); err != nil ||
		before.Mode&syscall.S_IFMT != syscall.S_IFREG ||
		before.Size != RawEvidenceOutputEnvelopeBytesV1 || before.Nlink != 0 {
		return RawEvidenceOutputEnvelopeV1{}, failure(
			"CSE3009",
			"raw-output validator object identity drifted",
		)
	}
	raw := make([]byte, RawEvidenceOutputEnvelopeBytesV1)
	if err := rawOutputPreadFullV1(fd, raw); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	var after syscall.Stat_t
	if err := syscall.Fstat(fd, &after); err != nil || !sameRegularSnapshotV6(before, after) {
		return RawEvidenceOutputEnvelopeV1{}, failure(
			"CSE3009",
			"raw-output validator object changed during read",
		)
	}
	seals, err = rawOutputFcntlV1(fd, rawOutputFGetSealsV1, 0)
	if err != nil || seals != rawOutputRequiredSealsV1 {
		return RawEvidenceOutputEnvelopeV1{}, failure(
			"CSE3009",
			"raw-output validator seals changed during read",
		)
	}
	return ParseRawEvidenceOutputEnvelopeV1(raw, contractSHA256)
}

// LoadSealedRawEvidenceOutputFDV8 requires the producer object to be rebound
// read-only before validator fd3 and then replays its complete C8 identity.
func LoadSealedRawEvidenceOutputFDV8(
	fd int,
	contract CaptureContractV8,
) (RawEvidenceOutputEnvelopeV1, error) {
	flags, err := rawOutputFcntlV1(fd, syscall.F_GETFL, 0)
	if err != nil || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY ||
		int(flags)&syscall.O_APPEND != 0 {
		return RawEvidenceOutputEnvelopeV1{},
			failure("CSE3009", "C8 validator input is not rebound read-only")
	}
	result, err := LoadSealedRawEvidenceOutputFDV1(fd, contract.SHA256)
	if err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV1(contract, result.Y2); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return result, nil
}

// LoadSealedRawEvidenceOutputFDV10 requires a read-only handoff and replays
// the complete C10 identity projection.
func LoadSealedRawEvidenceOutputFDV10(
	fd int,
	contract CaptureContractV10,
) (RawEvidenceOutputEnvelopeV1, error) {
	flags, err := rawOutputFcntlV1(fd, syscall.F_GETFL, 0)
	if err != nil || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY ||
		int(flags)&syscall.O_APPEND != 0 {
		return RawEvidenceOutputEnvelopeV1{},
			failure("CSE3009", "C10 validator input is not rebound read-only")
	}
	result, err := LoadSealedRawEvidenceOutputFDV1(fd, contract.SHA256)
	if err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV10(contract, result.Y2); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return result, nil
}

// LoadSealedRawEvidenceOutputFDV11 requires a read-only handoff and replays
// the complete C11 identity projection.
func LoadSealedRawEvidenceOutputFDV11(
	fd int,
	contract CaptureContractV11,
) (RawEvidenceOutputEnvelopeV1, error) {
	flags, err := rawOutputFcntlV1(fd, syscall.F_GETFL, 0)
	if err != nil || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY ||
		int(flags)&syscall.O_APPEND != 0 {
		return RawEvidenceOutputEnvelopeV1{},
			failure("CSE3009", "C11 validator input is not rebound read-only")
	}
	result, err := LoadSealedRawEvidenceOutputFDV1(fd, contract.SHA256)
	if err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV11(contract, result.Y2); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return result, nil
}

// LoadSealedRawEvidenceOutputFDV14 requires a read-only handoff and replays
// the complete C14 identity projection.
func LoadSealedRawEvidenceOutputFDV14(
	fd int,
	contract CaptureContractV14,
) (RawEvidenceOutputEnvelopeV1, error) {
	flags, err := rawOutputFcntlV1(fd, syscall.F_GETFL, 0)
	if err != nil || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY ||
		int(flags)&syscall.O_APPEND != 0 {
		return RawEvidenceOutputEnvelopeV1{},
			failure("CSE3009", "C14 validator input is not rebound read-only")
	}
	result, err := LoadSealedRawEvidenceOutputFDV1(fd, contract.SHA256)
	if err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV14(contract, result.Y2); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return result, nil
}

// LoadSealedRawEvidenceOutputFDV15 requires a read-only handoff and replays
// the complete C15 identity projection.
func LoadSealedRawEvidenceOutputFDV15(
	fd int,
	contract CaptureContractV15,
) (RawEvidenceOutputEnvelopeV1, error) {
	flags, err := rawOutputFcntlV1(fd, syscall.F_GETFL, 0)
	if err != nil || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY ||
		int(flags)&syscall.O_APPEND != 0 {
		return RawEvidenceOutputEnvelopeV1{},
			failure("CSE3009", "C15 validator input is not rebound read-only")
	}
	result, err := LoadSealedRawEvidenceOutputFDV1(fd, contract.SHA256)
	if err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV15(contract, result.Y2); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return result, nil
}

func rawOutputPreadFullV1(fd int, raw []byte) error {
	for offset := 0; offset < len(raw); {
		read, err := syscall.Pread(fd, raw[offset:], int64(offset))
		if err == syscall.EINTR {
			continue
		}
		if err != nil || read <= 0 {
			return failure("CSE3009", "raw-output pread failed: %v", err)
		}
		offset += read
	}
	return nil
}

func rawOutputFcntlV1(fd int, command int, argument uintptr) (uintptr, error) {
	value, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		uintptr(fd),
		uintptr(command),
		argument,
	)
	if errno != 0 {
		return 0, errno
	}
	return value, nil
}

func rawOutputSetCloseOnExecV1(fd int) error {
	flags, err := rawOutputFcntlV1(fd, syscall.F_GETFD, 0)
	if err != nil {
		return failure("CSE3009", "raw-output descriptor flags are unavailable: %v", err)
	}
	if flags&syscall.FD_CLOEXEC != 0 {
		return nil
	}
	if _, err := rawOutputFcntlV1(fd, syscall.F_SETFD, flags|syscall.FD_CLOEXEC); err != nil {
		return failure("CSE3009", "raw-output close-on-exec failed: %v", err)
	}
	return nil
}
