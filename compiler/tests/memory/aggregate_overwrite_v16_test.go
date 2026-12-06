package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// A three-case enum of two owned slices and a payload-less case.
const aggregateOverwriteMsgTypesV16 = `enum Msg:
    case data([]u8)
    case bytes([]u8)
    case blank
`

const aggregateOverwriteMsgMatchV16 = `    match MSG:
    case Msg.data(s):
        return 4
    case Msg.bytes(b):
        return b.len - 32
    case Msg.blank:
        return 3
`

func aggregateOverwriteMsgMatchForV16(subject string) string {
	return strings.ReplaceAll(aggregateOverwriteMsgMatchV16, "MSG", subject)
}

const aggregateOverwriteStepV16 = "func step(i: Int) -> Int uses alloc, mem:\n"

// A guarded enum field built by a direct case constructor.
const aggregateOverwriteCtorSlotV16 = "    var slot: Slot = " +
	"Slot(value: Wrapped.box(Box(data: core.make_u8(16))))\n"

type aggregateOverwriteRowV16 struct {
	name, source string
	births       uint64
}

// Each row names a residue shape: a direct case constructor replaced by
// another case of the same enum, in a struct field or a plain local; a
// String payload field rewritten case by case; a guarded field built by a
// case constructor and then replaced by a call; and a guarded field born by
// a call and then replaced by a payload-less case or a constructor.
var aggregateOverwriteRowsV16 = []aggregateOverwriteRowV16{
	{"field_case_replace", aggregateOverwriteMsgTypesV16 + `struct Holder:
    msg: Msg
    id: Int
func step(i: Int) -> Int uses alloc, mem:
    var h: Holder = Holder(msg: Msg.data(core.make_u8(8)), id: 2)
    h.msg = Msg.bytes(core.make_u8(32))
` + aggregateOverwriteMsgMatchForV16("h.msg"), 2000},
	{"local_case_replace", aggregateOverwriteMsgTypesV16 + aggregateOverwriteStepV16 +
		`    var m: Msg = Msg.data(core.make_u8(8))
    m = Msg.bytes(core.make_u8(32))
` + aggregateOverwriteMsgMatchForV16("m"), 2000},
	{"dead_arm_binder_read", aggregateOverwriteMsgTypesV16 + aggregateOverwriteStepV16 +
		`    var m: Msg = Msg.data(core.make_u8(8))
    m = Msg.bytes(core.make_u8(32))
` + strings.Replace(aggregateOverwriteMsgMatchForV16("m"), "return 4", "return s.len + 4", 1),
		2000},
	{"string_field_case_chain", `enum Msg:
    case text(String)
    case bytes([]u8)
    case blank
struct Holder:
    msg: Msg
    marks: []u8
    id: Int
func step(i: Int) -> Int uses alloc, mem:
    var h: Holder = Holder(msg: Msg.text("abc".copy()), marks: core.make_u8(16), id: 2)
    h.msg = Msg.text("defg".copy())
    if i % 2 == 0:
        h.id = 3
    h.msg = Msg.bytes(core.make_u8(32))
    h.msg = Msg.blank
    h.msg = Msg.text("xy".copy())
    match h.msg:
    case Msg.text(s):
        return s.len - 2
    case Msg.bytes(b):
        return 5
    case Msg.blank:
        return 3
`, 5000},
	{"ctor_then_call", aggregateOverwriteCallTypesV15 + `func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: core.make_u8(16))))
    slot.value = fresh()
` + aggregateOverwriteCallMatchV15, 2000},
	{"ctor_empty_call", aggregateOverwriteCallTypesV15 + `func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: core.make_u8(16))))
    slot.value = Wrapped.empty
    slot.value = fresh()
` + aggregateOverwriteCallMatchV15, 2000},
	{"call_then_empty", aggregateOverwriteCallTypesV15 + `func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: fresh())
    slot.value = Wrapped.empty
` + strings.Replace(aggregateOverwriteCallMatchV15, "return 3", "return 0", 1), 1000},
	{"call_then_empty_twice", aggregateOverwriteCallTypesV15 + aggregateOverwriteStepV16 +
		`    var slot: Slot = Slot(value: fresh())
    slot.value = Wrapped.empty
    slot.value = Wrapped.empty
` + strings.Replace(aggregateOverwriteCallMatchV15, "return 3", "return 0", 1), 1000},
	{"call_empty_ctor", aggregateOverwriteCallTypesV15 + `func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: fresh())
    slot.value = Wrapped.empty
    slot.value = Wrapped.box(Box(data: core.make_u8(32)))
` + aggregateOverwriteCallMatchV15, 2000},
}

