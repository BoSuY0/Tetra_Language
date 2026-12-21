// Compare every partial selection with a fresh run in a separate store.
// The expected dependency relationships below are fixed by the fixture.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, writeFileSync
} from 'node:fs';
import { join } from 'node:path';
import { stage2, work } from './cli.mjs';

const base = mkdtempSync(join(work, 'affected-'));
const live = join(base, 'live');
const fresh = join(base, 'fresh');
const verifier = join(base, 'verify');
function invoke(cwd, exe, args, status) {
  const r = spawnSync(exe, args, { env: { PATH: '' }, cwd, encoding: 'utf8', timeout: 45000 });
  assert.ifError(r.error);
  assert.equal(r.signal, null);
  assert.equal(r.status, status, args.join(' ') + '\n' + r.stderr + r.stdout);
  return r;
}
invoke(process.cwd(), stage2, ['build', '-I', 'tetra-compiler', '-I', '.',
  'tools/native_verify/main.t4', '-o', verifier], 0);
const verify = (cwd, status, ...args) => invoke(cwd, verifier, args, status);
const run = (cwd, status, ...args) =>
  verify(cwd, status, 'run', '--compiler', stage2, ...args);
const read = (cwd, file) => JSON.parse(readFileSync(join(cwd, file)));
const put = (file, data) => {
  for (const root of [live, fresh]) writeFileSync(join(root, file), data);
};
const history = (id, status = 0) => JSON.parse(verify(live, status, 'history', id).stdout);
const replay = (id, status) => verify(live, status, 'repro', id, '--compiler', stage2);
for (const root of [live, fresh]) {
  for (const dir of ['examples', 'packages', 'lib/value.parts', 'tools/native_verify']) {
    mkdirSync(join(root, dir), { recursive: true });
  }
}
for (const extra of [['--repeat', '2'], ['--affected']]) {
  assert.match(run(live, 2, '--affected', ...extra).stderr, /affected|option/);
}
assert.ok(!existsSync(join(live, '.cache')));
const registry = 'tools/native_verify/cases.json';
const direct = 'examples/a direct.t4';
const through = 'examples/through.t4';
const independent = 'packages/alone.t4';
const fragment = 'lib/value.parts/answer.t4';
const cases = [
  ['direct', 0, direct, 'first'], ['last', 2, direct, 'last'],
  ['through', 0, through, 'through'], ['alone', 0, independent, 'alone']
];
const ids = cases.map(c => c[0]);
put(registry, JSON.stringify(cases));
put(direct, [
  'import lib.value as v', 'test "first":', '    expect v.get() == 42',
  'bench "gap":', '    expect true', 'test "last":', '    expect v.get() > 0', ''
].join('\n'));
put(through, 'import lib.bridge as b\ntest "through":\n    expect b.get() == 42\n');
put('lib/bridge.t4', 'module lib.bridge\nimport lib.value as v\n' +
  'pub func get() -> Int:\n    return v.get()\n');
put('lib/value.t4', 'module lib.value\n');
put('lib/unused.t4', 'module lib.unused\n');
put('examples/Tetra.lock', 'lock\n');
put('packages/data.json', '[42]\n');
const value = n => 'module lib.value\npub func get() -> Int:\n    return ' + n + '\n';
put(fragment, value(42));
const alone = 'test "alone":\n    expect true\n';
put(independent, alone);
const outcome = (cwd, r) => read(cwd, r.attempt + '/report.json').results.map(row =>
  [row.filename, row.index, row.name, row.exit_code]);
