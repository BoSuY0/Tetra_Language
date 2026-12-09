package memory_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
	compiler "tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

// The other half of the boundary, now admitted: an allocation called straight
// into an optional field used to reach lowering as `unplanned release birth`,
// so this row held its quarantine. Wave 13 (w5-l3, optionalFieldStructLocalV15)
// admits a struct whose only heap leaves sit under optional fields, so the
// row now holds the admission instead: the in-place birth builds on explicit
// v2, releases its one owner exactly, and the default lane selects v2.
func checkPriorAggregateOptionalInPlaceBirthReleasesExactly(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    let box: Buffer = Buffer(bytes: core.make_u8(3))
    let total: Int = 42
    if total == 42:
        return 0
    return total
`
	binaryPath, err := buildBlockLocalSource(t, "aggregate-optional-in-place-birth", source)
	if err != nil {
		t.Fatalf("explicit v2 build: %v", err)
	}
	testkit.RequireGlobalOwnedNativeReleaseV7(t, binaryPath, 0, 1)
	auto, stats := buildGuardedSumPolicyV14(t, "auto", source, compiler.MemoryRuntimeAuto)
	if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
	}
	if got := guardedSumExitV14(t, auto); got != 0 {
		t.Fatalf("auto exit = %d, want 0", got)
	}
}

const aggregateReleaseTypesV1 = `
struct Pair:
    first: []u8
    second: []u8

struct Trio:
    a: []u8
    b: []u8
    c: []u8

struct Mixed:
    bytes: []u8
    count: Int

struct Nest:
    inner: Pair
    tail: []u8

`

// aggregateReleaseRoundsV1 builds a straight-line program that moves two fresh
// allocations into an aggregate once per round. `release` says how the round
// closes it: through each field, through the whole aggregate, or not at all, so
// the programs differ only in whether and how the releases happen.
func aggregateReleaseRoundsV1(rounds int, release string) string {
	var body strings.Builder
	body.WriteString(aggregateReleaseTypesV1)
	body.WriteString("func main() -> Int\nuses alloc, mem:\n")
	for round := 1; round <= rounds; round++ {
		fmt.Fprintf(&body, "    let a%d: []u8 = core.make_u8(100000000)\n", round)
		fmt.Fprintf(&body, "    let b%d: []u8 = core.make_u8(100000000)\n", round)
		fmt.Fprintf(
			&body,
			"    let p%d: Pair = Pair(first: a%d, second: b%d)\n",
			round, round, round,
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

func buildAggregateReleaseProgramV1(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "aggregate-release.tetra")
	binaryPath := filepath.Join(dir, "aggregate-release")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v\nsource:\n%s", err, source)
	}
	return binaryPath
}

// runUnderAddressSpaceLimitV1 runs a binary with the address space capped, so a
// program that never releases runs out of room where the same program with its
// releases does not.
func runUnderAddressSpaceLimitV1(binaryPath string, kilobytes int) error {
	return exec.Command(
		"sh",
		"-c",
		fmt.Sprintf("ulimit -v %d; exec %s", kilobytes, binaryPath),
	).Run()
}

// An allocation moved into an aggregate field must still be released when the
// field is dropped. Exit status alone cannot tell a release from a leak, so the
// program is run with its address space capped below what the same program
// needs when nothing is released: the reference build proves the cap binds.
func checkPriorAggregateOwnedSliceDropReleasesNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const rounds = 8
	const addressSpaceKB = 1000000
	leaking := buildAggregateReleaseProgramV1(
		t,
		aggregateReleaseRoundsV1(rounds, "none"),
	)
	if err := runUnderAddressSpaceLimitV1(leaking, addressSpaceKB); err == nil {
		t.Skipf(
			"address space cap %d KB does not bind: %d retained rounds still fit",
			addressSpaceKB,
			rounds,
		)
	}
	for _, release := range []string{"fields", "whole"} {
		t.Run(release, func(t *testing.T) {
			releasing := buildAggregateReleaseProgramV1(
				t,
				aggregateReleaseRoundsV1(rounds, release),
			)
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

// The canonical aggregate release shape must also produce the right answers,
// not merely free memory: a field that was not dropped stays readable and the
// cleanup frame still owns it.
func checkPriorAggregateOwnedSliceReleaseShapesRunNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateReleaseTypesV1 +
		"func main() -> Int\nuses alloc, mem:\n" +
		"    let first: []u8 = core.make_u8(19)\n" +
		"    let second: []u8 = core.make_u8(37)\n"
	for name, tail := range map[string]string{
		"drop-both-fields": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"drop-fields-in-reverse": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.second)\n    drop(pair.first)\n    return 0\n",
		"drop-one-field-cleanup-the-other": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.first)\n    return pair.second.len - 37\n",
		"drop-through-the-source-local": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(first)\n    drop(pair.second)\n    return 0\n",
		"cleanup-owns-every-field": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    return pair.first.len + pair.second.len - 56\n",
		"two-aggregates-share-both-sources": "    let a: Pair = Pair(first: first, second: second)\n" +
			"    let b: Pair = Pair(first: first, second: second)\n" +
			"    drop(a.first)\n    drop(b.second)\n" +
			"    return 0\n",
		"mutable-aggregate-without-a-write": "    var pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"whole-aggregate-drop": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair)\n    return 0\n",
		"whole-aggregate-drop-of-a-mutable-local": "    var pair: Pair = " +
			"Pair(first: first, second: second)\n" +
			"    drop(pair)\n    return 0\n",
		"whole-drop-leaves-the-other-aggregate-to-cleanup": "    let a: Pair = " +
			"Pair(first: first, second: second)\n" +
			"    let b: Pair = Pair(first: first, second: second)\n" +
			"    drop(a)\n    return 0\n",
		"whole-drop-of-a-partly-scalar-aggregate": "    let box: Mixed = " +
			"Mixed(bytes: first, count: 7)\n" +
			"    drop(box)\n    return second.len - 37\n",
		"whole-drop-of-three-fields": "    let third: []u8 = core.make_u8(5)\n" +
			"    let trio: Trio = Trio(a: first, b: second, c: third)\n" +
			"    drop(trio)\n    return 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath := buildAggregateReleaseProgramV1(t, head+tail)
			if output, err := testkit.NativeCombinedOutput(binaryPath); err != nil {
				t.Fatalf("native run: %v\n%s", err, output)
			}
		})
	}
}

// The semantic predicate that lifts the aggregate transfer quarantine is a
// syntactic approximation of what lowering can plan, so the two can disagree at
// the boundary. One disagreement is benign: the predicate declines and the
// function keeps the documented `release lifecycle unsupported` quarantine. The
// other is a compiler defect: the predicate lifts the quarantine and a later
// stage rejects the same function with an internal consistency error. This test
// admits the first and fails on the second.
func checkPriorAggregateOwnedSliceReleaseBoundaryShapesNeverDisagree(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateReleaseTypesV1 +
		"func main() -> Int\nuses alloc, mem:\n" +
		"    let first: []u8 = core.make_u8(19)\n" +
		"    let second: []u8 = core.make_u8(37)\n"
	for name, tail := range map[string]string{
		"whole-drop-of-a-nested-aggregate": "    let tail: []u8 = core.make_u8(5)\n" +
			"    let pair: Pair = Pair(first: first, second: second)\n" +
			"    let nest: Nest = Nest(inner: pair, tail: tail)\n" +
			"    drop(nest)\n    return 0\n",
		"field-written-after-construction": "    var pair: Pair = Pair(first: first, second: second)\n" +
			"    pair.first = core.make_u8(11)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"field-built-from-a-call": "    let pair: Pair = " +
			"Pair(first: core.make_u8(19), second: second)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"nested-aggregate": "    let tail: []u8 = core.make_u8(5)\n" +
			"    let pair: Pair = Pair(first: first, second: second)\n" +
			"    let nest: Nest = Nest(inner: pair, tail: tail)\n" +
			"    drop(nest.tail)\n    return 0\n",
		"aggregate-moved-into-an-option": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    let maybe: Pair? = pair\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"branch-around-the-drops": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    if first.len > 0:\n" +
			"        drop(pair.first)\n        drop(pair.second)\n        return 0\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 1\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "boundary.tetra")
			binaryPath := filepath.Join(dir, "boundary")
			if err := os.WriteFile(sourcePath, []byte(head+tail), 0o644); err != nil {
				t.Fatalf("write source: %v", err)
			}
			_, err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				binaryPath,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			if err == nil {
				if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
					t.Fatalf("native run: %v\n%s", runErr, output)
				}
				return
			}
			if !strings.Contains(err.Error(), "release lifecycle unsupported") {
				t.Fatalf("want documented quarantine or a build, got: %v", err)
			}
		})
	}
}

// Two shapes land here together, because both are about an owned allocation
// that a struct carries and neither frame is confused about who owns it.
//
// The first is an element store into an owned local before the struct takes
// it: `words[0] = 7` writes through the binding, it does not write over it, so
// the allocation the plan bound is the same one before and after.
//
// The second is a pass-through: a function packs owned allocation slices it
// was handed into a struct and returns it. Nothing is born in that frame, so
// nothing in it is released, and the struct carries the caller's own
// allocation back to the caller.
//
// The boundary these pin is a measured one. An allocation born in the callee
// and returned inside a struct is freed at the return and the caller reads
// freed memory -- reproduced as a segmentation fault on linux-x64. The
// refusal table below keeps that shape quarantined.

const aggregateParameterTransferSourceV1 = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    let box: Box = pack(words, 2)
    return box.words[0] + box.words[1] - 42
`

const aggregateElementStoreSourceV1 = `
struct Box:
    words: []i32
    count: Int

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    let box: Box = Box(words: words, count: 2)
    return box.words[0] + box.words[1] - 42
`

// An element store into an owned local, then the struct that takes it, then a
// read back through the struct's field. A non-zero exit means a read did not
// observe its own write.
func checkPriorAggregateElementStoreBeforeConstructionRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-element-store",
		aggregateElementStoreSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The pass-through, end to end. The caller allocates and writes, the callee
// packs and returns, and the caller reads its own bytes back through the
// struct the callee built.
func checkPriorAggregateParameterTransferRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-transfer",
		aggregateParameterTransferSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func checkPriorAggregateParameterTransferValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateParameterTransferSourceV1,
		"- 42",
		"- 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-transfer-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// The shapes that stay behind the aggregate transfer quarantine. Each is a
// release this carve-out has not proved, and the compiler must say so rather
// than emit the program.
//
// One row left this table: an allocation born in the callee, bound to a local
// and returned inside the struct. That is the aggregate escape, and it is
// admitted and measured in aggregate_escape_v1_test.go. The birth written
// straight into the literal, immediately below, is still refused -- the
// cleanup plan records the escape by retiring the owner a field names, and a
// call standing in the field position has no owner to retire.

// Exit status cannot tell a release from a leak. This runs the receiving shape
// two million times with a 4 KB allocation each pass -- 8.2 GB if nothing is
// freed -- under an address-space cap well below that. The reference build
// proves the cap binds.
func checkPriorAggregateParameterTransferReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    words[0] = n
    let box: Box = pack(words, 1)
    return box.words[0]

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step(1)
        i = i + 1
    return total - {{SOAK_ROUNDS}}
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-transfer-soak",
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

// A parameter is a hand-off source too: the frame received the allocation
// owned, so it may pass it into the struct a call returns. This is the shape
// lib.slices.score is written in.
func checkPriorAggregateParameterHandOffFromAParameterRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func score(words: []i32) -> Int:
    let box: Box = pack(words, 2)
    return box.words[0] + box.words[1]

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    return score(words) - 42
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-hand-off",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
	wrong := strings.Replace(source, "- 42", "- 41", 1)
	wrongPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-hand-off-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build wrong: %v", err)
	}
	if err := exec.Command(wrongPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// The two lanes must agree on every shape this slice touches: what the
// canonical release lowering now emits has to behave exactly like the default
// stack-and-region lowering of the same program.
func checkPriorAggregateParameterTransferLanesNeverDisagreeV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for index, source := range []string{
		aggregateElementStoreSourceV1,
		aggregateParameterTransferSourceV1,
	} {
		t.Run(fmt.Sprintf("shape_%d", index), func(t *testing.T) {
			v2Path, err := buildBlockLocalSource(
				t,
				fmt.Sprintf("aggregate-lane-v2-%d", index),
				source,
			)
			if err != nil {
				t.Fatalf("build v2: %v", err)
			}
			defaultPath, err := buildDefaultLaneSourceV1(
				t,
				fmt.Sprintf("aggregate-lane-default-%d", index),
				source,
			)
			if err != nil {
				t.Fatalf("build default: %v", err)
			}
			v2Code := aggregateExitCodeV1(v2Path)
			defaultCode := aggregateExitCodeV1(defaultPath)
			if v2Code != defaultCode {
				t.Fatalf(
					"exit codes differ: v2=%d default=%d",
					v2Code,
					defaultCode,
				)
			}
		})
	}
}

