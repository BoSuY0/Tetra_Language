import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {
  existsSync, mkdirSync, mkdtempSync, readFileSync, statSync, symlinkSync, writeFileSync,
} from 'node:fs';
import {join} from 'node:path';
import {evaluate, stage0, stage2, work} from './cli.mjs';

const dir = mkdtempSync(join(work, 'measure-'));
const file = name => join(dir, name);
const sha = data => createHash('sha256').update(data).digest('hex');
const read = path => JSON.parse(readFileSync(path, 'utf8'));
const fixture = 'examples/cli/stdlib/sha256.tetra';
const values = [
  0, -0, 1, 1.1, -1.2345, 1 / 3, 9.999999999999998, 1e-6, 1e-7, 1e20, 1e21,
  Number.MIN_VALUE, Number.MAX_VALUE, 2 ** -1022, 2 ** -1021, 2 ** -1000,
  ...Array.from({length: 80}, (_, i) => Math.sin(i + 1) * 10 ** (i * 7 - 275)),
];
const decimals = ['module main', 'import link.real_text as real', 'import link.image as bin',
  'func main() -> Int', 'uses io:'];
for (const value of values) {
  const bits = Buffer.alloc(8);
  bits.writeDoubleBE(value);
  decimals.push('    real.write(core.f64_from_bits(0x' + bits.toString('hex') + 'u64))',
    '    bin.byte0(10)');
}
decimals.push('    return bin.send(1)', '');
writeFileSync(file('decimals.t4'), decimals.join('\n'));
const decimalArgs = ['run', '-I', '.', '-I', 'tetra-compiler', file('decimals.t4')];
const strings = values.map(v => Object.is(v, -0) ? '-0' : JSON.stringify(v));
assert.deepEqual(evaluate(stage2, decimalArgs).split('\n'), strings);
function build(cc, src, bin, target) {
  const manifest = bin + '.manifest';
  const search = cc === stage2 ? ['-I', '.'] : [];
  evaluate(cc, ['build', '-O3', ...search, '--target', target, '--build-manifest', manifest,
    '-o', bin, src]);
  const result = read(manifest);
  assert.equal(result.schema, 'tetra.surface2.build-manifest.v2');
  assert.equal(result.target, target);
  assert.equal(result.release_optimize, true);
  assert.equal(result.input_sha256, sha(readFileSync(src)));
  assert.equal(result.compiler_sha256, sha(readFileSync(cc)));
  assert.equal(result.binary_sha256, sha(readFileSync(bin)));
  assert.equal(result.source_closure_sha256, sha(JSON.stringify(result.source_units)));
  assert.equal(result.output_set_sha256, sha(JSON.stringify(result.output_artifacts)));
  for (const artifact of result.output_artifacts) {
    const bytes = readFileSync(file(artifact.file));
    assert.equal(artifact.sha256, sha(bytes));
    assert.equal(artifact.bytes, bytes.length);
  }
  return result;
}
const seed = build(stage0, fixture, file('seed'), 'linux-x64');
const native = build(stage2, fixture, file('sha'), 'linux-x64');
assert.deepEqual(native.source_units, seed.source_units);
assert.deepEqual(native.vcs, seed.vcs);
execFileSync(file('sha'), {timeout: 3000, env: {PATH: ''}});
const web = build(stage2, 'testdata/selfhost/firmware.t4', file('firmware.wasm'), 'wasm32-web');
assert.deepEqual(web.output_artifacts.map(a => a.role), ['app', 'generation-manifest', 'loader']);
assert.ok(WebAssembly.validate(readFileSync(file('firmware.wasm'))));
for (const flags of [
  ['--emit', 'tsir'], ['--all-targets'], ['--linker', 'cc'],
  ['--build-manifest', file('repeat')],
]) {
  evaluate(stage2, ['build', '-I', '.', '--build-manifest', file('bad'), ...flags,
    fixture, '-o', file('rejected')], false);
  assert.ok(!existsSync(file('bad')) && !existsSync(file('rejected')));
}
const saved = readFileSync(file('sha.manifest'));
evaluate(stage2, ['build', '--build-manifest', file('sha.manifest'), '-I', '.', fixture,
  '-o', file('rejected')], false);
