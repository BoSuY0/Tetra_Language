package slot

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/filehash"
)

type quickSourceBaseKey struct{}

// WithQuickSourceBase enables a raw checkout snapshot for an ordinary quick slot.
// The snapshot contains no private Git view, derived trust, or test outputs.
func WithQuickSourceBase(ctx context.Context) context.Context {
	return context.WithValue(ctx, quickSourceBaseKey{}, true)
}

const sourceBaseRecordLimit = 12 << 20

type sourceBaseRecord struct {
	Seal    string            `json:"seal"`
	Scratch []string          `json:"scratch"`
	Files   map[string]string `json:"files"`
}

type sourceBase struct {
	dir     string
	lock    *os.File
	current map[string]string
	delta   []string
	seal    string
	reused  bool
}

// sourceFileKeys fails closed for missing inputs and nonregular files. Compare
// the complete current file list, including untracked and named ignored inputs.
// Git status alone can hide changes to files marked assume-unchanged.
func sourceFileKeys(ctx context.Context, root string, paths []string,
	scratch []string,
) map[string]string {
	keys := make(map[string]string, len(paths))
	dirs := map[string]bool{".": true}
	for _, path := range paths {
		if ctx.Err() != nil || !utf8.ValidString(path) {
			return nil
		}
		if slices.ContainsFunc(scratch, func(sub string) bool {
			return sub == path || strings.HasPrefix(path, sub+"/")
		}) {
			continue
		}
		for parent := filepath.Dir(path); !dirs[parent]; parent = filepath.Dir(parent) {
			info, err := os.Lstat(filepath.Join(root, parent))
			if err != nil || !info.IsDir() {
				return nil
			}
			dirs[parent] = true
		}
		info, err := os.Lstat(filepath.Join(root, path))
		if err != nil {
			return nil
		}
		key, err := filehash.Identity(info)
		if err != nil {
			return nil
		}
		keys[path] = key
	}
	return keys
}

func openSourceBase(ctx context.Context, root string, paths []string, m Manifest) *sourceBase {
	if !slices.Contains(m.Scratch, ".cache") {
		return nil
	}
	parent := filepath.Join(root, ".cache/verify")
	if real, err := filepath.EvalSymlinks(parent); err != nil || real != parent {
		return nil
	}
	dir := filepath.Join(parent, "quick-source-base")
	if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
		return nil
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return nil
	}
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,
		0o600)
	if err != nil {
		return nil
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil
	}
	base := &sourceBase{dir: dir, lock: lock}
	base.current = sourceFileKeys(ctx, root, paths, m.Scratch)
	if len(base.current) == 0 || !base.load(ctx, paths, m) {
		lock.Close()
		return nil
	}
	return base
}

func (b *sourceBase) load(ctx context.Context, paths []string, m Manifest) bool {
	_, err := os.Lstat(b.image())
	if os.IsNotExist(err) {
		return true
	}
	if err != nil {
		return false
	}
	flags := os.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK
	file, err := os.OpenFile(filepath.Join(b.dir, "record.json"), flags, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(file, sourceBaseRecordLimit+1))
	var record sourceBaseRecord
	if err != nil || len(raw) > sourceBaseRecordLimit ||
		strictjson.Decode(raw, &record, strictjson.UnlimitedLimits()) != nil ||
		!slices.Equal(record.Scratch, m.Scratch) || len(record.Files) == 0 {
		return false
	}
	// A deletion could also change the directory inventory. For a deletion,
	// glob or manifest change that drops a file, use the complete capture path.
	for path := range record.Files {
		if _, exists := b.current[path]; !exists {
			return false
		}
	}
	seal, err := sourceBaseSeal(ctx, b.image())
	if err != nil || seal != record.Seal {
		return false
	}
	b.seal = seal
	for _, path := range paths {
		key, present := b.current[path]
		if !present || key != record.Files[path] {
			b.delta = append(b.delta, path)
		}
	}
	return true
}

func (b *sourceBase) image() string { return filepath.Join(b.dir, "image") }

func (b *sourceBase) snapshot(ctx context.Context, dest string) error {
	if b.seal == "" {
		return nil
	}
	if err := btrfs(ctx, "subvolume", "snapshot", b.image(), dest); err != nil {
		return err
	}
	b.reused = true
	return nil
}

func (b *sourceBase) clone(ctx context.Context, root, dest string, paths []string,
	m Manifest,
) (int, error) {
	if !b.reused {
		if err := copyFiles(ctx, root, dest, paths); err != nil {
			return len(paths), err
		}
		if maps.Equal(sourceFileKeys(ctx, root, paths, m.Scratch), b.current) {
			b.store(ctx, dest, m.Scratch)
		}
		return len(paths), nil
	}
	for _, path := range b.delta {
		if err := os.Remove(filepath.Join(dest, path)); err != nil && !os.IsNotExist(err) {
			return len(b.delta), err
		}
	}
	if err := copyFiles(ctx, root, dest, b.delta); err != nil {
		return len(b.delta), err
	}
	pathsNow, listErr := files(root, m.IgnoredInputs, m.Scratch, m.WritableInputExceptions)
	seal, err := sourceBaseSeal(ctx, b.image())
	if listErr != nil || !slices.Equal(pathsNow, paths) || err != nil || seal != b.seal ||
		!maps.Equal(sourceFileKeys(ctx, root, paths, m.Scratch), b.current) {
		return len(b.delta), errors.New("source changed during quick snapshot capture")
	}
	return len(b.delta), nil
}

func (b *sourceBase) store(ctx context.Context, source string, scratch []string) {
	// Keep at most one raw source image. Publish the record only after the
	// kernel confirms that the image is read-only. A partial cache is ignored.
	image := b.image()
	if err := btrfs(ctx, "subvolume", "snapshot", "-r", source, image); err != nil {
		return
	}
	seal, err := sourceBaseSeal(ctx, image)
	if err != nil {
		return
	}
	raw, err := json.Marshal(sourceBaseRecord{Seal: seal, Scratch: scratch, Files: b.current})
	if err != nil || len(raw) > sourceBaseRecordLimit {
		return
	}
	file, err := os.OpenFile(filepath.Join(b.dir, "record.json"),
		os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err == nil {
		defer file.Close()
		_, _ = file.Write(raw)
	}
}

func sourceBaseSeal(ctx context.Context, path string) (string, error) {
	identity, err := RetainedIdentity(ctx, path)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "btrfs", "property", "get", "-ts", path, "ro")
	if raw, err := cmd.Output(); err != nil || string(raw) != "ro=true\n" {
		return "", errors.New("quick source image is not read-only")
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	if err != nil {
		return "", err
	}
	defer file.Close()
	// BTRFS_IOC_GET_SUBVOL_INFO from linux/btrfs.h. Bind the UUID and latest
	// transaction as well as the ordinary root identity before reusing bytes.
	var info [504]byte
	const getSubvolumeInfo = 0x81f8943c
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), getSubvolumeInfo,
		uintptr(unsafe.Pointer(&info[0])))
	if errno != 0 {
		return "", errno
	}
	generation := binary.NativeEndian.Uint64(info[280:288])
	return fmt.Sprintf("%s:%d:%s", identity, generation, hex.EncodeToString(info[296:312])), nil
}
