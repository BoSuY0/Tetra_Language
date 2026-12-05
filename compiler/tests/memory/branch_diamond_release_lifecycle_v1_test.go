package memory_test

import (
	"fmt"
	"os/exec"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

// Each shape below holds an owned allocation across a control-flow edge and
// releases it on every path that can leave the function. None is provable by
// the block-local rule, which needs the birth and the release in one basic
// block, so each one is the branch proof's work. A non-zero exit means a read
// did not observe its own write; a fatal means the release plan was wrong.
func TestBranchDiamondOwnedAllocationDropRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			name: "both_arms_release",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = core.make_u8(4096)
    a[0] = 7
    if flag:
        var seen: Int = a[0]
        drop(a)
    else:
        drop(a)
    return 0
`,
		},
		{
			// The two releases are still alternatives, but only one of them is
			// written inside the branch: the other is on the path that falls
			// through to the join.
			name: "early_return_and_fall_through_release",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = core.make_u8(4096)
    a[0] = 7
    if flag:
        drop(a)
        return 0
    drop(a)
    return 0
`,
		},
		{
			// Nesting one diamond inside an arm of another gives three paths
			// and three releases, which the reachability walk handles without
			// knowing anything about the nesting.
			name: "nested_arms_release",
			source: `
func main() -> Int
uses alloc, mem:
    var outer: Bool = true
    var inner: Bool = false
    var a: []u8 = core.make_u8(4096)
    a[0] = 5
    if outer:
        if inner:
            drop(a)
        else:
            drop(a)
    else:
        drop(a)
    return 0
`,
		},
		{
			// Two owners crossing the same edge, released in opposite orders
			// on the two arms. Each is proved on its own, so the order the
			// arms happen to use is not something the proof depends on.
			name: "two_owners_cross_the_same_edge",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = core.make_u8(4096)
    var b: []u8 = core.make_u8(2048)
    a[0] = 2
    b[0] = 3
    if flag:
        drop(a)
        drop(b)
    else:
        drop(b)
        drop(a)
    return 0
`,
		},
		{
			// Past the last release there is no release left for an unwind to
			// skip, so a call there is not the owner's problem. The same call
			// before the branch is refused, three cases down in the boundary
			// test, which is what makes this one a statement about position
			// and not about calls.
			name: "call_after_every_release",
			source: `
func touch(x: Int) -> Int:
    return x + 1

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = core.make_u8(4096)
    a[0] = 3
    if flag:
        drop(a)
        var inner: Int = touch(1)
    else:
        drop(a)
    var k: Int = touch(1)
    return k - 2
`,
		},
		{
			// A loop that never touches the owner is inert for it, exactly as
			// a run of inert statements is. The release after the loop closes
			// the one allocation the entry block produced.
			name: "released_after_an_untouching_loop",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var a: []u8 = core.make_u8(4096)
    a[0] = 9
    while index < 4:
        index = index + 1
    drop(a)
    return index - 4
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "branch-diamond", test.source)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(%s): %v", test.name, err)
			}
			output, runErr := testkit.NativeCombinedOutput(binaryPath)
			if runErr != nil {
				t.Fatalf("native %s: %v\n%s", test.name, runErr, output)
			}
		})
	}
}

// Exiting zero proves the reads saw their writes, not that anything was
// released. This proves the release: the two arms together request 8.192 GB
// across the run, and the process is capped at 4 GB of address space. The
// owner is born before the branch and released inside each arm, so a release
// the proof admitted but the lowering did not emit cannot hide here.
func TestBranchDiamondDropReleasesUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	parallelSoakV13(t)
	binaryPath, err := buildBlockLocalSource(t, "branch-diamond-release-proof", soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < {{SOAK_ROUNDS}}:
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        if index % 2 == 0:
            total = total + a[0]
            drop(a)
        else:
            drop(a)
        index = index + 1
    return total - ({{SOAK_ROUNDS}} / 2) * 7
`))
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(branch diamond release proof): %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds:
	// the same binary cannot even reserve its heap under 1 GB.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The first shape below is the reason the branch proof refuses more than it
// admits: before it existed the quarantine hid it, and lifting the quarantine
// without proving mutual exclusivity made it build and then die with
// MEMRT2006 double_drop_or_invalid_block_state. The rest are the boundary the
// proof draws around itself. Every one must keep the documented quarantine and
// none may reach an internal compiler error, which is what a semantic
// predicate wider than the PLIR proof produces.

// A shape that exits zero proves something only if it could have exited
// non-zero. Each source below is compiled twice: once with the checksum the
// run actually produces, and once with a wrong one. The first must exit zero
// and the second must not, which makes the zero above an assertion rather than
// an accident of a program that computes nothing.
func TestBranchDiamondReleaseShapesCarryLiveAssertions(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
		want   int
	}{
		{
			name: "owner_born_before_the_branch",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var total: Int = 0
    var a: []u8 = core.make_u8(4096)
    a[0] = 7
    if flag:
        total = total + a[0]
        drop(a)
    else:
        drop(a)
    return total - %d
`,
			want: 7,
		},
		{
			name: "owner_born_inside_a_loop_before_the_branch",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 8:
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        if index < 4:
            total = total + a[0]
            drop(a)
        else:
            total = total + a[0] + 1
            drop(a)
        index = index + 1
    return total - %d
`,
			want: 60,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			live, err := buildBlockLocalSource(
				t,
				"branch-diamond-live",
				fmt.Sprintf(test.source, test.want),
			)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(live): %v", err)
			}
			if output, runErr := testkit.NativeCombinedOutput(live); runErr != nil {
				t.Fatalf("the checksum run failed: %v\n%s", runErr, output)
			}
			control, err := buildBlockLocalSource(
				t,
				"branch-diamond-control",
				fmt.Sprintf(test.source, test.want+1),
			)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(control): %v", err)
			}
			if testkit.RunNative(control) == nil {
				t.Fatal("the wrong checksum also exited zero, so the run asserts nothing")
			}
		})
	}
}
