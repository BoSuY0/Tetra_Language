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

const ownedStringMatchPreludeV17 = `enum Choice:
    case left
    case right
`

// ownedStringMatchPickV17 is the shape that used to fail the teardown freeze
// with MEMRT2011: a String let born in every arm of a match flows into the
// owned String result of its function.
const ownedStringMatchPickV17 = `func pick(c: Choice) -> String uses alloc, mem:
    let s: String = match c:
    case Choice.left:
        "a".copy()
    case Choice.right:
        "bb".copy()
`

// ownedStringMatchStepV17 calls pick once per arm, so every row sees both arm
// births. The left result has length one and the right result length two
// unless a row says otherwise.
const ownedStringMatchStepV17 = `func step(i: Int) -> Int uses alloc, mem:
    let a: String = pick(Choice.left)
    let b: String = pick(Choice.right)
    return a.len + b.len - 3
`

// ownedStringMatchResultRowsV17 cover match-let Strings that reach an owned
// String result. Each row lists its births per iteration of step.
var ownedStringMatchResultRowsV17 = []nativeLaneRowV13{
	{"return_match_let", 2, ownedStringMatchPreludeV17 + ownedStringMatchPickV17 +
		"    return s\n" + ownedStringMatchStepV17 + collectionNestedLoopMainV13},
	{"return_alias", 2, ownedStringMatchPreludeV17 + ownedStringMatchPickV17 +
		"    let t: String = s\n    return t\n" + ownedStringMatchStepV17 +
		collectionNestedLoopMainV13},
	{"local_scrutinee", 2, ownedStringMatchPreludeV17 +
		`func pick(c: Choice) -> String uses alloc, mem:
    let d: Choice = c
    let s: String = match d:
    case Choice.left:
        "a".copy()
    case Choice.right:
        "bb".copy()
    return s
` + ownedStringMatchStepV17 + collectionNestedLoopMainV13},
	{"guarded_arm", 2, ownedStringMatchPreludeV17 + `func pick(c: Choice) -> String uses alloc, mem:
    let k: Int = 1
    let s: String = match c:
    case Choice.left if k > 0:
        "a".copy()
    case Choice.left:
        "aa".copy()
    case Choice.right:
        "bb".copy()
    return s
` + ownedStringMatchStepV17 + collectionNestedLoopMainV13},
	{"early_copy_return", 3, ownedStringMatchPreludeV17 + ownedStringMatchPickV17 +
		"    if s.len > 1:\n        return \"zz\".copy()\n    return s\n" +
		ownedStringMatchStepV17 + collectionNestedLoopMainV13},
	{"concat_return", 4, ownedStringMatchPreludeV17 + ownedStringMatchPickV17 +
		"    return s + \"q\"\n" + `func step(i: Int) -> Int uses alloc, mem:
    let a: String = pick(Choice.left)
    let b: String = pick(Choice.right)
    return a.len + b.len - 5
` + collectionNestedLoopMainV13},
	{"drop_then_copy", 4, ownedStringMatchPreludeV17 + ownedStringMatchPickV17 +
		"    drop(s)\n    return \"abc\".copy()\n" + `func step(i: Int) -> Int uses alloc, mem:
    let a: String = pick(Choice.left)
    let b: String = pick(Choice.right)
    return a.len + b.len - 6
` + collectionNestedLoopMainV13},
	{"two_match_lets", 4, ownedStringMatchPreludeV17 + ownedStringMatchPickV17 +
		`    let u: String = match c:
    case Choice.left:
        "cc".copy()
    case Choice.right:
        "d".copy()
    if s.len > 1:
        return u
    return s
func step(i: Int) -> Int uses alloc, mem:
    let a: String = pick(Choice.left)
    let b: String = pick(Choice.right)
    return a.len + b.len - 2
` + collectionNestedLoopMainV13},
	{"moved_into_local_struct", 4, ownedStringMatchPreludeV17 + `struct Rec:
    name: String
` + ownedStringMatchPickV17 + `    let r: Rec = Rec(name: s)
    return r.name.copy()
` + ownedStringMatchStepV17 + collectionNestedLoopMainV13},
	{"caller_drop", 2, ownedStringMatchPreludeV17 + ownedStringMatchPickV17 +
		"    return s\n" + `func step(i: Int) -> Int uses alloc, mem:
    let a: String = pick(Choice.left)
    let b: String = pick(Choice.right)
    let n: Int = a.len + b.len
    drop(a)
    drop(b)
    return n - 3
` + collectionNestedLoopMainV13},
}

func TestOwnedStringMatchResultV17Native(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, ownedStringMatchResultRowsV17)
}

// TestOwnedStringMatchResultV17Refusals keeps results that are not a plain
// owned String refused on the explicit V2 lane. Where the default lane builds
// the row (onDefault), it picks the previous runtime and runs to a zero exit.
// The throwing row fails the default lane's allocplan verifier on the catch
// arm's copy, as it did before this change, so only its V2 refusal is pinned.
func TestOwnedStringMatchResultV17Refusals(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	const want = "owned String rvalue requires an ownership target"
	for _, test := range []struct {
		name, source string
		onDefault    bool
	}{
		{"struct_result", ownedStringMatchPreludeV17 + `struct Rec:
    name: String
func pick(c: Choice) -> Rec uses alloc, mem:
    let s: String = match c:
    case Choice.left:
        "a".copy()
    case Choice.right:
        "bb".copy()
    return Rec(name: s)
func main() -> Int uses alloc, mem:
    let r: Rec = pick(Choice.right)
    return r.name.len - 2
`, true},
		{"optional_result", ownedStringMatchPreludeV17 +
			`func pick(c: Choice) -> String? uses alloc, mem:
    let s: String = match c:
    case Choice.left:
        "a".copy()
    case Choice.right:
        "bb".copy()
    return s
func main() -> Int uses alloc, mem:
    let s: String? = pick(Choice.right)
    return 0
`, true},
		{"throwing_result", ownedStringMatchPreludeV17 + `enum Fault:
    case failed
func pick0(c: Choice, fail: Bool) -> String throws Fault uses alloc, mem:
    let s: String = match c:
    case Choice.left:
        "a".copy()
    case Choice.right:
        "bb".copy()
    if fail:
        throw Fault.failed
    return s
func pick(c: Choice) -> String uses alloc, mem:
    let s: String = catch pick0(c, false):
    case Fault.failed:
        "x".copy()
    return s
func main() -> Int uses alloc, mem:
    let s: String = pick(Choice.right)
    return s.len - 2
`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(input, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(dir, "program")
			_, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("explicit v2 build = %v, want %q", err, want)
			}
			if !test.onDefault {
				return
			}
			stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
				compiler.BuildOptions{Jobs: 1, EmitMemoryReport: true})
			if err != nil {
				t.Fatalf("default build: %v", err)
			}
			if stats.MemoryRuntimeSelection == nil ||
				stats.MemoryRuntimeSelection.SelectedRoute != "previous-default" {
				t.Fatalf("default route = %+v, want previous-default",
					stats.MemoryRuntimeSelection)
			}
			if output, err := testkit.NativeCombinedOutput(binary); err != nil ||
				len(output) != 0 {
				t.Fatalf("default run: error=%v output=%q", err, output)
			}
		})
	}
}
