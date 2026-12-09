package memory_test

import (
	"runtime"
	"strings"
	"testing"
	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

// Each step returns 0, so a wrong arm, a wrong payload byte or a wrong
// String length changes the exit code that legacy and v2 must agree on.
const aggregateOverwriteLoopV15 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

// A three-case enum whose cases hold an owned slice, an owned String and a
// flat struct of an owned slice. Declarations precede functions, so a row
// that declares its own types joins them between the two halves.
const aggregateOverwriteTriTypesV15 = `struct Box:
    data: []u8
enum Tri:
    case bytes([]u8)
    case text(String)
    case boxed(Box)
`

const aggregateOverwriteTriFuncsV15 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    bytes[4095] = 11
    return bytes
func fill2() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(2048)
    bytes[0] = 9
    return bytes
func make(k: Int) -> Tri uses alloc, mem:
    if k == 0:
        return Tri.bytes(fill())
    if k == 1:
        return Tri.text("abc".copy())
    return Tri.boxed(Box(data: fill2()))
func score(t: borrow Tri) -> Int:
    match t:
    case Tri.bytes(b):
        return b[0] - 7
    case Tri.text(s):
        return s.len - 3
    case Tri.boxed(x):
        return x.data[0] - 9
`

type aggregateOverwriteRowV15 struct {
	name, source string
	births       uint64
	// legacy is false when the legacy lane rejects the program itself.
	legacy bool
}

var aggregateOverwriteRowsV15 = []aggregateOverwriteRowV15{
	{"tri_struct_field", aggregateOverwriteTriTypesV15 + `struct Holder:
    t: Tri
    id: Int
` + aggregateOverwriteTriFuncsV15 + `func step(i: Int) -> Int uses alloc, mem:
    var h: Holder = Holder(t: make(i % 3), id: 1)
    h.t = make(2)
    return score(h.t) + h.id - 1
`, 2000, true},
	{"string_payload_replace", `struct Note:
    text: String
enum Msg:
    case note(Note)
    case blank
struct Holder:
    msg: Msg
func step(i: Int) -> Int uses alloc, mem:
    var h: Holder = Holder(msg: Msg.note(Note(text: "abc".copy())))
    h.msg = Msg.note(Note(text: "defg".copy()))
    match h.msg:
    case Msg.note(note):
        return note.text.len - 4
    case Msg.blank:
        return 3
`, 2000, true},
	{"optional_tri_straight", aggregateOverwriteTriTypesV15 + aggregateOverwriteTriFuncsV15 +
		`func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    o = make(i % 3)
    if let t = o:
        return score(t)
    return 0
`, 1000, true},
	{"optional_tri_conditional", aggregateOverwriteTriTypesV15 + aggregateOverwriteTriFuncsV15 +
		`func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    if i % 2 == 0:
        o = make(i % 3)
    if let t = o:
        return score(t)
    return 0
`, 500, true},
	{"optional_field", `struct Slot:
    value: []u8?
func step(i: Int) -> Int uses alloc, mem:
    let slot: Slot = Slot(value: core.make_u8(64))
    if let v = slot.value:
        return v.len - 64
    return 1
`, 1000, true},
	{"generic_optional_field", `struct Slot<T>:
    value: T?
func step(i: Int) -> Int uses alloc, mem:
    let slot: Slot<[]u8> = Slot<[]u8>(value: core.make_u8(64))
    if let v = slot.value:
        return v.len - 64
    return 1
`, 1000, true},
	{"recursive_struct_result", `struct Named:
    name: String
    id: Int
func make(n: Int) -> Named uses alloc, mem:
    if n == 0:
        return Named(name: "abc".copy(), id: 0)
    let inner: Named = make(n - 1)
    return Named(name: inner.name.copy(), id: inner.id + 1)
func step(i: Int) -> Int uses alloc, mem:
    let rec: Named = make(3)
    return rec.id + rec.name.len - 6
`, 4000, true},
	{"string_concat_accumulate", `func step(i: Int) -> Int uses alloc, mem:
    var acc: String = "a".copy()
    var k: Int = 0
    while k < 4:
        let piece: String = "b".copy()
        acc = acc + piece
        k = k + 1
    return acc.len - 5
`, 9000, false},
	{"string_param_reassign", `func grow(text: borrow String) -> Int uses alloc, mem:
    var local: String = text.copy()
    let bang: String = "!".copy()
    local = local + bang
    return local.len
func step(i: Int) -> Int uses alloc, mem:
    let text: String = "abc".copy()
    return grow(text) - 4
`, 4000, false},
}

// A String payload in a guarded enum field, a three-case enum field or
// optional local replaced by a call result (also in one branch arm), a
// struct whose heap leaves sit under optional fields, a String return field
// copied on two exits and a String local reassigned from a concatenation
// release each birth once on explicit v2 and select v2 on the default lane.
func TestAggregateOverwriteV15ReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range aggregateOverwriteRowsV15 {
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
			if got := guardedSumExitV14(t, auto); got != 0 {
				t.Fatalf("auto exit = %d, want 0", got)
			}
			if !row.legacy {
				return
			}
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source, compiler.MemoryRuntimeLegacy)
			if got := guardedSumExitV14(t, legacy); got != 0 {
				t.Fatalf("legacy exit = %d, want 0", got)
			}
		})
	}
}

// Doubling the iterations doubles the births and keeps the peak RSS flat.
func TestAggregateOverwriteV15KeepsRSSFlat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, row := range aggregateOverwriteRowsV15 {
		t.Run(row.name, func(t *testing.T) {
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

// A call replacement of a guarded field after a payload-less write has no
// release proof yet. It keeps a typed refusal on explicit v2 and falls back
// on the default lane with the forced-legacy exit.
func TestAggregateOverwriteV15KeepsTypedRefusals(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ name, source, want string }{
		{"call_empty_call_replace", aggregateOverwriteCallTypesV15 +
			`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: fresh())
    slot.value = Wrapped.empty
    slot.value = fresh()
