import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, symlinkSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'reports-'));
const src = join(dir, 'sample.t4');
const contract = join(dir, 'contract.json');
let sequence = 0;

function build(file, flags, failure) {
  const exe = join(dir, 'app' + ++sequence);
  const args = ['build', '-O3', '-I', '.', ...flags, '-o', exe, file];
  if (failure) {
    const reason = evaluate(stage2, args, false);
    assert.match(reason, failure);
    assert.equal(existsSync(exe), false);
  } else {
    evaluate(stage2, args);
  }
  return exe;
}

function get(app, suffix) {
  return JSON.parse(readFileSync(app + '.' + suffix + '.json', 'utf8'));
}

const sample = `module sample

func index(n: Int) -> Int
uses alloc, mem:
    var data = core.make_i32(n)
    data[0] = 7
    return data[0]

func main() -> Int
uses alloc, mem:
    let n = 4
    var small = core.make_i32(n)
    small[0] = 3
    var large = core.make_i32(5000)
    large[42] = small[0] + index(10)
    return large[42] - 10
`;
writeFileSync(src, sample);
const opts = ['--explain', '--emit-memory-report', '--memory-budget', '20016'];
const app = build(src, opts);
assert.equal(evaluate(app, []), '');
const again = build(src, opts);
assert.deepEqual(readFileSync(app), readFileSync(build(src, [])));
const reports = ['alloc', 'alloc.calls', 'bounds', 'plir', 'proof', 'backend', 'actor-transfer',
  'layout', 'perf', 'ram-contract', 'memory', 'memory-grade', 'proof-store-summary',
  'heap-blockers', 'copy-blockers', 'memory-runtime'];
for (const key of reports) assert.deepEqual(get(app, key), get(again, key));
for (const key of ['plir', 'alloc', 'explain', 'ram-contract']) {
  assert.match(readFileSync(app + '.' + key + '.txt', 'utf8'), /sample.main/);
}
const pipeline = get(app, 'validation-pipeline-coverage').entries;
assert.ok(pipeline.some(x =>
  x.artifact_path === app && x.validators?.includes('opt.stack.verify')));
const ram = get(app, 'ram-contract');
assert.deepEqual(ram.summary, {
  artifact_grade: 'M5', row_count: 3, copy_rows: 0, heap_rows: 2,
  unbounded_rows: 1, budget_bytes: 20016
});
assert.deepEqual(ram.rows.map(x => x.placement), ['heap_unbounded', 'stack', 'heap_bounded']);
assert.deepEqual(ram.rows[1].proof_ids, [ram.proofs[0].proof_id]);
assert.deepEqual(ram.proofs, get(app, 'proof-store-summary').proofs);
assert.deepEqual(ram.summary, get(app, 'memory-grade').summary);
assert.equal(get(app, 'heap-blockers').rows.length, 2);
assert.equal(get(app, 'copy-blockers').rows.length, 0);
assert.deepEqual(get(app, 'alloc').summary.storage_classes, { Heap: 2, Stack: 1 });
const calls = get(app, 'alloc.calls').functions;
assert.deepEqual(calls.find(f => f.function === 'sample.main').internal_calls, ['sample.index']);
const mem = get(app, 'memory');
assert.equal(mem.schema_version, 'tetra.memory-report.v2');
assert.deepEqual(mem.rows.map(x => x.source_fact_id), ram.rows.map(x => x.source_fact_id));
assert.equal(mem.domain_summaries[0].row_count, 3);
const plir = get(app, 'plir');
const ops = plir.funcs.flatMap(f => f.ops);
assert.equal(ops.filter(x => x.kind === 'frame_slice').length, 1);
assert.equal(ops.filter(x => x.kind === 'new').length, 2);
const proofs = get(app, 'proof');
const bounds = get(app, 'bounds');
assert.deepEqual(proofs.plir, plir);
assert.deepEqual(proofs.bounds, bounds);
assert.deepEqual(bounds.totals, { removed: 2, left: 4 });
const accesses = bounds.functions.flatMap(x => x.sites);
assert.equal(accesses.length, 6);
for (const access of accesses) {
  assert.ok(access.site.startsWith(src + ':'));
  assert.equal(ops.find(x => x.id === Number(access.site.split(':op')[1])).bounds_check,
    !access.removed);
  if (access.removed) {
    assert.equal(proofs.proofs.find(p => p.proof_id === access.proof_id).fact, '0 in [0, 4)');
  }
}
build(src, ['--fail-if-heap', '--diagnostics=json'], /TETRA4100.*RAM_CONTRACT_HEAP/s);
build(src, ['--fail-if-unbounded'], /RAM_CONTRACT_UNBOUNDED/);
build(src, ['--memory-budget=20015'], /RAM_CONTRACT_BUDGET/);
build(src, ['--memory-budget=19 KB'], /RAM_CONTRACT_BUDGET/);
build(src, ['--fail-if-copy', '--memory-budget=20K']);
for (const value of ['-2', '1bB', '123kiB', '9223372036854775807mb', '9223372036854775808']) {
  build(src, ['--memory-budget', value], /expected a byte count/);
}

