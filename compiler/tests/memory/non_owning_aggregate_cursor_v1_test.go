package memory_test

import (
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
)

// A frame handed an aggregate it does not own, writing through it, with a
// second struct beside it that carries no allocation at all and is written
// through too.
//
// `lib.core.text.insert_bytes(buf: inout TextBuffer, cursor: inout TextCursor,
// bytes: borrow []u8)` is the corpus site, and the 24 rows that stopped at
// `editable_text_input` land here next. `cursor.byte_index = idx + bytes.len`
// copies a scalar into a struct whose fields are all scalars, so it creates no
// allocation, strands none and moves none -- but the frame is marked all the
// same, because it hands the aggregate to `clamp_index`.
//
// What this file measures is that admitting that store left the release plan
// empty: the caller's one allocation is released once, and the cursor never
// had one to release.
const nonOwningAggregateCursorSourceV1 = `
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

struct Cursor:
    at: Int

func make_buffer() -> Buffer
uses alloc, mem:
    var storage: []u8 = core.make_u8(4096)
    return Buffer(bytes: storage, len: 0, capacity: 4096)

func clamp(buf: borrow Buffer, index: Int) -> Int:
    if index > buf.len:
        return buf.len
    return index

func insert(buf: inout Buffer, cursor: inout Cursor, value: u8) -> Int
uses mem:
    let idx: Int = clamp(buf, cursor.at)
    if idx < 0 || idx >= buf.capacity:
        return -1
    buf.bytes[idx] = value
    buf.len = buf.len + 1
    cursor.at = idx + 1
    return 0

func run(buf: inout Buffer, value: u8) -> Int
uses mem:
    var cursor: Cursor = Cursor(at: 0)
    let rc: Int = insert(buf, cursor, value)
    return rc + cursor.at

func step() -> Int
uses alloc, mem:
    var buf: Buffer = make_buffer()
    let rc: Int = run(buf, 42)
    return rc + buf.bytes[0] - 43
`

const nonOwningAggregateCursorMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the store through the aggregate and the store through the
// cursor both have to land where the caller can see them, or the total is
// wrong and the exit code is non-zero.
func TestNonOwningAggregateCursorRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-cursor",
		nonOwningAggregateCursorSourceV1+nonOwningAggregateCursorMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func TestNonOwningAggregateCursorValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateCursorSourceV1+nonOwningAggregateCursorMainV1,
		"- 43",
		"- 44",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-cursor-wrong",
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
func TestNonOwningAggregateCursorReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateCursorSourceV1 + `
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
		"non-owning-aggregate-cursor-soak",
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
	// 8.192 GB requested, 64 MB allowed resident. The headroom is for
	// allocator variation, not for a leak, which would be three orders of
	// magnitude larger.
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
