package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// A for-range loop used to reach the release proofs in one of two shapes that
// could not be read. A numeric range was a single opaque marker standing for the
// whole construct, and a collection range had blocks but no loop targets, so a
// break or a continue inside its body drew no CFG edge. Every proof refused both
// on sight, which is why `for i in 0..<n:` could hold no owned allocation at all.
//
// The CFG is materialized now and the bodies have loop targets, so an owner born
// and released inside one iteration is the same block-local question a while body
// already answered. Each source below exits non-zero if a read did not observe its
// own write, and fails the build if the release plan was wrong.
func TestForRangeOwnedAllocationDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Birth and release inside one iteration of a numeric range: the
			// body is a block that runs to its end, so no owner is live on an
			// edge at all.
			name: "numeric_range_body_local",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    return total - 12
`,
		},
		{
			// A break after the release leaves the loop with nothing held, so
			// the edge it draws to the exit carries no owner.
			name: "numeric_range_break_after_the_release",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<8:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
        if i == 2:
            break
    return total - 9
`,
		},
		{
			// The continue is taken before the owner is born, so the iteration
			// it skips never allocated anything.
			name: "numeric_range_continue_before_the_birth",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        if i == 2:
            continue
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    return total - 9
`,
		},
		{
			// A collection range over a borrowed iterable. The iterable is not
			// this function's to release, so the only owner is the one born
			// inside the body.
			name: "collection_range_over_a_borrowed_iterable",
			source: `
func run(xs: borrow []i32) -> Int
uses alloc, mem:
    var total: Int = 0
    for x in xs:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0] + x
        drop(a)
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32(4)
    let total: Int = run(xs.borrow())
    drop(xs)
    return total - 12
