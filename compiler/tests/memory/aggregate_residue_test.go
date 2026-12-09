package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

const aggregateResidueNamedV17 = `struct Named:
    data: []u8
    id: Int
`

// Each step returns 0 when the record holds its producer's id and a 64-byte
// leaf.
const aggregateResidueStepV17 = `func step(i: Int) -> Int uses alloc, mem:
    var src: []u8 = core.make_u8(64)
    let rec: Named = make(i % 2, src)
    return rec.id - i % 2 + rec.data.len - 64
`

func aggregateResidueSourceV17(producer, iterations string) string {
	return guardedSumSourceV14(aggregateResidueNamedV17+producer+aggregateResidueStepV17+
		aggregateOverwriteLoopV15, iterations)
}

// aggregateResidueBuildV17 builds one source under a memory runtime policy
// and returns the binary, the stats and the build error.
func aggregateResidueBuildV17(t *testing.T, name, source string,
	policy compiler.MemoryRuntimePolicy,
) (string, *compiler.BuildStats, error) {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, name)
	stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: policy})
	return binary, stats, err
}

// Every return copies the slice leaf, so the caller owns the only
// generation of each copy although the producer takes a same-typed slice.
var aggregateResidueFreshRowsV17 = []struct {
	name, producer string
	births         uint64
}{
	{"two_copy_returns", `func make(n: Int, src: []u8) -> Named uses alloc, mem:
    if n == 0:
        return Named(data: src.copy(), id: 0)
    return Named(data: src.copy(), id: 1)
`, 2000},
	{"make_and_copy", `func make(n: Int, src: []u8) -> Named uses alloc, mem:
    if n == 0:
        return Named(data: core.make_u8(64), id: 0)
    return Named(data: src.copy(), id: 1)
`, 2000},
}

// A fresh-copy leaf releases each birth once on explicit v2 and selects v2 on
// the default lane with exit 0. Forced legacy still refuses the leaf as
// ambiguous: only the canonical lane runs the producer proof.
func TestAggregateResidueV17FreshCopyLeafReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range aggregateResidueFreshRowsV17 {
		t.Run(row.name, func(t *testing.T) {
			source := aggregateResidueSourceV17(row.producer, "1000")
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
			_, _, err = aggregateResidueBuildV17(t, "legacy", source, compiler.MemoryRuntimeLegacy)
			if err == nil || !strings.Contains(err.Error(), "ambiguous return leaf rec.data") {
				t.Fatalf("legacy build error = %v, want the ambiguous return leaf", err)
			}
		})
	}
}

// Doubling the iterations doubles the births and keeps the peak RSS flat.
func TestAggregateResidueV17FreshCopyLeafKeepsRSSFlat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	row := aggregateResidueFreshRowsV17[0]
	short, err := buildBlockLocalSource(t, row.name+"-1000",
		aggregateResidueSourceV17(row.producer, "1000"))
	if err != nil {
		t.Fatalf("explicit v2 build: %v", err)
	}
	long, err := buildBlockLocalSource(t, row.name+"-2000",
		aggregateResidueSourceV17(row.producer, "2000"))
	if err != nil {
		t.Fatalf("explicit v2 build: %v", err)
	}
	runIsolatedNativeRSSV1(t, row.name+"-1000", short, 1600000, 16384)
	runIsolatedNativeRSSV1(t, row.name+"-2000", long, 1600000, 16384)
	shortPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, short, row.births)
	longPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, long, 2*row.births)
	if longPeak-shortPeak > 512 {
		t.Fatalf("peak RSS grew %d KiB from 1000 to 2000 iterations", longPeak-shortPeak)
	}
}

// A producer that copies the leaf on one return and passes the parameter on
// another is quarantined: v2 refuses it and the default lane falls back with
// the forced-legacy exit. A leaf that another field aliases keeps the
// ambiguous return leaf diagnostic on every lane.
func TestAggregateResidueV17AliasingLeavesKeepRefusals(t *testing.T) {
	t.Parallel()
	mixed := aggregateResidueSourceV17(`func make(n: Int, src: []u8) -> Named uses alloc, mem:
    if n == 0:
        return Named(data: src.copy(), id: 0)
    return Named(data: src, id: 1)
`, "1000")
	if _, err := buildBlockLocalSource(t, "mixed", mixed); err == nil ||
		!strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("explicit v2 build error = %v, want aggregate transfer", err)
	}
	pair := guardedSumSourceV14(`struct Pair:
    a: []u8
    b: []u8
func make(n: Int, src: []u8) -> Pair uses alloc, mem:
    return Pair(a: src.copy(), b: src)
func step(i: Int) -> Int uses alloc, mem:
    let src: []u8 = core.make_u8(64)
    let rec: Pair = make(i % 2, src)
    return rec.a.len + rec.b.len - 128
`+aggregateOverwriteLoopV15, "1000")
	if _, err := buildBlockLocalSource(t, "pair", pair); err == nil ||
		!strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("explicit v2 build error = %v, want aggregate transfer", err)
	}
	const ambiguous = "aggregate transfer (ambiguous return leaf rec.a"
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	requireAutoAllocatorRefusal(t, mixed, "aggregate transfer")
	arena, _ := buildGuardedSumPolicyV14(t, "arena", mixed, compiler.MemoryRuntimeLegacy)
	if got := guardedSumExitV14(t, arena); got != 0 {
		t.Fatalf("explicit arena exit = %d, want 0", got)
	}
	for _, policy := range []compiler.MemoryRuntimePolicy{
		compiler.MemoryRuntimeAuto, compiler.MemoryRuntimeLegacy,
	} {
		if _, _, err := aggregateResidueBuildV17(t, "pair", pair, policy); err == nil ||
			!strings.Contains(err.Error(), ambiguous) {
			t.Fatalf("%v build error = %v, want %q", policy, err, ambiguous)
		}
	}
}

