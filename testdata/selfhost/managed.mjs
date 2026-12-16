// Force actual reclamation: the loop allocates much more than the address
// space available to the child. Cover inactive fields, moves and two exits.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';
import {
  emptySlots, filledSlots,
  asyncCopies, boxes, cells, destructors, detach, escapedBytes, fields, indirectError, installed,
  invalidExtent, pending, rawBytes, rebinding, rebindViews, repeatedBytes, returns, rotations,
  snapshots, temporary,
} from './lifetime_cases.mjs';

const dir = mkdtempSync(join(work, 'managed-'));
const source = join(dir, 'main.t4');
const program = join(dir, 'run');

function exercise(text, label = '', expected = 0) {
  writeFileSync(source, text);
  const options = label ? ['--emit-runtime-heap-telemetry', '--runtime-heap-telemetry-dir', dir]
    : [];
  for (const mode of ['-O0', '-O3']) {
    const binary = program + mode + label;
    evaluate(stage2, ['build', source, mode, ...options, '-o', binary]);
    const run = spawnSync('prlimit', ['--as=33554432', '--', binary], {
      cwd: dir, encoding: 'utf8', timeout: 10000,
    });
    assert.ifError(run.error);
    assert.equal(run.signal, null);
    assert.equal(run.status, expected, mode + ': ' + run.stderr);
    if (label) {
      const data = JSON.parse(readFileSync(binary + '.heap.json', 'utf8'));
      assert.equal(data.heap_current_bytes, 0, binary);
      assert.ok(data.heap_total_alloc_bytes > data.heap_peak_bytes * 50, binary);
    }
  }
}

for (const text of emptySlots) exercise(text, '', 1);
for (const text of filledSlots) exercise(text);

const v2 = '--memory-runtime-v2';
for (const test of ['atomic_alignment', 'atomic_bounds', 'raw_slice_bounds']) {
  evaluate(stage2, ['build', v2, 'testdata/selfhost/' + test + '.t4', '-O3', '-o', program]);
  const run = spawnSync(program, [], { cwd: dir, timeout: 5000 });
  assert.ifError(run.error);
  assert.equal(run.status, 2, test);
}

const owner = `struct Carrier:
    used: Int
    items: []String
func make() -> Carrier uses alloc, mem:
    let result = Carrier(used: 0, items: core.collection_new<String>(2))
    return result
func resize(items: inout []String) -> Int uses alloc, mem:
    items = core.collection_new<String>(3)
    return items.len
func grow(owner: inout Carrier) -> Int uses alloc, mem:
    return resize(owner.items)
`;
const main = 'func main() -> Int uses alloc, mem:\n    ';
const items = 'var items = core.collection_new<String>(1)\n    ';
for (const [text, pattern] of [
  [owner + main + 'make()\n    return 0', /constructor that initializes a local/],
  [owner + main + 'return make().items.len', /constructor that initializes a local/],
  [owner.replace('return result',
    'let held = core.slice_prefix<String>(result.items, 0)\n    return result') +
    main + 'return 0', /aggregate with a collection field cannot be returned/],
  [owner + main + items + 'var x = Carrier(used: 0, items: items)\n    return grow(x)',
    /requires a named local owner/],
  [owner + `func forward(xs: inout []String) -> Int uses alloc, mem:
    return resize(xs)
` + main + items + 'return forward(items)', /requires a named local owner/],
  [owner + main + items + `defer:
        resize(items)
    let view = core.slice_prefix<String>(items, 0)
    return view.len`, /local 'view' has no disjoint-owner proof/],
]) {
  writeFileSync(source, text);
  for (const command of ['check', 'build']) {
    const out = command === 'build' ? ['-o', program] : [];
    assert.match(evaluate(stage2, [command, v2, source, ...out], false), pattern);
  }
}
writeFileSync(source, owner + main + 'var x = make()\n    return grow(x) - 3\n');
evaluate(stage2, ['build', v2, source, '-o', program]);
evaluate(program, []);
assert.match(evaluate(stage2, ['build', '--legacy-memory-runtime', source, '-o', program],
  false), /slice element type 'str' is not supported/);