// buildDefaultLaneSourceV1 compiles one program on the default lane -- stack
// lowering, regions and the small heap -- so a shape can be compared against
// the canonical release lane that this slice widened.
func buildDefaultLaneSourceV1(
	t *testing.T,
	name, source string,
) (string, error) {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, name+".tetra")
	binaryPath := filepath.Join(dir, name)
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	)
	return binaryPath, err
}

// aggregateExitCodeV1 runs a built program and reports the exit status a shell
// would see. A signal is reported as 128+signal, the way a shell reports it, so
// a segfault on one lane never reads as an ordinary non-zero exit.
func aggregateExitCodeV1(binaryPath string) int {
	err := testkit.RunNative(binaryPath)
	if err == nil {
		return 0
	}
	exitErr, isExit := err.(*exec.ExitError)
	if !isExit {
		return -1
	}
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	if !ok {
		return exitErr.ExitCode()
	}
	if status.Signaled() {
		return 128 + int(status.Signal())
	}
	return status.ExitStatus()
}

// The counting producer: lib.core.collections.hash_map_from_slices is this
// pass-through with a loop that counts its source in front of it. Iterating a
// source reads it and cannot move it, so the sources are still the frame's to
// hand over when the literal takes them.
const aggregateCountingProducerSourceV1 = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    for word in words:
        count = count + 1
    return Box(words: words, count: count)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    let box: Box = pack(words)
    return box.words[0] + box.words[1] + box.count - 46
