//go:build linux && amd64

package evidence

import (
	"bytes"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestTraceNamedRefusals(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		number uint64
		reason string
	}{
		{425, "io_uring was used"},
		{304, "open_by_handle_at was used"},
		{303, "name_to_handle_at was used"},
		{syscall.SYS_PTRACE, "ptrace was used by the test"},
		{sysSeccomp, "seccomp was used by the test"},
		{syscall.SYS_UNSHARE, "namespace change was attempted"},
		{syscall.SYS_SETUID, "credential change was attempted"},
		{syscall.SYS_STATFS, "unsupported path syscall statfs"},
		{179, "unsupported path syscall quotactl"},
		{321, "unsupported path syscall bpf"},
		{468, "unobservable syscall unknown (468) was used"},
	} {
		t.Run(strconv.FormatUint(tc.number, 10), func(t *testing.T) {
			cmd := exec.Command(binary, "-test.run=^TestTraceNamedRefusalCase$")
			cmd.Env = append(os.Environ(), "TETRA_REFUSAL_NUMBER="+strconv.FormatUint(tc.number, 10),
				"TETRA_REFUSAL_REASON="+tc.reason)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("dedicated tracer: %v: %s", err, output)
			}
		})
	}
}

func TestTraceNamedRefusalCase(t *testing.T) {
	if os.Getenv("TETRA_REFUSAL_NUMBER") == "" {
		return
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	report, err := Trace([]string{binary, "-test.run=^TestTraceRefusalTarget$"}, &output, &output)
	reasons := strings.Join(report.InputReasons, "\n")
	if err != nil {
		reasons += "\n" + err.Error()
	}
	if expected := os.Getenv("TETRA_REFUSAL_REASON"); report.InputsComplete ||
		!strings.Contains(reasons, expected) {
		t.Fatalf("missing refusal %q: %+v, %v, %s", expected, report, err, output.String())
	}
}

func TestTraceRefusalTarget(t *testing.T) {
	value := os.Getenv("TETRA_REFUSAL_NUMBER")
	if value == "" {
		return
	}
	number, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	invalid := ^uintptr(0)
	_, _, _ = syscall.RawSyscall6(uintptr(number),
		invalid, invalid, invalid, invalid, invalid, invalid)
}
