package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// The twenty-fourth slice: the pass-through may branch, may receive its
// aggregate from a call instead of writing the literal itself, and may hand
// that aggregate to a filler that writes through it.
//
// `lib.core.i18n.catalog_build` is the corpus row, and it needed all three at
// once -- it chooses a catalogue per locale, it calls `catalog_empty` rather
// than writing a struct literal, and it calls `catalog_append` seven times
// before returning. Two corpus rows build on v2 because of it.
//
// The argument never moved: a frame that allocates nothing holds no release,
// so the slices it was handed go back to the caller inside the value it
// returns, whichever path runs. What these tests add is the runtime half --
// that the aggregate really does carry the allocation out, that the caller
// really does release it, and that the two boundaries the slice stopped at
// still refuse.

// aggregateBranchingPassThroughSourceV1 is the catalogue shape reduced to what
// runs: a producer, a filler that mutates through `inout`, and a builder that
// branches between them.
const aggregateBranchingPassThroughSourceV1 = `
struct Cat:
    words: []i32
    bytes: []u8
    count: Int

func cat_empty(words: []i32, bytes: []u8, tag: Int) -> Cat:
    return Cat(words: words, bytes: bytes, count: tag)

func cat_append(cat: inout Cat, key: Int) -> Int:
    cat.count = cat.count + key
    return cat.count

func build(words: []i32, bytes: []u8, tag: Int) -> Cat:
    var cat: Cat = cat_empty(words, bytes, tag)
    if bytes.len < 4:
        return cat_empty(words, bytes, 0)
    let _first: Int = cat_append(cat, 1)
    return cat

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var bytes: []u8 = core.make_u8(8)
    bytes[0] = 7
    let cat: Cat = build(words, bytes, 41)
    if cat.count == 42:
        return cat.bytes[0] - 7
    return cat.count
`

// End to end: the caller allocates both slices, the builder packs them through
// a call, mutates the aggregate through `inout`, takes the long branch, and
// the caller reads an element back out of what it got.
func TestAggregateBranchingPassThroughRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-branching-pass-through",
		aggregateBranchingPassThroughSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
// Moving the expected count takes the other exit, which returns the count the
// filler actually produced.
func TestAggregateBranchingPassThroughValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateBranchingPassThroughSourceV1,
		"cat.count == 42",
		"cat.count == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-branching-pass-through-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong count still exited zero")
	}
}

// The pass-through is the frame that would leak if the slices did not actually
// come back: it hands them to a callee, takes a branch, mutates through a
// second callee and returns. Two million passes, each allocating 4 KB and 16
// bytes -- 8.2 GB if the caller's plan never fires -- under an address-space
// cap far below that, with the 1 GB reference cap proving the 4 GB result
// means something.
func TestAggregateBranchingPassThroughReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Cat:
    words: []i32
    bytes: []u8
    count: Int

func cat_empty(words: []i32, bytes: []u8, tag: Int) -> Cat:
    return Cat(words: words, bytes: bytes, count: tag)

func cat_append(cat: inout Cat, key: Int) -> Int:
    cat.count = cat.count + key
    return cat.count

func build(words: []i32, bytes: []u8, tag: Int) -> Cat:
    var cat: Cat = cat_empty(words, bytes, tag)
    if bytes.len < 4:
        return cat_empty(words, bytes, 0)
    let _first: Int = cat_append(cat, 1)
    return cat

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    let cat: Cat = build(words, bytes, 41)
    return cat.bytes[0] - 7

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
		"aggregate-branching-pass-through-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 pass-through calls under a 4 GB cap: %v\n%s",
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

// The boundary the whole carve-out is drawn around, kept end to end and now
// with a branch in front of it: an allocation born in the producing frame and
// returned inside the struct. That is the measured segfault, and a branch does
// not make it safer.
func TestAggregateBranchingPassThroughLocalBirthQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-branching-pass-through-birth",
		`
struct Cat:
    words: []i32
    bytes: []u8
    count: Int

func build(words: []i32, tag: Int) -> Cat
uses alloc, mem:
    var bytes: []u8 = core.make_u8(8)
    if tag < 1:
        return Cat(words: words, bytes: bytes, count: 0)
    return Cat(words: words, bytes: bytes, count: tag)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let cat: Cat = build(words, 41)
    return cat.count - 41
`,
	)
	if err == nil {
		t.Fatal("an allocation born in the frame built, want a diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}

// The boundary the filler rule stopped at: a callee that hands the aggregate
// back inside another allocation-bearing value. It could repack the slices
// into a second struct that escapes, and this proof has nothing to say about
// where that one goes.
func TestAggregateBranchingPassThroughRepackQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-branching-pass-through-repack",
		`
struct Cat:
    words: []i32
    bytes: []u8
    count: Int

func cat_empty(words: []i32, bytes: []u8, tag: Int) -> Cat:
    return Cat(words: words, bytes: bytes, count: tag)

func cat_again(cat: inout Cat) -> Cat:
    return Cat(words: cat.words, bytes: cat.bytes, count: 0)

func build(words: []i32, bytes: []u8, tag: Int) -> Cat:
    var cat: Cat = cat_empty(words, bytes, tag)
    let _copy: Cat = cat_again(cat)
    return cat

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var bytes: []u8 = core.make_u8(8)
    let cat: Cat = build(words, bytes, 41)
    return cat.count - 41
`,
	)
	if err == nil {
		t.Fatal("a repacking callee built, want a diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}
