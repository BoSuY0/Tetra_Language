//go:build linux && amd64

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

const kernelInstallChildMode = "__tetra_seccomp_kernel_install_child_v1"

func kernelInstallChildRequested(arguments []string) bool {
	return len(arguments) > 0 && arguments[0] == kernelInstallChildMode
}

func runKernelInstallChild(arguments []string) int {
	if len(arguments) != 5 || arguments[0] != kernelInstallChildMode {
		return 120
	}
	operation := arguments[1]
	wantSHA, err := hex.DecodeString(arguments[2])
	if err != nil || len(wantSHA) != sha256.Size || arguments[2] != hex.EncodeToString(wantSHA) {
		return 120
	}
	instructionCount, err := strconv.Atoi(arguments[3])
	if err != nil || instructionCount < 0 || instructionCount > 4097 ||
		strconv.Itoa(instructionCount) != arguments[3] {
		return 120
	}
	wantErrno, err := strconv.Atoi(arguments[4])
	if err != nil || wantErrno < 0 || wantErrno > 255 || strconv.Itoa(wantErrno) != arguments[4] {
		return 120
	}
	input := os.NewFile(3, "seccomp-program-v1")
	if input == nil {
		return 120
	}
	raw, err := io.ReadAll(io.LimitReader(input, 4097*8+1))
	var expectedSHA [32]byte
	copy(expectedSHA[:], wantSHA)
	if err != nil || len(raw) != instructionCount*8 || sha256.Sum256(raw) != expectedSHA {
		return 120
	}
	if operation == "install" &&
		(instructionCount < 1 || instructionCount > 4096 || wantErrno != 0) {
		return 120
	}
	if operation == "reject" && wantErrno == 0 {
		return 120
	}
	if operation != "install" && operation != "reject" {
		return 120
	}
	filters := decodeKernelSockFilters(raw)
	if _, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, 38, 1, 0, 0, 0, 0); errno != 0 {
		return 121
	}
	program := syscall.SockFprog{Len: uint16(len(filters))}
	if len(filters) != 0 {
		program.Filter = &filters[0]
	}
	_, _, errno := syscall.RawSyscall6(
		syscall.SYS_PRCTL,
		22,
		2,
		uintptr(unsafe.Pointer(&program)),
		0,
		0,
		0,
	)
	runtime.KeepAlive(filters)
	if operation == "reject" {
		if int(errno) == wantErrno {
			return 0
		}
		if errno != 0 {
			return 122
		}
		_, _, _ = syscall.RawSyscall(syscall.SYS_GETPID, 0, 0, 0)
		_, _, _ = syscall.RawSyscall(syscall.SYS_EXIT_GROUP, 123, 0, 0)
		return 123
	}
	if errno != 0 {
		return 124
	}
	_, _, _ = syscall.RawSyscall(syscall.SYS_GETPID, 0, 0, 0)
	_, _, _ = syscall.RawSyscall(syscall.SYS_EXIT_GROUP, 0, 0, 0)
	return 125
}

func decodeKernelSockFilters(raw []byte) []syscall.SockFilter {
	filters := make([]syscall.SockFilter, len(raw)/8)
	for index := range filters {
		offset := index * 8
		filters[index] = syscall.SockFilter{
			Code: binary.LittleEndian.Uint16(raw[offset : offset+2]),
			Jt:   raw[offset+2], Jf: raw[offset+3],
			K: binary.LittleEndian.Uint32(raw[offset+4 : offset+8]),
		}
	}
	return filters
}

func installOneKernelProgram(raw []byte) (string, error) {
	return executeKernelInstallChild("install", raw, 0)
}

func rejectOneKernelProgram(raw []byte, wantErrno int) error {
	outcome, err := executeKernelInstallChild("reject", raw, wantErrno)
	if err != nil {
		return err
	}
	if outcome != "KERNEL_REJECTED_ERRNO_"+strconv.Itoa(wantErrno) {
		return fmt.Errorf("kernel rejection outcome = %s", outcome)
	}
	return nil
}

