import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

function run(...args) {
  return evaluate(stage2, args);
}

assert.equal(run('version'), evaluate(stage0, ['version']));
assert.match(run('--help'), /materialize/);
for (const compiler of [stage0, stage2]) {
  const help = spawnSync(compiler, ['build', '-h'], { encoding: 'utf8', env: { PATH: '' } });
  assert.ifError(help.error);
  assert.equal(help.status, 0);
  assert.equal(help.stdout, '');
  assert.match(help.stderr, /--?emit\b/);
  if (compiler === stage2) assert.match(help.stderr, /--emit/);
}
for (const command of ['formats', 'features']) {
  for (const format of ['json', 'text', 'toon']) {
    const expected = evaluate(stage0, [command, '--format', format]);
    assert.equal(run(command, '--format=' + format), expected);
  }
}
assert.match(evaluate(stage2, ['features', '--format', 'csv'], false), /format/);
assert.match(evaluate(stage2, ['version', 'extra'], false), /arguments/);
const info = JSON.parse(run('targets', '--experimental', '--format=json'));
const targets = Object.fromEntries(info.targets.map(t => [t.triple, t]));
assert.equal(Object.keys(targets).length, 16);
const referenceTargets = JSON.parse(evaluate(stage0, ['targets', '--format=json']));
assert.deepEqual(info.supported, referenceTargets.supported);
const release = JSON.parse(run('targets', '--format=json'));
assert.equal(release.targets.length, 12);
assert.deepEqual(release.build_only, referenceTargets.build_only);
assert.deepEqual(release.planned, referenceTargets.planned);
assert.deepEqual(release.targets, info.targets.slice(0, 12));
for (const [i, entry] of release.targets.entries()) {
  const ref = referenceTargets.targets[i];
  // Browser and WASI discovery depends on PATH, TMPDIR and the selected runner.
  // Linux ILP32 descriptions name compiler-specific restrictions.
  const stable = t => {
    const copy = {...t};
    if (t.arch === 'wasm32') {
      if (t.run_supported) assert.ok(t.run_runner);
      else assert.ok(t.run_unsupported_reason);
      delete copy.run_runner;
      delete copy.run_supported;
      delete copy.run_unsupported_reason;
    }
    if (['linux-x86', 'linux-x32'].includes(t.triple)) {
      assert.match(t.unsupported_reason, /runtime\/stdlib\/FFI.*not implemented yet/i);
      delete copy.unsupported_reason;
    }
    return copy;
  };
  assert.deepEqual(stable(entry), stable(ref), entry.triple);
}
assert.deepEqual(JSON.parse(run('doctor', '--format=json')),
  JSON.parse(evaluate(stage0, ['doctor', '--format=json'])));
for (const source of [
  'examples/cli/flow/flow_hello.tetra',
  'testdata/selfhost/checked_numbers.t4',
  'testdata/selfhost/optional_chain.t4',
  'testdata/selfhost/invalid_bound.t4',
  'testdata/selfhost/invalid_protocol.t4'
]) {
  const args = ['lsp', '--stdio-smoke', source];
  const reference = JSON.parse(evaluate(stage0, args));
  const actual = JSON.parse(run(...args, '--format=json'));
  assert.equal(actual.uri, source);
  assert.ok(actual.symbols.length > 1 && actual.hovers.length > 1);
  assert.deepEqual(actual.symbols, reference.symbols);
  assert.deepEqual(actual.hovers, reference.hovers);
  assert.equal(actual.diagnostics.length, source.includes('invalid_') ? 1 : 0);
  const positions = report => report.diagnostics.map(({message, ...details}) => details);
  assert.deepEqual(positions(actual), positions(reference));
  if (actual.diagnostics.length) {
    assert.match(actual.diagnostics[0].message, /protocol|where contract/);
  } else {
    assert.equal(run(...args, '--format=toon'), evaluate(stage0, [...args, '--format=toon']));
  }
}
assert.match(evaluate(stage2, ['lsp', '--stdio', '--format=toon'], false), /JSON-RPC/);
assert.equal(run('lsp', '--stdio', '--format=json'), '');
assert.equal(targets['linux-x32'].register_width_bits, 64);
assert.equal(targets['linux-x32'].pointer_width_bits, 32);
assert.equal(targets['i386-freestanding'].run_supported, false);
assert.match(run('targets', '--format', 'toon'), /wasm32-web/);
for (const target of ['wasm32-web', 'wasm32-wasi']) {
  assert.equal(targets[target].run_supported, true);
  const args = ['run', '-I', '.', '--target', target];
  assert.equal(run(...args, 'testdata/selfhost/target.t4'), target);
  const file = 'examples/cli/smoke/scalars/bool_smoke.tetra';
  const exit = spawnSync(stage2, [...args, file], {env: {PATH: ''}, timeout: 8000});
  assert.equal(exit.status, 42, exit.stderr?.toString());
}
const guest = mkdtempSync(join(work, 'guest-'));
const sample = 'examples/cli/platforms/wasi_commands.t4';
writeFileSync(join(guest, 'input.txt'), 'phase8-io\n');
const wasi = ['run', '-I', '.', '--target=wasm32-wasi', '--wasi-dir', guest];
const env = '--wasi-env=TETRA_WASI_SMOKE=known';
assert.match(run(...wasi, env, sample, '--', 'known-argument'), /files, args, env and clock OK/);
assert.equal(readFileSync(join(guest, 'output.txt'), 'utf8'), 'phase8-ok\n');
assert.match(evaluate(stage2, ['run', env, sample], false), /require run/);
const web = ['run', '-I', '.', '--target=wasm32-web'];
assert.match(evaluate(stage2, [...web, 'testdata/selfhost/target.t4', '--', 'x'], false),
  /no program arguments/);
