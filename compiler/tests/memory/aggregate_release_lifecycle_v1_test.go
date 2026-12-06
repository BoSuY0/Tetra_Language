package memory_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestAggregateReleaseLifecycleV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name, source, want string
	}{
		{"fresh_inout_both_arms", `
struct Box:
    bytes: []u8
func replace(box: inout Box, flag: Bool) -> Int
uses alloc, mem:
    if flag:
        box.bytes = core.make_u8(8)
    else:
        box.bytes = core.make_u8(12)
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let status: Int = replace(box, flag)
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 12
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`, ""},
		{"consumed_inout_else_join", `
struct Box:
    bytes: []u8
func install(box: inout Box, replacement: consume []u8, flag: Bool) -> Int:
    if flag:
        let unchanged: Int = box.bytes.len
    else:
        box.bytes = replacement
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let replacement: []u8 = core.make_u8(8)
    let status: Int = install(box, replacement, flag)
    if flag:
        return box.bytes.len - 4
    return box.bytes.len - 8
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`, ""},
		{"consumed_inout_conditional_join", `
struct Box:
    bytes: []u8
func install(box: inout Box, replacement: consume []u8, flag: Bool) -> Int:
    if flag:
        box.bytes = replacement
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let replacement: []u8 = core.make_u8(8)
    let status: Int = install(box, replacement, flag)
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`, ""},
		{"consumed_inout_conditional_authority", `
struct Box:
    bytes: []u8
func install(box: inout Box, replacement: consume []u8, flag: Bool) -> Int:
    if flag:
        box.bytes = replacement
        return 0
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let replacement: []u8 = core.make_u8(8)
    let status: Int = install(box, replacement, flag)
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`, ""},
		{"fresh_inout_local_authority", `
struct Box:
    bytes: []u8
func replace(box: inout Box, flag: Bool) -> Int
uses alloc, mem:
    if flag:
        let replacement: []u8 = core.make_u8(8)
        box.bytes = replacement
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let status: Int = replace(box, flag)
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`, ""},
		{"fresh_inout_multiple_leaves", `
struct Pair:
    bytes: []u8
    words: []i32
func replace(pair: inout Pair, flag: Bool) -> Int
uses alloc, mem:
    pair.words = core.make_i32(16)
    if flag:
        pair.bytes = core.make_u8(8)
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var pair: Pair = Pair(bytes: core.make_u8(4), words: core.make_i32(4))
    let status: Int = replace(pair, flag)
    if flag:
        return pair.bytes.len + pair.words.len - 24
    return pair.bytes.len + pair.words.len - 20
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`, ""},
		{"inout_forwarded_writeback_memory_cap", `
struct Box:
    bytes: []u8
func replace(box: inout Box, flag: Bool) -> Int
uses alloc, mem:
    if flag:
        box.bytes = core.make_u8(67108864)
    return 0
func outer(box: inout Box, flag: Bool) -> Int
uses alloc, mem:
    return replace(box, flag)
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let status: Int = outer(box, flag)
    if flag:
        return box.bytes.len - 67108864
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 64:
        bad = bad + run(i % 2 == 0)
        i = i + 1
    return bad
`, ""},
		{"inout_match_arm_consume_memory_cap", `
struct Box:
    bytes: []u8
func install(box: inout Box, replacement: consume []u8, mode: Int) -> Int:
    match mode:
        case 0:
            box.bytes = replacement
        case 1:
            let n: Int = replacement.len
        case 2 if replacement.len > 0:
            return 2
    return 0
func run(mode: Int) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let replacement: []u8 = core.make_u8(67108864)
    let status: Int = install(box, replacement, mode)
    if mode == 0:
        return box.bytes.len - 67108864
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 64:
        bad = bad + run(i % 4)
        i = i + 1
    return bad
`, ""},
		{"inout_conditional_writeback_memory_cap", `
struct Box:
    bytes: []u8
func replace(box: inout Box, flag: Bool) -> Int
uses alloc, mem:
    if flag:
        box.bytes = core.make_u8(67108864)
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let status: Int = replace(box, flag)
    if flag:
        return box.bytes.len - 67108864
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 64:
        bad = bad + run(i % 2 == 0)
        i = i + 1
    return bad
`, ""},
		{"inout_throwing_writeback", `
struct Box:
    bytes: []u8
func replace(box: inout Box, flag: Bool) -> Int throws Int
uses alloc, mem:
    if flag:
        box.bytes = core.make_u8(8)
    return 0
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    return box.bytes.len - 4
`, "owned slice inout assignment to 'box.bytes' is unsupported until inout token sidecars"},
		{"shadowed_owner_name", `
func main() -> Int
uses alloc, mem:
    let s: []u8 = core.make_u8(4)
    var total: Int = 0
    if s.len == 4:
        let s: []u8 = core.make_u8(8)
        total = s.len
    return total + s.len - 12
`, "duplicate local 's'"},
		{"loop_rebirth_memory_cap", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    var i: Int = 0
    while i < 64:
        let box: Box = Box(bytes: core.make_u8(33554432))
        let s: []u8 = core.make_u8(33554432)
        total = total + box.bytes.len + s.len - 67108864
        if i % 2 == 0:
            i = i + 1
            continue
        i = i + 1
    return total
`, ""},
		{"loop_rebirth_overwrite_memory_cap", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    var i: Int = 0
    while i < 64:
        var box: Box = Box(bytes: core.make_u8(33554432))
        box.bytes = core.make_u8(33554432)
        total = total + box.bytes.len - 33554432
        if i % 2 == 0:
            drop(box)
        else:
            drop(box.bytes)
        i = i + 1
    return total
`, ""},
		{"large_evicted_overwrite_memory_cap", `
func touch(bytes: inout []u8) -> Int:
    var offset: Int = 0
    while offset < bytes.len:
        bytes[offset] = 1
        offset = offset + 4096
    return 0
func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(50331648)
    let first: Int = touch(bytes)
    var i: Int = 0
    while i < 64:
        bytes = core.make_u8(50331648)
        let status: Int = touch(bytes)
        i = i + 1
    return bytes[50327552] - 1
`, ""},
		{"loop_rebirth_conditional_drop", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    var i: Int = 0
    while i < 64:
        let box: Box = Box(bytes: core.make_u8(67108864))
        total = total + box.bytes.len - 67108864
        if i % 2 == 0:
            drop(box)
        i = i + 1
    return total
`, "owned allocation 'box.bytes' is not released on every path"},
		{"inout_loop_overwrite_memory_cap", `
struct Box:
    bytes: []u8
func grow(box: inout Box, n: Int) -> Int
uses alloc, mem:
    var i: Int = 0
    while i < n:
        box.bytes = core.make_u8(33554432 + i)
        i = i + 1
    return 0
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let status: Int = grow(box, 64)
    return box.bytes.len - 33554495
`, ""},
		{"whole_drop_e02", `enum Packet:
    case bytes([]u8)
    case empty

func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    drop(p)
    return 0
`, ""},
		{"whole_drop_e06", `enum Packet:
    case bytes([]u8)
    case empty

func main() -> Int uses alloc, mem:
    let p: Packet = Packet.empty
    drop(p)
    return 0
`, ""},
		{"whole_drop_e07", `enum Pair:
    case bytes([]u8, []u8)

func main() -> Int uses alloc, mem:
    let p: Pair = Pair.bytes(make_u8(1), make_u8(2))
    drop(p)
    return 0
`, ""},
		{"whole_drop_e08", `enum Packet:
    case bytes([]u8)
    case empty
func size(p: borrow Packet) -> Int:
    match p:
    case Packet.bytes(x):
        return x.len
    case Packet.empty:
        return 0

func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    let n: Int = size(p)
    drop(p)
    return n - 2
`, ""},
		{"whole_drop_o01", `func main() -> Int uses alloc, mem:
    let x: []u8? = make_u8(2)
    drop(x)
    return 0
`, ""},
		{"whole_drop_o05", `struct Box<T>:
    value: T

func main() -> Int uses alloc, mem:
    let x: Box<[]u8>? = none
    drop(x)
    return 0
`, ""},
		{"whole_drop_o07", `func main() -> Int uses alloc, mem:
    var x: []u8? = none
    x = make_u8(2)
    drop(x)
    return 0
`, ""},
		{"whole_drop_s09", `func main() -> Int uses alloc, mem:
    let s: String = "abc".copy()
    drop(s)
    return 0
`, ""},
		// A String copied with .copy() owns its bytes on the v2 lane.
		// TestOwnedStringCopyReleasesNativelyV1 proves the release itself.
		{"string_birth_scope_end", `func main() -> Int uses alloc, mem:
    let s: String = "abc".copy()
    let t: String = s.copy()
    return s.len + t.len - 6
`, ""},
		{"string_birth_borrow_view", `func view(s: borrow String) -> borrow String:
    return s.borrow()
func size(s: borrow String) -> Int:
    return s.len
func main() -> Int uses alloc, mem:
    let s: String = "abc".copy()
    let t: String = view(s)
    return size(s) + t.len - 6
`, ""},
		{"string_birth_consume_and_return", `func sink(s: consume String) -> Int uses alloc, mem:
    return s.len - 3
func make_text() -> String uses alloc, mem:
    return "abc".copy()
func main() -> Int uses alloc, mem:
    let s: String = make_text()
    return sink(s)
`, ""},
		{"string_birth_loop_rebirth", `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < 64:
        var s: String = "abcd".copy()
        s = "xy".copy()
        acc = acc + s.len - 2
        i = i + 1
    return acc
`, ""},
		{"string_field_rvalue", `struct P:
    name: String
func main() -> Int uses alloc, mem:
    let p: P = P(name: "abc".copy())
    return p.name.len - 3
`, ""},
		{"string_field_local_escape", `struct P:
    name: String
func make() -> P uses alloc, mem:
    let s: String = "abc".copy()
    return P(name: s)
func main() -> Int uses alloc, mem:
    let p: P = make()
    return p.name.len - 3
`, ""},
		{"string_field_assign", `struct P:
    name: String
func main() -> Int uses alloc, mem:
    var p: P = P(name: "x")
    p.name = "abc".copy()
    return p.name.len - 3
`, ""},
		{"string_optional", `func main() -> Int uses alloc, mem:
    let s: String? = "abc".copy()
    return 0
`, ""},
		{"string_optional_return", `func f() -> String? uses alloc, mem:
    return "abc".copy()
func main() -> Int uses alloc, mem:
    let s: String? = f()
    return 0
`, ""},
		{"string_enum_payload", `enum E:
    case text(String)
func main() -> Int uses alloc, mem:
    let e: E = E.text("abc".copy())
    return 0
`, ""},
		{"string_match_arm_birth", `enum Choice:
    case left
    case right
func pick(c: Choice) -> String uses alloc, mem:
    let s: String = match c:
    case Choice.left:
        "a".copy()
    case Choice.right:
        "bb".copy()
    return s
func main() -> Int uses alloc, mem:
    let s: String = pick(Choice.right)
    return s.len - 2
`, ""},
		{"string_literal_overwrite", `func main() -> Int uses alloc, mem:
    var s: String = "abc".copy()
    s = "lit"
    return s.len - 3
`, "owned String 's' can only be overwritten with another owned String"},
		{"string_double_drop", `func main() -> Int uses alloc, mem:
    let s: String = "abc".copy()
    drop(s)
    drop(s)
    return 0
`, "owned allocation 's' is released twice"},
		{"fresh_inout_join_and_loop", `
struct Box:
    bytes: []u8
func replace(box: inout Box, flag: Bool) -> Int
uses alloc, mem:
    if flag:
        box.bytes = core.make_u8(8)
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    var i: Int = 0
    while i < 4:
        let status: Int = replace(box, flag)
        i = i + 1
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`, ""},
		{"generic_return_implicit_cleanup", `
struct Box<T>:
    value: T
func wrap<T>(value: consume T) -> Box<T>:
    return Box<T>(value: value)
func main() -> Int
uses alloc, mem:
    let seed: []u8 = core.make_u8(2)
    let box: Box<[]u8> = wrap(seed)
    return box.value.len - 2
`, ""},
		// Cases restored from deleted per-proof tests (R6). Each once pinned a
		// quarantine or a verdict; the canonical lane must build and run them,
		// or refuse them with the pinned diagnostic.
		{"local_birth_pass_through", `
struct Cat:
    words: []i32
    bytes: []u8
    count: Int
func build(words: []i32, tag: Int) -> Cat
uses alloc, mem:
    var bytes: []u8 = core.make_u8(8)
    if tag < 1:
        return Cat(words: words, bytes: bytes, count: 0)
    return Cat(words: words, bytes: bytes, count: tag)
func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let cat: Cat = build(words, 41)
    return cat.count - 41
`, ""},
		{"escape_local_literal", `
struct Box:
    bytes: []u8
func make_box(size: Int) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box
func main() -> Int
uses alloc, mem:
    var box: Box = make_box(2)
    return box.bytes[0] - 42
`, ""},
		{"optional_carrier_second_struct", `
struct Box:
    value: []u8
func wrap(value: []u8) -> Box:
    return Box(value: value)
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        let again: Box = Box(value: returned.value)
        return again.value[0] - 7
    return 99
`, ""},
		{"param_transfer_unnamed_pack", `
struct Box:
    words: []i32
    count: Int
func pack(count: Int) -> Box
uses alloc, mem:
    return Box(words: core.make_i32(4), count: count)
func main() -> Int
uses alloc, mem:
    let box: Box = pack(1)
    return box.words[0]
`, ""},
		{"param_transfer_loop_pack", `
struct Box:
    words: []i32
    count: Int
func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    let box: Box = Box(words: words, count: 0)
    for word in words:
        count = count + 1
    return box
func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words)
    return box.count
`, ""},
		{"param_transfer_loop_return", `
struct Box:
    words: []i32
    count: Int
func pack(words: []i32) -> Box
uses mem:
    for word in words:
        return Box(words: words, count: 1)
    return Box(words: words, count: 0)
func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words)
    return box.count - 1
`, ""},
		{"param_transfer_consume_widen", `
struct Box:
    words: []i32
    count: Int
func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)
func widen(box: consume Box) -> Int:
    return box.count
func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return widen(box) - 1
`, ""},
		{"param_transfer_local_element_write", `
struct Box:
    words: []i32
    count: Int
func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var box: Box = Box(words: words, count: 1)
    box.words[0] = 7
    return box.words[0] - 7
`, ""},
		{"alias_control_flow", `
struct Window:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = window.bytes.len
    if total == 4:
        total = total + 3
    return total - 7
`, ""},
		{"non_owning_frame_adopt", `
struct Store:
    words: []i32
    count: Int
func pack(words: []i32) -> Store:
    return Store(words: words, count: 0)
func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1
func adopt(store: inout Store, other: Store) -> Int:
    let existing: Int = find(store, 0)
    store.words = other.words
    return existing
func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var spare: []i32 = core.make_i32(4)
    var store: Store = pack(words)
    var other: Store = pack(spare)
    return adopt(store, other) + 1
`, ""},
		{"call_built_nested_whole_drop", `
struct Box:
    data: []u8
struct Nest:
    inner: Box
func main() -> Int
uses alloc, mem:
    let n: Nest = Nest(inner: Box(data: core.make_u8(16)))
    drop(n)
    return 0
`, ""},
		{"call_built_field_reassigned", `
struct Box:
    data: []u8
func main() -> Int
uses alloc, mem:
    var b: Box = Box(data: core.make_u8(16))
    b.data = core.make_u8(32)
    drop(b.data)
    return 0
`, ""},
		{"call_built_two_fields_same_literal", `
struct Pair:
    first: []u8
    second: []u8
func main() -> Int
uses alloc, mem:
    let p: Pair = Pair(first: core.make_u8(8), second: core.make_u8(9))
    drop(p.first)
    drop(p.second)
    return 0
`, ""},
		{"call_built_opaque_call_field", `
struct Box:
    data: []u8
func mk() -> []u8
uses alloc, mem:
    return core.make_u8(16)
func main() -> Int
uses alloc, mem:
    let b: Box = Box(data: mk())
    drop(b.data)
    return 0
`, ""},
		{"call_built_dropped_twice", `
struct Box:
    data: []u8
func main() -> Int
uses alloc, mem:
    let b: Box = Box(data: core.make_u8(16))
    drop(b.data)
    drop(b.data)
    return 0
`, "owned allocation 'b.data' is released twice"},
		{"call_built_field_then_whole", `
struct Box:
    data: []u8
func main() -> Int
uses alloc, mem:
    let b: Box = Box(data: core.make_u8(16))
    drop(b.data)
    drop(b)
    return 0
`, "owned allocation 'b.data' is used after release"},
		{"call_built_borrowed_param_dropped", `
func sink(d: []u8) -> Int
uses mem:
    drop(d)
    return 0
func main() -> Int
uses alloc, mem:
    let d: []u8 = core.make_u8(16)
    return sink(d)