exercise(returns, 'returns');
exercise(boxes, 'boxes');
exercise(temporary, 'temporary');
// The projected descriptor is borrowed from a temporary. Both allocations
// cross a call. The scalar return is the first boundary neither can cross.
exercise(`struct Pair:
    left: []u8
    right: []u8

func both(size: Int) -> Pair uses alloc, mem:
    var data = core.make_u8(size)
    data[0] = 42
    return Pair(left: data, right: core.make_u8(2))

func inspect(n: Int) -> Int uses alloc, mem:
    let p = both(1048576).left
    if n % 2 == 0:
        return p[0] as Int
    return (p[0] as Int) + p.len - 1048576

func main() -> Int uses alloc, mem:
    for i in 0..<256:
        if inspect(i) != 42:
            return 1
    return 0
`, 'projectedRegion');

exercise(`func main() -> Int uses alloc, mem:
    var output = core.make_u8(8)
    for i in 0..<512:
        if "Tetra".prefix(4).suffix(1).copy_into(output) != 3 || output[2] != 114:
            return 1
        if "Tetra".suffix(1) == "extra".window(1, 4) || "Tetra".window(1, 4) != "etra":
            return 2
    return 0
`, 'nestedWindows');
// Surface lends a prefix of a scratch buffer to the text builder. It uses
// both a local record and borrowed subwindows on each iteration.
exercise(`struct Buffer:
    bytes: []u8
    size: Int

func first(buffer: borrow Buffer) -> Int:
    return (buffer.bytes[0] as Int) + buffer.size

func read(bytes: borrow []u8) -> Int:
    return bytes[0] as Int

func measure(input: []u8) -> Int uses mem:
    let size = input.len
    let buffer = Buffer(bytes: input, size: size)
    let part = input.window(1, 2)
    return first(buffer) + read(part.borrow()) + read(input.prefix(1).borrow())

func draw(size: Int) -> Int uses alloc, mem:
    var scratch = core.make_u8(size)
    scratch[0] = 17
    scratch[1] = 5
    var exact = scratch.prefix(3)
    return measure(exact)

func main() -> Int uses alloc, mem:
    for i in 0..<128:
        if draw(32768 + i) != 42:
            return 1
    return 0
`, 'textWindows');
exercise(snapshots, 'snapshots');
exercise(rebinding, 'rebinding');
exercise(rebindViews, 'rebindViews');
exercise(destructors, 'destructors');
exercise(fields, 'fields');
exercise(rotations, 'rotations');
exercise(cells, 'cells');
exercise(detach, 'detach');
exercise(rawBytes, 'rawBytes');
exercise(repeatedBytes, 'repeatedBytes');
exercise(escapedBytes);
// A local address remains valid through the nested call and its last
// read. A later invocation must be able to reuse the same storage.
exercise(`func fill(output: *mut u8, offset: Int) -> Int uses mem:
    unsafe:
        let target = output.offset(offset as isize)
        target.write(42u8)
    return 0

func data(size: Int) -> []u8 uses alloc, mem:
    var output = core.make_u8(size)
    if size == 0:
        return output
    output[0] = 1
    return output

func once(size: Int) -> Int uses alloc, mem:
    var storage = data(size)
    let view = storage.borrow()
    storage = (storage)
    if view[0] != 1:
        return 1
    storage = storage.copy()
    unsafe:
        let address = storage.ptr as *mut u8
        fill(address, size - 1)
        return __method.read(address.offset((size - 1) as isize)) as Int

func main() -> Int uses alloc, mem:
    var i = 0
    while i < 512:
        if once(65536 + i) != 42:
            return 1
        i += 1
    return 0
`, 'localAddress');
exercise(invalidExtent, '', 70);
exercise(pending, 'pending');
exercise(installed, 'installed');
exercise(indirectError, 'indirectError');
exercise(asyncCopies, 'asyncCopies');

