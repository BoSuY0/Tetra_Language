package memory_test

import (
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
)

// The constructor: clamp the argument, allocate on the path that always runs,
// pack the result and hand it out at the one exit.
//
// `lib.core.block.tree_init(capacity: Int) -> BlockTree` is the corpus site,
// and 19 rows stopped there. Its `if safe_capacity < 0` is the whole reason:
// the escape proof read any control flow as a reason to quarantine, although
// the branch it refused holds neither the birth nor the exit. What this
// program pins is that the accounting still adds up when the branch is there
// -- one allocation, made once whichever way the guard went, freed by the
// caller that received it and by nobody here.
//
// The two calls inside the struct literal are the other half. `node_stride`
// stands between the allocation and the hand-off, and PLIR's window check
// refuses a call there for fear of an unwind. This frame declares no throws
// type, so the language will not let it hold a call that can unwind: a bare
// call to a throwing function is refused with "requires try", and `try` itself
// with "only allowed in throwing functions". Both measured at the call site.
const branchGuardAggregateEscapeSourceV1 = `
struct Tree:
    storage: []i32
    len: Int
    capacity: Int

func node_stride() -> Int:
    return 4

func tree_init(capacity: Int) -> Tree
uses alloc, mem:
    var safe: Int = capacity
    if safe < 0:
        safe = 0
    let storage: []i32 = core.make_i32(safe * node_stride())
    return Tree(storage: storage, len: 0, capacity: safe)

func step() -> Int
uses alloc, mem:
    let tree: Tree = tree_init(256)
    return tree.capacity + tree.storage.len - 1280

func step_clamped() -> Int
uses alloc, mem:
    let tree: Tree = tree_init(0 - 8)
    return tree.capacity + tree.storage.len
`

const branchGuardAggregateEscapeMainV1 = `
func main() -> Int
uses alloc, mem:
    return step() + step_clamped()
`

// End to end, both ways through the guard: 256 gives 256 nodes of 4 words, and
// a negative capacity gives an empty allocation rather than a negative one.
func TestBranchGuardAggregateEscapeRunsNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"branch-guard-aggregate-escape",
		branchGuardAggregateEscapeSourceV1+
			branchGuardAggregateEscapeMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func TestBranchGuardAggregateEscapeValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		branchGuardAggregateEscapeSourceV1+
			branchGuardAggregateEscapeMainV1,
		"- 1280",
		"- 1281",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"branch-guard-aggregate-escape-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak, and it cannot tell one
// release from two either. Two million rounds allocate 4 KB each -- 8 GB if
// the allocation handed out of the guarded frame is never freed -- under an
// address-space cap well below that, and a second claimant would abort.
func TestBranchGuardAggregateEscapeReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := branchGuardAggregateEscapeSourceV1 + `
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
		"branch-guard-aggregate-escape-soak",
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
