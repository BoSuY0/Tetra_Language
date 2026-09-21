package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// The twenty-third slice: the aggregate is an enum, and the allocation is
// reachable only through the `match` arm that binds its payload.
//
// Every aggregate this proof knew before was a struct -- all its fields
// present at once, each reachable by a name the program wrote. An enum holds
// one case at a time, so there is a construction that hides the owner and an
// arm that produces a name for it out of nowhere. Both halves are new, and
// the construction is the one that was blocking: the corpus row below built
// only after `admitsEnumConstruction` learned to read it, exactly as the
// twenty-first slice's coercion was the obstacle rather than its unwrap.
//
// PLIR sees neither half. The construction reaches it as an opaque call and
// the arm binding as a local it never saw created, so nothing there relates
// the payload to the owner. That division is pinned in the plir package; what
// is pinned here is that the division is safe at runtime.
//
// The narrowness is deliberate: exactly one case may carry exactly one owned
// allocation slice, filled from a local already on this scan's books. Every
// wider shape is still quarantined, and the last two tests keep two of those
// refusals honest end to end.

// aggregateEnumPayloadSourceV1 is
// examples/microservices/memory/slices/memory_slice_enum_service.tetra, the
// corpus row this slice exists for, written out here so the value assertion
// can be moved.
const aggregateEnumPayloadSourceV1 = `
enum Buffer:
    case bytes([]u8)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    raw[1] = 14
    raw[2] = 21
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    case Buffer.empty:
        return 99
`

// End to end: the stores fill the allocation, the construction hides it in the
// case, the arm binds it back, and three element reads come through the
// binding.
func TestAggregateEnumPayloadRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload",
		aggregateEnumPayloadSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected total takes the other exit of the arm, which returns the
// sum the three reads actually produced.
func TestAggregateEnumPayloadValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateEnumPayloadSourceV1,
		"total == 42",
		"total == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a planned release from a leak, and neither can tell
// either from a double free. Two million passes, each allocating 4096 bytes,
// hiding it in an enum case and reading it back through an arm binding --
// 8.2 GB if the plan never fires -- under an address-space cap far below that,
// with the 1 GB reference cap proving the 4 GB result means something.
func TestAggregateEnumPayloadReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
enum Buffer:
    case bytes([]u8)
    case empty

func step(n: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload[0] - 7
    case Buffer.empty:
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
		"aggregate-enum-payload-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 enum passes under a 4 GB cap: %v\n%s",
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

// The first boundary, kept end to end: two cases carrying an allocation. Only
// one of them ran, and the plan frees one owner -- which one is a question the
// scan would have to answer per path, and it cannot.
func TestAggregateEnumPayloadTwoCarryingCasesQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-two-cases",
		`
enum Buffer:
    case first([]u8)
    case second([]u8)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.first(raw)
    match box:
    case Buffer.first(payload):
        return payload[0] - 7
    case Buffer.second(other):
        return 99
`,
	)
	if err == nil {
		t.Fatal("two carrying cases built, want a diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}

// The second boundary: the arm binding handed to a callee. The whole slice
// crosses a call boundary under a name the release plan does not know, and
// whether the callee kept it is not a question this scan answers for a match
// binding. Reading an element of it in the frame stays fine; passing it does
// not.
func TestAggregateEnumPayloadBindingHandoffQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-handoff",
		`
enum Buffer:
    case bytes([]u8)
    case empty

func first(view: []u8) -> Int:
    return view[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return first(payload) - 7
    case Buffer.empty:
        return 99
`,
	)
	if err == nil {
		t.Fatal("the handed-off binding built, want a diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}
