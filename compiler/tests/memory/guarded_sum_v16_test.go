package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// A second struct holds a guarded sum beside a plain owned slice.
const guardedSumPairPreludeV16 = `struct Box:
    data: []u8
enum Wrapped:
    case box(Box)
    case empty
struct Pair:
    value: Wrapped
    marks: []u8
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
`

// The local struct is dropped at scope exit; the enum field's tag decides
// whether its payload leaf is released.
const guardedSumSlotDropV16 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    let slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

// The payload-less case births nothing and must release nothing.
const guardedSumSlotEmptyDropV16 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.empty)
    match slot.value:
    case Wrapped.box(box):
        return 1
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14

// The enum field beside an unguarded slice field.
const guardedSumPairDropV16 = guardedSumPairPreludeV16 +
	`func step(i: Int) -> Int uses alloc, mem:
    var pair: Pair = Pair(value: Wrapped.box(Box(data: fill())), marks: fill())
    match pair.value:
    case Wrapped.box(box):
        return box.data[0] + pair.marks[0] - 11
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

type guardedSumRowV16 struct {
	name, source string
	births       uint64
}

// A guarded enum field replaced on the straight-line path releases the old
// case's leaves under the field's own tag and installs the new case's leaves.
const guardedSumFieldReplaceV16 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    slot.value = Wrapped.box(Box(data: fill()))
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

const guardedSumFieldReplaceEmptyV16 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    slot.value = Wrapped.empty
    match slot.value:
    case Wrapped.box(box):
        return box.data[0]
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14

const guardedSumFieldEmptyThenReboxV16 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    slot.value = Wrapped.empty
    slot.value = Wrapped.box(Box(data: fill()))
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

const guardedSumFieldFromEmptyV16 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.empty)
    slot.value = Wrapped.box(Box(data: fill()))
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

const guardedSumFieldLoopReplaceV16 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    var j: Int = 0
    while j < 3:
        slot.value = Wrapped.box(Box(data: fill()))
        j = j + 1
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

const guardedSumPairReplaceV16 = guardedSumPairPreludeV16 +
	`func step(i: Int) -> Int uses alloc, mem:
    var pair: Pair = Pair(value: Wrapped.box(Box(data: fill())), marks: fill())
    pair.value = Wrapped.box(Box(data: fill()))
    match pair.value:
    case Wrapped.box(box):
        return box.data[0] + pair.marks[0] - 11
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

const guardedSumFieldLocalReplaceV16 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    let next: Wrapped = Wrapped.box(Box(data: fill()))
    slot.value = next
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

// A slice payload held directly by the enum case.
const guardedSumFieldSlicePayloadV16 = `enum Raw:
    case bytes([]u8)
    case gone
struct Holder:
    raw: Raw
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
func step(i: Int) -> Int uses alloc, mem:
    var h: Holder = Holder(raw: Raw.bytes(fill()))
    h.raw = Raw.bytes(fill())
    match h.raw:
    case Raw.bytes(d):
        return d[0] - 4
    case Raw.gone:
        return 1
` + guardedSumLoopV14

