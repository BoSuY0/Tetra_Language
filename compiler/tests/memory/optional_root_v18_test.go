package memory_test

import (
	"runtime"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// Each row births an optional slice root straight from a builtin make, under
// its core name or an alias, and replaces it in a branch, in both arms or in
// a loop. Explicit v2 refused the first two shapes because the inline birth
// failed the slot produce check, and auto fell back to the previous default.
// Every step returns 0.
var optionalRootRowsV18 = []optionalRootRowV17{
	{"none_then_make", `func step(i: Int) -> Int uses alloc, mem:
    var x: []u8? = none
    if i % 2 == 0:
        x = make_u8(64)
    if let y = x:
        return y.len - 64
    return 0
`, "20000", 500, 10000, false},
	{"make_then_none", `func step(i: Int) -> Int uses alloc, mem:
    var x: []u8? = make_u8(64)
    if i % 2 == 0:
        x = none
    if let y = x:
        return y.len - 64
    return 0
`, "20000", 1000, 20000, true},
	{"make_then_make", `func step(i: Int) -> Int uses alloc, mem:
    var x: []u8? = core.make_u8(32)
    if i % 3 == 0:
        x = core.make_u8(64)
    if let y = x:
        if i % 3 == 0:
            return y.len - 64
        return y.len - 32
    return 1
`, "20000", 1334, 26667, false},
	{"loop_carried_make", `func step(i: Int) -> Int uses alloc, mem:
    var x: []u8? = none
    var j: Int = 0
    while j < 4:
        x = make_u8(16 + j)
        j = j + 1
    if let y = x:
        return y.len - 19
    return 1
`, "5000", 4000, 20000, true},
	{"make_i32_else", `func step(i: Int) -> Int uses alloc, mem:
    var x: []i32? = make_i32(8)
    if i % 2 == 0:
        x = none
    else:
        x = make_i32(4)
    if let y = x:
        return y.len - 4
    return 0
`, "20000", 1500, 30000, false},
	{"make_u16_bool", `func step(i: Int) -> Int uses alloc, mem:
    var x: []u16? = make_u16(8)
    var z: []bool? = none
    if i % 2 == 0:
        x = none
        z = make_bool(3)
    var t: Int = 0
    if let y = x:
        t = t + y.len - 8
    if let w = z:
        t = t + w.len - 3
    return t
`, "20000", 1500, 30000, false},
	{"mixed_call_make", `func step(i: Int) -> Int uses alloc, mem:
    var x: []u8? = fill()
    if i % 2 == 0:
        x = make_u8(64)
    if let y = x:
        if i % 2 == 0:
            return y.len - 64
        return y.len - 4096 + y[0] - 7
    return 1
`, "20000", 1500, 30000, false},
}

// Each generation is released exactly once on explicit v2, nothing is live at
// exit, the default lane selects v2, and its exit matches forced legacy where
// legacy builds the shape.
func TestOptionalRootV18BuiltinMakeReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range optionalRootRowsV18 {
		t.Run(row.name, func(t *testing.T) {
			source := optionalRootSlotSourceV16(row.step, "1000")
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

// The long run multiplies the births and keeps the peak RSS flat under the
// 1,600,000 KiB address-space cap. The loop row stops at 5000 iterations, so
// its 20000 traced births stay inside the 30 s trace timer.
func TestOptionalRootV18BuiltinMakeKeepsRSSFlat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, row := range optionalRootRowsV18 {
		t.Run(row.name, func(t *testing.T) {
			short, err := buildBlockLocalSource(t, row.name+"-1000",
				optionalRootSlotSourceV16(row.step, "1000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			long, err := buildBlockLocalSource(t, row.name+"-"+row.bound,
				optionalRootSlotSourceV16(row.step, row.bound))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			runIsolatedNativeRSSV1(t, row.name+"-1000", short, 1600000, 16384)
			runIsolatedNativeRSSV1(t, row.name+"-"+row.bound, long, 1600000, 16384)
			shortPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, short, row.births)
			longPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, long, row.long)
			if longPeak-shortPeak > 512 {
				t.Fatalf("peak RSS grew %d KiB from 1000 to %s iterations",
					longPeak-shortPeak, row.bound)
			}
		})
	}
}
