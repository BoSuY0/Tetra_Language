import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import {
  existsSync, mkdtempSync, readFileSync, statSync, symlinkSync, writeFileSync
} from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'profile-'));
const entry = join(dir, 'workload.t4');
const lib = join(dir, 'mathops.t4');
const file = join(dir, 'training.pgo');
const source = `module workload
import mathops

func weight(n: Int) -> Int:
    var result: Int = 0
    if n == 17:
        result = 1
    else:
        result = 2
    return result

func main() -> Int:
    var total: Int = 0
    var n: Int = 0
    while n < 128:
        total = total + weight(n) + mathops.step(n)
        n = n + 1
    return total % 113
`;
const step = `module mathops

pub func step(n: Int) -> Int:
    return (((n * 3 + 1) * 3 + 1) * 3 + 1) * 3 + 1
`;
writeFileSync(entry, source);
writeFileSync(lib, step);

let sequence = 0;
function build(flags, error) {
  const exe = join(dir, 'app' + ++sequence);
  const args = ['build', ...flags, '-o', exe, entry];
  if (!error) {
    evaluate(stage2, args);
    return exe;
  }
  assert.match(evaluate(stage2, args, false), error);
  assert.equal(existsSync(exe), false);
}
function run(exe, code = 94) {
  const r = spawnSync(exe, [], { cwd: work, timeout: 4000, env: {}, encoding: 'utf8' });
  assert.ifError(r.error);
  assert.equal(r.signal, null);
  assert.equal(r.status, code, exe + ' ' + r.stderr);
  assert.equal(r.stdout, '');
  if (code === 125) assert.match(r.stderr, /PGO profile/);
  else assert.equal(r.stderr, '');
  return readFileSync(exe);
}

const plain = run(build(['-O2']));
const train = build(['-O2', '--pgo-gen=' + file]);
assert.ok(!existsSync(file));
run(train);
const counts = readFileSync(file);
assert.equal(statSync(file).mode & 0o777, 0o600);
assert.equal(counts.toString('ascii', 0, 8), 'TETRAPG1');
assert.equal((counts.length - 40) % 8, 0);
const hits = new Set();
for (let i = 40; i < counts.length; i += 8) hits.add(counts.readBigUInt64LE(i));
for (const n of [1n, 127n, 128n]) assert.ok(hits.has(n), 'missing count ' + n);
run(train, 125);
assert.deepEqual(readFileSync(file), counts);

const use = ['-O2', '--pgo-use', file];
const optimized = run(build(use));
assert.ok(!optimized.includes(counts.subarray(0, 40)));
assert.deepEqual(run(build(use)), optimized);
const cold = Buffer.from(counts);
assert.equal(cold.readBigUInt64LE(40), 128n);
cold.writeBigUInt64LE(0n, 40);
const coldPath = join(dir, 'cold.pgo');
writeFileSync(coldPath, cold);
const branchOnly = run(build(['-O2', '--pgo-use=' + coldPath]));
assert.notDeepEqual(branchOnly, optimized, 'hot cross-module call was not inlined');
assert.notDeepEqual(plain, branchOnly, 'hot branch did not change layout');
assert.deepEqual(run(build(['-O2'])), plain);

const link = join(dir, 'linked.pgo');
symlinkSync(file, link);
build(['-O2', '--pgo-use', link], /regular profile/);
build(['-O2', '--pgo-use', dir], /regular profile/);
build(['-O3', '--pgo-use', file], /does not match/);
build([...use, '--pgo-gen', file], /mutually exclusive/);
build([...use, '--target=wasm32-web'], /requires an internal Linux/);
build(['-Os', '--pgo-use', file], /requires -O2 or -O3/);
const bad = join(dir, 'bad.pgo');
const invalid = ['-O2', '--pgo-use', bad];
writeFileSync(bad, counts.subarray(1));
build(invalid, /regular profile/);
writeFileSync(bad, Buffer.alloc(counts.length));
build(invalid, /invalid profile header/);
cold.fill(0, 40);
writeFileSync(bad, cold);
build(invalid, /no main executions/);
writeFileSync(lib, step.replace('3 + 1', '5 + 1'));
build(use, /does not match/);
writeFileSync(lib, step);
writeFileSync(entry, source.replace('% 113', '% 111'));
build(use, /does not match/);
assert.match(evaluate(stage2, [
  'build', '-O2', '--pgo-gen', file, '-o', file, entry
], false), /paths must differ/);
assert.deepEqual(readFileSync(file), counts);

const mixed = `module mixed

func combine(a: Int, b: Int, c: Int) -> Int:
    return ((a * 5 + b) * 7 + c) - b * 4 - a

func walk(n: Int) -> Int:
    if n == 0:
        return 0
    return 1 + walk(n - 1)

func main() -> Int:
    var i: Int = 0
    var total: Int = 0
    while i < 150:
        total += walk(1) + combine(i, 3, 11) * 2 - i * 68 - 41
        i += 1
    return total
`;
for (const inline of [false, true]) {
  const noinline = mixed.replace('func combine', '@inline(never)\nfunc combine');
  writeFileSync(entry, inline ? mixed : noinline);
  const target = join(dir, 'mixed-' + inline);
  const base = run(build(['-O3']), 0);
  run(build(['-O3', '--pgo-gen', target]), 0);
  const tuned = run(build(['-O3', '--pgo-use', target]), 0);
  assert.equal(!base.equals(tuned), inline);
}
console.log('PGO entries, edges, hot inlining, block layout and stale input rejection passed.');