// Studio's polling loop needs user input. An unattended browser must report
// its deadline, never a successful run just because a window was opened.
assert.match(evaluate(stage2, [...web, 'examples/apps/tetra_studio'], false),
  /browser result timeout/);
const project = mkdtempSync(join(work, 'platforms-'));
// One token overflows the short length and line fields. Its successor
// also needs the extended column. Neither may truncate or alias the other.
const extended = join(mkdtempSync(join(work, 'wide-')), 'extended.t4');
const prefix = 'module extended\n' + '\n'.repeat(524287) + 'func main() -> Int:\n';
const literal = 'x'.repeat(70003);
const expression = '    return ("' + literal + '").len - 70003\n';
writeFileSync(extended, prefix + expression);
assert.equal(run('run', extended), '');
writeFileSync(extended, prefix + '    return ' + ' '.repeat(5000) + 'unknown\n');
assert.match(evaluate(stage2, ['check', extended], false), /524290:5012:/);
writeFileSync(join(project, 'Capsule.t4'), [
  'capsule Platforms:',
  '    entry "target.t4"',
  '    target "wasm32-web"',
  '    target "linux-x64"',
  '    target "windows-x64"',
  '    allow:',
  '        io',
  '',
].join('\n'));
writeFileSync(join(project, 'target.t4'), readFileSync('testdata/selfhost/target.t4'));
function local(...args) {
  const result = spawnSync(stage2, args, {
    cwd: project, env: {PATH: ''}, encoding: 'utf8', timeout: 8000,
  });
  assert.equal(result.status, 0, result.stderr || result.error?.message);
  return result.stdout.trim();
}
assert.equal(local('run'), 'wasm32-web');
local('build');
assert.equal(readFileSync(join(project, 'app.wasm')).toString('hex', 0, 4), '0061736d');
local('build', '--all-targets', '-o=.');
assert.deepEqual(readFileSync(join(project, 'app-wasm32-web.wasm')),
  readFileSync(join(project, 'app.wasm')));
assert.equal(readFileSync(join(project, 'app-windows-x64.exe')).toString('ascii', 0, 2), 'MZ');
assert.equal(evaluate(join(project, 'app-linux-x64'), []), 'linux-x64');
assert.equal(local('run', '--target=linux-x64', '--runtime=builtin', '--allocator=global',
  '--actor-workers=1', '--actor-limit=8'), 'linux-x64');
assert.equal(local('run', '--target', 'linux-x64', '--allocator', 'arena'), 'linux-x64');
const conflict = ['build', project, '--allocator=arena', '--memory-runtime-v2'];
assert.match(evaluate(stage2, conflict, false), /conflicting allocator/);
assert.match(evaluate(stage2, ['build', '--all-targets', '--target=linux-x64', project], false),
  /without an explicit target/);
console.log('Self-hosted metadata, target selection and WebAssembly runners OK');
