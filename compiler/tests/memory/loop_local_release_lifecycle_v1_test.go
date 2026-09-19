package memory_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

// An owned allocation born and dropped inside one loop iteration returns its
// binding to the absent state on every backedge, so the canonical release
// lowering must admit it even though the function is not straight line. The
// loop allocates far more than the process can hold at once: a release that
// did not happen would exhaust the allocator instead of exiting zero.
func TestLoopLocalOwnedAllocationDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "loop-local-owned-drop.tetra")
	binaryPath := filepath.Join(dir, "loop-local-owned-drop")
	source := []byte(`
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 200000:
        let bytes: []u8 = core.make_u8(4096)
        drop(bytes)
        index = index + 1
    return index - 200000
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(loop-local owned drop): %v", err)
	}
	if output, err := exec.Command(binaryPath).CombinedOutput(); err != nil {
		t.Fatalf("native loop-local owned allocation/drop: %v\n%s", err, output)
	}
}

// The semantic predicate that lifts the control-flow release quarantine is a
// syntactic approximation of the PLIR loop proof, so the two can disagree on a
// shape at the boundary. One disagreement is benign: the predicate declines and
// the function keeps the documented `release lifecycle unsupported` quarantine.
// The other is a compiler defect: the predicate lifts the quarantine and the
// PLIR proof then rejects the same function, which surfaces as an internal
// consistency error. This test admits the first and fails on the second.
func TestLoopLocalReleaseBoundaryShapesNeverDisagree(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	cases := []struct {
		name   string
		source string
	}{
		{
			name: "compound_loop_condition",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 64 && index >= 0:
        let bytes: []u8 = core.make_u8(16)
        drop(bytes)
        index = index + 1
    return index - 64
`,
		},
		{
			name: "two_owners_one_body",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 64:
        let first: []u8 = core.make_u8(16)
        let second: []u8 = core.make_u8(32)
        drop(first)
        drop(second)
        index = index + 1
    return index - 64
`,
		},
		{
			name: "non_owning_statement_between_birth_and_drop",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 64:
        let bytes: []u8 = core.make_u8(16)
        let step: Int = index + 1
        drop(bytes)
        index = step
    return index - 64
`,
		},
		{
			name: "branch_inside_body",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 64:
        if index > 32:
            index = index + 1
        else:
            index = index + 1
        let bytes: []u8 = core.make_u8(16)
        drop(bytes)
    return index - 64
`,
		},
		{
			name: "owner_outside_loop",
			source: `
func main() -> Int
uses alloc, mem:
    let outer: []u8 = core.make_u8(16)
    var index: Int = 0
    while index < 64:
        index = index + 1
    drop(outer)
    return index - 64
`,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "loop-shape.tetra")
			binaryPath := filepath.Join(dir, "loop-shape")
			if err := os.WriteFile(sourcePath, []byte(test.source), 0o644); err != nil {
				t.Fatalf("write source: %v", err)
			}
			_, err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				binaryPath,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			if err == nil {
				if output, runErr := exec.Command(binaryPath).CombinedOutput(); runErr != nil {
					t.Fatalf("native loop shape: %v\n%s", runErr, output)
				}
				return
			}
			if !strings.Contains(err.Error(), "release lifecycle unsupported") {
				t.Fatalf(
					"shape neither built nor kept its quarantine: %v",
					err,
				)
			}
			t.Logf("quarantined as expected: %v", err)
		})
	}
}
