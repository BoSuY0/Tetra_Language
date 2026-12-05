//go:build linux

package admission

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"tetra_language/internal/strictjson"
)

type realRequest struct {
	ID, Start string
	PID       int
}

// RequestLease advertises real work until its owner finishes. It is also
// recovered by process identity after an owner crashes.
type RequestLease struct {
	executor *Executor
	path     string
}

func (e *Executor) RegisterRealRequest(id string) (*RequestLease, error) {
	if !safeRunID(id) {
		return nil, errors.New("invalid real request ID")
	}
	lock, err := lockState(e.cfg.StateDir)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	start, err := processStart(os.Getpid())
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(realRequest{ID: id, PID: os.Getpid(), Start: start})
	if err != nil {
		return nil, err
	}
	path := filepath.Join(e.cfg.StateDir, "requests", id+".json")
	if _, err := os.Lstat(path); err == nil {
		return nil, errors.New("real request already registered")
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := writeAtomic(path, raw); err != nil {
		return nil, err
	}
	return &RequestLease{executor: e, path: path}, nil
}

func (r *RequestLease) Close() error {
	lock, err := lockState(r.executor.cfg.StateDir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := os.Remove(r.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// HasOtherRealRequest reports whether another owner might share this job.
func (e *Executor) HasOtherRealRequest(id string) (bool, error) {
	lock, err := lockState(e.cfg.StateDir)
	if err != nil {
		return false, err
	}
	defer lock.Close()
	return e.hasRealRequests(id)
}

// RealRequestSignal is armed before it inspects the queue. It closes when a
// real request appears or notification becomes uncertain. False positives only
// abandon optional work.
func (e *Executor) RealRequestSignal(ctx context.Context,
	ignoreID string) (<-chan struct{}, error) {
	legacy := filepath.Join(e.cfg.LegacyDir, "heavy.events.jsonl")
	f, err := os.OpenFile(legacy, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	w := &watcher{inotify: fd, fds: []pollFD{{fd: int32(fd), events: pollIn}}}
	watch := func(path string, mask uint32) (int, error) {
		return syscall.InotifyAddWatch(fd, path, mask|syscall.IN_DELETE_SELF|syscall.IN_MOVE_SELF)
	}
	requestWD, err := watch(filepath.Join(e.cfg.StateDir, "requests"), syscall.IN_MOVED_TO)
	if err != nil {
		w.close()
		return nil, err
	}
	ticketWD, err := watch(filepath.Join(e.cfg.StateDir, "tickets"), syscall.IN_MOVED_TO)
	if err != nil {
		w.close()
		return nil, err
	}
	legacyDirWD, err := watch(e.cfg.LegacyDir, syscall.IN_CREATE|syscall.IN_MOVED_TO|
		syscall.IN_DELETE|syscall.IN_MOVED_FROM)
	if err != nil {
		w.close()
		return nil, err
	}
	legacyWD, err := watch(legacy, syscall.IN_MODIFY|syscall.IN_CLOSE_WRITE)
	if err != nil {
		w.close()
		return nil, err
	}
	lock, err := lockState(e.cfg.StateDir)
	if err != nil {
		w.close()
		return nil, err
	}
	pending, err := e.hasRealRequests(ignoreID)
	if err == nil && !pending {
		var tickets []ticket
		tickets, err = e.tickets()
		for _, ticket := range tickets {
			pending = pending || ticket.Class == "interactive" || ticket.Class == "merge"
		}
	}
	if err == nil && !pending {
		pending, err = pendingLegacy(legacy)
	}
	_ = lock.Close()
	if err != nil {
		w.close()
		return nil, err
	}
	done := make(chan struct{})
	if pending {
		w.close()
		close(done)
		return done, nil
	}
	go func() {
		defer close(done)
		defer w.close()
		buffer := make([]byte, 64*1024)
		for {
			if err := w.wait(ctx); err != nil {
				return
			}
			for {
				n, err := syscall.Read(fd, buffer)
				if errors.Is(err, syscall.EAGAIN) {
					break
				}
				if err != nil || n == 0 || e.signalEvent(buffer[:n], requestWD, ticketWD,
					legacyDirWD, legacyWD, ignoreID) {
					return
				}
			}
		}
	}()
	return done, nil
}

func (e *Executor) signalEvent(data []byte, requestWD, ticketWD, legacyDirWD, legacyWD int,
	ignoreID string) bool {
	for len(data) > 0 {
		if len(data) < syscall.SizeofInotifyEvent {
			return true
		}
		wd := int(int32(binary.NativeEndian.Uint32(data[0:4])))
		mask := binary.NativeEndian.Uint32(data[4:8])
		size := int(binary.NativeEndian.Uint32(data[12:16]))
		if size > len(data)-syscall.SizeofInotifyEvent {
			return true
		}
		name := strings.TrimRight(
			string(data[syscall.SizeofInotifyEvent:syscall.SizeofInotifyEvent+size]), "\x00")
		data = data[syscall.SizeofInotifyEvent+size:]
		if mask&(syscall.IN_Q_OVERFLOW|syscall.IN_IGNORED|syscall.IN_DELETE_SELF|
			syscall.IN_MOVE_SELF) != 0 {
			return true
		}
		switch wd {
		case requestWD:
			if strings.HasSuffix(name, ".json") && name != ignoreID+".json" {
				return true
			}
		case ticketWD:
			if !strings.HasSuffix(name, ".ticket") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(e.cfg.StateDir, "tickets", name))
			var t ticket
			if err != nil || strictjson.DecodeExtensible(raw, &t, strictjson.UnlimitedLimits()) != nil ||
				classRank(t.Class) == 3 ||
				t.Class == "interactive" || t.Class == "merge" {
				return true
			}
		case legacyDirWD:
			if name == "heavy.events.jsonl" {
				return true
			}
		case legacyWD:
			return true
		default:
			return true
		}
	}
	return false
}

// Called with the admission state lock held.
func (e *Executor) hasRealRequests(ignoreID string) (bool, error) {
	dir := filepath.Join(e.cfg.StateDir, "requests")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return false, err
		}
		var request realRequest
		err = strictjson.DecodeExtensible(raw, &request, strictjson.UnlimitedLimits())
		if err != nil || !safeRunID(request.ID) || request.PID <= 0 ||
			request.Start == "" || entry.Name() != request.ID+".json" {
			return false, fmt.Errorf("invalid real request marker: %s", entry.Name())
		}
		start, err := processStart(request.PID)
		if errors.Is(err, os.ErrNotExist) || err == nil && start != request.Start {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return false, err
			}
			continue
		}
		if err != nil {
			return false, err
		}
		if request.ID != ignoreID {
			return true, nil
		}
	}
	return false, nil
}

func pendingLegacy(path string) (bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return false, err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	pending := map[string]bool{}
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadBytes('\n')
		if err == io.EOF && len(line) == 0 {
			break
		}
		if err != nil {
			return false, fmt.Errorf("partial heavy ledger: %w", err)
		}
		var event struct{ ID, Event string }
		if strictjson.DecodeExtensible(line, &event, strictjson.UnlimitedLimits()) != nil {
			return false, errors.New("invalid heavy ledger event")
		}
		pid, suffix, ok := strings.Cut(event.ID, ".")
		if !ok || suffix == "" {
			continue
		}
		if _, err := strconv.Atoi(pid); err != nil {
			continue
		}
		switch event.Event {
		case "enqueue":
			pending[event.ID] = true
		case "start", "end":
			delete(pending, event.ID)
		}
	}
	for id := range pending {
		pidText, _, _ := strings.Cut(id, ".")
		pid, _ := strconv.Atoi(pidText)
		if err := syscall.Kill(pid, 0); err == nil || errors.Is(err, syscall.EPERM) {
			return true, nil
		} else if !errors.Is(err, syscall.ESRCH) {
			return false, err
		}
	}
	return false, nil
}