`, "drop requires owned allocation authority, got '[]u8'"},
		{"escape_refused_producer_wide_reserve_memory_cap", `
struct Box:
    bytes: []u8
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < 4000000:
        let b: Box = make_box()
        acc = acc + b.bytes[0] - 42
        i = i + 1
    return acc
`, ""},
		{"call_result_unproven_consuming_call_wide_reserve_memory_cap", `
struct Box:
    words: []i32
    count: Int
func produce() -> Box
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    words[0] = 7
    return Box(words: words, count: 1)
func widen(box: consume Box) -> Int:
    if box.count > 0:
        return box.count
    return 0
func step() -> Int
uses alloc, mem:
    let box: Box = produce()
    return widen(box)
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < 4000000:
        acc = acc + step() - 1
        i = i + 1
    return acc
`, ""},
		{"generic_return_implicit_cleanup_memory_cap", `
struct Box<T>:
    value: T
func wrap<T>(value: consume T) -> Box<T>:
    return Box<T>(value: value)
func round(n: Int) -> Int
uses alloc, mem:
    let seed: []u8 = core.make_u8(n)
    let box: Box<[]u8> = wrap(seed)
    return box.value.len - n
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 32:
        bad = bad + round(67108864)
        i = i + 1
    return bad
`, ""},
		{"generic_return_whole_drop_memory_cap", `
struct Box<T>:
    value: T
func wrap<T>(value: consume T) -> Box<T>:
    return Box<T>(value: value)
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 32:
        let seed: []u8 = core.make_u8(67108864)
        let box: Box<[]u8> = wrap(seed)
        bad = bad + box.value.len - 67108864
        drop(box)
        i = i + 1
    return bad
`, ""},
		{"module_generic_return_implicit_cleanup_memory_cap", `
module main
import lib.x as x

func round(n: Int) -> Int
uses alloc, mem:
    let seed: []u8 = core.make_u8(n)
    let box: x.Box<[]u8> = x.wrap(seed)
    return box.value.len - n
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 32:
        bad = bad + round(67108864)
        i = i + 1
    return bad
-- lib/x.tetra --
module lib.x
struct Box<T>:
    value: T
func wrap<T>(x: consume T) -> Box<T>:
    return Box<T>(value: x)
`, ""},
		{"fresh_inout_conditional_writeback", `
struct Box:
    bytes: []u8
func replace(box: inout Box, flag: Bool) -> Int
uses alloc, mem:
    if flag:
        box.bytes = core.make_u8(8)
        return 0
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let status: Int = replace(box, flag)
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`, ""},
		{"fresh_inout_conditional_call", `
struct Box:
    bytes: []u8
func replace(box: inout Box) -> Int
uses alloc, mem:
    box.bytes = core.make_u8(8)
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    if flag:
        let status: Int = replace(box)
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`, ""},
		{"producer_leaf_through_nested_inout_alias", `
struct Frame:
    pixels: []u8
struct Context:
    frame: Frame
func begin() -> Frame
uses alloc, mem:
    return Frame(pixels: core.make_u8(16))
func draw(ctx: inout Context) -> Int:
    ctx.frame.pixels[0] = 7
    return 0
func present(frame: consume Frame) -> Int:
    return frame.pixels[0] - 7
func main() -> Int
uses alloc, mem:
    var frame: Frame = begin()
    var ctx: Context = Context(frame: frame)
    let status: Int = draw(ctx)
    return present(ctx.frame) + status
`, ""},
		{"inout_rebound_field_at_branch_join", `
struct Box:
    bytes: []u8
func install(box: inout Box, bytes: []u8) -> Int:
    box.bytes = bytes
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let replacement: []u8 = core.make_u8(8)
    if flag:
        let status: Int = install(box, replacement)
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`, "release lifecycle unsupported: aggregate transfer"},
		{"inout_rebound_field_read_in_branch", `
struct Box:
    bytes: []u8
func install(box: inout Box, bytes: []u8) -> Int:
    box.bytes = bytes
    return 0
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let replacement: []u8 = core.make_u8(8)
    let status: Int = install(box, replacement)
    if box.bytes.len == 8:
        return status
    return 1
`, ""},
		{"outer_owner_replaced_by_alias_at_block_exit", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let replacement: []u8 = core.make_u8(8)
    var box: Box = Box(bytes: core.make_u8(4))
    if replacement.len == 8:
        box.bytes = replacement
        return 0
    return 1
`, ""},
		{"fresh_external_leaf_writeback", `
struct Box:
    bytes: []u8
func install(box: inout Box) -> Int
uses alloc, mem:
    box.bytes = core.make_u8(8)
    return 0
func main() -> Int:
    return 0
`, ""},
		{"fresh_nested_external_writeback", `
struct Box:
    bytes: []u8
struct State:
    box: Box
func install(state: inout State) -> Int
uses alloc, mem:
    state.box = Box(bytes: core.make_u8(8))
    return 0
func main() -> Int
uses alloc, mem:
    var state: State = State(box: Box(bytes: core.make_u8(4)))
    let status: Int = install(state)
    return status + state.box.bytes.len - 8
`, ""},
		{"field_birth_after_borrowed_aggregate", `
struct Box:
    bytes: []u8
func run(input: Box) -> Int
uses alloc, mem:
    var box: Box = input
    box.bytes = core.make_u8(8)
    if box.bytes.len == 8:
        return 0
    return 1
func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(4)
    let box: Box = Box(bytes: bytes)
    let result: Int = run(box)
    drop(bytes)
    return result
`, ""},
		{"nested_constructor_preserves_source_alias", `
struct Pair:
    bytes: []u8
struct Nest:
    inner: Pair
func main() -> Int
uses alloc, mem:
    var pair: Pair = Pair(bytes: core.make_u8(8))
    let nest: Nest = Nest(inner: pair)
    pair.bytes[0] = 42
    let result: Int = nest.inner.bytes[0] - 42
    drop(nest)
    return result
`, ""},
		{"guarded_struct_enum_payload", `
struct Box:
    bytes: []u8
enum Packet:
    case data(Box)
    case empty
func main() -> Int
uses alloc, mem:
    let box: Box = Box(bytes: core.make_u8(8))
    let packet: Packet = Packet.data(box)
    match packet:
        case Packet.data(held):
            return held.bytes.len - 8
        case Packet.empty:
            return 1
`, ""},
		{"returned_literal_birth", `
struct Box:
    words: []i32
    count: Int

func pack(count: Int) -> Box
uses alloc, mem:
    return Box(words: core.make_i32(4), count: count)

func main() -> Int
uses alloc, mem:
    let box: Box = pack(1)
    return box.words[0]
`, ""},
		{"producer_loop_reads_alias", `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    let box: Box = Box(words: words, count: 0)
    for word in words:
        count = count + 1
    return box

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words)
    return box.count
`, ""},
		{"producer_loop_return", `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32) -> Box
uses mem:
    for word in words:
        return Box(words: words, count: 1)
    return Box(words: words, count: 0)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words)
    return box.count - 1
`, ""},
		{"consume_packed_alias", `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func widen(box: consume Box) -> Int:
    return box.count

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return widen(box) - 1
`, ""},
		{"aggregate_element_store", `
struct Box:
    words: []i32
    count: Int

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var box: Box = Box(words: words, count: 1)
    box.words[0] = 7
    return box.words[0] - 7
`, ""},
		{"branch_adopted_leaf", `
func makeBuf() -> []u8
uses alloc, mem:
    return core.make_u8(64)

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = makeBuf()
            a[0] = 7
            drop(a)
        index = index + 1
    return 0
`, ""},
		{"loop_adopted_leaf", `
func makeBuf() -> []u8
uses alloc, mem:
    return core.make_u8(64)

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        var a: []u8 = makeBuf()
        a[0] = 7
        drop(a)
        index = index + 1
    return 0
`, ""},
		{"adopted_leaf_diamond", `
func makeBuf() -> []u8
uses alloc, mem:
    return core.make_u8(64)

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = makeBuf()
    if flag:
        drop(a)
    else:
        drop(a)
    return 0
`, ""},
		{"a_struct_built_in_this_frame_beside_a_branch", `
struct Box:
    value: []u8

func build(flag: Bool) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let box: Box = Box(value: raw)
    if flag:
        return box
    return box

func main() -> Int
uses alloc, mem:
    let box: Box = build(true)
    return box.value[0] - 7
`, ""},
		{"a_received_struct_returned_from_one_arm", `
struct Box:
    value: []u8

func wrap(value: []u8) -> Box:
    return Box(value: value)

func build(flag: Bool) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let box: Box = wrap(raw)
    if flag:
        return box
    return box

func main() -> Int
uses alloc, mem:
    let box: Box = build(true)
    return box.value[0] - 7
`, ""},
		{"owner_captured_by_aggregate_inside_loop", `
struct Box:
    data: []u8

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        var a: []u8 = core.make_u8(16)
        a[0] = 7
        var box: Box = Box{data: a}
        drop(a)
        index = index + 1
    return index - 4
`, ""},
		{"branching_local_birth", `
struct Cat:
    words: []i32
    bytes: []u8
    count: Int

func build(words: []i32, tag: Int) -> Cat
uses alloc, mem:
    var bytes: []u8 = core.make_u8(8)
    if tag < 1:
        return Cat(words: words, bytes: bytes, count: 0)
    return Cat(words: words, bytes: bytes, count: tag)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let cat: Cat = build(words, 41)
    return cat.count - 41
`, ""},
		{"returned_alias_local", `
struct Box:
    bytes: []u8

func make_box(size: Int) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box

func main() -> Int
uses alloc, mem:
    var box: Box = make_box(2)
    return box.bytes[0] - 42
`, ""},
		{"field_length_before_branch", `
struct Window:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = window.bytes.len
    if total == 4:
        total = total + 3
    return total - 7
`, ""},
		{"inout_aggregate_alias_store", `
struct Store:
    words: []i32
    count: Int

func pack(words: []i32) -> Store:
    return Store(words: words, count: 0)

func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

func adopt(store: inout Store, other: Store) -> Int:
    let existing: Int = find(store, 0)
    store.words = other.words
    return existing

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var spare: []i32 = core.make_i32(4)
    var store: Store = pack(words)
    var other: Store = pack(spare)
    return adopt(store, other) + 1
`, ""},
		{"optional_alias_second_struct", `
struct Box:
    value: []u8

func wrap(value: []u8) -> Box:
    return Box(value: value)

func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        let again: Box = Box(value: returned.value)
        return again.value[0] - 7
    return 99
`, ""},
		{"optional_leaf_use_after_release", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let box: Box = Box(bytes: core.make_u8(8))
    let maybe: Box? = box
    drop(box)
    if let held = maybe:
        return held.bytes.len - 8
    return 1
`, "owned allocation 'box.bytes' is used after release"},
		{"local_optional_carrier", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let box: Box = Box(bytes: core.make_u8(8))
    let maybe: Box? = box
    if let held = maybe:
        return held.bytes.len - 8
    return 1
`, ""},
		{"received_return_arm", `
struct Box:
    bytes: []u8
func relay(box: consume Box, flag: Bool) -> Box:
    if flag:
        return box
    return box
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(8))
    var result: Box = relay(box, true)
    let status: Int = result.bytes.len - 8
    drop(result)
    return status
`, ""},
		{"received_return_loop", `
struct Box:
    bytes: []u8
func relay(box: consume Box, flag: Bool) -> Box:
    while flag:
        return box
    return box
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(8))
    var result: Box = relay(box, true)
    let status: Int = result.bytes.len - 8
    drop(result)
    return status
`, ""},
		{"owner_to_producer_in_loop", `
struct Box:
    bytes: []u8
func pack(bytes: []u8) -> Box:
    return Box(bytes: bytes)
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    while i < 8:
        var bytes: []u8 = core.make_u8(8)
        let box: Box = pack(bytes)
        if box.bytes.len != 8:
            return 1
        drop(bytes)
        i = i + 1
    return 0
`, ""},
		{"borrowed_view_copy_return", `
struct Box:
    bytes: []u8
func boxed(xs: borrow []u8) -> Box
uses alloc, mem:
    return Box(bytes: __method.copy(xs.window(1, 2)))
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[1] = 20
    xs[2] = 22
    let box: Box = boxed(xs)
    let result: Int = box.bytes[0] + box.bytes[1] - 42
    drop(box)
    drop(xs)
    return result
`, ""},
		{"ambiguous_return_leaf", `
struct Box:
    bytes: []u8
func choose(a: []u8, b: []u8, flag: Bool) -> Box:
    if flag:
        return Box(bytes: a)
    return Box(bytes: b)
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(4)
    var b: []u8 = core.make_u8(8)
    let box: Box = choose(a, b, true)
    return box.bytes.len - 4
`, "return mixes region provenance for return.bytes"},
		{"consume_alias_result", `
struct Box:
    words: []i32
    count: Int
func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)
func widen(box: consume Box) -> Int:
    return box.count
func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return widen(box) - 1
`, ""},
		{"aliased_return_leaves", `
struct Pair:
    first: []u8
    second: []u8
func make() -> Pair
uses alloc, mem:
    var bytes: []u8 = core.make_u8(8)
    return Pair(first: bytes, second: bytes)
func main() -> Int
uses alloc, mem:
    var pair: Pair = make()
    drop(pair)
    return 0
`, "release lifecycle unsupported: aggregate transfer (aliased return leaves)"},
		{"bare_field_condition", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(8)
    let box: Box = Box(bytes: bytes)
    let size: Int = box.bytes.len
    if size == 8:
        drop(box.bytes)
        return 0
    return 1
`, ""},
		{"returned_constructor_alias", `
struct Box:
    bytes: []u8
func make() -> Box
uses alloc, mem:
    var bytes: []u8 = core.make_u8(8)
    let box: Box = Box(bytes: bytes)
    return box
func main() -> Int
uses alloc, mem:
    var box: Box = make()
    let result: Int = box.bytes.len - 8
    drop(box)
    return result
`, ""},
		{"inout_field_replaces_owned_leaf", `
struct Box:
    bytes: []u8
func init(box: inout Box, bytes: []u8) -> Int:
    box.bytes = bytes
    return 0
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    var bytes: []u8 = core.make_u8(8)
    let status: Int = init(box, bytes)
    let result: Int = status + box.bytes.len - 8
    drop(bytes)
    return result
`, ""},
		{"inout_field_store", `
struct Box:
    bytes: []u8
func init(box: inout Box, bytes: []u8) -> Int:
    box.bytes = bytes
    return 0
func main() -> Int
uses alloc, mem:
    var old: []u8 = core.make_u8(4)
    var box: Box = Box(bytes: old)
    var bytes: []u8 = core.make_u8(8)
    let status: Int = init(box, bytes)
    let result: Int = status + box.bytes.len - 8
    drop(bytes)
    drop(old)
    return result
`, ""},
		{"returned_struct_memory_cap", `
struct Box:
    bytes: []u8
func make() -> Box
uses alloc, mem:
    return Box(bytes: core.make_u8(67108864))
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    while i < 16:
        var box: Box = make()
        box.bytes[0] = 42
        if box.bytes[0] != 42:
            return 1
        drop(box)
        i = i + 1
    return 0
`, ""},
		{"leaf_double_release", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(8))
    drop(box.bytes)
    drop(box.bytes)
    return 0
`, "owned allocation 'box.bytes' is released twice"},
		{"leaf_use_after_release", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(8))
    drop(box.bytes)
    return box.bytes.len
`, "owned allocation 'box.bytes' is used after release"},
		{"temporary_iterable", `
func run(n: Int) -> Int
uses alloc, mem:
    for x in core.make_u8(n):
        if n == 4:
            return x
        if n == 8:
            break
        continue
    return 0
func main() -> Int
uses alloc, mem:
    return run(4) + run(8) + run(16) + run(0)
`, ""},
		{"inout_parameter_pack", `
struct Pair:
    words: []i32
    pixels: []u8
func pack(words: inout []i32, pixels: []u8, n: Int) -> Pair:
    if n > 0:
        words[0] = n
    return Pair(words: words, pixels: pixels)
func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var pixels: []u8 = core.make_u8(4)
    let pair: Pair = pack(words, pixels, 42)
    let result: Int = pair.words[0] - 42
    drop(words)
    drop(pixels)
    return result
`, ""},
		{"field_producer", `
struct Box:
    bytes: []u8
func bytes(n: Int) -> []u8
uses alloc, mem:
    return core.make_u8(n)
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: bytes(4))
    let result: Int = box.bytes.len - 4
    drop(box)
    return result
`, ""},
		{"received_loop", `
struct Box:
    bytes: []u8
func make(n: Int) -> Box
uses alloc, mem:
    return Box(bytes: core.make_u8(n))
func main() -> Int
uses alloc, mem:
    var box: Box = make(4)
    var i: Int = 0
    while i < 8:
        box = make(8)
        i = i + 1
    let result: Int = box.bytes.len - 8
    drop(box)
    return result
