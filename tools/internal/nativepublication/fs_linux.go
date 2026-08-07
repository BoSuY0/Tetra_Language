//go:build linux && amd64

package nativepublication

import (
	"errors"
	"io"
	"strings"
	"syscall"
	"unsafe"
)

const (
	sysOpenat2FS    = 437
	sysLinkat       = 265
	sysRenameat2FS  = 316
	atEmptyPathFS   = 0x1000
	oTmpfile        = 0x410000
	renameNoReplace = 1
	resolveBeneath  = 0x08
	resolveNoMagic  = 0x02
	resolveNoLinks  = 0x04
	resolveNoXDev   = 0x01
)

var ErrImmutableConflict = errors.New("immutable destination differs")

type InstallResult string

const (
	InstallCreated InstallResult = "CREATED"
	InstallEqual   InstallResult = "EQUAL"
)

type openHowFS struct {
	Flags   uint64
	Mode    uint64
	Resolve uint64
}

func openAtBeneath(parentFD int, name string, flags int, mode uint32) (int, error) {
	if !safeLeaf(name) {
		return -1, errors.New("unsafe descriptor-relative leaf")
	}
	raw := append([]byte(name), 0)
	how := openHowFS{
		Flags: uint64(flags | syscall.O_CLOEXEC | syscall.O_NOFOLLOW),
		Mode:  uint64(mode),
		Resolve: resolveBeneath | resolveNoMagic | resolveNoLinks |
			resolveNoXDev,
	}
	fd, _, errno := syscall.Syscall6(
		sysOpenat2FS, uintptr(parentFD), uintptr(unsafe.Pointer(&raw[0])),
		uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0,
	)
	if errno != 0 {
		return -1, errno
	}
	return int(fd), nil
}

func safeLeaf(name string) bool {
	return name != "" && name != "." && name != ".." &&
		!strings.Contains(name, "/") && !strings.ContainsRune(name, 0)
}

func ensureDirectory(parentFD int, name string) (int, error) {
	fd, err := openAtBeneath(
		parentFD, name, syscall.O_RDONLY|syscall.O_DIRECTORY, 0,
	)
	if errors.Is(err, syscall.ENOENT) {
		mkdirErr := syscall.Mkdirat(parentFD, name, 0o700)
		if mkdirErr != nil && !errors.Is(mkdirErr, syscall.EEXIST) {
			return -1, mkdirErr
		}
		if err := syscall.Fsync(parentFD); err != nil {
			return -1, err
		}
		fd, err = openAtBeneath(
			parentFD, name, syscall.O_RDONLY|syscall.O_DIRECTORY, 0,
		)
		if err == nil {
			if syncErr := syscall.Fsync(fd); syncErr != nil {
				syscall.Close(fd)
				return -1, syncErr
			}
		}
	}
	if err != nil {
		return -1, err
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		syscall.Close(fd)
		return -1, err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFDIR ||
		stat.Mode&0o777 != 0o700 || stat.Nlink == 0 {
		syscall.Close(fd)
		return -1, errors.New("owned directory identity differs")
	}
	return fd, nil
}

type Layout struct {
	PublicationRootFD int
	StagingRootFD     int
	PublicationMetaFD int
	AttemptIndexFD    int
	ReceiptsFD        int
	StagingMetaFD     int
	AttemptsFD        int
	ArchiveFD         int
}

func OpenLayout(publicationRootFD, stagingRootFD int) (Layout, error) {
	result := Layout{
		PublicationRootFD: publicationRootFD,
		StagingRootFD:     stagingRootFD,
	}
	for _, target := range []*int{
		&result.PublicationMetaFD, &result.AttemptIndexFD, &result.ReceiptsFD,
		&result.StagingMetaFD, &result.AttemptsFD, &result.ArchiveFD,
	} {
		*target = -1
	}
	var err error
	if result.PublicationMetaFD, err = ensureDirectory(publicationRootFD, ".tetra-a8"); err != nil {
		return result, err
	}
	if result.AttemptIndexFD, err = ensureDirectory(result.PublicationMetaFD, "attempt-index"); err != nil {
		result.Close()
		return result, err
	}
	if result.ReceiptsFD, err = ensureDirectory(result.PublicationMetaFD, "receipts"); err != nil {
		result.Close()
		return result, err
	}
	if result.StagingMetaFD, err = ensureDirectory(stagingRootFD, ".tetra-a8"); err != nil {
		result.Close()
		return result, err
	}
	if result.AttemptsFD, err = ensureDirectory(result.StagingMetaFD, "attempts"); err != nil {
		result.Close()
		return result, err
	}
	if result.ArchiveFD, err = ensureDirectory(result.StagingMetaFD, "archive"); err != nil {
		result.Close()
		return result, err
	}
	return result, nil
}

func (layout *Layout) Close() {
	for _, fd := range []int{
		layout.ArchiveFD, layout.AttemptsFD, layout.StagingMetaFD,
		layout.ReceiptsFD, layout.AttemptIndexFD, layout.PublicationMetaFD,
	} {
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
	}
	layout.PublicationMetaFD, layout.AttemptIndexFD, layout.ReceiptsFD = -1, -1, -1
	layout.StagingMetaFD, layout.AttemptsFD, layout.ArchiveFD = -1, -1, -1
}

func openUnnamed(parentFD int, mode uint32) (int, error) {
	return syscall.Openat(
		parentFD, ".", oTmpfile|syscall.O_RDWR|syscall.O_CLOEXEC, mode,
	)
}

func linkUnnamed(fd, parentFD int, name string) error {
	if name != "." && !safeLeaf(name) {
		return errors.New("unsafe immutable leaf")
	}
	empty := []byte{0}
	target := append([]byte(name), 0)
	_, _, errno := syscall.Syscall6(
		sysLinkat, uintptr(fd), uintptr(unsafe.Pointer(&empty[0])),
		uintptr(parentFD), uintptr(unsafe.Pointer(&target[0])), atEmptyPathFS, 0,
	)
	if errno != 0 {
		return errno
	}
	return nil
}

func ProbeUnnamedInstall(parentFD int) error {
	fd, err := openUnnamed(parentFD, 0o600)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	err = linkUnnamed(fd, parentFD, ".")
	if !errors.Is(err, syscall.EEXIST) {
		if err == nil {
			return errors.New("unnamed-object probe unexpectedly linked")
		}
		return err
	}
	return nil
}

func writeAll(fd int, raw []byte) error {
	for len(raw) > 0 {
		count, err := syscall.Write(fd, raw)
		if err != nil {
			return err
		}
		if count == 0 {
			return io.ErrShortWrite
		}
		raw = raw[count:]
	}
	return nil
}

func readAllFD(fd int, limit int) ([]byte, error) {
	if _, err := syscall.Seek(fd, 0, io.SeekStart); err != nil {
		return nil, err
	}
	bufferSize := limit + 1
	if bufferSize > 64<<10 {
		bufferSize = 64 << 10
	}
	rawCapacity := limit
	if rawCapacity > 64<<10 {
		rawCapacity = 64 << 10
	}
	raw := make([]byte, 0, rawCapacity)
	buffer := make([]byte, bufferSize)
	for {
		count, err := syscall.Read(fd, buffer)
		if count > 0 {
			raw = append(raw, buffer[:count]...)
			if len(raw) > limit {
				return nil, errors.New("descriptor readback limit")
			}
		}
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return nil, err
		}
		if count == 0 {
			break
		}
	}
	return raw, nil
}

