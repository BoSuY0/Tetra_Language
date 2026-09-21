package memory_test

import (
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
)

// A frame handed an aggregate it does not own, which re-wraps that
// aggregate's owned field into a local struct, lends the local to a helper
// that writes through it, and reads the result back into the caller's
// aggregate.
//
// `lib.core.text.editable_text_input(editable: inout EditableText, bytes:
// borrow []u8)` is the corpus site, and 24 rows stopped there. The local names
// the caller's allocation a second time: nothing is allocated here, nothing
// moves, and when the frame ends the name goes away while the allocation stays
// exactly where the caller left it. The release plan is still empty.
//
// What this file measures is that the second name really is only a name --
// that the write through it lands where the caller can see it, and that the
// caller's allocation is released once and not twice.
const nonOwningAggregateViewSourceV1 = `
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

struct Editable:
    bytes: []u8
    len: Int
    capacity: Int
    caret: Int

func make_editable() -> Editable
uses alloc, mem:
    var storage: []u8 = core.make_u8(4096)
    return Editable(bytes: storage, len: 0, capacity: 4096, caret: 0)

func push(buf: inout Buffer, at: Int, value: u8) -> Int
uses mem:
    if at < 0 || at >= buf.bytes.len:
        return -1
    buf.bytes[at] = value
    buf.len = buf.len + 1
    return 0

func editable_input(editable: inout Editable, value: u8) -> Int
uses mem:
    var buf: Buffer = Buffer(
        bytes: editable.bytes,
        len: editable.len,
        capacity: editable.capacity,
    )
    let rc: Int = push(buf, editable.caret, value)
    editable.len = buf.len
    editable.caret = editable.caret + 1
    return rc

func step() -> Int
uses alloc, mem:
    var editable: Editable = make_editable()
    let rc: Int = editable_input(editable, 42)
    return rc + editable.bytes[0] + editable.len - 43
`

const nonOwningAggregateViewMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the caller allocates, the frame writes through a local view of
// the caller's field, and the caller reads its own allocation back. A non-zero
// exit means the store did not land where the caller could see it, which is
// what a view that quietly copied the allocation would look like.
func TestNonOwningAggregateViewRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-view",
		nonOwningAggregateViewSourceV1+nonOwningAggregateViewMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func TestNonOwningAggregateViewValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateViewSourceV1+nonOwningAggregateViewMainV1,
		"- 43",
		"- 44",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-view-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million rounds allocate
// 4 KB each -- 8 GB if nothing is freed -- under an address-space cap well
// below that. The reference build proves the cap binds.
func TestNonOwningAggregateViewReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateViewSourceV1 + `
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
		"non-owning-aggregate-view-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// The measurement below is `wait4` rusage, and a forked child's Maxrss
	// includes the pages its parent had resident. Compiling the program
	// above leaves some of those behind, so hand them back before forking.
	debug.FreeOSMemory()
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 rounds of a 4096-byte allocation under a 4 GB cap: %v\n%s",
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	// 8.192 GB requested, 64 MB allowed resident. The measured figure is
	// 13,200 kB; the headroom is for allocator variation, not for a leak,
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
