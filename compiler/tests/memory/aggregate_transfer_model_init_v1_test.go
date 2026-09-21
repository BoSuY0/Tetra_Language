package memory_test

import (
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
)

// The transfer proof's producing frame, at the size the corpus actually
// writes it: the struct bound to a local, a scalar written into one of its own
// fields on every giving-up path, a header zeroed inside the allocation it
// carries, and the local handed to a borrowing helper on the way.
//
// `lib.core.text.model_init(bytes: []u8, words: []i32, ...) -> TextModel` is
// the corpus site, and 24 rows stopped there. The frame allocates nothing: the
// two slices were born in the caller, so this frame never held a release for
// either and has none to skip. What it writes lands inside allocations the
// caller already owns, and the struct carries both of them out on the return.
//
// What this file measures is the other end of that: the caller receiving a
// struct with two owned fields releases both, exactly once each, with the
// writes this frame made still visible.
const aggregateTransferModelSourceV1 = `
struct Model:
    bytes: []u8
    words: []i32
    capacity: Int
    limit: Int

func header_words() -> Int:
    return 4

func line_base(model: borrow Model) -> Int:
    return 1

func model_init(bytes: []u8, words: []i32, capacity: Int, limit: Int) -> Model
uses mem:
    var model: Model = Model(
        bytes: bytes,
        words: words,
        capacity: capacity,
        limit: limit,
    )
    if capacity <= 0 || limit <= 0:
        model.capacity = -1
        return model
    if header_words() > words.len:
        model.capacity = -1
        return model
    var i: Int = 0
    while i < header_words():
        model.words[i] = 0
        i = i + 1
    model.words[0] = 7
    model.words[line_base(model)] = 35
    return model

func step() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(1024)
    var slots: []i32 = core.make_i32(1024)
    let model: Model = model_init(raw, slots, 1024, 8)
    return model.words[0] + model.words[1] + model.capacity - 1066
`

const aggregateTransferModelMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the loop store, the two direct element stores and the scalar
// field all have to survive the transfer, or the total is wrong and the exit
// code is non-zero.
func TestAggregateTransferModelRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-transfer-model",
		aggregateTransferModelSourceV1+aggregateTransferModelMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func TestAggregateTransferModelValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateTransferModelSourceV1+aggregateTransferModelMainV1,
		"- 1066",
		"- 1067",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-transfer-model-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak, and this frame hands out two
// allocations at once. Two million rounds allocate 1 KB and 4 KB each -- 10 GB
// if either is missed -- under an address-space cap well below that. The
// reference build proves the cap binds.
func TestAggregateTransferModelReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := aggregateTransferModelSourceV1 + `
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
		"aggregate-transfer-model-soak",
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
			"2000000 rounds of a 1024-byte and a 4096-byte allocation under a 4 GB cap: %v\n%s",
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	// 10.24 GB requested, 64 MB allowed resident. The headroom is for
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
