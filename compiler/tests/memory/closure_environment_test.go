package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
)

const closureLoopSourceV7 = `func consume_cb(cb: consume fn() -> Int) -> Int:
    return cb() + cb()
func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let f: fn() -> Int = fn() -> Int:
        return data[0]
    return consume_cb(f) - 14
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < %d:
        bad = bad + step()
        i = i + 1
    return bad
`

func TestClosureEnvironmentV7NativeFreshProcessLoops(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range closureLoopCasesV7() {
		for _, count := range []int{1, 1000, 1500} {
			t.Run(fmt.Sprintf("%s/%d", tc.name, count), func(t *testing.T) {
				dir := t.TempDir()
				source := filepath.Join(dir, "main.tetra")
				if err := os.WriteFile(source, []byte(fmt.Sprintf(tc.source, count)), 0o644); err != nil {
					t.Fatal(err)
				}
				binary := filepath.Join(dir, "program")
				if _, err := compiler.BuildFileWithStatsOpt(source, binary, "linux-x64",
					compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true, EmitPLIR: true}); err != nil {
					t.Fatal(err)
				}
				runIsolatedNativeRSSV1(t, t.Name(), binary, 1600000, 16*1024)
			})
		}
	}
}

func closureLoopCasesV7() []struct{ name, source string } {
	const tail = "    return consume_cb(f) - 14"
	const binding = "    let f: fn() -> Int = fn() -> Int:\n        return data[0]"
	local := strings.TrimPrefix(closureLoopSourceV7,
		"func consume_cb(cb: consume fn() -> Int) -> Int:\n    return cb() + cb()\n")
	return []struct{ name, source string }{
		{"consume", closureLoopSourceV7},
		{"drop", strings.Replace(local, tail,
			"    let result: Int = f() + f()\n    drop(f)\n    return result - 14", 1)},
		{"scope", strings.Replace(local, tail, "    return f() + f() - 14", 1)},
		{"return", `func make_capture(data: consume []u8) -> fn() -> Int:
    return fn() -> Int:
        return data[0]
` + strings.Replace(strings.Replace(local, binding,
			"    let f: fn() -> Int = make_capture(data)", 1), tail,
			"    return f() + f() - 14", 1)},
		{"borrow", strings.Replace(strings.Replace(local, binding,
			"    let view: []u8 = data.prefix(1048576)\n"+
				"    let f: fn() -> Int = fn() -> Int:\n        return view[0]", 1), tail,
			"    let result: Int = f() + f()\n    drop(f)\n"+
				"    let original: Int = data[0]\n    drop(data)\n    return result + original - 21", 1)},
		{"mixed", strings.Replace(strings.Replace(local, binding,
			"    var second: []u8 = core.make_u8(1048576)\n    second[0] = 3\n"+
				"    let view: []u8 = second.prefix(1048576)\n"+
				"    let f: fn() -> Int = fn() -> Int:\n        return data[0] + view[0]", 1), tail,
			"    let result: Int = f() + f()\n    drop(f)\n"+
				"    let original: Int = second[0]\n    drop(second)\n    return result + original - 23", 1)},
		{"argument", strings.Replace(strings.Replace(local, binding,
			"    let f: fn(consume []u8) -> Int = fn(xs: consume []u8) -> Int:\n        return xs[0]", 1),
			tail, "    let result: Int = f(data)\n    drop(f)\n    return result - 7", 1)},
		{"result", strings.Replace(closureLoopSourceV7,
			"    var data: []u8 = core.make_u8(1048576)",
			"    let producer: fn() -> []u8 uses alloc, mem = fn() -> []u8 uses alloc, mem:\n"+
				"        return core.make_u8(1048576)\n    var data: []u8 = producer()", 1)},
		{"string", `func step() -> Int uses alloc, mem:
    let text: str = "hello".copy()
    let f: fn() -> Int uses mem = fn() -> Int uses mem:
        return text.len
    let result: Int = f() + f()
    drop(f)
    return result - 10
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < %d:
        bad = bad + step()
        i = i + 1
    return bad
`},
	}
}

func TestClosureEnvironmentV7NativeDefaultSelectsOwnedCapture(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(source, []byte(fmt.Sprintf(closureLoopSourceV7, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "default")
	stats, err := compiler.BuildFileWithStatsOpt(source, output, "linux-x64",
		compiler.BuildOptions{Jobs: 1})
	if err != nil {
		t.Fatalf("default build: %v", err)
	}
	if stats.MemoryRuntimeSelection == nil || stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("default selection = %+v, want v2", stats.MemoryRuntimeSelection)
	}
	runIsolatedNativeRSSV1(t, t.Name(), output, 1600000, 16*1024)
	_, err = compiler.BuildFileWithStatsOpt(source, filepath.Join(dir, "legacy"), "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err == nil || !strings.Contains(err.Error(), "captures unsupported local 'data'") {
		t.Fatalf("legacy result=%v, want the unchanged capture refusal", err)
	}
}
