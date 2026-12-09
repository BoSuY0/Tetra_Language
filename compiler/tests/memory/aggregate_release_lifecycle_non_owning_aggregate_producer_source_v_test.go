package memory_test

import (
	"encoding/json"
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

// The store this slice did not admit, kept refused end to end. Overwriting a
// field that carries an allocation strands the one the field held and adopts
// another in its place, which is the frame deciding what the struct owns --
// the one thing a frame that owns nothing never does.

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
func checkPriorNonOwningAggregateProducerRunsNatively(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorNonOwningAggregateProducerValueAssertionIsLiveV1(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak, and it cannot tell one
// release from two either. Two million rounds allocate 4 KB each -- 8 GB if
// the packed struct's field is never freed -- under an address-space cap well
// below that, and a second claimant on the same allocation would abort.
func checkPriorNonOwningAggregateProducerReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateProducerSourceV1 + soakSourceV19(`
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
		"non-owning-aggregate-producer-soak",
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
func checkPriorNonOwningAggregateResultRunsNatively(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorNonOwningAggregateResultValueAssertionIsLiveV1(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak, and it cannot tell one
// release from two either. Two million rounds allocate 4 KB each -- 8 GB if
// the view's field is never freed -- under an address-space cap well below
// that, and a second claimant on the same allocation would abort instead.
func checkPriorNonOwningAggregateResultReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateResultSourceV1 + soakSourceV19(`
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
		"non-owning-aggregate-result-soak",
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
func checkPriorNonOwningAggregateSliceRunsNatively(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorNonOwningAggregateSliceValueAssertionIsLiveV1(t *testing.T) {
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
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million rounds allocate
// 4 KB twice each -- 16 GB if nothing is freed -- under an address-space cap
// well below that. The reference build proves the cap binds.
func checkPriorNonOwningAggregateSliceReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateSliceSourceV1 + soakSourceV19(`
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
		"non-owning-aggregate-slice-soak",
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

// A frame handed an aggregate it does not own, which re-wraps that
// aggregate's owned field into a local struct, lends the local to a helper
// that writes through it, and reads the result back into the caller's
// aggregate.
//
// `lib.core.text.editable_text_input(editable: inout EditableText, bytes:
// borrow []u8)` is the corpus site, and 24 rows stopped there. The local names
// the caller's allocation a second time: nothing is allocated here, nothing
// moves, and when the frame ends the name goes away while the allocation stays
// exactly where the caller left it. The release plan is still empty.
//
// What this file measures is that the second name really is only a name --
// that the write through it lands where the caller can see it, and that the
// caller's allocation is released once and not twice.
const nonOwningAggregateViewSourceV1 = `
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

struct Editable:
    bytes: []u8
    len: Int
    capacity: Int
    caret: Int

func make_editable() -> Editable
uses alloc, mem:
    var storage: []u8 = core.make_u8(4096)
    return Editable(bytes: storage, len: 0, capacity: 4096, caret: 0)

func push(buf: inout Buffer, at: Int, value: u8) -> Int
uses mem:
    if at < 0 || at >= buf.bytes.len:
        return -1
    buf.bytes[at] = value
    buf.len = buf.len + 1
    return 0

func editable_input(editable: inout Editable, value: u8) -> Int
uses mem:
    var buf: Buffer = Buffer(
        bytes: editable.bytes,
        len: editable.len,
        capacity: editable.capacity,
    )
    let rc: Int = push(buf, editable.caret, value)
    editable.len = buf.len
    editable.caret = editable.caret + 1
    return rc

func step() -> Int
uses alloc, mem:
    var editable: Editable = make_editable()
    let rc: Int = editable_input(editable, 42)
    return rc + editable.bytes[0] + editable.len - 43
`

const nonOwningAggregateViewMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the caller allocates, the frame writes through a local view of
// the caller's field, and the caller reads its own allocation back. A non-zero
// exit means the store did not land where the caller could see it, which is
// what a view that quietly copied the allocation would look like.
func checkPriorNonOwningAggregateViewRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-view",
		nonOwningAggregateViewSourceV1+nonOwningAggregateViewMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorNonOwningAggregateViewValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateViewSourceV1+nonOwningAggregateViewMainV1,
		"- 43",
		"- 44",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-view-wrong",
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
func checkPriorNonOwningAggregateViewReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateViewSourceV1 + soakSourceV19(`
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
		"non-owning-aggregate-view-soak",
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

func TestAggregateRuntimeRegressionShapesV1(t *testing.T) {
	// Every row is a parallel soak leaf; see parallel_slots_v13_test.go.
	t.Parallel()
	for _, test := range []struct {
		name string
		run  func(*testing.T)
	}{
		{
			name: "AggregateBranchingPassThroughRunsNatively",
			run:  checkPriorAggregateBranchingPassThroughRunsNatively,
		},
		{
			name: "AggregateBranchingPassThroughValueAssertionIsLiveV1",
			run:  checkPriorAggregateBranchingPassThroughValueAssertionIsLiveV1,
		},
		{
			name: "AggregateBranchingPassThroughReleasesNativelyV1",
			run:  checkPriorAggregateBranchingPassThroughReleasesNativelyV1,
		},
		{
			name: "AggregateBranchingPassThroughRepackQuarantineHolds",
			run:  checkPriorAggregateBranchingPassThroughRepackQuarantineHolds,
		},
		{
			name: "AggregateCallBuiltOwnedFieldBuildsAndRunsV1",
			run:  checkPriorAggregateCallBuiltOwnedFieldBuildsAndRunsV1,
		},
		{
			name: "AggregateCallBuiltOwnedFieldValueAssertionIsLiveV1",
			run:  checkPriorAggregateCallBuiltOwnedFieldValueAssertionIsLiveV1,
		},
		{
			name: "AggregateCallBuiltOwnedFieldReleasesNativelyV1",
			run:  checkPriorAggregateCallBuiltOwnedFieldReleasesNativelyV1,
		},
		{
			name: "AggregateCallBuiltOwnedFieldKeepsThePlanOwnerTokenV1",
			run:  checkPriorAggregateCallBuiltOwnedFieldKeepsThePlanOwnerTokenV1,
		},
		{
			name: "AggregateCallBuiltOwnedFieldBoundariesV1",
			run:  checkPriorAggregateCallBuiltOwnedFieldBoundariesV1,
		},
		{
			name: "AggregateConsumeSinkRunsNatively",
			run:  checkPriorAggregateConsumeSinkRunsNatively,
		},
		{
			name: "AggregateConsumeSinkValueAssertionIsLiveV1",
			run:  checkPriorAggregateConsumeSinkValueAssertionIsLiveV1,
		},
		{
			name: "AggregateConsumeSinkReleasesNativelyV1",
			run:  checkPriorAggregateConsumeSinkReleasesNativelyV1,
		},
		{
			name: "AggregateEnumPayloadRunsNatively",
			run:  checkPriorAggregateEnumPayloadRunsNatively,
		},
		{
			name: "AggregateEnumPayloadValueAssertionIsLiveV1",
			run:  checkPriorAggregateEnumPayloadValueAssertionIsLiveV1,
		},
		{
			name: "AggregateEnumPayloadReleasesNativelyV1",
			run:  checkPriorAggregateEnumPayloadReleasesNativelyV1,
		},
		{
			name: "AggregateEnumPayloadTwoCarryingCasesRuns",
			run:  checkAggregateEnumPayloadTwoCarryingCasesRuns,
		},
		{
			name: "AggregateEnumPayloadBindingHandoffRuns",
			run:  checkAggregateEnumPayloadBindingHandoffRuns,
		},
		{
			name: "AggregateEscapeRunsNatively",
			run:  checkPriorAggregateEscapeRunsNatively,
		},
		{
			name: "AggregateEscapeValueAssertionIsLiveV1",
			run:  checkPriorAggregateEscapeValueAssertionIsLiveV1,
		},
		{
			name: "AggregateEscapeReleasesNativelyV1",
			run:  checkPriorAggregateEscapeReleasesNativelyV1,
		},
		{
			name: "AggregateEscapePassThroughStaysSingleClaimedV1",
			run:  checkPriorAggregateEscapePassThroughStaysSingleClaimedV1,
		},
		{
			name: "AggregateNestedProducerRunsNatively",
			run:  checkPriorAggregateNestedProducerRunsNatively,
		},
		{
			name: "AggregateNestedProducerValueAssertionIsLiveV1",
			run:  checkPriorAggregateNestedProducerValueAssertionIsLiveV1,
		},
		{
			name: "AggregateNestedProducerReleasesNativelyV1",
			run:  checkPriorAggregateNestedProducerReleasesNativelyV1,
		},
		{
			name: "AggregateOptionalCarrierRunsNatively",
			run:  checkPriorAggregateOptionalCarrierRunsNatively,
		},
		{
			name: "AggregateOptionalCarrierValueAssertionIsLiveV1",
			run:  checkPriorAggregateOptionalCarrierValueAssertionIsLiveV1,
		},
		{
			name: "AggregateOptionalCarrierReleasesNativelyV1",
			run:  checkPriorAggregateOptionalCarrierReleasesNativelyV1,
		},
		{
			name: "AggregateOptionalCarrierOverAnOwnerRuns",
			run:  checkAggregateOptionalCarrierOverAnOwnerRuns,
		},
		{
			name: "AggregateOptionalFieldRunsNatively",
			run:  checkPriorAggregateOptionalFieldRunsNatively,
		},
		{
			name: "AggregateOptionalFieldValueAssertionIsLiveV1",
			run:  checkPriorAggregateOptionalFieldValueAssertionIsLiveV1,
		},
		{
			name: "AggregateOptionalFieldReleasesNativelyV1",
			run:  checkPriorAggregateOptionalFieldReleasesNativelyV1,
		},
		{
			name: "AggregateOptionalPayloadQuarantineHolds",
			run:  checkPriorAggregateOptionalPayloadQuarantineHolds,
		},
		{
			name: "AggregateOptionalInPlaceBirthReleasesExactly",
			run:  checkPriorAggregateOptionalInPlaceBirthReleasesExactly,
		},
		{
			name: "AggregateOwnedSliceDropReleasesNatively",
			run:  checkPriorAggregateOwnedSliceDropReleasesNatively,
		},
		{
			name: "AggregateOwnedSliceReleaseShapesRunNatively",
			run:  checkPriorAggregateOwnedSliceReleaseShapesRunNatively,
		},
		{
			name: "AggregateOwnedSliceReleaseBoundaryShapesNeverDisagree",
			run:  checkPriorAggregateOwnedSliceReleaseBoundaryShapesNeverDisagree,
		},
		{
			name: "AggregateElementStoreBeforeConstructionRunsNatively",
			run:  checkPriorAggregateElementStoreBeforeConstructionRunsNatively,
		},
		{
			name: "AggregateParameterTransferRunsNatively",
			run:  checkPriorAggregateParameterTransferRunsNatively,
		},
		{
			name: "AggregateParameterTransferValueAssertionIsLiveV1",
			run:  checkPriorAggregateParameterTransferValueAssertionIsLiveV1,
		},
		{
			name: "AggregateParameterTransferReleasesNativelyV1",
			run:  checkPriorAggregateParameterTransferReleasesNativelyV1,
		},
		{
			name: "AggregateParameterHandOffFromAParameterRunsNatively",
			run:  checkPriorAggregateParameterHandOffFromAParameterRunsNatively,
		},
		{
			name: "AggregateParameterTransferLanesNeverDisagreeV1",
			run:  checkPriorAggregateParameterTransferLanesNeverDisagreeV1,
		},
		{
			name: "AggregateCountingProducerRunsNatively",
			run:  checkPriorAggregateCountingProducerRunsNatively,
		},
		{
			name: "AggregateCountingProducerValueAssertionIsLiveV1",
			run:  checkPriorAggregateCountingProducerValueAssertionIsLiveV1,
		},
		{
			name: "AggregateCountingProducerReleasesNativelyV1",
			run:  checkPriorAggregateCountingProducerReleasesNativelyV1,
		},
		{
			name: "NonConsumingHandOffRunsNatively",
			run:  checkPriorNonConsumingHandOffRunsNatively,
		},
		{
			name: "NonConsumingHandOffValueAssertionIsLiveV1",
			run:  checkPriorNonConsumingHandOffValueAssertionIsLiveV1,
		},
		{
			name: "NonConsumingHandOffReleasesNativelyV1",
			run:  checkPriorNonConsumingHandOffReleasesNativelyV1,
		},
		{
			name: "TransferredLengthRunsNatively",
			run:  checkPriorTransferredLengthRunsNatively,
		},
		{
			name: "TransferredLengthValueAssertionIsLiveV1",
			run:  checkPriorTransferredLengthValueAssertionIsLiveV1,
		},
		{
			name: "TransferredLengthReleasesNativelyV1",
			run:  checkPriorTransferredLengthReleasesNativelyV1,
		},
		{
			name: "AggregateAliasAcrossControlFlowRunsNatively",
			run:  checkPriorAggregateAliasAcrossControlFlowRunsNatively,
		},
		{
			name: "AggregateAliasAcrossControlFlowValueAssertionIsLiveV1",
			run:  checkPriorAggregateAliasAcrossControlFlowValueAssertionIsLiveV1,
		},
		{
			name: "AggregateAliasAcrossControlFlowReleasesNativelyV1",
			run:  checkPriorAggregateAliasAcrossControlFlowReleasesNativelyV1,
		},
		{
			name: "AggregateTransferModelRunsNatively",
			run:  checkPriorAggregateTransferModelRunsNatively,
		},
		{
			name: "AggregateTransferModelValueAssertionIsLiveV1",
			run:  checkPriorAggregateTransferModelValueAssertionIsLiveV1,
		},
		{
			name: "AggregateTransferModelReleasesNativelyV1",
			run:  checkPriorAggregateTransferModelReleasesNativelyV1,
		},
		{
			name: "BranchGuardAggregateEscapeRunsNativelyV1",
			run:  checkPriorBranchGuardAggregateEscapeRunsNativelyV1,
		},
		{
			name: "BranchGuardAggregateEscapeValueAssertionIsLiveV1",
			run:  checkPriorBranchGuardAggregateEscapeValueAssertionIsLiveV1,
		},
		{
			name: "BranchGuardAggregateEscapeReleasesNativelyV1",
			run:  checkPriorBranchGuardAggregateEscapeReleasesNativelyV1,
		},
		{
			name: "NonOwningAggregateCursorRunsNatively",
			run:  checkPriorNonOwningAggregateCursorRunsNatively,
		},
		{
			name: "NonOwningAggregateCursorValueAssertionIsLiveV1",
			run:  checkPriorNonOwningAggregateCursorValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningAggregateCursorReleasesNativelyV1",
			run:  checkPriorNonOwningAggregateCursorReleasesNativelyV1,
		},
		{
			name: "NonOwningMutatingFrameRunsNatively",
			run:  checkPriorNonOwningMutatingFrameRunsNatively,
		},
		{
			name: "NonOwningMutatingFrameValueAssertionIsLiveV1",
			run:  checkPriorNonOwningMutatingFrameValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningMutatingFrameReleasesNativelyV1",
			run:  checkPriorNonOwningMutatingFrameReleasesNativelyV1,
		},
		{
			name: "NonOwningAggregateProducerRunsNatively",
			run:  checkPriorNonOwningAggregateProducerRunsNatively,
		},
		{
			name: "NonOwningAggregateProducerValueAssertionIsLiveV1",
			run:  checkPriorNonOwningAggregateProducerValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningAggregateProducerReleasesNativelyV1",
			run:  checkPriorNonOwningAggregateProducerReleasesNativelyV1,
		},
		{
			name: "NonOwningAggregateResultRunsNatively",
			run:  checkPriorNonOwningAggregateResultRunsNatively,
		},
		{
			name: "NonOwningAggregateResultValueAssertionIsLiveV1",
			run:  checkPriorNonOwningAggregateResultValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningAggregateResultReleasesNativelyV1",
			run:  checkPriorNonOwningAggregateResultReleasesNativelyV1,
		},
		{
			name: "NonOwningAggregateSliceRunsNatively",
			run:  checkPriorNonOwningAggregateSliceRunsNatively,
		},
		{
			name: "NonOwningAggregateSliceValueAssertionIsLiveV1",
			run:  checkPriorNonOwningAggregateSliceValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningAggregateSliceReleasesNativelyV1",
			run:  checkPriorNonOwningAggregateSliceReleasesNativelyV1,
		},
		{
			name: "NonOwningAggregateViewRunsNatively",
			run:  checkPriorNonOwningAggregateViewRunsNatively,
		},
		{
			name: "NonOwningAggregateViewValueAssertionIsLiveV1",
			run:  checkPriorNonOwningAggregateViewValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningAggregateViewReleasesNativelyV1",
			run:  checkPriorNonOwningAggregateViewReleasesNativelyV1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			parallelSoakV13(t)
			test.run(t)
		})
	}
}

func TestModuleGenericAliasShadowReleaseV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	mainSource := `module main
import lib.x as x

func touch(bytes: inout []u8) -> Int:
    var offset: Int = 0
    while offset < bytes.len:
        bytes[offset] = 1
        offset = offset + 4096
    return bytes[0] - 1

func round(n: Int) -> Int uses alloc, mem:
    let seed: []u8 = core.make_u8(n)
    var x: []u8 = x.wrap(seed)
    let touched: Int = touch(x)
    let length: Int = x.len
    drop(x)
    return touched + length - n

func main() -> Int uses alloc, mem:
    var round_index: Int = 0
    var bad: Int = 0
    while round_index < 32:
        bad = bad + round(67108864)
        round_index = round_index + 1
    return bad
`
	librarySource := `module lib.x

func wrap<T>(x: consume T) -> T:
    return x
`
	mainPath := filepath.Join(dir, "main.tetra")
	libraryPath := filepath.Join(dir, "lib", "x.tetra")
	if err := os.MkdirAll(filepath.Dir(libraryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, source := range map[string]string{
		mainPath:    mainSource,
		libraryPath: librarySource,
	} {
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	defaultPath := filepath.Join(dir, "default")
	_, defaultErr := compiler.BuildFileWithStatsOpt(
		mainPath,
		defaultPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	)
	if defaultErr != nil {
		t.Fatalf("selected V2 default build: %v", defaultErr)
	}
	runSoakRSSV13(t, t.Name(), defaultPath, 1600000, 256*1024)

	v2Path := filepath.Join(dir, "v2")
	_, err := compiler.BuildFileWithStatsOpt(
		mainPath,
		v2Path,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true, EmitPLIR: true},
	)
	if err != nil {
		t.Fatalf("v2 build: %v", err)
	}
	assertModuleGenericAliasShadowReleaseAccountingV1(t, v2Path+".plir.json")

	const maxResidentKB = 256 * 1024
	runSoakRSSV13(t, t.Name(), v2Path, 1600000, maxResidentKB)
}

func assertModuleGenericAliasShadowReleaseAccountingV1(t *testing.T, reportPath string) {
	t.Helper()
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read PLIR report: %v", err)
	}
	var report struct {
		Funcs []struct {
			Name string `json:"name"`
			Ops  []struct {
				Kind        string `json:"kind"`
				ReleaseUses []struct {
					Role string `json:"role"`
				} `json:"release_uses"`
			} `json:"ops"`
		} `json:"funcs"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("parse PLIR report: %v", err)
	}
	for _, function := range report.Funcs {
		if function.Name != "main.round" {
			continue
		}
		kinds := map[string]int{}
		roles := map[string]int{}
		for _, operation := range function.Ops {
			kinds[operation.Kind]++
			for _, use := range operation.ReleaseUses {
				roles[use.Role]++
			}
		}
		if kinds["alloc_intent"] != 1 || kinds["release"] != 1 ||
			roles["consume"] != 1 || roles["produce"] != 2 || roles["drop"] != 1 {
			t.Fatalf("round release accounting kinds=%v roles=%v", kinds, roles)
		}
		return
	}
	t.Fatal("PLIR report is missing main.round")
}

// Exit status cannot tell a release from a leak. Each of 8192 calls copies a
// 32 KiB String literal and lets the copy go at the end of the call: 256 MB
// resident if the release never fires, against a 64 MB budget.
func TestOwnedStringCopyReleasesNativelyV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := `
func step() -> Int uses alloc, mem:
    let s: String = "` + strings.Repeat("x", 32768) + `".copy()
    return s.len - 32768
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < 8192:
        acc = acc + step()
        i = i + 1
    return acc
`
	binaryPath, err := buildBlockLocalSource(t, "owned-string-copy-soak", source)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	const maxResidentKB = 64 * 1024
	runSoakRSSV13(t, t.Name(), binaryPath, 4000000, maxResidentKB)
}
