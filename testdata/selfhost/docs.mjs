import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work, evaluate } from './cli.mjs';

const root = mkdtempSync(join(work, 'doc-'));
const file = name => join(root, name);
const read = name => readFileSync(file(name), 'utf8');
const write = (name, body) => writeFileSync(file(name), body);
const run = (...args) => evaluate(stage2, ['doc', ...args]);
const fail = (...args) => evaluate(stage2, ['doc', ...args], false);
const empty = run(root);
assert.match(empty, /"module_count":0,"entry_count":0/);
assert.equal(empty, evaluate(stage0, ['doc', root]));
const library = ['lib/core', 'examples/cli/flow/flow_grammar_surface_smoke.tetra'];
const expected = evaluate(stage0, ['doc', ...library]);
assert.ok(expected.includes('### Protocols'));
assert.equal(run(...library), expected);

const src = file('answer.t4');
const source = [
  'module answer', '', '/// Return <the answer> & a "quote".',
  '/// ```tetra', '/// expect answer() == 42', '/// ```',
  'pub func answer() -> Int:', '    return 42', '',
  '/// ```tetra', '/// func main() -> Int:', '///     return 0', '/// ```',
  'pub func value() -> Int:', '    return 3', '',
].join('\n');
write('answer.t4', source);
const emit = (exe, tag) => evaluate(exe,
  ['doc', '-o', file(tag + '.md'), '--html', file(tag + '.html'), src]);
emit(stage2, 'actual');
emit(stage0, 'expected');
assert.equal(read('actual.md'), read('expected.md'));
assert.equal(read('actual.html'), read('expected.html'));
assert.match(read('actual.html'), /&lt;the answer&gt; &amp;/);
assert.equal(read('answer.t4'), source);
const out = file('failed.md');
for (const broken of [
  source.replace('== 42', '== 43'),
  source.replace('return 0', 'return 7'),
  source.replace('/// ```\n', ''),
  source.replace('answer() ==', 'missing() =='),
]) {
  write('answer.t4', broken);
  assert.match(fail('-o', out, src), /doctest/);
  assert.equal(existsSync(out), false);
}
write('answer.t4', source);
fail('-o', out, '--html', out, src);
assert.match(fail('--diagnostics=json', file('absent.t4')), /TETRA0001/);
evaluate(stage2, ['new', 'app', file('Sample')]);
const result = spawnSync(stage2, ['doc'], { encoding: 'utf8', cwd: file('Sample'), timeout: 5000 });
assert.equal(result.status, 0, result.stderr);
assert.match(result.stdout, /func main\(\) -> i32/);
console.log('API documentation: core signatures, Markdown, HTML and compiled examples passed.');
