import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, writeFileSync } from 'node:fs';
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
const required = spawnSync(stage2, ['test', '--require-tests', '--report=json',
  '--run=none', sample], { encoding: 'utf8', env: { PATH: '' }, timeout: 8000 });
assert.equal(required.status, 2, required.stderr);
assert.match(required.stderr, /no cases matched/);
assert.deepEqual(JSON.parse(required.stdout), empty);
for (const jobs of [1, 4]) {
  const selected = JSON.parse(run('--require-tests', '--run=^(fresh|last)$',
    '--jobs=' + jobs, '--report=json', sample, 'examples/cli/smoke/basic/tooling_tests.tetra'));
  assert.deepEqual(selected.results.map(r => [r.name, r.index]), [['fresh', 1], ['last', 3]]);
}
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
const inventory = (...args) => JSON.parse(run('--list', '--report=json', ...args));
const listed = inventory('--jobs=2', root);
assert.equal(listed.schema, 'tetra.test.inventory.v1');
assert.deepEqual(listed, inventory('--jobs=1', root));
assert.deepEqual(listed.tests.map(r => r.filename), [fragment, primary]);
assert.equal(listed.total, 2);
assert.match(listed.tests[0].inputs_sha256, /^[0-9a-f]{64}$/);
assert.equal('passed' in listed, false);
assert.deepEqual(inventory('--run=mismatch', sample).tests.map(r => r.index), [2]);
assert.equal(run('--list', '--run=mismatch', sample), sample + ':2 mismatch');
const discovery = mkdtempSync(join(work, 'discovery-'));
function local(status, ...args) {
  const result = spawnSync(stage2, ['test', '--report=json', ...args], {
    cwd: discovery, env: { PATH: '', TMPDIR: work }, timeout: 12000, encoding: 'utf8'
  });
  assert.ifError(result.error);
  assert.equal(result.signal, null);
  assert.equal(result.status, status, result.stderr);
  return result.stdout;
}
const targetList = ['--target=linux-x64', '--list'];
const noCases = { schema: 'tetra.test.inventory.v1', total: 0, tests: [] };
assert.deepEqual(JSON.parse(local(0, ...targetList)), noCases);
assert.deepEqual(JSON.parse(local(2, ...targetList, '--require-tests')), noCases);
for (const flag of ['--abi', '--atomic-stress', '--fuzz', '--brutal', '--all-targets']) {
  assert.equal(local(2, '--list', flag), '');
}
const implicit = JSON.parse(local(0, '--target=linux-x64'));
assert.equal(implicit.files[0].filename, 'tetra:x64-abi');
assert.equal(implicit.passed, 14);
const compact = join(discovery, 'a.t4');
const spaced = join(discovery, 'b.tetra');
writeFileSync(compact, 'test"compact":\n    expect false\n');
writeFileSync(spaced, 'test "visible":\n    expect true\n');
assert.deepEqual(inventory('--require-tests', compact).tests.map(t => t.name), ['compact']);
assert.deepEqual(failure('--require-tests', compact)[0].results.map(t => t.exit_code), [1]);
const ids = rows => rows.map(t => [t.filename, t.index, t.name]);
const pair = [[compact, 0, 'compact'], [spaced, 0, 'visible']];
for (const jobs of [1, 4]) {
  for (const roots of [[spaced, compact], [discovery, compact]]) {
    const options = ['--require-tests', '--jobs=' + jobs, ...roots];
    assert.deepEqual(ids(inventory(...options).tests), pair);
    const [both] = failure(...options);
    assert.deepEqual(ids(both.results), pair);
    assert.deepEqual(both.results.map(t => t.passed), [false, true]);
  }
}
writeFileSync(compact, 'test "compact":\n    expect false\n');
assert.deepEqual(ids(inventory(discovery).tests), pair);
writeFileSync(join(discovery, 'Capsule.t4'), `manifest "tetra.capsule.v1"
capsule Discovery:
    id "tetra://tests/discovery"
    version "0.1.0"
    entry "b.tetra"
    target "linux-x64"
`);
assert.deepEqual(JSON.parse(local(0, ...targetList, '--run=visible')).tests.map(t => t.name),
  ['visible']);
writeFileSync(join(discovery, 'lookalikes.t4'), [
  '// test "not a case":', '/*', 'bench "fake":', 'test "fake":', '*/',
  'func testing() -> String:', '    return `test "fake":`', ''
].join('\r\n'));
writeFileSync(compact, [
  'test/* name */"first":', '    expect true', '', 'bench"compact":', '    expect true',
  'test"last":', '    expect true', ''
].join('\r\n'));
assert.deepEqual(ids(inventory(discovery).tests),
  [[compact, 0, 'first'], [compact, 2, 'last'], [spaced, 0, 'visible']]);
assert.deepEqual(ids(JSON.parse(run('--report=json', '--run=last', compact)).results),
  [[compact, 2, 'last']]);
const benches = evaluate(stage2, ['bench', '--list', '--report=json', discovery]);
assert.deepEqual(ids(JSON.parse(benches).tests), [[compact, 1, 'compact']]);
writeFileSync(compact, 'test"broken:\n    expect true\n');
assert.match(evaluate(stage2, ['test', '--list', '--jobs=2', discovery], false),
  /unterminated string/);
