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

const closureHolderStepV10 = `struct Holder:
    cb: fn() -> Int
func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let f: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder { cb: f }
    let result: Int = holder.cb() + holder.cb()
    drop(holder)
    return result - 14
`

const closureMixedFactoryV10 = `func plain() -> Int:
    return 11
func make(first: consume []u8, second: consume []u8, which: Int) -> fn() -> Int:
    if which == 0:
        return fn() -> Int:
            return first[0]
    if which == 1:
        let add: Int = 1
        return fn() -> Int:
            return second[0] + add
    return plain
func step() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 3:
        var first: []u8 = core.make_u8(1048576)
        first[0] = 7
        var second: []u8 = core.make_u8(1048576)
        second[0] = 8
        let f: fn() -> Int = make(first, second, i)
        let result: Int = f() + f()
        drop(f)
        bad = bad + result - 14 - i * 4
        i = i + 1
    return bad
`

func closureAggregateNativeCasesV10() []struct{ name, source, library string } {
	return []struct{ name, source, library string }{
		{"field-drop", closureHolderStepV10 + closureErasedLoopTailV8, ""},
		{"field-scope", strings.Replace(closureHolderStepV10, "    drop(holder)\n", "", 1) +
			closureErasedLoopTailV8, ""},
		{"field-replace", `struct Holder:
    cb: fn() -> Int
func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let f: fn() -> Int = fn() -> Int:
        return data[0]
    var holder: Holder = Holder { cb: f }
    let before: Int = holder.cb() + holder.cb()
    var more: []u8 = core.make_u8(1048576)
    more[0] = 8
    let add: Int = 1
    let g: fn() -> Int = fn() -> Int:
        return more[0] + add
    holder = Holder { cb: g }
    let result: Int = holder.cb() + holder.cb()
    drop(holder)
    return before + result - 32
` + closureErasedLoopTailV8, ""},
		{"returned-struct", `struct Holder:
    cb: fn() -> Int
func make(data: consume []u8) -> Holder:
    let f: fn() -> Int = fn() -> Int:
        return data[0]
    return Holder { cb: f }
func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let holder: Holder = make(data)
    let result: Int = holder.cb() + holder.cb()
    drop(holder)
    return result - 14
` + closureErasedLoopTailV8, ""},
		{"field-borrow-result", `struct Holder:
    cb: fn() -> borrow []u8
func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let f: fn() -> borrow []u8 = fn() -> borrow []u8:
        return data
    let holder: Holder = Holder { cb: f }
    let view: []u8 = holder.cb()
    let second: []u8 = holder.cb()
    let result: Int = view[0] + second[0]
    drop(holder)
    return result - 14
` + closureErasedLoopTailV8, ""},
		{"mixed-factory", closureMixedFactoryV10 + closureErasedLoopTailV8, ""},
		{"factory-field", `struct Holder:
    cb: fn() -> Int
func make(data: consume []u8, which: Int) -> fn() -> Int:
    if which == 0:
        return fn() -> Int:
            return data[0]
    let add: Int = 1
    return fn() -> Int:
        return data[0] + add
func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let holder: Holder = Holder { cb: make(data, 1) }
    let result: Int = holder.cb() + holder.cb()
    drop(holder)
    return result - 16
` + closureErasedLoopTailV8, ""},
		{"string-field", `struct Holder:
    cb: fn() -> Int uses mem
func step() -> Int uses alloc, mem:
    let text: str = "hello".copy()
    let f: fn() -> Int uses mem = fn() -> Int uses mem:
        return text.len
    let holder: Holder = Holder { cb: f }
    let result: Int = holder.cb() + holder.cb()
    drop(holder)
    return result - 10
` + closureErasedLoopTailV8, ""},
		{"mixed-factory-consume", strings.Replace(closureMixedFactoryV10,
			"        let result: Int = f() + f()\n        drop(f)",
			"        let result: Int = use(f)", 1) + `func use(cb: consume fn() -> Int) -> Int:
    return cb() + cb()
` + closureErasedLoopTailV8, ""},
		{"mixed-two-consumers", strings.Split(closureMixedFactoryV10, "func step()")[0] +
			`func use(first: consume fn() -> Int, second: consume fn() -> Int) -> Int:
    return first() + first() + second() + second()
func step() -> Int uses alloc, mem:
    var first: []u8 = core.make_u8(1048576)
    first[0] = 7
    var second: []u8 = core.make_u8(1048576)
    second[0] = 8
    let f: fn() -> Int = make(first, second, 0)
    var more: []u8 = core.make_u8(1048576)
    more[0] = 7
    var last: []u8 = core.make_u8(1048576)
    last[0] = 8
    let g: fn() -> Int = make(more, last, 1)
    return use(f, g) - 32
` + closureErasedLoopTailV8, ""},
		{"cross-module-returned-struct", `module app.main
import lib.callbacks as callbacks
func step() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(1048576)
    data[0] = 7
    let holder: callbacks.Holder = callbacks.make(data)
    let result: Int = callbacks.use(holder) + holder.cb()
    drop(holder)
    return result - 21
` + closureErasedLoopTailV8, `module lib.callbacks
pub struct Holder:
    cb: fn() -> Int
pub func make(data: consume []u8) -> Holder:
    let f: fn() -> Int = fn() -> Int:
        return data[0]
    return Holder { cb: f }
pub func use(holder: borrow Holder) -> Int:
    return holder.cb() + holder.cb()
`},
		{"cross-module-borrow-factory", `module app.main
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

func TestClosureAggregateV10NativeFreshProcessLoops(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range closureAggregateNativeCasesV10() {
		for _, count := range []int{1, 1000, 1500} {
			t.Run(fmt.Sprintf("%s/%d", tc.name, count), func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				if root := os.Getenv("CLOSURE_V10_NATIVE_DIR"); root != "" {
					dir = filepath.Join(root, fmt.Sprintf("%s-%d", tc.name, count))
					if err := os.MkdirAll(dir, 0o700); err != nil {
						t.Fatal(err)
					}
				}
				path := filepath.Join(dir, "main.tetra")
				if tc.library != "" {
					path = filepath.Join(dir, "app", "main.tetra")
					if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
						t.Fatal(err)
					}
					library := filepath.Join(dir, "lib", "callbacks.tetra")
					if err := os.MkdirAll(filepath.Dir(library), 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(library, []byte(tc.library), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(path, []byte(fmt.Sprintf(tc.source, count)), 0o600); err != nil {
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
