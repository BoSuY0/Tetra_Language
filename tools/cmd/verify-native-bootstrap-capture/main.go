package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"tetra_language/tools/internal/nativebootstrapverify"
)

const (
	inputLimit  = 256 << 20
	fGetSeals   = 1034
	fSealSeal   = 0x0001
	fSealShrink = 0x0002
	fSealGrow   = 0x0004
	fSealWrite  = 0x0008
)

type options struct {
	intelReceiptFD, amdReceiptFD, recipeFD int
	intelCASRootFD, amdCASRootFD           int
	sourceLockFD, authenticationMatrixFD   int
	trustedRootFD, receiptFD               int
}

func parseOptions(args []string) (options, error) {
	var value options
	flags := flag.NewFlagSet("verify-native-bootstrap-capture", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.IntVar(&value.intelReceiptFD, "intel-receipt-fd", -1, "")
	flags.IntVar(&value.amdReceiptFD, "amd-receipt-fd", -1, "")
	flags.IntVar(&value.recipeFD, "recipe-fd", -1, "")
	flags.IntVar(&value.intelCASRootFD, "intel-cas-root-fd", -1, "")
	flags.IntVar(&value.amdCASRootFD, "amd-cas-root-fd", -1, "")
	flags.IntVar(&value.sourceLockFD, "source-lock-fd", -1, "")
	flags.IntVar(&value.authenticationMatrixFD, "authentication-matrix-fd", -1, "")
	flags.IntVar(&value.trustedRootFD, "trusted-root-fd", -1, "")
	flags.IntVar(&value.receiptFD, "receipt-fd", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return options{}, errors.New("NATIVE_SCHEMA_MISMATCH: invalid argument grammar")
	}
	actual := []int{
		value.intelReceiptFD, value.amdReceiptFD, value.recipeFD,
		value.intelCASRootFD, value.amdCASRootFD, value.sourceLockFD,
		value.authenticationMatrixFD, value.trustedRootFD, value.receiptFD,
	}
	for index, fd := range actual {
		if fd != index+3 {
			return options{}, errors.New("NATIVE_SCHEMA_MISMATCH: descriptor profile mismatch")
		}
	}
	return value, nil
}

func run(args []string) error {
	value, err := parseOptions(args)
	if err != nil {
		return err
	}
	outputs := []int{value.sourceLockFD, value.authenticationMatrixFD, value.trustedRootFD, value.receiptFD}
	for _, fd := range []int{value.intelReceiptFD, value.amdReceiptFD, value.recipeFD} {
		if err := requireSealedRegular(fd); err != nil {
			return fail(value, outputs, "NATIVE_SCHEMA_MISMATCH", err)
		}
	}
	for _, fd := range []int{value.intelCASRootFD, value.amdCASRootFD} {
		if err := requireDirectory(fd); err != nil {
			return fail(value, outputs, "CAPTURE_CAS_MISMATCH", err)
		}
	}
	for _, fd := range outputs {
		if err := requireEmptyRegular(fd); err != nil {
			return fail(value, outputs, "CAPTURE_OUTPUT_PUBLICATION_FAILED", err)
		}
	}
	intel, err := readFD(value.intelReceiptFD, inputLimit)
	if err != nil {
		return fail(value, outputs, "NATIVE_SCHEMA_MISMATCH", err)
	}
	amd, err := readFD(value.amdReceiptFD, inputLimit)
	if err != nil {
		return fail(value, outputs, "NATIVE_SCHEMA_MISMATCH", err)
	}
	recipe, err := readFD(value.recipeFD, inputLimit)
	if err != nil {
		return fail(value, outputs, "NATIVE_SCHEMA_MISMATCH", err)
	}
	verified, err := nativebootstrapverify.VerifyActive(nativebootstrapverify.Inputs{
		IntelReceipt: intel, AMDReceipt: amd, Recipe: recipe,
		IntelCASFD: value.intelCASRootFD, AMDCASFD: value.amdCASRootFD,
	})
	if err != nil {
		class := strings.SplitN(err.Error(), ":", 2)[0]
		return fail(value, outputs, class, err)
	}
	for _, item := range []struct {
		fd  int
		raw []byte
	}{
		{value.sourceLockFD, verified.SourceLock},
		{value.authenticationMatrixFD, verified.AuthenticationMatrix},
		{value.trustedRootFD, verified.TrustedRoot},
		{value.receiptFD, verified.Receipt},
	} {
		if err := writeFD(item.fd, item.raw); err != nil {
			return fail(value, outputs, "CAPTURE_OUTPUT_PUBLICATION_FAILED", err)
		}
	}
	return nil
}

func requireSealedRegular(fd int) error {
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil || stat.Mode&syscall.S_IFMT != syscall.S_IFREG || stat.Size < 1 || stat.Size > inputLimit {
		return errors.New("sealed input descriptor identity invalid")
	}
	seals, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), uintptr(fGetSeals), 0)
	required := uintptr(fSealSeal | fSealShrink | fSealGrow | fSealWrite)
	if errno != 0 || seals&required != required {
		return errors.New("sealed input descriptor is mutable")
	}
	if flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), uintptr(syscall.F_GETFL), 0); errno != 0 || flags&syscall.O_ACCMODE != syscall.O_RDONLY {
		return errors.New("sealed input descriptor is not read-only")
	}
	return nil
}

