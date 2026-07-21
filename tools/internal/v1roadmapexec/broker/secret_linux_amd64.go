//go:build linux && amd64

package broker

import (
	"errors"
	"io"
	"os"
	"syscall"
	"unsafe"
)

const (
	linuxSysMemfdCreate = 319
	memfdCloexec        = 0x0001
	memfdAllowSealing   = 0x0002
	fcntlAddSeals       = 1033
	fcntlGetSeals       = 1034
	fcntlDupFDCloexec   = 1030
	sealSeal            = 0x0001
	sealShrink          = 0x0002
	sealGrow            = 0x0004
	sealWrite           = 0x0008
	RequiredSeals       = sealSeal | sealShrink | sealGrow | sealWrite
)

type Secret struct {
	file *os.File
	size int64
}

func NewSealedSecret(secret []byte) (*Secret, error) {
	if len(secret) == 0 || len(secret) > 4096 {
		return nil, coded("SECRET_SIZE_INVALID", nil)
	}
	name := append([]byte("tetra-secret"), 0)
	fd, _, errno := syscall.Syscall(linuxSysMemfdCreate, uintptr(unsafe.Pointer(&name[0])), memfdCloexec|memfdAllowSealing, 0)
	if errno != 0 {
		return nil, coded("SECRET_MEMFD_CREATE_FAILED", errno)
	}
	file := os.NewFile(fd, "tetra-secret")
	complete := false
	defer func() {
		if !complete {
			_ = file.Close()
		}
	}()
	written, err := file.Write(secret)
	if err != nil || written != len(secret) {
		return nil, coded("SECRET_MEMFD_WRITE_FAILED", errors.Join(err, io.ErrShortWrite))
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, fd, fcntlAddSeals, RequiredSeals); errno != 0 {
		return nil, coded("SECRET_MEMFD_SEAL_FAILED", errno)
	}
	result := &Secret{file: file, size: int64(len(secret))}
	seals, err := result.Seals()
	if err != nil || seals&RequiredSeals != RequiredSeals {
		return nil, coded("SECRET_MEMFD_SEAL_FAILED", err)
	}
	complete = true
	return result, nil
}

func (s *Secret) Name() string { return "tetra-secret" }

func (s *Secret) Duplicate() (*os.File, error) {
	if s == nil || s.file == nil {
		return nil, coded("SECRET_MEMFD_INVALID", nil)
	}
	fd, _, errno := syscall.Syscall(syscall.SYS_FCNTL, s.file.Fd(), fcntlDupFDCloexec, 0)
	if errno != 0 {
		return nil, coded("SECRET_MEMFD_DUPLICATE_FAILED", errno)
	}
	return os.NewFile(fd, "tetra-secret"), nil
}

func AdoptSealedSecret(file *os.File, maxBytes uint64) (*Secret, error) {
	if file == nil || maxBytes == 0 {
		return nil, coded("SECRET_MEMFD_INVALID", nil)
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || uint64(info.Size()) > maxBytes {
		return nil, coded("SECRET_SIZE_INVALID", err)
	}
	result := &Secret{file: file, size: info.Size()}
	seals, err := result.Seals()
	if err != nil || seals&RequiredSeals != RequiredSeals {
		return nil, coded("SECRET_MEMFD_SEAL_FAILED", err)
	}
	return result, nil
}

func (s *Secret) ReadAll(limit uint64) ([]byte, error) {
	if s == nil || s.file == nil || s.size <= 0 || uint64(s.size) > limit {
		return nil, coded("SECRET_SIZE_INVALID", nil)
	}
	result := make([]byte, s.size)
	n, err := s.file.ReadAt(result, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, coded("SECRET_MEMFD_READ_FAILED", err)
	}
	if int64(n) != s.size {
		return nil, coded("SECRET_MEMFD_READ_FAILED", io.ErrUnexpectedEOF)
	}
	return result, nil
}

func (s *Secret) Seals() (int, error) {
	if s == nil || s.file == nil {
		return 0, coded("SECRET_MEMFD_INVALID", nil)
	}
	value, _, errno := syscall.Syscall(syscall.SYS_FCNTL, s.file.Fd(), fcntlGetSeals, 0)
	if errno != 0 {
		return 0, coded("SECRET_MEMFD_SEAL_FAILED", errno)
	}
	return int(value), nil
}

func (s *Secret) Close() error {
	if s == nil || s.file == nil {
		return nil
	}
	err := s.file.Close()
	s.file = nil
	return err
}