// Every residue row releases each birth once on explicit v2, selects v2 on
// the default lane and exits as forced legacy does.
func TestAggregateOverwriteV16ReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range aggregateOverwriteRowsV16 {
		t.Run(row.name, func(t *testing.T) {
			source := guardedSumSourceV14(row.source+aggregateOverwriteLoopV15, "1000")
			binary, err := buildBlockLocalSource(t, row.name, source)
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, row.births)
			auto, stats := buildGuardedSumPolicyV14(t, "auto", source, compiler.MemoryRuntimeAuto)
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source, compiler.MemoryRuntimeLegacy)
			if got, want := guardedSumExitV14(t, auto), guardedSumExitV14(t, legacy); got != want ||
				got != 0 {
				t.Fatalf("auto exit = %d, legacy exit = %d, want both 0", got, want)
			}
		})
	}
}

// Doubling the iterations doubles the births and keeps the peak RSS flat.
func TestAggregateOverwriteV16KeepsRSSFlat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, row := range aggregateOverwriteRowsV16 {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			short, err := buildBlockLocalSource(t, row.name+"-1000",
				guardedSumSourceV14(row.source+aggregateOverwriteLoopV15, "1000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			long, err := buildBlockLocalSource(t, row.name+"-2000",
				guardedSumSourceV14(row.source+aggregateOverwriteLoopV15, "2000"))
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

// A call root followed by a leaf birth and a later call, a call after a
// constructor that a call or payload-less write follows, two constructor
// writes after a call root, and a payload-less write in a branch or a loop
// after a call root have no release proof. Each keeps a typed refusal on
// explicit v2 and falls back on the default lane with the forced-legacy
// exit.
func TestAggregateOverwriteV16KeepsTypedRefusals(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name, body, want string
		exit             int
	}{
		{"call_ctor_call", `    var slot: Slot = Slot(value: fresh())
    slot.value = Wrapped.box(Box(data: core.make_u8(32)))
    slot.value = fresh()
`, "aggregate transfer", 0},
		{"ctor_call_call", aggregateOverwriteCtorSlotV16 + `    slot.value = fresh()
    slot.value = fresh()
`, "is used after release", 0},
		{"ctor_call_empty", aggregateOverwriteCtorSlotV16 + `    slot.value = fresh()
    slot.value = Wrapped.empty
`, "aggregate transfer", 3000 % 256},
		{"call_ctor_empty", `    var slot: Slot = Slot(value: fresh())
    slot.value = Wrapped.box(Box(data: core.make_u8(32)))
    slot.value = Wrapped.empty
`, "is used after release", 3000 % 256},
		{"call_branch_empty", `    var slot: Slot = Slot(value: fresh())
    if i > 500:
        slot.value = Wrapped.empty
`, "aggregate transfer", 3 * 499 % 256},
		{"call_loop_empty", `    var slot: Slot = Slot(value: fresh())
    var k: Int = 0
    while k < 2:
        slot.value = Wrapped.empty
        k = k + 1
`, "is released twice", 3000 % 256},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := guardedSumSourceV14(aggregateOverwriteCallTypesV15+
				"func step(i: Int) -> Int uses alloc, mem:\n"+row.body+
				aggregateOverwriteCallMatchV15+aggregateOverwriteLoopV15, "1000")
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
				got != row.exit {
				t.Fatalf("auto exit = %d, legacy exit = %d, want both %d", got, want, row.exit)
			}
		})
	}
}
