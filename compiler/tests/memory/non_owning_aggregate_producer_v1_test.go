package memory_test

import (
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
)

// The same non-owning frame as the returned view, with the struct packed one
// call down instead of here.
//
// `lib.core.scene.asset_at(arena: borrow SceneArena, value: AssetRef,
// hash_words: inout []i32) -> AssetProps` is the corpus site: it writes eight
// words through the lent slice and ends at `asset_props(..., hash_words,
// ...)`, reaching the same producer through `asset_props_empty` on its two
// early exits. 23 corpus rows stopped there.
//
// Nothing in the chain owns the allocation. The producer cannot mint one --
// it does not declare `alloc`, and Tetra propagates that effect through calls
// -- and it takes the slice `inout`, so what it packs is what it was lent.
// The struct that comes back is a second name for the caller's allocation,
// exactly as it was when this frame built the struct itself, so no frame here
// plans a release and the caller's is unchanged.
const nonOwningAggregateProducerSourceV1 = `
struct Props:
    hash_words: []i32
    kind: Int

func props_word_count() -> Int:
    return 8

func asset_props(kind: Int, hash_words: inout []i32) -> Props:
    return Props(hash_words: hash_words, kind: kind)

func asset_props_empty(hash_words: inout []i32) -> Props:
    return asset_props(0, hash_words)

func asset_at(hash_words: inout []i32, kind: Int) -> Props
uses mem:
    if kind <= 0:
        return asset_props_empty(hash_words)
    if hash_words.len < props_word_count():
        return asset_props_empty(hash_words)
    var i: Int = 0
    while i < props_word_count():
        hash_words[i] = kind + i
        i = i + 1
    return asset_props(kind, hash_words)

func read_props(props: Props, index: Int) -> Int:
    if index < 0 || index >= props.hash_words.len:
        return 0
    return props.hash_words[index]

func step() -> Int
uses alloc, mem:
    var raw: []i32 = core.make_i32(1024)
    let props: Props = asset_at(raw, 5)
    return read_props(props, 0) + read_props(props, 7) +
        props.kind + raw[3] - 30
`

const nonOwningAggregateProducerMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the writes made here have to be visible through the struct the
// producer packed and through the caller's own binding, or the total is wrong
// and the exit code is non-zero.
func TestNonOwningAggregateProducerRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-producer",
		nonOwningAggregateProducerSourceV1+
			nonOwningAggregateProducerMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func TestNonOwningAggregateProducerValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateProducerSourceV1+
			nonOwningAggregateProducerMainV1,
		"- 30",
		"- 31",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-producer-wrong",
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
// the packed struct's field is never freed -- under an address-space cap well
// below that, and a second claimant on the same allocation would abort.
func TestNonOwningAggregateProducerReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateProducerSourceV1 + `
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
		"non-owning-aggregate-producer-soak",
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
