// Exercise the standalone reader and coordinator without the Go CLI or a shell.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  existsSync, mkdirSync, mkdtempSync, readFileSync, symlinkSync, writeFileSync
} from 'node:fs';
import { join } from 'node:path';
import { stage2, work } from './cli.mjs';

const cwd = mkdtempSync(join(work, 'verify-'));
const verifier = join(cwd, 'verify');
const env = { PATH: '' };
function invoke(exe, args, status) {
  const proc = spawnSync(exe, args, { env, cwd, encoding: 'utf8', timeout: 45000 });
  assert.ifError(proc.error);
  assert.equal(proc.signal, null);
  assert.equal(proc.status, status, proc.stderr + proc.stdout);
  return proc;
}
const build = spawnSync(stage2, ['build', '-I', 'tetra-compiler', '-I', '.',
  'tools/native_verify/main.t4', '-o', verifier], { env, encoding: 'utf8', timeout: 15000 });
assert.equal(build.status, 0, build.stderr);
const run = (status, ...args) => invoke(verifier, ['run', '--compiler', stage2, ...args], status);
const history = (status, ...args) => {
  const { stdout } = invoke(verifier, ['history', ...args], status);
  return stdout.trim() ? stdout.trim().split('\n').map(line => JSON.parse(line)) : [];
};
assert.deepEqual(history(0), []);
assert.deepEqual(history(0, '--legacy'), []);
invoke(verifier, ['repro', '', '--compiler', stage2], 2);
invoke(verifier, ['history', '../elsewhere'], 2);
for (const args of [['--jobs', '0'], ['--jobs', '5'], ['--compiler', stage2], ['--unknown'],
  ['--repeat', '0'], ['--repeat', '21'], ['--repeat', '2', '--repeat', '3']]) {
  run(2, ...args);
}
assert.ok(!existsSync(join(cwd, '.cache')));
for (const dir of ['tools/native_verify', 'examples', 'lib', 'packages']) {
  mkdirSync(join(cwd, dir), { recursive: true });
}
const put = (file, data) => writeFileSync(join(cwd, file), data);
const load = file => JSON.parse(readFileSync(join(cwd, file), 'utf8'));
const registry = 'tools/native_verify/cases.json';
const path = 'examples/main.t4';
const other = 'packages/main.t4';
const cases = [
  ['one', 0, path, 'same'], ['two', 2, path, 'π\n"quoted"'], ['three', 0, other, 'same']
];
const source = [
  'test"same":', '    expect true', 'bench"gap":', '    expect true',
  'test "π\\n\\"quoted\\"":', '    expect true', ''
].join('\n');
put(path, source);
put(other, 'test "same":\n    expect true\n');
put(registry, JSON.stringify(cases));
const pass = JSON.parse(run(0, '--jobs', '4').stdout);
assert.equal(pass.total, 3);
assert.equal(pass.exit_code, 0);
assert.equal(pass.schema, 'tetra.verify.native.v2');
assert.equal(pass.graph_complete, true);
assert.deepEqual(load(pass.attempt + '/dependencies.json').reverse,
  [[path, ['one', 'two']], [other, ['three']]]);
assert.deepEqual(load(pass.attempt + '/receipt.json'), pass);
assert.equal(load(pass.attempt + '/plan.json').exit_code, undefined);
const list = load(pass.attempt + '/inventory.json');
const report = load(pass.attempt + '/report.json');
assert.deepEqual(report.results.map(r => r.index), [0, 2, 0]);

// Recreate the Go store's byte-length framing, including a multibyte label.
const legacyStore = '.cache/verify/native/';
const legacyID = '20261216T130945.517530776Z';
const legacyPath = legacyStore + legacyID + '.json';
const digest = createHash('sha256');
for (const file of [path, other]) {
  const body = readFileSync(join(cwd, file));
  digest.update(Buffer.byteLength(file) + ':' + file + body.length + ':').update(body);
}
const legacy = {
  ID: legacyID, Compiler: pass.compiler_sha256, Image: digest.digest('hex'), Jobs: 4,
  Cache: false, Inventory: list.tests, Paths: ['examples', 'lib', 'packages'], Reports: [report]
};
mkdirSync(join(cwd, legacyStore), { recursive: true });
put(legacyPath, JSON.stringify(legacy));
const [old] = history(0, '--legacy');
assert.equal(old.state, 'view_only');
assert.equal(old.image_checked, false);
assert.equal(old.exit_code, undefined);
assert.deepEqual(load(legacyPath), legacy);
const oldImage = legacyStore + legacy.Image + '/';
for (const dir of legacy.Paths) mkdirSync(join(cwd, oldImage, dir), { recursive: true });
for (const file of [path, other]) put(oldImage + file, readFileSync(join(cwd, file)));
assert.equal(history(0, '--legacy')[0].image_checked, true);
put(legacyPath, JSON.stringify({ ...legacy, Inventory: list.tests.slice(1) }));
assert.equal(history(2, '--legacy')[0].state, 'invalid');
put(legacyPath, JSON.stringify(legacy));
put(oldImage + path, source + ' ');
assert.equal(history(2, '--legacy')[0].state, 'invalid');
assert.deepEqual(load(legacyPath), legacy);