for (const sum of ['text + "!"', '"!" + text']) {
  writeFileSync(source, `func grow(text: inout String) -> Int uses alloc, mem:
    let result = ${sum}
    return result.len

func main() -> Int uses alloc, mem:
    var text = "initial".copy()
    return grow(text)
`);
  assert.match(evaluate(stage2, ['build', source, '-o', program], false),
    /String addition cannot read an inout binding/);
}

// Rebind across plain and owning environments. Each direct argument
// stays alive through the call, then releases its captured allocation.
exercise(`func inc(n: Int) -> Int:
    return n + 1

func make(n: Int) -> (fn(Int) -> Int) uses alloc, mem:
    let data = core.make_u8(32768)
    return fn(x: Int) -> Int = data.len - 32768 + n + x

func apply(f: fn(Int) -> Int, x: Int) -> Int:
    return f(x)

func main() -> Int uses alloc, mem:
    var f: fn(Int) -> Int = inc
    var i = 1
    while i < 4096:
        f = make(i)
        if f(10) != 10 + i:
            return 1
        if i % 2 == 0:
            f = inc
            if f(10) != 11:
                return 2
        if apply(make(i), i) != 2 * i:
            return 3
        i += 1
    return 0
`, 'environments');

// Transfer named locals through the error edge, including environments.
// The handler must compare the String before retiring its storage.
exercise(`enum Problem:
    case code(String)

func message(n: Int) -> Int throws String uses alloc, mem:
    if n == 0:
        return 1
    let detail = "empty".copy()
    throw detail

func check(n: Int) -> Int throws String uses alloc, mem:
    return try message(n)

func issue() -> Int throws Problem uses alloc, mem:
    let problem = Problem.code("invalid".copy())
    throw problem

func callback() -> Int throws (fn(Int) -> Int) uses alloc, mem:
    let bytes = core.make_u8(65536)
    let report: fn(Int) -> Int = fn(n: Int) -> Int:
        return bytes.len + n
    throw report

func forward() -> Int throws (fn(Int) -> Int) uses alloc, mem:
    return try callback()

func main() -> Int uses alloc, mem:
    var n = 0
    while n < 1024:
        let first = catch check(n):
        case "empty":
            1
        case _:
            0
        let second = catch issue():
        case Problem.code(text):
            text.len
        let third = catch forward():
        case _:
            34
        if first + second + third != 42:
            return 1
        n += 1
    return 0
`, 'faults');

// An indirect result and a slot take both hand storage to their caller.
// A throw in a later field leaves the earlier owner with its constructor.
exercise(`enum Stop:
    case failed
enum Packet:
    case pair([]u8, []u8)
struct Table:
    keys: []Int
    values: [][]u8

func fill() -> []u8 uses alloc, mem:
    return core.make_u8(65536)

func get(table: consume Table) -> []u8:
    let local = table
    return local.values[0]

func choose(owned: consume []u8, fail: Bool) -> []u8 throws Stop:
    if fail:
        throw Stop.failed
    return owned

func send(factory: (fn() -> []u8 uses alloc, mem), fail: Bool) -> Int throws Stop
uses alloc, mem:
    let keys = core.make_i32(2)
    var rows = core.collection_new<[]u8>(1)
    rows[0] = factory()
    let table = Table(keys: keys, values: rows)
    let first = get(table)
    let packet = Packet.pair(first, try choose(fill(), fail))
    match packet:
    case Packet.pair(a, b):
        return first.len + a.len + b.len - 196608

func main() -> Int uses alloc, mem:
    for i in 0..<512:
        let result = catch send(fill, i % 2 == 0):
        case Stop.failed:
            1
        if result != 1 - i % 2:
            return 2
    return 0
`, 'constructor');

exercise(`struct Message:
    body: String?
func create() -> Message uses alloc, mem:
    return Message(body: "first".copy())
func main() -> Int uses alloc, mem:
    for i in 0..<2048:
        var original = create()
        original.body = "next".copy()
        let moved = original
        drop(moved)
    return 0
`, 'moved');

