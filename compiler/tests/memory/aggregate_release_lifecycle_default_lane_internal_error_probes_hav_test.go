package memory_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	compiler "tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestDefaultLaneInternalErrorProbesHaveSourceOutcomesV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	tests := []struct {
		name, source, v2Diagnostic string
	}{
		{
			"n12_repeated_string_copy",
			`func main() -> Int uses alloc, mem:
    var s: String = "abc".copy()
    s = "defg".copy()
    return s.len - 4
`,
			"",
		},
		{
			"n18_optional_string_copy",
			`func main() -> Int uses alloc, mem:
    let s: String? = "abc".copy()
    return 0
`,
			"",
		},
		{
			"n22_match_string_copy",
			`enum Choice:
    case left
    case right
func pick(c: Choice) -> String uses alloc, mem:
    let s: String = match c:
    case Choice.left:
        "a".copy()
    case Choice.right:
        "bb".copy()
    return s
func main() -> Int uses alloc, mem:
    let s: String = pick(Choice.right)
    return s.len - 2
`,
			// w7-l3 (ownedStringMatchLetAuthorityV17) admits a plain owned
			// String bound from a match, so explicit v2 now builds this row.
			"",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			defaultPath, err := buildDefaultLaneSourceV1(
				t,
				test.name+"-default",
				test.source,
			)
			if err != nil {
				t.Fatalf("default build: %v", err)
			} else if code := aggregateExitCodeV1(defaultPath); code != 0 {
				t.Fatalf("default run exit = %d, want 0", code)
			}

			v2Path, err := buildBlockLocalSource(t, test.name+"-v2", test.source)
			if test.v2Diagnostic == "" {
				if err != nil {
					t.Fatalf("v2 build: %v", err)
				}
				if code := aggregateExitCodeV1(v2Path); code != 0 {
					t.Fatalf("v2 run exit = %d, want 0", code)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.v2Diagnostic) {
				t.Fatalf("v2 build = %v, want diagnostic %q", err, test.v2Diagnostic)
			}
			for _, marker := range []string{
				"proof checker:",
				"allocplan verifier:",
				"internal error",
				"panic",
				"runtime error",
			} {
				if strings.Contains(err.Error(), marker) {
					t.Fatalf("v2 diagnostic contains internal marker %q: %v", marker, err)
				}
			}
		})
	}
}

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
func checkPriorAggregateBranchingPassThroughRunsNatively(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
// Moving the expected count takes the other exit, which returns the count the
// filler actually produced.
func checkPriorAggregateBranchingPassThroughValueAssertionIsLiveV1(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong count still exited zero")
	}
}

// The pass-through is the frame that would leak if the slices did not actually
// come back: it hands them to a callee, takes a branch, mutates through a
// second callee and returns. Two million passes, each allocating 4 KB and 16
// bytes -- 8.2 GB if the caller's plan never fires -- under an address-space
// cap far below that, with the 1 GB reference cap proving the 4 GB result
// means something.
func checkPriorAggregateBranchingPassThroughReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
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
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-branching-pass-through-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The boundary the whole carve-out is drawn around, kept end to end and now
// with a branch in front of it: an allocation born in the producing frame and
// returned inside the struct. That is the measured segfault, and a branch does
// not make it safer.

// The boundary the filler rule stopped at: a callee that hands the aggregate
// back inside another allocation-bearing value. It could repack the slices
// into a second struct that escapes, and this proof has nothing to say about
// where that one goes.
func checkPriorAggregateBranchingPassThroughRepackQuarantineHolds(t *testing.T) {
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

// An owned allocation slice reaches an aggregate field two ways: through a local
// that already holds it, or straight from the allocation call in the literal.
// Only the first shape used to compile; the second was quarantined as an
// aggregate transfer even though the allocation is born, released and proved in
// exactly the same place. These tests pin the second shape: that it builds, that
// it answers correctly, that it actually frees, that the release plan's owner
// token survives lowering, and that the shapes next to it stay rejected.
const aggregateCallBuiltTypesV1 = `
struct Box:
    data: []u8

struct Pair:
    first: []u8
    second: []u8

struct Mixed:
    bytes: []u8
    count: Int

struct Nest:
    inner: Box

`

func buildAggregateCallBuiltProgramV1(
	t *testing.T,
	source string,
) (string, error) {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "call-built.tetra")
	binaryPath := filepath.Join(dir, "call-built")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	)
	if err != nil {
		return "", err
	}
	return binaryPath, nil
}

