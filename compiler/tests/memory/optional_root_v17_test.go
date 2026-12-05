package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

type optionalRootRowV17 struct {
	name, step string
	// bound is the long run's iteration count; births are at 1000 and at bound.
	bound        string
	births, long uint64
	// legacy reports whether forced legacy builds the shape.
	legacy bool
}

// Each row is one shape that explicit v2 refused before: a present-born
// optional root replaced in an arm, an enum root reset to none after its
// whole value moved, a slice root replaced in a branch, and an optional
// String collection put at a loop-varying index. The enum_reset rows reset a
// heap enum root to none on the sum-generation lane, which v2 built before
// without the old payload's release. Every step returns 0.
var optionalRootRowsV17 = []optionalRootRowV17{
	{"present_born", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = make(0)
    if i % 2 == 0:
        o = make(i % 3)
    if let t = o:
        return score(t)
    return 0
`, "20000", 1500, 30000, true},
	{"present_born_else", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = make(i % 3)
    if i % 2 == 0:
        o = make((i + 1) % 3)
    else:
        o = none
    if let t = o:
        return score(t)
    return 0
`, "20000", 1500, 30000, true},
	{"move_then_none", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    if i % 2 == 0:
        o = make(i % 3)
    o = make((i + 1) % 3)
    let moved: Tri? = o
    o = none
    var r: Int = 1
    if let t = moved:
        r = score(t)
    if let u = o:
        return 5
    return r
`, "20000", 1500, 30000, true},
	{"slice_branch_replace", `func step(i: Int) -> Int uses alloc, mem:
    var o: []u8? = fill()
    if i % 2 == 0:
        o = fill()
    if let t = o:
        return t[0] - 7
    return 0
`, "20000", 1500, 30000, true},
	{"slice_branch_birth_read", `func step(i: Int) -> Int uses alloc, mem:
    var o: []u8? = none
    if i % 2 == 0:
        o = fill()
    if let t = o:
        return t[0] - 7
    return 0
`, "20000", 500, 10000, true},
	{"enum_reset_none", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = make(i % 3)
    o = none
    if let u = o:
        return 5
    return 0
`, "20000", 1000, 20000, true},
	{"enum_reset_after_replace", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    o = make(i % 3)
    var r: Int = 0
    if let t = o:
        r = r + score(t)
    o = none
    if let u = o:
        return 5
    return r
`, "20000", 1000, 20000, true},
	{"enum_reset_then_replace", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = make(i % 3)
    o = none
    o = make((i + 1) % 3)
    if let u = o:
        return score(u)
    return 7
`, "20000", 2000, 40000, true},
	{"string_put_loop_index", `func step(i: Int) -> Int uses alloc, mem:
    var xs: [](String?) = core.collection_new<String?>(4)
    var j: Int = 0
    while j < 4:
        let a: String? = "abc".copy()
        xs[j] = a
        j = j + 1
    var k: Int = 0
    while k < i % 3:
        let b: String? = "abcd".copy()
        xs[k] = b
        k = k + 1
    let c: String? = "ab".copy()
    xs[1] = c
    let taken: String? = xs[1]
    if let t = taken:
        return t.len - 2 + xs.len - 4
    return 1
`, "4000", 6999, 27999, false},
}

// Each generation is released exactly once on explicit v2, nothing is live at
// exit, the default lane selects v2, and its exit matches forced legacy where
// legacy builds the shape.
func TestOptionalRootV17ReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range optionalRootRowsV17 {
		t.Run(row.name, func(t *testing.T) {
			source := optionalRootSlotSourceV16(row.step, "1000")
			binary, err := buildBlockLocalSource(t, row.name, source)
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			want := 0
			testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, want, row.births)
			auto, stats := buildGuardedSumPolicyV14(t, "auto", source, compiler.MemoryRuntimeAuto)
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			if got := guardedSumExitV14(t, auto); got != want {
				t.Fatalf("auto exit = %d, want %d", got, want)
			}
			if !row.legacy {
				return
			}
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source, compiler.MemoryRuntimeLegacy)
			if got := guardedSumExitV14(t, legacy); got != want {
				t.Fatalf("legacy exit = %d, want %d", got, want)
			}
		})
	}
}

