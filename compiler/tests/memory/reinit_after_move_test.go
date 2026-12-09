package memory_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

// reinitAfterMoveRowsV16 give a definitely consumed mutable String or []u8
// local a fresh owner: `let t = a; a = b` moves a out and then moves b in, so
// the store releases nothing. Each row lists its births per iteration. The
// plain overwrite rows keep the ordinary path: a was not consumed, so `a = b`
// releases a's old value, and births still equal releases.
var reinitAfterMoveRowsV16 = []nativeLaneRowV13{
	{"string_swap", 2, `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    var b: String = "cde".copy()
    let t: String = a
    a = b
    b = t
    return a.len - b.len - 1
` + collectionNestedLoopMainV13},
	{"bytes_swap", 2, `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
func fill2() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(2048)
    bytes[0] = 9
    return bytes
func step(i: Int) -> Int uses alloc, mem:
    var a: []u8 = fill()
    var b: []u8 = fill2()
    let t: []u8 = a
    a = b
    b = t
    return a.len - 2048 + b.len - 4096
` + collectionNestedLoopMainV13},
	{"loop_body_reinit", 4, `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    var total: Int = 0
    var j: Int = 0
    while j < 3:
        var b: String = "cde".copy()
        let t: String = a
        a = b
        total = total + t.len
        j = j + 1
    return total + a.len - 11
` + collectionNestedLoopMainV13},
	{"reinit_then_early_return", 2, `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    var b: String = "cde".copy()
    let t: String = a
    a = b
    if i % 2 == 0:
        return a.len - 3
    return t.len + a.len - 5
` + collectionNestedLoopMainV13},
	{"plain_string_overwrite", 2, `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    var b: String = "cde".copy()
    a = b
    return a.len - 3
` + collectionNestedLoopMainV13},
	{"plain_bytes_overwrite", 2, `func step(i: Int) -> Int uses alloc, mem:
    var a: []u8 = core.make_u8(4096)
    var b: []u8 = core.make_u8(2048)
    a = b
    return a.len - 2048
` + collectionNestedLoopMainV13},
}

func TestReinitAfterMoveV16Native(t *testing.T) {
	t.Parallel()
	requireNativeLaneRowsV13(t, reinitAfterMoveRowsV16)
}

// The String swap keeps the exit code and output of the legacy lane, which
// never tracked String moves.
func TestReinitAfterMoveV16LegacyEquality(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	source := strings.ReplaceAll(reinitAfterMoveRowsV16[0].source, "ITERATIONS", "1000")
	run := func(name string, policy compiler.MemoryRuntimePolicy, wantRoute string) (int, string) {
		t.Helper()
		dir := t.TempDir()
		input := filepath.Join(dir, "main.tetra")
		binary := filepath.Join(dir, "program")
		if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
			compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: policy, EmitMemoryReport: true})
		if err != nil {
			t.Fatalf("%s build: %v", name, err)
		}
		if stats.MemoryRuntimeSelection == nil ||
			stats.MemoryRuntimeSelection.SelectedRoute != wantRoute {
			t.Fatalf("%s selected another route: %+v", name, stats.MemoryRuntimeSelection)
		}
		var out bytes.Buffer
		cmd := exec.Command(binary)
		cmd.Stdout, cmd.Stderr = &out, &out
		err = cmd.Run()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatalf("%s run: %v", name, err)
		}
		return cmd.ProcessState.ExitCode(), out.String()
	}
	autoExit, autoOut := run("auto", compiler.MemoryRuntimeAuto, "v2")
	legacyExit, legacyOut := run("legacy", compiler.MemoryRuntimeLegacy, "legacy")
	if autoExit != legacyExit || autoOut != legacyOut || autoExit != 0 {
		t.Fatalf("auto = (%d, %q), legacy = (%d, %q), want equal and 0",
			autoExit, autoOut, legacyExit, legacyOut)
	}
}

// reinitAfterMoveRefusalRowsV16 are the neighbours the reinit does not admit.
// Each keeps the diagnostic it had before: a maybe-consumed join, a parameter
// target, a const (let) target, a borrowed parameter as the new owner, a use
// of the moved owner without a reinit and a use of the source after it moved
// into the target.
var reinitAfterMoveRefusalRowsV16 = []struct{ name, source, want string }{
	{"maybe_consumed_join", `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    var b: String = "cde".copy()
    var n: Int = 0
    if i > 3:
        let t: String = a
        n = t.len
    a = b
    return a.len + n
`, "may have been consumed after ownership join"},
	{"param_target", `func take(a: String, i: Int) -> Int uses alloc, mem:
    var b: String = "cde".copy()
    let t: String = a
    a = b
    return t.len
func step(i: Int) -> Int uses alloc, mem:
    return take("ab".copy(), i) - 2
`, "cannot assign to val 'a'"},
	{"const_target", `func step(i: Int) -> Int uses alloc, mem:
    let a: String = "ab".copy()
    var b: String = "cde".copy()
    let t: String = a
    a = b
    return t.len - 2
`, "cannot use consumed value 'a'"},
	{"aliased_source", `func take(b: String, i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    let t: String = a
    a = b
    return t.len + a.len - 5
func step(i: Int) -> Int uses alloc, mem:
    let s: String = "cde".copy()
    return take(s, i)
`, "cannot use consumed value 'a'"},
	{"bytes_use_without_reinit", `func step(i: Int) -> Int uses alloc, mem:
    var a: []u8 = core.make_u8(16)
    let t: []u8 = a
    return a.len + t.len - 32
`, "cannot use consumed value 'a'"},
	{"source_use_after_move", `func step(i: Int) -> Int uses alloc, mem:
    var a: String = "ab".copy()
    var b: String = "cde".copy()
    let t: String = a
    a = b
    return t.len + b.len - 5
`, "cannot use consumed value 'b'"},
}

func TestReinitAfterMoveV16Refusals(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("explicit memory runtime v2 builds require linux-x64")
	}
	for _, row := range reinitAfterMoveRefusalRowsV16 {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "main.tetra")
			source := row.source + `func main() -> Int uses alloc, mem:
    return step(1)
`
			if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, "program"),
				"linux-x64", compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("form was not refused with %q: %v", row.want, err)
			}
		})
	}
}
