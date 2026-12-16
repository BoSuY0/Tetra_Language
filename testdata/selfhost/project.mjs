// Local graphs use the same Capsule fields, module roots, capability checks
// and source digests in project commands and in ordinary compilation.
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, writeFileSync, existsSync, mkdirSync, symlinkSync }
  from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work, evaluate } from './cli.mjs';

const root = mkdtempSync(join(work, 'capsules-'));
const app = join(root, 'Tiny');
const lib = join(root, 'Shared');
const run = (...args) => evaluate(stage2, args);
const bad = (...args) => evaluate(stage2, args, false);
const seed = (...args) => evaluate(stage0, args);
const read = file => readFileSync(file, 'utf8');
const load = file => JSON.parse(read(file));
const capsule = join(app, 'Capsule.t4');
const dep = join(lib, 'Capsule.t4');
const source = join(lib, 'src/api.t4');
const main = join(app, 'src/main.t4');
const lock = join(app, 'Tetra.lock');
const addition = ['project', 'deps', 'add', '--path', '../Shared', app];
const check = ['project', 'sync', '--check', app];
const sync = ['project', 'sync', '--jobs=2', app];
run('new', 'app', '--lock', app);
run('new', 'lib', lib);
const original = read(capsule);
const comment = '\n    // Independent note\n';
writeFileSync(capsule, original + comment);
const pristine = read(capsule);
bad('project', 'deps', 'add', '--path=.', app);
bad('project', 'deps', 'add', '--path=../Shared', '--id=bad\nnode', app);
assert.equal(read(capsule), pristine);
assert.match(run(...addition), /Added dependency: tetra:\/\/libs\/shared 0.1.0 ..\/Shared/);
const first = read(capsule);
assert.ok(first.startsWith(pristine));
bad(...addition);
bad('project', 'deps', 'remove', '--id=libs/shared', '--version=1.2.3', app);
assert.equal(read(capsule), first);
assert.match(run('project', 'deps', 'check', app), /Dependencies OK: 1/);
writeFileSync(main, `module main
import api as library
func main() -> Int:
    return library.identity(42) - 42
`);
bad(...check);
bad('check', app);
bad('check', main);
bad('project', 'sync', '--target=linux-x64', '--all-targets', app);
assert.ok(!existsSync(join(app, 'artifacts')));
const base = join(root, 'repaired-app');
bad('build', '--artifacts=strict', app, '-o', base);
bad('build', '--artifacts=update', app, '-o', base);
bad('build', '--jobs=5', app, '-o', base);
assert.ok(!existsSync(join(app, 'artifacts')));
assert.match(run('build', '--jobs=2', '--artifacts=auto', app, '-o', base),
  /Artifacts repaired:/);
evaluate(base, []);
run(...check);
seed(...check);
run('run', app);
run('run', main);
const artifact = join(app, 'artifacts/api.linux-x64.tobj');
const header = join(app, 'interfaces/api.t4i');
const listing = read(capsule);
const locked = read(lock);
assert.ok(listing.includes('seed seeds/tiny-deps.t4s'));
assert.ok(readFileSync(artifact).includes('api.identity'));
assert.equal(read(header).trim(), seed('interface', source));
run(...sync);
assert.equal(read(capsule), listing);
assert.equal(read(lock), locked);
const tampered = load(lock);
tampered.capsules[0].permissions = ['mem'];
writeFileSync(lock, JSON.stringify(tampered));
bad(...check);
bad('run', app);
run('build', '--artifacts', 'auto', '--target=linux-x64', main, '-o', base + '2');
evaluate(base + '2', []);
assert.equal(read(lock), locked);
writeFileSync(lock, JSON.stringify({ ...load(lock), signature: 'external' }));
bad(...sync);
assert.equal(load(lock).signature, 'external');
writeFileSync(lock, locked);
const code = read(source);
writeFileSync(source, code.replace('return value', 'return value + 1'));
bad(...check);
bad('check', app);
run(...sync);
run(...check);
bad('run', app);
writeFileSync(source, code);
run('project', 'sync', '--all-targets', app);
assert.equal(read(lock), locked);
writeFileSync(dep, read(dep) + '    permission "mem"\n');
bad('project', 'deps', 'check', app);
bad(...sync);
bad('check', app);
assert.equal(read(lock), locked);
run('project', 'deps', 'remove', '--id', 'libs/shared', app);
assert.ok(!read(capsule).includes('tetra://libs/shared'));
assert.ok(read(capsule).startsWith(pristine));
bad('project', 'deps', 'check', '--unknown', app);

