//go:build linux && amd64 && tetra_compiler_gate && tetra_compiler_gate_control

package compiler

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"tetra_language/internal/compilergate"
)

func TestCompilerGateNestedTransactions(t *testing.T) {
	hooks := []string{
		"compiler.incremental",
		"compiler.web-dev.start",
		"compiler.web-dev.rebuild",
		"compiler.web-dev.rebuild",
	}
	seen := 0
	var mu sync.Mutex
	b, err := compilergate.New(compilergate.Config{
		Limit: 1,
		Authorize: func(peer compilergate.Peer, hook string) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			if peer.PID != os.Getpid() || seen >= len(hooks) || hooks[seen] != hook {
				return "", errors.New("unexpected or nested admission")
			}
			seen++
			return "compiler-test", nil
		},
		Reconcile: func(ledger compilergate.Ledger) error {
			if ledger.HighWater != 1 || ledger.Active != 0 || len(ledger.Events) != 2*len(hooks) {
				return errors.New("wrong nesting")
			}
			for i, want := range hooks {
				begin, end := ledger.Events[2*i], ledger.Events[2*i+1]
				if begin.Hook != want || end.Hook != want || begin.Lease != end.Lease ||
					begin.Kind != "begin" || end.Kind != "end" {
					return errors.New("wrong nested transaction receipts")
				}
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = b.Close() })
	t.Setenv(compilergate.Environment, b.Binding())
	root := t.TempDir()
	out := filepath.Join(root, "app.wasm")
	s := NewIncrementalBuildSession()
	missing := filepath.Join(root, "missing.tetra")
	_, err = s.BuildFileWithStatsOpt(missing, out, "linux-x86", BuildOptions{Jobs: 1})
	if err == nil || !strings.Contains(err.Error(), "missing.tetra") {
		t.Fatalf("incremental fallback did not reach the facade: %v", err)
	}
	input := filepath.Join(root, "app", "main.tetra")
	if err := os.Mkdir(filepath.Dir(input), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(expr string) {
		t.Helper()
		src := "module app.main\nfunc main() -> Int:\n    return " + expr + "\n"
		if err := os.WriteFile(input, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("220")
	web, _, err := NewSurfaceWebDevBuildSession(input, out, BuildOptions{Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	write("221")
	if stats, err := web.Rebuild(out); err != nil || len(stats.CompiledModules) != 0 {
		t.Fatalf("scalar patch did not retain the existing compilation: %+v, %v", stats, err)
	}
	write("221 + 1")
	if stats, err := web.Rebuild(out); err != nil || len(stats.CompiledModules) == 0 {
		t.Fatalf("structural edit did not recompile: %+v, %v", stats, err)
	}
	if ledger, err := b.Close(); err != nil || !ledger.Reconciled {
		t.Fatalf("unreconciled nested compiler transactions: %+v, %v", ledger, err)
	}
}
