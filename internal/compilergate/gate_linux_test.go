//go:build amd64 && tetra_compiler_gate && tetra_compiler_gate_control

package compilergate

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCompilerGateNoBinding(t *testing.T) {
	t.Setenv(Environment, "")
	if err := os.Unsetenv(Environment); err != nil {
		t.Fatal(err)
	}
	if _, err := Enter(t.Context(), "control"); err == nil {
		t.Fatal("tagged client accepted a scrubbed environment")
	}
	t.Setenv(Environment, "invalid")
	if _, err := Enter(t.Context(), "control"); err == nil {
		t.Fatal("tagged client accepted an invalid binding")
	}
}

func TestCompilerGateMixedOccupancy(t *testing.T) {
	requested := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b := newControlBroker(t, 4, func(peer Peer, hook string) (string, error) {
		if hook == "queued" {
			requested <- struct{}{}
		}
		return authorizeControl(peer, hook)
	}, func(ledger Ledger) error {
		if ledger.HighWater != 4 || len(ledger.Events) != 12 {
			return errors.New("wrong mixed occupancy coverage")
		}
		return nil
	})
	type admission struct {
		lease *Lease
		err   error
	}
	results := make(chan admission, 3)
	for i := 0; i < 3; i++ {
		go func() {
			l, err := Enter(t.Context(), "in-process")
			results <- admission{l, err}
		}()
	}
	var local []*Lease
	for i := 0; i < 3; i++ {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		local = append(local, got.lease)
	}
	child, release := startControlChild(t, b)
	queued := make(chan error, 1)
	go func() {
		l, err := Enter(ctx, "queued")
		if l != nil {
			l.Finish(&err)
		}
		queued <- err
	}()
	select {
	case <-requested:
	case <-time.After(3 * time.Second):
		t.Fatal("queued transaction never reached broker")
	}
	cancel()
	if err := <-queued; !errors.Is(err, context.Canceled) {
		t.Fatalf("fifth request with four live transactions = %v", err)
	}
	var err error
	local[0].Finish(&err)
	if err != nil {
		t.Fatal(err)
	}
	l, err := Enter(t.Context(), "replacement")
	if err != nil {
		t.Fatal(err)
	}
	l.Finish(&err)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range local[1:] {
		l.Finish(&err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := release.Close(); err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err != nil {
		t.Fatal(err)
	}
	last, err := Enter(t.Context(), "last")
	if err != nil {
		t.Fatal(err)
	}
	last.Finish(&err)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := b.Close()
	if err != nil || !ledger.Reconciled || ledger.Active != 0 {
		t.Fatalf("close: %v, ledger: %+v", err, ledger)
	}
	active := make(map[int]Event)
	sawChild := false
	for i, ev := range ledger.Events {
		if ev.Sequence != i+1 || ev.Active > 4 || ev.Active < 0 {
			t.Fatalf("unserialized occupancy: %+v", ev)
		}
		switch ev.Kind {
		case "begin":
			active[ev.Lease] = ev
			sawChild = sawChild || ev.PID == child.Process.Pid && ev.Hook == "subprocess"
		case "end":
			begin, found := active[ev.Lease]
			if !found || begin.Hook != ev.Hook || begin.PID != ev.PID ||
				begin.Participant != ev.Participant {
				t.Fatalf("completion did not match begin: %+v", ev)
			}
			delete(active, ev.Lease)
		default:
			t.Fatalf("unexpected event: %+v", ev)
		}
		if ev.Active != len(active) {
			t.Fatalf("wrong occupancy: %+v with %d live", ev, len(active))
		}
	}
	if !sawChild || len(active) != 0 {
		t.Fatalf("child seen: %t; remaining: %+v", sawChild, active)
	}
}

func TestCompilerGateDisconnectedLivePeerDoesNotRelease(t *testing.T) {
	b := newControlBroker(t, 1, authorizeControl, reconcileControl)
	_, run, _ := strings.Cut(b.binding, ":")
	run, _, _ = strings.Cut(run, ":")
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: address(run), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	err = send(c, message{Kind: "begin", Token: b.token, Hook: "tested-disconnect"})
	var grant message
	if err != nil || decoder(c).Decode(&grant) != nil || grant.Kind != "granted" {
		t.Fatalf("not granted: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	ledger, err := b.Close()
	if err == nil || ledger.Active != 1 || len(ledger.Events) != 1 || ledger.Reconciled {
		t.Fatalf("lost live peer counted as released: %v, %+v", err, ledger)
	}
}

func TestCompilerGateConfirmedDeath(t *testing.T) {
	b := newControlBroker(t, 1, authorizeControl, reconcileControl)
	child, _ := startControlChild(t, b)
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err == nil {
		t.Fatal("killed control exited successfully")
	}
	ledger, err := b.Close()
	if err == nil || ledger.Active != 0 || len(ledger.Events) != 2 || ledger.Reconciled {
		t.Fatalf("death not recorded as an unqualified abort: %v, %+v", err, ledger)
	}
	if ev := ledger.Events[1]; ev.Kind != "abort" || ev.Reason != "peer-exited" ||
		ev.PID != child.Process.Pid {
		t.Fatalf("wrong death receipt: %+v", ev)
	}
}

func TestCompilerGateRejectsUnknownAndUnreconciled(t *testing.T) {
	t.Run("unknown", func(t *testing.T) {
		b := newControlBroker(t, 1, func(Peer, string) (string, error) {
			return "", errors.New("unlisted peer")
		}, reconcileControl)
		if _, err := Enter(t.Context(), "unknown"); err == nil {
			t.Fatal("unknown peer admitted")
		}
		ledger, err := b.Close()
		if err == nil || !strings.Contains(ledger.Fault, "not authorized") || len(ledger.Events) != 0 {
			t.Fatalf("unknown peer not exposed at close: %v, %+v", err, ledger)
		}
	})
	t.Run("missing", func(t *testing.T) {
		b := newControlBroker(t, 1, authorizeControl, func(Ledger) error {
			return errors.New("missing attested participant")
		})
		l, err := Enter(t.Context(), "known")
		if err != nil {
			t.Fatal(err)
		}
		l.Finish(&err)
		if err != nil {
			t.Fatal(err)
		}
		ledger, err := b.Close()
		if err == nil || ledger.Reconciled || ledger.Active != 0 ||
			!strings.Contains(ledger.Fault, "not reconciled") {
			t.Fatalf("incomplete inventory accepted: %v, %+v", err, ledger)
		}
	})
}

func authorizeControl(peer Peer, hook string) (string, error) {
	own, err := os.Stat("/proc/self/exe")
	if err != nil {
		return "", err
	}
	other, err := os.Stat("/proc/" + strconv.Itoa(peer.PID) + "/exe")
	if err != nil || !os.SameFile(own, other) {
		return "", fmt.Errorf("not the test executable for hook %s", hook)
	}
	return "control-test-binary", nil
}

func reconcileControl(Ledger) error { return nil }

func newControlBroker(t *testing.T, limit int,
	authorize func(Peer, string) (string, error), reconcile func(Ledger) error,
) *Broker {
	t.Helper()
	b, err := New(Config{Limit: limit, Authorize: authorize, Reconcile: reconcile})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = b.Close() })
	t.Setenv(Environment, b.Binding())
	return b
}

func startControlChild(t *testing.T, b *Broker) (*exec.Cmd, io.WriteCloser) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCompilerGateChild$")
	cmd.Env = []string{Environment + "=" + b.Binding(), "TETRA_GATE_CONTROL_CHILD=1"}
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("child did not acquire a separate permit: %q: %v", line, err)
	}
	return cmd, in
}

func TestCompilerGateChild(t *testing.T) {
	if os.Getenv("TETRA_GATE_CONTROL_CHILD") != "1" {
		return
	}
	l, err := Enter(t.Context(), "subprocess")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("ready")
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		t.Fatal(err)
	}
	l.Finish(&err)
	if err != nil {
		t.Fatal(err)
	}
}
