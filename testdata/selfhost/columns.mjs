// Check both the field representation and the executed vector prefix + scalar tail.
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'column-layout-'));
const src = join(dir, 'rows.t4');
let sequence = 0;

function execute(source, flags = ['-O3']) {
  writeFileSync(src, source);
  const exe = join(dir, 'run' + ++sequence);
  evaluate(stage2, ['build', ...flags, src, '-o', exe]);
  evaluate(exe, []);
  const code = readFileSync(exe);
  const rw = evaluate('readelf', ['-lW', exe]).split('\n').find(s => /LOAD.* RW /.test(s));
  const bytes = Number(rw.trim().split(/\s+/)[5]);
  // An unaligned four-lane store indexed by the current row.
  const lanes = code.includes(Buffer.from('f30f7f84be', 'hex'));
  return { bytes, lanes };
}

const rows = `module rows

struct Sample:
    x: Int
    delta: Int
    bias: Int
    stamp: u64

var samples: [37]Sample

func fill(key: u32) -> void:
    for i in 0..<samples.len:
        samples[i] = Sample(
            x: i + 7,
            delta: (key & 255u32) as i32 - 128,
            bias: (key & 65535u32) as i32,
            stamp: i as u64,
        )

func change(unknown: Int) -> void:
    samples[0] = samples[1]
    for i in 0..<samples.len:
        var row = samples[i]
        row.x = row.x * 19 + row.delta + row.bias
        samples[i] = row

pub func main() -> Int:
    fill(65024u32)
    change(65000)
    for i in 0..<samples.len:
        let row = samples[i]
        var previous = i
        if i == 0:
            previous = 1
        if row.x != (previous + 7) * 19 - 128 + 65024:
            return 1
        if row.delta != -128 || row.bias != 65024 || row.stamp != previous as u64:
            return 2
    return 0
`;
const tight = execute(rows);
assert.equal(tight.lanes, true);
for (const mode of [['-O0'], ['-O1'], ['-O3', '--no-sse']]) {
  assert.equal(execute(rows, mode).lanes, false);
}
const source = 'samples[0] = samples[1]';
function expanded(expr, value) {
  return rows.replace(source, source + '\n    ' +
      'samples[0] = Sample(x: 8, delta: ' + expr + ', bias: 65024, stamp: 1u64)')
      .replace('if row.x !=', 'var d = -128\n        if i == 0:\n            d = ' + value +
          '\n        if row.x !=')
      .replace('* 19 - 128', '* 19 + d').replace('row.delta != -128', 'row.delta != d');
}
// Include the zero initializer, and widen only the column whose range changed.
// 37 rows * (4 + width + 2 + 8), rounded up to an 8-byte boundary.
for (const [expr, value, width] of [
  ['127', 127, 1], ['128', 128, 2], ['-129', -129, 2], ['32768', 32768, 4],
  ['unknown', 65000, 4],
]) {
  const observed = execute(expanded(expr, value));
  assert.equal(observed.lanes, true);
  const padded = w => (37 * (14 + w) + 7) & ~7;
  assert.equal(observed.bytes - tight.bytes, padded(width) - padded(1));
}

const first = 'row.x = row.x * 19 + row.delta + row.bias';
const pair = rows.replace(first, first + '\n        row.bias = row.x ^ row.bias')
    .replace('row.bias != 65024', 'row.bias != (row.x ^ 65024)');
assert.equal(execute(pair).lanes, true);
assert.equal(execute(pair, ['-O3', '--no-sse']).lanes, false);
assert.equal(execute(rows.replace('struct Sample', 'repr(C) struct Sample')).lanes, false);
// The optimizer must not start at zero if only a suffix is updated.
const suffix = rows.replace(source + '\n    for i in 0', source + '\n    for i in 1')
    .replace('previous = 1', 'if row.x != 8:\n                return 3\n            continue');
assert.equal(execute(suffix).lanes, false);
const divide = rows.replace(first, first + ' + 0 / row.x');
assert.equal(execute(divide).lanes, false);
const observed = rows.replace('samples[i] = row',
    'samples[i] = row\n        if row.bias != 65024:\n            return');
assert.equal(execute(observed).lanes, false);

// Exercise different starts and tails, four live expression operands,
// repeated writes to the same field, wraparound and signed products.
for (const n of [1, 3, 4, 5, 17, 64, 67]) {
  const program = `module rows

struct Record:
    x: Int
    y: Int
    z: Int
    bias: Int

var rows: [${n}]Record

func initial(i: Int) -> Int:
    return (i * 18571373 + 73) ^ 809147

pub func main() -> Int:
    for i in 0..<rows.len:
        rows[i] = Record(x: initial(i), y: i - 39, z: i * 179, bias: 16997)
    for i in 0..<rows.len:
        var v = rows[i]
        v.x = (v.x | 1) * v.y
        v.z = v.z - (v.x ^ (v.x + v.y))
        v.y = v.y + (v.x - (v.z + v.bias))
        v.x = v.x * v.y - v.z
        rows[i] = v
    for i in 0..<rows.len:
        let a = (initial(i) | 1) * (i - 39)
        let z = i * 179 - (a ^ (a + (i - 39)))
        let y = i - 39 + (a - (z + 16997))
        if rows[i].x != a * y - z || rows[i].y != y || rows[i].z != z:
            return 1
        if rows[i].bias != 16997:
            return 2
    return 0
`;
  assert.equal(execute(program).lanes, n >= 4);
}
console.log('Native column widths, signed lanes, sequential updates and tails passed.');
