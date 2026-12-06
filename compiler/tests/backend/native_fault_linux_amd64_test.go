//go:build linux && amd64

package compiler_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/internal/evidencestop"
)

func TestNativeFaultSignalsUnwindTetraFrames(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "signal_target.tetra")
	err := os.WriteFile(source, []byte(`
func wait_for_signal() -> i32
uses io:
    print("ready\n")
    var counter = 0
    while counter >= 0:
        counter = counter + 1
    return counter

func main() -> i32
uses io:
    return wait_for_signal() + 1
`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "signal-target")
	if _, err := compiler.BuildFileWithStatsOpt(source, program, "linux-x64", compiler.BuildOptions{
		DebugInfo: true, Jobs: 1,
	}); err != nil {
		t.Fatal(err)
	}
	for _, sig := range []struct {
		id   syscall.Signal
		name string
	}{
		{syscall.SIGINT, "SIGINT"}, {syscall.SIGTERM, "SIGTERM"},
		{syscall.SIGABRT, "SIGABRT"}, {syscall.SIGBUS, "SIGBUS"}, {syscall.SIGSEGV, "SIGSEGV"},
	} {
		t.Run(sig.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, program)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			line, readErr := bufio.NewReader(stdout).ReadString('\n')
			signalErr := cmd.Process.Signal(sig.id)
			var exit *exec.ExitError
			if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != 128+int(sig.id) {
				t.Fatalf("signal: %v, readiness: %q (%v), exit: %v, stderr: %q",
					signalErr, line, readErr, err, &stderr)
			}
			trace := stderr.String()
			if signalErr != nil || line != "ready\n" || readErr != nil ||
				!strings.Contains(trace, "("+sig.name+")\n") ||
				!strings.Contains(trace, "wait_for_signal +0x") || !strings.Contains(trace, "at main +0x") {
				t.Fatalf("missing signal or caller symbols: %q", trace)
			}
		})
	}
}

func TestNativeFaultTrapsExplainFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		body   string
		text   string
		status int
	}{
		{"bounds", `func fail(index: i32) -> i32:
    let values: [3]i32 = [1, 2, 3]
    return values[index]
func main() -> i32:
    return fail(4) + 1
`, "tetra: bounds trap\n", 1},
		{"panic", `func fail() -> i32
uses io:
    core.panic("fixture stopped")
    return 0
func main() -> i32
uses io:
    return fail() + 1
`, "tetra: panic: fixture stopped\n", 101},
		{"allocation", `func fail(size: i32) -> i32
uses alloc, mem:
    let bytes: []u8 = core.make_u8(size)
    let first = bytes[0] as i32
    drop(bytes)
    return first
func main() -> i32
uses alloc, mem:
    return fail(536870912) + 1
`, "tetra: out of memory\n", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			source, program := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
			if err := os.WriteFile(source, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			opt := compiler.BuildOptions{Jobs: 1}
			if tc.name == "allocation" {
				opt.MemoryRuntimePolicy = compiler.MemoryRuntimeV2
			}
			if _, err := compiler.BuildFileWithStatsOpt(source, program, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, program)
			if tc.name == "allocation" {
				limit, err := exec.LookPath("prlimit")
				if err != nil {
					t.Skip("prlimit is needed to give this process a private address-space limit")
				}
				command = exec.CommandContext(ctx, limit, "--as=268435456:268435456", "--", program)
			}
			var trace bytes.Buffer
			command.Stderr = &trace
			var exit *exec.ExitError
			if err := evidencestop.Run(command); !errors.As(err, &exit) || exit.ExitCode() != tc.status {
				t.Fatalf("exit = %v, trace = %q", err, &trace)
			}
			if !strings.HasPrefix(trace.String(), tc.text) ||
				!strings.Contains(trace.String(), "at fail +0x") ||
				!strings.Contains(trace.String(), "at main +0x") {
				t.Fatalf("missing failure or caller symbols: %q", &trace)
			}
		})
	}
}
