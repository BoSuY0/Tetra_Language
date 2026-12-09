package entryledger_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

func TestBuildGoroutineAttribution(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 build")
	}
	for _, test := range []struct {
		name, explicit, want string
	}{
		{"no identity", "", "unknown"},
		{"supplied identity", "./compiler/tests/memory/TestNamed", "./compiler/tests/memory/TestNamed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output, ledger := filepath.Join(dir, "main.t4"), filepath.Join(dir, "out"),
				filepath.Join(dir, "ledger")
			source := []byte("func main() -> Int:\n    return 17\n")
			if err := os.WriteFile(input, source, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
			t.Setenv("TETRA_TEST_ENTRY_TEST", test.explicit)
			done := make(chan error, 1)
			go func() {
				_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
					compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
				done <- err
			}()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			entries := readLedgerEntries(t, ledger)
			if len(entries) != 1 || entries[0].Test != test.want || !entries[0].Unrecordable {
				t.Fatalf("build attribution: count=%d, want=%q", len(entries), test.want)
			}
		})
	}
}

func TestParallelSubtestBuildAttribution(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 build")
	}
	if os.Getenv("TETRA_PARALLEL_ENTRY_CHILD") == "1" {
		t.Run("parallel", func(t *testing.T) {
			t.Parallel()
			_, err := compiler.BuildFileWithStatsOpt(
				os.Getenv("TETRA_PARALLEL_ENTRY_INPUT"), os.Getenv("TETRA_PARALLEL_ENTRY_OUTPUT"),
				"linux-x64", compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy},
			)
			if err != nil {
				t.Fatal(err)
			}
		})
		return
	}
	dir := t.TempDir()
	input, output, ledger := filepath.Join(dir, "main.t4"), filepath.Join(dir, "out"),
		filepath.Join(dir, "ledger")
	if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, identity, want string }{
		{"without identity", "", "unknown"},
		{"with canonical identity", "./compiler/tests/memory/TestNamed",
			"./compiler/tests/memory/TestNamed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ledger := ledger + "-" + strings.ReplaceAll(test.name, " ", "-")
			cmd := exec.Command(os.Args[0], "-test.run=^TestParallelSubtestBuildAttribution$")
			for _, item := range os.Environ() {
				if !strings.HasPrefix(item, "TETRA_TEST_ENTRY_TEST=") &&
					!strings.HasPrefix(item, "TETRA_TEST_ENTRY_LEDGER=") {
					cmd.Env = append(cmd.Env, item)
				}
			}
			cmd.Env = append(cmd.Env, "TETRA_PARALLEL_ENTRY_CHILD=1",
				"TETRA_PARALLEL_ENTRY_INPUT="+input, "TETRA_PARALLEL_ENTRY_OUTPUT="+output,
				"TETRA_TEST_ENTRY_LEDGER="+ledger, "TETRA_TEST_ENTRY_TEST="+test.identity)
			if raw, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("parallel child: %v\n%s", err, raw)
			}
			entries := readLedgerEntries(t, ledger)
			if len(entries) != 1 || entries[0].Test != test.want || !entries[0].Unrecordable {
				t.Fatalf("parallel build attribution: %+v", entries)
			}
		})
	}
}