func requireDirectory(fd int) error {
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil || stat.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return errors.New("CAS root descriptor is not a directory")
	}
	if flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), uintptr(syscall.F_GETFL), 0); errno != 0 || flags&syscall.O_ACCMODE != syscall.O_RDONLY {
		return errors.New("CAS root descriptor is not read-only")
	}
	return nil
}

func requireEmptyRegular(fd int) error {
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil || stat.Mode&syscall.S_IFMT != syscall.S_IFREG || stat.Size != 0 {
		return errors.New("output descriptor is not a new empty regular file")
	}
	if flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), uintptr(syscall.F_GETFL), 0); errno != 0 || flags&syscall.O_ACCMODE != syscall.O_WRONLY {
		return errors.New("output descriptor is not write-only")
	}
	return nil
}

func readFD(fd int, limit int64) ([]byte, error) {
	duplicate, err := syscall.Dup(fd)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(duplicate), "input")
	if file == nil {
		_ = syscall.Close(duplicate)
		return nil, errors.New("input descriptor unavailable")
	}
	defer file.Close()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(raw) == 0 || int64(len(raw)) > limit {
		return nil, errors.New("input descriptor size invalid")
	}
	return raw, nil
}

func writeFD(fd int, raw []byte) error {
	if len(raw) == 0 || len(raw) > inputLimit {
		return errors.New("output payload size invalid")
	}
	if err := requireEmptyRegular(fd); err != nil {
		return err
	}
	duplicate, err := syscall.Dup(fd)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(duplicate), "output")
	if file == nil {
		_ = syscall.Close(duplicate)
		return errors.New("output descriptor unavailable")
	}
	defer file.Close()
	if _, err := file.Write(raw); err != nil {
		return err
	}
	return file.Sync()
}

func fail(value options, outputs []int, class string, cause error) error {
	allowed := map[string]bool{
		"CAPTURE_SITE_IDENTITY_MISMATCH": true, "CAPTURE_PLAN_EXPANSION_MISMATCH": true,
		"CAPTURE_CAS_MISMATCH": true, "CAPTURE_AUTHENTICATION_MISMATCH": true,
		"CAPTURE_TRANSPORT_NOT_DISJOINT": true, "CAPTURE_OUTPUT_PUBLICATION_FAILED": true,
		"NATIVE_SCHEMA_MISMATCH": true,
	}
	if !allowed[class] {
		class = "NATIVE_SCHEMA_MISMATCH"
	}
	for _, fd := range outputs {
		_ = syscall.Ftruncate(fd, 0)
		_, _ = syscall.Seek(fd, 0, io.SeekStart)
	}
	message := cause.Error()
	if len(message) > 4096 {
		message = message[:4096]
	}
	receipt := map[string]any{
		"schema":      "tetra.release.native-bootstrap-capture-verification-failure.v1",
		"decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V16", "result": "FAIL",
		"failure_class": class, "diagnostic_sha256": digestString(message),
		"publication_state": "NO_PUBLICATION",
	}
	raw, marshalErr := json.Marshal(receipt)
	if marshalErr == nil && requireEmptyRegular(value.receiptFD) == nil {
		_ = writeFD(value.receiptFD, raw)
	}
	return cause
}

func digestString(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