function check(rows, results, status = 2) {
  put('list.json', JSON.stringify(rows));
  put('report.json', typeof results === 'string' ? results : JSON.stringify(results));
  return invoke(verifier, ['check', registry, 'list.json', 'report.json'], status);
}
check(list, report, 0);
for (const column of [0, 3]) {
  const duplicate = structuredClone(cases);
  duplicate[1][column] = duplicate[0][column];
  put(registry, JSON.stringify(duplicate));
  assert.match(check(list, report).stderr, /duplicate key or source case name/);
}
put(registry, JSON.stringify(cases));
const toon = ['test', '--require-tests', '--format=toon', 'examples', 'lib', 'packages'];
const toonList = invoke(stage2, [...toon, '--list'], 0).stdout;
const toonReport = invoke(stage2, toon, 0).stdout;
const toonCheck = ['check', registry, 'list.toon', 'report.toon'];
put('list.toon', toonList);
put('report.toon', toonReport);
invoke(verifier, toonCheck, 0);
put('report.toon', toonReport.trimEnd().split('\n').slice(0, -1).join('\n'));
invoke(verifier, toonCheck, 2);
put('report.json', Buffer.from([123, 34, 255, 34, 58, 49, 125]));
invoke(verifier, ['check', registry, 'list.json', 'report.json'], 2);
for (const edit of [
  r => { r.files = null; }, r => { r.total++; }, r => { r.passed = null; },
  r => { r.results.pop(); }, r => { r.target = 'linux-x86'; },
  r => { r.results[0].exit_code = 1; }, r => { r.results[0].error = 'contradiction'; },
  r => { r.results[0].duration_ms = -1; }, r => { r.results[0].function_name += 'x'; },
  r => { r.files[0].duration_ms++; }, r => { r.results[1].index = 1; },
  r => { delete r.results[0].index; }, r => { r.results.reverse(); },
  r => { r.results[1].name = 'wrong'; }, r => { r.results[0].filename = 'other'; }
]) {
  const bad = structuredClone(report);
  edit(bad);
  check(list, bad);
}
check(list, JSON.stringify(report).replace('{', '{"total":3,'));
check(list, JSON.stringify(report) + ' null');
check(list, JSON.stringify(report).replace('"total":3', '"total":2147483648'));
check({ ...list, schema: 'other' }, report);
const wrong = structuredClone(list);
wrong.tests[1].inputs_sha256 = '0'.repeat(64);
check(wrong, report);
const short = structuredClone(report);
short.total--;
short.passed--;
short.duration_ms -= short.files.pop().duration_ms;
short.results.pop();
const fewer = { ...list, tests: list.tests.slice(0, 2), total: 2 };
assert.match(check(fewer, short).stderr, /three packages\/main.t4/);
put(registry, JSON.stringify(cases.slice(0, 2)));
assert.match(run(2).stderr, /source declarations differ/);
put(registry, JSON.stringify(cases));
put(path, source.replace('expect true', 'expect false'));
const failure = JSON.parse(run(1).stdout);
assert.equal(failure.exit_code, 1);
put('report.toon', invoke(stage2, toon, 1).stdout);
invoke(verifier, toonCheck, 1);
check(load(failure.attempt + '/inventory.json'), load(failure.attempt + '/report.json'), 1);
assert.notEqual(failure.sources_sha256, pass.sources_sha256);
assert.equal(load(pass.attempt + '/report.json').failed, 0);
const replay = (id, code) => invoke(verifier, ['repro', id, '--compiler', stage2], code);
const again = JSON.parse(replay(pass.attempt, 0).stdout);
assert.equal(again.replay_of, pass.attempt);
assert.equal(again.outcomes_changed, false);
assert.equal(again.sources_sha256, pass.sources_sha256);
assert.equal(JSON.parse(replay(failure.attempt, 1).stdout).outcomes_changed, false);
const repeated = JSON.parse(run(1, '--repeat', '2', '--cache').stdout);
assert.deepEqual(repeated.trials.map(t => t.exit_code), [1, 1]);
assert.equal(repeated.outcome, 'stable_fail');
assert.equal(repeated.outcomes_changed, false);
for (const trial of repeated.trials) {
  assert.equal(load(repeated.attempt + '/trial-' + trial.trial + '/report.json').failed, 1);
}
const repeatReplay = JSON.parse(replay(repeated.attempt, 1).stdout);
assert.equal(repeatReplay.outcomes_changed, false);
assert.equal(repeatReplay.cache, true);
assert.deepEqual(repeatReplay.trials.map(t => t.exit_code), [1, 1]);
assert.equal(history(0, repeated.attempt)[0].outcome, 'stable_fail');

