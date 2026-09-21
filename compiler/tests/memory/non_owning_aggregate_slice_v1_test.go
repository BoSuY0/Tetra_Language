package memory_test

import (
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
)

// A frame handed an aggregate it does not own, and a borrowed slice beside it
// that it writes the answer into.
//
// `lib.core.text.font_pack_append_ready_handle(table: borrow FontPackTable,
// pack: Int, out_handles: inout []i32, out_index: Int)` is the corpus site,
// and 24 rows stopped there. The frame acquires nothing: it reads the
// aggregate, asks a borrowing helper, and stores a scalar into a slice the
// caller owns. An empty release plan is canonical by construction, which is
// the whole of the carve-out -- what this file measures is that the plan
// really is empty on both sides, so the caller's two allocations are released
// once each and neither is released here as well.
const nonOwningAggregateSliceSourceV1 = `
struct Table:
    words: []i32

func make_table() -> Table
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    words[1] = 42
    return Table(words: words)

func lookup(table: borrow Table, key: Int) -> Int
uses mem:
    if key < 0 || key >= table.words.len:
        return 0
    return table.words[key]

func append_ready(
    table: borrow Table,
    key: Int,
    out_handles: inout []i32,
    out_index: Int
) -> Int
uses mem:
    if out_index < 0 || out_index >= out_handles.len:
        return -1
    let handle: Int = lookup(table, key)
    if handle <= 0:
        return -2
    out_handles[out_index] = handle
    return 0

func step() -> Int
uses alloc, mem:
    var sink: []i32 = core.make_i32(1024)
    let table: Table = make_table()
    let rc: Int = append_ready(table, 1, sink, 0)
    return rc + sink[0] - 42
`

const nonOwningAggregateSliceMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the caller allocates both, the frame writes through the
// borrowed slice, and the caller reads its own allocation back. A non-zero
// exit means the store did not land where the caller could see it.
func TestNonOwningAggregateSliceRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-slice",
		nonOwningAggregateSliceSourceV1+nonOwningAggregateSliceMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func TestNonOwningAggregateSliceValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateSliceSourceV1+nonOwningAggregateSliceMainV1,
		"- 42",
		"- 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-slice-wrong",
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
// 4 KB twice each -- 16 GB if nothing is freed -- under an address-space cap
// well below that. The reference build proves the cap binds.
func TestNonOwningAggregateSliceReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateSliceSourceV1 + `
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
		"non-owning-aggregate-slice-soak",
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
			"2000000 rounds of two 4096-byte allocations under a 4 GB cap: %v\n%s",
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	// 16.384 GB requested, 64 MB allowed resident. The measured figure is
	// 8,264 kB; the headroom is for allocator variation, not for a leak,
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
