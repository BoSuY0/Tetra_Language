//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"tetra_language/tools/internal/verify/slot"
)

// These Linux Btrfs ioctls return subvolume identity, generation and child roots.
const (
	btrfsGetSubvolInfo    = 0x81f8943c
	btrfsGetSubvolRootref = 0xd000943d
	btrfsRootReadonly     = 1
)

var measureImageTree = slot.AllocatedBytes
var measureImageRoot = slot.AllocatedBytesExcept

type imageSizeFingerprint struct {
	Identity   string   `json:"identity"`
	UUID       string   `json:"uuid"`
	Generation uint64   `json:"generation"`
	Scratch    []string `json:"scratch"`
}

type imageSizePayload struct {
	Schema      string               `json:"schema"`
	Fingerprint imageSizeFingerprint `json:"fingerprint"`
	Bytes       uint64               `json:"bytes"`
}

type imageSizeRecord struct {
	Payload imageSizePayload `json:"payload"`
	Digest  string           `json:"sha256"`
}

type subvolumeInfo struct {
	identity   string
	uuid       string
	generation uint64
	readonly   bool
	treeID     uint64
}

func subvolumeInfoFor(path string) (subvolumeInfo, error) {
	var result subvolumeInfo
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return result, errors.New("unsupported Btrfs ioctl architecture")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return result, errors.Join(errors.New("image path is not canonical"), err)
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|
		syscall.O_CLOEXEC, 0)
	if err != nil {
		return result, err
	}
	defer syscall.Close(fd)
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil || stat.Ino != 256 {
		return result, errors.Join(errors.New("image is not a subvolume root"), err)
	}
	var raw [504]byte
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), btrfsGetSubvolInfo,
		uintptr(unsafe.Pointer(&raw[0])))
	if errno != 0 {
		return result, errno
	}
	result.treeID = binary.LittleEndian.Uint64(raw[0:8])
	result.generation = binary.LittleEndian.Uint64(raw[280:288])
	result.readonly = binary.LittleEndian.Uint64(raw[288:296])&btrfsRootReadonly != 0
	result.uuid = hex.EncodeToString(raw[296:312])
	result.identity = fmt.Sprintf("%d:%d", stat.Dev, result.treeID)
	if result.treeID == 0 || result.generation == 0 || result.uuid == strings.Repeat("0", 32) {
		return subvolumeInfo{}, errors.New("incomplete Btrfs subvolume identity")
	}
	return result, nil
}

