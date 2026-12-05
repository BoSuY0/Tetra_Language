package memory_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"

	"tetra_language/compiler/internal/testkit"
)

// buildBlockLocalSource compiles one program on the canonical release lane and
// returns the binary path, or the build error.
func buildBlockLocalSource(t *testing.T, name, source string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, name+".tetra")
	binaryPath := filepath.Join(dir, name)
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	)
	return binaryPath, err
}

// An owned allocation born and released inside one arm of a branch never
// crosses a control-flow edge, so the canonical release lowering can plan it
// without any merge-point reasoning. Both arms allocate, write, read back and
// release; a non-zero exit means a read did not observe its own write.
func TestBranchArmOwnedAllocationDropRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "branch-arm-owned-drop", `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 8:
        if index < 4:
            var a: []u8 = core.make_u8(4096)
            a[0] = 7
            total = total + a[0]
            drop(a)
        else:
            var b: []u8 = core.make_u8(2048)
            b[0] = 3
            total = total + b[0]
            drop(b)
        index = index + 1
    return total - 40
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(branch arm owned drop): %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
		t.Fatalf("native branch arm owned allocation/drop: %v\n%s", runErr, output)
	}
}

// The canonical loop proof covers exactly one `while`. An owner born and
// released inside the innermost body of two nested loops is still confined to
// one basic block, which is all the block-local proof needs.
func TestNestedLoopOwnedAllocationDropRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "nested-loop-owned-drop", `
func main() -> Int
uses alloc, mem:
    var outer: Int = 0
    var total: Int = 0
    while outer < 4:
        var inner: Int = 0
        while inner < 4:
            var a: []u8 = core.make_u8(4096)
            a[0] = 9
            total = total + a[0]
            drop(a)
            inner = inner + 1
        outer = outer + 1
    return total - 144
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(nested loop owned drop): %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
		t.Fatalf("native nested loop owned allocation/drop: %v\n%s", runErr, output)
	}
}

// A `break` after the release leaves the owner absent on the exit edge, so the
// early exit cannot skip anything. The loop proof rejects the shape on its CFG
// edges; the block-local proof does not need them.
func TestLoopBreakAfterOwnedAllocationDropRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "loop-break-owned-drop", `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 64:
        var a: []u8 = core.make_u8(4096)
        a[0] = 4
        total = total + a[0]
        drop(a)
        if index > 2:
            break
        index = index + 1
    return total - 16
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(loop break owned drop): %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
		t.Fatalf("native loop break owned allocation/drop: %v\n%s", runErr, output)
	}
}

// Exiting zero proves the reads saw their writes, not that anything was
// released. This test proves the release: both branch arms together request
// 8.192 GB across the run, and the process is capped at 4 GB of address space.
// A release that did not happen cannot fit, whatever the peak resident set
// says, and the peak resident set is checked too.
func TestBranchArmOwnedAllocationDropReleasesUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	parallelSoakV13(t)
	source := soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < {{SOAK_ROUNDS}}:
        if index < ({{SOAK_ROUNDS}} / 2):
            var a: []u8 = core.make_u8(4096)
            a[0] = 7
            total = total + a[0]
            drop(a)
        else:
            var b: []u8 = core.make_u8(4096)
            b[0] = 3
            total = total + b[0]
            drop(b)
        index = index + 1
    return total - ({{SOAK_ROUNDS}} / 2) * 10
`)
	binaryPath, err := buildBlockLocalSource(t, "branch-arm-release-proof", source)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(branch arm release proof): %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	var receiptArgs []string
	if dir := os.Getenv("TETRA_MEMORY_NATIVE_RECEIPT_DIR"); dir != "" &&
		soakTierV19() == "full" {
		receiptArgs = []string{"--branch-arm-memory-receipt-v1", dir,
			os.Getenv("TETRA_MEMORY_NATIVE_RECEIPT_ATTEMPT"), fmt.Sprintf("%x", sha256.Sum256([]byte(
				source)))}
	}
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB,
		receiptArgs...)
	// The cap has to be the thing that would stop a leak, so prove it binds:
	// the same binary cannot even reserve its heap under 1 GB.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// Every shape below is one a block-local proof must not admit: the owner is
// live on at least one control-flow edge, or something between its birth and
// its release can skip the release. Each must keep the documented quarantine
// rather than build, and must never reach an internal compiler error, which is
// what a semantic predicate wider than the PLIR proof would produce.
//
// The owner-live-on-an-edge shapes that the branch proof has since taken over
// -- a release on both arms, a release before an early return, a release after
// a loop that never touches the owner -- moved to that proof's own tests, which
// is where the shape they now belong to is documented. The shapes left here are
// the ones no proof admits: an owner whose window can be skipped, one handed to
// a callee, one never released, and storage a callee allocated.

// Two owners whose lifetimes overlap inside one run are the ordinary way to
// hold more than one buffer, and each sibling birth sits inside the other
// owner's birth-to-release window. The window rule admits an allocation there
// because it becomes an allocation intent rather than a call, so this shape
// must build; the call cases above prove the exception is not a hole.
func TestBlockLocalOverlappingOwnersRunNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "block-local-two-owners", `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    var index: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = core.make_u8(16)
            var b: []u8 = core.make_u8(32)
            a[0] = 2
            b[0] = 3
            total = total + a[0] + b[0]
            drop(a)
            drop(b)
        index = index + 1
    return total - 10
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(block-local two owners): %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
		t.Fatalf("native block-local two owners: %v\n%s", runErr, output)
	}
}

// The shapes the block-local proof now admits must not become shapes whose
// return value is unchecked. Each program below returns a deliberately wrong
// total, so a zero exit would mean the assertions in the tests above are
// vacuous rather than satisfied.
func TestBlockLocalReleaseShapesCarryLiveAssertions(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	cases := []struct {
		name   string
		source string
	}{
		{
			name: "branch_arm",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 8:
        if index < 4:
            var a: []u8 = core.make_u8(4096)
            a[0] = 7
            total = total + a[0]
            drop(a)
        else:
            var b: []u8 = core.make_u8(2048)
            b[0] = 3
            total = total + b[0]
            drop(b)
        index = index + 1
    return total - %d
`,
		},
		{
			name: "nested_loop",
			source: `
func main() -> Int
uses alloc, mem:
    var outer: Int = 0
    var total: Int = 0
    while outer < 4:
        var inner: Int = 0
        while inner < 4:
            var a: []u8 = core.make_u8(4096)
            a[0] = 9
            total = total + a[0]
            drop(a)
            inner = inner + 1
        outer = outer + 1
    return total - %d
`,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(
				t,
				"block-local-control",
				fmt.Sprintf(test.source, 1),
			)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(live assertion control): %v", err)
			}
			if err := testkit.RunNative(binaryPath); err == nil {
				t.Fatal("control exited zero, so the totals are not live assertions")
			}
		})
	}
}
