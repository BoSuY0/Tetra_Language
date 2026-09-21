package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// A range loop's bounds and iterable are evaluated once, before the body, in
// whatever block the walk has reached. The release scans refused control flow
// written in any of the three, and the comment saying why was a prediction:
// that a branch there "would put a block boundary where this scan assumes
// none". The boundary is real and turns out to be harmless -- the preheader
// simply becomes the branch's own join, and the header still has one entry
// from outside the loop.
//
// These are the shapes that unlocks, compiled and run. A bound is an `Int` and
// an iterable is a slice, so the only writable way to put a branch in either is
// inside a call argument; every source here does that, which is also why the
// negative rows below are about the owner and not about the branch.

func TestRangePreheaderOwnedAllocationDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The plainest shape: the loop count comes from a call whose
			// argument short-circuits, and the owner's whole lifecycle is one
			// iteration of the loop that count controls.
			name: "a_short_circuit_in_the_upper_bound",
			source: `
func pick(b: Bool) -> Int:
    if b:
        return 4
    return 1

func main() -> Int
uses alloc, mem:
    let p: Bool = true
    let q: Bool = true
    var total: Int = 0
    for i in 0..<pick(p && q):
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    return total - 12
`,
		},
		{
			// The lower bound is walked first and is the same question.
			name: "a_short_circuit_in_the_lower_bound",
			source: `
func pick(b: Bool) -> Int:
    if b:
        return 1
    return 0

func main() -> Int
uses alloc, mem:
    let p: Bool = true
    let q: Bool = false
    var total: Int = 0
    for i in pick(p || q)..<5:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    return total - 12
`,
		},
		{
			// The collection form reads its preheader at the same point, so a
			// branch in the iterable moves it the same way. The iterated slice
			// is borrowed here because that is what this row is about; an
			// owner iterated by its own bare name is a later slice and lives
			// in iterated_owner_release_lifecycle_v1_test.go.
			name: "a_short_circuit_in_the_iterable",
			source: `
func pass(b: Bool, xs: borrow []u8) -> borrow []u8:
    if b:
        return xs
    return xs

func work(p: Bool, q: Bool, xs: borrow []u8) -> Int
uses alloc, mem:
    var total: Int = 0
    for v in pass(p && q, xs):
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    return total

func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    let total: Int = work(true, true, xs)
    drop(xs)
    return total - 12
`,
		},
		{
			// The inner preheader here is the outer body split in two, which
			// is the case where naming a preheader by block kind would have
			// gone wrong.
			name: "a_short_circuit_in_a_nested_range_bound",
			source: `
func pick(b: Bool) -> Int:
    if b:
        return 2
    return 1

func main() -> Int
uses alloc, mem:
    let p: Bool = true
    let q: Bool = true
    var total: Int = 0
    for i in 0..<2:
        for k in 0..<pick(p && q):
            var a: []u8 = core.make_u8(64)
            a[0] = 3
            total = total + a[0]
            drop(a)
    return total - 12
`,
		},
		{
			// `||` skips on true where `&&` skips on false, and the CFG is the
			// same shape either way.
			name: "an_or_in_the_upper_bound_with_a_break",
			source: `
func pick(b: Bool) -> Int:
    if b:
        return 8
    return 1

func main() -> Int
uses alloc, mem:
    let p: Bool = false
    let q: Bool = true
    var index: Int = 0
    var total: Int = 0
    for i in 0..<pick(p || q):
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
			binaryPath, err := buildBlockLocalSource(t, "range-preheader", test.source)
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
// 8.192 GB through a loop whose trip count is decided by a short circuit, under
// a 4 GB address-space cap: it survives only if every iteration returns its
// buffer, and the second run proves the cap is what would otherwise have
// stopped it.
func TestRangePreheaderDropReleaseUnderAnAddressSpaceCap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "range-preheader-proof", `
func trips(b: Bool) -> Int:
    if b:
        return 2000000
    return 1

func main() -> Int
uses alloc, mem:
    let p: Bool = true
    let q: Bool = true
    var total: Int = 0
    for i in 0..<trips(p && q):
        var a: []u8 = core.make_u8(4096)
        a[0] = 7
        total = total + a[0]
        drop(a)
    return total - 14000000
`)
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(range preheader pressure): %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 iterations of 4096 bytes under a short-circuit trip count and a 4 GB cap: %v\n%s",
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

// What the bounds and the iterable may not do is name the owner. That rule was
// never about control flow and was not widened with it: an owner read there is
// read once per loop rather than once per path, and neither scan has a place to
// record that.
func TestRangePreheaderShapesKeepTheirQuarantine(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Branching in the bound is fine; reading the owner inside the
			// branch is not, and the mention rule looks at the whole
			// expression rather than at whichever operand happens to run.
			name: "the_owner_read_inside_a_short_circuit_bound",
			source: `
func pick(b: Bool) -> Int:
    if b:
        return 3
    return 1

func main() -> Int
uses alloc, mem:
    let p: Bool = true
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    var total: Int = 0
    for i in 0..<pick(p && a[0] > 0):
        total = total + 1
    drop(a)
    return total - 3
`,
		},
		{
			// The owner as the iterable, reached through a branching argument.
			// The branch is admitted, and so by now is the owner read as a
			// bare-name iterable -- but not through a call, which is what this
			// row still holds down: the callee could keep what it was handed.
			name: "the_owner_is_the_iterable_behind_a_branch",
			source: `
func pass(b: Bool, xs: borrow []u8) -> borrow []u8:
    if b:
        return xs
    return xs

func main() -> Int
uses alloc, mem:
    let p: Bool = true
    let q: Bool = true
    var xs: []u8 = core.make_u8(4)
    var total: Int = 0
    for v in pass(p && q, xs):
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    drop(xs)
    return total - 12
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, "range-preheader-shape", test.source)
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
// how many times the loop ran and not an accident.
func TestRangePreheaderReleaseShapesCarryLiveAssertions(t *testing.T) {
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
			// The wrong value is the trip count the other operand would have
			// produced, so a pass would mean the short circuit did not decide
			// the loop.
			name: "a_short_circuit_in_the_upper_bound",
			template: `
func pick(b: Bool) -> Int:
    if b:
        return 4
    return 1

func main() -> Int
uses alloc, mem:
    let p: Bool = true
    let q: Bool = true
    var total: Int = 0
    for i in 0..<pick(p && q):
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    return total - VALUE
`,
			right: "12",
			wrong: "3",
		},
		{
			name: "a_short_circuit_in_the_lower_bound",
			template: `
func pick(b: Bool) -> Int:
    if b:
        return 1
    return 0

func main() -> Int
uses alloc, mem:
    let p: Bool = true
    let q: Bool = false
    var total: Int = 0
    for i in pick(p || q)..<5:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    return total - VALUE
`,
			right: "12",
			wrong: "15",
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
					"range-preheader-assert",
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
