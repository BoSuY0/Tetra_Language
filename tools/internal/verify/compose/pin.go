package compose

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// Pin prevents the core runner from recycling a managed slot until release.
// Retained artifacts outside .cache/v are not managed by the core slot pool;
// their caller must keep them until the operation completes.
func Pin(path string) (release func(), err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err == nil {
		abs = resolved
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	parent := filepath.Dir(abs)
	cache := filepath.Dir(parent)
	if filepath.Base(parent) != "v" || filepath.Base(cache) != ".cache" {
		return func() {}, nil
	}
	n, numberErr := strconv.Atoi(filepath.Base(abs))
	if numberErr != nil || n < 1 || n > 4 || strconv.Itoa(n) != filepath.Base(abs) {
		return nil, fmt.Errorf("unrecognized managed slot: %s", path)
	}
	lock := filepath.Join(cache, "verify", "slots", strconv.Itoa(n)+".lock")
	f, err := os.Open(lock)
	if err != nil {
		return nil, fmt.Errorf("slot lease unavailable: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("slot is in use: %w", err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