` + aggregateOverwriteCallMatchV15, "aggregate transfer"},
		{"loop_empty_call_replace", aggregateOverwriteCallTypesV15 +
			`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: fresh())
    var k: Int = 0
    while k < 3:
        slot.value = Wrapped.empty
        slot.value = fresh()
        k = k + 1
` + aggregateOverwriteCallMatchV15, "aggregate transfer"},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := guardedSumSourceV14(row.source+aggregateOverwriteLoopV15, "1000")
			_, err := buildBlockLocalSource(t, row.name, source)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("explicit v2 build error = %v, want %q", err, row.want)
			}
			if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
				return
			}
			requireAutoAllocatorRefusal(t, source, row.want)
			arena, _ := buildGuardedSumPolicyV14(t, "arena", source,
				compiler.MemoryRuntimeLegacy)
			if got := guardedSumExitV14(t, arena); got != 0 {
				t.Fatalf("explicit arena exit = %d, want %d", got, 0)
			}
		})
	}
}

// A guarded enum field born by a call; each row adds its own writes.
const aggregateOverwriteCallTypesV15 = `struct Box:
    data: []u8
enum Wrapped:
    case box(Box)
    case empty
struct Slot:
    value: Wrapped
func fresh() -> Wrapped uses alloc, mem:
    return Wrapped.box(Box(data: core.make_u8(32)))
`

const aggregateOverwriteCallMatchV15 = `    match slot.value:
    case Wrapped.box(b):
        return b.data.len - 32
    case Wrapped.empty:
        return 3
`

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
			requireAutoAllocatorRefusal(t, source, row.want)
			arena, _ := buildGuardedSumPolicyV14(t, "arena", source,
				compiler.MemoryRuntimeLegacy)
			if got := guardedSumExitV14(t, arena); got != row.exit {
				t.Fatalf("explicit arena exit = %d, want %d", got, row.exit)
			}
		})
	}
}
