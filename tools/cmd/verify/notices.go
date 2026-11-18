package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/compose"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/notice"
)

type pendingNotice struct {
	Run, Subscriber string
	Shared          bool
}

type failureNotice struct {
	Kind, Run, Image, Test, Evidence string
	Time                             time.Time
	ChangedFiles                     []string
}

func subscriberID(id string) string {
	if value := os.Getenv("TETRA_VERIFY_SUBSCRIBER"); value != "" {
		return value
	}
	return id
}

func noticeStore(root string) notice.Store {
	return notice.Store{Root: filepath.Join(root, ".cache/verify/notices")}
}

// Write the recovery marker first. A durable failure ledger can then recreate
// any intent lost before Enqueue or during its fan-out.
func prepareFailureNotices(req spec, r ledger.Receipt, shared bool, changed []string,
	log *ledger.Writer) error {
	base := filepath.Join(req.Root, ".cache/verify/notice-recovery")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(pendingNotice{Run: req.ID, Subscriber: req.Subscriber, Shared: shared})
	if err != nil {
		return err
	}
	marker := filepath.Join(base, req.ID+".json")
	f, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = f.Write(append(raw, '\n')); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := syncDirectory(base); err != nil {
		return err
	}
	dir, err := runDir(req.Root, req.ID)
	if err != nil {
		return err
	}
	for _, result := range r.Results {
		if result.Status != "failed" {
			continue
		}
		event := failureNotice{Kind: "failure_notice", Run: req.ID, Image: r.Image,
			Test: result.ID, Evidence: filepath.Join(dir, "results.jsonl"), Time: time.Now().UTC(),
			ChangedFiles: changed}
		if err := log.Append(event); err != nil {
			return err
		}
	}
	return nil
}

func changedSinceGreen(ctx context.Context, req spec, r ledger.Receipt) ([]string, error) {
	if req.Manifest == nil || r.RetainedImage == "" {
		return nil, errors.New("retained failure image or manifest is unavailable")
	}
	green, err := lastOwnedGreen(req.Root, req.Subscriber, r.Started, *req.Manifest)
	if err != nil {
		return nil, err
	}
	dir, err := runDir(req.Root, green.Run)
	if err != nil {
		return nil, err
	}
	greenReceipt, err := ledger.ReadReceipt(dir)
	if err != nil {
		return nil, err
	}
	if err := compose.VerifyImage(ctx, green.Path, greenReceipt, *req.Manifest); err != nil {
		return nil, err
	}
	if err := compose.VerifyImage(ctx, r.RetainedImage, r, *req.Manifest); err != nil {
		return nil, err
	}
	return compose.ChangedFiles(ctx, green.Path, r.RetainedImage, *req.Manifest)
}

func recoverNotices(root, ownRun string) error {
	base := filepath.Join(root, ".cache/verify/notice-recovery")
	entries, err := os.ReadDir(base)
	if errors.Is(err, os.ErrNotExist) {
		return noticeStore(root).Flush()
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("invalid notice marker: %s", entry.Name())
		}
		marker := filepath.Join(base, entry.Name())
		raw, err := os.ReadFile(marker)
		if err != nil {
			return err
		}
		var pending pendingNotice
		if err := decodeJSON(raw, &pending); err != nil || pending.Subscriber == "" ||
			entry.Name() != pending.Run+".json" {
			return fmt.Errorf("invalid notice marker: %s", entry.Name())
		}
		dir, err := runDir(root, pending.Run)
		if err != nil {
			return err
		}
		var lock *os.File
		if pending.Run != ownRun {
			lock, err = os.OpenFile(filepath.Join(dir, "owner.lock"), os.O_RDONLY, 0)
			if err != nil {
				return err
			}
			err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if errors.Is(err, syscall.EWOULDBLOCK) {
				lock.Close()
				continue
			}
			if err != nil {
				lock.Close()
				return err
			}
		}
		err = recoverNotice(root, dir, pending)
		if lock != nil {
			_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
			_ = lock.Close()
		}
		if err != nil {
			return err
		}
		if err := os.Remove(marker); err != nil {
			return err
		}
		if err := syncDirectory(base); err != nil {
			return err
		}
	}
	return noticeStore(root).Flush()
}

func recoverNotice(root, dir string, pending pendingNotice) error {
	f, err := os.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		return err
	}
	defer f.Close()
	subscribers := []string{pending.Subscriber}
	if pending.Shared {
		sharing := admission.Sharing{Root: filepath.Join(root, ".cache/verify/sharing"),
			RunsDir: filepath.Join(root, ".cache/verify/runs")}
		subscribers, err = sharing.Subscribers(pending.Run)
		if err != nil || len(subscribers) == 0 {
			return fmt.Errorf("shared notice subscribers unavailable: %w", err)
		}
	}
	reader := bufio.NewReader(f)
	for {
		line, readErr := reader.ReadBytes('\n')
		if readErr == io.EOF && len(line) == 0 {
			return nil
		}
		if readErr != nil {
			return fmt.Errorf("partial failure ledger: %w", readErr)
		}
		var event failureNotice
		if err := decodeJSON(line, &event); err != nil {
			return fmt.Errorf("invalid failure ledger: %w", err)
		}
		if event.Kind != "failure_notice" {
			continue
		}
		if event.Run != pending.Run || event.Image == "" || event.Test == "" ||
			event.Evidence != filepath.Join(dir, "results.jsonl") || event.Time.IsZero() {
			return errors.New("invalid durable failure notice")
		}
		failure := notice.Failure{ID: event.Run + ":" + event.Test, Image: event.Image,
			Test: event.Test, Evidence: event.Evidence, CreatedAt: event.Time, Subscribers: subscribers,
			ChangedFiles: event.ChangedFiles}
		if err := noticeStore(root).Enqueue(failure); err != nil {
			return err
		}
	}
}

func replayNotices(root, subscriber string, output io.Writer, jsonl bool) error {
	return noticeStore(root).Replay(subscriber, func(n notice.Notice) error {
		if jsonl {
			return json.NewEncoder(output).Encode(struct {
				Event  string        `json:"event"`
				Notice notice.Notice `json:"notice"`
			}{"notice", n})
		}
		changed := "unknown"
		if n.ChangedFiles != nil {
			changed = strings.Join(n.ChangedFiles, ", ")
			if changed == "" {
				changed = "none"
			}
		}
		_, err := fmt.Fprintf(output, "notice: %s failed on image %s; evidence: %s; "+
			"changed files since last green: %s\n", n.Test, n.Image, n.Evidence, changed)
		return err
	})
}

func syncDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