// A zeroed collection has no callable until a store on every live path.
const callbacks = (stores, after = 'return chosen() - 5') => `func five() -> Int:
    return 5
func select(flag: Bool) -> Int uses alloc, mem:
    var handlers = core.collection_new<fn() -> Int>(2)
    ${stores}
    let chosen: fn() -> Int = handlers[0]
    ${after}
func main() -> Int uses alloc, mem:
    return select(true) + select(false)
`;
const put = 'handlers[0] = five';
exercise(callbacks(`if flag:
        ${put}
    else:
        ${put}`));
exercise(callbacks(`if flag:
        return 0
    else:
        ${put}`));
exercise(callbacks(`match flag:
    case true:
        ${put}
    case false:
        ${put}`));
for (const [input, reason] of [
  [callbacks(''), /initialized collection slot/],
  [callbacks('handlers[1] = five'), /initialized collection slot/],
  [callbacks(`if flag:\n        ${put}`), /initialized collection slot/],
  [callbacks(`if flag:\n        ${put}\n        ${put}`), /initialized collection slot/],
  [callbacks(`${put}\n    handlers = core.collection_new<fn() -> Int>(1)`),
    /initialized collection slot/],
  [callbacks(put, 'let again = handlers[0]\n    return again()'), /already empty/],
]) {
  writeFileSync(source, input);
  for (const command of ['check', 'build']) {
    const args = command === 'build' ? ['-o', program] : [];
    assert.match(evaluate(stage2, [command, source, ...args], false), reason);
  }
}

// Generic scalar constructors do not create managed collections.
for (const call of ['slice_new<String>(2)', 'slice_pack<String>("x")', 'slice_unpack<u64>(1)']) {
  writeFileSync(source, `func main() -> Int uses alloc, mem:
    let value = core.${call}
    return 0
`);
  for (const command of ['check', 'build']) {
    const output = command === 'build' ? ['-o', program] : [];
    assert.match(evaluate(stage2, [command, source, ...output], false),
      /supports only i32, u8, u16, and bool/);
  }
}

for (const [body, reason] of [
  ['let other = boxes[0]', /already empty/],
  ['let data = core.island_make_u8(a, 1)', /consumed/],
]) {
  writeFileSync(source, `struct Box:
    owner: island
func main() -> Int uses alloc, mem, islands:
    unsafe:
        var boxes = core.collection_new<Box>(1)
        let a = core.island_new(16)
        boxes[0] = Box(owner: a)
        let moved = boxes[0]
        ${body}
        return 0
`);
  assert.match(evaluate(stage2, ['build', source, '-o', program], false), reason);
}

// The call takes the old owner before assigning its result. Neither the
// caller nor the callee may retire a buffer returned through that call.
exercise(`func renew(bytes: consume []u8, reuse: Bool) -> []u8 uses alloc, mem:
    if reuse:
        return bytes
    return core.make_u8(65536)

func step(i: Int) -> Int uses alloc, mem:
    var bytes = core.make_u8(65536)
    bytes[0] = 41
    bytes = renew(bytes, true)
    if bytes[0] != 41:
        return 1
    bytes = renew(bytes, false)
    if bytes[0] != 0:
        return 2
    if i % 2 == 0:
        drop(bytes)
    return 0

func main() -> Int uses alloc, mem:
    for i in 0..<1024:
        if step(i) != 0:
            return 1
    return 0
`);

exercise(`enum Reply:
    case absent
    case bytes([]u8)

func make(n: Int) -> Reply uses alloc, mem:
    if n == 0:
        return Reply.absent
    return Reply.bytes(core.make_u8(1048576))

func size(data: consume []u8) -> Int:
    return data.len

func verify(n: Int) -> Int uses alloc, mem:
    var reply = make(1)
    reply = make(n)
    let next = reply
    reply = make(0)
    drop(reply)
    match next:
    case Reply.absent:
        return n
    case Reply.bytes(data):
        return size(data) - 1048576

func main() -> Int uses alloc, mem:
    for i in 0..<128:
        if verify(i % 2) != 0:
            return 1
        var value: String? = "abc".copy()
        value = "defg".copy()
        if let text = value:
            if text.len != 4:
                return 2
        value = none
        drop(value)
    return 0
`);

