package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/compose"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func repro(root string, args []string) int {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: verify repro <run> <test-id>")
		return 4
	}
	dir, err := runDir(root, args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	r, err := ledger.ReadReceipt(dir)
	if err == nil && r.SharedRun != "" {
		dir, err = runDir(root, r.SharedRun)
		if err == nil {
			r, err = ledger.ReadReceipt(dir)
		}
	}
	if err != nil || r.RetainedImage == "" || r.Status != "failed" {
		fmt.Fprintln(os.Stderr, "repro: retained failing image unavailable:", err)
		return 2
	}
	if r.RetainedImage != filepath.Join(root, ".cache/verify/images", r.Run) {
		fmt.Fprintln(os.Stderr, "repro: invalid retained image path")
		return 2
	}
	raw, err := os.ReadFile(filepath.Join(dir, "request.json"))
	var original spec
	if err != nil || decodeJSON(raw, &original) != nil || original.Manifest == nil ||
		original.ID != r.Run || original.Root != root {
		fmt.Fprintln(os.Stderr, "repro: original request or slot manifest is unavailable")
		return 2
	}
	test, err := recordedTest(original.Tests, r.Results, args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "repro:", err)
		return 4
	}
	path, number, err := originalSlotPath(root, filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "repro:", err)
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	if _, err := pinnedGo(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "repro:", err)
		return 2
	}
	restore, err := bindRecordedRunEnvironment(root, number, r.EnvironmentDigest)
	if err != nil {
		fmt.Fprintln(os.Stderr, "repro: original environment is unavailable or changed; "+
			"restore it before retrying")
		return 2
	}
	defer restore()
	env := jobEnvironment(root, number)
	if answer.EnvironmentDigest(env) != r.EnvironmentDigest {
		fmt.Fprintln(os.Stderr, "repro: original environment is unavailable or changed; "+
			"restore it before retrying")
		return 2
	}
	executor, err := admission.New(admission.Config{
		ForceLegacy: os.Getenv("TETRA_VERIFY_ADMISSION") == "legacy",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "repro admission:", err)
		return 2
	}
	if executor.Limitation() != "" {
		fmt.Fprintln(os.Stderr, "repro admission fallback:", executor.Limitation())
	}
	services = verify.Services{Executor: executor}
	s, err := lockExactSlot(ctx, root, number)
	if err != nil {
		fmt.Fprintln(os.Stderr, "repro:", err)
		return 2
	}
	idle := false
	defer func() {
		if err := s.release(idle); err != nil {
			fmt.Fprintln(os.Stderr, "repro: release slot:", err)
		}
	}()
	if err := prepareReproSlot(ctx, s, r, *original.Manifest); err != nil {
		fmt.Fprintln(os.Stderr, "repro:", err)
		return 2
	}
	idle = true
	reproID, err := newID()
	if err != nil {
		fmt.Fprintln(os.Stderr, "repro:", err)
		return 2
	}
	resultDir := filepath.Join(root, ".cache/verify/repro", reproID)
	if err := os.MkdirAll(resultDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "repro:", err)
		return 2
	}
	log, err := ledger.Open(filepath.Join(resultDir, "ledger.jsonl"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "repro:", err)
		return 2
	}
	defer log.Close()
	result, err := answer.ReproPinned(ctx, dir, path, args[1], env, *original.Manifest,
		func(ctx context.Context, _ string, _ string, _ []string) (string, error) {
			jobs, err := makeJobs([]selector.Test{test}, *original.Manifest)
			if err != nil {
				return "incomplete", err
			}
			req := spec{Root: root, ID: reproID, Options: options{NoWait: true}}
			status, _, runErr := execute(ctx, req, resultDir, s, jobs, log)
			if errors.Is(runErr, admission.ErrScopeUncertain) {
				idle = false
			}
			return status, runErr
		})
	if err != nil {
		fmt.Fprintln(os.Stderr, "repro:", err)
		return 2
	}
	if !result.OriginalPathMatched {
		fmt.Fprintln(os.Stderr, "repro: original fixed path was not preserved")
		return 2
	}
	if printJSON(result) != 0 {
		return 2
	}
	fmt.Fprintln(os.Stderr, "repro results:", filepath.Join(resultDir, "results.jsonl"))
	if result.Status == "failed" {
		return 1
	}
	return 0
}

