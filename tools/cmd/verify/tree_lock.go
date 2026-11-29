package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

type treeLock struct {
	dir string
	run string
}

// acquireTreeLock uses the shared protocol-v2 helper without reclaiming another owner.
func acquireTreeLock(ctx context.Context, root, id string) (*treeLock, error) {
	if _, err := runDir(root, id); err != nil {
		return nil, err
	}
	base := filepath.Join(root, ".cache/memory-w3-20261011")
	dir := filepath.Join(base, "locks")
	helper := filepath.Join(base, "bin/lock-try")
	if info, err := os.Stat(helper); err != nil || info.Mode()&0o111 == 0 {
		return nil, fmt.Errorf("tree lock helper is unavailable: %s", helper)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	run := "verify-" + id
	defer os.Remove(filepath.Join(dir, "queue-"+run))
	defer os.Remove(filepath.Join(dir, "want-"+run))
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(fd)
	if _, err = syscall.InotifyAddWatch(fd, dir, syscall.IN_DELETE|syscall.IN_MOVED_FROM); err != nil {
		return nil, err
	}
	for {
		cmd := exec.CommandContext(ctx, helper, run, "verify-live-tree")
		cmd.Env = envWith(os.Environ(), map[string]string{"LOCK_DIR": dir})
		out, err := cmd.CombinedOutput()
		if err == nil {
			lock := &treeLock{dir: dir, run: run}
			if err := lock.checkOwner(); err != nil {
				return nil, err
			}
			if ctx.Err() != nil {
				if err := lock.release(); err != nil {
					return nil, fmt.Errorf("release tree lock after deadline: %w", err)
				}
				return nil, ctx.Err()
			}
			return lock, nil
		}
		if ctx.Err() != nil {
			lock := &treeLock{dir: dir, run: run}
			if lock.checkOwner() == nil {
				if err := lock.release(); err != nil {
					return nil, fmt.Errorf("release tree lock after cancellation: %w", err)
				}
			}
			return nil, ctx.Err()
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || len(out) != 0 {
			return nil, fmt.Errorf("tree lock helper: %w: %s", err, strings.TrimSpace(string(out)))
		}
		if err = waitForSlot(ctx, fd); err != nil {
			return nil, fmt.Errorf("wait for tree lock: %w", err)
		}
	}
}

func (l *treeLock) checkOwner() error {
	data, err := os.ReadFile(filepath.Join(l.dir, "tree/owner"))
	if err != nil {
		return fmt.Errorf("read tree lock owner: %w", err)
	}
	lines := strings.Split(string(data), "\n")
	hasRun, hasProtocol := false, false
	for _, line := range lines {
		hasRun = hasRun || line == "run="+l.run
		hasProtocol = hasProtocol || line == "protocol=v2"
	}
	if !hasRun || !hasProtocol {
		return errors.New("tree lock ownership or protocol changed")
	}
	return nil
}

func (l *treeLock) release() error {
	if err := l.checkOwner(); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(l.dir, "tree/owner")); err != nil {
		return err
	}
	return os.Remove(filepath.Join(l.dir, "tree"))
}
