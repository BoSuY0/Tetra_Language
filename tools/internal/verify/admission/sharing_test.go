//go:build linux

package admission

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"
)

func TestSharingJoinsOnlyActiveIdenticalRun(t *testing.T) {
	s := Sharing{Root: filepath.Join(t.TempDir(), "sharing")}
	first, err := s.Register(ShareRequest{ID: "one", Key: "key", Image: "image", Class: "interactive",
		Subscriber: "alice"})
	if err != nil || !first.StartOwner {
		t.Fatalf("first = %+v, %v", first, err)
	}
	holdOwner(t, s, "one")
	if err := s.OwnerStarted("one"); err != nil {
		t.Fatal(err)
	}
	join, err := s.Register(ShareRequest{ID: "two", Key: "key", Image: "image", Class: "interactive",
		Subscriber: "bob"})
	if err != nil || join.StartOwner || join.Run != "one" || join.Status != "running" {
		t.Fatalf("join = %+v, %v", join, err)
	}
	if subscribers, err := s.Subscribers("one"); err != nil ||
		!reflect.DeepEqual(subscribers, []string{"alice", "bob"}) {
		t.Fatalf("subscribers = %v, %v", subscribers, err)
	}
	if err := s.Complete("one", "passed"); err != nil {
		t.Fatal(err)
	}
	result, err := s.Observe("two")
	if err != nil || result.Status != "passed" || result.ExitCode != 0 || result.Image != "image" {
		t.Fatalf("result = %+v, %v", result, err)
	}
	next, err := s.Register(ShareRequest{ID: "three", Key: "key", Image: "image",
		Class: "interactive", Subscriber: "alice"})
	if err != nil || !next.StartOwner || next.Run != "three" {
		t.Fatalf("finished result was reused: %+v, %v", next, err)
	}
}

func TestSharingMergeSupersessionAndFollow(t *testing.T) {
	s := Sharing{Root: filepath.Join(t.TempDir(), "sharing")}
	register := func(id, key, image, subscriber string, follow bool) ShareView {
		t.Helper()
		v, err := s.Register(ShareRequest{ID: id, Key: key, Image: image, Class: "merge",
			Subscriber: subscriber, FollowLatest: follow})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	register("active", "a", "image-a", "alice", false)
	holdOwner(t, s, "active")
	if err := s.OwnerStarted("active"); err != nil {
		t.Fatal(err)
	}
	if v := register("old", "b", "image-b", "bob", false); v.Status != "pending" || !v.StartOwner {
		t.Fatalf("old = %+v", v)
	}
	holdOwner(t, s, "old")
	if err := s.OwnerStarted("old"); err != nil {
		t.Fatal(err)
	}
	register("follow", "b", "image-b", "carol", true)
	if v := register("new", "c", "image-c", "dave", false); v.Status != "pending" {
		t.Fatalf("new = %+v", v)
	}
	old, err := s.Observe("old")
	if err != nil || old.Status != "superseded" || old.ExitCode != 2 {
		t.Fatalf("old = %+v, %v", old, err)
	}
	follow, err := s.Observe("follow")
	if err != nil || follow.Run != "new" || follow.Image != "image-c" || follow.Status != "pending" {
		t.Fatalf("follow = %+v, %v", follow, err)
	}
	if subscribers, err := s.Subscribers("new"); err != nil ||
		!reflect.DeepEqual(subscribers, []string{"carol", "dave"}) {
		t.Fatalf("subscribers = %v, %v", subscribers, err)
	}
	holdOwner(t, s, "new")
	if err := s.OwnerStarted("new"); err != nil {
		t.Fatal(err)
	}
	if err := s.Complete("active", "passed"); err != nil {
		t.Fatal(err)
	}
	if err := s.Complete("new", "passed"); err != nil {
		t.Fatal(err)
	}
	follow, err = s.Observe("follow")
	if err != nil || follow.Status != "passed" || follow.Image != "image-c" {
		t.Fatalf("followed result = %+v, %v", follow, err)
	}
}

func TestSharingMatchesAlternateSlotKey(t *testing.T) {
	s := Sharing{Root: filepath.Join(t.TempDir(), "sharing")}
	owner, err := s.Register(ShareRequest{ID: "one", Key: "slot-one", Image: "image",
		Class: "interactive", Subscriber: "one"})
	if err != nil || !owner.StartOwner {
		t.Fatalf("owner = %+v, error=%v", owner, err)
	}
	holdOwner(t, s, "one")
	if err := s.OwnerStarted("one"); err != nil {
		t.Fatal(err)
	}
	joined, err := s.RegisterMatching(ShareRequest{ID: "two", Key: "slot-two", Image: "image",
		Class: "interactive", Subscriber: "two"}, []string{"slot-one"})
	if err != nil || joined.StartOwner || joined.Run != "one" {
		t.Fatalf("joined = %+v, error=%v", joined, err)
	}
	if _, err := s.RegisterMatching(ShareRequest{ID: "three", Key: "slot-three", Image: "other",
		Class: "interactive", Subscriber: "three"}, []string{"slot-one"}); err == nil {
		t.Fatal("alternate key accepted a different image")
	}
}

func TestSharingReleaseNeverCoalesces(t *testing.T) {
	s := Sharing{Root: filepath.Join(t.TempDir(), "sharing")}
	for _, id := range []string{"one", "two"} {
		v, err := s.Register(ShareRequest{ID: id, Key: "same", Image: "same", Class: "merge",
			Release: true, Subscriber: id})
		if err != nil || !v.StartOwner || v.Run != id || v.Status != "starting" {
			t.Fatalf("release = %+v, %v", v, err)
		}
	}
}

func TestSharingPartialStateIsIncomplete(t *testing.T) {
	for _, raw := range []string{"", `{"schema":`} {
		t.Run(raw, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "sharing.json")
			if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			s := Sharing{Root: root}
			_, err := s.Register(ShareRequest{ID: "one", Key: "key", Image: "image",
				Class: "interactive", Subscriber: "alice"})
			if err == nil {
				t.Fatal("partial state was accepted")
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != raw {
				t.Fatalf("partial state changed: %q, %v", got, err)
			}
		})
	}
}

