package remoteclosure

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

const (
	linuxSysOpenat2V1     = 437
	linuxSysMemfdCreateV1 = 319
	resolveNoMagicLinksV1 = 0x02
	resolveNoSymlinksV1   = 0x04
	resolveBeneathV1      = 0x08
	memfdCloexecV1        = 0x0001
	memfdAllowSealingV1   = 0x0002
	fcntlAddSealsV1       = 1033
	fcntlGetSealsV1       = 1034
	sealSealV1            = 0x0001
	sealShrinkV1          = 0x0002
	sealGrowV1            = 0x0004
	sealWriteV1           = 0x0008
)

type openHowV1 struct {
	Flags   uint64
	Mode    uint64
	Resolve uint64
}

type fileIdentityV1 struct {
	Device    uint64
	Inode     uint64
	Mode      uint32
	UID       uint32
	Links     uint64
	Size      int64
	MtimeSec  int64
	MtimeNsec int64
	CtimeSec  int64
	CtimeNsec int64
}

type capturedFileV1 struct {
	path     string
	identity fileIdentityV1
	digest   [32]byte
	original *os.File
	sealed   *os.File
}

type SnapshotV1 struct {
	root    *os.File
	order   []string
	files   map[string]*capturedFileV1
	closed  bool
	total   uint64
	rootUID uint32
}