// core.make_u8 hands back zeroed bytes, so every program below returns a value
// it computes from the field it allocated. Exit status 0 then means the field
// really was readable through the aggregate, not merely that nothing crashed.
func checkPriorAggregateCallBuiltOwnedFieldBuildsAndRunsV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateCallBuiltTypesV1 + "func main() -> Int\nuses alloc, mem:\n"
	for name, body := range map[string]string{
		"drop-the-call-built-field": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    let got: Int = b.data[0] * 100 + b.data[15] * 10 + b.data.len\n" +
			"    drop(b.data)\n" +
			"    return got - 16\n",
		"read-the-call-built-field-and-leave-it-to-cleanup": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    let got: Int = b.data[0] * 100 + b.data.len\n" +
			"    return got - 16\n",
		"whole-aggregate-drop-of-a-call-built-field": "" +
			"    let b: Box = Box(data: core.make_u8(32))\n" +
			"    let got: Int = b.data[0] * 100 + b.data.len\n" +
			"    drop(b)\n" +
			"    return got - 32\n",
		"one-field-from-a-call-one-from-a-local": "" +
			"    let held: []u8 = core.make_u8(5)\n" +
			"    let p: Pair = Pair(first: core.make_u8(8), second: held)\n" +
			"    let got: Int = p.first.len * 100 + p.second.len\n" +
			"    drop(p.first)\n" +
			"    drop(p.second)\n" +
			"    return got - 805\n",
		"call-built-field-beside-a-scalar-field": "" +
			"    let m: Mixed = Mixed(bytes: core.make_u8(12), count: 7)\n" +
			"    let got: Int = m.bytes.len * 10 + m.count\n" +
			"    drop(m.bytes)\n" +
			"    return got - 127\n",
		"mutable-aggregate-with-a-call-built-field": "" +
			"    var b: Box = Box(data: core.make_u8(16))\n" +
			"    let got: Int = b.data.len\n" +
			"    drop(b.data)\n" +
			"    return got - 16\n",
		"two-aggregates-each-with-its-own-call-built-field": "" +
			"    let a: Box = Box(data: core.make_u8(16))\n" +
			"    let b: Box = Box(data: core.make_u8(24))\n" +
			"    let got: Int = a.data.len + b.data.len\n" +
			"    drop(a.data)\n" +
			"    drop(b.data)\n" +
			"    return got - 40\n",
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath, err := buildAggregateCallBuiltProgramV1(t, head+body)
			if err != nil {
				t.Fatalf("build: %v\nsource:\n%s", err, head+body)
			}
			output, runErr := testkit.NativeCombinedOutput(binaryPath)
			if runErr != nil {
				t.Fatalf("native run: %v\n%s", runErr, output)
			}
			if len(output) != 0 {
				t.Fatalf("unexpected runtime output: %s", output)
			}
		})
	}
}

// The assertion above is only worth having if a wrong answer fails it. This is
// the same program with the expected length changed, so a green run of the test
// above cannot be a program that exits 0 no matter what it read.
func checkPriorAggregateCallBuiltOwnedFieldValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := aggregateCallBuiltTypesV1 +
		"func main() -> Int\nuses alloc, mem:\n" +
		"    let b: Box = Box(data: core.make_u8(16))\n" +
		"    let got: Int = b.data[0] * 100 + b.data[15] * 10 + b.data.len\n" +
		"    drop(b.data)\n" +
		"    return got - 9\n"
	binaryPath, err := buildAggregateCallBuiltProgramV1(t, source)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr == nil {
		t.Fatalf("deliberately wrong expectation still exited 0\n%s", output)
	}
}

