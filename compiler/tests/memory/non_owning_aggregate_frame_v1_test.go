package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// The nineteenth slice: a frame handed an aggregate it does not own, which
// stores scalars through it. `lib.core.assets.asset_declare(store: inout
// AssetStore, ...)` is the shape in the tree, and `put` below is it in
// miniature -- a borrowed hand-off to a reader, then an element store and a
// field store.
//
// What was measured before the slice: the frame was marked `aggregate
// transfer` solely by the `find(store, value)` argument, because the signature
// rule never marks an `inout` parameter. Delete that one call and the same
// writing frame already built. So the only thing standing between this shape
// and the canonical lane was the refusal of the two stores.
//
// Why the stores are safe is the whole argument, and it is a counting one:
// neither store creates an allocation, neither strands one, and neither moves
// one. The element type of an admitted slice field is always scalar, so what
// lands there is a copy. The frame's release plan is empty before and after,
// and an empty plan is canonical by construction.
const nonOwningMutatingFrameSourceV1 = `
struct Store:
    words: []i32
    count: Int

func pack(words: []i32) -> Store:
    return Store(words: words, count: 0)

func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

func put(store: inout Store, value: i32) -> Int:
    let existing: Int = find(store, value)
    if existing >= 0:
        return existing
    store.words[store.count] = value
    store.count = store.count + 1
    return store.count

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var store: Store = pack(words)
    let first: Int = put(store, 7)
    let again: Int = put(store, 7)
    return store.words[0] + store.count + first + again - 9
`

// End to end: the first call stores through the aggregate and reports the new
// count, the second finds what the first wrote and stores nothing, and the
// caller reads both fields back afterwards. A wrong byte anywhere in that
// chain moves the total.
func TestNonOwningMutatingFrameRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-mutating-frame",
		nonOwningMutatingFrameSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func TestNonOwningMutatingFrameValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningMutatingFrameSourceV1,
		"- 9",
		"- 8",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-mutating-frame-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a double free, and neither can tell
// either from a leak. Two million passes, each allocating 4096 bytes, handing
// it to a reader and writing through it twice -- 8.2 GB if the allocation the
// stores land in is never freed, and a crash if a store made a second claim
// on it.
func TestNonOwningMutatingFrameReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Store:
    words: []i32
    count: Int

func pack(words: []i32) -> Store:
    return Store(words: words, count: 0)

func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

func put(store: inout Store, value: i32) -> Int:
    let existing: Int = find(store, value)
    if existing >= 0:
        return existing
    store.words[store.count] = value
    store.count = store.count + 1
    return store.count

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    var store: Store = pack(words)
    let first: Int = put(store, 7)
    let again: Int = put(store, 7)
    return store.words[0] + store.count + first + again - 9

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < 2000000:
        acc = acc + step(1)
        i = i + 1
    return acc
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-mutating-frame-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 mutating passes under a 4 GB cap: %v\n%s",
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

// The store this slice did not admit, kept refused end to end. Overwriting a
// field that carries an allocation strands the one the field held and adopts
// another in its place, which is the frame deciding what the struct owns --
// the one thing a frame that owns nothing never does.
func TestNonOwningAggregateFrameQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-frame-refused",
		`
struct Store:
    words: []i32
    count: Int

func pack(words: []i32) -> Store:
    return Store(words: words, count: 0)

func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

func adopt(store: inout Store, other: Store) -> Int:
    let existing: Int = find(store, 0)
    store.words = other.words
    return existing

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var spare: []i32 = core.make_i32(4)
    var store: Store = pack(words)
    var other: Store = pack(spare)
    return adopt(store, other) + 1
`,
	)
	if err == nil {
		t.Fatal("the adopting store built, want a release diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}