`,
		},
		{
			// A branch diamond inside the loop body: both arms release, so the
			// owner is closed on every path out of the iteration.
			name: "branch_diamond_inside_the_range_body",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        if i % 2 == 0:
            total = total + a[0]
            drop(a)
        else:
            total = total + 1
            drop(a)
    return total - 8
`,
		},
		{
			// A closed match inside the loop body, which is the fifth slice's
			// shape nested inside this one's.
			name: "closed_match_inside_the_range_body",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var c: Choice = Choice.left
        if i % 2 == 1:
            c = Choice.right
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        match c:
        case Choice.left:
            total = total + a[0]
            drop(a)
        case Choice.right:
            total = total + 1
            drop(a)
    return total - 8
`,
		},
		{
			// Two owners held at once inside one iteration, released in the
			// reverse order they were born.
			name: "two_owners_in_one_iteration",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        var b: []u8 = core.make_u8(32)
        a[0] = 3
        b[0] = 4
        total = total + a[0] + b[0]
        drop(b)
        drop(a)
    return total - 28
`,
		},
		{
			// A range loop nested in a while body. The transfer inside it must
			// leave the range loop, not the while loop.
			name: "range_nested_in_a_while_body",
			source: `
func main() -> Int
uses alloc, mem:
    var outer: Int = 0
    var total: Int = 0
    while outer < 2:
        for i in 0..<4:
            var a: []u8 = core.make_u8(64)
            a[0] = 3
            total = total + a[0]
            drop(a)
            if i == 2:
                break
        outer = outer + 1
    return total - 18
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "for-range-drop", test.source)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(%s): %v", test.name, err)
			}
			if output, runErr := exec.Command(binaryPath).CombinedOutput(); runErr != nil {
				t.Fatalf("%s: %v\n%s", test.name, runErr, output)
			}
		})
	}
}

// A run that exits zero has not shown that anything was released. This one
// requests 8.192 GB across the run under a 4 GB address-space cap, with the
// owner born and released inside a numeric range body, so a release the proof
// admitted but the lowering never emitted cannot hide here.
func TestForRangeDropReleaseUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "for-range-release-proof", `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<2000000:
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        total = total + a[0]
        drop(a)
    return total - 14000000
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(for range pressure): %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 iterations of 4096 bytes under a 4 GB cap: %v\n%s",
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	// 8.192 GB requested, 64 MB allowed resident. The headroom is for allocator
	// and runtime variation, not for a leak, which would be three orders of
	// magnitude larger.
	const maxResidentKB = 64 * 1024
	if usage.Maxrss > maxResidentKB {
		t.Fatalf(
			"peak resident set %d kB, want at most %d kB for 8.192 GB allocated",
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

// The boundary the materialized for-range CFG draws around itself. Each shape
// must be refused, by whichever diagnostic owns it -- the ownership checker for
// a use after release, the release lifecycle quarantine for a leak -- and none
// may reach an internal compiler error, which is what a semantic predicate wider
// than the PLIR proof produces.
func TestForRangeBoundaryShapesKeepTheirQuarantine(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		// The owner as the iterable used to be refused here, on the reasoning
		// that it is "an owner carried across a loop boundary, which no proof
		// here covers". A proof covers it now: iterating borrows and the
		// branch-diamond proof reaches the release past the loop. The shape
		// moved, with its []i32 element type, to the positive table in
		// iterated_owner_release_lifecycle_v1_test.go.
		{
			// Reassigning the owner inside the body strands the previous
			// allocation on every iteration but the last.
			name: "reassigned_every_iteration_and_released_once",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    var a: []u8 = core.make_u8(64)
    for i in 0..<4:
        a = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
    drop(a)
    return total - 12
`,
		},
		{
			// One arm releases and the other does not, so the iteration leaks
			// on half its paths.
			name: "one_arm_of_the_body_does_not_release",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        if i % 2 == 0:
            total = total + a[0]
            drop(a)
        else:
            total = total + 1
    return total
`,
		},
		{
			// The continue is taken after the birth, so the edge it draws to
			// the header carries a live owner. This is the case the loop
			// targets exist to catch: without them the edge would not be in
			// the CFG and the shape would be admitted.
			name: "continue_skips_the_release",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        if i == 2:
            continue
        total = total + a[0]
        drop(a)
    return total
`,
		},
		{
			// The same case for break, whose edge leaves the loop entirely.
			name: "break_skips_the_release",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        if i == 2:
            break
        total = total + a[0]
        drop(a)
    return total
`,
		},
		{
			// Releasing inside the loop an owner born outside it releases the
			// same allocation on every iteration after the first.
			name: "released_inside_born_outside",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    var a: []u8 = core.make_u8(64)
    a[0] = 3
    for i in 0..<4:
        total = total + a[0]
        drop(a)
    return total - 12
`,
		},
		{
			// Released twice inside one iteration, the second release guarded
			// so no single statement list shows the pair.
			name: "released_twice_in_one_iteration",
			source: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        if i % 2 == 0:
            drop(a)
        drop(a)
    return total
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, "for-range-shape", test.source)
			if err == nil {
				t.Fatal("shape built, want a release diagnostic")
			}
			message := err.Error()
			for _, internal := range []string{
				"lacks semantic quarantine",
				"plir verifier:",
			} {
				if strings.Contains(message, internal) {
					t.Fatalf("shape reached an internal compiler error: %v", err)
				}
			}
		})
	}
}

// A shape that exits zero proves something only if it could have exited
// non-zero. Each source below is compiled twice: once with the checksum the run
// actually produces, and once with a wrong one. The first must exit zero and the
// second must not, which makes the zero above an assertion rather than an
// accident of a program that computes nothing.
func TestForRangeReleaseShapesCarryLiveAssertions(t *testing.T) {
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
			name: "numeric_range_body_local",
			template: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    return total - %s
`,
			right: "12",
			wrong: "11",
		},
		{
			name: "branch_diamond_inside_the_range_body",
			template: `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        if i %% 2 == 0:
            total = total + a[0]
            drop(a)
        else:
            total = total + 1
            drop(a)
    return total - %s
`,
			right: "8",
			wrong: "7",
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
				source := strings.Replace(test.template, "%s", run.value, 1)
				source = strings.ReplaceAll(source, "%%", "%")
				binaryPath, err := buildBlockLocalSource(
					t,
					"for-range-assertion",
					source,
				)
				if err != nil {
					t.Fatalf("BuildFileWithStatsOpt(%s/%s): %v", test.name, run.label, err)
				}
				output, runErr := exec.Command(binaryPath).CombinedOutput()
				if run.wantErr && runErr == nil {
					t.Fatalf(
						"%s/%s exited zero, so the passing run asserts nothing\n%s",
						test.name,
						run.label,
						output,
					)
				}
				if !run.wantErr && runErr != nil {
					t.Fatalf("%s/%s: %v\n%s", test.name, run.label, runErr, output)
				}
			}
		})
	}
}
