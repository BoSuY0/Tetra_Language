import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

function inspect(exe, paths) {
  const args = ['inspect', 'symbols', ...paths, '--format=json'];
  const r = spawnSync(exe, args, {
    timeout: 20000, maxBuffer: 16 << 20,
    env: { PATH: exe === stage2 ? '' : process.env.PATH, GOMAXPROCS: '4' },
  });
  assert.ifError(r.error);
  assert.equal(r.status, 0, r.stderr.toString());
  return r.stdout;
}

const all = inspect(stage2, ['lib/core']);
assert.ok(all.equals(inspect(stage0, ['lib/core'])), 'lib/core graph differs from the seed');
const { nodes, edges, diagnostics } = JSON.parse(all);
assert.deepEqual(diagnostics, []);
assert.ok(nodes.length > 2000 && edges.length > 6000);

const root = mkdtempSync(join(work, 'inspect-'));
const add = (file, source) => writeFileSync(join(root, file), source);
add('one.t4', 'module one\nfunc same() -> Int:\n    return 1\n');
add('two.t4', 'module two\nfunc same() -> Int:\n    return 2\n');
add('loose.t4', 'func caller() -> Int:\n    return same()\n');
add('hidden.t4', 'module hidden\nfunc unique() -> Int:\n    return 3\n');
add('broken.t4', 'func broken( -> Int\n');
add('caller.t4', [
  'module app',
  'import one',
  '',
  'var n: Int = 0',
  '',
  'func caller() -> Int',
  'uses actors, io:',
  '    n = one.same()',
  '    let peer = core.spawn("caller")',
  '    let sent = core.send(peer, 1)',
  '    return unique() + n',
  '',
].join('\n'));
mkdirSync(join(root, 'vendor'));
add('vendor/ignored.t4', 'func duplicate() -> Int:\n    return 1\n');
const paths = ['--root', root, '.'];
const raw = inspect(stage2, paths);
assert.ok(raw.equals(inspect(stage0, paths)), 'fixture graph differs from the seed');
assert.ok(raw.equals(inspect(stage2, ['--root=' + root, '.', 'caller.t4'])));
const graph = JSON.parse(raw);
assert.equal(graph.diagnostics[0].source_file, 'broken.t4');
assert.equal(graph.diagnostics.length, 1);
assert.equal(graph.nodes.some(n => n.name === 'duplicate'), false);
assert.equal(graph.edges.some(e => e.relation === 'calls' && e.target.endsWith('unique')), false);
assert.equal(graph.edges.some(e => e.relation === 'calls' && e.source.startsWith('loose')), false);
for (const relation of ['calls', 'imports', 'reads', 'writes', 'sends', 'spawns', 'uses_effect']) {
  assert.ok(graph.edges.some(e => e.relation === relation), relation);
}
const forbidden = ['inspect', 'symbols', '--root', root, '../escape.t4'];
assert.match(evaluate(stage2, forbidden, false), /outside root/);
assert.match(evaluate(stage2, ['inspect', 'symbols', '--format=text'], false), /format/);
console.log('Symbol graph: exact core library, declarations, edges and ambiguous calls passed.');
