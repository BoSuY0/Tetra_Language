// Compare wraparound and joins against an independent integer oracle.
// Every product runs, including the ordinary non-optimizing path.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'scalar-'));
const src = join(dir, 'scalar.t4');
let sequence = 0;

function execute(source, flags = ['-O3'], expected = 0) {
  const path = join(dir, 'app' + ++sequence);
  writeFileSync(src, 'module scalar\n\n' + source);
  evaluate(stage2, ['build', ...flags, src, '-o', path]);
  const r = spawnSync(path, [], { env: {}, timeout: 5000, encoding: 'utf8' });
  assert.ifError(r.error);
  assert.equal(r.signal, null);
  assert.equal(r.status, expected, source + '\n' + r.stderr);
  assert.equal(r.stdout, '');
  return readFileSync(path);
}

function math(signed, width) {
  const suffix = signed && width === 32 ? '' : (signed ? 'i' : 'u') + width;
  const ty = suffix || 'Int';
  const wrap = n => (signed ? BigInt.asIntN : BigInt.asUintN)(width, n);
  const number = n => wrap(n) + suffix;
  const seed = wrap(0xffedf021ba8900e1n);
  const product = width === 64 ? 0x1a7b239d48800f39n : 22783n;
  const mask = wrap(0x78890558ffff7fc5n);
  let a = seed, b = mask, c = seed, d = seed, e = mask, f = seed;
  for (let i = 0n; i < 47n; i++) {
    a = wrap(a * product);
    a = wrap(a + b);
    b = wrap(b ^ a);
    c = wrap(wrap(c >> 17n) + d);
    d = wrap(d / 8n + i);
    const u = BigInt.asUintN(width, e);
    e = wrap((u << 13n | u >> BigInt(width - 13)) ^ f);
    if ((a < b && c !== e) || (d > c && a !== mask)) f = wrap(f - c);
    else f = wrap(f | a);
  }
  return `func update(seed: ${ty}, mask: ${ty}) -> Int:
    var a = seed
    var b = mask
    var c = seed
    var d = seed
    var e = mask
    var f = seed
    var i: Int = 0
    while i < 47:
        a = a * ${number(product)}
        a = a + b
        b = b ^ a
        c = (c >> 17) + d
        d = d / ${number(8n)} + i as ${ty}
        e = core.rotl(e, 13) ^ f
        if (a < b && c != e) || (d > c && a != ${number(mask)}):
            f = f - c
        else:
            f = f | a
        i += 1
    if a != ${number(a)} || b != ${number(b)}:
        return 1
    if c != ${number(c)} || d != ${number(d)}:
        return 2
    if e != ${number(e)} || f != ${number(f)}:
        return 3
    return 0

func main() -> Int:
    return update(${number(seed)}, ${number(mask)})
`;
}

for (const width of [32, 64]) {
  for (const signed of [true, false]) {
    const source = math(signed, width);
    execute(source, ['-O0']);
    const bytes = execute(source);
    assert.deepEqual(execute(source, ['-O3', '--no-sse']), bytes);
  }
}

const calls = `func exchange(xs: inout []i32, n: Int, a: Int, b: Int) -> void
uses mem:
    if n > 0:
        xs[0] = xs[0] + a
        exchange(xs, n - 1, b, a)

func visit(n: Int, next: inout Int) -> Int:
    var total = 0
    var i = 0
    while i < n:
        total += i
        i += 1
    next += 3
    return total

func transfer(xs: inout []i32, size: Int) -> Int
uses mem:
    var total = xs[0]
    var i = 1
    var alias = 0
    while i < size:
        xs[i] = xs[i - 1] + i
        let add = visit(i, alias)
        total = total + xs[i] + alias + add
        i += 1
    var lo = 0
    var hi = size - 1
    while lo < hi:
        let item = xs[lo]
        xs[lo] = xs[hi]
        xs[hi] = item
        lo += 1
        hi -= 1
    return total

func main() -> Int
uses alloc, mem:
    var xs = core.make_i32(5)
    xs[0] = 2
    if transfer(xs, 5) != 70:
        return 4
    if xs[0] != 12 || xs[4] != 2 || xs[2] != 5:
        return 5
    exchange(xs, 1000001, 2, 5)
    if xs[0] != 3500014:
        return 6
    return 0
`;
execute(calls);
execute(calls, ['-O3', '--allocator=global']);
execute(calls.replace('1000001', '11').replace('3500014', '49'), ['-O0']);
console.log('Scalar expressions, signed division, aliases, loop registers and self calls passed.');