`, ""},
		{"aggregate_overwrite", `
struct Pair:
    bytes: []u8
    words: []i32
func make(n: Int) -> Pair
uses alloc, mem:
    return Pair(bytes: core.make_u8(n), words: core.make_i32(n))
func main() -> Int
uses alloc, mem:
    var a: Pair = make(4)
    a = make(8)
    let result: Int = a.bytes.len + a.words.len - 16
    drop(a)
    return result
`, ""},
		{"aggregate_move", `
struct Pair:
    bytes: []u8
    words: []i32
func main() -> Int
uses alloc, mem:
    var a: Pair = Pair(bytes: core.make_u8(4), words: core.make_i32(8))
    var b: Pair = a
    let result: Int = b.bytes.len + b.words.len - 12
    drop(b)
    return result
`, ""},
		{"parameter_pack", `
struct Box:
    bytes: []u8
func pack(bytes: []u8) -> Box:
    return Box(bytes: bytes)
func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(8)
    var box: Box = pack(bytes)
    let result: Int = box.bytes.len - 8
    drop(bytes)
    return result
`, ""},
		{"field_overwrite", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    box.bytes = core.make_u8(8)
    let result: Int = box.bytes.len - 8
    drop(box)
    return result
`, ""},
		{"nested_branch", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    if box.bytes.len == 4:
        drop(box.bytes)
    else:
        drop(box.bytes)
    return 0
`, ""},
		{"two_returned_leaves", `
struct Pair:
    bytes: []u8
    words: []i32
func make(n: Int) -> Pair
uses alloc, mem:
    return Pair(bytes: core.make_u8(n), words: core.make_i32(n))
func main() -> Int
uses alloc, mem:
    var pair: Pair = make(64)
    let result: Int = pair.bytes.len + pair.words.len - 128
    drop(pair)
    return result
`, ""},
		{"consume_nested", `
struct Pair:
    bytes: []u8
    words: []i32
struct Nest:
    inner: Pair
func retire(n: consume Nest) -> Int
uses mem:
    let result: Int = n.inner.bytes.len + n.inner.words.len - 128
    drop(n)
    return result
func main() -> Int
uses alloc, mem:
    var n: Nest = Nest(inner: Pair(bytes: core.make_u8(64), words: core.make_i32(64)))
    return retire(n)
`, ""},
		{"nested_local", `
struct Pair:
    bytes: []u8
    words: []i32
struct Nest:
    inner: Pair
func main() -> Int
uses alloc, mem:
    var n: Nest = Nest(inner: Pair(bytes: core.make_u8(4), words: core.make_i32(4)))
    n.inner.bytes[0] = 7
    let result: Int = n.inner.bytes[0] - 7
    drop(n)
    return result
`, ""},
		{"born_return_literal", `
struct Box:
    bytes: []u8
func make(n: Int) -> Box
uses alloc, mem:
    return Box(bytes: core.make_u8(n))
func main() -> Int
uses alloc, mem:
    var box: Box = make(64)
    box.bytes[0] = 7
    let result: Int = box.bytes[0] - 7
    drop(box)
    return result
`, ""},
		{"born_return_local", `
struct Box:
    bytes: []u8
func make(n: Int) -> Box
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(n))
    return box
func main() -> Int
uses alloc, mem:
    var box: Box = make(64)
    let result: Int = box.bytes.len - 64
    drop(box)
    return result
`, ""},
		{"nested_producer", `
struct Tree:
    storage: []i32
struct Wrap:
    tree: Tree
func tree_init(n: Int) -> Tree
uses alloc, mem:
    return Tree(storage: core.make_i32(n))
func wrap(n: Int) -> Wrap
uses alloc, mem:
    return Wrap(tree: tree_init(n))
func main() -> Int
uses alloc, mem:
    var w: Wrap = wrap(32)
    let result: Int = w.tree.storage.len - 32
    drop(w)
    return result
`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			parallelSoakV13(t)
			var path string
			var err error
			if main, modules, found := strings.Cut(test.source, "-- "); found {
				// A row with "-- <path> --" sections builds a multi-module
				// program: the main module first, then each imported file.
				dir := t.TempDir()
				files := map[string]string{"main.tetra": main}
				for _, section := range strings.Split("-- "+modules, "-- ")[1:] {
					name, body, _ := strings.Cut(section, " --\n")
					files[name] = body
				}
				for name, body := range files {
					file := filepath.Join(dir, name)
					if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				path = filepath.Join(dir, "aggregate")
				_, err = compiler.BuildFileWithStatsOpt(filepath.Join(dir, "main.tetra"), path,
					"linux-x64", compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
			} else {
				path, err = buildBlockLocalSource(t, "aggregate", test.source)
			}
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("build = %v, want %q", err, test.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(test.name, "_memory_cap") {
				// An owned inout call, and a frame that hands back a struct it
				// built around a local owner, reserve more address space up
				// front (a single pass needs more than 1 GB), so those rows
				// run under a larger cap and loop far past it when not released.
				capKB := 1000000
				if strings.HasPrefix(test.name, "inout_") ||
					strings.Contains(test.name, "_wide_reserve_") {
					capKB = 1600000
				}
				if err := runUnderAddressSpaceLimitV1(path, capKB); err != nil {
					t.Fatalf("memory-cap run: %v", err)
				}
				return
			}
			if output, err := testkit.NativeCombinedOutput(path); err != nil {
				t.Fatalf("run = %v: %s", err, output)
			}
		})
	}
}

func TestDefaultLaneInternalErrorProbesHaveSourceOutcomesV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	tests := []struct {
		name, source, v2Diagnostic string
	}{
		{
			"n12_repeated_string_copy",
			`func main() -> Int uses alloc, mem:
    var s: String = "abc".copy()
    s = "defg".copy()
    return s.len - 4
`,
			"",
		},
		{
			"n18_optional_string_copy",
			`func main() -> Int uses alloc, mem:
    let s: String? = "abc".copy()
    return 0
`,
			"",
		},
		{
			"n22_match_string_copy",
			`enum Choice:
    case left
    case right
func pick(c: Choice) -> String uses alloc, mem:
    let s: String = match c:
    case Choice.left:
        "a".copy()
    case Choice.right:
        "bb".copy()
    return s
func main() -> Int uses alloc, mem:
    let s: String = pick(Choice.right)
    return s.len - 2
`,
			// w7-l3 (ownedStringMatchLetAuthorityV17) admits a plain owned
			// String bound from a match, so explicit v2 now builds this row.
			"",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			defaultPath, err := buildDefaultLaneSourceV1(
				t,
				test.name+"-default",
				test.source,
			)
			if err != nil {
				t.Fatalf("default build: %v", err)
			} else if code := aggregateExitCodeV1(defaultPath); code != 0 {
				t.Fatalf("default run exit = %d, want 0", code)
			}

			v2Path, err := buildBlockLocalSource(t, test.name+"-v2", test.source)
			if test.v2Diagnostic == "" {
				if err != nil {
					t.Fatalf("v2 build: %v", err)
				}
				if code := aggregateExitCodeV1(v2Path); code != 0 {
					t.Fatalf("v2 run exit = %d, want 0", code)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.v2Diagnostic) {
				t.Fatalf("v2 build = %v, want diagnostic %q", err, test.v2Diagnostic)
			}
			for _, marker := range []string{
				"proof checker:",
				"allocplan verifier:",
				"internal error",
				"panic",
				"runtime error",
			} {
				if strings.Contains(err.Error(), marker) {
					t.Fatalf("v2 diagnostic contains internal marker %q: %v", marker, err)
				}
			}
		})
	}
}

// The twenty-fourth slice: the pass-through may branch, may receive its
// aggregate from a call instead of writing the literal itself, and may hand
// that aggregate to a filler that writes through it.
//
// `lib.core.i18n.catalog_build` is the corpus row, and it needed all three at
// once -- it chooses a catalogue per locale, it calls `catalog_empty` rather
// than writing a struct literal, and it calls `catalog_append` seven times
// before returning. Two corpus rows build on v2 because of it.
//
// The argument never moved: a frame that allocates nothing holds no release,
// so the slices it was handed go back to the caller inside the value it
// returns, whichever path runs. What these tests add is the runtime half --
// that the aggregate really does carry the allocation out, that the caller
// really does release it, and that the two boundaries the slice stopped at
// still refuse.

// aggregateBranchingPassThroughSourceV1 is the catalogue shape reduced to what
// runs: a producer, a filler that mutates through `inout`, and a builder that
// branches between them.
const aggregateBranchingPassThroughSourceV1 = `
struct Cat:
    words: []i32
    bytes: []u8
    count: Int

func cat_empty(words: []i32, bytes: []u8, tag: Int) -> Cat:
    return Cat(words: words, bytes: bytes, count: tag)

func cat_append(cat: inout Cat, key: Int) -> Int:
    cat.count = cat.count + key
    return cat.count

func build(words: []i32, bytes: []u8, tag: Int) -> Cat:
    var cat: Cat = cat_empty(words, bytes, tag)
    if bytes.len < 4:
        return cat_empty(words, bytes, 0)
    let _first: Int = cat_append(cat, 1)
    return cat

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var bytes: []u8 = core.make_u8(8)
    bytes[0] = 7
    let cat: Cat = build(words, bytes, 41)
    if cat.count == 42:
        return cat.bytes[0] - 7
    return cat.count
`

// End to end: the caller allocates both slices, the builder packs them through
// a call, mutates the aggregate through `inout`, takes the long branch, and
// the caller reads an element back out of what it got.
func checkPriorAggregateBranchingPassThroughRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-branching-pass-through",
		aggregateBranchingPassThroughSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
// Moving the expected count takes the other exit, which returns the count the
// filler actually produced.
func checkPriorAggregateBranchingPassThroughValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateBranchingPassThroughSourceV1,
		"cat.count == 42",
		"cat.count == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-branching-pass-through-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong count still exited zero")
	}
}

// The pass-through is the frame that would leak if the slices did not actually
// come back: it hands them to a callee, takes a branch, mutates through a
// second callee and returns. Two million passes, each allocating 4 KB and 16
// bytes -- 8.2 GB if the caller's plan never fires -- under an address-space
// cap far below that, with the 1 GB reference cap proving the 4 GB result
// means something.
func checkPriorAggregateBranchingPassThroughReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Cat:
    words: []i32
    bytes: []u8
    count: Int

func cat_empty(words: []i32, bytes: []u8, tag: Int) -> Cat:
    return Cat(words: words, bytes: bytes, count: tag)

func cat_append(cat: inout Cat, key: Int) -> Int:
    cat.count = cat.count + key
    return cat.count

func build(words: []i32, bytes: []u8, tag: Int) -> Cat:
    var cat: Cat = cat_empty(words, bytes, tag)
    if bytes.len < 4:
        return cat_empty(words, bytes, 0)
    let _first: Int = cat_append(cat, 1)
    return cat

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    let cat: Cat = build(words, bytes, 41)
    return cat.bytes[0] - 7

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-branching-pass-through-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The boundary the whole carve-out is drawn around, kept end to end and now
// with a branch in front of it: an allocation born in the producing frame and
// returned inside the struct. That is the measured segfault, and a branch does
// not make it safer.

// The boundary the filler rule stopped at: a callee that hands the aggregate
// back inside another allocation-bearing value. It could repack the slices
// into a second struct that escapes, and this proof has nothing to say about
// where that one goes.
func checkPriorAggregateBranchingPassThroughRepackQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-branching-pass-through-repack",
		`
struct Cat:
    words: []i32
    bytes: []u8
    count: Int

func cat_empty(words: []i32, bytes: []u8, tag: Int) -> Cat:
    return Cat(words: words, bytes: bytes, count: tag)

func cat_again(cat: inout Cat) -> Cat:
    return Cat(words: cat.words, bytes: cat.bytes, count: 0)

func build(words: []i32, bytes: []u8, tag: Int) -> Cat:
    var cat: Cat = cat_empty(words, bytes, tag)
    let _copy: Cat = cat_again(cat)
    return cat

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var bytes: []u8 = core.make_u8(8)
    let cat: Cat = build(words, bytes, 41)
    return cat.count - 41
`,
	)
	if err == nil {
		t.Fatal("a repacking callee built, want a diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}

// An owned allocation slice reaches an aggregate field two ways: through a local
// that already holds it, or straight from the allocation call in the literal.
// Only the first shape used to compile; the second was quarantined as an
// aggregate transfer even though the allocation is born, released and proved in
// exactly the same place. These tests pin the second shape: that it builds, that
// it answers correctly, that it actually frees, that the release plan's owner
// token survives lowering, and that the shapes next to it stay rejected.
const aggregateCallBuiltTypesV1 = `
struct Box:
    data: []u8

struct Pair:
    first: []u8
    second: []u8

struct Mixed:
    bytes: []u8
    count: Int

struct Nest:
    inner: Box