exercise(`struct Holder:
    cb: fn() -> Int

func nested(data: consume []u8) -> fn() -> Int:
    let inner: fn() -> Int = fn() -> Int:
        return data.len
    return fn() -> Int:
        return inner() + 1

func make(data: consume []u8) -> Holder:
    let f = nested(data)
    return Holder(cb: f)

func main() -> Int uses alloc, mem:
    for i in 0..<128:
        let data = core.make_u8(1048576)
        let holder = make(data)
        if holder.cb() != 1048577 || holder.cb() != 1048577:
            return 1
        if i % 2 == 0:
            drop(holder)
    return 0
`);

// The factory lends its buffer before returning it. The caller must
// retain it across both reads and release it on either return path.
exercise(`func fill(data: inout []u8, value: u8) uses mem:
    data[0] = value
    data[data.len - 1] = value

func make(value: u8) -> []u8 uses alloc, mem:
    var data = core.make_u8(1048576)
    fill(data, value)
    return data

func read(data: borrow []u8) -> Int uses mem:
    return data[0] as Int + data[data.len - 1] as Int

func forward(data: borrow []u8) -> Int uses mem:
    return read(data)

func verify(i: Int) -> Int uses alloc, mem:
    let bytes = make(i as u8)
    let first = forward(bytes)
    if i % 2 == 0:
        return first
    return first + read(bytes) - 2 * i

func main() -> Int uses alloc, mem:
    for i in 0..<128:
        if verify(i) != 2 * i:
            return 1
    return 0
`);

exercise(String.raw`func rep(n: Int) -> String uses alloc, mem:
    if n == 0:
        return "é".copy()
    let prefix = rep(n - 1)
    return prefix + "x"

func suffix() -> String uses alloc, mem:
    return "!".copy()

func join(start: String, last: consume String) -> String uses alloc, mem:
    return start + rep(3) + "\x00" + last + suffix()

func main() -> Int uses alloc, mem:
    for i in 0..<100000:
        var start = "abc".copy()
        let end = "xyz".copy()
        let result = join(start, end)
        if result != "abcéxxx\x00xyz!" || start != "abc":
            return 1
        start = start + "?"
        if start != "abc?":
            return 2
    return 0
`);

exercise(`struct Bundle:
    words: [2]String

func make() -> Bundle uses alloc, mem:
    var items: [2]String = core.collection_new<String>(2)
    let first = "abc".copy()
    items[0] = first
    let last = "de".copy()
    items[1] = last
    return Bundle(words: items)

func replace(xs: inout [2]String) -> String uses alloc, mem:
    let old = xs[0]
    let next = "test".copy()
    xs[0x0] = next
    return old

func main() -> Int uses alloc, mem:
    for i in 0..<100000:
        var b = make()
        let prior = replace(b.words)
        if prior != "abc" || b.words[0] != "test" || b.words[1] != "de":
            return 1
        b.words[0] = "again".copy()
        let moved = b
        if moved.words[0] != "again":
            return 2
        drop(moved)
    return 0
`);

exercise(`module app
import lib.core.collections.vector as vector
import lib.core.collections.deque as deque

func main() -> Int uses alloc, mem:
    var queue = deque.new<[]u8>()
    var list = vector.with_capacity<[]u8>(1)
    for i in 0..<128:
        var inner = core.collection_new<[]u8>(2)
        let bytes = core.make_u8(1048576)
        inner[0] = bytes
        var outer = core.collection_new<[][]u8>(2)
        outer[1] = inner
        var moved: [][]u8 = outer[1]
        let leaf = moved[0]
        moved[0] = leaf
        outer[1] = moved
        if outer[1][0].len != 1048576:
            return 1
        let front = core.make_u8(1048576)
        let back = core.make_u8(1048576)
        if !deque.push_front<[]u8>(queue, front) || !deque.push_back<[]u8>(queue, back):
            return 2
        deque.clear<[]u8>(queue)
        let buffer = core.make_u8(1048576)
        if !vector.push<[]u8>(list, buffer) || !vector.reserve<[]u8>(list, 2):
            return 3
        vector.clear<[]u8>(list)
        if queue.len != 0 || list.len != 0:
            return 4
    return 0
`);

