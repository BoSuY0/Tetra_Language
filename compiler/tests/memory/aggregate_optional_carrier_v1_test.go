package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// The twenty-second slice: the struct a frame *received* from a call is put
// into an optional and opened again with `if let`.
//
// The twenty-first slice did the same coercion one level in, over a field of a
// struct the frame built. This is the whole struct, one level out, and it is
// the shape the three generic box services in the corpus are written in --
// they were the last `aggregate transfer` rows left that are not a segfault or
// an enum.
//
// The frame both receives an aggregate and branches, so two proofs have to
// admit it: the call-result read clears the aggregate marker and the
// cleanup-only carve-out clears the control-flow one. Both rest on the same
// measured fact -- an optional adds a tag and no storage -- and on the arm's
// local being recorded as the struct it stands for rather than read as an
// ordinary scalar local.
//
// PLIR sees none of this. The owner's path is mentioned for the last time as
// the argument of the packing call; the struct, the carrier and the unwrapped
// local are separate locals with paths of their own. So the release the plan
// emits at every exit is the only claim on the allocation, and the semantics
// side is what keeps it the only one.

// aggregateOptionalCarrierSourceV1 is the corpus shape, generic box included,
// written out here so the value assertion can be moved.
const aggregateOptionalCarrierSourceV1 = `
struct Box<T>:
    value: T

func wrap<T>(value: T) -> Box<T>:
    return Box<T>(value: value)

func main() -> Int
uses alloc, mem:
    var flags: []bool = core.make_bool(4)
    flags[0] = true
    flags[1] = false
    flags[2] = true
    flags[3] = true
    let box: Box<[]bool> = wrap(flags)
    let maybe: Box<[]bool>? = box
    if let returned = maybe:
        var score: Int = 0
        if returned.value[0]:
            score = score + 10
        if returned.value[1]:
            score = score + 20
        if returned.value[2]:
            score = score + 14
        if returned.value[3]:
            score = score + 18
        if score == 42:
            return 0
        return score
    return 99
`

// End to end: the stores fill the allocation, the call packs it into the
// struct, the optional carries the struct, the unwrap binds it, and the four
// element reads come back through the binding in four separate conditions.
func TestAggregateOptionalCarrierRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier",
		aggregateOptionalCarrierSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected score takes the other exit of the arm, which returns the
// total the four reads actually produced.
func TestAggregateOptionalCarrierValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateOptionalCarrierSourceV1,
		"score == 42",
		"score == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong score still exited zero")
	}
}

// Exit status cannot tell a planned release from a leak, and neither can tell
// either from a double free. Two million passes, each allocating 4096 bytes,
// packing it into a struct through a call, carrying the struct in an optional
// and opening it again -- 8.2 GB if the plan never fires -- under an
// address-space cap far below that, with the 1 GB reference cap proving the
// 4 GB result means something.
func TestAggregateOptionalCarrierReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Box<T>:
    value: T

func wrap<T>(value: T) -> Box<T>:
    return Box<T>(value: value)

func step(n: Int) -> Int
uses alloc, mem:
    var flags: []bool = core.make_bool(4096)
    flags[0] = true
    let box: Box<[]bool> = wrap(flags)
    let maybe: Box<[]bool>? = box
    if let returned = maybe:
        if returned.value[0]:
            return 0
        return 1
    return 99

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < 2000000:
        acc = acc + step(1)
        i = i + 1
    return acc
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 carried passes under a 4 GB cap: %v\n%s",
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	// 8.2 GB requested, 64 MB allowed resident. A leak would be three
	// orders of magnitude larger than the headroom.
	const maxResidentKB = 64 * 1024
	if usage.Maxrss > maxResidentKB {
		t.Fatalf(
			"peak resident set %d kB, want at most %d kB",
			usage.Maxrss,
			maxResidentKB,
		)
	}
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB cap did not bind, so the 4 GB result proves nothing")
	}
}

// The first boundary, kept end to end: an optional standing over the owner
// itself rather than over a struct. The tag would sit between the release plan
// and the birth it anchors on, and the plan retires the name on the right of a
// `let` whose value is a bare identifier -- so the owner would lose its
// release. Both proofs refuse it by hand.
func TestAggregateOptionalCarrierOverAnOwnerQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier-owner",
		`
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let maybe: []u8? = xs
    if let held = maybe:
        return held[0] - 7
    return 99
`,
	)
	if err == nil {
		t.Fatal("an optional over the owner built, want a diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}

// The second boundary: the unwrapped local built into a second struct. A
// second aggregate over the same allocation is a second path to it, which is
// the one thing recording the binding exists to refuse -- before this slice
// the binding was on no proof's books at all and a struct literal over it
// would have read as an ordinary local's.
func TestAggregateOptionalCarrierSecondStructQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier-second",
		`
struct Box:
    value: []u8

func wrap(value: []u8) -> Box:
    return Box(value: value)

func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        let again: Box = Box(value: returned.value)
        return again.value[0] - 7
    return 99
`,
	)
	if err == nil {
		t.Fatal("a second struct over the binding built, want a diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}
