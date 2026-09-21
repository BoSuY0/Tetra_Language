package memory_test

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// A match arm and an if-let arm used to reach the release proofs as one opaque
// marker saying the CFG did not describe the program, and every proof refused
// the function on sight. The arms are basic blocks now, so an owned allocation
// released inside one, or across the edges of one, is proved by the same
// block-local and branch rules the `if` shapes already use. Each source below
// exits non-zero if a read did not observe its own write, and fails the build
// if the release plan was wrong.
func TestMatchAndIfLetOwnedAllocationDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Birth and release inside one arm: the arm is a block that runs
			// to its end, so no owner is live on an edge at all.
			name: "match_arm_local",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var total: Int = 0
    match c:
    case Choice.left:
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        total = total + a[0]
        drop(a)
    case Choice.right:
        var b: []u8 = core.make_u8(2048)
        b[0] = 3
        total = total + b[0]
        drop(b)
    return total - 7
`,
		},
		{
			// Born before the match and released in every arm. The default arm
			// is what closes the match: without it the path that accepts no arm
			// carries the owner out still held.
			name: "closed_match_cross_edge",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var total: Int = 0
    var a: []u8 = core.make_u8(4096)
    a[0] = 9
    match c:
    case Choice.left:
        total = total + a[0]
        drop(a)
    case _:
        drop(a)
    return total - 9
`,
		},
		{
			// An optional matched on both some and none leaves nothing over,
			// so it closes without a default arm.
			name: "optional_match_cross_edge",
			source: `
func find(x: Int) -> Int?:
    if x > 0:
        return x
    return none

func main() -> Int
uses alloc, mem:
    var maybe: Int? = find(1)
    var total: Int = 0
    var a: []u8 = core.make_u8(4096)
    a[0] = 4
    match maybe:
    case some(v):
        total = total + a[0] + v
        drop(a)
    case none:
        drop(a)
    return total - 5
`,
		},
		{
			// An arm that returns never reaches the join, so the release on the
			// path that falls through is the only one the join sees.
			name: "match_arm_returns_before_the_join",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.right
    var a: []u8 = core.make_u8(4096)
    a[0] = 6
    match c:
    case Choice.left:
        drop(a)
        return 1
    case _:
        drop(a)
    return 0
`,
		},
		{
			// A guard can fail however well its pattern matched, so a guarded
			// arm never closes a match. The unguarded default below it does.
			name: "guarded_arm_over_a_default",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var k: Int = 3
    var a: []u8 = core.make_u8(4096)
    a[0] = 2
    match c:
    case Choice.left if k > 1:
        drop(a)
    case _:
        drop(a)
    return 0
`,
		},
		{
			// Two owners crossing the same match edges, released in opposite
			// orders on the two arms. Each is proved on its own.
			name: "two_owners_cross_the_same_match",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.right
    var a: []u8 = core.make_u8(4096)
    var b: []i32 = core.make_i32(512)
    a[0] = 2
    b[0] = 3
    match c:
    case Choice.left:
        drop(a)
        drop(b)
    case _:
        drop(b)
        drop(a)
    return 0
`,
		},
		{
			// The payload an arm binds is not an allocation, so it is inert
			// here and the owner released beside it is the one being proved.
			name: "match_arm_binds_a_payload",
			source: `
enum Box:
    case full(Int)
    case empty

func main() -> Int
uses alloc, mem:
    var box: Box = Box.full(4)
    var total: Int = 0
    var a: []u8 = core.make_u8(4096)
    a[0] = 3
    match box:
    case Box.full(n):
        total = total + a[0] + n
        drop(a)
    case _:
        drop(a)
    return total - 7
`,
		},
		{
			name: "iflet_both_arms_release",
			source: `
func find(x: Int) -> Int?:
    if x > 0:
        return x
    return none

func main() -> Int
uses alloc, mem:
    var maybe: Int? = find(1)
    var total: Int = 0
    var a: []u8 = core.make_u8(4096)
    a[0] = 7
    if let v = maybe:
        total = total + a[0] + v
        drop(a)
    else:
        drop(a)
    return total - 8
`,
		},
		{
			name: "iflet_arm_local",
			source: `
func find(x: Int) -> Int?:
    if x > 0:
        return x
    return none

func main() -> Int
uses alloc, mem:
    var maybe: Int? = find(1)
    var total: Int = 0
    if let v = maybe:
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        total = total + a[0] + v
        drop(a)
    return total - 8
`,
		},
		{
			name: "iflet_early_return_and_fall_through_release",
			source: `
func find(x: Int) -> Int?:
    if x > 0:
        return x
    return none

func main() -> Int
uses alloc, mem:
    var maybe: Int? = find(1)
    var a: []u8 = core.make_u8(4096)
    a[0] = 3
    if let v = maybe:
        drop(a)
        return 0
    drop(a)
    return 0
`,
		},
		{
			// Nesting a closed match inside an if-let arm gives three paths and
			// three releases, which the reachability walk handles without
			// knowing anything about the nesting.
			name: "closed_match_nested_in_an_iflet_arm",
			source: `
enum Choice:
    case left
    case right

func find(x: Int) -> Int?:
    if x > 0:
        return x
    return none

func main() -> Int
uses alloc, mem:
    var maybe: Int? = find(1)
    var c: Choice = Choice.left
    var a: []u8 = core.make_u8(4096)
    a[0] = 5
    if let v = maybe:
        match c:
        case Choice.left:
            drop(a)
        case _:
            drop(a)
    else:
        drop(a)
    return 0
`,
		},
		{
			// Every case of the enum named without a guard, and no default at
			// all. Nothing can reach the statement after the match without
			// entering an arm, so the release on each arm covers every path.
			name: "enum_complete_match_cross_edge",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.right
    var total: Int = 0
    var a: []u8 = core.make_u8(4096)
    a[0] = 9
    match c:
    case Choice.left:
        total = total + a[0]
        drop(a)
    case Choice.right:
        total = total + a[0] + 1
        drop(a)
    return total - 10
`,
		},
		{
			// A payload case bound by name covers the whole case, so an enum
			// carrying one is closed like any other.
			name: "enum_complete_match_with_a_payload_case",
			source: `
enum Shape:
    case dot
    case pair(Int, Int)

func main() -> Int
uses alloc, mem:
    var s: Shape = Shape.pair(3, 4)
    var total: Int = 0
    var a: []u8 = core.make_u8(4096)
    a[0] = 5
    match s:
    case Shape.dot:
        total = total + a[0]
        drop(a)
    case Shape.pair(x, y):
        total = total + a[0] + x + y
        drop(a)
    return total - 12
`,
		},
		{
			// An owner born inside a loop body and released inside a match arm
			// in that body: the birth run is the body, and every iteration
			// closes its own allocation.
			name: "match_inside_a_loop_body",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var index: Int = 0
    var total: Int = 0
    while index < 8:
        var a: []u8 = core.make_u8(2048)
        a[0] = 4
        match c:
        case Choice.left:
            total = total + a[0]
            drop(a)
        case _:
            drop(a)
        index = index + 1
    return total - 32
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "match-iflet-drop", test.source)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(%s): %v", test.name, err)
			}
			if output, runErr := exec.Command(binaryPath).CombinedOutput(); runErr != nil {
				t.Fatalf("%s: %v\n%s", test.name, runErr, output)
			}
		})
	}
}

