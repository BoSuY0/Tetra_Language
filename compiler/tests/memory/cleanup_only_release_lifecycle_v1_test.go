package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// Allocate a buffer and simply let it go out of scope. No `drop`, no `free`,
// nothing to release -- the most ordinary program anyone writes, and until this
// slice the v2 lane compiled it only while the body was straight-line. One
// `if`, one `while`, one `for` anywhere in the function was enough to
// quarantine it as unsupported control flow.
//
// The refusal was a gap rather than a decision. Every release proof before this
// one starts from a drop operation and argues about where it sits, so a
// function with no drop reached each of their "never released" arms in turn.
// The release was never missing: PLIR's cleanup plan walks the body and emits
// an owned action at every edge that leaves an owner's scope, which for an
// owner born at the top level of the body is exactly the function's returns and
// throws. The proof added with these tests matches those two lists against each
// other, one exit at a time.
//
// These are the shapes that unlocks, compiled and run, the pressure test that
// shows the planned release actually runs, and the shapes beside them that
// stay refused.

func TestCleanupOnlyReleaseRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The archetype: an owner, an `if`, one exit.
			name: "an_owner_read_inside_a_branch",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    return total - 7
`,
		},
		{
			// Two exits, so the plan holds two actions for one owner and the
			// lowering sees two terminal uses of one binding. Exactly one of
			// them runs, which is the claim the proof checks by position.
			name: "two_exits_each_carrying_the_release",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    if flag:
        return xs[0] - 7
    return 1
`,
		},
		{
			// A loop reads the owner an unknown number of times and leaves it
			// where it was. The owner is born before the header, so the
			// backedge crosses it and no allocation is stranded.
			name: "an_owner_read_by_a_while_loop",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var i: Int = 0
    var total: Int = 0
    while i < 2:
        total = total + xs[0]
        i = i + 1
    return total - 14
`,
		},
		{
			// Iterating the owner, which the previous slice made provable for
			// an explicit release and which needs no further argument here:
			// the view the loop borrows dies at the end of it, well before any
			// exit.
			name: "an_owner_iterated_by_a_range_loop",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    for v in xs:
        total = total + v
    return total - 7
`,
		},
		{
			// Two owners at once. Each exit carries an action for each of
			// them, and the proof asks the question once per binding.
			name: "two_owners_across_one_branch",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    var ys: []u8 = core.make_u8(4)
    xs[0] = 3
    ys[0] = 4
    var total: Int = 0
    if flag:
        total = xs[0] + ys[0]
    return total - 7
`,
		},
		{
			// A match is a branch with more arms, and nothing about the
			// argument counts them.
			name: "an_owner_read_inside_a_match_arm",
			source: `
func main() -> Int
uses alloc, mem:
    var k: Int = 1
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    match k:
    case 1:
        total = total + xs[0]
    case _:
        total = 0
    return total - 7
`,
		},
		{
			// A branch nested inside a loop, with the owner read at the
			// bottom of both. Neither construct is special to the proof: what
			// it reads is the exit list, and there is still one exit.
			name: "a_branch_nested_in_a_loop",
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32(4)
    xs[0] = 5
    xs[1] = 6
    var i: Int = 0
    var total: Int = 0
    while i < 4:
        if i < 2:
            total = total + xs[0]
        else:
            total = total + xs[1]
        i = i + 1
    return total - 22
`,
		},
		{
			// An element write is as admissible as an element read: both name
			// the owner and one index, and the element type is a scalar, so
			// neither obtains an alias into the buffer.
			name: "an_element_written_inside_a_branch",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u16 = core.make_u16(4)
    if flag:
        xs[2] = 9
    return xs[2] - 9
`,
		},
		{
			// A call between the birth and the exits. It cannot unwind past
			// the planned release, because the checker refuses a call to a
			// throwing function unless it is written under `try` or `catch`.
			name: "a_call_between_the_birth_and_the_exit",
			source: `
func twice(n: Int) -> Int:
    return n + n

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = twice(xs[0])
    return total - 14
`,
		},
		{
			// The owner itself handed to a callee. Only a `consume` parameter
			// retires an owner, and only a `consume` parameter makes a callee
			// free one, so a borrowing call leaves the plan the sole claimant.
			name: "a_call_that_borrows_the_owner",
			source: `
func total_of(xs: []u8) -> Int:
    return xs[0] + xs[1]

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    xs[1] = 7
    var total: Int = 0
    if flag:
        total = total_of(xs)
    return total - 14
`,
		},
		{
			// A function that validates before it allocates. The early exit is
			// an exit with no owner alive at it, and the plan rightly holds no
			// action there -- which the proof has to allow rather than read as
			// a leak.
			name: "an_exit_above_the_birth",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = false
    if flag:
        return 1
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    return xs[0] - 7
`,
		},
		{
			// A catch draws both of its edges into the CFG, so the throw it
			// covers reaches the next statement instead of leaving the frame.
			name: "a_catch_covered_call_beside_an_owner",
			source: `
enum ReadError:
    case eof

func risky(flag: Bool) -> Int throws ReadError:
    if flag:
        return 7
    throw ReadError.eof

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    let n: Int = catch risky(flag):
    case ReadError.eof:
        0
    return n + total - 14
`,
		},
		{
			// The four corpus microservices that motivated the slice are this
			// shape: fill a buffer, sum it with a range loop, choose an exit.
			// Both exits free the owner.
			name: "the_corpus_microservice_shape",
			source: `
func main() -> Int
uses alloc, mem:
    var nums: []i32 = core.make_i32(4)
    nums[0] = 4
    nums[1] = 8
    nums[2] = 12
    nums[3] = 18
    var total: Int = 0
    for n in nums:
        total = total + n
    if total == 42:
        return 0
    return total
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "cleanup-only", test.source)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(%s): %v", test.name, err)
			}
			output, runErr := exec.Command(binaryPath).CombinedOutput()
			if runErr != nil {
				t.Fatalf("%s: %v\n%s", test.name, runErr, output)
			}
		})
	}
}

// The programs above prove the compiler accepts the shape. Nothing in them
// proves the release the cleanup plan promised actually runs, because a leak of
// one buffer is invisible.
//
// This one makes it visible. A helper allocates 4096 bytes, branches, and
// returns; nothing in it says `drop`. Two million calls request 8.192 GB in
// total, and the address space is capped at 4 GB. If the planned release did
// not run, the program could not finish -- and the tight run below shows the
// cap is really applied, so finishing means the memory came back.
func TestCleanupOnlyReleaseUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "cleanup-only-proof", `
func step(n: Int) -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(4096)
    a[0] = 1
    if n > 0:
        return a[0] - 1
    return 0

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 2000000:
        total = total + step(i)
        i = i + 1
    return total
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(cleanup-only pressure): %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			("2000000 calls allocating 4096 bytes and never dropping them, " +
				"under a 4 GB cap: %v\n%s"),
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	// 8.192 GB requested, 64 MB allowed resident. The headroom is for
	// allocator and runtime variation, not for a leak, which would be three
	// orders of magnitude larger.
	const maxResidentKB = 64 * 1024
	if usage.Maxrss > maxResidentKB {
		t.Fatalf(
			"peak resident set %d kB, want at most %d kB for 8.192 GB allocated",
			usage.Maxrss,
			maxResidentKB,
		)
	}
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB cap did not bind, so the 4 GB result proves nothing")
	}
}