assert.deepEqual(readFileSync(file('sha.manifest')), saved);
console.log('Verified native compiler, input, source closure and Linux and Web artifact digests.');

const exe = file('target');
const manifest = exe + '.manifest';
const product = build(stage2, 'testdata/selfhost/measure_target.t4', exe, 'linux-x64');
const bundle = file('package');
mkdirSync(bundle);
mkdirSync(join(bundle, 'app'));
const packaged = join(bundle, 'app', 'target');
writeFileSync(packaged, readFileSync(exe), {mode: 0o755});
writeFileSync(join(bundle, 'app.js'), 'test asset');
const encode = obj => JSON.stringify(obj, null, 2) + '\n';
const cases = {
  startup: ['launch'],
  idle: ['launch', 'wait-ready', 'wait-idle'],
  interaction: ['launch', 'wait-ready', 'text', 'close'],
};
function measure(cc, phase, name, ok = true, extra = [], bad = false) {
  const path = file(name + '.json');
  const trace = file(name + '.trace');
  const steps = cases[phase].map((kind, i) => ({
    sequence: i + 1, kind, target: 'app',
    value: kind === 'text' ? 'Hi' : kind === 'wait-idle' ? '1s' : '',
  }));
  const actions = encode({
    schema: 'tetra.surface2.performance.action-trace.v1', workload_id: name, steps,
  });
  writeFileSync(trace, bad ? actions.trimEnd() : actions);
  const stop = phase === 'idle' ? ['--stop-after-duration', '--warmup-duration', '1s'] : [];
  const args = ['surface', 'measure', '--executable', packaged, '--package', bundle,
    '--build-manifest', manifest, '--out', path, '--pair-id', 'pair', '--run-index', '1',
    '--workload-id', name, '--phase', phase, '--variant', 'surface', '--dataset-sha256',
    sha('data'), '--font-sha256', sha('font'), '--action-trace', trace, '--width', '64',
    '--height', '48', '--release', '--interval', '5ms', '--max-duration', '1s', ...stop,
    ...extra, '--', '--child', 'a b'];
  const output = evaluate(cc, args, ok);
  if (!ok) {
    assert.ok(!existsSync(path), output);
    return output;
  }
  const result = read(path);
  assert.equal(result.schema, 'tetra.surface2.performance.raw.v2');
  assert.equal(result.promotion_eligible, false);
  assert.equal(result.executable.runtime_sha256, sha(readFileSync(exe)));
  assert.equal(result.sampler.sha256, sha(readFileSync(cc)));
  assert.equal(result.build_manifest_sha256, sha(readFileSync(manifest)));
  assert.deepEqual(result.build_manifest, product);
  const tree = ['app/target', 'app.js'].map(rel => {
    const item = join(bundle, rel);
    const mode = (statSync(item).mode & 0o777).toString(8);
    const payload = readFileSync(item);
    return [rel.length, rel, mode, payload.length, sha(payload)].join(':') + '\0';
  });
  assert.equal(result.package.sha256, sha('tetra.surface2.package-tree.v1\0' + tree.join('')));
  assert.equal(result.package.file_count, 2);
  assert.equal(result.environment.clock_ticks_method, 'linux_auxv_at_clktck_v1');
  assert.ok(result.environment.clock_ticks_per_second > 0);
  assert.deepEqual(result.args, ['--child', 'a b']);
  assert.ok(result.pid > 0 && result.pid === result.process_group_id);
  assert.ok(result.samples.length > 0 && result.wait4_peak_rss_bytes > 0);
  const peak = Math.max(result.wait4_peak_rss_bytes, ...result.samples.map(s => s.rss_bytes));
  assert.equal(result.peak_rss_bytes, peak);
  assert.equal(result.action_trace.completed_steps, steps.length);
  assert.equal(result.action_trace.sha256, sha(actions));
  assert.deepEqual(result.action_trace.steps, steps);
  if (phase === 'startup') {
    assert.ok(result.samples.some(s => s.process_count === 2 && s.rss_bytes > 2097152));
    assert.equal(result.termination, 'natural_exit');
  } else {
    assert.equal(result.action_trace.target_driver, 'fixture');
    if (phase === 'idle') {
      assert.equal(result.termination, 'sampler_sigterm');
      assert.equal(result.exit_status, -1);
      assert.equal(result.warmup_duration_micros, 1000000);
    } else {
      const receipts = result.action_trace.target_receipts;
      assert.deepEqual(receipts.map(r => r.completion), ['ready', 'presented', 'closed']);
      assert.deepEqual(receipts.map(r => r.generation), [1, 2, 2]);
      assert.equal(receipts[1].value_sha256, sha('Hi'));
    }
  }
  return result;
}
measure(stage2, 'startup', 'first-run');
measure(stage0, 'startup', 'control-run');
measure(stage2, 'interaction', 'live-channel');
const idle = measure(stage2, 'idle', 'idle-run');
measure(stage2, 'interaction', 'stale', false);
measure(stage2, 'startup', 'bad-trace', false, [], true);
measure(stage2, 'startup', 'overflow', false, ['--warmup-duration', '9999999999999999h']);
const actual = readFileSync(manifest);
writeFileSync(manifest, encode({...product, binary_sha256: sha('wrong')}));
measure(stage2, 'startup', 'wrong-build', false);
writeFileSync(manifest, actual);
console.log('Live process groups, target action receipts, warmup and SIGTERM checks passed.');