`

func buildAggregateCallBuiltProgramV1(
	t *testing.T,
	source string,
) (string, error) {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "call-built.tetra")
	binaryPath := filepath.Join(dir, "call-built")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	)
	if err != nil {
		return "", err
	}
	return binaryPath, nil
}

// core.make_u8 hands back zeroed bytes, so every program below returns a value
// it computes from the field it allocated. Exit status 0 then means the field
// really was readable through the aggregate, not merely that nothing crashed.
func checkPriorAggregateCallBuiltOwnedFieldBuildsAndRunsV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateCallBuiltTypesV1 + "func main() -> Int\nuses alloc, mem:\n"
	for name, body := range map[string]string{
		"drop-the-call-built-field": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    let got: Int = b.data[0] * 100 + b.data[15] * 10 + b.data.len\n" +
			"    drop(b.data)\n" +
			"    return got - 16\n",
		"read-the-call-built-field-and-leave-it-to-cleanup": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    let got: Int = b.data[0] * 100 + b.data.len\n" +
			"    return got - 16\n",
		"whole-aggregate-drop-of-a-call-built-field": "" +
			"    let b: Box = Box(data: core.make_u8(32))\n" +
			"    let got: Int = b.data[0] * 100 + b.data.len\n" +
			"    drop(b)\n" +
			"    return got - 32\n",
		"one-field-from-a-call-one-from-a-local": "" +
			"    let held: []u8 = core.make_u8(5)\n" +
			"    let p: Pair = Pair(first: core.make_u8(8), second: held)\n" +
			"    let got: Int = p.first.len * 100 + p.second.len\n" +
			"    drop(p.first)\n" +
			"    drop(p.second)\n" +
			"    return got - 805\n",
		"call-built-field-beside-a-scalar-field": "" +
			"    let m: Mixed = Mixed(bytes: core.make_u8(12), count: 7)\n" +
			"    let got: Int = m.bytes.len * 10 + m.count\n" +
			"    drop(m.bytes)\n" +
			"    return got - 127\n",
		"mutable-aggregate-with-a-call-built-field": "" +
			"    var b: Box = Box(data: core.make_u8(16))\n" +
			"    let got: Int = b.data.len\n" +
			"    drop(b.data)\n" +
			"    return got - 16\n",
		"two-aggregates-each-with-its-own-call-built-field": "" +
			"    let a: Box = Box(data: core.make_u8(16))\n" +
			"    let b: Box = Box(data: core.make_u8(24))\n" +
			"    let got: Int = a.data.len + b.data.len\n" +
			"    drop(a.data)\n" +
			"    drop(b.data)\n" +
			"    return got - 40\n",
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath, err := buildAggregateCallBuiltProgramV1(t, head+body)
			if err != nil {
				t.Fatalf("build: %v\nsource:\n%s", err, head+body)
			}
			output, runErr := testkit.NativeCombinedOutput(binaryPath)
			if runErr != nil {
				t.Fatalf("native run: %v\n%s", runErr, output)
			}
			if len(output) != 0 {
				t.Fatalf("unexpected runtime output: %s", output)
			}
		})
	}
}

// The assertion above is only worth having if a wrong answer fails it. This is
// the same program with the expected length changed, so a green run of the test
// above cannot be a program that exits 0 no matter what it read.
func checkPriorAggregateCallBuiltOwnedFieldValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := aggregateCallBuiltTypesV1 +
		"func main() -> Int\nuses alloc, mem:\n" +
		"    let b: Box = Box(data: core.make_u8(16))\n" +
		"    let got: Int = b.data[0] * 100 + b.data[15] * 10 + b.data.len\n" +
		"    drop(b.data)\n" +
		"    return got - 9\n"
	binaryPath, err := buildAggregateCallBuiltProgramV1(t, source)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr == nil {
		t.Fatalf("deliberately wrong expectation still exited 0\n%s", output)
	}
}

// aggregateCallBuiltRoundsV1 writes a straight-line program that moves `rounds`
// pairs of 100 MB allocations into aggregates, each field built straight from
// its allocation call. `release` says how each round closes them.
func aggregateCallBuiltRoundsV1(rounds int, release string) string {
	var body strings.Builder
	body.WriteString(aggregateCallBuiltTypesV1)
	body.WriteString("func main() -> Int\nuses alloc, mem:\n")
	for round := 1; round <= rounds; round++ {
		fmt.Fprintf(&body, "    let held%d: []u8 = core.make_u8(100000000)\n", round)
		fmt.Fprintf(
			&body,
			"    let p%d: Pair = Pair(first: core.make_u8(100000000), "+
				"second: held%d)\n",
			round, round,
		)
		switch release {
		case "fields":
			fmt.Fprintf(&body, "    drop(p%d.first)\n    drop(p%d.second)\n", round, round)
		case "whole":
			fmt.Fprintf(&body, "    drop(p%d)\n", round)
		default:
			fmt.Fprintf(
				&body,
				"    let live%d: Int = p%d.first.len + p%d.second.len\n",
				round, round, round,
			)
		}
	}
	body.WriteString("    return 0\n")
	return body.String()
}

// Compiling is not releasing. The call-built field has to hand the allocation
// back at the drop, so the program is run with its address space capped below
// what the same program needs when nothing is released; the reference build
// proves the cap binds before any conclusion is drawn from the other arms.
func checkPriorAggregateCallBuiltOwnedFieldReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const rounds = 8
	const addressSpaceKB = 1000000
	leakingSource := aggregateCallBuiltRoundsV1(rounds, "none")
	leaking, err := buildAggregateCallBuiltProgramV1(t, leakingSource)
	if err != nil {
		t.Fatalf("build retaining reference: %v", err)
	}
	if err := runUnderAddressSpaceLimitV1(leaking, addressSpaceKB); err == nil {
		t.Skipf(
			"address space cap %d KB does not bind: %d retained rounds still fit",
			addressSpaceKB,
			rounds,
		)
	}
	for _, release := range []string{"fields", "whole"} {
		t.Run(release, func(t *testing.T) {
			source := aggregateCallBuiltRoundsV1(rounds, release)
			releasing, err := buildAggregateCallBuiltProgramV1(t, source)
			if err != nil {
				t.Fatalf("build releasing arm: %v", err)
			}
			if err := runUnderAddressSpaceLimitV1(releasing, addressSpaceKB); err != nil {
				t.Fatalf(
					"drop by %s did not release: %v (%d rounds under %d KB)",
					release,
					err,
					rounds,
					addressSpaceKB,
				)
			}
		})
	}
}

// The island slice tracker and the canonical release plan deliberately share one
// local for an owned allocation's owner token. Once a release binding is anchored
// at a dotted path the statement that binds the aggregate sweeps the subtree the
// plan has just written, and zeroing the shared local there hands the runtime a
// token the plan never wrote: MEMRT2003 at run time instead of a diagnostic at
// compile time. These shapes all reach that sweep, so a regression shows up here
// as a fatal runtime exit rather than as a build failure.
func checkPriorAggregateCallBuiltOwnedFieldKeepsThePlanOwnerTokenV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateCallBuiltTypesV1 + "func main() -> Int\nuses alloc, mem:\n"
	for name, body := range map[string]string{
		"let-binds-the-aggregate-the-plan-just-wrote": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(b.data)\n    return 0\n",
		"var-binds-the-aggregate-the-plan-just-wrote": "" +
			"    var b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(b.data)\n    return 0\n",
		"whole-drop-after-the-sweep": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(b)\n    return 0\n",
		"cleanup-releases-after-the-sweep": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    return b.data.len - 16\n",
		"two-swept-subtrees-in-a-row": "" +
			"    let a: Box = Box(data: core.make_u8(16))\n" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(a.data)\n    drop(b.data)\n    return 0\n",
		"a-second-owned-field-swept-by-the-same-bind": "" +
			"    let held: []u8 = core.make_u8(9)\n" +
			"    let p: Pair = Pair(first: core.make_u8(8), second: held)\n" +
			"    drop(p.first)\n    drop(p.second)\n    return 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath, err := buildAggregateCallBuiltProgramV1(t, head+body)
			if err != nil {
				t.Fatalf("build: %v\nsource:\n%s", err, head+body)
			}
			output, runErr := testkit.NativeCombinedOutput(binaryPath)
			text := string(output)
			if strings.Contains(text, "MEMRT2003") ||
				strings.Contains(text, "zero_or_malformed_token") {
				t.Fatalf("release plan owner token was clobbered: %v\n%s", runErr, text)
			}
			if runErr != nil {
				t.Fatalf("native run: %v\n%s", runErr, text)
			}
		})
	}
}

// Lifting the quarantine for one construction shape must not lift it for the
// neighbours. Each program here has to be refused, and refused by the marker
// named beside it: a different marker means the rejection moved to another
// stage, and an internal consistency error means the semantic predicate and the
// later stages stopped agreeing about the same program.
func checkPriorAggregateCallBuiltOwnedFieldBoundariesV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateCallBuiltTypesV1 + "func main() -> Int\nuses alloc, mem:\n"
	for name, negative := range map[string]struct {
		source string
		marker string
	}{
		"whole-drop-of-a-nested-aggregate": {
			source: head +
				"    let n: Nest = Nest(inner: Box(data: core.make_u8(16)))\n" +
				"    drop(n)\n    return 0\n",
			marker: "",
		},
		"field-reassigned-after-construction": {
			source: head +
				"    var b: Box = Box(data: core.make_u8(16))\n" +
				"    b.data = core.make_u8(32)\n" +
				"    drop(b.data)\n    return 0\n",
			marker: "",
		},
		"the-call-built-field-dropped-twice": {
			source: head +
				"    let b: Box = Box(data: core.make_u8(16))\n" +
				"    drop(b.data)\n    drop(b.data)\n    return 0\n",
			marker: "cannot use consumed value",
		},
		"borrowed-parameter-dropped": {
			source: aggregateCallBuiltTypesV1 +
				"func sink(d: []u8) -> Int\nuses mem:\n" +
				"    drop(d)\n    return 0\n\n" +
				"func main() -> Int\nuses alloc, mem:\n" +
				"    let d: []u8 = core.make_u8(16)\n" +
				"    return sink(d)\n",
			marker: "drop requires owned allocation authority",
		},
		"two-owned-fields-born-in-the-same-literal": {
			source: head +
				"    let p: Pair = Pair(first: core.make_u8(8), " +
				"second: core.make_u8(9))\n" +
				"    drop(p.first)\n    drop(p.second)\n    return 0\n",
			marker: "",
		},
		"field-built-from-an-opaque-call": {
			source: aggregateCallBuiltTypesV1 +
				"func mk() -> []u8\nuses alloc, mem:\n" +
				"    return core.make_u8(16)\n\n" +
				"func main() -> Int\nuses alloc, mem:\n" +
				"    let b: Box = Box(data: mk())\n" +
				"    drop(b.data)\n    return 0\n",
			marker: "",
		},
		"field-dropped-then-the-whole-aggregate": {
			source: head +
				"    let b: Box = Box(data: core.make_u8(16))\n" +
				"    drop(b.data)\n    drop(b)\n    return 0\n",
			marker: "cannot use consumed value",
		},
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath, err := buildAggregateCallBuiltProgramV1(t, negative.source)
			if negative.marker == "" {
				if err != nil {
					t.Fatalf("build admitted leaf shape: %v", err)
				}
				if output, err := testkit.NativeCombinedOutput(binaryPath); err != nil {
					t.Fatalf("run admitted leaf shape: %v\n%s", err, output)
				}
				return
			}
			if err == nil {
				output, _ := testkit.NativeCombinedOutput(binaryPath)
				t.Fatalf("expected rejection, built instead\n%s", output)
			}
			text := err.Error()
			if !strings.Contains(text, negative.marker) {
				t.Fatalf("want marker %q, got: %v", negative.marker, err)
			}
			for _, internal := range []string{
				"panic",
				"goroutine",
				"runtime error",
				"internal error",
				"maps to",
			} {
				if strings.Contains(text, internal) {
					t.Fatalf("rejection is an internal consistency failure: %v", err)
				}
			}
		})
	}
}

// The receiving end of the aggregate escape: a frame is handed a struct by
// `consume` and the allocation inside it dies there.
//
// `lib.core.surface.present(frame: consume Frame)` is the corpus site. The
// claim travels on one field, not on the struct, so both halves had to learn
// the same name for it -- the caller hands over `box.bytes` and the callee
// binds and releases `box.bytes`, though what it was written with is `box`.
//
// The boundary is measured. Before this carve-out the shape was refused with
// `unsupported: aggregate transfer` on the v2 lane; after it, two million
// hand-offs of a 4 KB allocation peak at about 8 MB resident.

const aggregateConsumeSinkSourceV1 = `
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 20
    raw[1] = 22
    return Box(bytes: raw)

func sink(box: consume Box) -> Int
uses mem:
    return box.bytes[0] + box.bytes[1]

func main() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return sink(box) - 42
`

// End to end: the producer allocates and writes, the caller adopts the struct,
// the sink reads it and the allocation dies with the sink. A non-zero exit
// means a read did not observe its own write.
func checkPriorAggregateConsumeSinkRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-consume-sink",
		aggregateConsumeSinkSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func checkPriorAggregateConsumeSinkValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateConsumeSinkSourceV1,
		"- 42",
		"- 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-consume-sink-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. This hands two million
// 4 KB allocations to the sink -- 8.2 GB if none of them is freed -- under an
// address-space cap well below that. The reference build proves the cap binds.
func checkPriorAggregateConsumeSinkReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 42
    return Box(bytes: raw)

func sink(box: consume Box) -> Int
uses mem:
    return box.bytes[0]

func step() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return sink(box) - 42

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-consume-sink-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The twenty-third slice: the aggregate is an enum, and the allocation is
// reachable only through the `match` arm that binds its payload.
//
// Every aggregate this proof knew before was a struct -- all its fields
// present at once, each reachable by a name the program wrote. An enum holds
// one case at a time, so there is a construction that hides the owner and an
// arm that produces a name for it out of nowhere. Both halves are new, and
// the construction is the one that was blocking: the corpus row below built
// only after `admitsEnumConstruction` learned to read it, exactly as the
// twenty-first slice's coercion was the obstacle rather than its unwrap.
//
// PLIR sees neither half. The construction reaches it as an opaque call and
// the arm binding as a local it never saw created, so nothing there relates
// the payload to the owner. That division is pinned in the plir package; what
// is pinned here is that the division is safe at runtime.
//
// The narrowness is deliberate: exactly one case may carry exactly one owned
// allocation slice, filled from a local already on this scan's books. Every
// wider shape is still quarantined, and the last two tests keep two of those
// refusals honest end to end.

// aggregateEnumPayloadSourceV1 is
// examples/microservices/memory/slices/memory_slice_enum_service.tetra, the
// corpus row this slice exists for, written out here so the value assertion
// can be moved.
const aggregateEnumPayloadSourceV1 = `
enum Buffer:
    case bytes([]u8)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    raw[1] = 14
    raw[2] = 21
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    case Buffer.empty:
        return 99
`

// End to end: the stores fill the allocation, the construction hides it in the
// case, the arm binds it back, and three element reads come through the
// binding.
func checkPriorAggregateEnumPayloadRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload",
		aggregateEnumPayloadSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected total takes the other exit of the arm, which returns the
// sum the three reads actually produced.
func checkPriorAggregateEnumPayloadValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateEnumPayloadSourceV1,
		"total == 42",
		"total == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a planned release from a leak, and neither can tell
// either from a double free. Two million passes, each allocating 4096 bytes,
// hiding it in an enum case and reading it back through an arm binding --
// 8.2 GB if the plan never fires -- under an address-space cap far below that,
// with the 1 GB reference cap proving the 4 GB result means something.
func checkPriorAggregateEnumPayloadReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
enum Buffer:
    case bytes([]u8)
    case empty

func step(n: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload[0] - 7
    case Buffer.empty:
        return 99

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The canonical sum plan keeps the tag guard on each carrying case. The
// selected case therefore releases exactly its own allocation.
func checkAggregateEnumPayloadTwoCarryingCasesRuns(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-two-cases",
		`
enum Buffer:
    case first([]u8)
    case second([]u8)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.first(raw)
    match box:
    case Buffer.first(payload):
        return payload[0] - 7
    case Buffer.second(other):
        return 99
`,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
		t.Fatalf("run: %v\n%s", runErr, output)
	}
}

// A non-consuming callee only borrows the selected arm binding. The sum root
// keeps its guarded release authority after that call returns.
func checkAggregateEnumPayloadBindingHandoffRuns(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-enum-payload-handoff",
		`
enum Buffer:
    case bytes([]u8)
    case empty

func first(view: []u8) -> Int:
    return view[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return first(payload) - 7
    case Buffer.empty:
        return 99
`,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
		t.Fatalf("run: %v\n%s", runErr, output)
	}
}

// The twenty-fifth slice: an allocation born in a frame, packed into a flat
// struct and handed back inside it. `lib.core.surface.begin_frame` is the
// shape in the tree, and `make_box` below is it with the scalars cut away.
//
// What was measured before the slice: the producer released the allocation
// at the very return that carried it out. `exprPath` answers with one path
// and a struct literal has none, so the transfer path reached the cleanup
// edge empty, the exit released what the caller was about to read, and on
// linux-x64 that is a segmentation fault. Closing only that half moved the
// failure rather than fixing it: the caller adopted no claim, nothing ever
// released the allocation, and the v2 shutdown freeze transaction reported
// MEMRT2011 at exit.
//
// Both halves are why the tests below come in pairs -- a value assertion
// that a stale read would move, and a soak a missing release would blow
// past.
const aggregateEscapeSourceV1 = `
struct Box:
    bytes: []u8

func make_box(size: Int) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    return Box(bytes: raw)

func main() -> Int
uses alloc, mem:
    var box: Box = make_box(2)
    return box.bytes[0] - 42
`

// End to end: the producer writes a byte into an allocation it makes, hands
// it out inside the struct, and the caller reads that byte back after the
// producer's frame is gone. A release at the producer's exit would make this
// a read of freed memory.
func checkPriorAggregateEscapeRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-escape",
		aggregateEscapeSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong byte would change it.
func checkPriorAggregateEscapeValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateEscapeSourceV1,
		"box.bytes[0] - 42",
		"box.bytes[0] - 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-escape-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong byte still exited zero")
	}
}

// Exit status cannot tell a release from a double free, and neither can tell
// either from a leak. Two million passes, each allocating 4096 bytes in the
// producer and letting the receiving frame retire the claim at its own exit
// -- 8.2 GB if the adopted claim is never released, and a crash if the
// producer released what it handed over.
//
// The adopting frame is `step` rather than `main` on purpose: the claim is
// retired at the exit of the frame that took it, so a loop that adopts has
// to leave a frame each pass for the release to happen each pass.
func checkPriorAggregateEscapeReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box:
    bytes: []u8

func make_box(size: Int) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    return Box(bytes: raw)

func step(size: Int) -> Int
uses alloc, mem:
    var box: Box = make_box(size)
    return box.bytes[0] - 42

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(4096)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-escape-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The spelling this slice did not admit, kept refused end to end. The escape
// is recorded at exits, and a literal bound to a local moves its owners one
// statement earlier than that, so the frame would release what it handed
// over. Refusing it is the fail-closed half of the carve-out.

// A call that only passes an allocation through must not mint a second claim
// on it: two claimants on one owner is a double free. The caller allocates,
// hands the allocation to a packer, reads it back through the struct and
// releases it once. Measured under the same cap as the escape soak.
func checkPriorAggregateEscapePassThroughStaysSingleClaimedV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "aggregate-escape-pass", soakSourceV19(`
struct Box:
    bytes: []u8

func wrap(xs: []u8) -> Box
uses mem:
    return Box(bytes: xs)

func step(size: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(size)
    raw[0] = 42
    let box: Box = wrap(raw)
    return box.bytes[0] - 42

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(4096)
        i = i + 1
    return acc
`))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
}

// A frame that hands its owned slice parameters to a helper and installs what
// the helper returns as a *nested* field of the struct it returns.
//
// `lib.core.scene.window_init(words: []i32, bytes: []u8, window_id: Int) ->
// WindowRuntime` is the corpus site and the whole shape:
//
//	return WindowRuntime(
//	    scene: arena_init_for_window(words, bytes, window_id),
//	    width_26_6: 800 * 64,
//	    ...
//	)
//
// 23 corpus rows stopped there. Two rules had to give way for it: the owned
// field set refused a field that carries an allocation without being one, and
// the source count had to equal the owned field count -- two slices into one
// nested field never could.
//
// The transfer argument is unchanged by the extra hop. Both allocations were
// born in the caller's frame, this frame allocates nothing, and both leave
// inside the value it returns. What the callee did with them is not
// re-derived: a plain owned allocation slice parameter is not the callee's to
// free, so it was either read or moved into the aggregate it returns.
const aggregateNestedProducerSourceV1 = `
struct Arena:
    words: []i32
    text: []u8
    epoch: Int

struct Runtime:
    scene: Arena
    width: Int

func arena_init(words: []i32, text: []u8, id: Int) -> Arena:
    if id <= 0:
        return Arena(words: words, text: text, epoch: -1)
    return Arena(words: words, text: text, epoch: id)

func window_init(words: []i32, text: []u8, id: Int) -> Runtime:
    return Runtime(scene: arena_init(words, text, id), width: 800)

func step() -> Int
uses alloc, mem:
    var w: []i32 = core.make_i32(512)
    var t: []u8 = core.make_u8(2048)
    let rt: Runtime = window_init(w, t, 3)
    return rt.scene.epoch + rt.width - 803
`

const aggregateNestedProducerMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: both slices have to survive the two hops intact, and the epoch
// the callee chose has to reach the caller, or the total is wrong and the
// exit code is non-zero.
func checkPriorAggregateNestedProducerRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-nested-producer",
		aggregateNestedProducerSourceV1+aggregateNestedProducerMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorAggregateNestedProducerValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateNestedProducerSourceV1+aggregateNestedProducerMainV1,
		"- 803",
		"- 804",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-nested-producer-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million rounds allocate
// 2 KB and 2 KB each -- 8 GB if the nested field's two slices are never freed
// -- under an address-space cap well below that. The reference build proves
// the cap binds.
func checkPriorAggregateNestedProducerReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := aggregateNestedProducerSourceV1 + soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-nested-producer-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The twenty-second slice: the struct a frame *received* from a call is put
// into an optional and opened again with `if let`.
//
// The twenty-first slice did the same coercion one level in, over a field of a
// struct the frame built. This is the whole struct, one level out, and it is
// the shape the three generic box services in the corpus are written in --
// they were the last `aggregate transfer` rows left that are not a segfault or
// an enum.
//
// The frame both receives an aggregate and branches, so two proofs have to
// admit it: the call-result read clears the aggregate marker and the
// cleanup-only carve-out clears the control-flow one. Both rest on the same
// measured fact -- an optional adds a tag and no storage -- and on the arm's
// local being recorded as the struct it stands for rather than read as an
// ordinary scalar local.
//
// PLIR sees none of this. The owner's path is mentioned for the last time as
// the argument of the packing call; the struct, the carrier and the unwrapped
// local are separate locals with paths of their own. So the release the plan
// emits at every exit is the only claim on the allocation, and the semantics
// side is what keeps it the only one.

// aggregateOptionalCarrierSourceV1 is the corpus shape, generic box included,
// written out here so the value assertion can be moved.
const aggregateOptionalCarrierSourceV1 = `
struct Box<T>:
    value: T

func wrap<T>(value: T) -> Box<T>:
    return Box<T>(value: value)

func main() -> Int
uses alloc, mem:
    var flags: []bool = core.make_bool(4)
    flags[0] = true
    flags[1] = false
    flags[2] = true
    flags[3] = true
    let box: Box<[]bool> = wrap(flags)
    let maybe: Box<[]bool>? = box
    if let returned = maybe:
        var score: Int = 0
        if returned.value[0]:
            score = score + 10
        if returned.value[1]:
            score = score + 20
        if returned.value[2]:
            score = score + 14
        if returned.value[3]:
            score = score + 18
        if score == 42:
            return 0
        return score
    return 99
`

// End to end: the stores fill the allocation, the call packs it into the
// struct, the optional carries the struct, the unwrap binds it, and the four
// element reads come back through the binding in four separate conditions.
func checkPriorAggregateOptionalCarrierRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier",
		aggregateOptionalCarrierSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected score takes the other exit of the arm, which returns the
// total the four reads actually produced.
func checkPriorAggregateOptionalCarrierValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateOptionalCarrierSourceV1,
		"score == 42",
		"score == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong score still exited zero")
	}
}