// The same measurement again with a call standing between the birth and the
// exits, because that is the whole of what this slice added and a call is
// exactly where a release could go missing: the callee could have taken the
// buffer, or the plan could have decided it had.
//
// The helper borrows the owner and returns a scalar. Two million calls request
// the same 8.192 GB under the same 4 GB cap.
func TestCleanupOnlyReleaseWithACallUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "cleanup-only-call-proof", `
func first_of(xs: []u8) -> Int:
    return xs[0]

func step(n: Int) -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(4096)
    a[0] = 1
    if n > 0:
        return first_of(a) - 1
    return 0

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 2000000:
        total = total + step(i)
        i = i + 1
    return total
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(cleanup-only call pressure): %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			("2000000 calls allocating 4096 bytes, handing each to a callee " +
				"and never dropping them, under a 4 GB cap: %v\n%s"),
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	const maxResidentKB = 64 * 1024
	if usage.Maxrss > maxResidentKB {
		t.Fatalf(
			"peak resident set %d kB, want at most %d kB for 8.192 GB allocated",
			usage.Maxrss,
			maxResidentKB,
		)
	}
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB cap did not bind, so the 4 GB result proves nothing")
	}
}

// The sixteenth slice's shape under pressure: the frame hands its owner to a
// call, holds the struct that comes back, branches on a value read out of it,
// and never drops anything. The release still belongs to this frame -- a plain
// owned allocation slice parameter is not consuming -- so the plan must free
// the allocation at both exits and exactly once.
//
// 2,000,000 passes at 4096 bytes is 8.192 GB requested under a 4 GB cap. A
// release that did not happen cannot fit; a release that happened twice would
// not exit zero.
func TestCleanupOnlyReceivedAggregateUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"cleanup-only-received-aggregate-proof",
		`
