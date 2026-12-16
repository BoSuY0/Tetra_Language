import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { generateKeyPairSync, sign } from 'node:crypto';
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work, evaluate } from './cli.mjs';

const native = (file, name, web = false, ok = true) => {
  const out = join(work, 'memory-' + name + (web ? '.wasm' : '.elf'));
  const target = web ? 'wasm32-web' : 'linux-x64';
  const log = evaluate(stage2, ['materialize', file, '--target', target, '-o', out], ok);
  assert.equal(existsSync(out), ok);
  return ok ? out : log;
};

// Stage0 and stage2 construct different SSA graphs for the same source.
const reference = join(work, 'span-reference.tdx');
evaluate(stage0, ['build', '--emit', 'todex', '-o', reference, 'testdata/selfhost/spans.t4']);
assert.equal(evaluate(native(reference, 'ref'), []), 'bounded buffers');
evaluate(process.execPath, [
  'testdata/selfhost/web.mjs', native(reference, 'ref', true), 'bounded buffers'
]);

// Sign each graph independently to exercise semantic validation after authentication.
const { publicKey, privateKey } = generateKeyPairSync('ed25519');
const prefix = Buffer.concat([
  Buffer.from('TETRATDX\x01'), publicKey.export({ format: 'der', type: 'spki' }).subarray(-32)
]);
const main = [4, ...Buffer.from('main')];
const size = [0x80, 0x80, 0x80, 8]; // unsigned LEB128 for 16 MiB
const fact = [0, 0, 1, ...size];
const alloc = [19, 4, 1, 1];
const drop = [22, 1, 2];
const write = [21, 4, 2, 1, 3, 4];
const read = [20, 3, 2, 1, 3];
const view = [23, 4, 2, 1, 3, 4];
const head = [[1, 32, 0], alloc, [1, 6, 0], [1, 18, 0]];
function fixture(name, code, result, { facts = [fact], uses = 6 } = {}) {
  const file = join(work, 'graph-' + name + '.tdx');
  const body = Buffer.concat([prefix, Buffer.from([
    ...main, 0, 1, ...main, 0, 1, uses, 0, 1, 0, code.length, ...code.flat(),
    1, result, facts.length, ...facts.flat(), 0, 0, 0, 0, 0, 0, 0
  ])]);
  writeFileSync(file, Buffer.concat([body, sign(null, body, privateKey)]));
  return file;
}

function reject(name, message, code, result, options) {
  const path = fixture(name, code, result, options);
  assert.match(native(path, name, false, false), message);
}
const valid = [...head, write, read, drop];
reject('count', /inconsistent field/, valid, 6, { facts: [] });
reject('limit', /inconsistent field/, valid, 6, { facts: [[0, 0, 1, 5]] });
reject('permission', /missing buffer effects/, valid, 6, { uses: 2 });
reject('leak', /unreleased/, [...head, read], 5);
reject('order', /newest/, [...head, alloc, drop], 1);
reject('stale', /unavailable/, [...head, view, drop, [20, 3, 5, 4, 3]], 7);
reject('readonly', /read view/, [...head, view, [21, 4, 5, 4, 3, 1], drop], 1);
reject('type', /buffer used as scalar/, [...head, [2, 2, 2, 3], drop], 5);
reject('twice', /unavailable/, [...head, drop, drop], 1);
for (const [name, code, result, status, facts] of [
  ['byte', valid, 6, 9],
  ['short', [head[0], [19, 5, 1, 1], ...valid.slice(2)], 6, 9],
  ['literal', [[24, 2, 9, 7, 0], [1, 4, 0], [1, 2, 0], [20, 3, 1, 2, 3]], 4, 7,
    [[0, 0, 0, 2]]],
  ['negative', [[1, 1, 0], alloc, drop], 1, 70],
  ['large', [[1, 0x82, 0x80, 0x80, 16, 0], alloc, drop], 1, 70],
  ['narrowed', [...head, [20, 3, 2, 3, 3], drop], 5, 70],
  ['widened', [...head, [1, 34, 0], [20, 3, 2, 5, 3], drop], 6, 70],
  ['overrun', [...head, [23, 4, 2, 1, 4, 4], drop], 1, 70]
]) {
  const path = fixture(name, code, result, { facts });
  const child = spawnSync(native(path, name), [], { timeout: 2000 });
  assert.ifError(child.error);
  assert.equal(child.status, status, name);
  const bytes = readFileSync(native(path, name, true));
  const app = new WebAssembly.Instance(new WebAssembly.Module(bytes)).exports;
  if (status === 70) assert.throws(() => app.tetra_main(), WebAssembly.RuntimeError);
  else assert.equal(app.tetra_main(), status, name);
}
console.log('TSIR buffer facts, ownership, view lifetime, bounds and reuse passed.');