// Exit status cannot tell a planned release from a leak, and neither can tell
// either from a double free. Two million passes, each allocating 4096 bytes,
// packing it into a struct through a call, carrying the struct in an optional
// and opening it again -- 8.2 GB if the plan never fires -- under an
// address-space cap far below that, with the 1 GB reference cap proving the
// 4 GB result means something.
func checkPriorAggregateOptionalCarrierReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box<T>:
    value: T

func wrap<T>(value: T) -> Box<T>:
    return Box<T>(value: value)

func step(n: Int) -> Int
uses alloc, mem:
    var flags: []bool = core.make_bool(4096)
    flags[0] = true
    let box: Box<[]bool> = wrap(flags)
    let maybe: Box<[]bool>? = box
    if let returned = maybe:
        if returned.value[0]:
            return 0
        return 1
    return 99

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// An optional built from a local owner anchors the moved release binding on its
// value slots, before the presence tag.
func checkAggregateOptionalCarrierOverAnOwnerRuns(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-carrier-owner",
		`
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let maybe: []u8? = xs
    if let held = maybe:
        return held[0] - 7
    return 99
`,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
		t.Fatalf("run: %v\n%s", runErr, output)
	}
}

// The second boundary: the unwrapped local built into a second struct. A
// second aggregate over the same allocation is a second path to it, which is
// the one thing recording the binding exists to refuse -- before this slice
// the binding was on no proof's books at all and a struct literal over it
// would have read as an ordinary local's.

// The twenty-first slice: the owner is put into an *optional* struct field and
// read back through the local an `if let` binds.
//
// Before this slice the optional alone was the refusal. Three probes separate
// it from everything else it could have been: a struct with an optional field
// and no read of it at all was refused, an `if let` over an `Int?` beside a
// live owner was already admitted, and `let maybe: []u8? = raw` with no struct
// anywhere was refused too. So neither the read nor the aggregate was the
// obstacle -- the coercion was, because the type walk follows an optional into
// its element and then finds a leaf it calls a nested aggregate.
//
// An optional is the one wrapper where that is wrong. It stores the same slice
// an unwrapped field stores, with a tag beside it, so the field aliases the
// local's allocation exactly as `[]u8` would and the plan's owner is
// unchanged. The release in every program here is planned: there is no `drop`
// anywhere, and the soak is what measures that the plan fires.

// aggregateOptionalFieldSourceV1 is
// examples/microservices/memory/slices/memory_slice_optional_service.tetra,
// the corpus row this slice cleared, written out here so the value assertion
// can be moved.
const aggregateOptionalFieldSourceV1 = `
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 10
    raw[1] = 11
    raw[2] = 21
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    return 99
`

// End to end: the stores fill the allocation, the optional field takes it, the
// unwrap binds it, and the three element reads come back through the binding.
func checkPriorAggregateOptionalFieldRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field",
		aggregateOptionalFieldSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected total takes the other exit of the arm, which returns the
// sum the three reads actually produced.
func checkPriorAggregateOptionalFieldValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateOptionalFieldSourceV1,
		"total == 42",
		"total == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a planned release from a leak, and neither can tell
// either from a double free. Two million passes, each allocating 4096 bytes
// and handing it to an optional field -- 8.2 GB if the plan never fires --
// under an address-space cap far below that, with the 1 GB reference cap
// proving the 4 GB result means something.
func checkPriorAggregateOptionalFieldReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Buffer:
    bytes: []u8?

func step(n: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 10
    raw[1] = 11
    raw[2] = 21
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    return 99

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The boundary, kept end to end. The local an unwrap binds is on no PLIR
// operation at all, so it is held to element reads exactly as the field is; a
// bare read of its length is wider than that, and the shape stays behind the
// aggregate transfer quarantine it was always behind.
func checkPriorAggregateOptionalPayloadQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field-refused",
		`
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return payload[0] + payload.len - 45
    return 99
`,
	)
	if err == nil {
		t.Fatal("the bare length read built, want a release diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}

// The other half of the boundary, now admitted: an allocation called straight
// into an optional field used to reach lowering as `unplanned release birth`,
// so this row held its quarantine. Wave 13 (w5-l3, optionalFieldStructLocalV15)
// admits a struct whose only heap leaves sit under optional fields, so the
// row now holds the admission instead: the in-place birth builds on explicit
// v2, releases its one owner exactly, and the default lane selects v2.
func checkPriorAggregateOptionalInPlaceBirthReleasesExactly(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    let box: Buffer = Buffer(bytes: core.make_u8(3))
    let total: Int = 42
    if total == 42:
        return 0
    return total
`
	binaryPath, err := buildBlockLocalSource(t, "aggregate-optional-in-place-birth", source)
	if err != nil {
		t.Fatalf("explicit v2 build: %v", err)
	}
	testkit.RequireGlobalOwnedNativeReleaseV7(t, binaryPath, 0, 1)
	auto, stats := buildGuardedSumPolicyV14(t, "auto", source, compiler.MemoryRuntimeAuto)
	if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
	}
	if got := guardedSumExitV14(t, auto); got != 0 {
		t.Fatalf("auto exit = %d, want 0", got)
	}
}

const aggregateReleaseTypesV1 = `
struct Pair:
    first: []u8
    second: []u8

struct Trio:
    a: []u8
    b: []u8
    c: []u8

struct Mixed:
    bytes: []u8
    count: Int

struct Nest:
    inner: Pair
    tail: []u8

`

// aggregateReleaseRoundsV1 builds a straight-line program that moves two fresh
// allocations into an aggregate once per round. `release` says how the round
// closes it: through each field, through the whole aggregate, or not at all, so
// the programs differ only in whether and how the releases happen.
func aggregateReleaseRoundsV1(rounds int, release string) string {
	var body strings.Builder
	body.WriteString(aggregateReleaseTypesV1)
	body.WriteString("func main() -> Int\nuses alloc, mem:\n")
	for round := 1; round <= rounds; round++ {
		fmt.Fprintf(&body, "    let a%d: []u8 = core.make_u8(100000000)\n", round)
		fmt.Fprintf(&body, "    let b%d: []u8 = core.make_u8(100000000)\n", round)
		fmt.Fprintf(
			&body,
			"    let p%d: Pair = Pair(first: a%d, second: b%d)\n",
			round, round, round,
		)
		switch release {
		case "fields":
			fmt.Fprintf(&body, "    drop(p%d.first)\n    drop(p%d.second)\n", round, round)
		case "whole":
			fmt.Fprintf(&body, "    drop(p%d)\n", round)
		default:
			fmt.Fprintf(
				&body,
				"    let live%d: Int = p%d.first.len + p%d.second.len\n",
				round, round, round,
			)
		}
	}
	body.WriteString("    return 0\n")
	return body.String()
}

func buildAggregateReleaseProgramV1(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "aggregate-release.tetra")
	binaryPath := filepath.Join(dir, "aggregate-release")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v\nsource:\n%s", err, source)
	}
	return binaryPath
}

// runUnderAddressSpaceLimitV1 runs a binary with the address space capped, so a
// program that never releases runs out of room where the same program with its
// releases does not.
func runUnderAddressSpaceLimitV1(binaryPath string, kilobytes int) error {
	return exec.Command(
		"sh",
		"-c",
		fmt.Sprintf("ulimit -v %d; exec %s", kilobytes, binaryPath),
	).Run()
}

// An allocation moved into an aggregate field must still be released when the
// field is dropped. Exit status alone cannot tell a release from a leak, so the
// program is run with its address space capped below what the same program
// needs when nothing is released: the reference build proves the cap binds.
func checkPriorAggregateOwnedSliceDropReleasesNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const rounds = 8
	const addressSpaceKB = 1000000
	leaking := buildAggregateReleaseProgramV1(
		t,
		aggregateReleaseRoundsV1(rounds, "none"),
	)
	if err := runUnderAddressSpaceLimitV1(leaking, addressSpaceKB); err == nil {
		t.Skipf(
			"address space cap %d KB does not bind: %d retained rounds still fit",
			addressSpaceKB,
			rounds,
		)
	}
	for _, release := range []string{"fields", "whole"} {
		t.Run(release, func(t *testing.T) {
			releasing := buildAggregateReleaseProgramV1(
				t,
				aggregateReleaseRoundsV1(rounds, release),
			)
			if err := runUnderAddressSpaceLimitV1(releasing, addressSpaceKB); err != nil {
				t.Fatalf(
					"drop by %s did not release: %v (%d rounds under %d KB)",
					release,
					err,
					rounds,
					addressSpaceKB,
				)
			}
		})
	}
}

// The canonical aggregate release shape must also produce the right answers,
// not merely free memory: a field that was not dropped stays readable and the
// cleanup frame still owns it.
func checkPriorAggregateOwnedSliceReleaseShapesRunNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateReleaseTypesV1 +
		"func main() -> Int\nuses alloc, mem:\n" +
		"    let first: []u8 = core.make_u8(19)\n" +
		"    let second: []u8 = core.make_u8(37)\n"
	for name, tail := range map[string]string{
		"drop-both-fields": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"drop-fields-in-reverse": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.second)\n    drop(pair.first)\n    return 0\n",
		"drop-one-field-cleanup-the-other": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.first)\n    return pair.second.len - 37\n",
		"drop-through-the-source-local": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(first)\n    drop(pair.second)\n    return 0\n",
		"cleanup-owns-every-field": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    return pair.first.len + pair.second.len - 56\n",
		"two-aggregates-share-both-sources": "    let a: Pair = Pair(first: first, second: second)\n" +
			"    let b: Pair = Pair(first: first, second: second)\n" +
			"    drop(a.first)\n    drop(b.second)\n" +
			"    return 0\n",
		"mutable-aggregate-without-a-write": "    var pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"whole-aggregate-drop": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair)\n    return 0\n",
		"whole-aggregate-drop-of-a-mutable-local": "    var pair: Pair = " +
			"Pair(first: first, second: second)\n" +
			"    drop(pair)\n    return 0\n",
		"whole-drop-leaves-the-other-aggregate-to-cleanup": "    let a: Pair = " +
			"Pair(first: first, second: second)\n" +
			"    let b: Pair = Pair(first: first, second: second)\n" +
			"    drop(a)\n    return 0\n",
		"whole-drop-of-a-partly-scalar-aggregate": "    let box: Mixed = " +
			"Mixed(bytes: first, count: 7)\n" +
			"    drop(box)\n    return second.len - 37\n",
		"whole-drop-of-three-fields": "    let third: []u8 = core.make_u8(5)\n" +
			"    let trio: Trio = Trio(a: first, b: second, c: third)\n" +
			"    drop(trio)\n    return 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath := buildAggregateReleaseProgramV1(t, head+tail)
			if output, err := testkit.NativeCombinedOutput(binaryPath); err != nil {
				t.Fatalf("native run: %v\n%s", err, output)
			}
		})
	}
}

// The semantic predicate that lifts the aggregate transfer quarantine is a
// syntactic approximation of what lowering can plan, so the two can disagree at
// the boundary. One disagreement is benign: the predicate declines and the
// function keeps the documented `release lifecycle unsupported` quarantine. The
// other is a compiler defect: the predicate lifts the quarantine and a later
// stage rejects the same function with an internal consistency error. This test
// admits the first and fails on the second.
func checkPriorAggregateOwnedSliceReleaseBoundaryShapesNeverDisagree(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateReleaseTypesV1 +
		"func main() -> Int\nuses alloc, mem:\n" +
		"    let first: []u8 = core.make_u8(19)\n" +
		"    let second: []u8 = core.make_u8(37)\n"
	for name, tail := range map[string]string{
		"whole-drop-of-a-nested-aggregate": "    let tail: []u8 = core.make_u8(5)\n" +
			"    let pair: Pair = Pair(first: first, second: second)\n" +
			"    let nest: Nest = Nest(inner: pair, tail: tail)\n" +
			"    drop(nest)\n    return 0\n",
		"field-written-after-construction": "    var pair: Pair = Pair(first: first, second: second)\n" +
			"    pair.first = core.make_u8(11)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"field-built-from-a-call": "    let pair: Pair = " +
			"Pair(first: core.make_u8(19), second: second)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"nested-aggregate": "    let tail: []u8 = core.make_u8(5)\n" +
			"    let pair: Pair = Pair(first: first, second: second)\n" +
			"    let nest: Nest = Nest(inner: pair, tail: tail)\n" +
			"    drop(nest.tail)\n    return 0\n",
		"aggregate-moved-into-an-option": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    let maybe: Pair? = pair\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"branch-around-the-drops": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    if first.len > 0:\n" +
			"        drop(pair.first)\n        drop(pair.second)\n        return 0\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 1\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "boundary.tetra")
			binaryPath := filepath.Join(dir, "boundary")
			if err := os.WriteFile(sourcePath, []byte(head+tail), 0o644); err != nil {
				t.Fatalf("write source: %v", err)
			}
			_, err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				binaryPath,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			if err == nil {
				if output, runErr := testkit.NativeCombinedOutput(binaryPath); runErr != nil {
					t.Fatalf("native run: %v\n%s", runErr, output)
				}
				return
			}
			if !strings.Contains(err.Error(), "release lifecycle unsupported") {
				t.Fatalf("want documented quarantine or a build, got: %v", err)
			}
		})
	}
}

// Two shapes land here together, because both are about an owned allocation
// that a struct carries and neither frame is confused about who owns it.
//
// The first is an element store into an owned local before the struct takes
// it: `words[0] = 7` writes through the binding, it does not write over it, so
// the allocation the plan bound is the same one before and after.
//
// The second is a pass-through: a function packs owned allocation slices it
// was handed into a struct and returns it. Nothing is born in that frame, so
// nothing in it is released, and the struct carries the caller's own
// allocation back to the caller.
//
// The boundary these pin is a measured one. An allocation born in the callee
// and returned inside a struct is freed at the return and the caller reads
// freed memory -- reproduced as a segmentation fault on linux-x64. The
// refusal table below keeps that shape quarantined.

const aggregateParameterTransferSourceV1 = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    let box: Box = pack(words, 2)
    return box.words[0] + box.words[1] - 42
`

const aggregateElementStoreSourceV1 = `
struct Box:
    words: []i32
    count: Int

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    let box: Box = Box(words: words, count: 2)
    return box.words[0] + box.words[1] - 42
`

// An element store into an owned local, then the struct that takes it, then a
// read back through the struct's field. A non-zero exit means a read did not
// observe its own write.
func checkPriorAggregateElementStoreBeforeConstructionRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-element-store",
		aggregateElementStoreSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The pass-through, end to end. The caller allocates and writes, the callee
// packs and returns, and the caller reads its own bytes back through the
// struct the callee built.
func checkPriorAggregateParameterTransferRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-transfer",
		aggregateParameterTransferSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func checkPriorAggregateParameterTransferValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateParameterTransferSourceV1,
		"- 42",
		"- 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-transfer-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// The shapes that stay behind the aggregate transfer quarantine. Each is a
// release this carve-out has not proved, and the compiler must say so rather
// than emit the program.
//
// One row left this table: an allocation born in the callee, bound to a local
// and returned inside the struct. That is the aggregate escape, and it is
// admitted and measured in aggregate_escape_v1_test.go. The birth written
// straight into the literal, immediately below, is still refused -- the
// cleanup plan records the escape by retiring the owner a field names, and a
// call standing in the field position has no owner to retire.

// Exit status cannot tell a release from a leak. This runs the receiving shape
// two million times with a 4 KB allocation each pass -- 8.2 GB if nothing is
// freed -- under an address-space cap well below that. The reference build
// proves the cap binds.
func checkPriorAggregateParameterTransferReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    words[0] = n
    let box: Box = pack(words, 1)
    return box.words[0]

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step(1)
        i = i + 1
    return total - {{SOAK_ROUNDS}}
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-transfer-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// A parameter is a hand-off source too: the frame received the allocation
// owned, so it may pass it into the struct a call returns. This is the shape
// lib.slices.score is written in.
func checkPriorAggregateParameterHandOffFromAParameterRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func score(words: []i32) -> Int:
    let box: Box = pack(words, 2)
    return box.words[0] + box.words[1]

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    return score(words) - 42
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-hand-off",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
	wrong := strings.Replace(source, "- 42", "- 41", 1)
	wrongPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-hand-off-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build wrong: %v", err)
	}
	if err := exec.Command(wrongPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// The two lanes must agree on every shape this slice touches: what the
// canonical release lowering now emits has to behave exactly like the default
// stack-and-region lowering of the same program.
func checkPriorAggregateParameterTransferLanesNeverDisagreeV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for index, source := range []string{
		aggregateElementStoreSourceV1,
		aggregateParameterTransferSourceV1,
	} {
		t.Run(fmt.Sprintf("shape_%d", index), func(t *testing.T) {
			v2Path, err := buildBlockLocalSource(
				t,
				fmt.Sprintf("aggregate-lane-v2-%d", index),
				source,
			)
			if err != nil {
				t.Fatalf("build v2: %v", err)
			}
			defaultPath, err := buildDefaultLaneSourceV1(
				t,
				fmt.Sprintf("aggregate-lane-default-%d", index),
				source,
			)
			if err != nil {
				t.Fatalf("build default: %v", err)
			}
			v2Code := aggregateExitCodeV1(v2Path)
			defaultCode := aggregateExitCodeV1(defaultPath)
			if v2Code != defaultCode {
				t.Fatalf(
					"exit codes differ: v2=%d default=%d",
					v2Code,
					defaultCode,
				)
			}
		})
	}
}

// buildDefaultLaneSourceV1 compiles one program on the default lane -- stack
// lowering, regions and the small heap -- so a shape can be compared against
// the canonical release lane that this slice widened.
func buildDefaultLaneSourceV1(
	t *testing.T,
	name, source string,
) (string, error) {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, name+".tetra")
	binaryPath := filepath.Join(dir, name)
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	)
	return binaryPath, err
}

