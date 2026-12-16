// Exercise a complete scalar history with no Go compiler on the native CLI's PATH.
import assert from 'node:assert/strict';
import { createHash, createPrivateKey, createPublicKey, randomBytes } from 'node:crypto';
import { copyFileSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work, evaluate } from './cli.mjs';

const root = mkdtempSync(join(work, 'score-'));
const reference = mkdtempSync(join(work, 'score-reference-'));
const file = join(root, 'score.t4');
const source = readFileSync('testdata/selfhost/score.t4', 'utf8');
const manifest = `manifest "tetra.capsule.v1"
capsule Score:
    id "tetra://score"
    version "1.0.0"
    entry "score.t4"
    allow:
        ffi.deny
`;
for (const dir of [root, reference]) {
  writeFileSync(join(dir, 'score.t4'), source);
  writeFileSync(join(dir, 'Capsule.t4'), manifest);
}

const seed = randomBytes(32);
const run = (exe, dir, op, args, ok = true, input) =>
  evaluate(exe, ['eco', op, '--root', dir, ...args], ok, input);
const step = (op, ...args) => run(stage2, root, op, args);
const sign = (op, args, ok = true, bytes = seed) =>
  run(stage2, root, op, ['--dev-seed-stdin', ...args], ok, bytes);
const commit = text => sign('commit', ['-m', text]).split(' ');
const object = id => join(root, '.tetra/eco/objects', id);
const row = id => JSON.parse(readFileSync(object(id), 'utf8'));
const go = (dir, ...args) => run(stage0, dir, 'commit', ['-m', ...args]).split(' ');
const [base, pin] = commit('base "test" <a&b>\nsecond line');
const [other, expectedPin] = go(reference, 'reference');
assert.equal(pin, expectedPin);
const old = JSON.parse(readFileSync(join(reference, '.tetra/eco/objects', other)));
assert.equal(row(base).Interface, old.Interface);
assert.deepEqual(row(base).Contract, old.Contract);
assert.equal(step('log'), run(stage0, root, 'log', []));
assert.match(sign('commit', ['-m', 'short'], false, seed.subarray(0, 31)), /32-byte/);
assert.match(sign('commit', ['-m', '   '], false), /empty commit/);
writeFileSync(file, source.replace('price(answer(), 2)', 'price(answer(), 10)'));
assert.match(run(stage2, root, 'commit', ['-m', 'bad call'], false), /does not prove where/);
assert.ok(step('log').startsWith(base));

step('branch', 'left');
const leftCode = source.replace('x + y', 'y + x');
writeFileSync(file, leftCode);
const [left] = commit('commute');
step('branch', 'main');
writeFileSync(file, source.replace('15, 27', '16, 26'));
const [right] = commit('split');
assert.match(run(stage2, root, 'merge', ['left'], false), /diverged/);
writeFileSync(join(root, 'Capsule.t4'), manifest + '        io\n');
assert.match(sign('merge', ['--resolved', 'left'], false), /unsafe merge/);
assert.ok(step('log').startsWith(right));
writeFileSync(join(root, 'Capsule.t4'), manifest);
writeFileSync(file, source.replace('discount < 10', 'discount < 9'));
assert.match(sign('merge', ['--resolved', 'left'], false), /unsafe merge/);
assert.ok(step('log').startsWith(right));
writeFileSync(file, leftCode.replace('15, 27', '16, 26'));
const merged = sign('merge', ['--resolved', 'left']);
assert.deepEqual(row(merged).Parents, [right, left]);
assert.equal(step('log'), run(stage0, root, 'log', []));
assert.equal(step('diff', base, merged), 'internal');
const bundle = join(root, 'score.tdx');
copyFileSync(object(row(merged).Todex), bundle);
const key = createPrivateKey({
  format: 'der', type: 'pkcs8',
  key: Buffer.concat([Buffer.from('302e020100300506032b657004220420', 'hex'), seed])
});
const author = createPublicKey(key).export({format: 'der', type: 'spki'}).subarray(-32);
assert.deepEqual(author, Buffer.from(row(base).Author, 'base64'));
const trust = 'sha256:' + createHash('sha256').update(author).digest('hex');
assert.match(evaluate(stage2, ['run', bundle], false), /untrusted Todex signer/);
const wrong = ['--trust-signer', '0'.repeat(64)];
assert.match(evaluate(stage2, ['run', ...wrong, bundle], false), /untrusted Todex signer/);
evaluate(stage2, ['run', '--trust-signer', trust, bundle]);
evaluate(stage0, ['run', '--trust-signer', trust, bundle]);
const pack = join(root, 'score.pack');
assert.equal(step('push', '--trust-signer', trust, pack), merged);
const fresh = mkdtempSync(join(work, 'score-copy-'));
writeFileSync(join(fresh, 'Capsule.t4'), manifest);
copyFileSync(file, join(fresh, 'score.t4'));
assert.equal(run(stage0, fresh, 'pull', ['--trust-signer', trust, pack]), merged);
assert.equal(run(stage0, fresh, 'log', []), step('log'));
seed.fill(0);
console.log('Native signed scalar commits, two-parent merge, interfaces and payloads passed.');