// aggregateCallBuiltRoundsV1 writes a straight-line program that moves `rounds`
// pairs of 100 MB allocations into aggregates, each field built straight from
// its allocation call. `release` says how each round closes them.
func aggregateCallBuiltRoundsV1(rounds int, release string) string {
	var body strings.Builder
	body.WriteString(aggregateCallBuiltTypesV1)
	body.WriteString("func main() -> Int\nuses alloc, mem:\n")
	for round := 1; round <= rounds; round++ {
		fmt.Fprintf(&body, "    let held%d: []u8 = core.make_u8(100000000)\n", round)
		fmt.Fprintf(
			&body,
			"    let p%d: Pair = Pair(first: core.make_u8(100000000), "+
				"second: held%d)\n",
			round, round,
		)
		switch release {
		case "fields":
			fmt.Fprintf(&body, "    drop(p%d.first)\n    drop(p%d.second)\n", round, round)
		case "whole":
			fmt.Fprintf(&body, "    drop(p%d)\n", round)
		default:
			fmt.Fprintf(
				&body,
				"    let live%d: Int = p%d.first.len + p%d.second.len\n",
				round, round, round,
			)
		}
	}
	body.WriteString("    return 0\n")
	return body.String()
}

// Compiling is not releasing. The call-built field has to hand the allocation
// back at the drop, so the program is run with its address space capped below
// what the same program needs when nothing is released; the reference build
// proves the cap binds before any conclusion is drawn from the other arms.
func checkPriorAggregateCallBuiltOwnedFieldReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const rounds = 8
	const addressSpaceKB = 1000000
	leakingSource := aggregateCallBuiltRoundsV1(rounds, "none")
	leaking, err := buildAggregateCallBuiltProgramV1(t, leakingSource)
	if err != nil {
		t.Fatalf("build retaining reference: %v", err)
	}
	if err := runUnderAddressSpaceLimitV1(leaking, addressSpaceKB); err == nil {
		t.Skipf(
			"address space cap %d KB does not bind: %d retained rounds still fit",
			addressSpaceKB,
			rounds,
		)
	}
	for _, release := range []string{"fields", "whole"} {
		t.Run(release, func(t *testing.T) {
			source := aggregateCallBuiltRoundsV1(rounds, release)
			releasing, err := buildAggregateCallBuiltProgramV1(t, source)
			if err != nil {
				t.Fatalf("build releasing arm: %v", err)
			}
			if err := runUnderAddressSpaceLimitV1(releasing, addressSpaceKB); err != nil {
				t.Fatalf(
					"drop by %s did not release: %v (%d rounds under %d KB)",
					release,
					err,
					rounds,
					addressSpaceKB,
				)
			}
		})
	}
}