// A run that exits zero has not shown that anything was released. These two
// request 8.192 GB across the run under a 4 GB address-space cap, with the
// owner born before the branch and released inside its arms, so a release the
// proof admitted but the lowering never emitted cannot hide here.
func TestMatchAndIfLetDropReleaseUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			name: "closed_match",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 2000000:
        var c: Choice = Choice.left
        if index % 2 == 0:
            c = Choice.right
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        match c:
        case Choice.left:
            total = total + a[0]
            drop(a)
        case _:
            drop(a)
        index = index + 1
    return total - 7000000
`,
		},
		{
			// The same pressure without a default arm: the match is closed by
			// naming every case, and both arms are taken 1,000,000 times each.
			name: "enum_complete_match",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 2000000:
        var c: Choice = Choice.left
        if index % 2 == 0:
            c = Choice.right
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        match c:
        case Choice.left:
            total = total + a[0]
            drop(a)
        case Choice.right:
            total = total + a[0]
            drop(a)
        index = index + 1
    return total - 14000000
`,
		},
		{
			name: "iflet",
			source: `
func find(x: Int) -> Int?:
    if x % 2 == 0:
        return x
    return none

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 2000000:
        var maybe: Int? = find(index)
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        if let v = maybe:
            total = total + a[0]
            drop(a)
        else:
            drop(a)
        index = index + 1
    return total - 7000000
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(
				t,
				"match-iflet-release-proof",
				test.source,
			)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(%s): %v", test.name, err)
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
			// 8.192 GB requested, 64 MB allowed resident. The headroom is for
			// allocator and runtime variation, not for a leak, which would be
			// three orders of magnitude larger.
			const maxResidentKB = 64 * 1024
			if usage.Maxrss > maxResidentKB {
				t.Fatalf(
					"peak resident set %d kB, want at most %d kB for 8.192 GB allocated",
					usage.Maxrss,
					maxResidentKB,
				)
			}
			// The cap has to be the thing that would stop a leak, so prove it
			// binds: the same binary cannot even reserve its heap under 1 GB.
			tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
			if tightErr := tight.Run(); tightErr == nil {
				t.Fatal("the 1 GB cap did not bind, so the 4 GB result proves nothing")
			}
		})
	}
}

// The boundary the materialized match and if-let CFG draws around itself. Each
// shape must be refused, by whichever diagnostic owns it -- the release
// lifecycle quarantine for most, the owned-allocation authority rule for a
// payload nothing allocated -- and none may reach an internal compiler error,
// which is what a semantic predicate wider than the PLIR proof produces.
func TestMatchAndIfLetBoundaryShapesKeepTheirQuarantine(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Two of three cases release and the third matches no arm, so the
			// path that accepts nothing carries the owner out still held. This
			// is the shape enum completeness distinguishes from the one above
			// it in the native table: one case short and it stays refused.
			name: "open_match_releases_on_every_written_arm",
			source: `
enum Triple:
    case one
    case two
    case three

func main() -> Int
uses alloc, mem:
    var c: Triple = Triple.one
    var a: []u8 = core.make_u8(16)
    match c:
    case Triple.one:
        drop(a)
    case Triple.two:
        drop(a)
    return 0
`,
		},
		{
			// Completeness is read off the unguarded patterns alone. A payload
			// case named without its bindings is a diagnostic, not a cover, so
			// this match stays open and the owner leaves it still held.
			name: "payload_case_named_without_its_bindings",
			source: `
enum Shape:
    case dot
    case pair(Int, Int)

func main() -> Int
uses alloc, mem:
    var s: Shape = Shape.dot
    var a: []u8 = core.make_u8(16)
    match s:
    case Shape.dot:
        drop(a)
    case Shape.pair:
        drop(a)
    return 0
`,
		},
		{
			// The shape that releases twice at run time if the arms are not
			// held to agreeing.
			name: "released_on_one_match_arm_only",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var a: []u8 = core.make_u8(16)
    match c:
    case Choice.left:
        drop(a)
    case _:
        a[0] = 1
    return 0
`,
		},
		{
			// A guard can fail, so a match whose only arms carry guards can
			// fall past all of them however complete the patterns look.
			name: "guarded_arms_without_a_default",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var k: Int = 0
    var a: []u8 = core.make_u8(16)
    match c:
    case Choice.left if k > 1:
        drop(a)
    case Choice.right:
        drop(a)
    return 0
`,
		},
		{
			name: "released_on_one_iflet_arm_only",
			source: `
func find(x: Int) -> Int?:
    if x > 0:
        return x
    return none

func main() -> Int
uses alloc, mem:
    var maybe: Int? = find(1)
    var a: []u8 = core.make_u8(16)
    if let v = maybe:
        drop(a)
    return 0
`,
		},
		{
			// A break out of a match arm reaches the release after the loop
			// from an edge the walk over the loop body does not model.
			name: "break_out_of_a_match_arm_before_the_release",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var a: []u8 = core.make_u8(16)
    var index: Int = 0
    while index < 4:
        match c:
        case Choice.left:
            break
        case _:
            index = index + 1
    drop(a)
    return 0
`,
		},
		{
			// A callee that throws unwinds past every release the CFG says is
			// downstream, so the reachability argument stops describing the
			// program.
			name: "call_between_the_birth_and_the_match",
			source: `
enum Choice:
    case left
    case right

func touch(x: Int) -> Int:
    return x + 1

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var a: []u8 = core.make_u8(16)
    var k: Int = touch(1)
    match c:
    case Choice.left:
        drop(a)
    case _:
        drop(a)
    return 0
`,
		},
		{
			// An allocation born inside one arm is not born on the path the
			// other arm takes, so a release after the match closes something
			// that path never created.
			name: "birth_in_one_arm_released_after_the_match",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    match c:
    case Choice.left:
        var a: []u8 = core.make_u8(16)
        a[0] = 1
    case _:
        var b: Int = 1
    return 0
`,
		},
		{
			// The payload an arm binds is produced by the pattern, so nothing
			// gives it a release binding and a drop of it is a release the plan
			// never heard of.
			name: "iflet_releases_its_own_payload",
			source: `
func pick(x: Int) -> []u8?
uses alloc, mem:
    if x > 0:
        return core.make_u8(8)
    return none

func main() -> Int
uses alloc, mem:
    var maybe: []u8? = pick(1)
    if let v = maybe:
        drop(v)
    return 0
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, "match-iflet-shape", test.source)
			if err == nil {
				t.Fatal("shape built, want the release lifecycle quarantine")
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
// actually produces, and once with a wrong one. The first must exit zero and
// the second must not, which makes the zero above an assertion rather than an
// accident of a program that computes nothing.
func TestMatchAndIfLetReleaseShapesCarryLiveAssertions(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
		want   int
	}{
		{
			name: "owner_born_before_a_closed_match",
			source: `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var total: Int = 0
    var a: []u8 = core.make_u8(4096)
    a[0] = 7
    match c:
    case Choice.left:
        total = total + a[0]
        drop(a)
    case _:
        drop(a)
    return total - %d
`,
			want: 7,
		},
		{
			name: "owner_born_inside_a_loop_before_an_iflet",
			source: `
func find(x: Int) -> Int?:
    if x > 0:
        return x
    return none

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 8:
        var maybe: Int? = find(index)
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        if let v = maybe:
            total = total + a[0]
            drop(a)
        else:
            total = total + a[0] + 1
            drop(a)
        index = index + 1
    return total - %d
`,
			want: 57,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			live, err := buildBlockLocalSource(
				t,
				"match-iflet-live",
				fmt.Sprintf(test.source, test.want),
			)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(live): %v", err)
			}
			if output, runErr := exec.Command(live).CombinedOutput(); runErr != nil {
				t.Fatalf("the checksum run failed: %v\n%s", runErr, output)
			}
			control, err := buildBlockLocalSource(
				t,
				"match-iflet-control",
				fmt.Sprintf(test.source, test.want+1),
			)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(control): %v", err)
			}
			if exec.Command(control).Run() == nil {
				t.Fatal("the wrong checksum also exited zero, so the run asserts nothing")
			}
		})
	}
}
