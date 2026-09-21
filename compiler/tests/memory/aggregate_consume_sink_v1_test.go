package memory_test

import (
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
)

// The receiving end of the aggregate escape: a frame is handed a struct by
// `consume` and the allocation inside it dies there.
//
// `lib.core.surface.present(frame: consume Frame)` is the corpus site. The
// claim travels on one field, not on the struct, so both halves had to learn
// the same name for it -- the caller hands over `box.bytes` and the callee
// binds and releases `box.bytes`, though what it was written with is `box`.
//
// The boundary is measured. Before this carve-out the shape was refused with
// `unsupported: aggregate transfer` on the v2 lane; after it, two million
// hand-offs of a 4 KB allocation peak at about 8 MB resident.

const aggregateConsumeSinkSourceV1 = `
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 20
    raw[1] = 22
    return Box(bytes: raw)

func sink(box: consume Box) -> Int
uses mem:
    return box.bytes[0] + box.bytes[1]

func main() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return sink(box) - 42
`

// End to end: the producer allocates and writes, the caller adopts the struct,
// the sink reads it and the allocation dies with the sink. A non-zero exit
// means a read did not observe its own write.
func TestAggregateConsumeSinkRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-consume-sink",
		aggregateConsumeSinkSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func TestAggregateConsumeSinkValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateConsumeSinkSourceV1,
		"- 42",
		"- 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-consume-sink-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. This hands two million
// 4 KB allocations to the sink -- 8.2 GB if none of them is freed -- under an
// address-space cap well below that. The reference build proves the cap binds.
func TestAggregateConsumeSinkReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 42
    return Box(bytes: raw)

func sink(box: consume Box) -> Int
uses mem:
    return box.bytes[0]

func step() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return sink(box) - 42

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 2000000:
        total = total + step()
        i = i + 1
    return total
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-consume-sink-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// The measurement below is `wait4` rusage, and a forked child's Maxrss
	// includes the pages its parent had resident. Compiling the program
	// above leaves some of those behind, so hand them back before forking or
	// the sink's own footprint is not what gets measured.
	debug.FreeOSMemory()
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 hand-offs of 4096 bytes under a 4 GB cap: %v\n%s",
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	// 8.192 GB requested, 64 MB allowed resident. The measured figure is
	// 8,320 kB; the headroom is for allocator variation, not for a leak,
	// which would be three orders of magnitude larger.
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