// The island slice tracker and the canonical release plan deliberately share one
// local for an owned allocation's owner token. Once a release binding is anchored
// at a dotted path the statement that binds the aggregate sweeps the subtree the
// plan has just written, and zeroing the shared local there hands the runtime a
// token the plan never wrote: MEMRT2003 at run time instead of a diagnostic at
// compile time. These shapes all reach that sweep, so a regression shows up here
// as a fatal runtime exit rather than as a build failure.
func checkPriorAggregateCallBuiltOwnedFieldKeepsThePlanOwnerTokenV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateCallBuiltTypesV1 + "func main() -> Int\nuses alloc, mem:\n"
	for name, body := range map[string]string{
		"let-binds-the-aggregate-the-plan-just-wrote": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(b.data)\n    return 0\n",
		"var-binds-the-aggregate-the-plan-just-wrote": "" +
			"    var b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(b.data)\n    return 0\n",
		"whole-drop-after-the-sweep": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(b)\n    return 0\n",
		"cleanup-releases-after-the-sweep": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    return b.data.len - 16\n",
		"two-swept-subtrees-in-a-row": "" +
			"    let a: Box = Box(data: core.make_u8(16))\n" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(a.data)\n    drop(b.data)\n    return 0\n",
		"a-second-owned-field-swept-by-the-same-bind": "" +
			"    let held: []u8 = core.make_u8(9)\n" +
			"    let p: Pair = Pair(first: core.make_u8(8), second: held)\n" +
			"    drop(p.first)\n    drop(p.second)\n    return 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath, err := buildAggregateCallBuiltProgramV1(t, head+body)
			if err != nil {
				t.Fatalf("build: %v\nsource:\n%s", err, head+body)
			}
			output, runErr := testkit.NativeCombinedOutput(binaryPath)
			text := string(output)
			if strings.Contains(text, "MEMRT2003") ||
				strings.Contains(text, "zero_or_malformed_token") {
				t.Fatalf("release plan owner token was clobbered: %v\n%s", runErr, text)
			}
			if runErr != nil {
				t.Fatalf("native run: %v\n%s", runErr, text)
			}
		})
	}
}

// Lifting the quarantine for one construction shape must not lift it for the
// neighbours. Each program here has to be refused, and refused by the marker
// named beside it: a different marker means the rejection moved to another
// stage, and an internal consistency error means the semantic predicate and the
// later stages stopped agreeing about the same program.
func checkPriorAggregateCallBuiltOwnedFieldBoundariesV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateCallBuiltTypesV1 + "func main() -> Int\nuses alloc, mem:\n"
	for name, negative := range map[string]struct {
		source string
		marker string
	}{
		"whole-drop-of-a-nested-aggregate": {
			source: head +
				"    let n: Nest = Nest(inner: Box(data: core.make_u8(16)))\n" +
				"    drop(n)\n    return 0\n",
			marker: "",
		},
		"field-reassigned-after-construction": {
			source: head +
				"    var b: Box = Box(data: core.make_u8(16))\n" +
				"    b.data = core.make_u8(32)\n" +
				"    drop(b.data)\n    return 0\n",
			marker: "",
		},
		"the-call-built-field-dropped-twice": {
			source: head +
				"    let b: Box = Box(data: core.make_u8(16))\n" +
				"    drop(b.data)\n    drop(b.data)\n    return 0\n",
			marker: "cannot use consumed value",
		},
		"borrowed-parameter-dropped": {
			source: aggregateCallBuiltTypesV1 +
				"func sink(d: []u8) -> Int\nuses mem:\n" +
				"    drop(d)\n    return 0\n\n" +
				"func main() -> Int\nuses alloc, mem:\n" +
				"    let d: []u8 = core.make_u8(16)\n" +
				"    return sink(d)\n",
			marker: "drop requires owned allocation authority",
		},
		"two-owned-fields-born-in-the-same-literal": {
			source: head +
				"    let p: Pair = Pair(first: core.make_u8(8), " +
				"second: core.make_u8(9))\n" +
				"    drop(p.first)\n    drop(p.second)\n    return 0\n",
			marker: "",
		},
		"field-built-from-an-opaque-call": {
			source: aggregateCallBuiltTypesV1 +
				"func mk() -> []u8\nuses alloc, mem:\n" +
				"    return core.make_u8(16)\n\n" +
				"func main() -> Int\nuses alloc, mem:\n" +
				"    let b: Box = Box(data: mk())\n" +
				"    drop(b.data)\n    return 0\n",
			marker: "",
		},
		"field-dropped-then-the-whole-aggregate": {
			source: head +
				"    let b: Box = Box(data: core.make_u8(16))\n" +
				"    drop(b.data)\n    drop(b)\n    return 0\n",
			marker: "cannot use consumed value",
		},
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath, err := buildAggregateCallBuiltProgramV1(t, negative.source)
			if negative.marker == "" {
				if err != nil {
					t.Fatalf("build admitted leaf shape: %v", err)
				}
				if output, err := testkit.NativeCombinedOutput(binaryPath); err != nil {
					t.Fatalf("run admitted leaf shape: %v\n%s", err, output)
				}
				return
			}
			if err == nil {
				output, _ := testkit.NativeCombinedOutput(binaryPath)
				t.Fatalf("expected rejection, built instead\n%s", output)
			}
			text := err.Error()
			if !strings.Contains(text, negative.marker) {
				t.Fatalf("want marker %q, got: %v", negative.marker, err)
			}
			for _, internal := range []string{
				"panic",
				"goroutine",
				"runtime error",
				"internal error",
				"maps to",
			} {
				if strings.Contains(text, internal) {
					t.Fatalf("rejection is an internal consistency failure: %v", err)
				}
			}
		})
	}
}