func childSubvolumeIDs(path string) ([]uint64, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|
		syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(fd)
	var raw [4096]byte
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), btrfsGetSubvolRootref,
		uintptr(unsafe.Pointer(&raw[0])))
	if errno != 0 {
		return nil, errno
	}
	count := int(raw[4088])
	if count == 255 {
		return nil, errors.New("too many child subvolumes to cache safely")
	}
	ids := make([]uint64, count)
	for i := range ids {
		ids[i] = binary.LittleEndian.Uint64(raw[8+i*16 : 16+i*16])
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

// Only the sealed root is cached. Scratch is writable and is measured afresh.
// An unexpected nested subvolume makes the whole image fall back to a walk.
func imageFingerprint(path, identity string, scratch []string) (imageSizeFingerprint, error) {
	var result imageSizeFingerprint
	info, err := subvolumeInfoFor(path)
	if err != nil || !info.readonly || info.identity != identity {
		return result, errors.Join(errors.New("image is not the recorded read-only root"), err)
	}
	children, err := childSubvolumeIDs(path)
	if err != nil {
		return result, err
	}
	names := append([]string(nil), scratch...)
	sort.Strings(names)
	ids := make([]uint64, 0, len(names))
	descriptions := make([]string, 0, len(names))
	for i, name := range names {
		if name == "" || name == "." || filepath.IsAbs(name) || filepath.Clean(name) != name ||
			name == ".." || strings.HasPrefix(name, "../") ||
			(i > 0 && (name == names[i-1] || strings.HasPrefix(name, names[i-1]+"/"))) {
			return result, errors.New("invalid scratch inventory")
		}
		child, err := subvolumeInfoFor(filepath.Join(path, name))
		if err != nil {
			return result, err
		}
		ids = append(ids, child.treeID)
		descriptions = append(descriptions, name+"="+child.identity+":"+child.uuid)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) != len(children) {
		return result, errors.New("unexpected child subvolume")
	}
	for i := range ids {
		if ids[i] != children[i] || i > 0 && ids[i] == ids[i-1] {
			return result, errors.New("child subvolume identity changed")
		}
	}
	return imageSizeFingerprint{Identity: info.identity, UUID: info.uuid,
		Generation: info.generation, Scratch: descriptions}, nil
}

func imageSizeDigest(payload imageSizePayload) string {
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func imageSizePath(root, run string) string {
	return filepath.Join(root, ".cache/verify/image-sizes", run+".json")
}

func readImageSize(path string, fingerprint imageSizeFingerprint) (uint64, bool) {
	if err := canonicalOptionalDirectory(filepath.Dir(path)); err != nil {
		return 0, false
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return 0, false
	}
	f := os.NewFile(uintptr(fd), "image-size")
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<10 {
		return 0, false
	}
	raw, err := io.ReadAll(io.LimitReader(f, 16<<10+1))
	var record imageSizeRecord
	if err != nil || decodeJSON(raw, &record) != nil ||
		record.Payload.Schema != "tetra.verify.image-size.v1" ||
		record.Digest != imageSizeDigest(record.Payload) {
		return 0, false
	}
	want, _ := json.Marshal(fingerprint)
	got, _ := json.Marshal(record.Payload.Fingerprint)
	if string(want) != string(got) {
		return 0, false
	}
	return record.Payload.Bytes, true
}

func writeImageSize(root, run string, fingerprint imageSizeFingerprint, size uint64) error {
	dir := filepath.Dir(imageSizePath(root, run))
	for _, path := range []string{root, filepath.Join(root, ".cache"),
		filepath.Join(root, ".cache/verify"), dir} {
		if err := canonicalOptionalDirectory(path); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".size-*")
	if err != nil {
		return err
	}
	temporary := f.Name()
	defer os.Remove(temporary)
	payload := imageSizePayload{Schema: "tetra.verify.image-size.v1", Fingerprint: fingerprint,
		Bytes: size}
	record := imageSizeRecord{Payload: payload, Digest: imageSizeDigest(payload)}
	err = json.NewEncoder(f).Encode(record)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temporary, imageSizePath(root, run))
}

func retainedImageBytes(ctx context.Context, root string, state imageState) (uint64, error) {
	record := state.record
	if state.retired || record.Identity == "" {
		return measureImageTree(ctx, record.Path)
	}
	manifest, err := slot.ReadManifest(record.Path)
	if err != nil {
		return measureImageTree(ctx, record.Path)
	}
	fingerprint, err := imageFingerprint(record.Path, record.Identity, manifest.Scratch)
	if err != nil {
		return measureImageTree(ctx, record.Path)
	}
	size, cached := readImageSize(imageSizePath(root, record.Run), fingerprint)
	if !cached {
		size, err = measureImageRoot(ctx, record.Path, manifest.Scratch)
		if err != nil {
			return 0, err
		}
	}
	sealedSize := size
	for _, name := range manifest.Scratch {
		measured, err := slot.AllocatedBytes(ctx, filepath.Join(record.Path, name))
		if err != nil {
			return 0, err
		}
		if measured > math.MaxUint64-size {
			return 0, errors.New("retained image size overflow")
		}
		size += measured
	}
	after, err := imageFingerprint(record.Path, record.Identity, manifest.Scratch)
	beforeJSON, _ := json.Marshal(fingerprint)
	afterJSON, _ := json.Marshal(after)
	if err != nil || string(beforeJSON) != string(afterJSON) {
		return 0, errors.Join(errors.New("retained image changed during measurement"), err)
	}
	if !cached {
		// A missing or unwritable sidecar costs another walk on the next pass.
		_ = writeImageSize(root, record.Run, fingerprint, sealedSize)
	}
	return size, nil
}
