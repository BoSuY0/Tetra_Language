// Verify the same ownership rules in diagnostics and optimized lowering.
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { stage2, work, evaluate } from './cli.mjs';
import { rebindViews } from './lifetime_cases.mjs';

const dir = mkdtempSync(join(work, 'lifetime-'));
const file = join(dir, 'main.t4');
const output = join(dir, 'rejected');
const prefix = `struct Pair:
    left: Int
    right: Int

struct Packet:
    bytes: []u8

enum Request:
    case some(Packet)
    case missing

func take(value: consume Int) -> Int:
    return value

func take_pair(value: consume Pair) -> Int:
    return value.left + value.right

func use(pair: Pair) -> Int:
    return pair.left + pair.right

func size(packet: Packet) -> Int:
    return packet.bytes.len

async func ready() -> Int:
    return 2

async func part(xs: borrow []u8) -> borrow []u8:
    return xs.window(0, 1).borrow()
`;
const main = `
func main() -> Int:
    return 0
`;
const ok = `
struct Handler:
    cb: fn(Int) -> Int
    other: Int

func inc(n: Int) -> Int:
    return n + 1

func run(h: consume Handler) -> Int:
    return h.cb(h.other)

func rebuild() -> Int:
    var pair = Pair(left: 0, right: 1)
    var handler = Handler(cb: inc, other: 7)
    let before = take_pair(pair) + run(handler)
    handler.cb = inc
    pair.right = handler.cb(before)
    pair.left = 32
    return take_pair(pair)

func restore() -> Int:
    var pair = Pair(left: 1, right: 2)
    let total = take_pair(pair)
    pair.left = 39
    return total + pair.left

async func copied(xs: borrow []u8) -> Int
uses alloc, mem:
    let owned = xs.window(0, 1).copy()
    let count = await ready()
    return owned.len + count

async func snapshot(xs: borrow []u8) -> []u8
uses alloc, mem:
    return xs.window(0, 1).copy()

async func restored(xs: borrow []u8) -> Int
uses alloc, mem:
    let owned = await snapshot(xs)
    return owned.len

func select(flag: Bool) -> Int:
    var pair = Pair(left: 40, right: 2)
    defer:
        let after = pair.right
    if flag:
        let moved = take(pair.left)
        pair.left = moved
    else:
        let moved = take(pair.left)
        return moved + pair.right
    return use(pair)

func main() -> Int:
    let only = 42
    defer:
        let last = take(only)
    if select(true) != only || select(false) != only || restore() != 42:
        return 1
    if rebuild() != 42:
        return 2
    return 0
`;
writeFileSync(file, prefix + ok);
for (const optimization of ['-O0', '-O3']) {
  evaluate(stage2, ['run', optimization, file]);
}

const replace = `func replace(xs: inout []u8) -> Int uses alloc, mem:
    xs = core.make_u8(4)
    return 0

func forward(xs: inout []u8) -> Int uses alloc, mem:
    return replace(xs)

func stale() -> Int uses alloc, mem:
    var data = core.make_u8(8)
    var old = data.window(0, 2)
    `;