exercise(`func make(data: consume []u8) -> fn() -> Int:
    return fn() -> Int:
        return data.len

func main() -> Int uses alloc, mem:
    var hooks = core.collection_new<fn() -> Int>(2)
    for i in 0..<128:
        let bytes = core.make_u8(1048576)
        let callback = make(bytes)
        hooks[1] = callback
        let moved = hooks[1]
        if moved() != 1048576:
            return 1
        hooks[1] = moved
    return 0
`);

exercise(`enum Packet:
    case data([]u8)
    case empty

struct Bag:
    items: [][]Packet
    mark: Int

func check(n: Int) -> Int uses alloc, mem:
    var bags = core.collection_new<Bag>(2)
    var table = core.collection_new<[]Packet>(2)
    var row = core.collection_new<Packet>(1)
    let bytes = core.make_u8(1048576)
    let packet = Packet.data(bytes)
    row[0] = packet
    table[0] = row
    if row.len != 1:
        return 1
    let bag = Bag(items: table, mark: n)
    bags[1] = bag
    var taken = bags[1]
    let moved = taken.items[0]
    let size: Int = match (moved[0]):
    case Packet.data(value):
        value.len
    case Packet.empty:
        0
    taken.items[0] = moved
    bags[1] = taken
    if size != 1048576 || bags[1].mark != n:
        return 2
    return 0

func main() -> Int uses alloc, mem:
    for i in 0..<128:
        if check(i) != 0:
            return 1
    return 0
`);

exercise(`val base: []u8 = fresh(1048576)
var data: []u8 = fresh(length())
var texts: [2]String = core.collection_new<String>(2)
var title: String = initial()

func initial() -> String:
    return "boot"

func length() -> Int:
    return base.len

func fresh(n: Int) -> []u8 uses alloc, mem:
    return core.make_u8(n)

func replace(buf: inout []u8, n: Int) -> Int uses alloc, mem:
    buf = fresh(n)
    buf[0] = 31u8
    return buf.len

func forward(buf: inout []u8, n: Int) -> Int uses alloc, mem:
    return replace(buf, n)

func main() -> Int uses alloc, mem:
    if title != "boot" || data.len != 1048576:
        return 1
    for i in 0..<128:
        let size = 1048576 + i
        if forward(data, size) != size || data.len != size || data[0] != 31u8:
            return 2
        data = fresh(1048576)
        title = "next".copy()
        texts[0] = "tag".copy()
    return title.len + texts[0].len - 7
`);

for (const [body, pattern] of [
  ['let alias = data\n    return alias.len', /cannot escape/],
  ['let data = 0\n    return data', /shadows/],
  ['return main()', /recursive entry/],
  ['let f: fn() -> Int = forward\n    return f()', /indirect/],
]) {
  writeFileSync(source, `var data: []u8 = core.make_u8(2)
func size() -> Int:
    return data.len
func forward() -> Int:
    return size()
func main() -> Int:
    ${body}
`);
  assert.match(evaluate(stage2, ['build', source, '-o', program], false), pattern);
}

writeFileSync(source, `var first: []u8 = core.make_u8(read())
var second: []u8 = core.make_u8(12)
func read() -> Int:
    return second.len
func main() -> Int:
    return first.len
`);
assert.match(evaluate(stage2, ['build', source, '-o', program], false), /before initialization/);

for (const body of [
  'drop(outer)\n    return inner.len',
  'let row = outer[0]\n    return inner.len',
  'outer[0] = core.collection_new<String>(2)\n    return inner.len',
  'return inner[0].len',
]) {
  writeFileSync(source, `func main() -> Int uses alloc, mem:
    var outer = core.collection_new<[]String>(1)
    var inner = core.collection_new<String>(1)
    inner[0] = "old".copy()
    outer[0] = inner
    ${body}
`);
  assert.match(evaluate(stage2, ['build', source, '-o', program], false), /use after move/);
}

