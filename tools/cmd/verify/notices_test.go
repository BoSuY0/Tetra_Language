package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/ledger"
)

func TestFailureNoticeRecoversAfterOwnerDeath(t *testing.T) {
	for _, shared := range []bool{false, true} {
		name := "unshared"
		if shared {
			name = "shared"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			id := "20261108T123456-1234567890abcdef"
			dir, err := runDir(root, id)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			lock, err := os.OpenFile(filepath.Join(dir, "owner.lock"), os.O_CREATE|os.O_RDWR, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Close()
			if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
				t.Fatal(err)
			}
			if shared {
				s := admission.Sharing{Root: filepath.Join(root, ".cache/verify/sharing"),
					RunsDir: filepath.Join(root, ".cache/verify/runs")}
				_, err := s.Register(admission.ShareRequest{ID: id, Key: "key", Image: "image",
					Class: "interactive", Subscriber: "alice"})
				if err != nil {
					t.Fatal(err)
				}
				if err := s.OwnerStarted(id); err != nil {
					t.Fatal(err)
				}
				view, err := s.Register(admission.ShareRequest{ID: "join", Key: "key", Image: "image",
					Class: "interactive", Subscriber: "bob"})
				if err != nil || view.Run != id || view.StartOwner {
					t.Fatalf("join=%+v error=%v", view, err)
				}
			}
			log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			r := ledger.Receipt{Image: "image", Status: "failed",
				Results: []ledger.Result{{ID: "./p/TestOne", Status: "failed"}}}
			if err := prepareFailureNotices(spec{Root: root, ID: id, Subscriber: "alice"},
				r, shared, nil, log); err != nil {
				t.Fatal(err)
			}
			if err := log.Close(); err != nil {
				t.Fatal(err)
			}
			if err := recoverNotices(root, ""); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(root, ".cache/verify/notice-recovery", id+".json")
			if _, err := os.Stat(marker); err != nil {
				t.Fatalf("active owner lost recovery marker: %v", err)
			}
			if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
				t.Fatal(err)
			}
			if err := recoverNotices(root, ""); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("recovered marker remains: %v", err)
			}
			subscribers := []string{"alice"}
			if shared {
				subscribers = append(subscribers, "bob")
			}
			for _, subscriber := range subscribers {
				pending, err := noticeStore(root).Pending(subscriber)
				if err != nil || len(pending) != 1 || pending[0].Test != "./p/TestOne" ||
					pending[0].ChangedFiles != nil {
					t.Fatalf("pending=%+v error=%v", pending, err)
				}
				var output bytes.Buffer
				if err := replayNotices(root, subscriber, &output, false); err != nil ||
					!strings.Contains(output.String(), "changed files since last green: unknown") {
					t.Fatalf("replay=%s error=%v", output.String(), err)
				}
				left, err := noticeStore(root).Pending(subscriber)
				if err != nil || len(left) != 0 {
					t.Fatalf("delivered notice remains: %+v, %v", left, err)
				}
			}
		})
	}
}
