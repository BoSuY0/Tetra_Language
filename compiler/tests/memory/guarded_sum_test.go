package memory_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

const guardedSumPreludeV14 = `struct Box:
    data: []u8
enum Wrapped:
    case box(Box)
    case empty
struct Slot:
    value: Wrapped
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
`

// Every step returns 3, so a wrong arm or a wrong payload byte changes the
// exit code that legacy and v2 must agree on.
const guardedSumLoopV14 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var sum: Int = 0
    while i < ITERATIONS:
        sum = sum + step(i)
        i = i + 1
    if sum != 3 * ITERATIONS:
        return 1
    return 0
`

// The old payload is released by the replacement; the later match only
// binds the payload-less case at run time.
const guardedSumReplaceWithEmptyV14 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    value = Wrapped.empty
    match value:
    case Wrapped.box(box):
        return 1
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14

// The box arm reads its payload, but the known empty tag makes that arm
// unreachable after the replacement.
const guardedSumUnreachableReadV14 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    value = Wrapped.empty
    match value:
    case Wrapped.box(box):
        return box.data[0] - 7
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14

// A zero-owner replacement followed by an owning one: two fills per step.
const guardedSumEmptyThenReboxV14 = guardedSumPreludeV14 +
	`func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    value = Wrapped.empty
    value = Wrapped.box(Box(data: fill()))
    match value:
    case Wrapped.box(box):
        return box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

// A callee overwrites the lent enum with a fresh struct payload, and the
// caller matches on the written-back value. The overwrite releases the
// caller's payload and the caller releases the replacement.
const guardedSumInoutStructPayloadV14 = guardedSumPreludeV14 +
	`func refill(value: inout Wrapped) -> Int uses alloc, mem:
    value = Wrapped.box(Box(data: fill()))
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    let r: Int = refill(value)
    match value:
    case Wrapped.box(box):
        return r + box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

// Two writebacks in a row: three fills per step.
const guardedSumInoutTwiceV14 = guardedSumPreludeV14 +
	`func refill(value: inout Wrapped) -> Int uses alloc, mem:
    value = Wrapped.box(Box(data: fill()))
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    let r: Int = refill(value)
    let s: Int = refill(value)
    match value:
    case Wrapped.box(box):
        return r + s + box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14

type guardedSumRowV14 struct {
	name, source string
	births       uint64
}

var guardedSumRowsV14 = []guardedSumRowV14{
	{"replace_with_empty", guardedSumReplaceWithEmptyV14, 1000},
	{"unreachable_arm_read", guardedSumUnreachableReadV14, 1000},
	{"empty_then_rebox", guardedSumEmptyThenReboxV14, 2000},
	{"inout_struct_payload", guardedSumInoutStructPayloadV14, 2000},
	{"inout_twice", guardedSumInoutTwiceV14, 3000},
}

func guardedSumSourceV14(source, iterations string) string {
	return strings.ReplaceAll(source, "ITERATIONS", iterations)
}

func buildGuardedSumPolicyV14(t *testing.T, name, source string,
	policy compiler.MemoryRuntimePolicy,
) (string, *compiler.BuildStats) {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, name)
	stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: policy})
	if err != nil {
		t.Fatalf("%s build: %v", name, err)
	}
	return binary, stats
}

func requireAutoAllocatorRefusal(t *testing.T, source, cause string) {
	t.Helper()
	dir := t.TempDir()
	input, binary := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64", compiler.BuildOptions{
		Jobs: 1, EmitMemoryReport: true,
	})
	const hint = "select --allocator=arena for process-lifetime storage"
	if err == nil || !strings.Contains(err.Error(), hint) || !strings.Contains(err.Error(), cause) {
		t.Fatalf("default allocator error = %v; want %q and %q", err, hint, cause)
	}
	for _, path := range []string{binary, binary + ".memory-runtime.json"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("refused default allocator published %s (stat: %v)", path, err)
		}
	}
}

