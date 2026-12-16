import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'cases-'));
const sample = 'testdata/selfhost/isolation.t4src';
const run = (...args) => evaluate(stage2, ['test', '-I', '.', ...args]);
function failure(...args) {
  const result = spawnSync(stage2, ['test', '-I', '.', '--report=json', ...args], {
    env: { PATH: join(work, 'empty') }, encoding: 'utf8', timeout: 8000
  });
  assert.ifError(result.error);
  assert.equal(result.signal, null);
  assert.equal(result.status, 1, result.stderr);
  return [JSON.parse(result.stdout), result.stderr];
}

const [report, errors] = failure('--jobs', '3', sample);
assert.deepEqual(report.results.map(r => r.exit_code), [0, 0, 1, 0]);
assert.equal(report.results[2].error, 'exit code 1');
assert.match(errors, /test entry: __tetra_test_2_mismatch/);
assert.equal(report.files[0].failed, 1);
assert.equal(report.target, 'linux-x64');
assert.equal(report.total, 4);
for (const target of ['linux-x64', 'wasm32-wasi', 'wasm32-web']) {
  const pass = run('--target', target, '-run', '(?i)^(WRI|fre|las)[a-z]{1,2}$',
    '--timeout=8s', '--jobs=2', sample);
  assert.equal(pass, 'PASS write\nPASS fresh\nPASS last\nTetra tests: 3/3 passed');
  const [bad] = failure('--target', target, '--run=^(fresh|mismatch)$', sample);
  assert.equal(bad.target, target);
  assert.deepEqual(bad.results.map(r => r.passed), [true, false]);
}
const empty = JSON.parse(run('--format=json', '--run=none', sample));
assert.deepEqual([empty.files, empty.results, empty.total], [[], [], 0]);
for (const option of ['--jobs=5', '--run=([', '--timeout=-2s', '--run=((){999}){999}']) {
  evaluate(stage2, ['test', option, sample], false);
}
const primary = join(root, 'math.t4');
const parts = join(root, 'math.parts');
mkdirSync(parts);
writeFileSync(primary, `module math
var n: Int

func answer() -> Int:
    return 42

test "first":
    print("captured\\n")
    expect answer() == 42

bench "counter":
    n += 1
    expect n < 4
`);
const fragment = join(parts, 'extra.t4');
writeFileSync(fragment, `module math
test "part":
    expect answer() == 42
`);
assert.equal(run(fragment), 'PASS part\nTetra tests: 1/1 passed');
const files = JSON.parse(run('--format=json', '--report=json', root, primary));
assert.deepEqual(files.files.map(r => r.filename), [fragment, primary]);
assert.deepEqual(files.results.map(r => r.name), ['part', 'first']);
assert.equal(run(primary), 'PASS first\nTetra tests: 1/1 passed');
assert.equal(run('--nocapture', primary), 'captured\nPASS first\nTetra tests: 1/1 passed');
assert.match(run('--format=toon', root), /passed: 2/);
for (const target of ['linux-x64', 'wasm32-web']) {
  const bench = ['bench', '--target', target, primary];
  assert.match(evaluate(stage2, [...bench, '--iterations=3']), /BENCH counter: 3 iterations/);
  assert.match(evaluate(stage2, [...bench, '--iterations=4'], false), /FAIL counter/);
}
const busy = join(root, 'busy.t4');
writeFileSync(busy, `test "timeout":
    while true:
        print("x")
test "next":
    expect true
`);
const [timed] = failure('--timeout=8ms', busy);
assert.deepEqual(timed.results.map(r => r.exit_code), [124, 0]);
assert.match(timed.results[0].error, /timed out/);

// Do not let suite flags fall through to file discovery or report a
// smaller matrix when a target or a rejection path is unavailable.
for (const target of ['wasm32-web', 'wasm32-wasi']) {
  const suite = JSON.parse(run('--target', target, '--abi', '--format=json'));
  assert.equal(suite.target, target);
  assert.equal(suite.passed, 5);
  assert.deepEqual(suite.results.map(row => row.name), [
    'target model', 'slot ABI metadata', 'struct/enum/slice/String return layout',
    'call boundary validation', 'FFI repr(C) boundary policy'
  ].map(name => target + ' ' + name));
}
const matrix = JSON.parse(run('--all-targets', '--brutal', '--report=json'));
assert.equal(matrix.failed, 0);
assert.equal(matrix.passed, 140);
assert.equal(matrix.files.length, 15);
// The hidden Memory rejection is required in both desktop ABI and atomic suites.
assert.equal(new Set(matrix.results.map(row => row.filename + ':' + row.name)).size, 140);
for (const [prefix, abi, atomic] of [
  ['x64', 14, 5], ['x86', 39, 5], ['x32', 39, 5], ['macos-x64', 6, 3], ['windows-x64', 6, 3]
]) {
  for (const [suite, n] of [['abi', abi], ['atomic-stress', atomic], ['fuzz', 3]]) {
    const file = 'tetra:' + prefix + '-' + suite;
    assert.equal(matrix.files.find(f => f.filename === file).passed, n);
    const rows = matrix.results.filter(r => r.filename === file);
    assert.equal(rows.length, n);
    rows.forEach((r, i) => {
      assert.equal(r.index, i);
      assert.ok(r.name.startsWith(prefix + ' ') && r.passed && r.exit_code === 0);
    });
  }
}
const invalid = spawnSync(stage2, ['test', '--target=x64', '--atomic-stress', '--report=json'], {
  env: { PATH: '', TMPDIR: root, TETRA_ATOMIC_STRESS_ITERS: '100001' },
  encoding: 'utf8', timeout: 8000
});
assert.equal(invalid.status, 1, invalid.stderr);
const failed = JSON.parse(invalid.stdout);
assert.equal(failed.failed, 1);
const problem = failed.results.find(row => !row.passed);
assert.equal(problem.name, 'x64 atomic concurrency stress oracle');
assert.match(problem.error, /TETRA_ATOMIC_STRESS_ITERS/);