function enforce(policy, reason) {
  writeFileSync(contract, typeof policy === 'string' ? policy : JSON.stringify(policy));
  build(src, ['--ram-contract', contract], reason);
}
enforce({ schema_version: 'tetra.ram-contract-file.v1', max_grade: 'M5' });
enforce({ fail_if_heap: true }, /RAM_CONTRACT_HEAP/);
enforce({ max_grade: 'M4' }, /RAM_CONTRACT_GRADE/);
enforce({ fail_if_unbounded: true }, /RAM_CONTRACT_UNBOUNDED/);
enforce({ memory_budget_bytes: 100 }, /RAM_CONTRACT_BUDGET/);
enforce({ memory_budget_bytes: -1 }, /nonnegative/);
enforce({ max_grade: 'M9' }, /unknown RAM contract/);
enforce({ fail_if_hep: true }, /unknown or repeated/);
enforce('{"fail_if_heap":true,"fail_if_heap":false}', /boolean|repeated|invalid/);

const frame = 'testdata/selfhost/frame_storage.t4';
const tight = ['--fail-if-heap', '--fail-if-unbounded', '--memory-budget=25b'];
const stack = build(frame, [...tight, '--emit-ram-contract-report']);
assert.equal(get(stack, 'ram-contract').summary.artifact_grade, 'M1');
assert.equal(evaluate(stack, []), '');
build(frame, ['--memory-budget=24b'], /RAM_CONTRACT_BUDGET/);
const frameText = readFileSync(frame, 'utf8').replace('module frame_storage', 'module sample');
for (const access of ['x[4]', 'x[-1]', 'x[0 + n + 1]']) {
  writeFileSync(src, frameText.replace('x[n]', access));
  const trap = build(src, ['--emit-bounds-report']);
  const run = spawnSync(trap, [], { timeout: 3000, cwd: dir, env: {} });
  assert.ifError(run.error);
  assert.equal(run.status, 70, access);
}
writeFileSync(src, `module sample

func main() -> Int
uses alloc, mem:
    var buf = core.make_u8(5)
    buf[1] = 13
    let duplicate = buf.copy()
    buf[1] = 11
    return duplicate[1] - 13
`);
build(src, ['--fail-if-copy'], /RAM_CONTRACT_COPY/);
const copies = build(src, ['--emit-ram-contract-report']);
assert.equal(evaluate(copies, []), '');
assert.equal(get(copies, 'copy-blockers').rows.length, 1);
assert.equal(existsSync(copies + '.memory.json'), false);

// A fixed private window can be read directly. An alias or an
// intervening mutation needs a separate snapshot, even in a fixed frame.
const view = `module sample

func main() -> Int
uses alloc, mem:
    var bytes = core.make_u8(4)
    bytes[1] = 20
    bytes[2] = 22
    let snapshot = bytes.window(1, 2).copy()
    return snapshot[0] + snapshot[1] - 42
`;
function privateCopy(text, copies, budget) {
  writeFileSync(src, text);
  const opts = ['--fail-if-heap'];
  if (budget) opts.push('--memory-budget=' + budget + 'b');
  if (!copies) opts.push('--fail-if-copy');
  const exe = build(src, [...opts, '--emit-ram-contract-report']);
  const summary = get(exe, 'ram-contract').summary;
  assert.equal(summary.copy_rows, copies);
  assert.equal(summary.budget_bytes, budget);
  assert.equal(summary.heap_rows, 0);
  assert.equal(evaluate(exe, []), '');
  if (budget > 1) {
    build(src, ['--memory-budget=' + (budget - 1) + 'b'], /RAM_CONTRACT_BUDGET/);
  }
}
privateCopy(view, 0, 20);
privateCopy(view.replace('return snapshot', 'bytes[1] = 7\n    return snapshot'), 1, 22);
privateCopy(view.replace('return snapshot[0] + snapshot[1]',
    'let alias = snapshot\n    return alias[0] + alias[1]'), 1, 22);