// The marker survives repeated executions in this attempt only. Replaying
// must start with a fresh image, and compare corresponding trials in order.
put(path, [
  'import lib.sys.linux as linux', 'test "same":', '    let name = "once\\x00"',
  '    unsafe:', '        let fd = linux.openat(-100i64, name.ptr as *const u8, 193u64, 384u32)',
  '        if fd >= 0i64:', '            linux.close(fd)', '        expect fd < 0i64',
  ...source.split('\n').slice(2)
].join('\n'));
const mixed = JSON.parse(run(1, '--repeat', '2').stdout);
assert.equal(mixed.outcome, 'mixed');
assert.equal(mixed.outcomes_changed, true);
assert.deepEqual(mixed.trials.map(t => t.exit_code), [1, 0]);
const matched = JSON.parse(replay(mixed.attempt, 1).stdout);
assert.equal(matched.outcome, 'mixed');
assert.equal(matched.outcomes_changed, false);
assert.equal(history(0, mixed.attempt)[0].outcome, 'mixed');

function corrupt(id, file, edit, reason) {
  const name = id + '/' + file;
  const original = readFileSync(join(cwd, name));
  put(name, edit(original));
  try {
    assert.equal(history(2, id)[0].state, 'invalid');
    assert.match(replay(id, 2).stderr, reason);
  } finally {
    put(name, original);
  }
}
corrupt(pass.attempt, 'plan.json', bytes =>
  JSON.stringify({ ...JSON.parse(bytes), jobs: 1 }), /differs from the original plan/);
corrupt(pass.attempt, 'receipt.json', bytes =>
  JSON.stringify({ ...JSON.parse(bytes), schema: 'future' }), /unrecognized historical/);
corrupt(pass.attempt, 'inputs.bin', bytes => bytes.subarray(1), /changed historical input/);
for (const file of ['graph.json', 'dependencies.json']) {
  corrupt(pass.attempt, file, bytes => bytes + ' ', /changed historical input/);
}
corrupt(pass.attempt, 'receipt.json', bytes =>
  JSON.stringify({ ...JSON.parse(bytes), graph_complete: false }), /dependency graph differs/);
corrupt(mixed.attempt, 'receipt.json', bytes => {
  const doc = JSON.parse(bytes);
  doc.trials.reverse();
  return JSON.stringify(doc);
}, /misordered historical trial/);
corrupt(mixed.attempt, 'trial-2/report.json', bytes => bytes + ' ', /evidence digest mismatch/);
corrupt(mixed.attempt, 'receipt.json', bytes =>
  JSON.stringify({ ...JSON.parse(bytes), exit_code: 0 }), /trial summary mismatch/);
corrupt(mixed.attempt, 'receipt.json', bytes =>
  JSON.stringify({ ...JSON.parse(bytes), outcome: 'pass' }), /historical outcome mismatch/);
corrupt(matched.attempt, 'receipt.json', bytes =>
  JSON.stringify({ ...JSON.parse(bytes), outcomes_changed: true }), /invalid historical replay/);
assert.equal(history(0, matched.attempt)[0].state, 'verified');
const extra = pass.attempt + '/image/lib/added.t4';
put(extra, '// file was not in the recorded source set\n');
assert.equal(history(2, pass.attempt)[0].state, 'invalid');
assert.match(replay(pass.attempt, 2).stderr, /original compiler and input image/);
const all = history(2);
assert.deepEqual(all.map(row => row.attempt), all.map(row => row.attempt).sort());
assert.ok(all.some(row => row.state === 'incomplete'));
assert.ok(all.some(row => row.state === 'invalid' && row.attempt === pass.attempt));
assert.ok(all.some(row => row.state === 'verified' && row.attempt === mixed.attempt));
assert.deepEqual(load(mixed.attempt + '/receipt.json'), mixed);
put(pass.attempt + '/report.json', JSON.stringify(report) + ' ');
assert.match(replay(pass.attempt, 2).stderr, /evidence digest mismatch/);

