package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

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
