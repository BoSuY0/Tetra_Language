package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// A catch expression was the last construct the release proofs saw as one
// opaque marker, so any function containing one was refused on sight -- an
// owned allocation could not share a function with `let n = catch f(): ...` at
// all. Its CFG is materialized now: the call block goes to the join when the
// callee returns and to the first arm test when it throws, and both of those
// are edges the proofs walk.
//
// This is also the first slice that lets a *call* sit between a birth and its
// release. The rule it rests on is narrow: the callee's throw is handled here,
// and the CFG says so.
//
// catchThrowerSource is the throwing function and its error enum, written once
// so every source below can put a catch over it. `risky(true)` returns and
// `risky(false)` throws, which is how each test picks the path it is about.
const catchThrowerSource = `
enum ReadError:
    case eof
    case busy

func risky(flag: Bool) -> Int throws ReadError:
    if flag:
        return 16
    throw ReadError.eof
`

func TestCatchExpressionOwnedAllocationDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The catch runs before the birth, so the allocation, the write,
			// the read and the release all sit in the join -- one basic block,
			// which is the block-local shape.
			name: "exhaustive_catch_before_the_birth",
			source: catchThrowerSource + `
func main() -> Int
uses alloc, mem:
    let n: Int = catch risky(true):
    case ReadError.eof:
        32
    case ReadError.busy:
        48
    var a: []u8 = core.make_u8(n)
    a[0] = 7
    let seen: Int = a[0]
    drop(a)
    return (seen - 7) + (n - 16)
`,
		},
		{
			// The catch sits between the birth and the release, so the owner is
			// live across the call and every path through it -- the callee
			// returning, the callee throwing -- reaches the one release.
			name: "exhaustive_catch_between_birth_and_release",
			source: catchThrowerSource + `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = catch risky(true):
    case ReadError.eof:
        32
    case ReadError.busy:
        48
    let seen: Int = a[0]
    drop(a)
    return (seen - 7) + (n - 16)
`,
		},
		{
			// The same shape with the error path taken, which is the one that
			// exists only because the catch is there. The release still runs.
			name: "the_error_path_reaches_the_release",
			source: catchThrowerSource + `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = catch risky(false):
    case ReadError.eof:
        32
    case ReadError.busy:
        48
    let seen: Int = a[0]
    drop(a)
    return (seen - 7) + (n - 32)
`,
		},
		{
			// A default arm closes a catch the same way it closes a match.
			name: "a_default_arm_closes_the_catch",
			source: catchThrowerSource + `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = catch risky(false):
    case _:
        32
    let seen: Int = a[0]
    drop(a)
    return (seen - 7) + (n - 32)
`,
		},
		{
			// An arm may read the owner through an element path: that produces
			// a byte, not the buffer, so nothing escapes the release below.
			name: "an_arm_reads_the_owner_through_an_element",
			source: catchThrowerSource + `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = catch risky(false):
    case _:
        a[0]
    drop(a)
    return n - 7
`,
		},
		{
			// A guard on the error path, with an unguarded arm below it to
			// close the catch.
			name: "a_guarded_arm_above_an_unguarded_one",
			source: catchThrowerSource + `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = catch risky(false):
    case ReadError.eof if a[0] == 7:
        11
    case _:
        22
    let seen: Int = a[0]
    drop(a)
    return (seen - 7) + (n - 11)
`,
		},
		{
			// A whole owner lifecycle inside a loop body, with the catch in the
			// middle of it: the birth, the catch and the release repeat.
			name: "a_catch_inside_a_loop_body",
			source: catchThrowerSource + `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 3:
        var a: []u8 = core.make_u8(64)
        a[0] = 4
        let n: Int = catch risky(false):
        case _:
            1
        total = total + a[0] + n
        drop(a)
        index = index + 1
    return total - 15
`,
		},
		{
			// Two catches with one owner live across both, which is what makes
			// the rule a property of each call's own block rather than of the
			// function.
			name: "two_catches_with_one_owner_live_across_both",
			source: catchThrowerSource + `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = catch risky(false):
    case _:
        1
    a[1] = 9
    let m: Int = catch risky(true):
    case _:
        2
    let seen: Int = a[0] + a[1]
    drop(a)
    return (seen - 16) + (n - 1) + (m - 16)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "catch-release", test.source)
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

// A release the proof placed wrongly is still a release the program performs,
// so the shapes above would pass whether or not the allocation actually goes
// back. This one cannot: it asks for 8.192 GB through the catch's *error* path
// in a loop body under a 4 GB address-space cap. It exits zero only if every
// iteration returns its buffer, and the second run proves the cap is the thing
// that would have stopped a leak.
func TestCatchExpressionDropReleaseUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "catch-release-proof", catchThrowerSource+`
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 2000000:
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        let step: Int = catch risky(false):
        case ReadError.eof:
            1
        case ReadError.busy:
            1
        total = total + a[0]
        drop(a)
        index = index + step
    return total - 14000000
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(catch pressure): %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 iterations of 4096 bytes through the error path under a 4 GB cap: %v\n%s",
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

// The widening admits one call in one position, and these are the shapes just
// outside it. Each must still reach a diagnostic -- a refusal from the
// ownership checker or the release lifecycle quarantine -- and none of them may
// reach an internal compiler error, which is what a carve-out that admits more
// than its verifier can prove looks like from here.
func TestCatchExpressionShapesKeepTheirQuarantine(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The whole point of the rule: a bare call is covered by nothing,
			// so it may still throw past the release below it. The `if` is
			// what puts this function on the quarantine path at all -- a
			// function with no control flow needs none of these proofs, and a
			// call inside one has always been fine.
			name: "a_bare_call_between_the_birth_and_the_release",
			source: `
func helper(x: Int) -> Int:
    return x + 1

func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = helper(3)
    a[1] = 9
    drop(a)
    if n == 4:
        return 0
    return 1
`,
		},
		{
			// Handing the bare owner to an arm's call passes it on unchanged,
			// and the callee may hold it past the release.
			name: "an_arm_hands_the_owner_to_a_call",
			source: catchThrowerSource + `
func sink(buf: []u8) -> Int:
    return buf[0]

func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = catch risky(false):
    case _:
        sink(a)
    drop(a)
    return n - 7
`,
		},
		{
			// A catch nested inside a match arm is control flow inside control
			// flow: not unsound, only unmeasured, and this slice measured one
			// level.
			name: "a_catch_nested_inside_a_match_arm",
			source: catchThrowerSource + `
enum Kind:
    case small
    case big

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        catch risky(true):
        case _:
            5
    case Kind.big:
        9
    drop(a)
    return n - 16
`,
		},
		{
			// The owner is born on the arms, so there are two allocations for
			// one binding and no single place to plan the release.
			name: "the_owner_is_born_on_the_arms",
			source: catchThrowerSource + `
func risky_buf(flag: Bool) -> []u8 throws ReadError
uses alloc, mem:
    if flag:
        return core.make_u8(32)
    throw ReadError.eof

func main() -> Int
uses alloc, mem:
    let a: []u8 = catch risky_buf(true):
    case _:
        core.make_u8(64)
    drop(a)
    return 0
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, "catch-shape", test.source)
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
// non-zero. Each source below is compiled twice: once with the value the run
// actually produces, and once with a wrong one. The first must exit zero and
// the second must not, which makes the zero above an assertion rather than an
// accident of a program that computes nothing.
func TestCatchExpressionReleaseShapesCarryLiveAssertions(t *testing.T) {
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
			name: "block_local_after_the_catch",
			template: catchThrowerSource + `
func main() -> Int
uses alloc, mem:
    let n: Int = catch risky(true):
    case _:
        32
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let seen: Int = a[0] + n
    drop(a)
    return seen - EXPECTED
`,
			right: "23",
			wrong: "39",
		},
		{
			name: "branch_diamond_across_the_error_path",
			template: catchThrowerSource + `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 5
    let n: Int = catch risky(false):
    case ReadError.eof:
        32
    case ReadError.busy:
        48
    let seen: Int = a[0] + n
    drop(a)
    return seen - EXPECTED
`,
			right: "37",
			wrong: "53",
		},
	} {
		for _, run := range []struct {
			label    string
			value    string
			wantZero bool
		}{
			{label: "right", value: test.right, wantZero: true},
			{label: "wrong", value: test.wrong, wantZero: false},
		} {
			t.Run(test.name+"/"+run.label, func(t *testing.T) {
				source := strings.ReplaceAll(test.template, "EXPECTED", run.value)
				binaryPath, err := buildBlockLocalSource(t, "catch-live", source)
				if err != nil {
					t.Fatalf("BuildFileWithStatsOpt(%s/%s): %v", test.name, run.label, err)
				}
				output, runErr := exec.Command(binaryPath).CombinedOutput()
				if run.wantZero != (runErr == nil) {
					t.Fatalf(
						"%s/%s: exit error = %v, want zero exit = %t\n%s",
						test.name,
						run.label,
						runErr,
						run.wantZero,
						output,
					)
				}
			})
		}
	}
}