// Both routes to the same fragment must survive graph capture. The independent
// package must never acquire a spurious reverse edge.
const middle = 'examples/through.t4';
const shared = 'lib/value.parts/answer.t4';
const link = 'lib/bridge.t4';
const lock = 'examples/Tetra.lock';
const registryRows = [
  ['direct', 0, path, 'direct'], ['through', 0, middle, 'through'],
  ['independent', 0, other, 'same']
];
put(registry, JSON.stringify(registryRows));
mkdirSync(join(cwd, 'lib/value.parts'));
put('lib/value.t4', 'module lib.value\n');
const value = n => 'module lib.value\npub func get() -> Int:\n    return ' + n + '\n';
put(shared, value(42));
put(lock, 'locked\n');
put('packages/Tetra.workspace', 'workspace Demo\n');
put('lib/fixture.json', '{"expected":42}\n');
put('lib/unused.t4', 'module lib.unused\n');
put(link, 'module lib.bridge\nimport lib.value as v\npub func get() -> Int:\n    return v.get()\n');
put(path, 'import lib.value as v\ntest "direct":\n    expect v.get() == 42\n');
put(middle, [
  'import lib.bridge as b', 'import lib.value as v', 'test "through":',
  '    expect b.get() == 42 && v.get() == 42', ''
].join('\n'));
const graphArgs = ['test', '--list', '--test-bundle', '--test-graph', '--report=json'];
const roots = ['examples', 'lib', 'packages'];
for (const args of [['--test-graph'], ['--test-graph', '--list'],
  [...graphArgs.slice(1), '--run=direct'], [...graphArgs.slice(1), '--test-graph']]) {
  assert.match(invoke(stage2, ['test', ...args, path], 2).stderr, /--test-graph/);
}
const frozen = JSON.parse(run(0, '--jobs', '4').stdout);
const graphPath = frozen.attempt + '/graph.json';
const graph = load(graphPath);
assert.equal(frozen.graph_complete, true);
assert.deepEqual(graph, JSON.parse(invoke(stage2, [...graphArgs, ...roots], 0).stdout));
assert.deepEqual(graph.units.map(u => u.filename), [path, middle, other]);
assert.deepEqual(graph.units[1].modules.map(m => m.imports), [[2, 3], [3], []]);
const deps = load(frozen.attempt + '/dependencies.json');
assert.deepEqual(deps.shared, [lock, 'lib/fixture.json', 'packages/Tetra.workspace']);
assert.deepEqual(deps.always, []);
const reverse = new Map(deps.reverse);
assert.deepEqual(reverse.get(shared), ['direct', 'through']);
assert.deepEqual(reverse.get(link), ['through']);
assert.ok(!reverse.has('lib/unused.t4'));
assert.deepEqual(reverse.get(other), ['independent']);
const altered = structuredClone(graph);
altered.units[1].modules[1].imports = [];
const originalGraph = readFileSync(join(cwd, graphPath));
const incomplete = JSON.stringify(altered);
put(graphPath, incomplete);
try {
  // Rehash the modified graph. An inventory fingerprint covers file bytes,
  // not edges. The reader must also check imports against source declarations.
  const graphHash = createHash('sha256').update(incomplete).digest('hex');
  corrupt(frozen.attempt, 'receipt.json', bytes =>
    JSON.stringify({ ...JSON.parse(bytes), graph_sha256: graphHash }), /dependency graph differs/);
} finally {
  put(graphPath, originalGraph);
}
put(shared, value(41));
const edit = JSON.parse(run(1).stdout);
assert.deepEqual(load(edit.attempt + '/report.json').results.map(r => r.exit_code), [1, 1, 0]);
assert.notEqual(edit.graph_sha256, frozen.graph_sha256);
assert.equal(history(0, frozen.attempt)[0].graph_complete, true);
assert.equal(JSON.parse(replay(frozen.attempt, 0).stdout).graph_sha256, frozen.graph_sha256);
put('lib/value.t4', 'module lib.value\nimport lib.bridge as b\n');
const cyclic = run(2);
assert.match(cyclic.stderr, /circular import/);
assert.equal(cyclic.stdout, '');
put('lib/value.t4', 'module lib.value\n');
put(link, 'module lib.bridge\nimport lib.absent as a\n');
const invalid = run(2);
assert.match(invalid.stderr, /absent/);
assert.equal(invalid.stdout, '');
symlinkSync('main.t4', join(cwd, 'examples', 'alias.t4'));
assert.match(run(2).stderr, /unexpected link/);