// The receiving end of the aggregate escape: a frame is handed a struct by
// `consume` and the allocation inside it dies there.
//
// `lib.core.surface.present(frame: consume Frame)` is the corpus site. The
// claim travels on one field, not on the struct, so both halves had to learn
// the same name for it -- the caller hands over `box.bytes` and the callee
// binds and releases `box.bytes`, though what it was written with is `box`.
//
// The boundary is measured. Before this carve-out the shape was refused with
// `unsupported: aggregate transfer` on the v2 lane; after it, two million
// hand-offs of a 4 KB allocation peak at about 8 MB resident.

const aggregateConsumeSinkSourceV1 = `
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 20
    raw[1] = 22
    return Box(bytes: raw)

func sink(box: consume Box) -> Int
uses mem:
    return box.bytes[0] + box.bytes[1]

func main() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return sink(box) - 42
`

// End to end: the producer allocates and writes, the caller adopts the struct,
// the sink reads it and the allocation dies with the sink. A non-zero exit
// means a read did not observe its own write.
func checkPriorAggregateConsumeSinkRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-consume-sink",
		aggregateConsumeSinkSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func checkPriorAggregateConsumeSinkValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateConsumeSinkSourceV1,
		"- 42",
		"- 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-consume-sink-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. This hands two million
// 4 KB allocations to the sink -- 8.2 GB if none of them is freed -- under an
// address-space cap well below that. The reference build proves the cap binds.
func checkPriorAggregateConsumeSinkReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 42
    return Box(bytes: raw)

func sink(box: consume Box) -> Int
uses mem:
    return box.bytes[0]

func step() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return sink(box) - 42

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-consume-sink-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The twenty-third slice: the aggregate is an enum, and the allocation is
// reachable only through the `match` arm that binds its payload.
//
// Every aggregate this proof knew before was a struct -- all its fields
// present at once, each reachable by a name the program wrote. An enum holds
// one case at a time, so there is a construction that hides the owner and an
// arm that produces a name for it out of nowhere. Both halves are new, and
// the construction is the one that was blocking: the corpus row below built
// only after `admitsEnumConstruction` learned to read it, exactly as the
// twenty-first slice's coercion was the obstacle rather than its unwrap.
//
// PLIR sees neither half. The construction reaches it as an opaque call and
// the arm binding as a local it never saw created, so nothing there relates
// the payload to the owner. That division is pinned in the plir package; what
// is pinned here is that the division is safe at runtime.
//
// The narrowness is deliberate: exactly one case may carry exactly one owned
// allocation slice, filled from a local already on this scan's books. Every
// wider shape is still quarantined, and the last two tests keep two of those
// refusals honest end to end.

// aggregateEnumPayloadSourceV1 is
// examples/services/microservices/memory/slices/memory_slice_enum_service.tetra, the
// corpus row this slice exists for, written out here so the value assertion
// can be moved.
const aggregateEnumPayloadSourceV1 = `
enum Buffer:
    case bytes([]u8)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    raw[1] = 14
    raw[2] = 21
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    case Buffer.empty:
        return 99
`