// aggregateExitCodeV1 runs a built program and reports the exit status a shell
// would see. A signal is reported as 128+signal, the way a shell reports it, so
// a segfault on one lane never reads as an ordinary non-zero exit.
func aggregateExitCodeV1(binaryPath string) int {
	err := testkit.RunNative(binaryPath)
	if err == nil {
		return 0
	}
	exitErr, isExit := err.(*exec.ExitError)
	if !isExit {
		return -1
	}
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	if !ok {
		return exitErr.ExitCode()
	}
	if status.Signaled() {
		return 128 + int(status.Signal())
	}
	return status.ExitStatus()
}

// The counting producer: lib.core.collections.hash_map_from_slices is this
// pass-through with a loop that counts its source in front of it. Iterating a
// source reads it and cannot move it, so the sources are still the frame's to
// hand over when the literal takes them.
const aggregateCountingProducerSourceV1 = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    for word in words:
        count = count + 1
    return Box(words: words, count: count)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    let box: Box = pack(words)
    return box.words[0] + box.words[1] + box.count - 46
`

// End to end: the caller allocates and writes, the producer counts and packs,
// and the caller reads its own bytes back plus the count the loop produced.
func checkPriorAggregateCountingProducerRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-counting-producer",
		aggregateCountingProducerSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func checkPriorAggregateCountingProducerValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateCountingProducerSourceV1,
		"- 46",
		"- 45",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-counting-producer-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million passes, each
// allocating 4096 bytes plus one -- 8.2 GB if nothing is freed -- with the
// counting loop reading one of the two sources on every pass. The second
// source is one byte long so the loop stays cheap; the point is that it reads
// a source at all.
func checkPriorAggregateCountingProducerReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box:
    words: []i32
    tags: []u8
    count: Int

func pack(words: []i32, tags: []u8) -> Box
uses mem:
    var count: Int = 0
    for tag in tags:
        count = count + 1
    return Box(words: words, tags: tags, count: count)

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    var tags: []u8 = core.make_u8(1)
    words[0] = n
    let box: Box = pack(words, tags)
    return box.words[0] + box.count - 1

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step(1)
        i = i + 1
    return total - {{SOAK_ROUNDS}}
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-counting-producer-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The eighteenth slice: a call moves an argument only when the callee's
// parameter says `consume`. Everything below follows from that one fact.
//
// `pack` does not consume `words`, so the owner is still this frame's after
// the hand-off and may be read, written and handed over a second time. The two
// structs that come back name one allocation between them, and the frame still
// holds the single release for it. `word_at` is the other half: a frame that
// receives an aggregate by value and only reads it -- the shape the
// seventeenth slice cleared, which until now nothing could call, because every
// admitted caller shape refused to pass an aggregate anywhere.
const nonConsumingHandOffSourceV1 = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func word_at(box: Box, index: Int) -> i32:
    return box.words[index]

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    let first: Box = pack(words, 1)
    let second: Box = pack(words, 2)
    return first.words[0] + words[0] + word_at(second, 0) + second.count - 62
`

// End to end: three readings of one allocation -- through the first struct,
// through the still-live owner, and through a reader frame handed the second
// struct -- plus the count that reader's caller kept.
func checkPriorNonConsumingHandOffRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-consuming-hand-off",
		nonConsumingHandOffSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func checkPriorNonConsumingHandOffValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonConsumingHandOffSourceV1,
		"- 62",
		"- 61",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-consuming-hand-off-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a double free, and neither can tell
// either from a leak. Two million passes, each allocating 4096 bytes and
// handing that one allocation to two calls -- 8.2 GB if nothing is freed, and
// a crash if the second hand-off made a second claim on it.
func checkPriorNonConsumingHandOffReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func total(box: Box) -> Int:
    return box.count

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    words[0] = n
    let first: Box = pack(words, 1)
    let second: Box = pack(words, 2)
    return first.words[0] + words[0] + total(second) + second.count - 6

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-consuming-hand-off-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// lib.core.text.buffer_init: the transferred parameter fills the owned field
// and its length fills a scalar one beside it.
//
//	func buffer_init(storage: []u8) -> TextBuffer:
//	    return TextBuffer(bytes: storage, len: 0, capacity: storage.len)
//
// The read copies an i32 out of the slice header. It aliases nothing, so the
// parameter still has exactly one claim-carrying use -- the field it fills --
// and the caller is still the one frame holding the release.
const transferredLengthSourceV1 = `
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

func buffer_init(storage: []u8) -> Buffer:
    return Buffer(bytes: storage, len: 0, capacity: storage.len)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(8)
    raw[0] = 34
    let buf: Buffer = buffer_init(raw)
    return buf.bytes[0] + buf.capacity - 42
`

// End to end: the caller allocates, the transfer frame reads the length and
// packs, and the caller reads both the byte it wrote and the length it never
// passed in.
func checkPriorTransferredLengthRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"transferred-length",
		transferredLengthSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong length would change it.
func checkPriorTransferredLengthValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		transferredLengthSourceV1,
		"core.make_u8(8)",
		"core.make_u8(9)",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"transferred-length-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong capacity still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million transfers of a
// 4 KB allocation -- 8.2 GB if none of them is freed -- under an
// address-space cap well below that, with the reference build proving the cap
// binds.
func checkPriorTransferredLengthReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

func buffer_init(storage: []u8) -> Buffer:
    return Buffer(bytes: storage, len: 0, capacity: storage.len)

func step() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 42
    let buf: Buffer = buffer_init(raw)
    return buf.bytes[0] + buf.capacity - 4138

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"transferred-length-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The twentieth slice: an owner aliased into a struct field, read back through
// that field, with loops and a branch between the birth and the exits.
//
// Until now the aggregate proof admitted only straight-line bodies, so a
// single `while` was enough to keep this program on the default lane. The
// relaxation is narrow on purpose. Nothing inside a branch or a loop may
// change what the frame owns -- no allocation born there, no explicit drop,
// no rebinding -- and with control flow present the struct may be read only as
// `agg.field[i]`, because PLIR's cleanup-only verifier, which then has to
// prove the same function, reads operations and can follow an element load
// through a field and nothing finer.
//
// The release itself is planned, not written: there is no `drop` in any of
// these programs. What the plan must do is retire the one allocation once at
// each of the two exits, and the soak below is what measures that.

// aggregateAliasControlFlowSourceV1 is
// examples/microservices/memory/slices/memory_slice_struct_loop_service.tetra,
// the corpus row this slice cleared, written out here so the value assertion
// can be moved.
const aggregateAliasControlFlowSourceV1 = `
struct Window:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    var i: Int = 0
    while i < 4:
        raw[i] = i + 9
        i = i + 1
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 4:
        total = total + window.bytes[j]
        j = j + 1
    if total == 42:
        return 0
    return total
`

// End to end: the loop fills the allocation, the struct takes it, the second
// loop reads every byte back through the field, and the branch picks the exit.
func checkPriorAggregateAliasAcrossControlFlowRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-alias-control-flow",
		aggregateAliasControlFlowSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected total takes the other arm of the branch, which returns
// the sum the loop actually computed.
func checkPriorAggregateAliasAcrossControlFlowValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateAliasControlFlowSourceV1,
		"total == 42",
		"total == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-alias-control-flow-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a planned release from a leak, and neither can tell
// either from a double free. Two million passes, each allocating 4096 bytes
// and handing it to a struct -- 8.2 GB if the plan never fires -- under an
// address-space cap far below that, with the 1 GB reference cap proving the
// 4 GB result means something.
func checkPriorAggregateAliasAcrossControlFlowReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Window:
    bytes: []u8

