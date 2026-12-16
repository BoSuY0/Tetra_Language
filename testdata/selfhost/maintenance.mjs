// Keep destructive command probes in their own disposable working directory.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import {
  existsSync, mkdirSync, mkdtempSync, readFileSync, symlinkSync, writeFileSync,
} from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work, evaluate } from './cli.mjs';

const root = mkdtempSync(join(work, 'maintenance-'));
const file = (...path) => join(root, ...path);
const data = f => JSON.parse(readFileSync(f, 'utf8'));
function run(ok, ...args) {
  const r = spawnSync(stage2, args, { cwd: root, encoding: 'utf8', timeout: 18000,
    env: { PATH: file('empty'), TMPDIR: root } });
  assert.ifError(r.error);
  assert.equal(r.signal, null);
  assert.equal(r.status === 0, ok, args.join(' ') + '\n' + r.stderr + r.stdout);
  return r.stdout.trim();
}

const names = ['.tetra_cache', 'tetra_cache'];
const original = file('source.t4');
writeFileSync(original, 'preserve\n');
for (const name of names) {
  for (const target of ['linux-x64', 'windows-x64']) {
    const dir = file(name, target, 'nested');
    mkdirSync(dir, { recursive: true });
    writeFileSync(join(dir, 'table'), 'cached');
    symlinkSync(root, join(dir, 'outside'));
  }
}
run(false, 'clean', '--target=../');
run(false, 'clean', '.');
run(true, 'clean', '--target=linux-x64');
for (const name of names) {
  assert.equal(existsSync(file(name, 'linux-x64')), false);
  assert.equal(readFileSync(file(name, 'windows-x64/nested/table'), 'utf8'), 'cached');
}
run(true, 'clean');
for (const name of names) assert.equal(existsSync(file(name)), false);
assert.equal(readFileSync(original, 'utf8'), 'preserve\n');

const doctor = ['doctor', '--format=json'];
const repo = JSON.parse(evaluate(stage2, doctor));
assert.equal(repo.status, 'pass');
for (const name of ['target metadata', 'docs manifest surface', 'runtime exports']) {
  assert.equal(repo.checks.find(c => c.name === name).status, 'pass');
}
const studio = [...doctor, 'examples/apps/tetra_studio'];
assert.equal(evaluate(stage2, studio), evaluate(stage0, studio));
run(true, 'new', 'app', '--lock', file('Proof'));
assert.equal(JSON.parse(run(true, ...doctor, 'Proof')).status, 'pass');
writeFileSync(file('Proof/Tetra.lock'), '{}');
const stale = JSON.parse(run(false, ...doctor, 'Proof'));
assert.equal(stale.checks.find(c => c.name === 'project lock').status, 'fail');
assert.equal(readFileSync(file('Proof/Tetra.lock'), 'utf8'), '{}');

const list = ['smoke', '--list', '--format=json'];
assert.equal(evaluate(stage2, list), evaluate(stage0, list));
for (const [target, runs] of [['linux-x64', 70], ['wasm32-web', 12], ['wasm32-wasi', 10]]) {
  const out = file(target + '.json');
  run(true, 'smoke', '--target', target, '--islands-debug', '--report-format=both',
    '--report', out);
  const report = data(out);
  assert.equal(report.failed, 0);
  assert.ok(report.cases.every(c => c.pass));
  assert.equal(report.cases.filter(c => c.ran && c.expected_exit === c.actual_exit).length, runs);
  const overflow = report.islands_debug_scope.find(row => row.name === 'overflow_trap');
  if (target === 'linux-x64') {
    assert.equal(overflow.status, 'live_trap');
    assert.equal(report.cases.find(c => c.name === 'islands_overflow').actual_exit, 70);
  } else {
    assert.equal(overflow.status, 'not_run_nonclaim');
    assert.equal(report.cases.filter(c => c.unsupported).length, 3);
    for (const c of report.cases) {
      if (c.ran) assert.ok(WebAssembly.validate(readFileSync(c.out_path)));
      else assert.ok(c.diagnostic.includes(c.expected_diagnostic));
    }
  }
  assert.equal(report.cases.find(c => c.name === 'core_slices_smoke').actual_exit, 42);
  assert.match(readFileSync(file(target + '.toon'), 'utf8'), /failed: 0/);
}
run(true, 'smoke', '--run=false', '--report=build-only.json');
assert.ok(data(file('build-only.json')).cases.every(c => !c.ran && c.pass));
for (const target of ['windows-x64', 'macos-x64']) {
  const reference = JSON.parse(evaluate(stage0, [...list, '--target=' + target])).cases;
  const out = file(target + '.json');
  run(true, 'smoke', '--target', target, '--run=false', '--report', out);
  const report = data(out);
  assert.equal(report.failed, 0);
  assert.equal(report.cases.length, 70);
  assert.deepEqual(report.cases.map(c => c.name), reference.map(c => c.name));
  assert.equal(report.cases.filter(c => c.unsupported).length, 15);
  for (const [i, c] of report.cases.entries()) {
    assert.ok(c.pass && !c.ran);
    assert.equal(c.expected_exit, reference[i].expected_exit);
    if (c.unsupported) {
      assert.ok(reference[i].unsupported, c.name);
      assert.ok(c.expected_diagnostic && c.diagnostic.includes(c.expected_diagnostic));
    } else {
      // Non-Wasm smoke artifacts are removed when the build directory closes.
      const suffix = target === 'windows-x64' ? '.exe' : '';
      assert.ok(c.out_path.endsWith('/' + c.name + suffix));
    }
  }
}
console.log('Doctor, target cleanup, Linux, desktop and Wasm smoke programs passed.');