// A case-constructed field replaced by a call result: the overwrite releases
// the constructor's leaves and the call installs one root for the field.
const guardedSumFieldCallReplaceV16 = guardedSumPreludeV14 +
	`func make() -> Wrapped uses alloc, mem:
    return Wrapped.box(Box(data: fill()))
func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    slot.value = make()
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

var guardedSumDropRowsV16 = []guardedSumRowV16{
	{"slot_drop", guardedSumSlotDropV16, 1000},
	{"slot_empty_drop", guardedSumSlotEmptyDropV16, 0},
	{"pair_drop", guardedSumPairDropV16, 2000},
	{"field_replace", guardedSumFieldReplaceV16, 2000},
	{"field_replace_empty", guardedSumFieldReplaceEmptyV16, 1000},
	{"field_empty_then_rebox", guardedSumFieldEmptyThenReboxV16, 2000},
	{"field_from_empty", guardedSumFieldFromEmptyV16, 1000},
	{"field_loop_replace", guardedSumFieldLoopReplaceV16, 4000},
	{"pair_field_replace", guardedSumPairReplaceV16, 3000},
	{"field_local_replace", guardedSumFieldLocalReplaceV16, 2000},
	{"field_slice_payload", guardedSumFieldSlicePayloadV16, 2000},
	{"field_call_replace", guardedSumFieldCallReplaceV16, 2000},
}

func TestGuardedSumV16StructLocalReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range guardedSumDropRowsV16 {
		t.Run(row.name, func(t *testing.T) {
			source := guardedSumSourceV14(row.source, "1000")
			binary, err := buildBlockLocalSource(t, row.name, source)
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, row.births)
		})
	}
}

func TestGuardedSumV16StructLocalDefaultSelectsV2AndMatchesLegacy(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range guardedSumDropRowsV16 {
		t.Run(row.name, func(t *testing.T) {
			source := guardedSumSourceV14(row.source, "1000")
			auto, stats := buildGuardedSumPolicyV14(t, "auto", source, compiler.MemoryRuntimeAuto)
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, auto, 0, row.births)
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source, compiler.MemoryRuntimeLegacy)
			if got, want := guardedSumExitV14(t, auto), guardedSumExitV14(t, legacy); got != want ||
				got != 0 {
				t.Fatalf("auto exit = %d, legacy exit = %d, want both 0", got, want)
			}
		})
	}
}

// Doubling the iterations must not grow the resident peak by more than
// 512 KiB, under the suite's 1600000 KiB address-space cap.
func TestGuardedSumV16FieldReplaceFlatRSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, row := range guardedSumDropRowsV16[3:] {
		t.Run(row.name, func(t *testing.T) {
			short, err := buildBlockLocalSource(t, row.name+"-1000",
				guardedSumSourceV14(row.source, "1000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			long, err := buildBlockLocalSource(t, row.name+"-2000",
				guardedSumSourceV14(row.source, "2000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			runIsolatedNativeRSSV1(t, row.name+"-1000", short, 1600000, 16384)
			runIsolatedNativeRSSV1(t, row.name+"-2000", long, 1600000, 16384)
			shortPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, short, row.births)
			longPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, long, 2*row.births)
			if longPeak-shortPeak > 512 {
				t.Fatalf("peak RSS grew %d KiB from 1000 to 2000 iterations",
					longPeak-shortPeak)
			}
		})
	}
}

// Field replacements without a proof keep a typed refusal on explicit v2 and
// fall back on the default lane with the forced-legacy exit: a let alias of
// the field, a replacement through an inout borrow of the struct, a branchy
// replacement, a field moved from another struct, and a whole reassignment of
// the struct after a field replacement.
func TestGuardedSumV16FieldReplaceKeepsRefusals(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ name, source, want string }{
		{"field_let_alias", guardedSumPreludeV14 +
			`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    let held: Wrapped = slot.value
    slot.value = Wrapped.box(Box(data: fill()))
    match held:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14, "aggregate transfer"},
		{"inout_struct_replace", guardedSumPreludeV14 +
			`func refill(slot: inout Slot) -> Int uses alloc, mem:
    slot.value = Wrapped.box(Box(data: fill()))
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    let r: Int = refill(slot)
    match slot.value:
    case Wrapped.box(box):
        return r + box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14, "aggregate transfer"},
		{"branch_replace", guardedSumPreludeV14 +
			`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    if i % 2 == 0:
        slot.value = Wrapped.empty
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, "aggregate transfer"},
		{"field_from_other_struct", guardedSumPreludeV14 +
			`func step(i: Int) -> Int uses alloc, mem:
    var a: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    var b: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    a.value = b.value
    match a.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14, "aggregate transfer"},
		{"whole_after_field", guardedSumPreludeV14 +
			`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    slot.value = Wrapped.box(Box(data: fill()))
    slot = Slot(value: Wrapped.box(Box(data: fill())))
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14, "aggregate transfer"},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := guardedSumSourceV14(row.source, "1000")
			_, err := buildBlockLocalSource(t, row.name, source)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("explicit v2 build error = %v, want %q", err, row.want)
			}
			if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
				return
			}
			auto, stats := buildGuardedSumPolicyV14(t, "auto", source,
				compiler.MemoryRuntimeAuto)
			if stats.MemoryRuntimeSelection.SelectedRoute == "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source,
				compiler.MemoryRuntimeLegacy)
			if got, want := guardedSumExitV14(t, auto), guardedSumExitV14(t, legacy); got != want ||
				got != 0 {
				t.Fatalf("auto exit = %d, legacy exit = %d, want both 0", got, want)
			}
		})
	}
}

// A payload binder read after its field was replaced is a use after
// replacement on every lane.
func TestGuardedSumV16BinderReadAfterFieldReplaceRefused(t *testing.T) {
	t.Parallel()
	source := guardedSumSourceV14(guardedSumPreludeV14+
		`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    match slot.value:
    case Wrapped.box(box):
        slot.value = Wrapped.box(Box(data: fill()))
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
`+guardedSumLoopV14, "1000")
	_, err := buildBlockLocalSource(t, "binder_after_replace", source)
	if err == nil || !strings.Contains(err.Error(), "used after replacement") {
		t.Fatalf("explicit v2 build error = %v, want used after replacement", err)
	}
}
