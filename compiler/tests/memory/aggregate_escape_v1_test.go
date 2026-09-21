package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// The twenty-fifth slice: an allocation born in a frame, packed into a flat
// struct and handed back inside it. `lib.core.surface.begin_frame` is the
// shape in the tree, and `make_box` below is it with the scalars cut away.
//
// What was measured before the slice: the producer released the allocation
// at the very return that carried it out. `exprPath` answers with one path
// and a struct literal has none, so the transfer path reached the cleanup
// edge empty, the exit released what the caller was about to read, and on
// linux-x64 that is a segmentation fault. Closing only that half moved the
// failure rather than fixing it: the caller adopted no claim, nothing ever
// released the allocation, and the v2 shutdown freeze transaction reported
// MEMRT2011 at exit.
//
// Both halves are why the tests below come in pairs -- a value assertion
// that a stale read would move, and a soak a missing release would blow
// past.
const aggregateEscapeSourceV1 = `
struct Box:
    bytes: []u8

func make_box(size: Int) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    return Box(bytes: raw)

func main() -> Int
uses alloc, mem:
    var box: Box = make_box(2)
    return box.bytes[0] - 42
`

// End to end: the producer writes a byte into an allocation it makes, hands
// it out inside the struct, and the caller reads that byte back after the
// producer's frame is gone. A release at the producer's exit would make this
// a read of freed memory.
func TestAggregateEscapeRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-escape",
		aggregateEscapeSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong byte would change it.
func TestAggregateEscapeValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateEscapeSourceV1,
		"box.bytes[0] - 42",
		"box.bytes[0] - 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-escape-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong byte still exited zero")
	}
}

// Exit status cannot tell a release from a double free, and neither can tell
// either from a leak. Two million passes, each allocating 4096 bytes in the
// producer and letting the receiving frame retire the claim at its own exit
// -- 8.2 GB if the adopted claim is never released, and a crash if the
// producer released what it handed over.
//
// The adopting frame is `step` rather than `main` on purpose: the claim is
// retired at the exit of the frame that took it, so a loop that adopts has
// to leave a frame each pass for the release to happen each pass.
func TestAggregateEscapeReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Box:
    bytes: []u8

func make_box(size: Int) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    return Box(bytes: raw)

func step(size: Int) -> Int
uses alloc, mem:
    var box: Box = make_box(size)
    return box.bytes[0] - 42

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < 2000000:
        acc = acc + step(4096)
        i = i + 1
    return acc
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-escape-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 escaping passes under a 4 GB cap: %v\n%s",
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

// The spelling this slice did not admit, kept refused end to end. The escape
// is recorded at exits, and a literal bound to a local moves its owners one
// statement earlier than that, so the frame would release what it handed
// over. Refusing it is the fail-closed half of the carve-out.
func TestAggregateEscapeQuarantineHoldsForALocalLiteral(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-escape-refused",
		`
struct Box:
    bytes: []u8

func make_box(size: Int) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box

func main() -> Int
uses alloc, mem:
    var box: Box = make_box(2)
    return box.bytes[0] - 42
`,
	)
	if err == nil {
		t.Fatal("the local literal built, want a release diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}

// A call that only passes an allocation through must not mint a second claim
// on it: two claimants on one owner is a double free. The caller allocates,
// hands the allocation to a packer, reads it back through the struct and
// releases it once. Measured under the same cap as the escape soak.
func TestAggregateEscapePassThroughStaysSingleClaimedV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "aggregate-escape-pass", `
struct Box:
    bytes: []u8

func wrap(xs: []u8) -> Box
uses mem:
    return Box(bytes: xs)

func step(size: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    let box: Box = wrap(raw)
    return box.bytes[0] - 42

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < 2000000:
        acc = acc + step(4096)
        i = i + 1
    return acc
`)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 pass-through passes under a 4 GB cap: %v\n%s",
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
			"peak resident set %d kB, want at most %d kB",
			usage.Maxrss,
			maxResidentKB,
		)
	}
}