// Include unknown entry states and a value read after the loop. Change
// the sign, remaining length and digit at every position of the batch.
const machine = `func parse(data: []u8, seed: Int, initial: Int) -> Int
uses mem:
    var state = initial
    var total = seed
    for code in data:
        let term: u32 = code as u32 - 35u32
        if state == 1:
            if term <= 4u32:
                if total > 65535:
                    return -301
                total = total * 6 + term as i32
                continue
            state = 0
        if state == 0 && code == 42:
            state = 1
        else if code == 37:
            state = 2
        else:
            if state == 2:
                break
            state = 0
    return total * 3 + state

func main() -> Int
uses alloc, mem:
    var data = core.make_u8(12)
`;
function parse(data, total, state) {
  for (const code of data) {
    if (state === 1) {
      const term = code - 35;
      if (term >= 0 && term <= 4) {
        if (total > 65535) return -301;
        total = (total * 6 + term) | 0;
        continue;
      }
      state = 0;
    }
    if (state === 0 && code === 42) state = 1;
    else if (code === 37) state = 2;
    else if (state === 2) break;
    else state = 0;
  }
  return (total * 3 + state) | 0;
}

let body = '';
let checks = 0;
const bytes = [42, 35, 36, 38, 35, 37, 38, 39, 37, 34, 42, 36];
function change(i, value) {
  bytes[i] = value;
  body += `    data[${i}] = ${value}\n`;
}
function trial(n, seed, state) {
  const result = parse(bytes.slice(0, n), seed, state);
  const input = `core.slice_prefix_u8(data, ${n})`;
  body += `    if parse(${input}, ${seed}, ${state}) != ${result}:\n        return ${++checks}\n`;
}
bytes.forEach((x, i) => change(i, x));
for (let i = 0; i <= bytes.length; ++i) {
  for (const seed of [0, -2, 7, 65535, 65536]) trial(i, seed, 0);
}
for (const state of [1, 2, 9]) trial(bytes.length, 1, state);
for (let i = 1; i < 8; i++) {
  const original = bytes[i];
  for (const code of [12, 40, 42, 255]) {
    change(i, code);
    trial(i + 1, 0, 0);
    trial(9, 0, 0);
  }
  change(i, original);
}
const program = machine + body + '    return 0\n';
execute(program, ['-O0']);
const code = execute(program);
let steps = 0;
for (let i = 0; i + 3 < code.length; ++i) {
  if (code[i] === 0x45 && code[i + 1] === 0x6b && code[i + 3] === 6) steps++;
}
assert.ok(steps >= 4, 'expected a guarded group of accumulator updates');
console.log(checks + ' collection, transition, overflow and exit checks passed.');

// Exercise both edges of a rotating scan. The failing element can
// be the initial one or the first access after changing the index.
const scans = `func locate(xs: inout []i32, a: Int, b: Int, key: Int) -> Int
uses mem:
    var lo = a
    var hi = b
    var limit = key
    if limit == 0:
        limit = xs[2]
    while xs[lo] < limit:
        lo = lo + 1
    while xs[hi] > limit:
        hi = hi - 1
    if lo <= hi && xs[lo] >= limit:
        if lo > hi:
            return -1
        return lo * 100 + hi
    return -2

func main() -> Int
uses alloc, mem:
    var data = core.make_i32(5)
    data[0] = -2000000000
    data[1] = -9
    data[2] = -9
    data[3] = 11
    data[4] = 2000000000
    if locate(data, 0, 4, 0) != 102 || locate(data, 2, 1, -9) != -2:
        return 1
    if locate(data, 0, 4, 11) != 303 || locate(data, 1, 1, -9) != 101:
        return 2
    return 0
`;
for (const flags of [['-O0'], ['-O3'], ['-O3', '--allocator=arena']]) {
  execute(scans, flags);
  for (const args of ['-1, 4, -9', '0, 5, -9', '0, 4, 2100000000', '4, 4, -2100000000']) {
    execute(scans.replace('0, 4, 0', args), flags, 70);
  }
}

