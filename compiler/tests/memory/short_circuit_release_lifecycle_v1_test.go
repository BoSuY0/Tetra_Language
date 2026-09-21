package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// `&&` and `||` are the one construct the PLIR builder described wrongly
// rather than not at all: both operands were walked into one block, as if the
// right one always ran, while lowering has always jumped over it. The release
// quarantine's blanket refusal of every function containing a short circuit
// was what stood in for the missing edges, and it is what these shapes could
// not get past before -- an owned allocation could not share a function with
// `if a && b:` at all.
//
// walkShortCircuitBinaryV1 draws the branch now, so the proofs read the
// condition as what it is: control flow that rejoins before the statement
// below it. These pin the shapes that rests on, and the ones just outside it.

func TestShortCircuitOwnedAllocationDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The plainest shape, and the one that was refused most often:
			// one owner, one branch, and a condition with two operands.
			name: "and_in_an_if_condition",
			source: `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    let ok: Bool = true
    let n: Int = 5
    a[0] = 7
    if ok && n > 0:
        a[1] = 9
    let seen: Int = a[0] + a[1]
    drop(a)
    return seen - 16
`,
		},
		{
			// `||` skips on true where `&&` skips on false. The left operand
			// is false here, so the right one runs and the else arm does not.
			name: "or_in_an_if_condition_with_both_arms",
			source: `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    let ok: Bool = false
    let n: Int = 5
    a[0] = 7
    if ok || n > 0:
        a[1] = 9
    else:
        a[1] = 3
    let seen: Int = a[0] + a[1]
    drop(a)
    return seen - 16
`,
		},
		{
			// `p && q && r` is two nested branches, so the owner lives across
			// four edges to reach its release.
			name: "a_nested_short_circuit_chain",
			source: `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    let p: Bool = true
    let q: Bool = true
    let n: Int = 5
    a[0] = 7
    if p && q && n > 0:
        a[1] = 9
    let seen: Int = a[0] + a[1]
    drop(a)
    return seen - 16
`,
		},
		{
			// Not in a condition at all: the short circuit is the whole value
			// of a let, so it is a barrier in the middle of a straight run.
			// Its right operand reads the owner, which is allowed here
			// because nothing branches on the owner afterwards.
			name: "a_short_circuit_in_a_let",
			source: `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    let ok: Bool = true
    a[0] = 7
    let both: Bool = ok && a[0] > 0
    a[1] = 9
    let seen: Int = a[0] + a[1]
    drop(a)
    if both:
        return seen - 16
    return 1
`,
		},
		{
			// The release itself is on the arms, so each path through the
			// short circuit and the branch below it reaches exactly one drop.
			name: "drop_on_both_arms_under_a_short_circuit",
			source: `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    let ok: Bool = true
    let n: Int = 5
    a[0] = 7
    if ok && n > 0:
        drop(a)
    else:
        drop(a)
    return 0
`,
		},
		{
			// A whole owner lifecycle per iteration, with a short-circuit
			// branch inside its body rather than in its condition.
			name: "a_short_circuit_inside_a_loop_body",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    let p: Bool = true
    while index < 3:
        var a: []u8 = core.make_u8(64)
        a[0] = 4
        if p && index < 2:
            a[1] = 1
        total = total + a[0]
        drop(a)
        index = index + 1
    return total - 12
`,
		},
		{
			// A short circuit in the loop's own condition. It splits the
			// header and leaves the loop's guard in the short-circuit join,
			// which turns out to be invisible to both loop proofs: each reads
			// the body as a statement list, and neither requires the test to
			// be an operation of the header block.
			name: "a_short_circuit_in_a_while_condition",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    let ok: Bool = true
    while index < 4 && ok:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
        index = index + 1
    return total - 12
`,
		},
		{
			// The same condition seen from outside: the owner is born before
			// the loop and released after it, so it is live across every edge
			// the short circuit adds to the header.
			name: "an_owner_live_across_a_short_circuit_while",
			source: `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    var i: Int = 0
    let ok: Bool = true
    a[0] = 7
    while i < 3 && ok:
        i = i + 1
    let seen: Int = a[0]
    drop(a)
    return seen - 7
`,
		},
		{
			// `||` in a loop condition, with the body leaving by `break`. The
			// owner's whole lifecycle is inside one iteration, so the break
			// carries nothing out.
			name: "or_in_a_while_condition_with_a_break",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    let ok: Bool = true
    while ok || index > 100:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
        index = index + 1
        if index > 3:
            break
    return total - 12
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "short-circuit-release", test.source)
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

// Exiting zero proves the release was planned, not that it ran. This asks for
// 8.192 GB through a loop whose body branches on a short circuit, under a 4 GB
// address-space cap: it survives only if every iteration returns its buffer,
// and the second run proves the cap is what would otherwise have stopped it.
func TestShortCircuitDropReleaseUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "short-circuit-release-proof", `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    let p: Bool = true
    while index < 2000000:
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        if p && index < 1000000:
            a[0] = 7
        total = total + a[0]
        drop(a)
        index = index + 1
    return total - 14000000
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(short-circuit pressure): %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 iterations of 4096 bytes through a short-circuit branch under a 4 GB cap: %v\n%s",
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

// The widening reaches `if` conditions and statement values. These are the
// shapes just outside it, and each must reach a diagnostic rather than an
// internal compiler error -- which is what a carve-out admitting more than its
// verifier can prove looks like from here.
func TestShortCircuitShapesKeepTheirQuarantine(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The same rule inside a loop condition: an operand that reads
			// the owner makes every iteration depend on the buffer the
			// release is about.
			name: "the_owner_read_in_a_short_circuit_while_condition",
			source: `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    var i: Int = 0
    let ok: Bool = true
    a[0] = 7
    while ok && a[0] > 0:
        i = i + 1
        if i > 2:
            a[0] = 0
    drop(a)
    return 0
`,
		},
		{
			// Branching on the owner is refused whether or not a short
			// circuit is involved: an operand that reads it makes the two
			// arms depend on the buffer the release is about.
			name: "the_owner_read_in_a_short_circuit_condition",
			source: `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    let p: Bool = true
    a[0] = 7
    if p && a[0] == 7:
        a[1] = 9
    drop(a)
    return 0
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, "short-circuit-shape", test.source)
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
// non-zero. Each source is compiled twice, once with the value the run
// produces and once with a wrong one, so the zero above is an assertion rather
// than an accident of a program that computes nothing.
func TestShortCircuitReleaseShapesCarryLiveAssertions(t *testing.T) {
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
			name: "and_in_an_if_condition",
			template: `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    let ok: Bool = true
    let n: Int = 5
    a[0] = 7
    if ok && n > 0:
        a[1] = 9
    let seen: Int = a[0] + a[1]
    drop(a)
    return seen - VALUE
`,
			right: "16",
			wrong: "7",
		},
		{
			// The short circuit decides which arm ran, so a wrong expected
			// value here is a wrong claim about the branch and not only about
			// the reads.
			name: "or_in_an_if_condition_with_both_arms",
			template: `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    let ok: Bool = false
    let n: Int = 5
    a[0] = 7
    if ok || n > 0:
        a[1] = 9
    else:
        a[1] = 3
    let seen: Int = a[0] + a[1]
    drop(a)
    return seen - VALUE
`,
			right: "16",
			wrong: "10",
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
					"short-circuit-assert",
					source,
				)
				if err != nil {
					t.Fatalf("BuildFileWithStatsOpt(%s/%s): %v", test.name, run.label, err)
				}
				runErr := exec.Command(binaryPath).Run()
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
