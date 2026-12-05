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

const enumInoutAggregatePreludeV13 = `enum Packet:
    case bytes([]u8)
    case empty
struct Outer:
    packet: Packet
    marks: []i32
`

const enumInoutAggregateLoopV13 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < ITERATIONS:
        let result: Int = step(i)
        if result != 0:
            return 1
        i = i + 1
    return 0
`

// The callee overwrites the lent enum with a fresh payload in the case that
// holds every owner. Each iteration births the caller's payload and the
// replacement; the overwrite releases the first and the caller the second.
const enumInoutWritebackSourceV13 = enumInoutAggregatePreludeV13 +
	`func replace(value: inout Packet) -> Int uses alloc, mem:
    value = Packet.bytes(core.make_u8(32))
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(64))
    return replace(value)
` + enumInoutAggregateLoopV13

// A struct built from a moved enum local and a fresh slice is consumed by a
// callee that reads one scalar. Both owners release in the callee.
const enumFieldStructTransferSourceV13 = enumInoutAggregatePreludeV13 +
	`func measure(value: consume Outer) -> Int:
    return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 4
` + enumInoutAggregateLoopV13

// A match on the consumed enum field: every arm returns a scalar read. The
// v15 match-consume proof admits it (guarded_sum_v15_test.go).
const enumFieldStructMatchSourceV13 = enumInoutAggregatePreludeV13 +
	`func measure(value: consume Outer) -> Int:
    match value.packet:
    case Packet.bytes(data):
        return data.len + value.marks.len
    case Packet.empty:
        return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 36
` + enumInoutAggregateLoopV13

func enumInoutSourceV13(source, iterations string) string {
	return strings.ReplaceAll(source, "ITERATIONS", iterations)
}

func TestEnumInoutAggregateTransferV13ReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range []struct {
		name, source string
		births       uint64
	}{
		{"inout_writeback", enumInoutWritebackSourceV13, 2000},
		{"struct_enum_field", enumFieldStructTransferSourceV13, 2000},
	} {
		t.Run(row.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(t, row.name,
				enumInoutSourceV13(row.source, "1000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, row.births)
		})
	}
}

func TestEnumInoutAggregateTransferV13DefaultSelectsV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range []struct{ name, source string }{
		{"inout_writeback", enumInoutWritebackSourceV13},
		{"struct_enum_field", enumFieldStructTransferSourceV13},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "main.tetra")
			source := enumInoutSourceV13(row.source, "1000")
			if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(dir, "default")
			stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
				compiler.BuildOptions{Jobs: 1})
			if err != nil {
				t.Fatalf("default build: %v", err)
			}
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, 2000)
		})
	}
}

// Doubling the iterations must not grow the resident peak by more than
// 512 KiB, under the suite's 1600000 KiB address-space cap.
func TestEnumInoutAggregateTransferV13FlatRSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, row := range []struct{ name, source string }{
		{"inout_writeback", enumInoutWritebackSourceV13},
		{"struct_enum_field", enumFieldStructTransferSourceV13},
	} {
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

func TestEnumInoutAggregateTransferV13KeepsRefusals(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ name, source, want string }{
		{"inout_empty_caller", enumInoutAggregatePreludeV13 +
			`func replace(value: inout Packet) -> Int uses alloc, mem:
    value = Packet.bytes(core.make_u8(32))
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var value: Packet = Packet.empty
    return replace(value)
` + enumInoutAggregateLoopV13, "unsupported inout allocation layout"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, row.name,
				enumInoutSourceV13(row.source, "1000"))
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("explicit v2 build error = %v, want %q", err, row.want)
			}
		})
	}
}
