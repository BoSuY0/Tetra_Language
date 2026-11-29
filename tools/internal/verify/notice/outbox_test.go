package notice

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestNotifierDeathDuringFanoutReplaysEverySubscriber(t *testing.T) {
	if root := os.Getenv("TETRA_OUTBOX_CRASH_DIR"); root != "" {
		_ = (Store{Root: root}).flush(func() {
			p, _ := os.FindProcess(os.Getpid())
			_ = p.Kill()
			select {}
		})
		os.Exit(4)
	}
	s := Store{Root: filepath.Join(t.TempDir(), "notices")}
	failure := Failure{ID: "failed-run/test", Image: "image-42", Test: "TestOne",
		Evidence: "runs/42/results.jsonl", ChangedFiles: []string{"compiler/a.go"},
		Subscribers: []string{"bob", "alice"}, CreatedAt: time.Unix(123, 0).UTC()}
	if err := s.Enqueue(failure); err != nil {
		t.Fatal(err)
	}
	child := exec.Command(os.Args[0],
		"-test.run=^TestNotifierDeathDuringFanoutReplaysEverySubscriber$")
	child.Env = append(os.Environ(), "TETRA_OUTBOX_CRASH_DIR="+s.Root)
	if err := child.Run(); err == nil {
		t.Fatal("notifier unexpectedly survived")
	}
	for _, subscriber := range []string{"alice", "bob"} {
		var got []Notice
		if err := s.Replay(subscriber, func(n Notice) error {
			got = append(got, n)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Image != failure.Image || got[0].Test != failure.Test ||
			got[0].Evidence != failure.Evidence ||
			!reflect.DeepEqual(got[0].ChangedFiles, failure.ChangedFiles) {
			t.Fatalf("notice for %s = %+v", subscriber, got)
		}
	}
}

func TestOutboxPartialIntentIsIncomplete(t *testing.T) {
	s := Store{Root: filepath.Join(t.TempDir(), "notices")}
	f := Failure{ID: "failure", Image: "image", Test: "TestOne", Evidence: "evidence",
		Subscribers: []string{"alice"}, CreatedAt: time.Unix(123, 0).UTC()}
	if err := s.Enqueue(f); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Root, ".outbox", name(f.ID)+".json")
	if err := os.WriteFile(path, []byte(`{"id":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Replay("alice", func(Notice) error { return nil }); err == nil {
		t.Fatal("partial intent was accepted")
	}
}
