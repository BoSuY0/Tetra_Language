//go:build linux

package mutate

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

type saveWatcher struct {
	file  *os.File
	root  string
	dirs  map[int]string
	saves chan struct{}
	errs  chan error
	done  chan struct{}
	once  sync.Once
}

func newSaveWatcher(root string) (*saveWatcher, error) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	w := &saveWatcher{file: os.NewFile(uintptr(fd), "verify-watch"), root: root,
		dirs: map[int]string{}, saves: make(chan struct{}, 1), errs: make(chan error, 1),
		done: make(chan struct{})}
	if err := w.addTree(root); err != nil {
		_ = w.file.Close()
		return nil, err
	}
	go w.read()
	return w, nil
}

func (w *saveWatcher) addTree(root string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if path != w.root && ignoredWatchDir(d.Name()) {
			return filepath.SkipDir
		}
		mask := uint32(syscall.IN_CLOSE_WRITE | syscall.IN_MOVED_TO | syscall.IN_MOVED_FROM |
			syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF)
		wd, err := syscall.InotifyAddWatch(int(w.file.Fd()), path, mask)
		if err != nil {
			return err
		}
		w.dirs[wd] = path
		return nil
	})
}

func ignoredWatchDir(name string) bool {
	return name == ".git" || name == ".cache" || name == ".tetra_cache"
}

func (w *saveWatcher) read() {
	defer close(w.done)
	buf := make([]byte, 64<<10)
	for {
		n, err := w.file.Read(buf)
		if err != nil {
			if !errors.Is(err, os.ErrClosed) {
				w.errs <- err
			}
			return
		}
		for offset := 0; offset+syscall.SizeofInotifyEvent <= n; {
			data := buf[offset:]
			wd := int(int32(binary.NativeEndian.Uint32(data[0:4])))
			mask := binary.NativeEndian.Uint32(data[4:8])
			length := int(binary.NativeEndian.Uint32(data[12:16]))
			end := offset + syscall.SizeofInotifyEvent + length
			if end > n {
				w.errs <- errors.New("truncated inotify event")
				return
			}
			offset = end
			if mask&syscall.IN_Q_OVERFLOW != 0 {
				w.errs <- errors.New("save events overflowed; watch evidence is incomplete")
				return
			}
			dir, known := w.dirs[wd]
			if !known {
				continue
			}
			nameBytes := data[syscall.SizeofInotifyEvent : syscall.SizeofInotifyEvent+length]
			name := strings.TrimRight(string(nameBytes), "\x00")
			if name != "" && ignoredWatchDir(name) {
				continue
			}
			if mask&syscall.IN_IGNORED != 0 {
				delete(w.dirs, wd)
				continue
			}
			if mask&syscall.IN_ISDIR != 0 && mask&(syscall.IN_CREATE|syscall.IN_MOVED_TO) != 0 {
				if err := w.addTree(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
					w.errs <- fmt.Errorf("watch new directory: %w", err)
					return
				}
			}
			select {
			case w.saves <- struct{}{}:
			default:
			}
		}
	}
}

func (w *saveWatcher) close() {
	w.once.Do(func() {
		_ = w.file.Close()
		<-w.done
	})
}
