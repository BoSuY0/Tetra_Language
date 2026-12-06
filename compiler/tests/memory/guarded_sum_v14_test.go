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
	"tetra_language/compiler/internal/testkit"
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