const select = (status, why, expected, ...args) => {
  const r = JSON.parse(run(live, status, '--affected', ...args).stdout);
  const selection = read(live, r.attempt + '/selection.json');
  assert.equal(selection.reason, why);
  assert.deepEqual(selection.decisions.map(row => row[0]), ids);
  assert.deepEqual(selection.decisions.filter(row => row[1] !== 'reuse').map(row => row[0]),
    expected);
  assert.equal(r.selected, expected.length);
  if (expected.length === 0) {
    assert.equal(r.state, 'unchanged');
    assert.ok(!existsSync(join(live, r.attempt, 'receipt.json')));
    assert.ok(!existsSync(join(live, r.attempt, 'report.json')));
    assert.equal(history(r.attempt).state, 'unchanged');
  } else {
    assert.equal(r.partial, expected.length < ids.length);
    assert.equal(r.exit_code, status);
    const actual = outcome(live, r);
    assert.deepEqual(actual.map(a => a.slice(0, 3)), cases.filter(c => expected.includes(c[0]))
      .map(([, index, path, name]) => [path, index, name]));
  }
  if (expected.length < ids.length) {
    const reference = JSON.parse(run(fresh, expected.length ? status : 0, ...args).stdout);
    const rows = outcome(fresh, reference);
    assert.equal(rows.length, ids.length);
    assert.ok(rows.every((a, i) => expected.includes(ids[i]) || a[3] === 0));
    if (expected.length) {
      assert.equal(r.sources_sha256, reference.sources_sha256);
      assert.deepEqual(outcome(live, r), rows.filter((a, i) => expected.includes(ids[i])));
    }
  }
  console.log(why, r.attempt, expected.length, status);
  return r;
};
const comparison = 'dependency_comparison';
const first = select(0, 'no_baseline', ids);
select(1, comparison, []);
put('lib/unused.t4', 'module lib.unused\n// unrelated edit\n');
select(1, comparison, []);
put(fragment, value(42) + '// shared edit\n');
const delta = select(0, comparison, ids.slice(0, 3));
assert.equal(history(delta.attempt).parent, first.attempt);
put(independent, alone + '// independent edit\n');
const next = select(0, comparison, ['alone']);
assert.equal(history(next.attempt).parent, delta.attempt);
assert.equal(history(next.attempt).state, 'partial');
const repeated = JSON.parse(replay(next.attempt, 0).stdout);
assert.equal(repeated.outcomes_changed, false);
assert.equal(repeated.partial, true);
assert.equal(repeated.selection_sha256, next.selection_sha256);
assert.deepEqual(outcome(live, repeated), outcome(live, next));
assert.equal(history(repeated.attempt).state, 'partial');

// Change the claimed reason without changing which cases were executed.
// Rehashing the document cannot substitute for comparing the parent image.
const selectionPath = join(live, next.attempt, 'selection.json');
const receiptPath = join(live, next.attempt, 'receipt.json');
const original = readFileSync(selectionPath);
const originalReceipt = readFileSync(receiptPath);
const altered = original.toString().replace('"changed"', '"opaque"');
assert.notEqual(altered, original.toString());
try {
  writeFileSync(selectionPath, altered);
  const selectionHash = createHash('sha256').update(altered).digest('hex');
  writeFileSync(receiptPath, JSON.stringify({ ...next, selection_sha256: selectionHash }));
  assert.equal(history(next.attempt, 2).state, 'invalid');
  assert.match(replay(next.attempt, 2).stderr, /unproven historical selection/);
} finally {
  writeFileSync(selectionPath, original);
  writeFileSync(receiptPath, originalReceipt);
}
const parent = join(live, first.attempt, 'report.json');
const report = readFileSync(parent);
try {
  writeFileSync(parent, Buffer.concat([report, Buffer.from(' ')]));
  assert.equal(history(next.attempt, 2).state, 'invalid');
  assert.match(replay(next.attempt, 2).stderr, /invalid partial proof/);
} finally {
  writeFileSync(parent, report);
}
assert.equal(history(next.attempt).state, 'partial');
select(0, 'latest_is_replay', ids);
put(fragment, value(41));
const bad = select(1, comparison, ids.slice(0, 3));
assert.deepEqual(outcome(live, bad).map(c => c[3]), [1, 0, 1]);
put(fragment, value(42));
select(0, 'latest_failed', ids);
const replayedFailure = JSON.parse(replay(bad.attempt, 1).stdout);
assert.equal(replayedFailure.partial, true);
assert.equal(replayedFailure.outcomes_changed, false);
assert.deepEqual(outcome(live, replayedFailure), outcome(live, bad));
const clean = select(0, 'latest_failed', ids);
put(independent, alone + '// changed again\n');
const last = select(0, comparison, ['alone']);
const originalImage = join(live, clean.attempt, 'image', direct);
const savedImage = originalImage + '.missing';
assert.ok(!existsSync(savedImage));
renameSync(originalImage, savedImage);
try {
  assert.equal(history(last.attempt, 2).state, 'invalid');
  select(0, 'baseline_unverified', ids);
} finally {
  renameSync(savedImage, originalImage);
}
assert.equal(history(last.attempt).state, 'partial');
put('examples/Tetra.lock', 'lock 2\n');
select(0, 'configuration_or_paths_changed', ids);
put('packages/data.json', '[43]\n');
select(0, 'configuration_or_paths_changed', ids);
put('lib/new.t4', 'module lib.new\n');
select(0, 'configuration_or_paths_changed', ids);
select(0, 'profile_changed', ids, '--jobs', '2');
select(0, 'profile_changed', ids, '--jobs', '2', '--cache');
cases[0][0] = ids[0] = 'renamed';
put(registry, JSON.stringify(cases));
select(0, 'registry_changed', ids);
console.log('Affected selections, failures, replay, parent evidence and fallbacks passed.');
