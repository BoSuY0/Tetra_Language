//go:build linux && amd64

package evidence

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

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
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	type connection struct {
		conn net.Conn
		err  error
	}
	accepted := make(chan connection, 1)
	go func() {
		conn, err := listener.Accept()
		accepted <- connection{conn, err}
	}()
	ready := make(chan error, 1)
	var conn net.Conn
	var hookErr error
	withheld, observedExit := 0, false
	armed := false
	hook := func(next traceWaitResult) bool {
		if conn == nil && hookErr == nil {
			select {
			case result := <-accepted:
				conn, hookErr = result.conn, result.err
				if hookErr == nil {
					_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
					_, hookErr = conn.Write([]byte{1})
					go func() {
						var marker [1]byte
						_, err := io.ReadFull(conn, marker[:])
						ready <- err
					}()
				}
			default:
			}
		}
		if !armed && conn != nil {
			select {
			case err := <-ready:
				hookErr, armed = err, err == nil
			default:
			}
		}
		if next.pid == withheld && (next.status.Exited() || next.status.Signaled()) {
			observedExit = true
		}
		if !armed || withheld != 0 || next.status.TrapCause() != syscall.PTRACE_EVENT_CLONE {
			return false
		}
		thread, err := cloneIsThread(next.pid)
		if err != nil || !thread {
			hookErr = err
			return false
		}
		id, err := syscall.PtraceGetEventMsg(next.pid)
		if err != nil || id == 0 {
			hookErr = fmt.Errorf("get clone identity: %v", err)
			return false
		}
		withheld = int(id)
		_, hookErr = conn.Write([]byte{2})
		return hookErr == nil
	}
	var output bytes.Buffer
	report, err := traceWithOptions([]string{binary, "-test.run=^TestTraceEarlyExitTarget$"},
		&output, &output, TraceOptions{Plain: true}, hook)
	if conn != nil {
		_ = conn.Close()
	}
	if hookErr != nil || withheld == 0 || !observedExit {
		t.Fatalf("did not force the early thread exit: id %d, observed %t, hook %v; trace %v; %s",
			withheld, observedExit, hookErr, err, output.String())
	}
	if err != nil || !report.Complete || report.ExitCode != 0 || len(report.Executions) != 1 {
		t.Fatalf("early thread trace = %+v, error %v, output %s", report, err, output.String())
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
	block := make(chan struct{})
	startThreads := func(count int) {
		var ready sync.WaitGroup
		ready.Add(count)
		for i := 0; i < count; i++ {
			go func() {
				runtime.LockOSThread()
				ready.Done()
				<-block
			}()
		}
		ready.Wait()
	}
	startThreads(24)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	begin := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		var marker [1]byte
		if _, err := io.ReadFull(conn, marker[:]); err != nil {
			os.Exit(2)
		}
		close(begin)
		if _, err := io.ReadFull(conn, marker[:]); err != nil {
			os.Exit(3)
		}
		_, _, _ = syscall.RawSyscall(syscall.SYS_EXIT_GROUP, 0, 0, 0)
	}()
	<-begin
	startThreads(24)
	if _, err := conn.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	startThreads(64)
	<-block
}