// A local project module is not trusted standard library code.
const third = join(root, 'Custom');
run('new', 'app', third);
const manifest = join(third, 'Capsule.t4');
const entry = join(third, 'src/main.t4');
const spec = read(manifest).replace('    target "linux-x64"', [
  '    source "other"',
  '    targets:',
  '        linux-x64',
  '        wasm32-web',
].join('\n'));
writeFileSync(manifest, spec);
mkdirSync(join(third, 'other'));
const helper = join(third, 'other/extra.t4');
writeFileSync(entry, `module main
import extra
func main() -> Int:
    return extra.result()
`);
writeFileSync(helper, 'module extra\npub func result() -> Int:\n    return 0\n');
run('run', third);
run('run', '--target=wasm32-web', entry);
const both = join(root, 'multi-target');
mkdirSync(both);
run('build', '--all-targets', '--jobs', '2', '-o', both, third);
evaluate(join(both, 'app-linux-x64'), []);
assert.ok(WebAssembly.validate(readFileSync(join(both, 'app-wasm32-web.wasm'))));
// A non-entry source inherits the project only when its declared name
// matches a configured module root. A standalone source link is readable
// but must not mount the destination's package.
const alternate = join(third, 'other/alternate.t4');
const alias = join(root, 'standalone.t4');
symlinkSync(alternate, alias);
const other = read(entry).replace('module main', 'module alternate');
writeFileSync(alternate, other);
run('run', alternate);
writeFileSync(alternate, other.replace('import extra\n', '').replace('extra.result()', '0') +
  '\nfunc side()\nuses actors:\n    return\n');
assert.match(bad('check', alternate), /missing Capsule.t4 permission/);
run('run', alias);
writeFileSync(alternate, read(alternate).replace('module alternate', 'module standalone'));
run('run', alternate);
writeFileSync(alternate, `module alternate
test "local buffer":
    let values = core.make_u8(8)
    expect values.len == 8
`);
assert.match(run('test', alternate), /PASS local buffer/);
writeFileSync(manifest, spec + '    allow:\n        ffi.deny\n');
assert.match(bad('test', alternate), /missing uses effect/);
writeFileSync(manifest, spec);
writeFileSync(helper, read(helper) + '\nfunc side()\nuses actors:\n    return\n');
bad('run', third);

// An implicit executable is still governed by its nearest package. Keep
// the legacy spelling working, including dependency and permission checks.
const legacy = join(root, 'Legacy');
const old = join(legacy, 'Tetra.capsule');
const current = join(legacy, 'Capsule.t4');
const implicit = join(legacy, 'src/main.tetra');
mkdirSync(join(legacy, 'src'), { recursive: true });
const metadata = `manifest "tetra.capsule.v1"
capsule Legacy:
    id "tetra://example/legacy"
    version "1.0.0"
    target "linux-x64"
`;
const io = '    permission "io"\n';
writeFileSync(old, metadata + io);
writeFileSync(implicit, 'func main() -> Int\nuses io:\n    print("legacy")\n    return 0\n');
for (const path of [implicit, old, legacy]) assert.equal(run('run', path), 'legacy');
writeFileSync(current, metadata);
assert.match(bad('check', implicit), /missing Capsule.t4 permission/);
writeFileSync(current, metadata + io + '    dependency "tetra://example/other" "1.0.0"\n');
assert.match(bad('build', '-o', join(legacy, 'app'), implicit), /missing dependency/);
const actor = 'examples/cli/projects/dogfood_actor_task';
run('run', actor);
writeFileSync(current, metadata + '    permission "actors"\n    permission "runtime"\n');
writeFileSync(implicit, read(join(actor, 'src/main.tetra')) +
  '\nfunc side()\nuses io:\n    print("disallowed")\n');
assert.match(bad('check', implicit), /missing Capsule.t4 permission/);
assert.match(bad('check', 'examples/cli/projects/eco_dogfood/src/main.tetra'),
  /missing dependency/);

// A module-less entry still belongs to the Capsule. Compare against the
// reference's project build: its loose-file path drops both target and grants.
for (const name of ['dogfood_wasi', 'dogfood_web_ui', 'tetra_control_center']) {
  const dir = join('examples/cli/projects', name);
  const file = join(dir, 'src/main.tetra');
  const wasi = name === 'dogfood_wasi';
  const expected = wasi ? 'wasi dogfood: ok' : '';
  const output = join(root, name);
  for (const [label, build, source] of [
    ['project', seed, dir], ['directory', run, dir], ['entry', run, file],
  ]) {
    const product = output + '-' + label + '.wasm';
    build('build', '-O3', '-o', product, source);
    const runner = wasi ? 'scripts/tools/wasi_run_module.mjs' : 'testdata/selfhost/web.mjs';
    assert.equal(evaluate(process.execPath, [runner, product]), expected);
  }
  assert.deepEqual(readFileSync(output + '-directory.wasm'), readFileSync(output + '-entry.wasm'));
  for (const [label, build] of [['reference', seed], ['native', run]]) {
    const product = output + '-' + label;
    build('build', '-O3', '--target=linux-x64', '-o', product, file);
    assert.equal(evaluate(product, []), expected);
  }
}
console.log('Dependency edits, artifact generation, locks, imports and source changes passed.');
