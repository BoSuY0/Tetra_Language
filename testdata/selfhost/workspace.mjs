import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { spawnSync } from 'node:child_process';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'workspace with spaces-'));
const manifest = join(root, 'Tetra.workspace');
const run = (...args) => evaluate(stage2, ['workspace', ...args]);
const bad = (...args) => evaluate(stage2, ['workspace', ...args], false);
const create = path => evaluate(stage2, ['new', 'app', join(root, path)]);
const mutate = (verb, member) => [verb, member, '--workspace', root];
const read = file => readFileSync(file, 'utf8');
const parsed = (...args) => JSON.parse(run(...args));
const compare = verb => {
  const args = [verb, '--format=json', root];
  const result = parsed(...args);
  assert.deepEqual(result, JSON.parse(evaluate(stage0, ['workspace', ...args])));
  return result;
};
run('init', root);
bad('init', root);
assert.equal(read(manifest), 'workspace "tetra.workspace.v1"\n');
assert.equal(compare('list').members, null);
for (const name of ['App', 'Lib', 'Other']) {
  create(name);
  run(...mutate('add', name));
}
const before = read(manifest);
bad(...mutate('add', 'App'));
bad(...mutate('add', '../outside'));
bad(...mutate('remove', 'absent'));
assert.equal(read(manifest), before);
const app = join(root, 'App');
const lib = join(root, 'Lib');
const file = dir => join(dir, 'src/main.t4');
const source = `module helper

pub func identity(n: Int) -> Int:
    return n

func main() -> Int:
    return 0
`;
// The dependency's module filename must match the imported module.
const header = join(lib, 'Capsule.t4');
writeFileSync(header, read(header).replace('src/main.t4', 'src/helper.t4'));
writeFileSync(file(lib), '// This file has no module or executable code.\n');
const helper = join(lib, 'src/helper.t4');
writeFileSync(helper, source);
writeFileSync(file(app), `module main
import helper as dep

func main() -> Int:
    return dep.identity(7)
`);
evaluate(stage2, ['project', 'deps', 'add', '--path=../Lib', app]);
assert.equal(compare('list').members.length, 3);
assert.equal(compare('check').status, 'pass');
assert.deepEqual(compare('graph').edges.map(e => [e.from, e.to]), [['App', 'Lib']]);
assert.match(bad('sync', '--check', root), /would generate/);
assert.ok(!existsSync(join(lib, 'Tetra.lock')));
const sync = run('sync', '--jobs=2', root);
assert.match(sync, /synced: Lib[\s\S]+synced: App/);
run('sync', '--check', root);
evaluate(stage0, ['workspace', 'sync', '--check', root]);
const invoke = (image, args) => {
  const r = spawnSync(image, args, { env: {PATH: ''}, timeout: 4000 });
  assert.ifError(r.error);
  assert.equal(r.status, 7, r.stderr.toString());
};
invoke(stage2, ['workspace', ...mutate('run', 'App')]);
const output = join(root, 'build');
const result = parsed('build', '--format=json', '-O3', '-o', output, root);
assert.equal(result.total, 3);
assert.equal(result.passed, 3);
assert.deepEqual(result.members.map(m => m.path), ['Lib', 'App', 'Other']);
invoke(join(output, 'App/app'), []);
for (const level of ['-O1', '--release']) {
  const check = parsed('build', '--format=json', level, '--islands-debug', '-o', output, root);
  assert.equal(check.passed, 3);
  invoke(join(output, 'App/app'), []);
}
assert.match(run('test', '--jobs=2', root), /3\/3 passed/);
writeFileSync(helper, source.replace('return n', 'return missing'));
const jsonFail = (...args) => {
  const r = spawnSync(stage2, ['workspace', ...args, '--format=json', root],
    {encoding: 'utf8', timeout: 5000, env: {PATH: ''}});
  assert.ifError(r.error);
  assert.equal(r.status, 1, r.stderr);
  return JSON.parse(r.stdout);
};
const failed = jsonFail('build', '--out-dir=' + join(root, 'failed'));
assert.deepEqual(failed.members.map(m => m.status), ['fail', 'skipped', 'pass']);
assert.equal(failed.members[1].exit_code, undefined);
assert.match(failed.members[1].detail, /blocked by failed dependency Lib/);
writeFileSync(helper, source);
writeFileSync(join(lib, 'tests/broken.t4'), 'test "broken":\n    expect false\n');
const tests = jsonFail('test', '--fail-fast');
assert.deepEqual(tests.members.map(m => m.status), ['fail', 'skipped', 'skipped']);
assert.match(tests.members[2].detail, /fail-fast after Lib/);
run(...mutate('remove', lib));
assert.match(bad('check', root), /not a workspace member/);
run(...mutate('add', lib));
run('check', root);
console.log('Workspace graph, sync, build, run, tests and dependency failures passed.');