const indirect = view.replace('var bytes', 'let count = 2\n    var bytes')
    .replace('window(1, 2)', 'window(1, count)');
privateCopy(indirect, 1, 22);
privateCopy(view.replace('bytes.window(1, 2)', 'bytes')
    .replace('snapshot[0] + snapshot[1]', 'bytes[1] + bytes[2]'), 0, 4);

const read = `module sample

func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < xs.len:
        total += xs[i]
        i += 1
    return total

func main() -> Int
uses alloc, mem:
    let xs = core.make_i32(0)
    return sum(xs)
`;
privateCopy(read, 0, 0);
privateCopy(read.replace('make_i32(0)', 'make_i32(4096)'), 0, 16384);
writeFileSync(src, read.replace('make_i32(0)', 'make_i32(4097)'));
build(src, ['--fail-if-heap'], /RAM_CONTRACT_HEAP/);

// A caller returning a slice, or a callee that retains it, must never
// return an address in an expired frame.
const escaping = `module sample
func retain() -> []u8
uses alloc, mem:
    var bytes = core.make_u8(4)
    bytes[2] = 5
    return bytes.window(1, 2).copy()

func main() -> Int
uses alloc, mem:
    let kept = retain()
    return kept[1] - 5
`;
writeFileSync(src, escaping);
build(src, ['--fail-if-heap'], /RAM_CONTRACT_HEAP/);
assert.equal(evaluate(build(src, []), []), '');

writeFileSync(src, `module sample

func escape() -> []u8
uses alloc, mem:
    return core.make_u8(4)

func main() -> Int
uses alloc, mem:
    return escape().len - 4
`);
build(src, ['--fail-if-heap'], /RAM_CONTRACT_HEAP/);
const guard = join(dir, 'app' + (sequence + 1) + '.bounds.json');
symlinkSync(src, guard);
const original = readFileSync(src);
build(src, ['--explain'], /companion/);
assert.deepEqual(readFileSync(src), original);
writeFileSync(src, 'module sample\nfunc main() -> Int:\n    return 0\n');
for (const [flag, policy, route] of [
  ['--explain', 'auto', 'v2'],
  ['--allocator=global', 'v2', 'v2'],
  ['--memory-runtime-v2', 'v2', 'v2'],
  ['--allocator=arena', 'legacy', 'legacy'],
  ['--memory-runtime-v2=false', 'legacy', 'legacy'],
  ['--legacy-memory-runtime=false', 'auto', 'v2'],
  ['--target=wasm32-wasi', 'auto', 'unchanged-target'],
]) {
  const flags = flag === '--explain' ? [flag] : [flag, '--emit-memory-report'];
  const candidate = build(src, flags);
  const ref = join(dir, 'ref' + sequence);
  evaluate(stage0, ['build', ...flags, '-o', ref, src]);
  assert.deepEqual(get(candidate, 'memory-runtime'), {
    requested_policy: policy, selected_route: route,
  });
  assert.deepEqual(readFileSync(candidate + '.memory-runtime.json'),
    readFileSync(ref + '.memory-runtime.json'));
}
build(src, ['--target=wasm32-wasi', '--allocator=global'], /global allocator requires/);
const blocked = join(dir, 'app' + (sequence + 1) + '.memory-runtime.json');
writeFileSync(blocked, 'not generated');
build(src, ['--emit-memory-report'], /companion/);
assert.equal(readFileSync(blocked, 'utf8'), 'not generated');
const overlap = join(dir, 'app' + (sequence + 1) + '.memory-runtime.json');
build(src, ['--explain', '--build-manifest', overlap], /conflicts/);
assert.equal(existsSync(overlap), false);
console.log('Native allocation, IR, proof, memory and RAM contract gates passed.');