func TestSharingOwnerDeathIsIncomplete(t *testing.T) {
	if root := os.Getenv("TETRA_SHARE_CHILD_ROOT"); root != "" {
		s := Sharing{Root: root}
		_, err := s.Register(ShareRequest{ID: "one", Key: "key", Image: "image",
			Class: "interactive", Subscriber: "alice"})
		if err != nil {
			os.Exit(3)
		}
		holdOwner(t, s, "one")
		if s.OwnerStarted("one") != nil {
			os.Exit(3)
		}
		_, _ = os.Stdout.WriteString("ready\n")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(4)
	}
	s := Sharing{Root: filepath.Join(t.TempDir(), "sharing")}
	child := exec.Command(os.Args[0], "-test.run=^TestSharingOwnerDeathIsIncomplete$")
	child.Env = append(os.Environ(), "TETRA_SHARE_CHILD_ROOT="+s.Root)
	input, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer child.Process.Kill()
	defer input.Close()
	line, err := bufio.NewReader(output).ReadString('\n')
	if err != nil || line != "ready\n" {
		t.Fatalf("owner ready = %q, %v", line, err)
	}
	previous, err := s.Observe("one")
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := s.WaitChange(ctx, "one", previous)
	if err != nil || got.Status != "incomplete" || got.ExitCode != 2 {
		t.Fatalf("dead owner = %+v, %v", got, err)
	}
}

func TestSharingUnlockedOwnerIsIncomplete(t *testing.T) {
	s := Sharing{Root: filepath.Join(t.TempDir(), "sharing")}
	_, err := s.Register(ShareRequest{ID: "one", Key: "key", Image: "image",
		Class: "interactive", Subscriber: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	f := holdOwner(t, s, "one")
	if err := s.OwnerStarted("one"); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	got, err := s.Observe("one")
	if err != nil || got.Status != "incomplete" || got.ExitCode != 2 {
		t.Fatalf("unlocked owner = %+v, %v", got, err)
	}
}

func holdOwner(t *testing.T, s Sharing, id string) *os.File {
	t.Helper()
	dir := s.RunsDir
	if dir == "" {
		dir = filepath.Join(filepath.Dir(s.Root), "runs")
	}
	dir = filepath.Join(dir, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "owner.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}
