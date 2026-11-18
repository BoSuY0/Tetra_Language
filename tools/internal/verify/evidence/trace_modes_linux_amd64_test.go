//go:build linux && amd64

package evidence

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestTraceFilteredAndPlain(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_TRACE_MODES_PARENT") == "" {
		cmd := exec.Command(binary, "-test.run=^TestTraceFilteredAndPlain$", "-test.v")
		cmd.Env = append(os.Environ(), "TETRA_TRACE_MODES_PARENT=1")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		t.Logf("%s", output)
		return
	}
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		plain bool
	}{
		{"filtered", false},
		{"plain", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			report, err := TraceWithOptions([]string{"/bin/cat", path}, &output, &output,
				TraceOptions{Plain: tc.plain})
			if err != nil || !report.Complete || report.ExitCode != 0 || output.String() != "content" {
				t.Fatalf("trace: %+v; %v; %q", report, err, output.String())
			}
			if tc.plain && report.Mode != "ptrace-syscall" {
				t.Fatalf("plain mode = %q", report.Mode)
			}
			if !tc.plain && report.Mode != "seccomp" && report.Mode != "ptrace-syscall" {
				t.Fatalf("automatic mode = %q", report.Mode)
			}
			found := false
			for _, item := range report.Paths {
				found = found || (item.Operation == "open" && item.Path == path && item.Errno == 0)
			}
			if !found {
				t.Fatal("input open was not observed")
			}
			t.Logf("mode: %s", report.Mode)
		})
	}
}

func TestTraceNoNewPrivsIsLimitedToRecording(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_TRACE_PRIVS_PARENT") == "" {
		cmd := exec.Command(binary, "-test.run=^TestTraceNoNewPrivsIsLimitedToRecording$")
		cmd.Env = append(os.Environ(), "TETRA_TRACE_PRIVS_PARENT=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	parent, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, 39, 0, 0, 0, 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	t.Setenv("TETRA_TRACE_PRIVS_TARGET", "1")
	for _, plain := range []bool{true, false} {
		var output bytes.Buffer
		report, err := TraceWithOptions([]string{binary, "-test.run=^TestTracePrivsTarget$"},
			&output, &output, TraceOptions{Plain: plain})
		if err != nil || !report.Complete || report.ExitCode != 0 {
			t.Fatalf("trace: %+v, %v, %s", report, err, output.String())
		}
		want := parent
		if report.Mode == "seccomp" {
			want = 1
		}
		matched := strings.Contains(output.String(), fmt.Sprintf("NoNewPrivs=%d\n", want))
		if !plain && report.Mode == "ptrace-syscall" {
			matched = matched || strings.Contains(output.String(), "NoNewPrivs=1\n")
		}
		if !matched {
			t.Fatalf("mode %s, want NoNewPrivs=%d: %s", report.Mode, want, output.String())
		}
	}
	after, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, 39, 0, 0, 0, 0, 0)
	if errno != 0 || after != parent {
		t.Fatalf("tracer NoNewPrivs changed: before %d, after %d, error %v", parent, after, errno)
	}
}

func TestTracePrivsTarget(t *testing.T) {
	if os.Getenv("TETRA_TRACE_PRIVS_TARGET") == "" {
		return
	}
	value, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, 39, 0, 0, 0, 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	fmt.Printf("NoNewPrivs=%d\n", value)
}
