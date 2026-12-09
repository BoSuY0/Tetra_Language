//go:build !windows

package runtimeabi

import (
	"crypto/sha256"
	"fmt"
	"io"
	"syscall"
)

const runtimeHasUnixFDs = true

func closeRuntimeFD(fd int) error {
	return syscall.Close(fd)
}

func verifyTransientMemfd(rawFD int, lease *TransientDataFdLeaseV1) error {
	var stat syscall.Stat_t
	if err := syscall.Fstat(rawFD, &stat); err != nil || stat.Size != int64(lease.MappedBytes) ||
		stat.Mode&syscall.S_IFMT != syscall.S_IFREG ||
		stat.Nlink != 0 {
		return fmt.Errorf("TFD1014 memfd identity or exact extent mismatch")
	}
	fdFlags, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		uintptr(rawFD),
		uintptr(syscall.F_GETFD),
		0,
	)
	if errno != 0 || fdFlags&syscall.FD_CLOEXEC == 0 {
		return fmt.Errorf("TFD1015 memfd lacks FD_CLOEXEC")
	}
	openFlags, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		uintptr(rawFD),
		uintptr(syscall.F_GETFL),
		0,
	)
	if errno != 0 || int(openFlags)&syscall.O_ACCMODE != syscall.O_RDWR ||
		int(openFlags)&syscall.O_APPEND != 0 {
		return fmt.Errorf("TFD1016 memfd access flags mismatch")
	}
	seals, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(rawFD), linuxFGetSealsV1, 0)
	if errno != 0 || seals != linuxRequiredMemfdSealsV1 {
		return fmt.Errorf("TFD1017 exact write/grow/shrink/seal proof missing")
	}
	digest, err := digestTransientFDV1(rawFD, lease.LogicalBytes)
	if err != nil || digest != lease.ContentDigest {
		return fmt.Errorf("TFD1018 sealed content digest mismatch")
	}
	return nil
}

func digestTransientFDV1(rawFD int, logicalBytes uint64) ([32]byte, error) {
	hasher := sha256.New()
	buffer := make([]byte, 64*1024)
	var offset uint64
	for offset < logicalBytes {
		want := uint64(len(buffer))
		if remaining := logicalBytes - offset; remaining < want {
			want = remaining
		}
		read, err := syscall.Pread(rawFD, buffer[:int(want)], int64(offset))
		if err != nil {
			return [32]byte{}, err
		}
		if read == 0 {
			return [32]byte{}, io.ErrUnexpectedEOF
		}
		_, _ = hasher.Write(buffer[:read])
		offset += uint64(read)
	}
	var digest [32]byte
	copy(digest[:], hasher.Sum(nil))
	return digest, nil
}