struct Box:
    value: []u8

func wrap(value: []u8) -> Box:
    return Box(value: value)

func step(n: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 1
    let box: Box = wrap(raw)
    let total: Int = box.value[0]
    if total == 1:
        return 1
    return 0

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 2000000:
        total = total + step(i)
        i = i + 1
    return total - 2000000
`,
	)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(received aggregate pressure): %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			("2000000 frames allocating 4096 bytes, handing each into a " +
				"struct they only read, under a 4 GB cap: %v\n%s"),
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	const maxResidentKB = 64 * 1024
	if usage.Maxrss > maxResidentKB {
		t.Fatalf(
			"peak resident set %d kB, want at most %d kB for 8.192 GB allocated",
			usage.Maxrss,
			maxResidentKB,
		)
	}
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB cap did not bind, so the 4 GB result proves nothing")
	}
}

// The carve-out is narrow on purpose, and each of these is outside it for its
// own reason. A shape that starts compiling should move up to the table above
// with the argument that made it provable, not be deleted from here.
func TestCleanupOnlyShapesKeepTheirQuarantine(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The struct is built in this frame out of an allocation born in
			// this frame, and the frame branches. On the canonical release
			// lane the plan frees the allocation at the return and the caller
			// reads freed memory -- the measured segmentation fault the
			// aggregate quarantine exists for. Receiving a struct is what the
			// sixteenth slice admits; building one is not.
			name: "a_struct_built_in_this_frame_beside_a_branch",
			source: `
struct Box:
    value: []u8

func build(flag: Bool) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let box: Box = Box(value: raw)
    if flag:
        return box
    return box

func main() -> Int
uses alloc, mem:
    let box: Box = build(true)
    return box.value[0] - 7
`,
		},
		{
			// The struct is received, but then leaves the frame. The plan
			// frees the allocation at this frame's exits while the alias
			// travels out in the struct, which is one claimant too many.
			name: "a_received_struct_returned_from_one_arm",
			source: `
struct Box:
    value: []u8

func wrap(value: []u8) -> Box:
    return Box(value: value)

func build(flag: Bool) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let box: Box = wrap(raw)
    if flag:
        return box
    return box

func main() -> Int
uses alloc, mem:
    let box: Box = build(true)
    return box.value[0] - 7
`,
		},
		{
			// The owner is born inside the loop body, so its scope ends at a
			// block edge rather than at a function exit and the plan frees it
			// per iteration. That is a different argument from the one this
			// proof makes and is the next slice's, not this one's.
			name: "an_owner_born_inside_a_loop_body",
			source: `
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 4:
        var a: []u8 = core.make_u8(4)
        a[0] = 1
        total = total + a[0]
        i = i + 1
    return total - 4
`,
		},
		{
			// The owner leaves through one arm and not the other, so one exit
			// must free it and the other must not. That is precisely the
			// disagreement this carve-out exists to avoid adjudicating.
			name: "an_owner_returned_from_one_arm",
			source: `
func build(flag: Bool) -> []u8
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    if flag:
        return xs
    return xs

func main() -> Int
uses alloc, mem:
    var xs: []u8 = build(true)
    var first: Int = xs[0]
    drop(xs)
    return first - 7
`,
		},
		{
			// One explicit release beside one planned release. Both are sound
			// on their own; their interaction in a single frame has not been
			// measured, and the first `drop` statement takes the function out
			// of the carve-out entirely.
			name: "an_explicit_drop_beside_a_planned_one",
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    var ys: []u8 = core.make_u8(4)
    xs[0] = 7
    ys[0] = 7
    var total: Int = 0
    if flag:
        total = xs[0] + ys[0]
    drop(ys)
    return total - 14
`,
		},
		{
			// A `try` does leave this frame, on an edge the cleanup plan
			// records as its own rather than as one of the function's exits.
			// It is the one call shape the fourteenth slice does not admit.
			name: "a_try_that_can_unwind_past_the_plan",
			source: `
enum ReadError:
    case eof

func risky(flag: Bool) -> Int throws ReadError:
    if flag:
        return 7
    throw ReadError.eof

func thrown(flag: Bool) -> Int throws ReadError
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    let n: Int = try risky(flag)
    return n + total - 14

func main() -> Int
uses alloc, mem:
    let v: Int = catch thrown(true):
    case ReadError.eof:
        1
    return v
`,
		},
		{
			// A call through a function value. Its callee is not named on the
			// PLIR operation, and the cleanup plan reads a callee's parameter
			// ownership to decide whether an argument was consumed.
			name: "a_call_through_a_function_value",
			source: `
func twice(n: Int) -> Int:
    return n + n

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let f: fn(Int) -> Int = twice
    var total: Int = 0
    if flag:
        total = f(xs[0])
    return total - 14
`,
		},
		{
			// A call in a short-circuit operand runs conditionally, and the
			// cleanup plan's transfer walk is structural: it would retire the
			// owner on a path the program never takes.
			name: "a_call_in_a_short_circuit_operand",
			source: `
func dispose(value: consume []u8) -> Bool
uses mem:
    drop(value)
    return true

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = xs[0]
    let released: Bool = false && dispose(xs)
    return total - 7
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, "cleanup-only-refused", test.source)
			if err == nil {
				t.Fatal("shape built, want a release diagnostic")
			}
			if !strings.Contains(err.Error(), "release") &&
				!strings.Contains(err.Error(), "control flow") {
				t.Fatalf("diagnostic = %v, want it to name the release lifecycle", err)
			}
		})
	}
}

// Every program in the first table exits zero, which only says the compiler
// produced something. These pairs say the something is right: each writes a
// value through the owner and reads it back across the control flow, and the
// wrong half of the pair is the same program with one digit changed, so a
// harness that ignored the exit code would pass both.
func TestCleanupOnlyShapesCarryLiveAssertions(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
		wantOK bool
	}{
		{
			name:   "a_branch_read_sees_the_write",
			wantOK: true,
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[3] = 21
    var total: Int = 0
    if flag:
        total = total + xs[3]
    return total - 21
`,
		},
		{
			name:   "a_branch_read_sees_the_wrong_value",
			wantOK: false,
			source: `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[3] = 21
    var total: Int = 0
    if flag:
        total = total + xs[3]
    return total - 20
`,
		},
		{
			name:   "a_callee_reads_the_owner_the_caller_wrote",
			wantOK: true,
			source: `
func total_of(xs: []u8) -> Int:
    return xs[0] + xs[1]

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 9
    xs[1] = 12
    var total: Int = 0
    if flag:
        total = total_of(xs)
    return total - 21
`,
		},
		{
			name:   "a_callee_read_compared_against_the_wrong_total",
			wantOK: false,
			source: `
func total_of(xs: []u8) -> Int:
    return xs[0] + xs[1]

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 9
    xs[1] = 12
    var total: Int = 0
    if flag:
        total = total_of(xs)
    return total - 20
`,
		},
		{
			name:   "a_loop_sums_every_element",
			wantOK: true,
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32(4)
    xs[0] = 1
    xs[1] = 2
    xs[2] = 3
    xs[3] = 4
    var total: Int = 0
    for v in xs:
        total = total + v
    return total - 10
`,
		},
		{
			name:   "a_loop_sum_compared_against_the_wrong_total",
			wantOK: false,
			source: `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32(4)
    xs[0] = 1
    xs[1] = 2
    xs[2] = 3
    xs[3] = 4
    var total: Int = 0
    for v in xs:
        total = total + v
    return total - 11
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "cleanup-only-live", test.source)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(%s): %v", test.name, err)
			}
			runErr := exec.Command(binaryPath).Run()
			if test.wantOK && runErr != nil {
				t.Fatalf("%s exited non-zero: %v", test.name, runErr)
			}
			if !test.wantOK && runErr == nil {
				t.Fatalf("%s exited zero, so the assertion is not live", test.name)
			}
		})
	}
}