const stale = /borrow cannot survive an inout replacement/;
const rejects = [
  [`func update(msg: inout String) -> Int uses alloc, mem:
    msg = "next".copy()
    return msg.len

func conflict() -> Int uses alloc, mem:
    var msg = "hello"
    update(msg)
    let old = msg.borrow()
    update(msg)
    return old.len`, stale],
  [`func conflict() -> Int uses alloc, mem:
    var a = core.make_u8(8)
    var b = core.make_u8(16)
    let held = a
    a = b
    b = held
    return held.len`, /use after move/],
  [replace + `replace(data)
    return old.len`, stale],
  [replace + `while data.len > 0:
        forward(data)
        break
    return old.len`, stale],
  [replace + `while data.len > 0:
        forward(data)
        continue
    return old.len`, stale],
  [replace + `defer:
        let length = old.len
    forward(data)
    return 0`, stale],
  [replace + `return forward(old)`, stale],
  [`func update(xs: inout []u8) -> Int uses alloc, mem:
    xs = core.make_u8(4)
    return 0

func both(before: borrow []u8, data: inout []u8) -> Int uses alloc, mem:
    update(data)
    return before.len

func conflict() -> Int uses alloc, mem:
    var xs = core.make_u8(8)
    return both(xs.prefix(2), xs)`, stale],
  [`func update(packet: inout Packet) -> Int uses alloc, mem:
    packet.bytes = core.make_u8(4)
    return 0

func conflict() -> Int uses alloc, mem:
    var p = Packet(bytes: core.make_u8(2))
    let old = p.bytes.prefix(2)
    update(p)
    return old.len`, stale],
  [`func bad() -> Int:
    var pair = Pair(left: 0, right: 1)
    let before = take_pair(pair)
    pair.left = 2
    pair.left = 3
    return use(pair)`, /use after move/],
  [`func bad() -> Int:
    var pair = Pair(left: 0, right: 1)
    let before = take_pair(pair)
    pair.left = 2
    let again = take(pair.left)
    pair.right = 3
    return use(pair)`, /use after move/],
  [`extension Pair:
    func change(self: inout Pair) -> Int:
        self.left = 3
        return self.left

func bad(pair: Pair?) -> Int:
    return pair?.change() ?? 0`, /inout/],
  [`func bad(n: Int) -> Int:
    return n?.value ?? 0`, /optional/],
  [`func bad() -> Int:
    let span = 0..=1..<3
    return span.end`, /range operators/],
  [`async func wrong() -> Int:
    return await try ready()`, /try await/],
  [`protocol Readable:
    func read(this: Pair) -> Int

extension Pair:
    func read(this: Pair) -> Int:
        return this.left

impl Pair: Readable`, /first parameter must be 'self'/],
  [`func bad(owner: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let data = core.raw_slice_u8_from_parts(core.borrow_raw(owner), 1, mem)
        drop(owner)
        return data.len`, /use after move/],
  [`func bad(owner: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let result = core.free_raw(owner, mem)
        match result:
            case raw.FreeResult.freed:
                return 0
            case raw.FreeResult.rejected(value, error):
                let escaped = value
                return 1`, /only be dropped or retried/],
  [`func bad(owner: consume raw.Allocation) -> Int:
    let moved = owner
    drop(owner)
    return 0`, /use after move/],
  [`func bad(owner: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        core.free_raw(owner, mem)
        return 0`, /requires an ownership target/],
  [`func bad(mem: cap.mem) -> raw.Allocator?
uses mem:
    return none`, /raw handles cannot be stored/],
  [`func partial() -> Int:
    var pair = Pair(left: 1, right: 2)
    let total = take_pair(pair)
    pair.left = 39
    return total + pair.right`, /use after move/],
  [`func leak(incoming: borrow [2]Int) -> [2]Int:
    let alias = incoming
    return alias`, /borrowed field cannot escape/],
  [`func wrong() -> Int:
    let short: [3]Int = [1, 2]
    return short.len`, /fixed array length mismatch/],
  [`const wrapped: Int = 65536 * 65536`, /overflow in constant expression/],
  [`func leak(p: borrow ptr) -> ptr:
    let alias = p
    return alias`, /borrowed pointer/],
  [`func leak(p: borrow [2]Int) -> [2]Int:
    let alias = p
    return alias`, /borrowed field/],
  [`func leak(xs: borrow []u8) -> Request:
    let box = Packet(bytes: xs)
    return Request.some(box)`, /borrowed field/],
  [`func leak(xs: borrow []u8, out: inout []u8?) -> Int:
    var alias: []u8? = none
    alias = xs
    out = alias
    return 0`, /inout assignment/],
  [`func leak(xs: borrow []u8, cb: fn(Packet) -> Int) -> Int:
    let box = Packet(bytes: xs)
    return cb(box)`, /non-borrow parameter/],
  [`func choose(b: Bool, a: borrow []u8, c: borrow []u8) -> borrow []u8:
    if b:
        return a.borrow()
    return c.borrow()`, /mixes parameter lifetimes/],
  [`async func leak(xs: []u8) -> borrow []u8:
    return xs.window(0, 1).borrow()`, /return region/],
  [`func leak(xs: inout []u8) -> borrow []u8:
    let value = xs.borrow()
    return value`, /return region/],
  [`async func paused(p: borrow ptr) -> Int:
    let alias = p
    let n = await ready()
    let other = alias
    return n`, /await suspension/],
  [`async func paused(xs: borrow []u8) -> Int:
    let after = await part(xs)
    return after.len`, /await suspension/],
  [`async func paused(xs: borrow []u8) -> Int uses alloc, mem:
    var after = core.make_u8(1)
    after = await part(xs)
    return after.len`, /await suspension/],
  [`async func paused(b: Bool, xs: borrow []u8) -> Int:
    let alias = xs.borrow()
    if b:
        let n = await ready()
    return alias.len`, /await suspension/],
  [`async func paused() -> Int:
    var delta = 1
    let cb: fn(Int) -> Int = fn(x: Int) -> Int:
        return x + delta
    let n = await ready()
    return cb(n)`, /await suspension/],
  [`func partial(flag: Bool) -> Int:
    let pair = Pair(left: 40, right: 2)
    if flag:
        let x = take(pair.left)
    return use(pair)`, /use after move/],
  [`func partial(maybe: Int?) -> Int:
    if let x = maybe:
        let gone = take(x)
    return maybe ?? 0`, /use after move/],
  [`func late() -> Int:
    let pair = Pair(left: 40, right: 2)
    defer:
        let n = use(pair)
    return take(pair.left)`, /deferred cleanup/],
  [`func again(a: Int) -> Int:
    let b = take(a)
    return a + b`, /use after move/],
  [`func release(owner: consume island) -> Int uses alloc, islands, mem:
    var local = owner
    defer:
        drop(local)
    unsafe:
        local = core.island_new(128)
    return 0`, /scheduled for drop/],
  [`struct Slices:
    a: []u8
    b: []u8

func alias() -> Int uses alloc, mem:
    let a = core.make_u8(8)
    let b = core.make_u8(16)
    let pair = Slices(a: a, b: b)
    drop(a)
    return pair.b.len + pair.a.len`, /consumed value/],
  [`extension Pair:
    func drop(self: inout Pair) -> void uses io:
        return

impl Pair: Drop`, /Drop must have no effects/],
  [`func twice(first: borrow Pair, other: Pair) -> Int:
    return first.left + other.right

extension Pair:
    func drop(self: inout Pair) -> void:
        return

impl Pair: Drop

func conflict() -> Int:
    let p = Pair(left: 41, right: 1)
    return twice((p), p)`, /overlapping mutable borrow/],
];
// Moving the owner must not erase the loan from the other arm.
for (const [type, owner, code] of [
  ['[]u8', 'tmp', 'TETRA2101'],
  ['[]u8', 'owned', 'TETRA2101'],
  ['String', 'tmp', 'TETRA2102'],
]) {
  const extra = owner === 'owned' ? `, owned: consume ${type}` : '';
  const init = owner === 'tmp' ? '    let tmp = x.copy()\n' : '';
  for (const [first, last] of [['x', owner], [owner, 'x']]) {
    const body = `func split(x: borrow ${type}, flag: Int${extra}) -> ${type} uses alloc, mem:
${init}    return match flag:
    case 1:
        ${first}
    case _:
        ${last}`;
    rejects.push([body, /borrowed (slice|String) return requires/, code]);
  }
}
for (const [body, reason, code] of rejects) {
  writeFileSync(file, prefix + '\n' + body + '\n' + main);
  const check = code ? ['check', '--diagnostics=json'] : ['check'];
  for (const args of [check, ['build', '-O3', '-o', output]]) {
    const diagnostic = evaluate(stage2, [...args, file], false);
    if (code && args === check) assert.ok(diagnostic.includes(code), diagnostic);
    assert.match(diagnostic, reason, body + '\n' + diagnostic);
    assert.equal(existsSync(output), false);
  }
}

