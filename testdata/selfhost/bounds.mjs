// Validate each removal against the IR, the actual machine guard and the program result.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'bounds-'));
const src = join(dir, 'matrix.t4');
let count = 0;

function build(text, level, status, compare = false) {
  const file = join(dir, 'matrix' + ++count);
  writeFileSync(src, text);
  evaluate(stage2, ['build', level, '--emit-proof', '--no-sse', src, '-o', file]);
  const report = JSON.parse(readFileSync(file + '.proof.json', 'utf8'));
  const ops = new Map(report.plir.funcs.flatMap(f => f.ops.map(op => [op.id, op])));
  const checks = report.bounds.functions.flatMap(f => f.sites);
  const proofs = new Map(report.proofs.map(p => [p.proof_id, p]));
  assert.equal(proofs.size, report.proofs.length);
  assert.equal(checks.length, report.bounds.totals.left + proofs.size);
  assert.equal(report.bounds.totals.removed, proofs.size);
  for (const site of checks) {
    const id = Number(site.site.split(':op')[1]);
    assert.equal(ops.get(id).bounds_check, !site.removed);
    if (site.removed) {
      const proof = proofs.get(site.proof_id);
      assert.equal(proof.dominates, 'bounds_check op' + id);
      assert.equal(proof.removed_bounds_check, true);
      assert.ok(proof.guard && proof.fact && proof.reason);
    } else {
      assert.equal(site.proof_id, undefined);
    }
  }
  // The heap runtime also has guarded accesses. Isolate the application
  // instructions with the arena allocator and execute both products.
  const arena = file + '.arena';
  evaluate(stage2, ['build', level, '--no-sse', '--allocator=arena', '--emit-proof',
    '-o', arena, src]);
  const arenaProof = JSON.parse(readFileSync(arena + '.proof.json', 'utf8'));
  assert.deepEqual(arenaProof.bounds.totals, report.bounds.totals);
  // Linux x64: compare the index with the length word and jump on >= (unsigned).
  const code = readFileSync(arena).toString('hex');
  const guards = code.match(/483b48f80f83/g) || [];
  assert.equal(guards.length, report.bounds.totals.left);
  for (const target of [file, arena]) {
    const r = spawnSync(target, [], { cwd: dir, env: {}, timeout: 3000 });
    assert.ifError(r.error);
    assert.equal(r.status, status, text + '\n' + r.stderr);
  }
  if (compare) {
    evaluate(stage0, ['build', level, '-o', file + '.ref', src]);
    assert.equal(evaluate(file + '.ref', []), '');
  }
  return report;
}

function sites(report, name) {
  const fn = report.bounds.functions.find(f => f.function === 'matrix.' + name);
  assert.ok(fn, name);
  return fn.sites;
}

const matrix = `module matrix

func main() -> Int
uses alloc, mem:
    var a: []i32 = core.make_i32(9)
    var b: []i32 = core.make_i32(9)
    var c: []i32 = core.make_i32(9)
    a[0] = 6
    b[0] = 7
    var row: Int = 0
    while row < 3:
        var col: Int = 0
        while col < 3:
            var k: Int = 0
            var total: Int = 0
            while k < 3:
                total = total + a[row * 3 + k] * b[k * 3 + col]
                k = k + 1
            c[row * 3 + col] = total
            col = col + 1
        row = row + 1
    return c[0] - 42
`;
const optimized = build(matrix, '-O3', 0, true);
assert.equal(optimized.bounds.totals.left, 0);
const keys = optimized.proofs.map(p => p.proof_id);
for (const path of ['row_k:a', 'k_col:b', 'row_col:c']) {
  assert.ok(keys.some(k => k.startsWith('proof:affine-const:' + path + ':')), path);
}
assert.equal(build(matrix, '-O0', 0).bounds.totals.removed, 0);
for (const [from, to, code] of [
  ['a[row * 3', 'a[row * 4', 70],
  ['k < 3', 'k <= 3', 70],
  ['col + 1', 'col + 2', 0],
  ['row: Int = 0', 'row: Int = -1', 70],
  ['row * 3 + col', 'row * 2147483647 + col', 70],
]) {
  const report = build(matrix.replace(from, to), '-O3', code);
  assert.ok(report.bounds.totals.left > 0, to);
}

const loop = `module matrix

func get(xs: []i32, i: Int) -> Int
uses mem:
    if i >= 0 && i < xs.len:
        return xs[i]
    return 0

func sum(xs: []i32) -> Int
uses mem:
    let limit = xs.len
    var total = 0
    var i = 0
    while i < limit:
        total += xs[i]
        i = 1 + i
    return total

pub func main() -> Int
uses alloc, mem:
    var xs = core.make_i32(2)
    xs[0] = 9
    return sum(xs) + get(xs, -1) - 9
`;
const normal = build(loop, '-O3', 0, true);
assert.equal(sites(normal, 'get')[0].reason, 'removed_by_branch_guard');
const access = sites(normal, 'sum')[0];
assert.equal(access.reason, 'removed_by_while_range');
const proof = normal.proofs.find(p => p.proof_id === access.proof_id);
assert.equal(proof.guard, 'i < xs.len');
assert.match(proof.fact, /i in \[0, xs.len\); derivation: non_negative, less_than_len/);

