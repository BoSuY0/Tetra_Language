import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {existsSync, readFileSync, writeFileSync} from 'node:fs';
import {evaluate, stage0, stage2} from './cli.mjs';
import {create} from './dev_fixture.mjs';

const {entry, token, recipe, path, source, accent} = create();
const read = file => JSON.parse(readFileSync(file, 'utf8'));
const target = 'wasm32-web';
function web(cc, name) {
  evaluate(cc, ['build', '--target', target, '-o', path(name + '.wasm'), entry]);
  return read(path(name + '.wasm-web-generation.json'));
}
function sameSchema(label) {
  const expected = web(stage0, 'control-' + label);
  const actual = web(stage2, 'native-' + label);
  for (const field of ['surface_state_slots', 'surface_action_count',
    'surface_state_schema_sha256', 'surface_action_schema_sha256']) {
    assert.ok(expected[field], field);
    assert.equal(actual[field], expected[field], field);
  }
  return actual;
}
const simple = sameSchema('simple');
assert.equal(simple.surface_state_slots, 1);
assert.equal(simple.surface_action_count, 2);
const nested = source.replace('struct State:', [
  'struct Inner:', '    name: String', '    age: Int', 'struct State:', '    data: Inner',
].join('\n')).replace('State(revision:', 'State(data: Inner(name: "hi", age: 7), revision:');
writeFileSync(entry, nested);
const expanded = sameSchema('nested');
assert.notEqual(expanded.surface_state_schema_sha256, simple.surface_state_schema_sha256);
assert.equal(expanded.surface_action_schema_sha256, simple.surface_action_schema_sha256);
for (const [before, after] of [
  ['func view(', 'func draw('],
  ['state: borrow State', 'state: inout State'],
  ['state: inout State', 'state: borrow State'],
  ['action: Action', 'action: borrow Action'],
  ['func init()', 'func init(x: Bool)'],
]) {
  writeFileSync(entry, source.replace(before, after));
  assert.match(evaluate(stage2, ['check', entry], false), /surface/i);
}
writeFileSync(entry, source);
console.log('Static Surface convention, ownership and state/action schemas passed.');

function dev(name, extra, ok = true) {
  const report = path(name + '.json');
  const args = ['surface', 'dev', '--out-dir', path(name), '--report', report, ...extra];
  const output = evaluate(stage2, args, ok);
  assert.ok(existsSync(report), output);
  return read(report);
}
const changes = ['--change-file', 'source:' + entry, '--change-file=recipe:' + recipe,
  '--change-file', 'token:' + token];
for (const platform of ['linux-x64', target]) {
  const result = dev(platform, ['--target', platform, '--source', entry, ...changes]);
  assert.ok(result.pass);
  assert.equal(result.hot_reload_claim, false);
  assert.deepEqual(result.steps.map(s => s.kind),
    ['initial', 'warm-cache', 'token-change', 'recipe-change', 'source-change']);
  for (const [n, step] of result.steps.entries()) {
    const app = step.output_path;
    assert.equal(step.state_schema_sha256, simple.surface_state_schema_sha256);
    assert.equal(step.pass, true);
    const kind = n === 1 ? 'cache_hits' : 'compiled_modules';
    assert.deepEqual(step[kind], ['app.main', 'design.recipes', 'design.tokens', 'lib.core.scene']);
    if (n === 1) {
      assert.equal(step.compiled_modules, null);
      assert.deepEqual(readFileSync(app), readFileSync(result.steps[0].output_path));
    }
    if (platform === target) {
      const gen = read(app.replace(/\.wasm$/, '.wasm-web-generation.json'));
      assert.equal(gen.surface_state_schema_sha256, step.state_schema_sha256);
      const {instance} = await WebAssembly.instantiate(readFileSync(app));
      assert.equal(instance.exports.tetra_main(), 42);
    } else {
      assert.equal(spawnSync(app, {env: {PATH: ''}, timeout: 1000}).status, 42);
    }
  }
}
assert.equal(readFileSync(token, 'utf8'), accent);
assert.equal(readFileSync(entry, 'utf8'), source);
assert.equal(dev('simple', [entry]).steps.length, 2);
const ignored = path('design/ignored.t4');
writeFileSync(ignored, 'module ignored\n');
const rejected = dev('unused', [entry, '--change-file', 'token:' + ignored], false);
assert.equal(rejected.pass, false);
assert.equal(rejected.steps.at(-1).pass, false);
assert.ok(!existsSync(rejected.steps.at(-1).output_path));
assert.equal(readFileSync(ignored, 'utf8'), 'module ignored\n');
writeFileSync(entry, 'module app.main\n// morph\nfunc main() -> Int:\n    let x: Int =\n');
const broken = dev('broken', [entry, '--diagnostics=json'], false);
assert.equal(broken.pass, false);
assert.equal(broken.steps.length, 1);
assert.equal(broken.source_diagnostics[0].kind, 'morph');
assert.ok(broken.source_diagnostics[0].line > 0);
assert.equal(broken.source_diagnostics[0].path, entry);
console.log('Linux and Web warm cache, protected overlays and positioned failures passed.');