writeFileSync(source, `struct Table:
    slots: []String
    len: Int

func take(table: inout Table, index: Int, other: Int) -> String? uses mem:
    if table.len <= 0:
        return none
    if !core.__collection_slot_live_internal(table.slots, other):
        return none
    let count = table.len - 1
    let removed = table.slots[index]
    table.len = count
    return removed

func main() -> Int:
    return 0
`);
assert.match(evaluate(stage2, ['build', source, '-o', program], false), /must be restored/);

for (const [body, pattern] of [
  ['let first = xs[0]\n    return xs[0x0].len', /already empty/],
  ['let first = xs[0]\n    return first.len', /must be restored/],
  ['var i = 0\n    let first = xs[i]\n    return first.len', /stable index/],
  ['var i = 0\n    let first = xs[i]\n    i += 1\n    xs[i] = first\n    return 0',
    /stable index/],
  ['var i = 0\n    let first = xs[i]\n    if i == 0:\n        return first.len\n' +
    '    xs[i] = first\n    return 0', /stable index/],
  ['let i = 0\n    let a = xs[i + 1]\n    return xs[i + 0x1].len', /already empty/],
  ['var i = 0\n    let a = xs[i]\n    return xs[1].len', /may alias/],
  ['var i = 0\n    let a = xs[i]\n    let changed = advance(i)\n    xs[i] = a\n' +
    '    return changed', /stable index/],
  ['let first = xs[0]\n    xs[0] = first\n    return first.len', /use after move/],
]) {
  writeFileSync(source, `func advance(i: inout Int) -> Int:
    i += 1
    return i

func modify(xs: inout [2]String) -> Int uses alloc, mem:
    ${body}

func main() -> Int uses alloc, mem:
    var xs: [2]String = core.collection_new<String>(2)
    xs[0] = "word".copy()
    return modify(xs)
`);
  assert.match(evaluate(stage2, ['build', source, '-o', program], false), pattern);
}

for (const [capture, after] of [
  ['data', 'return data.len'],
  ['data', 'drop(f)\n    return f()'],
  ['view', 'drop(data)\n    return f()'],
  ['view', 'return take(data) + f()'],
]) {
  writeFileSync(source, `func take(xs: consume []u8) -> Int:
    return xs.len

func main() -> Int uses alloc, mem:
    let data = core.make_u8(8)
    let view = data.prefix(3)
    let f: fn() -> Int = fn() -> Int:
        return ${capture}.len
    ${after}
`);
  assert.match(evaluate(stage2, ['check', source], false), /move|consumed|borrow/);
}

// A descriptor rotation moves each allocation once without retiring any
// intermediate value. Test the actual lengths and the contents after return.
for (const [body, pattern] of [
  ['let value: []u8? = buf\n    return buf.len', /use after move/],
  ['var row = Row(data: make_u8(8))\n    row.data = buf\n    return buf.len', /use after move/],
  ['if buf.len > 0:\n        let buf = make_u8(8)\n    return 0', /duplicate local/],
]) {
  writeFileSync(source, `struct Row:
    data: []u8
func main() -> Int uses alloc, mem:
    let buf = make_u8(16)
    ${body}
`);
  assert.match(evaluate(stage2, ['check', source], false), pattern);
}

for (const [body, pattern] of [
  ['if flag:\n        return Row(data: a, other: b)\n    return Row(data: b, other: a)',
    /mixes region provenance/],
  ['let buf = make_u8(4)\n    return Row(data: buf, other: buf)', /aliased fields/],
]) {
  writeFileSync(source, `struct Row:
    data: []u8
    other: []u8
func choose(flag: Bool, a: []u8, b: []u8) -> Row uses alloc, mem:
    ${body}
func main() -> Int:
    return 0
`);
  assert.match(evaluate(stage2, ['check', source], false), pattern);
}

