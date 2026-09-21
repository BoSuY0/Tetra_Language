package memory_test

import (
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
)

// A frame that hands its owned slice parameters to a helper and installs what
// the helper returns as a *nested* field of the struct it returns.
//
// `lib.core.scene.window_init(words: []i32, bytes: []u8, window_id: Int) ->
// WindowRuntime` is the corpus site and the whole shape:
//
//	return WindowRuntime(
//	    scene: arena_init_for_window(words, bytes, window_id),
//	    width_26_6: 800 * 64,
//	    ...
//	)
//
// 23 corpus rows stopped there. Two rules had to give way for it: the owned
// field set refused a field that carries an allocation without being one, and
// the source count had to equal the owned field count -- two slices into one
// nested field never could.
//
// The transfer argument is unchanged by the extra hop. Both allocations were
// born in the caller's frame, this frame allocates nothing, and both leave
// inside the value it returns. What the callee did with them is not
// re-derived: a plain owned allocation slice parameter is not the callee's to
// free, so it was either read or moved into the aggregate it returns.
const aggregateNestedProducerSourceV1 = `
struct Arena:
    words: []i32
    text: []u8
    epoch: Int

struct Runtime:
    scene: Arena
    width: Int

func arena_init(words: []i32, text: []u8, id: Int) -> Arena:
    if id <= 0:
        return Arena(words: words, text: text, epoch: -1)
    return Arena(words: words, text: text, epoch: id)

func window_init(words: []i32, text: []u8, id: Int) -> Runtime:
    return Runtime(scene: arena_init(words, text, id), width: 800)

func step() -> Int
uses alloc, mem:
    var w: []i32 = core.make_i32(512)
    var t: []u8 = core.make_u8(2048)
    let rt: Runtime = window_init(w, t, 3)
    return rt.scene.epoch + rt.width - 803
`

const aggregateNestedProducerMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: both slices have to survive the two hops intact, and the epoch
// the callee chose has to reach the caller, or the total is wrong and the
// exit code is non-zero.
func TestAggregateNestedProducerRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-nested-producer",
		aggregateNestedProducerSourceV1+aggregateNestedProducerMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func TestAggregateNestedProducerValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateNestedProducerSourceV1+aggregateNestedProducerMainV1,
		"- 803",
		"- 804",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-nested-producer-wrong",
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
// 2 KB and 2 KB each -- 8 GB if the nested field's two slices are never freed
// -- under an address-space cap well below that. The reference build proves
// the cap binds.
func TestAggregateNestedProducerReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := aggregateNestedProducerSourceV1 + `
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
		"aggregate-nested-producer-soak",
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
			"2000000 rounds of two 2048-byte allocations under a 4 GB cap: %v\n%s",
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