type InheritedFDEntryV1 struct {
	Path   string `json:"path"`
	FD     int    `json:"fd"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type InheritedFDSetV1 struct {
	Schema        string               `json:"schema"`
	SchemaVersion uint16               `json:"schema_version"`
	Entries       []InheritedFDEntryV1 `json:"entries"`
}

func CaptureAuthoritySetV1(rootPath string, paths []string) (*SnapshotV1, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return nil, errors.New("P74_CAPTURE: linux-x64 is required")
	}
	if len(paths) == 0 || uint64(len(paths)) > FrozenLimitsV1.RetainedOriginalFDs ||
		uint64(len(paths)) > FrozenLimitsV1.SealedSnapshotFDs {
		return nil, errors.New("P74_RESOURCE_LIMIT: authority descriptor count")
	}
	ordered := append([]string(nil), paths...)
	sort.Slice(ordered, func(left, right int) bool {
		return ordered[left] < ordered[right]
	})
	for index := 1; index < len(ordered); index++ {
		if ordered[index-1] == ordered[index] {
			return nil, fmt.Errorf("P74_CAPTURE: duplicate path %q", ordered[index])
		}
	}
	root, err := os.Open(rootPath)
	if err != nil {
		return nil, fmt.Errorf("P74_CAPTURE: open root: %w", err)
	}
	rootInfo, err := root.Stat()
	if err != nil || !rootInfo.IsDir() {
		root.Close()
		return nil, errors.New("P74_CAPTURE: root is not a directory")
	}
	snapshot := &SnapshotV1{
		root:    root,
		order:   ordered,
		files:   make(map[string]*capturedFileV1, len(ordered)),
		rootUID: uint32(os.Getuid()),
	}
	for _, relative := range ordered {
		entry, captureErr := snapshot.captureOne(relative)
		if captureErr != nil {
			snapshot.Close()
			return nil, captureErr
		}
		next, ok := checkedAddU64(snapshot.total, uint64(entry.identity.Size))
		if !ok || next > FrozenLimitsV1.CapturedAuthorityBytes {
			entry.original.Close()
			entry.sealed.Close()
			snapshot.Close()
			return nil, errors.New("P74_RESOURCE_LIMIT: captured authority bytes")
		}
		snapshot.total = next
		snapshot.files[relative] = entry
	}
	return snapshot, nil
}

func (s *SnapshotV1) captureOne(relative string) (*capturedFileV1, error) {
	if err := validateRelativePathV1(relative); err != nil {
		return nil, err
	}
	fd, err := openat2V1(int(s.root.Fd()), relative)
	if err != nil {
		return nil, err
	}
	original := os.NewFile(uintptr(fd), relative)
	if original == nil {
		syscall.Close(fd)
		return nil, errors.New("P74_CAPTURE: original descriptor is invalid")
	}
	fail := func(err error) (*capturedFileV1, error) {
		original.Close()
		return nil, err
	}
	before, err := statIdentityV1(original)
	if err != nil {
		return fail(err)
	}
	if err := validateIdentityV1(relative, before, s.rootUID); err != nil {
		return fail(err)
	}
	raw, err := readExactAtV1(original, before.Size)
	if err != nil {
		return fail(err)
	}
	if err := validateAuthorityTextV1(relative, raw); err != nil {
		return fail(err)
	}
	after, err := statIdentityV1(original)
	if err != nil {
		return fail(err)
	}
	if before != after {
		return fail(errors.New("P74_CAPTURE: authority identity changed during read"))
	}
	sealed, err := sealBytesV1(relative, raw)
	if err != nil {
		return fail(err)
	}
	digest := sha256.Sum256(raw)
	return &capturedFileV1{
		path: relative, identity: before, digest: digest,
		original: original, sealed: sealed,
	}, nil
}

func (s *SnapshotV1) Paths() []string {
	return append([]string(nil), s.order...)
}

func (s *SnapshotV1) Read(relative string) ([]byte, error) {
	if s == nil || s.closed {
		return nil, errors.New("P74_CAPTURE: snapshot is closed")
	}
	entry := s.files[relative]
	if entry == nil {
		return nil, fmt.Errorf("P74_CAPTURE: path not captured: %s", relative)
	}
	raw, err := readExactAtV1(entry.sealed, entry.identity.Size)
	if err != nil {
		return nil, err
	}
	if sha256.Sum256(raw) != entry.digest {
		return nil, errors.New("P74_CAPTURE: sealed bytes digest changed")
	}
	return raw, nil
}

func (s *SnapshotV1) Digest(relative string) ([32]byte, bool) {
	if s == nil || s.closed {
		return [32]byte{}, false
	}
	entry := s.files[relative]
	if entry == nil {
		return [32]byte{}, false
	}
	return entry.digest, true
}

func (s *SnapshotV1) VerifyGeneration() error {
	if s == nil || s.closed || s.root == nil {
		return errors.New("P74_CAPTURE: snapshot is closed")
	}
	for _, relative := range s.order {
		entry := s.files[relative]
		current, err := statIdentityV1(entry.original)
		if err != nil || current != entry.identity {
			return fmt.Errorf("P74_CAPTURE: retained identity changed: %s", relative)
		}
		raw, err := readExactAtV1(entry.original, entry.identity.Size)
		if err != nil || sha256.Sum256(raw) != entry.digest {
			return fmt.Errorf("P74_CAPTURE: retained bytes changed: %s", relative)
		}
		reopenedFD, err := openat2V1(int(s.root.Fd()), relative)
		if err != nil {
			return err
		}
		reopened := os.NewFile(uintptr(reopenedFD), relative+":replay")
		reopenedIdentity, statErr := statIdentityV1(reopened)
		reopenedRaw, readErr := readExactAtV1(reopened, entry.identity.Size)
		closeErr := reopened.Close()
		if statErr != nil || readErr != nil || closeErr != nil ||
			reopenedIdentity != entry.identity || sha256.Sum256(reopenedRaw) != entry.digest {
			return fmt.Errorf("P74_CAPTURE: descriptor-relative replay changed: %s", relative)
		}
	}
	return nil
}

func (s *SnapshotV1) Close() error {
	if s == nil || s.closed {
		return nil
	}
	s.closed = true
	var joined error
	for _, relative := range s.order {
		entry := s.files[relative]
		if entry == nil {
			continue
		}
		if entry.original != nil {
			joined = errors.Join(joined, entry.original.Close())
		}
		if entry.sealed != nil {
			joined = errors.Join(joined, entry.sealed.Close())
		}
	}
	if s.root != nil {
		joined = errors.Join(joined, s.root.Close())
	}
	return joined
}

func (s *SnapshotV1) DuplicateForChildV1() (InheritedFDSetV1, []*os.File, error) {
	if s == nil || s.closed {
		return InheritedFDSetV1{}, nil, errors.New("P74_CAPTURE: snapshot is closed")
	}
	set := InheritedFDSetV1{
		Schema: "tetra.actor.remote-authority-fd-set.v1", SchemaVersion: 1,
		Entries: make([]InheritedFDEntryV1, 0, len(s.order)),
	}
	files := make([]*os.File, 0, len(s.order))
	for index, relative := range s.order {
		entry := s.files[relative]
		fd, err := syscall.Dup(int(entry.sealed.Fd()))
		if err != nil {
			for _, file := range files {
				file.Close()
			}
			return InheritedFDSetV1{}, nil, fmt.Errorf("P74_CAPTURE: duplicate sealed fd: %w", err)
		}
		file := os.NewFile(uintptr(fd), relative+":child")
		files = append(files, file)
		set.Entries = append(set.Entries, InheritedFDEntryV1{
			Path: relative, FD: 3 + index, Bytes: uint64(entry.identity.Size),
			SHA256: fmt.Sprintf("%x", entry.digest),
		})
	}
	return set, files, nil
}

func OpenInheritedSnapshotV1(set InheritedFDSetV1) (*SnapshotV1, error) {
	if set.Schema != "tetra.actor.remote-authority-fd-set.v1" || set.SchemaVersion != 1 ||
		len(set.Entries) == 0 || uint64(len(set.Entries)) > FrozenLimitsV1.SealedSnapshotFDs {
		return nil, errors.New("P74_CAPTURE: inherited fd set identity")
	}
	ordered := make([]string, 0, len(set.Entries))
	files := make(map[string]*capturedFileV1, len(set.Entries))
	snapshot := &SnapshotV1{files: files}
	success := false
	defer func() {
		if !success {
			_ = snapshot.Close()
		}
	}()
	seenFD := make(map[int]struct{}, len(set.Entries))
	var total uint64
	for _, row := range set.Entries {
		if err := validateRelativePathV1(row.Path); err != nil {
			return nil, err
		}
		if row.FD < 3 {
			return nil, errors.New("P74_CAPTURE: inherited fd is not an extra file")
		}
		if _, duplicate := seenFD[row.FD]; duplicate {
			return nil, errors.New("P74_CAPTURE: duplicate inherited fd")
		}
		seenFD[row.FD] = struct{}{}
		if _, duplicate := files[row.Path]; duplicate {
			return nil, errors.New("P74_CAPTURE: duplicate inherited path")
		}
		file := os.NewFile(uintptr(row.FD), row.Path+":inherited")
		identity, err := statIdentityV1(file)
		if err != nil || identity.Size < 0 || uint64(identity.Size) != row.Bytes ||
			identity.Mode&syscall.S_IFMT != syscall.S_IFREG {
			file.Close()
			return nil, errors.New("P74_CAPTURE: inherited fd identity mismatch")
		}
		flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(row.FD), syscall.F_GETFL, 0)
		if errno != 0 || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY {
			file.Close()
			return nil, errors.New("P74_CAPTURE: inherited fd is not read-only")
		}
		seals, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(row.FD), fcntlGetSealsV1, 0)
		if errno != 0 || int(seals) != sealSealV1|sealShrinkV1|sealGrowV1|sealWriteV1 {
			file.Close()
			return nil, errors.New("P74_CAPTURE: inherited fd seals mismatch")
		}
		raw, err := readExactAtV1(file, identity.Size)
		digest := sha256.Sum256(raw)
		if err != nil || fmt.Sprintf("%x", digest) != row.SHA256 {
			file.Close()
			return nil, errors.New("P74_CAPTURE: inherited fd digest mismatch")
		}
		next, ok := checkedAddU64(total, row.Bytes)
		if !ok || next > FrozenLimitsV1.CapturedAuthorityBytes {
			file.Close()
			return nil, errors.New("P74_RESOURCE_LIMIT: inherited authority bytes")
		}
		total = next
		ordered = append(ordered, row.Path)
		files[row.Path] = &capturedFileV1{
			path: row.Path, identity: identity, digest: digest, sealed: file,
		}
		snapshot.order = ordered
	}
	sort.Strings(ordered)
	snapshot.order = ordered
	snapshot.total = total
	success = true
	return snapshot, nil
}

func validateRelativePathV1(relative string) error {
	if relative == "" || strings.HasPrefix(relative, "/") || path.Clean(relative) != relative ||
		relative == "." || strings.HasPrefix(relative, "../") || strings.Contains(relative, "//") {
		return fmt.Errorf("P74_CAPTURE: noncanonical repository path %q", relative)
	}
	if uint64(len([]byte(relative))) > FrozenLimitsV1.RepositoryPathBytes {
		return errors.New("P74_RESOURCE_LIMIT: repository path bytes")
	}
	return nil
}

func openat2V1(rootFD int, relative string) (int, error) {
	name := append([]byte(relative), 0)
	how := openHowV1{
		Flags:   uint64(syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NOFOLLOW | syscall.O_NONBLOCK),
		Resolve: resolveBeneathV1 | resolveNoSymlinksV1 | resolveNoMagicLinksV1,
	}
	fd, _, errno := syscall.Syscall6(
		linuxSysOpenat2V1,
		uintptr(rootFD),
		uintptr(unsafe.Pointer(&name[0])),
		uintptr(unsafe.Pointer(&how)),
		unsafe.Sizeof(how),
		0,
		0,
	)
	if errno != 0 {
		return -1, fmt.Errorf("P74_CAPTURE: openat2 %s: %w", relative, errno)
	}
	return int(fd), nil
}

func statIdentityV1(file *os.File) (fileIdentityV1, error) {
	var stat syscall.Stat_t
	if err := syscall.Fstat(int(file.Fd()), &stat); err != nil {
		return fileIdentityV1{}, fmt.Errorf("P74_CAPTURE: fstat: %w", err)
	}
	return fileIdentityV1{
		Device: uint64(stat.Dev), Inode: stat.Ino, Mode: stat.Mode, UID: stat.Uid,
		Links: uint64(stat.Nlink), Size: stat.Size,
		MtimeSec: stat.Mtim.Sec, MtimeNsec: stat.Mtim.Nsec,
		CtimeSec: stat.Ctim.Sec, CtimeNsec: stat.Ctim.Nsec,
	}, nil
}

func validateIdentityV1(relative string, identity fileIdentityV1, expectedUID uint32) error {
	if identity.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return fmt.Errorf("P74_CAPTURE: %s is not a regular file", relative)
	}
	if identity.Links != 1 || identity.UID != expectedUID || identity.Mode&0o022 != 0 {
		return fmt.Errorf("P74_CAPTURE: unsafe file identity for %s", relative)
	}
	if identity.Size < 0 || uint64(identity.Size) > FrozenLimitsV1.OneAuthorityFileBytes {
		return fmt.Errorf("P74_RESOURCE_LIMIT: authority file bytes: %s", relative)
	}
	return nil
}

func readExactAtV1(file *os.File, size int64) ([]byte, error) {
	if size < 0 || uint64(size) > FrozenLimitsV1.OneAuthorityFileBytes {
		return nil, errors.New("P74_RESOURCE_LIMIT: read extent")
	}
	raw := make([]byte, int(size))
	if size == 0 {
		return raw, nil
	}
	read, err := file.ReadAt(raw, 0)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("P74_CAPTURE: pread: %w", err)
	}
	if read != len(raw) {
		return nil, errors.New("P74_CAPTURE: short descriptor read")
	}
	return raw, nil
}

func validateAuthorityTextV1(relative string, raw []byte) error {
	if bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) || bytes.IndexByte(raw, 0) >= 0 ||
		bytes.IndexByte(raw, '\r') >= 0 || len(raw) == 0 || raw[len(raw)-1] != '\n' ||
		!jsonUTF8ValidV1(raw) {
		return fmt.Errorf("P74_FRAMING: invalid authority text: %s", relative)
	}
	return nil
}

func jsonUTF8ValidV1(raw []byte) bool {
	return strings.ToValidUTF8(string(raw), "\uFFFD") == string(raw)
}

func sealBytesV1(name string, raw []byte) (*os.File, error) {
	label := append([]byte("tetra-p74-"+path.Base(name)), 0)
	fd, _, errno := syscall.Syscall(
		linuxSysMemfdCreateV1,
		uintptr(unsafe.Pointer(&label[0])),
		memfdCloexecV1|memfdAllowSealingV1,
		0,
	)
	if errno != 0 {
		return nil, fmt.Errorf("P74_CAPTURE: memfd_create: %w", errno)
	}
	writer := os.NewFile(fd, name+":sealed-writer")
	fail := func(err error) (*os.File, error) {
		writer.Close()
		return nil, err
	}
	if len(raw) != 0 {
		written, err := writer.Write(raw)
		if err != nil || written != len(raw) {
			return fail(errors.New("P74_CAPTURE: write sealed snapshot"))
		}
	}
	seals := sealSealV1 | sealShrinkV1 | sealGrowV1 | sealWriteV1
	_, _, errno = syscall.Syscall(syscall.SYS_FCNTL, fd, fcntlAddSealsV1, uintptr(seals))
	if errno != 0 {
		return fail(fmt.Errorf("P74_CAPTURE: F_ADD_SEALS: %w", errno))
	}
	actual, _, errno := syscall.Syscall(syscall.SYS_FCNTL, fd, fcntlGetSealsV1, 0)
	if errno != 0 || int(actual) != seals {
		return fail(errors.New("P74_CAPTURE: memfd seals mismatch"))
	}
	readerFD, err := syscall.Open(
		fmt.Sprintf("/proc/self/fd/%d", fd), syscall.O_RDONLY|syscall.O_CLOEXEC, 0,
	)
	if err != nil {
		return fail(fmt.Errorf("P74_CAPTURE: open sealed reader: %w", err))
	}
	reader := os.NewFile(uintptr(readerFD), name+":sealed-reader")
	if err := writer.Close(); err != nil {
		reader.Close()
		return nil, fmt.Errorf("P74_CAPTURE: close sealed writer: %w", err)
	}
	readback, err := readExactAtV1(reader, int64(len(raw)))
	if err != nil || sha256.Sum256(readback) != sha256.Sum256(raw) {
		reader.Close()
		return nil, errors.New("P74_CAPTURE: sealed readback mismatch")
	}
	return reader, nil
}