exercise(`enum Callback:
    case ready(fn() -> Int)
    case absent
func measured(keep: Bool) -> Int uses alloc, mem:
    var current = Callback.absent
    for i in 0..<3:
        let data = core.make_u8(524288)
        let next: fn() -> Int = fn() -> Int:
            return data.len
        current = Callback.ready(next)
    if !keep:
        current = Callback.absent
    match current:
    case Callback.ready(read):
        return read() - 524288
    case Callback.absent:
        return 0
func main() -> Int uses alloc, mem:
    for i in 0..<64:
        if measured(i % 2 == 0) != 0:
            return 1
    return 0
`);

exercise(`func rotate(a: inout []u8, b: inout []u8, c: inout []u8) -> Int:
    let saved = a
    a = b
    b = c
    c = saved
    return 0

func main() -> Int uses alloc, mem:
    var a = core.make_u8(131072)
    var b = core.make_u8(65536)
    var c = core.make_u8(32768)
    a[1] = 3
    b[1] = 5
    c[1] = 7
    rotate(a, b, c)
    if a.len != 65536 || b.len != 32768 || c.len != 131072:
        return 1
    if a[1] != 5 || b[1] != 7 || c[1] != 3:
        return 2
    drop(a)
    drop(b)
    drop(c)
    return 0
`);

for (const moves of ['a = b', 'a = b\n    b = a\n    return 0',
                     'a = b\n    b = core.make_u8(4)']) {
  writeFileSync(source, `func incomplete(a: inout []u8, b: inout []u8) -> Int uses alloc, mem:
    let saved = a
    ${moves}
    return 0
func main() -> Int uses alloc, mem:
    var a = core.make_u8(1)
    var b = core.make_u8(2)
    return incomplete(a, b)
`);
  assert.match(evaluate(stage2, ['check', source], false), /owned allocation|rotation/);
}

exercise(`enum Packet:
    case empty
    case value([]u8)
func main() -> Int uses alloc, mem:
    for i in 0..<256:
        let packet = Packet.value(core.make_u8(1048576))
        match packet:
        case Packet.value(bytes):
            drop(bytes)
        case Packet.empty:
            return 1
    return 0
`);

// Moving an aggregate through a throwing, optional result must rebase both
// region headers. Its heap descriptor has a separate cleanup obligation.
exercise(`struct Pair:
    left: island
    code: Int
    right: island
struct Packet:
    pair: Pair
    data: []u8
    status: Int
enum Failure:
    case absent

func fill() -> []u8 uses alloc, mem:
    var data = core.make_u8(65536)
    var n = 0
    while n < data.len:
        data[n] = 9
        n += 4096
    return data

func validate(reject: Bool) -> Int throws Failure:
    if reject:
        throw Failure.absent
    return 0

func forward(packet: consume Packet, status: Int) -> Packet:
    return packet

func create(mode: Int) -> Packet? throws Failure uses alloc, islands, mem:
    unsafe:
        if mode == 0:
            return none
        let pair = Pair(left: core.island_new(65536), code: 12, right: core.island_new(65536))
        let data = fill()
        if mode == 1:
            throw Failure.absent
        let packet = Packet(pair: pair, data: data, status: try validate(mode == 3))
        return forward(packet, try validate(mode == 4))

func inspect(mode: Int) -> Int throws Failure uses alloc, islands, mem:
    unsafe:
        let result = try create(mode)
        if let packet = result:
            var a = core.island_make_u8(packet.pair.left, 8)
            var b = core.island_make_u8(packet.pair.right, 8)
            a[0] = 8
            b[0] = 13
            if a[0] + b[0] + packet.data[4096] + packet.pair.code != 42 || mode != 2:
                return 1
        else if mode != 0:
            return 2
        drop(result)
        return 0

func main() -> Int uses alloc, islands, mem:
    var n = 0
    while n < 2048:
        let mode = n % 5
        let status = catch inspect(mode):
        case Failure.absent:
            7
        if mode == 0 || mode == 2:
            if status != 0:
                return status
        else if status != 7:
            return 3
        n += 1
    return 0
`);

console.log('Managed values: moves, closure ownership and bounded heap passed.');