// Deterministic validator fixtures only. No synthetic report is a benchmark.
function series(seconds, rss, ticks) {
  const result = structuredClone(idle);
  const second = 1e9;
  result.started_unix_nano = second;
  result.finished_unix_nano = second * (seconds + 1);
  result.sample_interval_micros = 1000000;
  result.max_duration_micros = seconds * 1000000;
  result.samples = Array.from({length: seconds + 1}, (_, i) => ({
    unix_nano: (i + 1) * second, process_count: 1, rss_bytes: rss(i),
    user_cpu_ticks: ticks(i), system_cpu_ticks: 0,
  }));
  result.peak_rss_bytes = Math.max(...result.samples.map(p => p.rss_bytes));
  result.wait4_peak_rss_bytes = result.peak_rss_bytes;
  return result;
}
function verify(cc, sub, args, name, ok = true) {
  const out = file(name + '.json');
  const output = evaluate(cc, ['surface', 'measure', sub, ...args, '--out', out], ok);
  assert.equal(existsSync(out), ok, output);
  return ok ? readFileSync(out, 'utf8') : output;
}
const soak = series(1801, i => 5000 + i + (i >= 1501 ? 1 : 0), i => i);
soak.workload.phase = 'soak';
const soakPath = file('synthetic-soak.json');
writeFileSync(soakPath, encode(soak));
const soakArgs = ['--report', soakPath];
const validated = verify(stage2, 'soak', soakArgs, 'validated');
assert.equal(validated, verify(stage0, 'soak', soakArgs, 'control'));
assert.equal(JSON.parse(validated).post_warm_growth_bytes, 1202);
const linked = file('linked.json');
symlinkSync(soakPath, linked);
verify(stage2, 'soak', ['--report', linked], 'linked-soak', false);
for (const change of [
  x => { x.samples.splice(100, 5); },
  x => { x.samples.splice(0, 2); },
  x => { x.build_manifest_sha256 = sha('wrong'); },
  x => { x.action_trace.steps[1].target = 'wrong'; },
  x => { x.samples[123].user_cpu_ticks = 0; },
  x => { x.samples[123].rss_bytes = 1e8; },
  x => { x.executable.runtime_sha256 = sha('other'); },
  x => { x.promotion_eligible = true; },
  x => { x.extra = true; },
  x => {
    x.peak_rss_bytes = 1e8;
    for (const p of x.samples.slice(-151)) p.rss_bytes = x.peak_rss_bytes;
  },
]) {
  const changed = structuredClone(soak);
  change(changed);
  writeFileSync(soakPath, encode(changed));
  verify(stage2, 'soak', soakArgs, 'rejected', false);
}
console.log('Soak windows, canonical records and integrity checks passed.');

