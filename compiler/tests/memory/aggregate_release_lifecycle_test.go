package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	compiler "tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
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