`

// End to end: the caller allocates and writes, the producer counts and packs,
// and the caller reads its own bytes back plus the count the loop produced.
func checkPriorAggregateCountingProducerRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-counting-producer",
		aggregateCountingProducerSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func checkPriorAggregateCountingProducerValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateCountingProducerSourceV1,
		"- 46",
		"- 45",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-counting-producer-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million passes, each
// allocating 4096 bytes plus one -- 8.2 GB if nothing is freed -- with the
// counting loop reading one of the two sources on every pass. The second
// source is one byte long so the loop stays cheap; the point is that it reads
// a source at all.
func checkPriorAggregateCountingProducerReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box:
    words: []i32
    tags: []u8
    count: Int

func pack(words: []i32, tags: []u8) -> Box
uses mem:
    var count: Int = 0
    for tag in tags:
        count = count + 1
    return Box(words: words, tags: tags, count: count)

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    var tags: []u8 = core.make_u8(1)
    words[0] = n
    let box: Box = pack(words, tags)
    return box.words[0] + box.count - 1

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step(1)
        i = i + 1
    return total - {{SOAK_ROUNDS}}
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-counting-producer-soak",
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

// The eighteenth slice: a call moves an argument only when the callee's
// parameter says `consume`. Everything below follows from that one fact.
//
// `pack` does not consume `words`, so the owner is still this frame's after
// the hand-off and may be read, written and handed over a second time. The two
// structs that come back name one allocation between them, and the frame still
// holds the single release for it. `word_at` is the other half: a frame that
// receives an aggregate by value and only reads it -- the shape the
// seventeenth slice cleared, which until now nothing could call, because every
// admitted caller shape refused to pass an aggregate anywhere.
const nonConsumingHandOffSourceV1 = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func word_at(box: Box, index: Int) -> i32:
    return box.words[index]

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    let first: Box = pack(words, 1)
    let second: Box = pack(words, 2)
    return first.words[0] + words[0] + word_at(second, 0) + second.count - 62
`