func step(n: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    var i: Int = 0
    while i < 4:
        raw[i] = i + 9
        i = i + 1
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 4:
        total = total + window.bytes[j]
        j = j + 1
    if total == 42:
        return 0
    return total

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-alias-control-flow-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The boundary, kept end to end: with control flow in the body the struct may
// be read only one element at a time. A bare field read is wider than that and
// the two proofs would no longer agree, so the shape stays quarantined -- and
// the diagnostic still names the aggregate transfer it was always behind.

// The transfer proof's producing frame, at the size the corpus actually
// writes it: the struct bound to a local, a scalar written into one of its own
// fields on every giving-up path, a header zeroed inside the allocation it
// carries, and the local handed to a borrowing helper on the way.
//
// `lib.core.text.model_init(bytes: []u8, words: []i32, ...) -> TextModel` is
// the corpus site, and 24 rows stopped there. The frame allocates nothing: the
// two slices were born in the caller, so this frame never held a release for
// either and has none to skip. What it writes lands inside allocations the
// caller already owns, and the struct carries both of them out on the return.
//
// What this file measures is the other end of that: the caller receiving a
// struct with two owned fields releases both, exactly once each, with the
// writes this frame made still visible.
const aggregateTransferModelSourceV1 = `
struct Model:
    bytes: []u8
    words: []i32
    capacity: Int
    limit: Int

func header_words() -> Int:
    return 4

func line_base(model: borrow Model) -> Int:
    return 1

func model_init(bytes: []u8, words: []i32, capacity: Int, limit: Int) -> Model
uses mem:
    var model: Model = Model(
        bytes: bytes,
        words: words,
        capacity: capacity,
        limit: limit,
    )
    if capacity <= 0 || limit <= 0:
        model.capacity = -1
        return model
    if header_words() > words.len:
        model.capacity = -1
        return model
    var i: Int = 0
    while i < header_words():
        model.words[i] = 0
        i = i + 1
    model.words[0] = 7
    model.words[line_base(model)] = 35
    return model

func step() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(1024)
    var slots: []i32 = core.make_i32(1024)
    let model: Model = model_init(raw, slots, 1024, 8)
    return model.words[0] + model.words[1] + model.capacity - 1066
`

const aggregateTransferModelMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the loop store, the two direct element stores and the scalar
// field all have to survive the transfer, or the total is wrong and the exit
// code is non-zero.
func checkPriorAggregateTransferModelRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-transfer-model",
		aggregateTransferModelSourceV1+aggregateTransferModelMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorAggregateTransferModelValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateTransferModelSourceV1+aggregateTransferModelMainV1,
		"- 1066",
		"- 1067",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-transfer-model-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak, and this frame hands out two
// allocations at once. Two million rounds allocate 1 KB and 4 KB each -- 10 GB
// if either is missed -- under an address-space cap well below that. The
// reference build proves the cap binds.
func checkPriorAggregateTransferModelReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := aggregateTransferModelSourceV1 + soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-transfer-model-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The constructor: clamp the argument, allocate on the path that always runs,
// pack the result and hand it out at the one exit.
//
// `lib.core.block.tree_init(capacity: Int) -> BlockTree` is the corpus site,
// and 19 rows stopped there. Its `if safe_capacity < 0` is the whole reason:
// the escape proof read any control flow as a reason to quarantine, although
// the branch it refused holds neither the birth nor the exit. What this
// program pins is that the accounting still adds up when the branch is there
// -- one allocation, made once whichever way the guard went, freed by the
// caller that received it and by nobody here.
//
// The two calls inside the struct literal are the other half. `node_stride`
// stands between the allocation and the hand-off, and PLIR's window check
// refuses a call there for fear of an unwind. This frame declares no throws
// type, so the language will not let it hold a call that can unwind: a bare
// call to a throwing function is refused with "requires try", and `try` itself
// with "only allowed in throwing functions". Both measured at the call site.
const branchGuardAggregateEscapeSourceV1 = `
struct Tree:
    storage: []i32
    len: Int
    capacity: Int

func node_stride() -> Int:
    return 4

func tree_init(capacity: Int) -> Tree
uses alloc, mem:
    var safe: Int = capacity
    if safe < 0:
        safe = 0
    let storage: []i32 = core.make_i32(safe * node_stride())
    return Tree(storage: storage, len: 0, capacity: safe)

func step() -> Int
uses alloc, mem:
    let tree: Tree = tree_init(256)
    return tree.capacity + tree.storage.len - 1280

func step_clamped() -> Int
uses alloc, mem:
    let tree: Tree = tree_init(0 - 8)
    return tree.capacity + tree.storage.len
`

const branchGuardAggregateEscapeMainV1 = `
func main() -> Int
uses alloc, mem:
    return step() + step_clamped()
`

// End to end, both ways through the guard: 256 gives 256 nodes of 4 words, and
// a negative capacity gives an empty allocation rather than a negative one.
func checkPriorBranchGuardAggregateEscapeRunsNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"branch-guard-aggregate-escape",
		branchGuardAggregateEscapeSourceV1+
			branchGuardAggregateEscapeMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorBranchGuardAggregateEscapeValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		branchGuardAggregateEscapeSourceV1+
			branchGuardAggregateEscapeMainV1,
		"- 1280",
		"- 1281",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"branch-guard-aggregate-escape-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak, and it cannot tell one
// release from two either. Two million rounds allocate 4 KB each -- 8 GB if
// the allocation handed out of the guarded frame is never freed -- under an
// address-space cap well below that, and a second claimant would abort.
func checkPriorBranchGuardAggregateEscapeReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := branchGuardAggregateEscapeSourceV1 + soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"branch-guard-aggregate-escape-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// A frame handed an aggregate it does not own, writing through it, with a
// second struct beside it that carries no allocation at all and is written
// through too.
//
// `lib.core.text.insert_bytes(buf: inout TextBuffer, cursor: inout TextCursor,
// bytes: borrow []u8)` is the corpus site, and the 24 rows that stopped at
// `editable_text_input` land here next. `cursor.byte_index = idx + bytes.len`
// copies a scalar into a struct whose fields are all scalars, so it creates no
// allocation, strands none and moves none -- but the frame is marked all the
// same, because it hands the aggregate to `clamp_index`.
//
// What this file measures is that admitting that store left the release plan
// empty: the caller's one allocation is released once, and the cursor never
// had one to release.
const nonOwningAggregateCursorSourceV1 = `
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

struct Cursor:
    at: Int

func make_buffer() -> Buffer
uses alloc, mem:
    var storage: []u8 = core.make_u8(4096)
    return Buffer(bytes: storage, len: 0, capacity: 4096)

func clamp(buf: borrow Buffer, index: Int) -> Int:
    if index > buf.len:
        return buf.len
    return index

func insert(buf: inout Buffer, cursor: inout Cursor, value: u8) -> Int
uses mem:
    let idx: Int = clamp(buf, cursor.at)
    if idx < 0 || idx >= buf.capacity:
        return -1
    buf.bytes[idx] = value
    buf.len = buf.len + 1
    cursor.at = idx + 1
    return 0

func run(buf: inout Buffer, value: u8) -> Int
uses mem:
    var cursor: Cursor = Cursor(at: 0)
    let rc: Int = insert(buf, cursor, value)
    return rc + cursor.at

func step() -> Int
uses alloc, mem:
    var buf: Buffer = make_buffer()
    let rc: Int = run(buf, 42)
    return rc + buf.bytes[0] - 43
`

const nonOwningAggregateCursorMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the store through the aggregate and the store through the
// cursor both have to land where the caller can see them, or the total is
// wrong and the exit code is non-zero.
func checkPriorNonOwningAggregateCursorRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-cursor",
		nonOwningAggregateCursorSourceV1+nonOwningAggregateCursorMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorNonOwningAggregateCursorValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateCursorSourceV1+nonOwningAggregateCursorMainV1,
		"- 43",
		"- 44",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-cursor-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million rounds allocate
// 4 KB each -- 8 GB if nothing is freed -- under an address-space cap well
// below that. The reference build proves the cap binds.
func checkPriorNonOwningAggregateCursorReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateCursorSourceV1 + soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-cursor-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The nineteenth slice: a frame handed an aggregate it does not own, which
// stores scalars through it. `lib.core.assets.asset_declare(store: inout
// AssetStore, ...)` is the shape in the tree, and `put` below is it in
// miniature -- a borrowed hand-off to a reader, then an element store and a
// field store.
//
// What was measured before the slice: the frame was marked `aggregate
// transfer` solely by the `find(store, value)` argument, because the signature
// rule never marks an `inout` parameter. Delete that one call and the same
// writing frame already built. So the only thing standing between this shape
// and the canonical lane was the refusal of the two stores.
//
// Why the stores are safe is the whole argument, and it is a counting one:
// neither store creates an allocation, neither strands one, and neither moves
// one. The element type of an admitted slice field is always scalar, so what
// lands there is a copy. The frame's release plan is empty before and after,
// and an empty plan is canonical by construction.
const nonOwningMutatingFrameSourceV1 = `
struct Store:
    words: []i32
    count: Int

func pack(words: []i32) -> Store:
    return Store(words: words, count: 0)

func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

func put(store: inout Store, value: i32) -> Int:
    let existing: Int = find(store, value)
    if existing >= 0:
        return existing
    store.words[store.count] = value
    store.count = store.count + 1
    return store.count

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var store: Store = pack(words)
    let first: Int = put(store, 7)
    let again: Int = put(store, 7)
    return store.words[0] + store.count + first + again - 9
`

// End to end: the first call stores through the aggregate and reports the new
// count, the second finds what the first wrote and stores nothing, and the
// caller reads both fields back afterwards. A wrong byte anywhere in that
// chain moves the total.
func checkPriorNonOwningMutatingFrameRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-mutating-frame",
		nonOwningMutatingFrameSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func checkPriorNonOwningMutatingFrameValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningMutatingFrameSourceV1,
		"- 9",
		"- 8",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-mutating-frame-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a double free, and neither can tell
// either from a leak. Two million passes, each allocating 4096 bytes, handing
// it to a reader and writing through it twice -- 8.2 GB if the allocation the
// stores land in is never freed, and a crash if a store made a second claim
// on it.
func checkPriorNonOwningMutatingFrameReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := soakSourceV19(`
struct Store:
    words: []i32
    count: Int

func pack(words: []i32) -> Store:
    return Store(words: words, count: 0)

func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

func put(store: inout Store, value: i32) -> Int:
    let existing: Int = find(store, value)
    if existing >= 0:
        return existing
    store.words[store.count] = value
    store.count = store.count + 1
    return store.count

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    var store: Store = pack(words)
    let first: Int = put(store, 7)
    let again: Int = put(store, 7)
    return store.words[0] + store.count + first + again - 9

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < {{SOAK_ROUNDS}}:
        acc = acc + step(1)
        i = i + 1
    return acc
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-mutating-frame-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// The store this slice did not admit, kept refused end to end. Overwriting a
// field that carries an allocation strands the one the field held and adopts
// another in its place, which is the frame deciding what the struct owns --
// the one thing a frame that owns nothing never does.

// The same non-owning frame as the returned view, with the struct packed one
// call down instead of here.
//
// `lib.core.scene.asset_at(arena: borrow SceneArena, value: AssetRef,
// hash_words: inout []i32) -> AssetProps` is the corpus site: it writes eight
// words through the lent slice and ends at `asset_props(..., hash_words,
// ...)`, reaching the same producer through `asset_props_empty` on its two
// early exits. 23 corpus rows stopped there.
//
// Nothing in the chain owns the allocation. The producer cannot mint one --
// it does not declare `alloc`, and Tetra propagates that effect through calls
// -- and it takes the slice `inout`, so what it packs is what it was lent.
// The struct that comes back is a second name for the caller's allocation,
// exactly as it was when this frame built the struct itself, so no frame here
// plans a release and the caller's is unchanged.
const nonOwningAggregateProducerSourceV1 = `
struct Props:
    hash_words: []i32
    kind: Int

func props_word_count() -> Int:
    return 8

func asset_props(kind: Int, hash_words: inout []i32) -> Props:
    return Props(hash_words: hash_words, kind: kind)

func asset_props_empty(hash_words: inout []i32) -> Props:
    return asset_props(0, hash_words)

func asset_at(hash_words: inout []i32, kind: Int) -> Props
uses mem:
    if kind <= 0:
        return asset_props_empty(hash_words)
    if hash_words.len < props_word_count():
        return asset_props_empty(hash_words)
    var i: Int = 0
    while i < props_word_count():
        hash_words[i] = kind + i
        i = i + 1
    return asset_props(kind, hash_words)

func read_props(props: Props, index: Int) -> Int:
    if index < 0 || index >= props.hash_words.len:
        return 0
    return props.hash_words[index]

func step() -> Int
uses alloc, mem:
    var raw: []i32 = core.make_i32(1024)
    let props: Props = asset_at(raw, 5)
    return read_props(props, 0) + read_props(props, 7) +
        props.kind + raw[3] - 30
`

const nonOwningAggregateProducerMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the writes made here have to be visible through the struct the
// producer packed and through the caller's own binding, or the total is wrong
// and the exit code is non-zero.
func checkPriorNonOwningAggregateProducerRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-producer",
		nonOwningAggregateProducerSourceV1+
			nonOwningAggregateProducerMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorNonOwningAggregateProducerValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateProducerSourceV1+
			nonOwningAggregateProducerMainV1,
		"- 30",
		"- 31",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-producer-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak, and it cannot tell one
// release from two either. Two million rounds allocate 4 KB each -- 8 GB if
// the packed struct's field is never freed -- under an address-space cap well
// below that, and a second claimant on the same allocation would abort.
func checkPriorNonOwningAggregateProducerReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateProducerSourceV1 + soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-producer-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// A frame handed a slice it does not own, which writes scalars through it and
// ends by naming it inside the struct it returns.
//
// `lib.core.scene.layout_constraints(values: inout []i32, ...) ->
// LayoutConstraints` is the corpus site and the whole shape: 43 scalar words
// written through the `inout` slice, then `LayoutConstraints(values: values)`.
// 23 corpus rows stopped there, and the same slice cleared them all.
//
// The returned struct is a second *name* for the caller's allocation: `ptr`
// and `len` are copied into its field and the allocation stays exactly where
// the caller left it. The producing frame therefore has no release to plan,
// and the caller's is unchanged -- which is what a leak measurement can see
// and an exit code cannot. `borrow` never reaches this shape: the checker
// refuses it outright with "aggregate ... contains borrowed slice field ...
// that cannot escape through owned return", measured on linux-x64.
const nonOwningAggregateResultSourceV1 = `
struct Props:
    values: []i32

func props_word_count() -> Int:
    return 8

func make_props(values: inout []i32, seed: Int) -> Props
uses mem:
    if values.len < props_word_count():
        return Props(values: values)
    var i: Int = 0
    while i < props_word_count():
        values[i] = seed + i
        i = i + 1
    return Props(values: values)

func read_props(props: Props, index: Int) -> Int:
    if index < 0 || index >= props.values.len:
        return 0
    return props.values[index]

func step() -> Int
uses alloc, mem:
    var raw: []i32 = core.make_i32(1024)
    let props: Props = make_props(raw, 5)
    return read_props(props, 0) + read_props(props, 7) + raw[3] - 25
`

const nonOwningAggregateResultMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the writes made through the `inout` slice have to be visible
// both through the returned view and through the caller's own binding, or the
// total is wrong and the exit code is non-zero.
func checkPriorNonOwningAggregateResultRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-result",
		nonOwningAggregateResultSourceV1+nonOwningAggregateResultMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorNonOwningAggregateResultValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateResultSourceV1+nonOwningAggregateResultMainV1,
		"- 25",
		"- 26",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-result-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak, and it cannot tell one
// release from two either. Two million rounds allocate 4 KB each -- 8 GB if
// the view's field is never freed -- under an address-space cap well below
// that, and a second claimant on the same allocation would abort instead.
func checkPriorNonOwningAggregateResultReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateResultSourceV1 + soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-result-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// A frame handed an aggregate it does not own, and a borrowed slice beside it
// that it writes the answer into.
//
// `lib.core.text.font_pack_append_ready_handle(table: borrow FontPackTable,
// pack: Int, out_handles: inout []i32, out_index: Int)` is the corpus site,
// and 24 rows stopped there. The frame acquires nothing: it reads the
// aggregate, asks a borrowing helper, and stores a scalar into a slice the
// caller owns. An empty release plan is canonical by construction, which is
// the whole of the carve-out -- what this file measures is that the plan
// really is empty on both sides, so the caller's two allocations are released
// once each and neither is released here as well.
const nonOwningAggregateSliceSourceV1 = `
struct Table:
    words: []i32

func make_table() -> Table
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    words[1] = 42
    return Table(words: words)

func lookup(table: borrow Table, key: Int) -> Int
uses mem:
    if key < 0 || key >= table.words.len:
        return 0
    return table.words[key]

func append_ready(
    table: borrow Table,
    key: Int,
    out_handles: inout []i32,
    out_index: Int
) -> Int
uses mem:
    if out_index < 0 || out_index >= out_handles.len:
        return -1
    let handle: Int = lookup(table, key)
    if handle <= 0:
        return -2
    out_handles[out_index] = handle
    return 0

func step() -> Int
uses alloc, mem:
    var sink: []i32 = core.make_i32(1024)
    let table: Table = make_table()
    let rc: Int = append_ready(table, 1, sink, 0)
    return rc + sink[0] - 42
`

const nonOwningAggregateSliceMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the caller allocates both, the frame writes through the
// borrowed slice, and the caller reads its own allocation back. A non-zero
// exit means the store did not land where the caller could see it.
func checkPriorNonOwningAggregateSliceRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-slice",
		nonOwningAggregateSliceSourceV1+nonOwningAggregateSliceMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorNonOwningAggregateSliceValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateSliceSourceV1+nonOwningAggregateSliceMainV1,
		"- 42",
		"- 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-slice-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million rounds allocate
// 4 KB twice each -- 16 GB if nothing is freed -- under an address-space cap
// well below that. The reference build proves the cap binds.
func checkPriorNonOwningAggregateSliceReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateSliceSourceV1 + soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-slice-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

// A frame handed an aggregate it does not own, which re-wraps that
// aggregate's owned field into a local struct, lends the local to a helper
// that writes through it, and reads the result back into the caller's
// aggregate.
//
// `lib.core.text.editable_text_input(editable: inout EditableText, bytes:
// borrow []u8)` is the corpus site, and 24 rows stopped there. The local names
// the caller's allocation a second time: nothing is allocated here, nothing
// moves, and when the frame ends the name goes away while the allocation stays
// exactly where the caller left it. The release plan is still empty.
//
// What this file measures is that the second name really is only a name --
// that the write through it lands where the caller can see it, and that the
// caller's allocation is released once and not twice.
const nonOwningAggregateViewSourceV1 = `
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

struct Editable:
    bytes: []u8
    len: Int
    capacity: Int
    caret: Int

func make_editable() -> Editable
uses alloc, mem:
    var storage: []u8 = core.make_u8(4096)
    return Editable(bytes: storage, len: 0, capacity: 4096, caret: 0)

func push(buf: inout Buffer, at: Int, value: u8) -> Int
uses mem:
    if at < 0 || at >= buf.bytes.len:
        return -1
    buf.bytes[at] = value
    buf.len = buf.len + 1
    return 0

func editable_input(editable: inout Editable, value: u8) -> Int
uses mem:
    var buf: Buffer = Buffer(
        bytes: editable.bytes,
        len: editable.len,
        capacity: editable.capacity,
    )
    let rc: Int = push(buf, editable.caret, value)
    editable.len = buf.len
    editable.caret = editable.caret + 1
    return rc

func step() -> Int
uses alloc, mem:
    var editable: Editable = make_editable()
    let rc: Int = editable_input(editable, 42)
    return rc + editable.bytes[0] + editable.len - 43
`

const nonOwningAggregateViewMainV1 = `
func main() -> Int
uses alloc, mem:
    return step()
`

// End to end: the caller allocates, the frame writes through a local view of
// the caller's field, and the caller reads its own allocation back. A non-zero
// exit means the store did not land where the caller could see it, which is
// what a view that quietly copied the allocation would look like.
func checkPriorNonOwningAggregateViewRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-view",
		nonOwningAggregateViewSourceV1+nonOwningAggregateViewMainV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong value would change it.
func checkPriorNonOwningAggregateViewValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonOwningAggregateViewSourceV1+nonOwningAggregateViewMainV1,
		"- 43",
		"- 44",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-view-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := testkit.RunNative(binaryPath); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million rounds allocate
// 4 KB each -- 8 GB if nothing is freed -- under an address-space cap well
// below that. The reference build proves the cap binds.
func checkPriorNonOwningAggregateViewReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := nonOwningAggregateViewSourceV1 + soakSourceV19(`
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < {{SOAK_ROUNDS}}:
        total = total + step()
        i = i + 1
    return total
`)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-owning-aggregate-view-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Reclaim compiler memory here. Measure the native executable
	// from a separate fresh process.
	debug.FreeOSMemory()
	maxResidentKB := soakResidentLimitV19(64 * 1024)
	runTieredSoakRSSV19(t, t.Name(), binaryPath, soakVirtualLimitV19(4000000), maxResidentKB)
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB reference cap did not bind")
	}
}

func TestAggregateRuntimeRegressionShapesV1(t *testing.T) {
	// Every row is a parallel soak leaf; see parallel_slots_v13_test.go.
	t.Parallel()
	for _, test := range []struct {
		name string
		run  func(*testing.T)
	}{
		{
			name: "AggregateBranchingPassThroughRunsNatively",
			run:  checkPriorAggregateBranchingPassThroughRunsNatively,
		},
		{
			name: "AggregateBranchingPassThroughValueAssertionIsLiveV1",
			run:  checkPriorAggregateBranchingPassThroughValueAssertionIsLiveV1,
		},
		{
			name: "AggregateBranchingPassThroughReleasesNativelyV1",
			run:  checkPriorAggregateBranchingPassThroughReleasesNativelyV1,
		},
		{
			name: "AggregateBranchingPassThroughRepackQuarantineHolds",
			run:  checkPriorAggregateBranchingPassThroughRepackQuarantineHolds,
		},
		{
			name: "AggregateCallBuiltOwnedFieldBuildsAndRunsV1",
			run:  checkPriorAggregateCallBuiltOwnedFieldBuildsAndRunsV1,
		},
		{
			name: "AggregateCallBuiltOwnedFieldValueAssertionIsLiveV1",
			run:  checkPriorAggregateCallBuiltOwnedFieldValueAssertionIsLiveV1,
		},
		{
			name: "AggregateCallBuiltOwnedFieldReleasesNativelyV1",
			run:  checkPriorAggregateCallBuiltOwnedFieldReleasesNativelyV1,
		},
		{
			name: "AggregateCallBuiltOwnedFieldKeepsThePlanOwnerTokenV1",
			run:  checkPriorAggregateCallBuiltOwnedFieldKeepsThePlanOwnerTokenV1,
		},
		{
			name: "AggregateCallBuiltOwnedFieldBoundariesV1",
			run:  checkPriorAggregateCallBuiltOwnedFieldBoundariesV1,
		},
		{
			name: "AggregateConsumeSinkRunsNatively",
			run:  checkPriorAggregateConsumeSinkRunsNatively,
		},
		{
			name: "AggregateConsumeSinkValueAssertionIsLiveV1",
			run:  checkPriorAggregateConsumeSinkValueAssertionIsLiveV1,
		},
		{
			name: "AggregateConsumeSinkReleasesNativelyV1",
			run:  checkPriorAggregateConsumeSinkReleasesNativelyV1,
		},
		{
			name: "AggregateEnumPayloadRunsNatively",
			run:  checkPriorAggregateEnumPayloadRunsNatively,
		},
		{
			name: "AggregateEnumPayloadValueAssertionIsLiveV1",
			run:  checkPriorAggregateEnumPayloadValueAssertionIsLiveV1,
		},
		{
			name: "AggregateEnumPayloadReleasesNativelyV1",
			run:  checkPriorAggregateEnumPayloadReleasesNativelyV1,
		},
		{
			name: "AggregateEnumPayloadTwoCarryingCasesRuns",
			run:  checkAggregateEnumPayloadTwoCarryingCasesRuns,
		},
		{
			name: "AggregateEnumPayloadBindingHandoffRuns",
			run:  checkAggregateEnumPayloadBindingHandoffRuns,
		},
		{
			name: "AggregateEscapeRunsNatively",
			run:  checkPriorAggregateEscapeRunsNatively,
		},
		{
			name: "AggregateEscapeValueAssertionIsLiveV1",
			run:  checkPriorAggregateEscapeValueAssertionIsLiveV1,
		},
		{
			name: "AggregateEscapeReleasesNativelyV1",
			run:  checkPriorAggregateEscapeReleasesNativelyV1,
		},
		{
			name: "AggregateEscapePassThroughStaysSingleClaimedV1",
			run:  checkPriorAggregateEscapePassThroughStaysSingleClaimedV1,
		},
		{
			name: "AggregateNestedProducerRunsNatively",
			run:  checkPriorAggregateNestedProducerRunsNatively,
		},
		{
			name: "AggregateNestedProducerValueAssertionIsLiveV1",
			run:  checkPriorAggregateNestedProducerValueAssertionIsLiveV1,
		},
		{
			name: "AggregateNestedProducerReleasesNativelyV1",
			run:  checkPriorAggregateNestedProducerReleasesNativelyV1,
		},
		{
			name: "AggregateOptionalCarrierRunsNatively",
			run:  checkPriorAggregateOptionalCarrierRunsNatively,
		},
		{
			name: "AggregateOptionalCarrierValueAssertionIsLiveV1",
			run:  checkPriorAggregateOptionalCarrierValueAssertionIsLiveV1,
		},
		{
			name: "AggregateOptionalCarrierReleasesNativelyV1",
			run:  checkPriorAggregateOptionalCarrierReleasesNativelyV1,
		},
		{
			name: "AggregateOptionalCarrierOverAnOwnerRuns",
			run:  checkAggregateOptionalCarrierOverAnOwnerRuns,
		},
		{
			name: "AggregateOptionalFieldRunsNatively",
			run:  checkPriorAggregateOptionalFieldRunsNatively,
		},
		{
			name: "AggregateOptionalFieldValueAssertionIsLiveV1",
			run:  checkPriorAggregateOptionalFieldValueAssertionIsLiveV1,
		},
		{
			name: "AggregateOptionalFieldReleasesNativelyV1",
			run:  checkPriorAggregateOptionalFieldReleasesNativelyV1,
		},
		{
			name: "AggregateOptionalPayloadQuarantineHolds",
			run:  checkPriorAggregateOptionalPayloadQuarantineHolds,
		},
		{
			name: "AggregateOptionalInPlaceBirthReleasesExactly",
			run:  checkPriorAggregateOptionalInPlaceBirthReleasesExactly,
		},
		{
			name: "AggregateOwnedSliceDropReleasesNatively",
			run:  checkPriorAggregateOwnedSliceDropReleasesNatively,
		},
		{
			name: "AggregateOwnedSliceReleaseShapesRunNatively",
			run:  checkPriorAggregateOwnedSliceReleaseShapesRunNatively,
		},
		{
			name: "AggregateOwnedSliceReleaseBoundaryShapesNeverDisagree",
			run:  checkPriorAggregateOwnedSliceReleaseBoundaryShapesNeverDisagree,
		},
		{
			name: "AggregateElementStoreBeforeConstructionRunsNatively",
			run:  checkPriorAggregateElementStoreBeforeConstructionRunsNatively,
		},
		{
			name: "AggregateParameterTransferRunsNatively",
			run:  checkPriorAggregateParameterTransferRunsNatively,
		},
		{
			name: "AggregateParameterTransferValueAssertionIsLiveV1",
			run:  checkPriorAggregateParameterTransferValueAssertionIsLiveV1,
		},
		{
			name: "AggregateParameterTransferReleasesNativelyV1",
			run:  checkPriorAggregateParameterTransferReleasesNativelyV1,
		},
		{
			name: "AggregateParameterHandOffFromAParameterRunsNatively",
			run:  checkPriorAggregateParameterHandOffFromAParameterRunsNatively,
		},
		{
			name: "AggregateParameterTransferLanesNeverDisagreeV1",
			run:  checkPriorAggregateParameterTransferLanesNeverDisagreeV1,
		},
		{
			name: "AggregateCountingProducerRunsNatively",
			run:  checkPriorAggregateCountingProducerRunsNatively,
		},
		{
			name: "AggregateCountingProducerValueAssertionIsLiveV1",
			run:  checkPriorAggregateCountingProducerValueAssertionIsLiveV1,
		},
		{
			name: "AggregateCountingProducerReleasesNativelyV1",
			run:  checkPriorAggregateCountingProducerReleasesNativelyV1,
		},
		{
			name: "NonConsumingHandOffRunsNatively",
			run:  checkPriorNonConsumingHandOffRunsNatively,
		},
		{
			name: "NonConsumingHandOffValueAssertionIsLiveV1",
			run:  checkPriorNonConsumingHandOffValueAssertionIsLiveV1,
		},
		{
			name: "NonConsumingHandOffReleasesNativelyV1",
			run:  checkPriorNonConsumingHandOffReleasesNativelyV1,
		},
		{
			name: "TransferredLengthRunsNatively",
			run:  checkPriorTransferredLengthRunsNatively,
		},
		{
			name: "TransferredLengthValueAssertionIsLiveV1",
			run:  checkPriorTransferredLengthValueAssertionIsLiveV1,
		},
		{
			name: "TransferredLengthReleasesNativelyV1",
			run:  checkPriorTransferredLengthReleasesNativelyV1,
		},
		{
			name: "AggregateAliasAcrossControlFlowRunsNatively",
			run:  checkPriorAggregateAliasAcrossControlFlowRunsNatively,
		},
		{
			name: "AggregateAliasAcrossControlFlowValueAssertionIsLiveV1",
			run:  checkPriorAggregateAliasAcrossControlFlowValueAssertionIsLiveV1,
		},
		{
			name: "AggregateAliasAcrossControlFlowReleasesNativelyV1",
			run:  checkPriorAggregateAliasAcrossControlFlowReleasesNativelyV1,
		},
		{
			name: "AggregateTransferModelRunsNatively",
			run:  checkPriorAggregateTransferModelRunsNatively,
		},
		{
			name: "AggregateTransferModelValueAssertionIsLiveV1",
			run:  checkPriorAggregateTransferModelValueAssertionIsLiveV1,
		},
		{
			name: "AggregateTransferModelReleasesNativelyV1",
			run:  checkPriorAggregateTransferModelReleasesNativelyV1,
		},
		{
			name: "BranchGuardAggregateEscapeRunsNativelyV1",
			run:  checkPriorBranchGuardAggregateEscapeRunsNativelyV1,
		},
		{
			name: "BranchGuardAggregateEscapeValueAssertionIsLiveV1",
			run:  checkPriorBranchGuardAggregateEscapeValueAssertionIsLiveV1,
		},
		{
			name: "BranchGuardAggregateEscapeReleasesNativelyV1",
			run:  checkPriorBranchGuardAggregateEscapeReleasesNativelyV1,
		},
		{
			name: "NonOwningAggregateCursorRunsNatively",
			run:  checkPriorNonOwningAggregateCursorRunsNatively,
		},
		{
			name: "NonOwningAggregateCursorValueAssertionIsLiveV1",
			run:  checkPriorNonOwningAggregateCursorValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningAggregateCursorReleasesNativelyV1",
			run:  checkPriorNonOwningAggregateCursorReleasesNativelyV1,
		},
		{
			name: "NonOwningMutatingFrameRunsNatively",
			run:  checkPriorNonOwningMutatingFrameRunsNatively,
		},
		{
			name: "NonOwningMutatingFrameValueAssertionIsLiveV1",
			run:  checkPriorNonOwningMutatingFrameValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningMutatingFrameReleasesNativelyV1",
			run:  checkPriorNonOwningMutatingFrameReleasesNativelyV1,
		},
		{
			name: "NonOwningAggregateProducerRunsNatively",
			run:  checkPriorNonOwningAggregateProducerRunsNatively,
		},
		{
			name: "NonOwningAggregateProducerValueAssertionIsLiveV1",
			run:  checkPriorNonOwningAggregateProducerValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningAggregateProducerReleasesNativelyV1",
			run:  checkPriorNonOwningAggregateProducerReleasesNativelyV1,
		},
		{
			name: "NonOwningAggregateResultRunsNatively",
			run:  checkPriorNonOwningAggregateResultRunsNatively,
		},
		{
			name: "NonOwningAggregateResultValueAssertionIsLiveV1",
			run:  checkPriorNonOwningAggregateResultValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningAggregateResultReleasesNativelyV1",
			run:  checkPriorNonOwningAggregateResultReleasesNativelyV1,
		},
		{
			name: "NonOwningAggregateSliceRunsNatively",
			run:  checkPriorNonOwningAggregateSliceRunsNatively,
		},
		{
			name: "NonOwningAggregateSliceValueAssertionIsLiveV1",
			run:  checkPriorNonOwningAggregateSliceValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningAggregateSliceReleasesNativelyV1",
			run:  checkPriorNonOwningAggregateSliceReleasesNativelyV1,
		},
		{
			name: "NonOwningAggregateViewRunsNatively",
			run:  checkPriorNonOwningAggregateViewRunsNatively,
		},
		{
			name: "NonOwningAggregateViewValueAssertionIsLiveV1",
			run:  checkPriorNonOwningAggregateViewValueAssertionIsLiveV1,
		},
		{
			name: "NonOwningAggregateViewReleasesNativelyV1",
			run:  checkPriorNonOwningAggregateViewReleasesNativelyV1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			parallelSoakV13(t)
			test.run(t)
		})
	}
}

