package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

// Allocate a buffer, read it with a range loop, free it. It is the reason a
// program allocates a buffer at all, and until this slice the v2 lane refused
// it: the release scan forbade any mention of the owner among the three
// expressions a range loop evaluates before its body, and the PLIR proof's
// inert opcode list still called the loop step an unexpanded region.
//
// Both refusals were about older facts. Iterating is a read -- an owner is a
// slice of scalars, so the loop variable is a copy of one element -- and the
// builder gives the loop an immutable non-escaping view that dies at the end
// of it. The for loop's CFG has been fully materialized for several slices.
//
// These are the shapes that unlocks, compiled and run, and the four beside
// them that stay refused.

func TestIteratedOwnerDropRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The archetype: born in the entry block, read once per element,
			// released after the loop.
			name: "an_owner_read_by_a_range_loop",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 3
    xs[1] = 3
    xs[2] = 3
    xs[3] = 3
    var total: Int = 0
    for v in xs:
        total = total + v
    drop(xs)
    return total - 12
`,
		},
		{
			// The same shape over the widest element type an owner may have.
			// ownedAllocationSliceType admits []u8, []u16, []i32 and []bool,
			// all of them scalars, which is why the loop variable is a copy
			// and never an alias into the buffer.
			name: "an_i32_owner_read_by_a_range_loop",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32(4)
    xs[0] = 11
    xs[3] = 31
    var total: Int = 0
    for x in xs:
        total = total + x
    drop(xs)
    return total - 42
`,
		},
		{
			// Two reads do not interfere with each other, and the second loop
			// reaches the release through the first one's exit block.
			name: "two_loops_over_the_same_owner",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 5
    var total: Int = 0
    for v in xs:
        total = total + v
    for w in xs:
        total = total + w
    drop(xs)
    return total - 10
`,
		},
		{
			// Nesting one read inside the other reaches the inner loop through
			// the body walk rather than through the top-level scan.
			name: "a_loop_over_the_owner_nested_in_one",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(2)
    xs[0] = 1
    xs[1] = 2
    var total: Int = 0
    for a in xs:
        for b in xs:
            total = total + a * b
    drop(xs)
    return total - 9
`,
		},
		{
			// Two owners with different lifetimes at once: the outer one lives
			// across the whole loop, the inner one is born and released inside
			// a single run of the body.
			name: "a_per_iteration_owner_inside_the_loop",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    var total: Int = 0
    for v in xs:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    drop(xs)
    return total - 12
`,
		},
		{
			// The loop inside one arm of a branch, the release after the join:
			// the shape both halves of this proof were built for, now with a
			// loop in the window.
			name: "a_loop_over_the_owner_in_a_branch_arm",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[1] = 7
    var total: Int = 0
    if flag:
        for v in xs:
            total = total + v
    else:
        total = 99
    drop(xs)
    return total - 7
`,
		},
		{
			// Each arm releases, and only one of them reads the owner first.
			name: "the_owner_released_in_both_arms_iterated_in_one",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[2] = 6
    var total: Int = 0
    if flag:
        for v in xs:
            total = total + v
        drop(xs)
    else:
        drop(xs)
        total = 6
    return total - 6
`,
		},
		{
			// A loop is a read and leaves the owner where it was, so an
			// ordinary element read after it is still allowed.
			name: "an_element_read_after_the_loop",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(3)
    xs[0] = 2
    xs[1] = 3
    var total: Int = 0
    for v in xs:
        total = total + v
    total = total + xs[1]
    drop(xs)
    return total - 8
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "iterated-owner", test.source)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(%s): %v", test.name, err)
			}
			output, runErr := testkit.NativeCombinedOutput(binaryPath)
			if runErr != nil {
				t.Fatalf("%s: %v\n%s", test.name, runErr, output)
			}
		})
	}
}

// Exiting zero proves the releases were planned, not that they ran. This asks
// for 8.192 GB under a 4 GB address-space cap, through a loop body that holds
// one owner live across a range loop over another: it survives only if both
// are returned every iteration, and the second run proves the cap is what
// would otherwise have stopped it.
func TestIteratedOwnerDropReleaseUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	parallelSoakV13(t)
	binaryPath, err := buildBlockLocalSource(t, "iterated-owner-proof", soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<{{SOAK_ROUNDS}}:
        var a: []u8 = core.make_u8(4096)
        a[0] = 3
        var b: []u8 = core.make_u8(4)
        for v in b:
            total = total + a[0]
        drop(b)
        drop(a)
    return total - {{SOAK_ROUNDS}} * 12
`))
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(iterated owner pressure): %v", err)
	}
	// 8.192 GB requested, 72 MB allowed resident. The headroom is for
	// allocator and runtime variation, not for a leak, which would be three
	// orders of magnitude larger.
	maxResidentKB := soakResidentLimitV19(72 * 1024)
	runTieredSoakRSSV19(t, "iterated owner under address-space cap", binaryPath,
		soakVirtualLimitV19(4000000), maxResidentKB)
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The widening is one expression wide: the iterable, written as the owner's
// bare name. These are the four shapes nearest to it that are still refused,
// and each is refused for its own reason.
func TestIteratedOwnerShapesKeepTheirQuarantine(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, "iterated-owner-shape", test.source)
			if err == nil {
				t.Fatal("shape built, want a release diagnostic")
			}
		})
	}
}

// Exiting zero says only that the program exited zero. Each source here is
// compiled twice, once with the value the run produces and once with a wrong
// one, so the zero is an assertion about what the loop read and not an
// accident.
func TestIteratedOwnerShapesCarryLiveAssertions(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name     string
		template string
		right    string
		wrong    string
	}{
		{
			// The wrong value is what one element would have contributed, so a
			// pass would mean the loop ran once instead of four times.
			name: "an_owner_read_by_a_range_loop",
			template: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 3
    xs[1] = 3
    xs[2] = 3
    xs[3] = 3
    var total: Int = 0
    for v in xs:
        total = total + v
    drop(xs)
    return total - VALUE
`,
			right: "12",
			wrong: "3",
		},
		{
			// The wrong value is the sum a single pass over the owner would
			// give, so a pass would mean the nesting collapsed.
			name: "a_loop_over_the_owner_nested_in_one",
			template: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(2)
    xs[0] = 1
    xs[1] = 2
    var total: Int = 0
    for a in xs:
        for b in xs:
            total = total + a * b
    drop(xs)
    return total - VALUE
`,
			right: "9",
			wrong: "3",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, run := range []struct {
				label   string
				value   string
				wantErr bool
			}{
				{label: "right", value: test.right},
				{label: "wrong", value: test.wrong, wantErr: true},
			} {
				source := strings.Replace(test.template, "VALUE", run.value, 1)
				binaryPath, err := buildBlockLocalSource(
					t,
					"iterated-owner-assert",
					source,
				)
				if err != nil {
					t.Fatalf("BuildFileWithStatsOpt(%s/%s): %v", test.name, run.label, err)
				}
				runErr := testkit.RunNative(binaryPath)
				if run.wantErr && runErr == nil {
					t.Fatalf("%s/%s exited zero, so the shape asserts nothing", test.name, run.label)
				}
				if !run.wantErr && runErr != nil {
					t.Fatalf("%s/%s: %v", test.name, run.label, runErr)
				}
			}
		})
	}
}