// The long run multiplies the births and keeps the peak RSS flat under the
// 1,600,000 KiB address-space cap. The String row stops at 4000 iterations, so
// its traced run stays inside the 30 s trace timer.
func TestOptionalRootV17KeepsRSSFlat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, row := range optionalRootRowsV17 {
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
			const residentLimit = 16_384
			shortPeak := testkit.RequireNativeReleaseAndRSS(t, short, row.births, false).RSS
			longPeak := testkit.RequireNativeReleaseAndRSS(t, long, row.long, false).RSS
			if shortPeak > residentLimit || longPeak > residentLimit {
				t.Fatalf("peak RSS %d and %d KiB, want at most %d KiB",
					shortPeak, longPeak, residentLimit)
			}
			if longPeak-shortPeak > 512 {
				t.Fatalf("peak RSS grew %d KiB from 1000 to %s iterations",
					longPeak-shortPeak, row.bound)
			}
		})
	}
}

// A put at a loop-varying index after the same element was taken still has
// to restore that element on every exit, so explicit v2 keeps refusing it,
// either at the restore check or, earlier, at the symbolic-index alias check.
func TestOptionalRootV17KeepsRefusals(t *testing.T) {
	t.Parallel()
	afterTake := optionalRootSlotSourceV16(`func step(i: Int) -> Int uses alloc, mem:
    var xs: [](String?) = core.collection_new<String?>(2)
    let a: String? = "abc".copy()
    xs[0] = a
    let taken: String? = xs[0]
    var j: Int = i % 2
    let b: String? = "abc".copy()
    xs[j] = b
    if let t = taken:
        return t.len - 3
    return 1
`, "1000")
	_, err := buildBlockLocalSource(t, "put-after-take", afterTake)
	if err == nil ||
		!strings.Contains(err.Error(), "inout collection element must be restored on every exit") &&
			!strings.Contains(err.Error(), "collection element access may alias a taken symbolic index") {
		t.Fatalf("put-after-take explicit v2 build error = %v", err)
	}
}

// A heap enum root moved whole on some path and then reset to none has no
// proof of the generation the reset still holds. Explicit v2 refuses it with
// a stable diagnostic, and the default lane falls back with the legacy exit.
func TestOptionalRootV17RefusesResetAfterWholeMove(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native fallback evidence requires linux-x64")
	}
	for _, row := range []struct{ name, step string }{
		{"one_arm_move", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    o = make(i % 3)
    var r: Int = 0
    if i % 2 == 0:
        let moved: Tri? = o
        if let t = moved:
            r = score(t)
    o = none
    if let u = o:
        return 5
    return r
`},
		{"both_arms_move", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = make(i % 3)
    var r: Int = 0
    if i % 2 == 0:
        let moved: Tri? = o
        if let t = moved:
            r = score(t)
    else:
        let moved2: Tri? = o
        if let t = moved2:
            r = score(t)
    o = none
    if let u = o:
        return 5
    return r
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := optionalRootSlotSourceV16(row.step, "1000")
			const want = "optional enum root reset to none after a whole move needs a generation proof"
			if _, err := buildBlockLocalSource(t, row.name, source); err == nil ||
				!strings.Contains(err.Error(), want) {
				t.Fatalf("explicit v2 build error = %v", err)
			}
			auto, stats := buildGuardedSumPolicyV14(t, "auto", source, compiler.MemoryRuntimeAuto)
			if stats.MemoryRuntimeSelection.SelectedRoute != "previous-default" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source, compiler.MemoryRuntimeLegacy)
			if got, want := guardedSumExitV14(t, auto), guardedSumExitV14(t, legacy); got != want {
				t.Fatalf("auto exit = %d, legacy exit = %d", got, want)
			}
		})
	}
}