// A one-argument leaf can save the merged value, reload it and
// shift again. Preserve the signedness and both halves of the word.
function shifts(signed, bits) {
  const wrap = n => (signed ? BigInt.asIntN : BigInt.asUintN)(bits, n);
  const ty = (signed ? 'i' : 'u') + bits;
  const literal = n => wrap(n) + (ty === 'i32' ? '' : ty);
  const factor = wrap(0x16b753408badc639n);
  const seed = wrap(0xd27547bcfec16ab3n);
  let expected = seed;
  for (let j = 0; j < 29; j++) {
    const a = wrap(expected ^ (expected >> 13n));
    const b = wrap(a * factor);
    const c = wrap(b + (b << 7n));
    expected = wrap(c | (c >> 17n));
  }
  return `func fold(x: ${ty}) -> ${ty}:
    let a = x ^ (x >> 13)
    let b = a * ${literal(factor)}
    let c = b + (b << 7)
    return c | (c >> 17)

func main() -> Int:
    var value = ${literal(seed)}
    var i = 0
    while i < 29:
        value = fold(value)
        i += 1
    if value != ${literal(expected)}:
        return 17
    return 0
`;
}
for (const bits of [32, 64]) {
  for (const signed of [true, false]) {
    const source = shifts(signed, bits);
    execute(source, ['-O0']);
    execute(source);
    execute('@inline(never)\n' + source);
  }
}
console.log('Checked scan entry, both back edges, negative indices and shift merges passed.');

// Check live values after an equal-index exchange, a wrapped limit,
// a changing limit and signed operands in an affine index expression.
const windows = `func mirror(xs: inout []i32, n: Int) -> Int
uses mem:
    var lo = 0
    var hi = n - 1
    var sum = 0
    while lo <= hi:
        let old = xs[lo]
        xs[lo] = xs[hi]
        xs[hi] = old
        sum += old
        lo += 1
        hi -= 1
    return sum

func total(xs: []i32, n: Int) -> Int
uses mem:
    var i = 0
    var limit = n
    var result = 0
    while i < limit + 1:
        result = result - (xs[i + 1] * 3 + xs[i])
        limit -= 1
        i += 1
    return result

func main() -> Int
uses alloc, mem:
    var xs = core.make_i32(5)
    xs[0] = -1000
    xs[1] = -2
    xs[2] = 27
    xs[3] = 50
    xs[4] = 9
    if mirror(xs, 5) != -975 || xs[4] != -1000 || xs[2] != 27:
        return 3
    if total(xs, 2147483647) != 0 || total(xs, 3) != -290:
        return 4
    return 0
`;
for (const flags of [['-O0'], ['-O3'], ['-O3', '--allocator=arena']]) {
  execute(windows, flags);
  execute(windows.replace('mirror(xs, 5)', 'mirror(xs, 6)'), flags, 70);
  execute(windows.replace('total(xs, 3)', 'total(xs, 8)'), flags, 70);
}
console.log('Indexed exchanges, saved elements, wrapped limits and affine operands passed.');

// A signed counter can cross zero or start close to either end of
// the i32 range. Exercise the value seen inside and after every trip.
const spans = [[0, 0], [8, 3], [-7, -6], [-7, 0], [-6, 2], [2, 13], [1, 97],
  [-2147483647, -2147483640], [2147483637, 2147483647]];
function counted(change) {
  const calls = [];
  for (const [first, last] of spans) {
    let i = first;
    let stop = last;
    let sum = 3;
    while (i < stop) {
      sum = (Math.imul(sum, 19) + i) | 0;
      if (change) stop--;
      i++;
    }
    const want = (sum ^ i ^ stop) | 0;
    calls.push('    if fold(' + first + ', ' + last + ') != ' + want + ':\n        return 9');
  }
  return `func fold(first: Int, last: Int) -> Int:
    var i = first
    var stop = last
    var sum = 3
    while i < stop:
        sum = sum * 19
        sum = sum + i${change ? '\n        stop = stop - 1' : ''}
        i = i + 1
    return sum ^ i ^ stop

func main() -> Int:
${calls.join('\n')}
    return 0
`;
}
for (const change of [false, true]) {
  execute(counted(change), ['-O0']);
  execute(counted(change), ['-O3']);
}
console.log('Odd, even, empty and decreasing bounds and signed loop counters passed.');