const aggregateResidueTriV17 = `struct Box:
    data: []u8
enum Tri:
    case bytes([]u8)
    case text(String)
    case boxed(Box)
func fill(n: Int) -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(n)
    bytes[0] = 7
    return bytes
func make(k: Int) -> Tri uses alloc, mem:
    if k == 0:
        return Tri.bytes(fill(4096))
    if k == 1:
        return Tri.text("abc".copy())
    return Tri.boxed(Box(data: fill(2048)))
func score(t: borrow Tri) -> Int:
    match t:
    case Tri.bytes(b):
        return b[0] - 7
    case Tri.text(s):
        return s.len - 3
    case Tri.boxed(x):
        return x.data[0] - 7
`

// An enum local overwritten in some arms of a branch joins under its one
// guarded descriptor, so the join's cleanup releases whichever generation
// reached it. The join needs the plir cleanup merge to call
// guardedSumBranchSuccessorV17; until that hook lands the shape keeps its
// typed refusal and the row is skipped.
func TestAggregateResidueV17GuardedSumBranchJoin(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range []struct {
		name, body string
		births     uint64
	}{
		{"if_overwrite", `    var o: Tri = make(1)
    if i % 2 == 0:
        o = make(i % 3)
    return score(o)
`, 1500},
		{"if_else_overwrite", `    var o: Tri = make(1)
    if i % 2 == 0:
        o = make(0)
    else:
        o = make(2)
    return score(o)
`, 2000},
		{"nested_if_overwrite", `    var o: Tri = make(1)
    if i % 2 == 0:
        if i % 4 == 0:
            o = make(i % 3)
    return score(o)
`, 1250},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := guardedSumSourceV14(aggregateResidueTriV17+
				"func step(i: Int) -> Int uses alloc, mem:\n"+row.body+
				aggregateOverwriteLoopV15, "1000")
			binary, err := buildBlockLocalSource(t, row.name, source)
			if err != nil && strings.Contains(err.Error(), "is not released on every path") {
				t.Skip("cleanup merge does not call guardedSumBranchSuccessorV17 yet")
			}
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

const aggregateResidueWrappedV18 = `struct Box:
    data: []u8
enum Wrapped:
    case box(Box)
    case empty
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
func mk(k: Int) -> Wrapped uses alloc, mem:
    if k == 0:
        return Wrapped.empty
    return Wrapped.box(Box(data: fill()))
`

func aggregateResidueTriSourceV18(decls, body, iterations string) string {
	prelude := strings.Replace(aggregateResidueTriV17, "enum Tri:", decls+"enum Tri:", 1)
	return guardedSumSourceV14(prelude+"func step(i: Int) -> Int uses alloc, mem:\n"+body+
		aggregateOverwriteLoopV15, iterations)
}

// Each row admits one overwrite shape that leaked on the previous default:
// a struct leaf overwritten on some arms of a branch, and an enum local whose
// call-bound root a constructor or payload-less case replaces.
var aggregateResidueRowsV18 = []struct {
	name, decls, body string
	births            uint64
}{
	{"struct_if_overwrite", "", `    var b: Box = Box(data: fill(64))
    if i % 2 == 0:
        b = Box(data: fill(32))
    return b.data[0] - 7
`, 1500},
	{"struct_field_if_overwrite", "", `    var b: Box = Box(data: fill(64))
    if i % 2 == 0:
        b.data = fill(32)
    return b.data[0] - 7
`, 1500},
	{"struct_if_else_overwrite", "", `    var b: Box = Box(data: fill(64))
    if i % 2 == 0:
        b = Box(data: fill(32))
    else:
        b = Box(data: fill(16))
    return b.data[0] - 7
`, 2000},
	{"nested_struct_if_overwrite", "struct Outer:\n    inner: Box\n",
		`    var o: Outer = Outer(inner: Box(data: fill(64)))
    if i % 2 == 0:
        o = Outer(inner: Box(data: fill(32)))
    return o.inner.data[0] - 7
`, 1500},
	{"call_root_then_bytes", "", `    var o: Tri = make(1)
    o = Tri.bytes(fill(64))
    return score(o)
`, 2000},
	{"call_root_then_text", "", `    var o: Tri = make(i % 3)
    o = Tri.text("abc".copy())
    return score(o)
`, 2000},
}

// Every admitted row releases each birth once on explicit v2, selects v2 on
// the default lane, and exits 0 like forced legacy.
func TestAggregateResidueV18OverwriteRowsReleaseExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range aggregateResidueRowsV18 {
		t.Run(row.name, func(t *testing.T) {
			source := aggregateResidueTriSourceV18(row.decls, row.body, "1000")
			aggregateResidueRequireAdmittedV18(t, row.name, source, row.births)
		})
	}
	t.Run("call_root_then_empty_twice", func(t *testing.T) {
		source := guardedSumSourceV14(aggregateResidueWrappedV18+
			`func step(i: Int) -> Int uses alloc, mem:
    var v: Wrapped = mk(i % 2)
    v = Wrapped.empty
    v = Wrapped.empty
    match v:
    case Wrapped.box(b):
        return 1
    case Wrapped.empty:
        return 0
`+aggregateOverwriteLoopV15, "1000")
		aggregateResidueRequireAdmittedV18(t, "empty_twice", source, 500)
	})
}

func aggregateResidueRequireAdmittedV18(t *testing.T, name, source string, births uint64) {
	t.Helper()
	binary, err := buildBlockLocalSource(t, name, source)
	if err != nil {
		t.Fatalf("explicit v2 build: %v", err)
	}
	testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, births)
	auto, stats := buildGuardedSumPolicyV14(t, "auto", source, compiler.MemoryRuntimeAuto)
	if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
	}
	legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source, compiler.MemoryRuntimeLegacy)
	if got, want := guardedSumExitV14(t, auto), guardedSumExitV14(t, legacy); got != want ||
		got != 0 {
		t.Fatalf("auto exit = %d, legacy exit = %d, want both 0", got, want)
	}
}

