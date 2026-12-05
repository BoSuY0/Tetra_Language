package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// Declarations precede functions, so the error enum leads the prelude.
const guardedSumFailurePreludeV16 = `enum Failure:
    case stopped
` + guardedSumPreludeV14

// Edge exits of a function that replaces a guarded enum field: an early
// return before the replacement, a return between two replacements, a break
// or continue in a replacing loop, a throw before or after the replacement,
// a replacement inside an unsafe block, a borrow call of the field and a
// return that moves the field out. Every path releases each live leaf once.
var guardedSumEdgeRowsV16 = []guardedSumRowV16{
	{"early_return", guardedSumPreludeV14 + `func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    if i % 2 == 0:
        return 3
    slot.value = Wrapped.box(Box(data: fill()))
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, 1500},
	{"return_between_replacements", guardedSumPreludeV14 +
		`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    slot.value = Wrapped.box(Box(data: fill()))
    if i % 2 == 0:
        return 3
    slot.value = Wrapped.empty
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, 2000},
	{"loop_break", guardedSumPreludeV14 + `func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    var j: Int = 0
    while j < 5:
        if j == i % 4:
            break
        slot.value = Wrapped.box(Box(data: fill()))
        j = j + 1
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, 2500},
	{"loop_continue", guardedSumPreludeV14 + `func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    var j: Int = 0
    while j < 5:
        j = j + 1
        if j == i % 4:
            continue
        slot.value = Wrapped.box(Box(data: fill()))
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, 5250},
	{"throw_before", guardedSumFailurePreludeV16 +
		`func work(i: Int) -> Int throws Failure uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    if i % 2 == 0:
        throw Failure.stopped
    slot.value = Wrapped.box(Box(data: fill()))
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
func step(i: Int) -> Int uses alloc, mem:
    return catch work(i):
    case Failure.stopped:
        3
` + guardedSumLoopV14, 1500},
	{"throw_after", guardedSumFailurePreludeV16 +
		`func work(i: Int) -> Int throws Failure uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    slot.value = Wrapped.box(Box(data: fill()))
    if i % 2 == 0:
        throw Failure.stopped
    slot.value = Wrapped.empty
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
func step(i: Int) -> Int uses alloc, mem:
    return catch work(i):
    case Failure.stopped:
        3
` + guardedSumLoopV14, 2000},
	{"unsafe_block", guardedSumPreludeV14 + `func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    unsafe:
        slot.value = Wrapped.box(Box(data: fill()))
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, 2000},
	{"field_borrow_call", guardedSumPreludeV14 + `func peek(w: Wrapped) -> Int uses alloc, mem:
    match w:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    let r: Int = peek(slot.value)
    slot.value = Wrapped.box(Box(data: fill()))
    return r
` + guardedSumLoopV14, 2000},
	{"field_return", guardedSumPreludeV14 + `func make() -> Wrapped uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    return slot.value
func step(i: Int) -> Int uses alloc, mem:
    let w: Wrapped = make()
    match w:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, 1000},
}

func TestGuardedSumV16EdgeExitsReleaseExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range guardedSumEdgeRowsV16 {
		t.Run(row.name, func(t *testing.T) {
			source := guardedSumSourceV14(row.source, "1000")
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

// Moves of a guarded enum field or of the whole local are transfers the
// struct-local proof does not cover. They keep the typed "aggregate
// transfer" refusal on explicit v2, not an untyped PLIR verifier error, and
// fall back on the default lane with the forced-legacy exit.
func TestGuardedSumV16FieldMoveKeepsTypedRefusals(t *testing.T) {
	t.Parallel()
	const consumer = `func eat(w: consume Wrapped) -> Int uses alloc, mem:
    match w:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
`
	for _, row := range []struct{ name, source, want string }{
		{"field_consume_then_replace", guardedSumPreludeV14 + consumer +
			`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    let r: Int = eat(slot.value)
    slot.value = Wrapped.box(Box(data: fill()))
    return r
` + guardedSumLoopV14, "aggregate transfer"},
		{"field_consume", guardedSumPreludeV14 + consumer +
			`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    return eat(slot.value)
` + guardedSumLoopV14, "aggregate transfer"},
		{"field_into_literal", guardedSumPreludeV14 +
			`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    let other: Slot = Slot(value: slot.value)
    match other.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, "aggregate transfer"},
		{"field_into_case", `struct Box:
    data: []u8
enum Wrapped:
    case box(Box)
    case empty
struct Slot:
    value: Wrapped
enum Outer:
    case held(Wrapped)
    case gone
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    let o: Outer = Outer.held(slot.value)
    match o:
    case Outer.held(w):
        return 3
    case Outer.gone:
        return 3
` + guardedSumLoopV14, "aggregate transfer"},
		{"whole_consume", guardedSumPreludeV14 + `func eats(s: consume Slot) -> Int uses alloc, mem:
    match s.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    slot.value = Wrapped.box(Box(data: fill()))
    return eats(slot)
` + guardedSumLoopV14, "aggregate transfer"},
		{"unsafe_branch_replace", guardedSumPreludeV14 +
			`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    unsafe:
        if i % 2 == 0:
            slot.value = Wrapped.empty
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, "aggregate transfer"},
		{"unsafe_whole_assign", guardedSumPreludeV14 +
			`func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    unsafe:
        slot = Slot(value: Wrapped.box(Box(data: fill())))
    match slot.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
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

// Returning the whole local hands back a struct whose field is a guarded
// sum. No lane anchors that allocation yet, so every lane refuses the same
// way and the default lane loses nothing.
func TestGuardedSumV16WholeReturnRefusedOnEveryLane(t *testing.T) {
	t.Parallel()
	source := guardedSumSourceV14(guardedSumPreludeV14+`func make() -> Slot uses alloc, mem:
    var slot: Slot = Slot(value: Wrapped.box(Box(data: fill())))
    slot.value = Wrapped.box(Box(data: fill()))
    return slot
func step(i: Int) -> Int uses alloc, mem:
    let s: Slot = make()
    match s.value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
`+guardedSumLoopV14, "1000")
	const want = "cannot anchor an allocation"
	if _, err := buildBlockLocalSource(t, "whole_return", source); err == nil ||
		!strings.Contains(err.Error(), want) {
		t.Fatalf("explicit v2 build error = %v, want %q", err, want)
	}
	for _, lane := range []struct {
		name   string
		policy compiler.MemoryRuntimePolicy
	}{
		{"auto", compiler.MemoryRuntimeAuto}, {"legacy", compiler.MemoryRuntimeLegacy},
	} {
		_, err := compileGuardedSumPolicyV16(t, lane.name, source, lane.policy)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s build error = %v, want %q", lane.name, err, want)
		}
	}
}

func compileGuardedSumPolicyV16(t *testing.T, name, source string,
	policy compiler.MemoryRuntimePolicy,
) (*compiler.BuildStats, error) {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, name), "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: policy})
}