// Exercise artifact binding against two actual, distinct executables.
// The second executable only stands in for Electron in this parser test.
// A second SHA executable is too small to exercise the successful 4:1
// package budget when the bootstrap compiler also selects a minimal runtime.
const alternative = file('actors');
const altBuild = build(stage0, 'testdata/selfhost/actor_state.t4', alternative, 'linux-x64');
assert.ok(statSync(alternative).size >= 4 * (statSync(packaged).size + 10));
altBuild.target = 'electron-linux-x64';
altBuild.compiler_version = 'tetra.surface2.electron-producer.v1 electron/29.1.0';
altBuild.source_units = [{module: 'electron-app/main.js', sha256: sha('fixture')}];
altBuild.source_closure_sha256 = sha(JSON.stringify(altBuild.source_units));
const draw = file('surface');
const other = file('electron');
mkdirSync(draw);
mkdirSync(other);
for (let i = 1; i <= 30; i++) {
  for (const alt of [false, true]) {
    const report = series(10, j => (alt ? 50000000 : 15000000) + i + j,
      j => (j === 10 ? (alt ? i + 10 : i % 3) : 0));
    const b = structuredClone(alt ? altBuild : product);
    b.vcs = {kind: 'git', commit: 'a'.repeat(40), dirty: false};
    report.build_manifest = b;
    report.build_manifest_sha256 = sha(encode(b));
    report.workload.pair_id = 'pair-' + i;
    report.workload.run_index = 3 * i;
    report.environment.clock_ticks_per_second = 100;
    if (alt) {
      report.workload.variant = 'electron';
      report.executable = {
        requested_path: alternative, resolved_path: alternative, sha256: b.binary_sha256,
        runtime_path: alternative, runtime_sha256: b.binary_sha256,
      };
      report.package = {
        requested_path: alternative, resolved_path: alternative, kind: 'file',
        sha256: b.binary_sha256, bytes: statSync(alternative).size, file_count: 1,
      };
    }
    const dest = join(alt ? other : draw, (alt ? 31 - i : i) + '.json');
    writeFileSync(dest, encode(report));
  }
}
const freeze = ['--root', dir, '--surface-dir', 'surface', '--electron-dir', 'electron'];
const frozen = verify(stage2, 'freeze-pairs', freeze, 'pairs');
assert.equal(frozen, verify(stage0, 'freeze-pairs', freeze, 'control-pairs'));
const compare = ['--manifest', file('pairs.json')];
const summary = verify(stage2, 'compare', compare, 'summary');
assert.equal(summary, verify(stage0, 'compare', compare, 'control-summary'));
const joined = JSON.parse(summary);
assert.equal(joined.pair_count, 30);
assert.deepEqual(joined.pairs.map(p => p.run_index), Array.from({length: 30}, (_, i) => 3*i+3));
assert.equal(joined.median_surface_cpu_core_fraction, 0.001);
const row = join(draw, '1.json');
const original = readFileSync(row, 'utf8');
for (const change of [
  x => { x.workload.pair_id = 'pair-2'; },
  x => { x.workload.run_index = 1000; },
  x => { x.environment.page_size++; },
  x => { x.args.push('unexpected'); },
  x => { x.samples.pop(); },
  x => { x.action_trace.target_driver = 'runner-forgery'; },
  x => {
    x.build_manifest.vcs.dirty = true;
    x.build_manifest_sha256 = sha(encode(x.build_manifest));
  },
]) {
  const r = JSON.parse(original);
  change(r);
  writeFileSync(row, encode(r));
  verify(stage2, 'freeze-pairs', freeze, 'unstable', false);
}
verify(stage2, 'compare', compare, 'stale-pairs', false);
writeFileSync(row, original);
writeFileSync(join(bundle, 'app.js'), 'changed after measurement');
verify(stage2, 'compare', compare, 'changed-package', false);
writeFileSync(join(bundle, 'app.js'), 'test asset');
for (let i = 1; i <= 16; i++) {
  const path = join(draw, i + '.json');
  const r = read(path);
  r.samples.at(-1).user_cpu_ticks += 5;
  writeFileSync(path, encode(r));
}
verify(stage2, 'freeze-pairs', freeze, 'excess');
verify(stage2, 'compare', ['--manifest', file('excess.json')], 'over-budget', false);
console.log('Paired evidence binding, protocol, artifact revalidation and budgets passed.');
