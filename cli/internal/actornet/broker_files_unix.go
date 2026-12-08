//go:build unix

package actornet

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func openBrokerExecutableFile(path string) (*os.File, uint64, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, 0, err
	}
	fd, err := syscall.Open(
		absolute,
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,
		0,
	)
	if err != nil {
		return nil, 0, err
	}
	file := os.NewFile(uintptr(fd), "tetra-actor-broker")
	if file == nil {
		_ = syscall.Close(fd)
		return nil, 0, ErrBrokerControlInvalidV1
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil ||
		stat.Mode&syscall.S_IFMT != syscall.S_IFREG || stat.Size <= 0 ||
		stat.Mode&0o022 != 0 || stat.Mode&0o111 == 0 {
		_ = file.Close()
		return nil, 0, ErrBrokerControlInvalidV1
	}
	return file, uint64(stat.Size), nil
}

func verifyBrokerMemfdV1(file *os.File, expectedBytes uint64) error {
	if file == nil || expectedBytes == 0 {
		return ErrBrokerControlInvalidV1
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(int(file.Fd()), &stat); err != nil ||
		stat.Mode&syscall.S_IFMT != syscall.S_IFREG || uint64(stat.Size) != expectedBytes {
		return ErrBrokerControlInvalidV1
	}
	offset, err := file.Seek(0, io.SeekCurrent)
	if err != nil || offset != 0 {
		return ErrBrokerControlInvalidV1
	}
	seals, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), brokerFGetSealsV1, 0)
	if errno != 0 || seals&brokerRequiredMemfdSealsV1 != brokerRequiredMemfdSealsV1 {
		return ErrBrokerControlInvalidV1
	}
	target, err := os.Readlink("/proc/self/fd/" + fmt.Sprint(file.Fd()))
	if err != nil || (!strings.Contains(target, "/memfd:") &&
		!strings.HasPrefix(target, "memfd:")) {
		return ErrBrokerControlInvalidV1
	}
	return nil
}