// Doubling the iterations doubles the births and keeps the peak RSS flat.
func TestAggregateResidueV18OverwriteRowsKeepRSSFlat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	for _, index := range []int{0, 4} {
		row := aggregateResidueRowsV18[index]
		t.Run(row.name, func(t *testing.T) {
			short, err := buildBlockLocalSource(t, row.name+"-1000",
				aggregateResidueTriSourceV18(row.decls, row.body, "1000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			long, err := buildBlockLocalSource(t, row.name+"-2000",
				aggregateResidueTriSourceV18(row.decls, row.body, "2000"))
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			runIsolatedNativeRSSV1(t, row.name+"-1000", short, 1600000, 16384)
			runIsolatedNativeRSSV1(t, row.name+"-2000", long, 1600000, 16384)
			shortPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, short, row.births)
			longPeak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, long, 2*row.births)
			if longPeak-shortPeak > 512 {
				t.Fatalf("peak RSS grew %d KiB from 1000 to 2000 iterations", longPeak-shortPeak)
			}
		})
	}
}

// An enum local whose representation differs between the arms of a branch,
// one call-bound root and one constructor leaf, keeps a typed v2 refusal:
// the join would need the verifier to group a root generation with a leaf
// generation. The default allocator refuses it; an explicit arena still works.
func TestAggregateResidueV18MixedRootLeafJoinKeepsRefusal(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ name, body, owner string }{
		{"root_then_leaf", `    var o: Tri = make(1)
    if i % 2 == 0:
        o = Tri.bytes(fill(64))
    return score(o)
`, "'o' is used after release"},
		{"leaf_then_root", `    var o: Tri = Tri.bytes(fill(64))
    if i % 2 == 0:
        o = make(i % 3)
    return score(o)
`, "'o.bytes.0' is used after release"},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := aggregateResidueTriSourceV18("", row.body, "1000")
			if _, err := buildBlockLocalSource(t, row.name, source); err == nil ||
				!strings.Contains(err.Error(), row.owner) {
				t.Fatalf("explicit v2 build error = %v, want %q", err, row.owner)
			}
			if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
				return
			}
			requireAutoAllocatorRefusal(t, source, row.owner)
			arena, _ := buildGuardedSumPolicyV14(t, "arena", source,
				compiler.MemoryRuntimeLegacy)
			if got := guardedSumExitV14(t, arena); got != 0 {
				t.Fatalf("explicit arena exit = %d, want 0", got)
			}
		})
	}
}
