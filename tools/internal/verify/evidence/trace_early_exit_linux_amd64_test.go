//go:build linux && amd64

package evidence

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/evidence/internal/tracefixture"
)

const earlyTraceExit = 2

func TestTraceEarlyExitOrdering(t *testing.T) {
	if os.Getenv("TETRA_TRACE_EARLY_PARENT") == "" {
		for _, kind := range []string{"thread", "process"} {
			t.Run(kind, func(t *testing.T) {
				binary, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, binary, "-test.run=^TestTraceEarlyExitOrdering$")
				cmd.Env = append(os.Environ(), "TETRA_TRACE_EARLY_PARENT="+kind)
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("dedicated tracer: %v: %s", err, output)
				}
			})
		}
		return
	}
	if os.Getenv("TETRA_TRACE_EARLY_PARENT") == "thread" {
		traceEarlyThreadExit(t)
	} else {
		traceEarlyProcessExit(t)
	}
}

// Hold one clone event, then make another thread call exit_group. This forces
// the newborn's exit to reach the tracer without its parent's clone event.
func traceEarlyThreadExit(t *testing.T) {
	path := fmt.Sprintf("@tetra-trace-early-%d", os.Getpid())
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	t.Setenv("TETRA_TRACE_EARLY_SOCKET", path)
	// No other Go work needs a processor in the tracee.
	t.Setenv("GOMAXPROCS", "1")
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	exit := make(chan struct{})
	control := make(chan error, 1)
	go func() {
		control <- controlEarlyThreadExit(ctx, listener, exit)
	}()
	var hookErr error
	fixtureClones := 0
	withheld, observedExit := 0, false
	hook := func(next traceWaitResult) bool {
		if next.pid == withheld && (next.status.Exited() || next.status.Signaled()) {
			observedExit = next.status.Signaled() || next.status.ExitStatus() == 0
		}
		if withheld != 0 || next.status.TrapCause() != syscall.PTRACE_EVENT_CLONE {
			return false
		}
		var regs syscall.PtraceRegs
		if err := syscall.PtraceGetRegs(next.pid, &regs); err != nil {
			hookErr = err
			return false
		}
		// Ignore Go runtime threads. Let the fixture's control reader start.
		if regs.Orig_rax != syscall.SYS_CLONE || regs.Rdi != tracefixture.CloneFlags {
			return false
		}
		fixtureClones++
		if fixtureClones != 2 {
			return false
		}
		id, err := syscall.PtraceGetEventMsg(next.pid)
		if err != nil || id == 0 {
			hookErr = fmt.Errorf("get clone identity: %v", err)
			return false
		}
		withheld = int(id)
		close(exit)
		return true
	}
	var output bytes.Buffer
	report, err := traceWithOptions([]string{binary, "-test.run=^TestTraceEarlyExitTarget$"},
		&output, &output, TraceOptions{Plain: true}, hook)
	cancel()
	_ = listener.Close()
	controlErr := <-control
	if hookErr != nil || controlErr != nil || withheld == 0 || !observedExit {
		t.Fatalf("early thread exit: id %d, observed %t, hook %v, handshake %v; trace %v; %s",
			withheld, observedExit, hookErr, controlErr, err, output.String())
	}
	if err != nil || !report.Complete || report.ExitCode != 0 || len(report.Executions) != 1 {
		t.Fatalf("early thread trace = %+v, error %v, output %s", report, err, output.String())
	}
}

func controlEarlyThreadExit(
	ctx context.Context, listener net.Listener, exit <-chan struct{},
) error {
	conn, err := listener.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	select {
	case <-exit:
		_, err := conn.Write([]byte{earlyTraceExit})
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// A process leader that exits before its fork event must remain unattributed.
func traceEarlyProcessExit(t *testing.T) {
	withheld, observedExit := 0, false
	var hookErr error
	hook := func(next traceWaitResult) bool {
		if next.pid == withheld && (next.status.Exited() || next.status.Signaled()) {
			observedExit = true
		}
		event := next.status.TrapCause()
		if withheld != 0 || (event != syscall.PTRACE_EVENT_FORK &&
			event != syscall.PTRACE_EVENT_VFORK) {
			return false
		}
		id, err := syscall.PtraceGetEventMsg(next.pid)
		if err != nil || id == 0 {
			hookErr = fmt.Errorf("get fork identity: %v", err)
			return false
		}
		withheld = int(id)
		hookErr = syscall.Kill(withheld, syscall.SIGKILL)
		return hookErr == nil
	}
	var output bytes.Buffer
	report, err := traceWithOptions([]string{"/bin/sh", "-c", "/bin/true & wait"},
		&output, &output, TraceOptions{Plain: true}, hook)
	if hookErr != nil || withheld == 0 || !observedExit {
		t.Fatalf("did not force the early process exit: id %d, observed %t, hook %v; trace %v",
			withheld, observedExit, hookErr, err)
	}
	if err == nil || report.Complete || !strings.Contains(err.Error(), "unattributed traced process") {
		t.Fatalf("unattributed process: report %+v, error %v", report, err)
	}
}

func TestEarlyThreadExitAttribution(t *testing.T) {
	tests := []struct {
		name    string
		pid     int
		tgid    int
		groups  map[int]int
		prior   bool
		readErr error
		wantOK  bool
	}{
		{name: "known group", pid: 102, tgid: 100, groups: map[int]int{100: 100}, wantOK: true},
		{name: "process leader", pid: 100, tgid: 100, groups: map[int]int{101: 100}},
		{name: "other group", pid: 102, tgid: 200, groups: map[int]int{100: 100}},
		{name: "no live group", pid: 102, tgid: 100},
		{name: "missing group", pid: 102, groups: map[int]int{100: 100}},
		{name: "failed read", pid: 102, groups: map[int]int{100: 100}, readErr: os.ErrNotExist},
		{name: "reused identity", pid: 102, tgid: 100, groups: map[int]int{100: 100}, prior: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			exits := make(map[int]bool)
			if tc.prior {
				exits[tc.pid] = true
			}
			err := earlyThreadExit(tc.pid, traceWaitResult{tgid: tc.tgid, groupErr: tc.readErr},
				tc.groups, exits)
			if (err == nil) != tc.wantOK {
				t.Fatalf("attribution error = %v, want success %t", err, tc.wantOK)
			}
			if err == nil && !exits[tc.pid] {
				t.Fatal("accepted exit was not recorded for reuse detection")
			}
		})
	}
}

func TestTraceEarlyExitTarget(t *testing.T) {
	path := os.Getenv("TETRA_TRACE_EARLY_SOCKET")
	if path == "" {
		return
	}
	control, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(control)
	timeout := syscall.Timeval{Sec: 30}
	if err := syscall.SetsockoptTimeval(control, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO,
		&timeout); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Connect(control, &syscall.SockaddrUnix{Name: path}); err != nil {
		t.Fatal(err)
	}
	t.Fatalf("creator returned from the withheld clone: %d",
		tracefixture.CloneAndWait(control, earlyTraceExit))
}