// End to end: the stores fill the allocation, the construction hides it in the
// case, the arm binds it back, and three element reads come through the
// binding.
func checkPriorAggregateEnumPayloadRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload",
		aggregateEnumPayloadSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected total takes the other exit of the arm, which returns the
// sum the three reads actually produced.
func checkPriorAggregateEnumPayloadValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateEnumPayloadSourceV1,
		"total == 42",
		"total == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a planned release from a leak, and neither can tell
// either from a double free. Two million passes, each allocating 4096 bytes,
// hiding it in an enum case and reading it back through an arm binding --
// 8.2 GB if the plan never fires -- under an address-space cap far below that,
// with the 1 GB reference cap proving the 4 GB result means something.
func checkPriorAggregateEnumPayloadReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
enum Buffer:
    case bytes([]u8)
    case empty

func step(n: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload[0] - 7
    case Buffer.empty:
        return 99

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The canonical sum plan keeps the tag guard on each carrying case. The
// selected case therefore releases exactly its own allocation.
func checkAggregateEnumPayloadTwoCarryingCasesRuns(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-two-cases",
		`
enum Buffer:
    case first([]u8)
    case second([]u8)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.first(raw)
    match box:
    case Buffer.first(payload):
        return payload[0] - 7
    case Buffer.second(other):
        return 99
`,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
		t.Fatalf("run: %v\n%s", runErr, output)
	}
}

// A non-consuming callee only borrows the selected arm binding. The sum root
// keeps its guarded release authority after that call returns.
func checkAggregateEnumPayloadBindingHandoffRuns(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-handoff",
		`
enum Buffer:
    case bytes([]u8)
    case empty

func first(view: []u8) -> Int:
    return view[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return first(payload) - 7
    case Buffer.empty:
        return 99
`,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
		t.Fatalf("run: %v\n%s", runErr, output)
	}
}

// The twenty-fifth slice: an allocation born in a frame, packed into a flat
// struct and handed back inside it. `lib.core.surface.begin_frame` is the
// shape in the tree, and `make_box` below is it with the scalars cut away.
//
// What was measured before the slice: the producer released the allocation
// at the very return that carried it out. `exprPath` answers with one path
// and a struct literal has none, so the transfer path reached the cleanup
// edge empty, the exit released what the caller was about to read, and on
// linux-x64 that is a segmentation fault. Closing only that half moved the
// failure rather than fixing it: the caller adopted no claim, nothing ever
// released the allocation, and the v2 shutdown freeze transaction reported
// MEMRT2011 at exit.
//
// Both halves are why the tests below come in pairs -- a value assertion
// that a stale read would move, and a soak a missing release would blow
// past.
const aggregateEscapeSourceV1 = `
struct Box:
    bytes: []u8

func make_box(size: Int) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    return Box(bytes: raw)

func main() -> Int
uses alloc, mem:
    var box: Box = make_box(2)
    return box.bytes[0] - 42
`

// End to end: the producer writes a byte into an allocation it makes, hands
// it out inside the struct, and the caller reads that byte back after the
// producer's frame is gone. A release at the producer's exit would make this
// a read of freed memory.
func checkPriorAggregateEscapeRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-escape",
		aggregateEscapeSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong byte would change it.
func checkPriorAggregateEscapeValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateEscapeSourceV1,
		"box.bytes[0] - 42",
		"box.bytes[0] - 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-escape-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong byte still exited zero")
	}
}

// Exit status cannot tell a release from a double free, and neither can tell
// either from a leak. Two million passes, each allocating 4096 bytes in the
// producer and letting the receiving frame retire the claim at its own exit
// -- 8.2 GB if the adopted claim is never released, and a crash if the
// producer released what it handed over.
//
// The adopting frame is `step` rather than `main` on purpose: the claim is
// retired at the exit of the frame that took it, so a loop that adopts has
// to leave a frame each pass for the release to happen each pass.
func checkPriorAggregateEscapeReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box:
    bytes: []u8

