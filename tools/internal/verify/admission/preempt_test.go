//go:build linux

package admission

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func preemptionExecutor(t *testing.T) *Executor {
	t.Helper()
	e := isolatedState(t)
	if err := os.Mkdir(filepath.Join(e.cfg.StateDir, "requests"), 0o700); err != nil {
		t.Fatal(err)
	}
	return e
}

func waitPreempt(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(3 * time.Second):
		t.Fatal("real request did not preempt")
	}
}

func TestHasOtherRealRequestCountsOnlyOtherLiveOwners(t *testing.T) {
	e := preemptionExecutor(t)
	register := func(id string) *RequestLease {
		t.Helper()
		marker, err := e.RegisterRealRequest(id)
		if err != nil {
			t.Fatal(err)
		}
		return marker
	}
	check := func(want bool) {
		t.Helper()
		if got, err := e.HasOtherRealRequest("own"); err != nil || got != want {
			t.Fatalf("other real request: got %t, %v; want %t", got, err, want)
		}
	}
	own := register("own")
	defer own.Close()
	check(false)
	other := register("other")
	check(true)
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestRealRequestSignalDetectsQueuedTickets(t *testing.T) {
	e := preemptionExecutor(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	signal, err := e.RealRequestSignal(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.enqueue("cold"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-signal:
		t.Fatal("a pending cold ticket preempted optional work")
	case <-time.After(50 * time.Millisecond):
	}
	if _, err := e.enqueue("interactive"); err != nil {
		t.Fatal(err)
	}
	waitPreempt(t, signal)
}

func TestRealRequestSignalDetectsExistingAndNewRequests(t *testing.T) {
	t.Run("existing ticket", func(t *testing.T) {
		e := preemptionExecutor(t)
		if _, err := e.enqueue("merge"); err != nil {
			t.Fatal(err)
		}
		signal, err := e.RealRequestSignal(context.Background(), "")
		if err != nil {
			t.Fatal(err)
		}
		waitPreempt(t, signal)
	})
	t.Run("new owner", func(t *testing.T) {
		e := preemptionExecutor(t)
		own, err := e.RegisterRealRequest("owner")
		if err != nil {
			t.Fatal(err)
		}
		defer own.Close()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		signal, err := e.RealRequestSignal(ctx, "owner")
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-signal:
			t.Fatal("own request preempted optional work")
		default:
		}
		other, err := e.RegisterRealRequest("other")
		if err != nil {
			t.Fatal(err)
		}
		defer other.Close()
		waitPreempt(t, signal)
	})
}

func TestRealRequestSignalDetectsLegacyEnqueue(t *testing.T) {
	e := preemptionExecutor(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	signal, err := e.RealRequestSignal(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(e.cfg.LegacyDir, "heavy.events.jsonl"),
		os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fmt.Fprintf(f, "{\"id\":\"%d.1\",\"event\":\"enqueue\"}\n", os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	waitPreempt(t, signal)
}

func TestRealRequestSignalCrossProcess(t *testing.T) {
	if root := os.Getenv("TETRA_PREEMPT_TEST_STATE"); root != "" {
		e := &Executor{cfg: Config{StateDir: root, LegacyDir: filepath.Join(root, "locks")}}
		if _, err := e.enqueue("interactive"); err != nil {
			t.Fatal(err)
		}
		return
	}
	e := preemptionExecutor(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	signal, err := e.RealRequestSignal(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRealRequestSignalCrossProcess$")
	cmd.Env = append(os.Environ(), "TETRA_PREEMPT_TEST_STATE="+e.cfg.StateDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("enqueue in another process: %v: %s", err, out)
	}
	waitPreempt(t, signal)
}

func TestRealRequestSignalFailsClosedOnRemovedTicket(t *testing.T) {
	e := preemptionExecutor(t)
	name := "00000000000000000001-0123456789abcdef0123456789abcdef.ticket"
	var event [16 + 64]byte
	binary.NativeEndian.PutUint32(event[0:4], 2)
	binary.NativeEndian.PutUint32(event[4:8], syscall.IN_MOVED_TO)
	binary.NativeEndian.PutUint32(event[12:16], 64)
	copy(event[16:], name)
	if !e.signalEvent(event[:], 1, 2, 3, 4, "") {
		t.Fatal("a vanished ticket must conservatively preempt")
	}
}
