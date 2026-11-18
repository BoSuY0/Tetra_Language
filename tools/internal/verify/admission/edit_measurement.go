//go:build linux

package admission

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// TrackedEditDirectories returns the existing parent directories of tracked
// and non-ignored files. It does not start a watcher.
func TrackedEditDirectories(ctx context.Context, root string) ([]string, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("edit measurement root must be absolute")
	}
	cmd := exec.CommandContext(ctx, "git", "ls-files", "-z", "--cached", "--others",
		"--exclude-standard")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	raw, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	dirs := map[string]bool{".": true}
	for _, item := range bytes.Split(raw, []byte{0}) {
		path := string(item)
		if path == "" || ignoredEditPath(path) {
			continue
		}
		if !safeEditPath(path) {
			return nil, fmt.Errorf("unsafe tracked path %q", path)
		}
		for dir := filepath.Dir(path); dir != "."; dir = filepath.Dir(dir) {
			dirs[dir] = true
		}
	}
	result := make([]string, 0, len(dirs))
	for dir := range dirs {
		result = append(result, dir)
	}
	sort.Strings(result)
	return result, nil
}

// EditMonitor is opt-in. Its events are filesystem observations, not proof of
// who made an edit. Call Run only for an explicitly requested measurement.
type EditMonitor struct {
	root, ledger string
	watcher      *watcher
	dirs         map[int]string
	onEdit       func(string)
}

// NewEditMonitor installs watches before returning. Directories are relative
// to root; newly created directories get watched while Run is active.
func NewEditMonitor(root, ledger string, directories []string) (*EditMonitor, error) {
	if !filepath.IsAbs(root) || !filepath.IsAbs(ledger) {
		return nil, errors.New("edit measurement paths must be absolute")
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	m := &EditMonitor{root: root, ledger: ledger, dirs: map[int]string{},
		watcher: &watcher{inotify: fd, fds: []pollFD{{fd: int32(fd), events: pollIn}}}}
	all := append([]string{"."}, directories...)
	for _, dir := range all {
		if dir != "." && (!safeEditPath(dir) || ignoredEditPath(dir)) {
			m.Close()
			return nil, fmt.Errorf("invalid edit watch path %q", dir)
		}
		if err := m.addDirectory(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
			m.Close()
			return nil, err
		}
	}
	return m, nil
}

func (m *EditMonitor) addDirectory(rel string) error {
	path := filepath.Join(m.root, rel)
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("edit watch is not a real directory: %s", rel)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return fmt.Errorf("edit watch has a symlinked parent: %s", rel)
	}
	mask := uint32(syscall.IN_MODIFY | syscall.IN_ATTRIB | syscall.IN_CLOSE_WRITE |
		syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO |
		syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF)
	wd, err := syscall.InotifyAddWatch(m.watcher.inotify, path, mask)
	if err == nil {
		m.dirs[wd] = rel
	}
	return err
}

// Run appends edits until cancellation. Overflow is an error, never a claim
// that the observation was complete.
func (m *EditMonitor) Run(ctx context.Context) error {
	buffer := make([]byte, 64<<10)
	for {
		waitErr := m.watcher.wait(ctx)
		if waitErr != nil && ctx.Err() == nil {
			return waitErr
		}
		for {
			n, err := syscall.Read(m.watcher.inotify, buffer)
			if err == syscall.EAGAIN {
				break
			}
			if err != nil {
				return err
			}
			if n == 0 {
				return errors.New("edit measurement descriptor closed")
			}
			for offset := 0; offset < n; {
				if n-offset < syscall.SizeofInotifyEvent {
					return errors.New("partial inotify event")
				}
				event := (*syscall.InotifyEvent)(unsafe.Pointer(&buffer[offset]))
				length := syscall.SizeofInotifyEvent + int(event.Len)
				if length > n-offset {
					return errors.New("partial inotify event name")
				}
				if event.Mask&syscall.IN_Q_OVERFLOW != 0 {
					_ = m.recordEvent("edit_overflow", "")
					return errors.New("edit measurement overflowed; results are incomplete")
				}
				dir, known := m.dirs[int(event.Wd)]
				if known && event.Mask&syscall.IN_IGNORED == 0 {
					start := offset + syscall.SizeofInotifyEvent
					name := strings.TrimRight(string(buffer[start:offset+length]), "\x00")
					rel := filepath.Join(dir, name)
					if !ignoredEditPath(rel) {
						if err := m.record(rel); err != nil {
							return err
						}
						if event.Mask&syscall.IN_ISDIR != 0 &&
							event.Mask&(syscall.IN_CREATE|syscall.IN_MOVED_TO) != 0 {
							if err := m.addTree(rel); err != nil && !errors.Is(err, os.ErrNotExist) {
								return err
							}
						}
					}
				}
				offset += length
			}
		}
		if waitErr != nil {
			return waitErr
		}
	}
}

func (m *EditMonitor) addTree(rel string) error {
	visit := func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(m.root, path)
		if err != nil || !safeEditPath(name) {
			return errors.New("new edit watch escapes root")
		}
		if ignoredEditPath(name) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return m.addDirectory(name)
		}
		return nil
	}
	return filepath.WalkDir(filepath.Join(m.root, rel), visit)
}

func (m *EditMonitor) record(path string) error {
	if err := m.recordEvent("edit", path); err != nil {
		return err
	}
	if m.onEdit != nil {
		m.onEdit(path)
	}
	return nil
}

func (m *EditMonitor) recordEvent(event, path string) error {
	raw, err := json.Marshal(struct {
		Schema string    `json:"schema"`
		Event  string    `json:"event"`
		Time   time.Time `json:"time"`
		Path   string    `json:"path"`
	}{Schema: "tetra.heavy.event.v1", Event: event, Time: time.Now().UTC(), Path: path})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(m.ledger, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return nil
}

// Close releases the inotify descriptor after Run has stopped.
func (m *EditMonitor) Close() { m.watcher.close() }

func safeEditPath(path string) bool {
	return path != "" && !filepath.IsAbs(path) && filepath.Clean(path) == path &&
		path != ".." && !strings.HasPrefix(path, "../")
}

func ignoredEditPath(path string) bool {
	for _, ignored := range []string{".cache", ".git", ".tetra_cache"} {
		if path == ignored || strings.HasPrefix(path, ignored+"/") {
			return true
		}
	}
	return false
}