func guardedSumExitV14(t *testing.T, binary string) int {
	t.Helper()
	err := testkit.RunNative(binary)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.ExitCode()
	}
	t.Fatalf("run %s: %v", binary, err)
	return -1
}

func TestGuardedSumV14ReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range guardedSumRowsV14 {
		t.Run(row.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(t, row.name,
				guardedSumSourceV14(row.source, "1000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, row.births)
		})
	}
}

func TestGuardedSumV14DefaultSelectsV2AndMatchesLegacy(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range guardedSumRowsV14 {
		t.Run(row.name, func(t *testing.T) {
			source := guardedSumSourceV14(row.source, "1000")
			auto, stats := buildGuardedSumPolicyV14(t, "auto", source,
				compiler.MemoryRuntimeAuto)
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, auto, 0, row.births)
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source,
				compiler.MemoryRuntimeLegacy)
			if got, want := guardedSumExitV14(t, auto), guardedSumExitV14(t, legacy); got != want ||
				got != 0 {
				t.Fatalf("auto exit = %d, legacy exit = %d, want both 0", got, want)
			}
		})
	}
}

// Doubling the iterations must not grow the resident peak by more than
// 512 KiB, under the suite's 1600000 KiB address-space cap.
func TestGuardedSumV14FlatRSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, row := range guardedSumRowsV14 {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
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

// Forms that still need a proof keep their typed refusals on explicit v2.
func TestGuardedSumV14KeepsRefusals(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ name, source, want string }{
		{"payload_read_after_release", guardedSumPreludeV14 +
			`func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    match value:
    case Wrapped.box(box):
        value = Wrapped.empty
        return box.data[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, "used after replacement"},
		{"aliased_payload", guardedSumPreludeV14 +
			`func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    match value:
    case Wrapped.box(box):
        let held: []u8 = box.data
        value = Wrapped.empty
        return held[0] - 4
    case Wrapped.empty:
        return 3
` + guardedSumLoopV14, "used after replacement"},
		{"inout_branchy_replacement", guardedSumPreludeV14 +
			`func refill(value: inout Wrapped, k: Int) -> Int uses alloc, mem:
    if k > 0:
        value = Wrapped.box(Box(data: fill()))
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    let r: Int = refill(value, i)
    match value:
    case Wrapped.box(box):
        return r + box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14, "unsupported inout allocation layout"},
		{"inout_replace_with_empty", guardedSumPreludeV14 +
			`func refill(value: inout Wrapped) -> Int uses alloc, mem:
    value = Wrapped.empty
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    let r: Int = refill(value)
    match value:
    case Wrapped.box(box):
        return 1
    case Wrapped.empty:
        return r + 3
` + guardedSumLoopV14, "unsupported inout allocation layout"},
		{"inout_payload_view_across_call", guardedSumPreludeV14 +
			`func refill(value: inout Wrapped) -> Int uses alloc, mem:
    value = Wrapped.box(Box(data: fill()))
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    match value:
    case Wrapped.box(box):
        let r: Int = refill(value)
        return r + box.data[0] - 4
    case Wrapped.empty:
        return 1
` + guardedSumLoopV14, "unsupported inout allocation layout"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, row.name,
				guardedSumSourceV14(row.source, "1000"))
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("explicit v2 build error = %v, want %q", err, row.want)
			}
		})
	}
}

// The match form of the v13 consume callee: the callee matches on the
// consumed struct's guarded enum field and returns from every arm. Each
// iteration births the payload and the marks slice; the callee releases
// both, whichever arm runs.
const guardedSumMatchConsumeV15 = enumFieldStructMatchSourceV13

// The arm ignores its binder and reads only the struct's other field.
const guardedSumMatchConsumeMarksV15 = enumInoutAggregatePreludeV13 +
	`func measure(value: consume Outer) -> Int:
    match value.packet:
    case Packet.bytes(data):
        return value.marks.len - 4
    case Packet.empty:
        return 1
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value)
` + enumInoutAggregateLoopV13