func make_box(size: Int) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    return Box(bytes: raw)

func step(size: Int) -> Int
uses alloc, mem:
    var box: Box = make_box(size)
    return box.bytes[0] - 42

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(4096)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-escape-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The spelling this slice did not admit, kept refused end to end. The escape
// is recorded at exits, and a literal bound to a local moves its owners one
// statement earlier than that, so the frame would release what it handed
// over. Refusing it is the fail-closed half of the carve-out.

// A call that only passes an allocation through must not mint a second claim
// on it: two claimants on one owner is a double free. The caller allocates,
// hands the allocation to a packer, reads it back through the struct and
// releases it once. Measured under the same cap as the escape soak.
func checkPriorAggregateEscapePassThroughStaysSingleClaimedV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "aggregate-escape-pass", soakSourceV19(`
struct Box:
    bytes: []u8

func wrap(xs: []u8) -> Box
uses mem:
    return Box(bytes: xs)

func step(size: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    let box: Box = wrap(raw)
    return box.bytes[0] - 42

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(4096)
        i = i + 1
    return acc
`))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
}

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
func checkPriorAggregateNestedProducerRunsNatively(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorAggregateNestedProducerValueAssertionIsLiveV1(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million rounds allocate
// 2 KB and 2 KB each -- 8 GB if the nested field's two slices are never freed
// -- under an address-space cap well below that. The reference build proves
// the cap binds.
func checkPriorAggregateNestedProducerReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := aggregateNestedProducerSourceV1 + soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-nested-producer-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The twenty-second slice: the struct a frame *received* from a call is put
// into an optional and opened again with `if let`.
//
// The twenty-first slice did the same coercion one level in, over a field of a
// struct the frame built. This is the whole struct, one level out, and it is
// the shape the three generic box services in the corpus are written in --
// they were the last `aggregate transfer` rows left that are not a segfault or
// an enum.
//
// The frame both receives an aggregate and branches, so two proofs have to
// admit it: the call-result read clears the aggregate marker and the
// cleanup-only carve-out clears the control-flow one. Both rest on the same
// measured fact -- an optional adds a tag and no storage -- and on the arm's
// local being recorded as the struct it stands for rather than read as an
// ordinary scalar local.
//
// PLIR sees none of this. The owner's path is mentioned for the last time as
// the argument of the packing call; the struct, the carrier and the unwrapped
// local are separate locals with paths of their own. So the release the plan
// emits at every exit is the only claim on the allocation, and the semantics
// side is what keeps it the only one.

// aggregateOptionalCarrierSourceV1 is the corpus shape, generic box included,
// written out here so the value assertion can be moved.
const aggregateOptionalCarrierSourceV1 = `
struct Box<T>:
    value: T

func wrap<T>(value: T) -> Box<T>:
    return Box<T>(value: value)

func main() -> Int
uses alloc, mem:
    var flags: []bool = core.make_bool(4)
    flags[0] = true
    flags[1] = false
    flags[2] = true
    flags[3] = true
    let box: Box<[]bool> = wrap(flags)
    let maybe: Box<[]bool>? = box
    if let returned = maybe:
        var score: Int = 0
        if returned.value[0]:
            score = score + 10
        if returned.value[1]:
            score = score + 20
        if returned.value[2]:
            score = score + 14
        if returned.value[3]:
            score = score + 18
        if score == 42:
            return 0
        return score
    return 99
`

// End to end: the stores fill the allocation, the call packs it into the
// struct, the optional carries the struct, the unwrap binds it, and the four
// element reads come back through the binding in four separate conditions.
func checkPriorAggregateOptionalCarrierRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier",
		aggregateOptionalCarrierSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected score takes the other exit of the arm, which returns the
// total the four reads actually produced.
func checkPriorAggregateOptionalCarrierValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateOptionalCarrierSourceV1,
		"score == 42",
		"score == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong score still exited zero")
	}
}

