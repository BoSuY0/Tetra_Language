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

const closureErasedStepV8 = `func use(cb: borrow fn() -> Int) -> Int:
    return cb() + cb()
func step() -> Int uses alloc, mem:
    var first: []u8 = core.make_u8(1048576)
    first[0] = 7
    var second: []u8 = core.make_u8(1048576)
    second[0] = 3
    let add: Int = 1
    let f: fn() -> Int = fn() -> Int:
        return first[0]
    let g: fn() -> Int = fn() -> Int:
        return second[0] + add
    let result: Int = use(f) + use(g)
    drop(f)
    drop(g)
    return result - 22
`

const closureErasedLoopTailV8 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < %d:
        bad = bad + step()
        i = i + 1
    return bad
`

func closureErasedNativeCasesV8() []struct{ name, source, library string } {
	return []struct{ name, source, library string }{
		{"borrow", closureErasedStepV8 + closureErasedLoopTailV8, ""},
		{"consume", strings.Replace(strings.Replace(closureErasedStepV8,
			"cb: borrow", "cb: consume", 1), "    drop(f)\n    drop(g)\n", "", 1) +
			closureErasedLoopTailV8, ""},
		{"scope", strings.Replace(closureErasedStepV8, "    drop(f)\n    drop(g)\n", "", 1) +
			closureErasedLoopTailV8, ""},
		{"named-function", `func plain() -> Int:
    return 4
` + strings.Replace(strings.Replace(closureErasedStepV8,
			"    var second: []u8 = core.make_u8(1048576)\n"+
				"    second[0] = 3\n    let add: Int = 1\n", "", 1),
			"    let g: fn() -> Int = fn() -> Int:\n        return second[0] + add",
			"    let g: fn() -> Int = plain", 1) +
			closureErasedLoopTailV8, ""},
		{"environment-result", `func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data.prefix(1048576)
    let view: []u8 = f()
    let second: []u8 = f()
    let result: Int = view[0] + second[0]
    drop(f)
    return result - 14
` + closureErasedLoopTailV8, ""},
		{"argument-result", `func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let f: fn(borrow []u8) -> borrow []u8 = fn(xs: borrow []u8) -> borrow []u8:
        return xs.prefix(1048576)
    let view: []u8 = f(data)
    let second: []u8 = f(data)
    let result: Int = view[0] + second[0]
    drop(f)
    drop(data)
    return result - 14
` + closureErasedLoopTailV8, ""},
		{"string", `func use(cb: borrow fn() -> Int uses mem) -> Int uses mem:
    return cb() + cb()
func step() -> Int uses alloc, mem:
    let text: str = "hello".copy()
    let f: fn() -> Int uses mem = fn() -> Int uses mem:
        return text.len
    let result: Int = use(f)
    drop(f)
    return result - 10
` + closureErasedLoopTailV8, ""},
		{"string-result", `func step() -> Int uses alloc, mem:
    let text: str = "hello".copy()
    let f: fn() -> borrow str uses mem = fn() -> borrow str uses mem:
        return text
    let view: str = f()
    let second: str = f()
    let result: Int = view.len + second.len
    drop(f)
    return result - 10
` + closureErasedLoopTailV8, ""},
		{"cross-module-callback", `module app.main
import lib.callbacks as callbacks
` + strings.Replace(strings.TrimPrefix(closureErasedStepV8,
			"func use(cb: borrow fn() -> Int) -> Int:\n    return cb() + cb()\n"),
			"use(f) + use(g)", "callbacks.use(f) + callbacks.use(g)", 1) + closureErasedLoopTailV8,
			`module lib.callbacks
pub func use(cb: borrow fn() -> Int) -> Int:
    return cb() + cb()
`},
		{"cross-module-consume", `module app.main
import lib.callbacks as callbacks
` + strings.Replace(strings.Replace(strings.TrimPrefix(closureErasedStepV8,
			"func use(cb: borrow fn() -> Int) -> Int:\n    return cb() + cb()\n"),
			"use(f) + use(g)", "callbacks.use(f) + callbacks.use(g)", 1),
			"    drop(f)\n    drop(g)\n", "", 1) + closureErasedLoopTailV8,
			`module lib.callbacks
pub func use(cb: consume fn() -> Int) -> Int:
    return cb() + cb()
`},
		{"cross-module-factory", `module app.main
import lib.callbacks as callbacks
func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let f: fn() -> Int = callbacks.make(data)
    let result: Int = f() + f()
    drop(f)
    return result - 14
` + closureErasedLoopTailV8, `module lib.callbacks
pub func make(data: consume []u8) -> fn() -> Int:
    return fn() -> Int:
        return data[0]
`},
		{"cross-module-borrow-result", `module app.main
import lib.callbacks as callbacks
func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let f: fn() -> borrow []u8 = callbacks.make(data)
    let view: []u8 = f()
    let second: []u8 = f()
    let result: Int = view[0] + second[0]
    drop(f)
    return result - 14
` + closureErasedLoopTailV8, `module lib.callbacks
pub func make(data: consume []u8) -> fn() -> borrow []u8:
    return fn() -> borrow []u8:
        return data.prefix(1048576)
`},
	}
}

func TestClosureErasedV8NativeFreshProcessLoops(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range closureErasedNativeCasesV8() {
		for _, count := range []int{1, 1000, 1500} {
			t.Run(fmt.Sprintf("%s/%d", tc.name, count), func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, "main.tetra")
				if tc.library != "" {
					path = filepath.Join(dir, "app", "main.tetra")
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.MkdirAll(filepath.Join(dir, "lib"), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dir, "lib", "callbacks.tetra"),
						[]byte(tc.library), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(path, []byte(fmt.Sprintf(tc.source, count)), 0o644); err != nil {
					t.Fatal(err)
				}
				binary := filepath.Join(dir, "program")
				if _, err := compiler.BuildFileWithStatsOpt(path, binary, "linux-x64",
					compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true, EmitPLIR: true}); err != nil {
					t.Fatal(err)
				}
				runIsolatedNativeRSSV1(t, t.Name(), binary, 1600000, 16*1024)
			})
		}
	}
}
