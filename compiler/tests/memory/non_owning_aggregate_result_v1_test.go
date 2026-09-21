package memory_test

import (
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
)

// A frame handed a slice it does not own, which writes scalars through it and
// ends by naming it inside the struct it returns.
//
// `lib.core.scene.layout_constraints(values: inout []i32, ...) ->
// LayoutConstraints` is the corpus site and the whole shape: 43 scalar words
// written through the `inout` slice, then `LayoutConstraints(values: values)`.
// 23 corpus rows stopped there, and the same slice cleared them all.
//
// The returned struct is a second *name* for the caller's allocation: `ptr`
// and `len` are copied into its field and the allocation stays exactly where
// the caller left it. The producing frame therefore has no release to plan,
// and the caller's is unchanged -- which is what a leak measurement can see
// and an exit code cannot. `borrow` never reaches this shape: the checker
// refuses it outright with "aggregate ... contains borrowed slice field ...
// that cannot escape through owned return", measured on linux-x64.
const nonOwningAggregateResultSourceV1 = `
struct Props:
    values: []i32

func props_word_count() -> Int:
    return 8

func make_props(values: inout []i32, seed: Int) -> Props
uses mem:
    if values.len < props_word_count():
        return Props(values: values)
    var i: Int = 0
    while i < props_word_count():
        values[i] = seed + i
        i = i + 1
    return Props(values: values)

func read_props(props: Props, index: Int) -> Int:
    if index < 0 || index >= props.values.len:
        return 0
    return props.values[index]

func step() -> Int
uses alloc, mem:
    var raw: []i32 = core.make_i32(1024)
    let props: Props = make_props(raw, 5)
    return read_props(props, 0) + read_props(props, 7) + raw[3] - 25
`

const nonOwningAggregateResultMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the writes made through the `inout` slice have to be visible
// both through the returned view and through the caller's own binding, or the
// total is wrong and the exit code is non-zero.
func TestNonOwningAggregateResultRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-result",
		nonOwningAggregateResultSourceV1+nonOwningAggregateResultMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func TestNonOwningAggregateResultValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateResultSourceV1+nonOwningAggregateResultMainV1,
		"- 25",
		"- 26",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-result-wrong",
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
// the view's field is never freed -- under an address-space cap well below
// that, and a second claimant on the same allocation would abort instead.
func TestNonOwningAggregateResultReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateResultSourceV1 + `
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
		"non-owning-aggregate-result-soak",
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
