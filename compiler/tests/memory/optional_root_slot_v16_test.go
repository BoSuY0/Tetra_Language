package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// A three-case enum whose cases hold an owned slice, an owned String and a
// flat struct of an owned slice. Every make call is one owned birth, and
// score returns 0 for each correct payload, so a wrong arm or a stale
// generation changes the exit code.
const optionalRootSlotTriV16 = `struct Box:
    data: []u8
enum Tri:
    case bytes([]u8)
    case text(String)
    case boxed(Box)
func fill() -> []u8 uses alloc, mem:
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

const optionalRootSlotLoopV16 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < ITERATIONS:
        bad = bad + step(i)
        i = i + 1
    return bad
`

type optionalRootSlotRowV16 struct {
	name, step string
	// births at 1000 and at 2000 iterations.
	births, doubled uint64
}

// An absent optional enum root assigned in a branch, in both arms, in a loop
// body, before an early return, twice in one arm, in an if-let or match arm,
// or reset to none after a birth.
var optionalRootSlotRowsV16 = []optionalRootSlotRowV16{
	{"conditional", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    if i % 2 == 0:
        o = make(i % 3)
    if let t = o:
        return score(t)
    return 0
`, 500, 1000},
	{"both_arms", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    if i % 2 == 0:
        o = make(i % 3)
    else:
        o = make((i + 1) % 3)
    if let t = o:
        return score(t)
    return 1
`, 1000, 2000},
	{"loop_body", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    var j: Int = 0
    while j < i % 4:
        o = make((i + j) % 3)
        j = j + 1
    if let t = o:
        return score(t)
    return 0
`, 1500, 3000},
	{"early_return", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    if i % 2 == 0:
        o = make(i % 3)
        if i % 4 == 0:
            return 0
    if let t = o:
        return score(t)
    return 0
`, 500, 1000},
	{"none_after_birth", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    if i % 2 == 0:
        o = make(i % 3)
        if i % 4 == 0:
            o = none
    if let t = o:
        return score(t)
    return 0
`, 500, 1000},
	{"reassign_twice", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    if i % 2 == 0:
        o = make(i % 3)
        o = make((i + 2) % 3)
    if let t = o:
        return score(t)
    return 0
`, 1000, 2000},
	{"iflet_arm", `func pick(i: Int) -> Int?:
    if i % 2 == 0:
        return i
    return none
func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    var p: Int? = pick(i)
    if let k = p:
        o = make(k % 3)
    if let t = o:
        return score(t)
    return 0
`, 500, 1000},
	{"match_arm", `func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    var e: Tri = make(i % 3)
    match e:
    case Tri.bytes(b):
        o = make(1)
    case Tri.text(s):
        o = none
    case Tri.boxed(x):
        o = make(0)
    if let t = o:
        return score(t)
    return 0
`, 1667, 3333},
}

func optionalRootSlotSourceV16(step, iterations string) string {
	return guardedSumSourceV14(optionalRootSlotTriV16+step+optionalRootSlotLoopV16, iterations)
}

// Each generation of the guarded slot is released exactly once on explicit
// v2, nothing is live at exit, the default lane selects v2, and the exit
// matches forced legacy.
func TestOptionalRootSlotV16ReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range optionalRootSlotRowsV16 {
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
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source, compiler.MemoryRuntimeLegacy)
			if got, want := guardedSumExitV14(t, auto), guardedSumExitV14(t, legacy); got != want ||
				got != 0 {
				t.Fatalf("auto exit = %d, legacy exit = %d, want both 0", got, want)
			}
		})
	}
}

// Doubling the iterations doubles the births and keeps the peak RSS flat
// under the 1,600,000 KiB address-space cap.
func TestOptionalRootSlotV16KeepsRSSFlat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, row := range optionalRootSlotRowsV16 {
		t.Run(row.name, func(t *testing.T) {
			short, err := buildBlockLocalSource(t, row.name+"-1000",
				optionalRootSlotSourceV16(row.step, "1000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			long, err := buildBlockLocalSource(t, row.name+"-2000",
				optionalRootSlotSourceV16(row.step, "2000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			runIsolatedNativeRSSV1(t, row.name+"-1000", short, 1600000, 16384)
			runIsolatedNativeRSSV1(t, row.name+"-2000", long, 1600000, 16384)
			shortPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, short, row.births)
			longPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, long, row.doubled)
			if longPeak-shortPeak > 512 {
				t.Fatalf("peak RSS grew %d KiB from 1000 to 2000 iterations",
					longPeak-shortPeak)
			}
		})
	}
}

// A root that may have been consumed before its read keeps the checker
// refusal on every lane. TestOptionalRootV17ReleasesExactly covers the
// present-born root reassigned in one arm, which the guarded slot now admits.
func TestOptionalRootSlotV16KeepsRefusals(t *testing.T) {
	t.Parallel()
	maybeConsumed := optionalRootSlotSourceV16(`func sink(t: consume Tri?) -> Int uses alloc, mem:
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var o: Tri? = none
    o = make(i % 3)
    if i % 2 == 0:
        sink(o)
    if let t = o:
        return score(t)
    return 0
`, "1000")
	if _, err := buildBlockLocalSource(t, "maybe-consumed", maybeConsumed); err == nil ||
		!strings.Contains(err.Error(), "may have been consumed after ownership join") {
		t.Fatalf("maybe-consumed build error = %v", err)
	}
}
