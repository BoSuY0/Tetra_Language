package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// A match expression used to reach the release proofs as one opaque marker
// standing for the whole construct, so any function containing one was refused
// on sight -- an owned allocation could not share a function with `let n =
// match ...` at all. Its CFG is materialized now: the arms are real blocks with
// one join, and the scans read it as the branch it is.
//
// Each source below exits non-zero if a read did not observe its own write, and
// fails the build if the release plan was wrong.
func TestMatchExpressionOwnedAllocationDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The match runs before the birth, so the allocation, the write,
			// the read and the release all sit in the join -- one basic block,
			// which is the block-local shape.
			name: "closed_enum_match_before_the_birth",
			source: `
enum Kind:
    case small
    case big

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.big
    let n: Int = match k:
    case Kind.small:
        16
    case Kind.big:
        64
    var a: []u8 = core.make_u8(n)
    a[0] = 7
    let seen: Int = a[0]
    drop(a)
    return seen - 7
`,
		},
		{
			// The match sits between the birth and the release, so the owner
			// is live across the branch and every path through it reaches the
			// one release. That is the branch-diamond shape.
			name: "closed_enum_match_between_birth_and_release",
			source: `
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
        16
    case Kind.big:
        64
    let seen: Int = a[0]
    drop(a)
    return (seen - 7) + (n - 16)
`,
		},
		{
			// A default arm closes a match over an Int, where no enum can.
			name: "default_arm_closes_a_match_over_an_int",
			source: `
func main() -> Int
uses alloc, mem:
    let t: Int = 3
    let n: Int = match t:
    case 1:
        16
    case _:
        64
    var a: []u8 = core.make_u8(n)
    a[0] = 7
    let seen: Int = a[0]
    drop(a)
    return seen - 7
`,
		},
		{
			// A guarded arm never closes a match, but the unguarded default
			// below it does, so the whole construct is still closed.
			name: "a_guarded_arm_above_an_unguarded_default",
			source: `
func main() -> Int
uses alloc, mem:
    let t: Int = 5
    let n: Int = match t:
    case 5 if t > 4:
        16
    case _:
        64
    var a: []u8 = core.make_u8(n)
    a[0] = 7
    let seen: Int = a[0]
    drop(a)
    return (seen - 7) + (n - 16)
`,
		},
		{
			// Reading through an element path inside an arm produces a byte and
			// not the buffer, so the owner is still held on every path out.
			name: "an_arm_reads_the_owner_through_an_element_path",
			source: `
func main() -> Int
uses alloc, mem:
    let t: Int = 1
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match t:
    case 1:
        a[0]
    case _:
        0
    drop(a)
    return n - 7
`,
		},
		{
			// The match is inside a loop body, where the owner is born and
			// released once per iteration. The backedge leaves from the match's
			// join, which is what keeps the iteration count honest.
			name: "a_match_expression_inside_a_loop_body",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        let n: Int = match index:
        case 0:
            32
        case _:
            64
        var a: []u8 = core.make_u8(n)
        a[0] = 3
        total = total + a[0]
        drop(a)
        index = index + 1
    return total - 12
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "match-expr-release", test.source)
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
// back. This one cannot: it asks for 8.192 GB through a match-chosen size in a
// loop body under a 4 GB address-space cap. It exits zero only if every
// iteration returns its buffer, and the second run proves the cap is the thing
// that would have stopped a leak.
func TestMatchExpressionDropReleaseUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "match-expr-release-proof", `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 2000000:
        let size: Int = match index:
        case 0:
            4096
        case _:
            4096
        var a: []u8 = core.make_u8(size)
        a[0] = 7
        total = total + a[0]
        drop(a)
        index = index + 1
    return total - 14000000
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(match expression pressure): %v", err)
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

// The widening is one expression shape in one position, and these are the
// shapes just outside it. Each must still reach a diagnostic -- a refusal from
// the ownership checker or the release lifecycle quarantine -- and none of them
// may reach an internal compiler error, which is what a carve-out that admits
// more than its verifier can prove looks like from here.
func TestMatchExpressionShapesKeepTheirQuarantine(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The owner is born on the arms, so there are two allocations for
			// one binding and no single place to plan the release.
			name: "the_owner_is_born_on_the_arms",
			source: `
func main() -> Int
uses alloc, mem:
    let t: Int = 1
    var a: []u8 = match t:
    case 1:
        core.make_u8(16)
    case _:
        core.make_u8(64)
    a[0] = 7
    drop(a)
    return 0
`,
		},
		{
			// Handing the bare name to a call passes the owner on unchanged,
			// and the callee may hold it past the release below.
			name: "an_arm_hands_the_owner_to_a_call",
			source: `
func head(s: []u8) -> Int:
    return s[0]

func main() -> Int
uses alloc, mem:
    let t: Int = 1
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match t:
    case 1:
        head(a)
    case _:
        0
    drop(a)
    return n - 7
`,
		},
		{
			// A call in an arm can throw, and an unwind out of the match skips
			// the release below it.
			name: "an_arm_calls_while_the_owner_is_live",
			source: `
func pick(t: Int) -> Int:
    return t + 1

func main() -> Int
uses alloc, mem:
    let t: Int = 1
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match t:
    case 1:
        pick(t)
    case _:
        0
    drop(a)
    return n - 2
`,
		},
		// A match nested inside an arm was refused here too, on the grounds
		// that this slice had measured one level and no more. That was a
		// statement about the predicate's recursion rather than about the
		// shape, and the recursion is uniform now: see
		// nested_control_flow_release_lifecycle_v1_test.go, which builds and
		// runs the same source.
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, "match-expr-shape", test.source)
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
func TestMatchExpressionReleaseShapesCarryLiveAssertions(t *testing.T) {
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
			name: "block_local_after_the_match",
			template: `
func main() -> Int
uses alloc, mem:
    let t: Int = 3
    let n: Int = match t:
    case 1:
        16
    case _:
        64
    var a: []u8 = core.make_u8(n)
    a[0] = 7
    let seen: Int = a[0] + n
    drop(a)
    return seen - EXPECTED
`,
			right: "71",
			wrong: "23",
		},
		{
			name: "branch_diamond_across_the_match",
			template: `
enum Kind:
    case small
    case big

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.big
    var a: []u8 = core.make_u8(64)
    a[0] = 5
    let n: Int = match k:
    case Kind.small:
        16
    case Kind.big:
        64
    let seen: Int = a[0] + n
    drop(a)
    return seen - EXPECTED
`,
			right: "69",
			wrong: "21",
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
				binaryPath, err := buildBlockLocalSource(t, "match-expr-live", source)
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