func recordedTest(tests []selector.Test, results []ledger.Result,
	id string) (selector.Test, error) {
	failed := false
	for _, result := range results {
		failed = failed || result.ID == id && result.Status == "failed"
	}
	if !failed {
		return selector.Test{}, errors.New("test is not a recorded failure")
	}
	for _, test := range tests {
		if test.ID() == id {
			return test, nil
		}
		if strings.HasPrefix(id, test.ID()+"/") {
			test.Name += strings.TrimPrefix(id, test.ID())
			return test, nil
		}
	}
	return selector.Test{}, errors.New("failure is not part of the original test plan")
}

func originalSlotPath(root, path string) (string, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	var captured, executed string
	for scanner.Scan() {
		var event ledger.Event
		if err := decodeJSON(scanner.Bytes(), &event); err != nil {
			return "", 0, err
		}
		if event.Kind == "capture_start" && captured == "" {
			captured = event.Detail
		} else if event.Kind == "execution_path" {
			executed = event.Detail
		}
	}
	if err := scanner.Err(); err != nil {
		return "", 0, err
	}
	path = executed
	if path == "" {
		path = captured
	}
	for n := 1; n <= 4; n++ {
		if path == filepath.Join(root, ".cache/v", strconv.Itoa(n)) {
			return path, n, nil
		}
	}
	if path != "" {
		return "", 0, errors.New("original execution was not in a managed fixed slot")
	}
	return "", 0, errors.New("original execution path is unavailable")
}

func lockExactSlot(ctx context.Context, root string, number int) (*reservedSlot, error) {
	base := filepath.Join(root, ".cache/verify/slots")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, err
	}
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(fd)
	if _, err := syscall.InotifyAddWatch(fd, base,
		syscall.IN_CLOSE_WRITE|syscall.IN_MOVED_TO|syscall.IN_CREATE|syscall.IN_DELETE); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(base, strconv.Itoa(number)+".lock")
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDONLY, 0o600)
		if err != nil {
			return nil, err
		}
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return &reservedSlot{path: filepath.Join(root, ".cache/v", strconv.Itoa(number)),
				marker: filepath.Join(base, strconv.Itoa(number)+".marker"),
				lock:   f, number: number}, nil
		}
		_ = f.Close()
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, err
		}
		if err := waitForSlot(ctx, fd); err != nil {
			return nil, err
		}
	}
}

func prepareReproSlot(ctx context.Context, s *reservedSlot, r ledger.Receipt,
	m slot.Manifest) error {
	if _, err := os.Lstat(s.path); err == nil {
		identity, err := slot.Identity(ctx, s.path)
		if err != nil {
			return err
		}
		marker, err := os.ReadFile(s.marker)
		if err != nil || string(marker) != "tetra.verify.slot.v1 idle "+identity+"\n" {
			return errors.New("original slot is not safely idle")
		}
		if err := os.WriteFile(s.marker, []byte("tetra.verify.slot.v1 busy\n"), 0o600); err != nil {
			return err
		}
		if compose.VerifyImage(ctx, s.path, r, m) == nil {
			s.identity = identity
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		id, err := newID()
		if err != nil {
			return err
		}
		base := filepath.Join(filepath.Dir(filepath.Dir(s.marker)), "displaced")
		if err := os.MkdirAll(base, 0o700); err != nil {
			return err
		}
		dest := filepath.Join(base, id+"-slot-"+strconv.Itoa(s.number))
		if err := unix.Renameat2(unix.AT_FDCWD, s.path, unix.AT_FDCWD, dest,
			unix.RENAME_NOREPLACE); err != nil {
			return fmt.Errorf("preserve displaced slot: %w", err)
		}
		fmt.Fprintln(os.Stderr, "repro: preserved previous slot at", dest)
	} else if errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(s.marker, []byte("tetra.verify.slot.v1 busy\n"), 0o600); err != nil {
			return err
		}
	} else {
		return err
	}
	if _, err := compose.SnapshotCapture(m)(ctx, r.RetainedImage, s.path, nil); err != nil {
		return fmt.Errorf("restore retained image; slot kept busy: %w", err)
	}
	identity, err := slot.Identity(ctx, s.path)
	if err != nil {
		return err
	}
	s.identity = identity
	return nil
}
