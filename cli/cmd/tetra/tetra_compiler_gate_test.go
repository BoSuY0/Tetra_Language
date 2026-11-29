//go:build linux && amd64 && tetra_compiler_gate && tetra_compiler_gate_control

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/internal/compilergate"
)

func TestCompilerGateCLIEntry(t *testing.T) {
	t.Setenv(compilergate.Environment, "")
	if err := os.Unsetenv(compilergate.Environment); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"check", input}, &stdout, &stderr); code == 0 ||
		!strings.Contains(stderr.String(), "compiler gate binding missing") {
		t.Fatalf("unbound tagged compiler check succeeded or hid gate failure: %d %s", code, &stderr)
	}
	b, err := compilergate.New(compilergate.Config{
		Limit: 1,
		Authorize: func(peer compilergate.Peer, hook string) (string, error) {
			if peer.PID != os.Getpid() || hook != "cli.check" {
				return "", errors.New("unexpected check participant")
			}
			return "cli-test", nil
		},
		Reconcile: func(ledger compilergate.Ledger) error {
			if len(ledger.Events) != 2 || ledger.HighWater != 1 || ledger.Active != 0 ||
				ledger.Events[0].Kind != "begin" || ledger.Events[1].Kind != "end" {
				return errors.New("check did not use exactly one lease")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = b.Close() })
	t.Setenv(compilergate.Environment, b.Binding())
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{"check", input}, &stdout, &stderr); code != 0 ||
		!strings.Contains(stdout.String(), "Checked:") {
		t.Fatalf("bound check did not succeed: %d stdout=%s stderr=%s", code, &stdout, &stderr)
	}
	if ledger, err := b.Close(); err != nil || !ledger.Reconciled {
		t.Fatalf("unreconciled CLI transaction: %+v, %v", ledger, err)
	}
}
