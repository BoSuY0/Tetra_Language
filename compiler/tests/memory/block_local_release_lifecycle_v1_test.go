package memory_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	compiler "tetra_language/compiler"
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
	if output, runErr := exec.Command(binaryPath).CombinedOutput(); runErr != nil {
		t.Fatalf("native branch arm owned allocation/drop: %v\n%s", runErr, output)
	}
}

// The canonical loop proof covers exactly one `while`. An owner born and
// released inside the innermost body of two nested loops is still confined to
// one basic block, which is all the block-local proof needs.
func TestNestedLoopOwnedAllocationDropRunsNatively(t *testing.T) {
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
	if output, runErr := exec.Command(binaryPath).CombinedOutput(); runErr != nil {
		t.Fatalf("native nested loop owned allocation/drop: %v\n%s", runErr, output)
	}
}

// A `break` after the release leaves the owner absent on the exit edge, so the
// early exit cannot skip anything. The loop proof rejects the shape on its CFG
// edges; the block-local proof does not need them.
func TestLoopBreakAfterOwnedAllocationDropRunsNatively(t *testing.T) {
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
	if output, runErr := exec.Command(binaryPath).CombinedOutput(); runErr != nil {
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
	binaryPath, err := buildBlockLocalSource(t, "branch-arm-release-proof", `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 2000000:
        if index < 1000000:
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
    return total - 10000000
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(branch arm release proof): %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 branch iterations of 4096 bytes under a 4 GB cap: %v\n%s",
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	// 8.192 GB requested, 64 MB allowed resident. The real figure is under
	// 9 MB; the headroom is for allocator and runtime variation, not for a
	// leak, which would be three orders of magnitude larger.
	const maxResidentKB = 64 * 1024
	if usage.Maxrss > maxResidentKB {
		t.Fatalf(
			"peak resident set %d kB, want at most %d kB for 8.192 GB of cumulative allocation",
			usage.Maxrss,
			maxResidentKB,
		)
	}
	// The cap has to be the thing that would stop a leak, so prove it binds:
	// the same binary cannot even reserve its heap under 1 GB.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB cap did not bind, so the 4 GB result proves nothing")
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
func TestBlockLocalReleaseBoundaryShapesKeepTheirQuarantine(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	cases := []struct {
		name   string
		source string
	}{
		{
			name: "call_between_birth_and_release",
			source: `
func touch(x: Int) -> Int:
    return x + 1

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = core.make_u8(16)
            var k: Int = touch(index)
            drop(a)
        index = index + 1
    return 0
`,
		},
		{
			name: "owner_handed_to_a_callee",
			source: `
func sink(buf: []u8) -> Int:
    return 1

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = core.make_u8(16)
            var k: Int = sink(a)
            drop(a)
        index = index + 1
    return 0
`,
		},
		{
			name: "birth_without_a_release",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = core.make_u8(16)
            a[0] = 1
        index = index + 1
    return 0
`,
		},
		// The two shapes below receive storage a callee allocated. Both proofs
		// reason about an allocation born where it is released, so neither can
		// speak for a transfer, and PLIR refuses the binding. Before the birth
		// was required to be an allocation, both predicates lifted the
		// quarantine here and the refusal surfaced as an internal error.
		{
			name: "owner_received_from_a_callee_in_a_branch",
			source: `
func makeBuf() -> []u8
uses alloc, mem:
    return core.make_u8(64)

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = makeBuf()
            a[0] = 7
            drop(a)
        index = index + 1
    return 0
`,
		},
		{
			name: "owner_received_from_a_callee_in_a_loop",
			source: `
func makeBuf() -> []u8
uses alloc, mem:
    return core.make_u8(64)

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        var a: []u8 = makeBuf()
        a[0] = 7
        drop(a)
        index = index + 1
    return 0
`,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, "block-shape", test.source)
			if err == nil {
				t.Fatal("shape built, want the release lifecycle quarantine")
			}
			message := err.Error()
			for _, internal := range []string{
				"lacks semantic quarantine",
				"plir verifier:",
			} {
				if strings.Contains(message, internal) {
					t.Fatalf(
						"shape reached an internal compiler error instead of the quarantine: %v",
						err,
					)
				}
			}
			if !strings.Contains(message, "release lifecycle unsupported") {
				t.Fatalf("shape neither built nor kept its quarantine: %v", err)
			}
		})
	}
}

// Two owners whose lifetimes overlap inside one run are the ordinary way to
// hold more than one buffer, and each sibling birth sits inside the other
// owner's birth-to-release window. The window rule admits an allocation there
// because it becomes an allocation intent rather than a call, so this shape
// must build; the call cases above prove the exception is not a hole.
func TestBlockLocalOverlappingOwnersRunNatively(t *testing.T) {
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
	if output, runErr := exec.Command(binaryPath).CombinedOutput(); runErr != nil {
		t.Fatalf("native block-local two owners: %v\n%s", runErr, output)
	}
}

// The shapes the block-local proof now admits must not become shapes whose
// return value is unchecked. Each program below returns a deliberately wrong
// total, so a zero exit would mean the assertions in the tests above are
// vacuous rather than satisfied.
func TestBlockLocalReleaseShapesCarryLiveAssertions(t *testing.T) {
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
			if err := exec.Command(binaryPath).Run(); err == nil {
				t.Fatal("control exited zero, so the totals are not live assertions")
			}
		})
	}
}