var guardedSumRowsV15 = []struct{ name, source string }{
	{"match_consume", guardedSumMatchConsumeV15},
	{"match_consume_marks", guardedSumMatchConsumeMarksV15},
}

func TestGuardedSumV15MatchConsumeReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range guardedSumRowsV15 {
		t.Run(row.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(t, row.name,
				enumInoutSourceV13(row.source, "1000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, 2000)
		})
	}
}

func TestGuardedSumV15MatchConsumeDefaultSelectsV2AndMatchesLegacy(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range guardedSumRowsV15 {
		t.Run(row.name, func(t *testing.T) {
			source := enumInoutSourceV13(row.source, "1000")
			auto, stats := buildGuardedSumPolicyV14(t, "auto", source,
				compiler.MemoryRuntimeAuto)
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, auto, 0, 2000)
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source,
				compiler.MemoryRuntimeLegacy)
			if got, want := guardedSumExitV14(t, auto), guardedSumExitV14(t, legacy); got != want ||
				got != 0 {
				t.Fatalf("auto exit = %d, legacy exit = %d, want both 0", got, want)
			}
		})
	}
}

// Doubling the iterations must not grow the resident peak by more than
// 512 KiB, under the suite's 1600000 KiB address-space cap.
func TestGuardedSumV15MatchConsumeFlatRSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, row := range guardedSumRowsV15 {
		t.Run(row.name, func(t *testing.T) {
			short, err := buildBlockLocalSource(t, row.name+"-1000",
				enumInoutSourceV13(row.source, "1000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			long, err := buildBlockLocalSource(t, row.name+"-2000",
				enumInoutSourceV13(row.source, "2000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			runIsolatedNativeRSSV1(t, row.name+"-1000", short, 1600000, 16384)
			runIsolatedNativeRSSV1(t, row.name+"-2000", long, 1600000, 16384)
			shortPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, short, 2000)
			longPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, long, 4000)
			if longPeak-shortPeak > 512 {
				t.Fatalf("peak RSS grew %d KiB from 1000 to 2000 iterations",
					longPeak-shortPeak)
			}
		})
	}
}

// Match-form consumes that need a further proof keep the aggregate-transfer
// refusal on explicit v2: a binder held by a let view, a binder indexed, and
// a struct whose enum field holds the payload-less case.
func TestGuardedSumV15MatchConsumeKeepsRefusals(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ name, source string }{
		{"binder_let_view", enumInoutAggregatePreludeV13 +
			`func measure(value: consume Outer) -> Int:
    match value.packet:
    case Packet.bytes(data):
        let held: []u8 = data
        return held.len + value.marks.len
    case Packet.empty:
        return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 36
` + enumInoutAggregateLoopV13},
		{"binder_index", enumInoutAggregatePreludeV13 +
			`func measure(value: consume Outer) -> Int:
    match value.packet:
    case Packet.bytes(data):
        return data[0] + value.marks.len - 4
    case Packet.empty:
        return 1
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value)
` + enumInoutAggregateLoopV13},
		{"empty_case_caller", enumInoutAggregatePreludeV13 +
			`func measure(value: consume Outer) -> Int:
    match value.packet:
    case Packet.bytes(data):
        return data.len + value.marks.len
    case Packet.empty:
        return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.empty
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 4
` + enumInoutAggregateLoopV13},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, row.name, enumInoutSourceV13(row.source, "1000"))
			if err == nil || !strings.Contains(err.Error(), "aggregate transfer") {
				t.Fatalf("explicit v2 build error = %v, want aggregate transfer", err)
			}
		})
	}
}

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
			requireAutoAllocatorRefusal(t, source, row.want)
			arena, _ := buildGuardedSumPolicyV14(t, "arena", source,
				compiler.MemoryRuntimeLegacy)
			if got := guardedSumExitV14(t, arena); got != 0 {
				t.Fatalf("explicit arena exit = %d, want %d", got, 0)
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