const unsafe = loop.replace('let limit', 'var limit')
    .replace('total +=', 'limit += 1\n        total +=');
assert.equal(sites(build(unsafe, '-O3', 70), 'sum')[0].removed, false);
const noLower = loop.replace('i >= 0 && ', '');
assert.equal(sites(build(noLower, '-O3', 70), 'get')[0].reason,
    'left_missing_non_negative_lower_bound');
const after = loop.replace('return xs[i]\n    return 0', 'let j = i\n    return xs[i]');
assert.equal(sites(build(after, '-O3', 70), 'get')[0].reason, 'left_guard_not_dominating');
const rebind = loop
    .replace('let limit = xs.len', 'var view = xs\n    let limit = view.len')
    .replace('total += xs[i]', 'view = xs.prefix(1)\n        total += view[i]');
assert.equal(sites(build(rebind, '-O3', 70), 'sum')[0].removed, false);

const invalidChain = `module matrix

func main() -> Int:
    let view = core.string_suffix(core.string_window("abc", 4, 0), 0)
    var total = 0
    for ch in view:
        total += ch
    return total
`;
assert.equal(sites(build(invalidChain, '-O3', 70), 'main')[0].removed, false);

const caller = loop.replace('sum(xs: []i32)', 'sum(xs: []i32, limit: Int)')
    .replace('    let limit = xs.len\n', '').replace('sum(xs)', 'sum(xs, 2)');
assert.equal(sites(build(caller, '-O3', 0), 'sum')[0].reason, 'removed_by_call_boundary_range');
for (const [from, to, status] of [
  ['pub func main', 'func main', 0],
  ['func sum', 'pub func sum', 0],
  ['sum(xs, 2)', 'sum(xs, 3)', 70],
]) {
  assert.equal(sites(build(caller.replace(from, to), '-O3', status), 'sum')[0].removed, false);
}
console.log('Native bounds: affine indices, call sites, guards, mutations and traps passed.');

// A checked read proves just the same address on this straight-line
// path. Loading the right-hand side must finish before the store.
const reorder = `module matrix

@inline(never)
func count() -> Int:
    return 3

func change(values: inout []i32, a: Int, b: Int) -> void
uses mem:
    var i = a
    let temp = values[i]
    values[i] = values[b]
    values[b] = temp

func main() -> Int
uses alloc, mem:
    var values = core.make_i32(count())
    values[0] = 7
    values[2] = -3
    change(values, 0, 2)
    if values[0] != -3 || values[2] != 7:
        return 13
    return 0
`;
const changed = build(reorder, '-O3', 0, true);
const checked = sites(changed, 'change');
assert.deepEqual(checked.map(s => s.removed), [false, false, true, true]);
for (const [j, site] of checked.slice(2).entries()) {
  assert.equal(site.reason, 'removed_by_checked_read');
  const proof = changed.proofs.find(p => p.proof_id === site.proof_id);
  assert.equal(proof.guard_op, Number(checked[j].site.split(':op')[1]));
}
for (const before of ['i = -1', 'if a == 0:\n        i = 3', 'i = b + 1']) {
  const text = reorder.replace('    values[i] =', '    ' + before + '\n    values[i] =');
  assert.equal(sites(build(text, '-O3', 70), 'change')[2].removed, false);
}
for (const args of ['-1, 2', '0, 3']) {
  build(reorder.replace('0, 2)', args + ')'), '-O3', 70);
}
console.log('Store proofs, intervening mutation, joins and both checked operands passed.');

// The final iteration must read the element on every path to the
// second access. Neither a skipped scan nor a changed index qualifies.
const live = `module matrix

@inline(never)
func count() -> Int:
    return 4

@inline(never)
func last(values: inout []i32, start: Int, limit: Int) -> Int
uses mem:
    var i = start
    while values[i] < limit:
        i = i + 1
    if start != i:
        return values[i]
    return -1

func main() -> Int
uses alloc, mem:
    var values = core.make_i32(count())
    values[0] = -3
    values[1] = -1
    values[2] = 12
    if last(values, 0, 2) != 12 || last(values, 2, 2) != -1:
        return 5
    return 0
`;
const scanProof = build(live, '-O3', 0, true);
const ends = sites(scanProof, 'last');
assert.deepEqual(ends.map(s => s.removed), [false, true]);
const scanGuard = scanProof.proofs.find(p => p.proof_id === ends[1].proof_id);
assert.equal(scanGuard.guard_op, Number(ends[0].site.split(':op')[1]));
build(live.replace('0, 2)', '0, 13)'), '-O3', 70);
for (const onExit of ['i = 4', 'if i == 2:\n        i = -1', 'while i < 4:\n        i += 1']) {
  const text = live.replace('    if start != i:', '    ' + onExit + '\n    if start != i:');
  assert.equal(sites(build(text, '-O3', 70), 'last')[1].removed, false);
}
const bypass = live.replace('while values[i] < limit:', 'while i < 4 && values[i] < limit:')
  .replace('0, 2)', '0, 13)');
assert.equal(sites(build(bypass, '-O3', 70), 'last')[1].removed, false);
console.log('Dominating reads, different scan exits, joins and rechecked index updates passed.');