const rebinding = join(dir, 'rebinding.wasm');
writeFileSync(file, rebindViews);
evaluate(stage2, ['build', '--target=wasm32-web', '-O3', file, '-o', rebinding]);
const views = await import(pathToFileURL(join(dir, 'rebinding.mjs')));
const wasmViews = await views.instantiateTetra(
  undefined, null, null, null, readFileSync(rebinding));
assert.equal(wasmViews.instance.exports.tetra_main(), 0);

const callbacks = `var saved: fn(Int) -> Int = base

func base(x: Int) -> Int:
    return x

func relay(f: fn(Int) -> Int) -> fn(Int) -> Int:
    return f
`;
for (const [body, reason] of [
  [`func store(f: fn(Int) -> Int) -> Int:
    saved = f
    return 0`, /function parameter cannot escape/],
  [`struct Box:
    callback: fn(Int) -> Int

func store(dst: inout Box, f: fn(Int) -> Int) -> Int:
    dst.callback = f
    return 0`, /function parameter cannot escape through inout/],
  [`func read() -> Int:
    var bias = 1
    let f: ptr = fn(x: Int) -> Int = x + bias
    return f(41)`, /mutable capture requires a function-typed snapshot/],
  [`func capture() -> fn(Int) -> Int:
    var bias = 1
    let f: fn(Int) -> Int = fn(x: Int) -> Int:
        bias += x
        return bias
    return f`, /mutable capture requires a direct local typed closure/],
  [`func store() -> Int:
    let n = 1
    let callback: fn(Int) -> Int = fn(x: Int) -> Int = x + n
    saved = relay(callback)
    return 0`, /direct capture snapshot/],
  [`struct Holder:
    fn0: fn(Int) -> Int

func store() -> Int:
    var n = 1
    let cell = Holder(fn0: fn(x: Int) -> Int = x + n)
    saved = cell.fn0
    return 0`, /mutable capture cannot escape/],
  [`func call(f: fn(Int, Int) -> Int) -> Int:
    return f(first: 40, 2)`, /cannot mix labeled and unlabeled/],
  [`func call(x: Int) -> Int:
    let f: fn(Int) -> Int = fn<T>(a: T) -> T = x
    return f(1)`, /generic closures cannot capture/],
  [`func call() -> Int:
    let f: ptr = fn<T>(n: T) -> T = n
    return relay(f)(2)`, /cannot escape/],
  [`func call(f: fn(Int) -> Int) -> Int
noalloc:
    return relay(f)(2)`, /requires a known target/],
  [`func costly(x: Int) -> Int
uses budget
budget(6):
    return x

func call() -> Int
uses budget
nothrow
budget(5):
    let cb: fn(Int) -> Int uses budget = costly
    let forwarded = cb
    return forwarded(42)`, /insufficient caller budget/],
  [`func call() -> Int
realtime
noalloc:
    return 1`, /realtime requires/],
]) {
  writeFileSync(file, callbacks + '\n' + body + '\n' + main);
  assert.match(evaluate(stage2, ['check', file], false), reason);
}
const modulePath = join(dir, 'callbacks.wasm');
// Read-only captures are snapshots. Only a proven direct writer may
// see the current value of the slot, including through an inout call.
writeFileSync(file, `func amend(state: inout Int, x: Int) -> Int:
    state += x
    return state

func apply(f: fn(Int) -> Int, value: Int) -> Int:
    return f(value)

func main() -> Int:
    var value = 1
    var state = 1
    let increase: fn(Int) -> Int = fn(n: Int) -> Int:
        state += n
        return state + value
    let snapshot: fn(Int) -> Int = fn(n: Int) -> Int = n + value
    let passed: fn(Int) -> Int = fn(n: Int) -> Int = n + value
    let adjust: fn(Int) -> Int = fn(n: Int) -> Int = amend(state, n)
    let wrapped: fn(Int) -> Int = fn(n: Int) -> Int:
        let inner = fn(k: Int) -> Int = k + value
        return inner(n)
    let updating: fn(Int) -> Int = fn(n: Int) -> Int:
        let inner = fn(k: Int) -> Int = amend(state, k)
        return inner(n)
    let hidden: fn(Int) -> Int = fn(n: Int) -> Int:
        let value = 2
        return n + value
    let nested: fn(Int) -> Int = fn(n: Int) -> Int:
        let inner = fn(value: Int) -> Int = value + 4
        return inner(n)
    value = 100
    state = 10
    if snapshot(41) != 42 || apply(passed, 41) != 42 || increase(31) != 42:
        return 1
    if adjust(1) != 42 || state != 42:
        return 2
    if wrapped(41) != 42 || updating(1) != 43 || state != 43:
        return 3
    if hidden(40) != 42 || nested(38) != 42:
        return 4
    return value - 100
`);
for (const mode of ['-O0', '-O3']) {
  evaluate(stage2, ['run', mode, file]);
  evaluate(stage2, ['build', mode, '--target=wasm32-web', '-o', modulePath, file]);
  const bytes = new WebAssembly.Module(readFileSync(modulePath));
  assert.equal(new WebAssembly.Instance(bytes).exports.tetra_main(), 0);
}
// This module deliberately stores a callback beyond the first invocation.
// Its two words must survive reentry without another allocation or reset.
evaluate(stage2, ['build', '-O3', '--target=wasm32-web', '-o', modulePath,
  'testdata/selfhost/callable_globals.t4']);
const module = new WebAssembly.Module(readFileSync(modulePath));
const app = new WebAssembly.Instance(module).exports;
const start = app.__tetra_heap_cursor.value;
assert.equal(app.tetra_main(), 0);
assert.equal(app.__tetra_heap_cursor.value, start + 16);
assert.equal(app.tetra_main(), 0);
assert.equal(app.__tetra_heap_cursor.value, start + 16);
console.log('Borrows, projections, consume, deferred reads and await boundaries passed.');