writeFileSync(compact, 'test "same":\n    expect true\ntest "s\\x61me":\n    expect true\n');
assert.match(evaluate(stage2, ['test', '--list', compact], false), /duplicate test name/);

// Fill the suite, aggregate and UTF-8 byte arenas independently. A failed
// merge must not print an apparently complete prefix of the inventory.
const limits = mkdtempSync(join(work, 'limits-'));
function boundary(expected, ...inputs) {
  const proc = spawnSync(stage2, ['test', '--list', '--jobs=2', '--require-tests', ...inputs], {
    env: { PATH: '' }, maxBuffer: 12 * 1024 * 1024, encoding: 'utf8', timeout: 12000
  });
  assert.ifError(proc.error);
  assert.equal(proc.signal, null);
  if (typeof expected === 'number') {
    assert.equal(proc.status, 0, proc.stderr);
    assert.equal(proc.stdout.split('\n').length - 1, expected);
  } else {
    assert.equal(proc.status, 1);
    assert.equal(proc.stdout, '');
    assert.match(proc.stderr, expected);
  }
}
const many = Array.from({ length: 4096 }, (_, i) =>
  'test "' + i.toString().padStart(4, '0') + 'π'.repeat(62) + '":\n    expect true\n');
const firstFile = join(limits, '0.t4');
const oneMore = 'test "extra":\n    expect true\n';
writeFileSync(firstFile, many.slice(1).join(''));
boundary(4095, firstFile);
writeFileSync(firstFile, many.join('') + oneMore);
boundary(/test limit reached/, firstFile);
for (let i = 0; i < 8; i++) writeFileSync(join(limits, i + '.t4'), many.join(''));
boundary(4096, firstFile);
boundary(32768, limits);
writeFileSync(firstFile, many.join('').replace('0000', '0000x'));
boundary(/test result capacity exceeded/, limits);
writeFileSync(firstFile, many.join('').replaceAll('π', ''));
writeFileSync(join(limits, '8.t4'), oneMore);
boundary(/test result capacity exceeded/, limits);
const cacheRoot = mkdtempSync(join(work, 'test-cache-'));
function cached(hits) {
  const proc = spawnSync(stage2, ['test', '--jobs=2', '--timings', '--test-cache',
    '--require-tests', '--report=json', root], {
    encoding: 'utf8', timeout: 8000, env: { PATH: '', XDG_CACHE_HOME: cacheRoot }
  });
  assert.equal(proc.status, 0, proc.stderr);
  assert.match(proc.stderr, /discovery_ns=\d+ compile_ns=\d+ wait_ns=\d+ execute_ns=\d+/);
  assert.ok(proc.stderr.includes('file_workers=2 cache_hits=' + hits), proc.stderr);
  assert.deepEqual(JSON.parse(proc.stdout).results.map(r => r.name), ['part', 'first']);
}
cached(0);
cached(2);
const runners = join(cacheRoot, 'tetra', 'test-runners');
writeFileSync(join(runners, readdirSync(runners)[0]), 'broken');
cached(1);
cached(2);
writeFileSync(fragment, 'module math\ntest "part":\n    expect answer() != 41\n');
assert.notEqual(inventory(root).tests[1].inputs_sha256, listed.tests[1].inputs_sha256);
cached(0);
assert.equal(run('--jobs=2', '--nocapture', root),
  'PASS part\ncaptured\nPASS first\nTetra tests: 2/2 passed');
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

const lifecycle = join(root, 'lifecycle.t4');
writeFileSync(lifecycle, `import lib.sys.linux as linux

var child: [1]Int
var bytes: [8192]u8

test "descendant":
    child[0] = linux.syscall0(57u64) as Int
    if child[0] == 0:
        linux.syscall3(7u64, 0u64, 0u64, 4000u64)
        linux.syscall1(60u64, 0u64)
    expect child[0] > 0
    unsafe:
        linux.write(1i64, child.ptr as *const u8, 4usize)

test "signal":
    linux.syscall2(62u64, linux.syscall0(39u64) as u64, 15u64)
    expect false

test "pressure":
    for i in 0..<132:
        unsafe:
            linux.write(1i64, bytes.ptr as *const u8, 8192usize)
            linux.write(2i64, bytes.ptr as *const u8, 8192usize)
    expect true

test "survivor":
    expect true
`);
const lifecycleRun = spawnSync(stage2, ['test', '-I', '.', '--jobs=4', '--nocapture',
  '--report=json', lifecycle], { env: { PATH: '' }, timeout: 10000, maxBuffer: 3 * 1024 * 1024 });
assert.ifError(lifecycleRun.error);
assert.equal(lifecycleRun.status, 1, lifecycleRun.stderr.subarray(0, 500).toString());
assert.ok(lifecycleRun.stdout.length > 0, lifecycleRun.stderr.subarray(0, 500).toString());
const observed = JSON.parse(lifecycleRun.stdout);
assert.deepEqual(observed.results.map(r => r.exit_code), [0, 143, 0, 0]);
assert.equal(observed.results[1].error, 'terminated by signal 15');
const descendant = lifecycleRun.stderr.readUInt32LE(0);
assert.ok(descendant > 1);
assert.equal(existsSync('/proc/' + descendant), false);
assert.equal(lifecycleRun.stderr.toString().split('[test output truncated]').length, 3);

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