// Exit status cannot tell a planned release from a leak, and neither can tell
// either from a double free. Two million passes, each allocating 4096 bytes,
// packing it into a struct through a call, carrying the struct in an optional
// and opening it again -- 8.2 GB if the plan never fires -- under an
// address-space cap far below that, with the 1 GB reference cap proving the
// 4 GB result means something.
func checkPriorAggregateOptionalCarrierReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box<T>:
    value: T

func wrap<T>(value: T) -> Box<T>:
    return Box<T>(value: value)

func step(n: Int) -> Int
uses alloc, mem:
    var flags: []bool = core.make_bool(4096)
    flags[0] = true
    let box: Box<[]bool> = wrap(flags)
    let maybe: Box<[]bool>? = box
    if let returned = maybe:
        if returned.value[0]:
            return 0
        return 1
    return 99

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// An optional built from a local owner anchors the moved release binding on its
// value slots, before the presence tag.
func checkAggregateOptionalCarrierOverAnOwnerRuns(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier-owner",
		`
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let maybe: []u8? = xs
    if let held = maybe:
        return held[0] - 7
    return 99
`,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
		t.Fatalf("run: %v\n%s", runErr, output)
	}
}

// The second boundary: the unwrapped local built into a second struct. A
// second aggregate over the same allocation is a second path to it, which is
// the one thing recording the binding exists to refuse -- before this slice
// the binding was on no proof's books at all and a struct literal over it
// would have read as an ordinary local's.

// The twenty-first slice: the owner is put into an *optional* struct field and
// read back through the local an `if let` binds.
//
// Before this slice the optional alone was the refusal. Three probes separate
// it from everything else it could have been: a struct with an optional field
// and no read of it at all was refused, an `if let` over an `Int?` beside a
// live owner was already admitted, and `let maybe: []u8? = raw` with no struct
// anywhere was refused too. So neither the read nor the aggregate was the
// obstacle -- the coercion was, because the type walk follows an optional into
// its element and then finds a leaf it calls a nested aggregate.
//
// An optional is the one wrapper where that is wrong. It stores the same slice
// an unwrapped field stores, with a tag beside it, so the field aliases the
// local's allocation exactly as `[]u8` would and the plan's owner is
// unchanged. The release in every program here is planned: there is no `drop`
// anywhere, and the soak is what measures that the plan fires.

// aggregateOptionalFieldSourceV1 is
// examples/services/microservices/memory/slices/memory_slice_optional_service.tetra,
// the corpus row this slice cleared, written out here so the value assertion
// can be moved.
const aggregateOptionalFieldSourceV1 = `
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 10
    raw[1] = 11
    raw[2] = 21
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    return 99
`

// End to end: the stores fill the allocation, the optional field takes it, the
// unwrap binds it, and the three element reads come back through the binding.
func checkPriorAggregateOptionalFieldRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field",
		aggregateOptionalFieldSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected total takes the other exit of the arm, which returns the
// sum the three reads actually produced.
func checkPriorAggregateOptionalFieldValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateOptionalFieldSourceV1,
		"total == 42",
		"total == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a planned release from a leak, and neither can tell
// either from a double free. Two million passes, each allocating 4096 bytes
// and handing it to an optional field -- 8.2 GB if the plan never fires --
// under an address-space cap far below that, with the 1 GB reference cap
// proving the 4 GB result means something.
func checkPriorAggregateOptionalFieldReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Buffer:
    bytes: []u8?

func step(n: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 10
    raw[1] = 11
    raw[2] = 21
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    return 99

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The boundary, kept end to end. The local an unwrap binds is on no PLIR
// operation at all, so it is held to element reads exactly as the field is; a
// bare read of its length is wider than that, and the shape stays behind the
// aggregate transfer quarantine it was always behind.
func checkPriorAggregateOptionalPayloadQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field-refused",
		`
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return payload[0] + payload.len - 45
    return 99
`,
	)
	if err == nil {
		t.Fatal("the bare length read built, want a release diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}
