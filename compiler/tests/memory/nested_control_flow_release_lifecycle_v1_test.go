package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// Every slice before this one taught the release proofs one construct and then
// stopped at its own edge. A match was readable; a match written inside a match
// arm was not. A catch was readable; a catch inside an arm was not. The edge
// was not a soundness boundary -- it was the recursion in the predicate ending
// one level early, with everything below it answered by the blanket question
// the quarantine gate asks.
//
// The question is asked at every depth now. These are the shapes that unlocks,
// compiled and run, and the shapes just outside it that must still reach a
// diagnostic: a nested arm is not a place where an owner may be handed away or
// where an uncovered call may throw past the release below.

func TestNestedControlFlowOwnedAllocationDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The shape the slice is named for. The inner match's join sits
			// inside one arm of the outer match, and the owner is live across
			// every edge either of them draws.
			name: "a_match_inside_a_match_arm",
			source: `
enum Kind:
    case small
    case big

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        match j:
        case Kind.small:
            1
        case Kind.big:
            2
    case Kind.big:
        9
    a[1] = 9
    drop(a)
    return n - 2
`,
		},
		{
			// The two constructs need not be the same one. A catch rejoins
			// because its arms are exhaustive over the callee's declared
			// throws type, and being written inside a match arm does not
			// change what its arms cover.
			name: "a_catch_inside_a_match_arm",
			source: `
enum ReadError:
    case eof
    case busy

enum Kind:
    case small
    case big

func risky(flag: Bool) -> Int throws ReadError:
    if flag:
        return 16
    throw ReadError.eof

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        catch risky(true):
        case _:
            0
    case Kind.big:
        9
    a[1] = 9
    drop(a)
    return n - 16
`,
		},
		{
			name: "a_match_inside_a_catch_arm",
			source: `
enum ReadError:
    case eof
    case busy

enum Kind:
    case small
    case big

func risky(flag: Bool) -> Int throws ReadError:
    if flag:
        return 16
    throw ReadError.eof

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = catch risky(false):
    case _:
        match k:
        case Kind.small:
            16
        case Kind.big:
            0
    a[1] = 9
    drop(a)
    return n - 16
`,
		},
		{
			// Two catches, and the inner one covers a second call to the same
			// throwing callee. The outer catch covers only its own callee, so
			// the inner one is what makes this legal rather than a throw that
			// unwinds past the release.
			name: "a_catch_inside_a_catch_arm",
			source: `
enum ReadError:
    case eof
    case busy

func risky(flag: Bool) -> Int throws ReadError:
    if flag:
        return 16
    throw ReadError.eof

func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = catch risky(false):
    case _:
        catch risky(true):
        case _:
            3
    a[1] = 9
    drop(a)
    return n - 16
`,
		},
		{
			// A short circuit written as an arm value: the branch the operator
			// compiles to is drawn inside the arm, and the arm still ends at
			// the match's join.
			name: "a_short_circuit_inside_a_match_arm",
			source: `
enum Kind:
    case small
    case big

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let p: Bool = true
    let q: Bool = true
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let b: Bool = match k:
    case Kind.small:
        p && q
    case Kind.big:
        false
    a[1] = 9
    drop(a)
    if b:
        return 0
    return 1
`,
		},
		{
			// Depth is not a special case of anything. A match holding a catch
			// holding a match is three joins, each inside an arm of the one
			// above it, and the owner outlives all of them.
			name: "three_levels_of_nesting",
			source: `
enum ReadError:
    case eof
    case busy

enum Kind:
    case small
    case big

func risky(flag: Bool) -> Int throws ReadError:
    if flag:
        return 16
    throw ReadError.eof

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        catch risky(false):
        case _:
            match j:
            case Kind.small:
                0
            case Kind.big:
                16
    case Kind.big:
        9
    a[1] = 9
    drop(a)
    return n - 16
`,
		},
		{
			// Reading the owner through an element path inside the innermost
			// arm. That produces a byte and not the buffer, so the owner is
			// still held on every path out of both constructs.
			name: "a_nested_arm_reads_the_owner",
			source: `
enum Kind:
    case small
    case big

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        match j:
        case Kind.small:
            0
        case Kind.big:
            a[0]
    case Kind.big:
        9
    a[1] = 9
    drop(a)
    return n - 7
`,
		},
		{
			// The nested match decides how large the allocation is, so the
			// inner join is upstream of the birth rather than of the release.
			// This is the source the match-expression slice refused, moved
			// here when the recursion that refused it was made uniform.
			name: "a_nested_match_decides_the_allocation_size",
			source: `
func main() -> Int
uses alloc, mem:
    let t: Int = 1
    let n: Int = match t:
    case 1:
        match t:
        case 1:
            16
        case _:
            32
    case _:
        48
    var a: []u8 = core.make_u8(n)
    a[0] = 7
    let seen: Int = a[0] + n
    drop(a)
    return seen - 23
`,
		},
		{
			// The loop form: the owner's whole lifecycle is one iteration, and
			// the nested constructs sit between its birth and its release.
			name: "nested_control_flow_in_a_loop_body",
			source: `
enum Kind:
    case small
    case big

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        let n: Int = match k:
        case Kind.small:
            match j:
            case Kind.small:
                0
            case Kind.big:
                a[0]
        case Kind.big:
            9
        total = total + n
        drop(a)
        index = index + 1
    return total - 12
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "nested-release", test.source)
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
// 8.192 GB through a loop whose body carries a match inside a match arm, under
// a 4 GB address-space cap: it survives only if every iteration returns its
// buffer, and the second run proves the cap is what would otherwise have
// stopped it.
func TestNestedControlFlowDropReleaseUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "nested-release-proof", `
enum Kind:
    case small
    case big

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var index: Int = 0
    var total: Int = 0
    while index < 2000000:
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        let n: Int = match k:
        case Kind.small:
            match j:
            case Kind.small:
                0
            case Kind.big:
                a[0]
        case Kind.big:
            9
        total = total + n
        drop(a)
        index = index + 1
    return total - 14000000
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(nested pressure): %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 iterations of 4096 bytes through nested arms under a 4 GB cap: %v\n%s",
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

// Recursing is not waving through. What a level would refuse standing alone it
// still refuses when it is buried, and each of these must reach a diagnostic
// rather than an internal compiler error -- which is what a carve-out that
// admits more than its verifier can prove looks like from here.
func TestNestedControlFlowShapesKeepTheirQuarantine(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Handing the bare name to a callee passes the owner on unchanged,
			// and the callee may hold it past the release below. Depth does
			// not launder that.
			name: "a_nested_arm_passes_the_owner_to_a_call",
			source: `
enum Kind:
    case small
    case big

func sink(buf: []u8) -> Int:
    return buf[0]

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        match j:
        case Kind.small:
            1
        case Kind.big:
            sink(a)
    case Kind.big:
        9
    drop(a)
    return n - 7
`,
		},
		{
			// An uncovered call in a nested arm can throw, and the unwind
			// skips the release below. The rule is inertness, which is a
			// different walk from the one this slice widened and was never
			// widened with it.
			name: "a_bare_call_in_a_nested_arm",
			source: `
enum Kind:
    case small
    case big

func helper(x: Int) -> Int:
    return x + 1

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        match j:
        case Kind.small:
            1
        case Kind.big:
            helper(3)
    case Kind.big:
        9
    a[1] = 9
    drop(a)
    return n - 4
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, "nested-shape", test.source)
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
// produces and once with a wrong one, so the zero above is an assertion about
// which arm ran rather than an accident of a program that computes nothing.
func TestNestedControlFlowReleaseShapesCarryLiveAssertions(t *testing.T) {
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
			// The wrong value here is the inner match's other arm, so a pass
			// would mean the nested branch was not taken as written.
			name: "a_match_inside_a_match_arm",
			template: `
enum Kind:
    case small
    case big

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        match j:
        case Kind.small:
            1
        case Kind.big:
            2
    case Kind.big:
        9
    a[1] = 9
    drop(a)
    return n - VALUE
`,
			right: "2",
			wrong: "1",
		},
		{
			// And here the wrong value is the outer arm the program does not
			// take, which is the claim the nesting itself makes.
			name: "a_nested_arm_reads_the_owner",
			template: `
enum Kind:
    case small
    case big

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        match j:
        case Kind.small:
            0
        case Kind.big:
            a[0]
    case Kind.big:
        9
    a[1] = 9
    drop(a)
    return n - VALUE
`,
			right: "7",
			wrong: "9",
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
					"nested-assert",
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