func readInstalled(parentFD int, leaf string, limit int) ([]byte, error) {
	fd, err := openAtBeneath(parentFD, leaf, syscall.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(fd)
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return nil, err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFREG || stat.Nlink != 1 {
		return nil, errors.New("installed immutable object identity differs")
	}
	return readAllFD(fd, limit)
}

func InstallImmutable(parentFD int, leaf string, raw []byte, mode uint32) (InstallResult, error) {
	if !safeLeaf(leaf) || len(raw) == 0 {
		return "", errors.New("immutable object input differs")
	}
	fd, err := openUnnamed(parentFD, mode)
	if err != nil {
		return "", err
	}
	defer syscall.Close(fd)
	if err := writeAll(fd, raw); err != nil {
		return "", err
	}
	if err := syscall.Fdatasync(fd); err != nil {
		return "", err
	}
	readback, err := readAllFD(fd, len(raw))
	if err != nil || !equalBytes(readback, raw) {
		return "", errors.New("unnamed object readback differs")
	}
	err = linkUnnamed(fd, parentFD, leaf)
	if errors.Is(err, syscall.EEXIST) {
		existing, readErr := readInstalled(parentFD, leaf, len(raw))
		if readErr != nil || !equalBytes(existing, raw) {
			return "", ErrImmutableConflict
		}
		return InstallEqual, nil
	}
	if err != nil {
		return "", err
	}
	if err := syscall.Fsync(parentFD); err != nil {
		return "", err
	}
	existing, err := readInstalled(parentFD, leaf, len(raw))
	if err != nil || !equalBytes(existing, raw) {
		return "", errors.New("installed object readback differs")
	}
	return InstallCreated, nil
}

func renameAt2(
	sourceParentFD int, sourceLeaf string,
	destinationParentFD int, destinationLeaf string,
	noReplace bool,
) error {
	if !safeLeaf(sourceLeaf) || !safeLeaf(destinationLeaf) {
		return errors.New("unsafe rename leaf")
	}
	source := append([]byte(sourceLeaf), 0)
	destination := append([]byte(destinationLeaf), 0)
	var flags uintptr
	if noReplace {
		flags = renameNoReplace
	}
	_, _, errno := syscall.Syscall6(
		sysRenameat2FS,
		uintptr(sourceParentFD), uintptr(unsafe.Pointer(&source[0])),
		uintptr(destinationParentFD), uintptr(unsafe.Pointer(&destination[0])),
		flags, 0,
	)
	if errno != 0 {
		return errno
	}
	return nil
}

func ensureDirectoryPath(parentFD int, leaves ...string) (int, error) {
	current, err := syscall.Dup(parentFD)
	if err != nil {
		return -1, err
	}
	for _, leaf := range leaves {
		next, err := ensureDirectory(current, leaf)
		syscall.Close(current)
		if err != nil {
			return -1, err
		}
		current = next
	}
	return current, nil
}

func openDirectoryPath(parentFD int, leaves ...string) (int, error) {
	current, err := syscall.Dup(parentFD)
	if err != nil {
		return -1, err
	}
	for _, leaf := range leaves {
		next, err := openAtBeneath(
			current, leaf, syscall.O_RDONLY|syscall.O_DIRECTORY, 0,
		)
		syscall.Close(current)
		if err != nil {
			return -1, err
		}
		current = next
	}
	return current, nil
}
