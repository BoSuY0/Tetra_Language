package notice

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func sample(id, subscriber string) Notice {
	return Notice{
		ID: id, Subscriber: subscriber, Image: "image-a", Test: "TestOne",
		Evidence: "runs/a/results.jsonl", ChangedFiles: []string{"compiler/a.go"},
		CreatedAt: time.Unix(123, 0).UTC(),
	}
}

func TestNoticePerSubscriberAndIdempotence(t *testing.T) {
	s := Store{Root: filepath.Join(t.TempDir(), "notices")}
	a, b := sample("failure", "../alice"), sample("failure", "bob")
	for _, n := range []Notice{a, a, b} {
		if err := s.Publish(n); err != nil {
			t.Fatal(err)
		}
	}
	changed := a
	changed.Image = "image-b"
	if err := s.Publish(changed); err == nil {
		t.Fatal("a different notice replaced an existing ID")
	}
	for _, n := range []Notice{a, b} {
		got, err := s.Pending(n.Subscriber)
		if err != nil || len(got) != 1 {
			t.Fatalf("Pending(%q) = %v, %v", n.Subscriber, got, err)
		}
		n.Schema = schema
		if !reflect.DeepEqual(got[0], n) {
			t.Fatalf("got %#v, want %#v", got[0], n)
		}
	}
	if err := s.Acknowledge(a.Subscriber, a.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Pending(b.Subscriber); err != nil || len(got) != 1 {
		t.Fatalf("other subscriber lost notice: %v, %v", got, err)
	}
}

func TestReplayOnlyAcknowledgesSuccessfulDelivery(t *testing.T) {
	s := Store{Root: filepath.Join(t.TempDir(), "notices")}
	for _, id := range []string{"b", "a"} {
		if err := s.Publish(sample(id, "reader")); err != nil {
			t.Fatal(err)
		}
	}
	wantErr := errors.New("delivery failed")
	var delivered []string
	err := s.Replay("reader", func(n Notice) error {
		delivered = append(delivered, n.ID)
		if n.ID == "b" {
			return wantErr
		}
		return nil
	})
	if !errors.Is(err, wantErr) || !reflect.DeepEqual(delivered, []string{"a", "b"}) {
		t.Fatalf("delivery = %v, %v", delivered, err)
	}
	got, err := s.Pending("reader")
	if err != nil || len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("pending = %v, %v", got, err)
	}
	if err := s.Replay("reader", func(Notice) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Pending("reader"); err != nil || len(got) != 0 {
		t.Fatalf("pending = %v, %v", got, err)
	}
}

func TestNotifierDeathReplays(t *testing.T) {
	if root := os.Getenv("TETRA_NOTICE_CRASH_DIR"); root != "" {
		_ = (Store{Root: root}).Replay("reader", func(Notice) error {
			p, _ := os.FindProcess(os.Getpid())
			_ = p.Kill()
			select {}
		})
		os.Exit(4)
	}
	s := Store{Root: filepath.Join(t.TempDir(), "notices")}
	if err := s.Publish(sample("failure", "reader")); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(os.Args[0], "-test.run=^TestNotifierDeathReplays$")
	command.Env = append(os.Environ(), "TETRA_NOTICE_CRASH_DIR="+s.Root)
	if err := command.Run(); err == nil {
		t.Fatal("notifier unexpectedly survived")
	}
	var got []string
	if err := s.Replay("reader", func(n Notice) error {
		got = append(got, n.ID)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"failure"}) {
		t.Fatalf("replay = %v", got)
	}
}

func TestPartialNoticeIsNotSilentlyDiscarded(t *testing.T) {
	s := Store{Root: filepath.Join(t.TempDir(), "notices")}
	dir := s.subscriberDir("reader")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, name("broken")+".json")
	if err := os.WriteFile(broken, []byte(`{"id":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pending("reader"); err == nil {
		t.Fatal("partial notice was accepted")
	}
}