// End to end: three readings of one allocation -- through the first struct,
// through the still-live owner, and through a reader frame handed the second
// struct -- plus the count that reader's caller kept.
func checkPriorNonConsumingHandOffRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-consuming-hand-off",
		nonConsumingHandOffSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func checkPriorNonConsumingHandOffValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonConsumingHandOffSourceV1,
		"- 62",
		"- 61",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-consuming-hand-off-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a double free, and neither can tell
// either from a leak. Two million passes, each allocating 4096 bytes and
// handing that one allocation to two calls -- 8.2 GB if nothing is freed, and
// a crash if the second hand-off made a second claim on it.
func checkPriorNonConsumingHandOffReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func total(box: Box) -> Int:
    return box.count

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    words[0] = n
    let first: Box = pack(words, 1)
    let second: Box = pack(words, 2)
    return first.words[0] + words[0] + total(second) + second.count - 6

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
		"non-consuming-hand-off-soak",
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

// lib.core.text.buffer_init: the transferred parameter fills the owned field
// and its length fills a scalar one beside it.
//
//	func buffer_init(storage: []u8) -> TextBuffer:
//	    return TextBuffer(bytes: storage, len: 0, capacity: storage.len)
//
// The read copies an i32 out of the slice header. It aliases nothing, so the
// parameter still has exactly one claim-carrying use -- the field it fills --
// and the caller is still the one frame holding the release.
const transferredLengthSourceV1 = `
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

func buffer_init(storage: []u8) -> Buffer:
    return Buffer(bytes: storage, len: 0, capacity: storage.len)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(8)
    raw[0] = 34
    let buf: Buffer = buffer_init(raw)
    return buf.bytes[0] + buf.capacity - 42
`

