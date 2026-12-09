package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"tetra_language/compiler"
)

// A String-valued match expression whose arms each birth a String is admitted
// by the v2 checker since V16, so auto selects v2 for it.
const ownedStringMatchSourceV15 = `enum Kind:
    case short
    case long
func step(i: Int) -> Int uses alloc, mem:
    var kind: Kind = Kind.short
    if i % 2 == 0:
        kind = Kind.long
    let text: String = match kind:
    case Kind.short:
        "ab".copy()
    case Kind.long:
        "abcd".copy()
    if i % 2 == 0:
        return text.len - 4
    return text.len - 2
func main() -> Int uses alloc, mem:
    return step(0) + step(1)
`

func TestOwnedStringMatchSelectsV2V15(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native route evidence requires linux-x64")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, []byte(ownedStringMatchSourceV15), 0o600); err != nil {
		t.Fatal(err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, "auto"),
		"linux-x64", compiler.BuildOptions{Jobs: 1})
	if err != nil {
		t.Fatalf("auto build: %v", err)
	}
	if stats.MemoryRuntimeSelection == nil ||
		stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("auto selection = %+v", stats.MemoryRuntimeSelection)
	}
	_, err = compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, "v2"), "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
	if err != nil {
		t.Fatalf("explicit v2 refused the String match expression: %v", err)
	}
}

const ownedStringBranchPreludeV16 = `func mk(n: Int) -> String uses alloc, mem:
    if n % 2 == 0:
        return "xy".copy()
    return "z".copy()
`

// ownedStringBranchRowsV16 cover String births in functions with branches: a
// String let initialized by a match, String `+` lets inside both arms of an
// if, and a producer whose returns are a copy and a concatenation. Each row
// lists its births per iteration.
var ownedStringBranchRowsV16 = []nativeLaneRowV13{
	{"match_let", 1, `enum Kind:
    case short
    case long
func step(i: Int) -> Int uses alloc, mem:
    var kind: Kind = Kind.short
    if i % 2 == 0:
        kind = Kind.long
    let text: String = match kind:
    case Kind.short:
        "ab".copy()
    case Kind.long:
        "abcd".copy()
    if i % 2 == 0:
        return text.len - 4
    return text.len - 2
` + collectionNestedLoopMainV13},
	{"branch_concat_lets", 6, ownedStringBranchPreludeV16 + `func step(i: Int) -> Int uses alloc, mem:
    let a: String = "ab".copy()
    var total: Int = 0
    if i % 2 == 0:
        let j: String = a + mk(i) + "q" + mk(i + 1)
        total = j.len
    else:
        let k: String = mk(i) + a + "q" + mk(i + 1)
        total = k.len + 1
    if i % 2 == 0:
        return total - 6
    return total - 7
` + collectionNestedLoopMainV13},
	{"branch_concat_return", 4, `func pair(n: Int) -> String uses alloc, mem:
    if n == 0:
        return "x".copy()
    let a: String = "a".copy()
    let b: String = "b".copy()
    return a + b
func step(i: Int) -> Int uses alloc, mem:
    let s: String = pair(1)
    let t: String = pair(0)
    return s.len + t.len - 3
` + collectionNestedLoopMainV13},
}

func TestOwnedStringBranchNativeV16(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, ownedStringBranchRowsV16)
}
