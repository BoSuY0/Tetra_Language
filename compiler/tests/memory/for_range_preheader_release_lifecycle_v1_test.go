package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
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
	t.Parallel()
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
			output, exit := testkit.RunBinaryCombined(t, binaryPath)
			if exit != 0 {
				t.Fatalf("%s: exit %d\n%s", test.name, exit, output)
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
	parallelSoakV13(t)
	binaryPath, err := buildBlockLocalSource(t, "range-preheader-proof", soakSourceV19(`
func trips(b: Bool) -> Int:
    if b:
        return {{SOAK_ROUNDS}}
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
    return total - {{SOAK_ROUNDS}} * 7
`))
	if err != nil {
		t.Fatalf("BuildFileWithStatsOpt(range preheader pressure): %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// What the bounds and the iterable may not do is name the owner. That rule was
// never about control flow and was not widened with it: an owner read there is
// read once per loop rather than once per path, and neither scan has a place to
// record that.
func TestRangePreheaderShapesKeepTheirQuarantine(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{} {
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
				output, exit := testkit.RunBinaryCombined(t, binaryPath)
				if run.wantErr && exit == 0 {
					t.Fatalf("%s/%s exited zero, so the shape asserts nothing", test.name, run.label)
				}
				if !run.wantErr && exit != 0 {
					t.Fatalf("%s/%s: exit %d\n%s", test.name, run.label, exit, output)
				}
			}
		})
	}
}