func executeKernelInstallChild(operation string, raw []byte, wantErrno int) (string, error) {
	if len(raw)%8 != 0 || len(raw) > 4097*8 {
		return "", errors.New("kernel child input is not a bounded sock_filter sequence")
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer readEnd.Close()
	command := exec.Command(
		executable,
		kernelInstallChildMode,
		operation,
		fmt.Sprintf("%x", sha256.Sum256(raw)),
		strconv.Itoa(len(raw)/8),
		strconv.Itoa(wantErrno),
	)
	command.ExtraFiles = []*os.File{readEnd}
	command.Env = []string{"LC_ALL=C", "LANG=C"}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		writeEnd.Close()
		return "", err
	}
	if err := readEnd.Close(); err != nil {
		writeEnd.Close()
		_ = command.Process.Kill()
		_ = command.Wait()
		return "", err
	}
	writeErr := writeAllAndClose(writeEnd, raw)
	waitErr := command.Wait()
	if writeErr != nil {
		return "", writeErr
	}
	if operation == "reject" {
		if waitErr != nil || stdout.Len() != 0 || stderr.Len() != 0 {
			return "", fmt.Errorf(
				"kernel reject child failed: %v stdout=%q stderr=%q",
				waitErr,
				stdout.Bytes(),
				stderr.Bytes(),
			)
		}
		return "KERNEL_REJECTED_ERRNO_" + strconv.Itoa(wantErrno), nil
	}
	if waitErr == nil {
		if stdout.Len() != 0 || stderr.Len() != 0 {
			return "", errors.New("kernel install child emitted output")
		}
		return "EXIT_0_AFTER_INSTALL", nil
	}
	exit, ok := waitErr.(*exec.ExitError)
	if !ok {
		return "", waitErr
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	if ok && status.Signaled() && status.Signal() == syscall.SIGSYS && stdout.Len() == 0 &&
		stderr.Len() == 0 {
		return "SIGSYS_AFTER_INSTALL", nil
	}
	return "", fmt.Errorf(
		"kernel install child failed: %v stdout=%q stderr=%q",
		waitErr,
		stdout.Bytes(),
		stderr.Bytes(),
	)
}

func writeAllAndClose(file *os.File, raw []byte) error {
	written := 0
	for written < len(raw) {
		count, err := file.Write(raw[written:])
		written += count
		if err != nil {
			file.Close()
			return err
		}
		if count == 0 {
			file.Close()
			return io.ErrShortWrite
		}
	}
	return file.Close()
}

func installKernelProgramInventory(programs []finalProgram) ([]map[string]any, error) {
	rows := make([]map[string]any, 0, len(programs))
	for _, program := range programs {
		outcome, err := installOneKernelProgram(program.Bytes)
		if err != nil {
			return nil, fmt.Errorf("install %s in fresh child: %w", program.Name, err)
		}
		rows = append(rows, map[string]any{
			"name":                program.Name,
			"instruction_count":   len(program.Bytes) / 8,
			"program_sha256":      hex.EncodeToString(program.SHA256[:]),
			"fresh_child_outcome": outcome,
		})
	}
	return rows, nil
}

func runKernelRejectCampaign() ([]map[string]any, error) {
	tests := []struct {
		id  string
		raw []byte
	}{
		{"ZERO_LENGTH", nil},
		{"INVALID_OPCODE", encodeKernelSockFilters([]syscall.SockFilter{{Code: 0xffff}})},
		{"OUT_OF_BOUNDS_JUMP", encodeKernelSockFilters([]syscall.SockFilter{
			{Code: 0x05, K: 10}, {Code: 0x06, K: 0x7fff0000},
		})},
		{"PATH_LENGTH_4097", encodeRepeatedKernelReturn(4097, 0x7fff0000)},
	}
	rows := make([]map[string]any, 0, len(tests))
	for _, test := range tests {
		if err := rejectOneKernelProgram(test.raw, int(syscall.EINVAL)); err != nil {
			return nil, fmt.Errorf("negative kernel case %s: %w", test.id, err)
		}
		root := sha256.Sum256(test.raw)
		rows = append(rows, map[string]any{
			"case":              test.id,
			"input_sha256":      hex.EncodeToString(root[:]),
			"instruction_count": len(test.raw) / 8,
			"result":            "KERNEL_REJECTED_EINVAL",
		})
	}
	return rows, nil
}

func encodeKernelSockFilters(filters []syscall.SockFilter) []byte {
	raw := make([]byte, len(filters)*8)
	for index, filter := range filters {
		offset := index * 8
		binary.LittleEndian.PutUint16(raw[offset:offset+2], filter.Code)
		raw[offset+2] = filter.Jt
		raw[offset+3] = filter.Jf
		binary.LittleEndian.PutUint32(raw[offset+4:offset+8], filter.K)
	}
	return raw
}

func encodeRepeatedKernelReturn(count int, action uint32) []byte {
	filters := make([]syscall.SockFilter, count)
	for index := range filters {
		filters[index] = syscall.SockFilter{Code: 0x06, K: action}
	}
	return encodeKernelSockFilters(filters)
}

func kernelPlatformIdentity() (map[string]any, error) {
	var identity syscall.Utsname
	if err := syscall.Uname(&identity); err != nil {
		return nil, err
	}
	return map[string]any{
		"sysname":  utsField(identity.Sysname[:]),
		"nodename": utsField(identity.Nodename[:]),
		"release":  utsField(identity.Release[:]),
		"version":  utsField(identity.Version[:]),
		"machine":  utsField(identity.Machine[:]),
	}, nil
}

func utsField(raw []int8) string {
	value := make([]byte, 0, len(raw))
	for _, current := range raw {
		if current == 0 {
			break
		}
		value = append(value, byte(current))
	}
	return string(value)
}