// End to end: the caller allocates, the transfer frame reads the length and
// packs, and the caller reads both the byte it wrote and the length it never
// passed in.
func checkPriorTransferredLengthRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"transferred-length",
		transferredLengthSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong length would change it.
func checkPriorTransferredLengthValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		transferredLengthSourceV1,
		"core.make_u8(8)",
		"core.make_u8(9)",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"transferred-length-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong capacity still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million transfers of a
// 4 KB allocation -- 8.2 GB if none of them is freed -- under an
// address-space cap well below that, with the reference build proving the cap
// binds.
func checkPriorTransferredLengthReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

func buffer_init(storage: []u8) -> Buffer:
    return Buffer(bytes: storage, len: 0, capacity: storage.len)

func step() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 42
    let buf: Buffer = buffer_init(raw)
    return buf.bytes[0] + buf.capacity - 4138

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
		"transferred-length-soak",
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

// The twentieth slice: an owner aliased into a struct field, read back through
// that field, with loops and a branch between the birth and the exits.
//
// Until now the aggregate proof admitted only straight-line bodies, so a
// single `while` was enough to keep this program on the default lane. The
// relaxation is narrow on purpose. Nothing inside a branch or a loop may
// change what the frame owns -- no allocation born there, no explicit drop,
// no rebinding -- and with control flow present the struct may be read only as
// `agg.field[i]`, because PLIR's cleanup-only verifier, which then has to
// prove the same function, reads operations and can follow an element load
// through a field and nothing finer.
//
// The release itself is planned, not written: there is no `drop` in any of
// these programs. What the plan must do is retire the one allocation once at
// each of the two exits, and the soak below is what measures that.