func TestModuleGenericAliasShadowReleaseV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	mainSource := `module main
import lib.x as x

func touch(bytes: inout []u8) -> Int:
    var offset: Int = 0
    while offset < bytes.len:
        bytes[offset] = 1
        offset = offset + 4096
    return bytes[0] - 1

func round(n: Int) -> Int uses alloc, mem:
    let seed: []u8 = core.make_u8(n)
    var x: []u8 = x.wrap(seed)
    let touched: Int = touch(x)
    let length: Int = x.len
    drop(x)
    return touched + length - n

func main() -> Int uses alloc, mem:
    var round_index: Int = 0
    var bad: Int = 0
    while round_index < 32:
        bad = bad + round(67108864)
        round_index = round_index + 1
    return bad
`
	librarySource := `module lib.x

func wrap<T>(x: consume T) -> T:
    return x
`
	mainPath := filepath.Join(dir, "main.tetra")
	libraryPath := filepath.Join(dir, "lib", "x.tetra")
	if err := os.MkdirAll(filepath.Dir(libraryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, source := range map[string]string{
		mainPath:    mainSource,
		libraryPath: librarySource,
	} {
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	defaultPath := filepath.Join(dir, "default")
	_, defaultErr := compiler.BuildFileWithStatsOpt(
		mainPath,
		defaultPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	)
	if defaultErr != nil {
		t.Fatalf("selected V2 default build: %v", defaultErr)
	}
	runSoakRSSV13(t, t.Name(), defaultPath, 1600000, 256*1024)

	v2Path := filepath.Join(dir, "v2")
	_, err := compiler.BuildFileWithStatsOpt(
		mainPath,
		v2Path,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true, EmitPLIR: true},
	)
	if err != nil {
		t.Fatalf("v2 build: %v", err)
	}
	assertModuleGenericAliasShadowReleaseAccountingV1(t, v2Path+".plir.json")

	const maxResidentKB = 256 * 1024
	runSoakRSSV13(t, t.Name(), v2Path, 1600000, maxResidentKB)
}

func assertModuleGenericAliasShadowReleaseAccountingV1(t *testing.T, reportPath string) {
	t.Helper()
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read PLIR report: %v", err)
	}
	var report struct {
		Funcs []struct {
			Name string `json:"name"`
			Ops  []struct {
				Kind        string `json:"kind"`
				ReleaseUses []struct {
					Role string `json:"role"`
				} `json:"release_uses"`
			} `json:"ops"`
		} `json:"funcs"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("parse PLIR report: %v", err)
	}
	for _, function := range report.Funcs {
		if function.Name != "main.round" {
			continue
		}
		kinds := map[string]int{}
		roles := map[string]int{}
		for _, operation := range function.Ops {
			kinds[operation.Kind]++
			for _, use := range operation.ReleaseUses {
				roles[use.Role]++
			}
		}
		if kinds["alloc_intent"] != 1 || kinds["release"] != 1 ||
			roles["consume"] != 1 || roles["produce"] != 2 || roles["drop"] != 1 {
			t.Fatalf("round release accounting kinds=%v roles=%v", kinds, roles)
		}
		return
	}
	t.Fatal("PLIR report is missing main.round")
}

// Exit status cannot tell a release from a leak. Each of 8192 calls copies a
// 32 KiB String literal and lets the copy go at the end of the call: 256 MB
// resident if the release never fires, against a 64 MB budget.
func TestOwnedStringCopyReleasesNativelyV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := `
func step() -> Int uses alloc, mem:
    let s: String = "` + strings.Repeat("x", 32768) + `".copy()
    return s.len - 32768
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < 8192:
        acc = acc + step()
        i = i + 1
    return acc
`
	binaryPath, err := buildBlockLocalSource(t, "owned-string-copy-soak", source)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	const maxResidentKB = 64 * 1024
	runSoakRSSV13(t, t.Name(), binaryPath, 4000000, maxResidentKB)
}
