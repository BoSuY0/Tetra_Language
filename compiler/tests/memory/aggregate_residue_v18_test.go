package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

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
// generation. The default lane falls back with the forced-legacy exit.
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
			auto, stats := buildGuardedSumPolicyV14(t, "auto", source, compiler.MemoryRuntimeAuto)
			if stats.MemoryRuntimeSelection.SelectedRoute == "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source,
				compiler.MemoryRuntimeLegacy)
			if got, want := guardedSumExitV14(t, auto), guardedSumExitV14(t, legacy); got != want {
				t.Fatalf("auto exit = %d, legacy exit = %d", got, want)
			}
		})
	}
}