// aggregateAliasControlFlowSourceV1 is
// examples/services/microservices/memory/slices/memory_slice_struct_loop_service.tetra,
// the corpus row this slice cleared, written out here so the value assertion
// can be moved.
const aggregateAliasControlFlowSourceV1 = `
struct Window:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    var i: Int = 0
    while i < 4:
        raw[i] = i + 9
        i = i + 1
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 4:
        total = total + window.bytes[j]
        j = j + 1
    if total == 42:
        return 0
    return total
`

// End to end: the loop fills the allocation, the struct takes it, the second
// loop reads every byte back through the field, and the branch picks the exit.
func checkPriorAggregateAliasAcrossControlFlowRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-alias-control-flow",
		aggregateAliasControlFlowSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected total takes the other arm of the branch, which returns
// the sum the loop actually computed.
func checkPriorAggregateAliasAcrossControlFlowValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateAliasControlFlowSourceV1,
		"total == 42",
		"total == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-alias-control-flow-wrong",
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
// and handing it to a struct -- 8.2 GB if the plan never fires -- under an
// address-space cap far below that, with the 1 GB reference cap proving the
// 4 GB result means something.
func checkPriorAggregateAliasAcrossControlFlowReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Window:
    bytes: []u8

func step(n: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    var i: Int = 0
    while i < 4:
        raw[i] = i + 9
        i = i + 1
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 4:
        total = total + window.bytes[j]
        j = j + 1
    if total == 42:
        return 0
    return total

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
		"aggregate-alias-control-flow-soak",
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

// The boundary, kept end to end: with control flow in the body the struct may
// be read only one element at a time. A bare field read is wider than that and
// the two proofs would no longer agree, so the shape stays quarantined -- and
// the diagnostic still names the aggregate transfer it was always behind.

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
func checkPriorAggregateTransferModelRunsNatively(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorAggregateTransferModelValueAssertionIsLiveV1(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak, and this frame hands out two
// allocations at once. Two million rounds allocate 1 KB and 4 KB each -- 10 GB
// if either is missed -- under an address-space cap well below that. The
// reference build proves the cap binds.
func checkPriorAggregateTransferModelReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := aggregateTransferModelSourceV1 + soakSourceV19(`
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
		"aggregate-transfer-model-soak",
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
func checkPriorBranchGuardAggregateEscapeRunsNativelyV1(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorBranchGuardAggregateEscapeValueAssertionIsLiveV1(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak, and it cannot tell one
// release from two either. Two million rounds allocate 4 KB each -- 8 GB if
// the allocation handed out of the guarded frame is never freed -- under an
// address-space cap well below that, and a second claimant would abort.
func checkPriorBranchGuardAggregateEscapeReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := branchGuardAggregateEscapeSourceV1 + soakSourceV19(`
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
		"branch-guard-aggregate-escape-soak",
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
func checkPriorNonOwningAggregateCursorRunsNatively(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorNonOwningAggregateCursorValueAssertionIsLiveV1(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million rounds allocate
// 4 KB each -- 8 GB if nothing is freed -- under an address-space cap well
// below that. The reference build proves the cap binds.
func checkPriorNonOwningAggregateCursorReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateCursorSourceV1 + soakSourceV19(`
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
		"non-owning-aggregate-cursor-soak",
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
func checkPriorNonOwningMutatingFrameRunsNatively(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func checkPriorNonOwningMutatingFrameValueAssertionIsLiveV1(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a double free, and neither can tell
// either from a leak. Two million passes, each allocating 4096 bytes, handing
// it to a reader and writing through it twice -- 8.2 GB if the allocation the
// stores land in is never freed, and a crash if a store made a second claim
// on it.
func checkPriorNonOwningMutatingFrameReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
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
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-mutating-frame-soak",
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
