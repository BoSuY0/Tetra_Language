// A signed request is still untrusted. Exercise verified payloads in both
// directions, then re-sign each invalid one so it reaches semantic checks.
import assert from 'node:assert/strict';
import { createHash, generateKeyPairSync, sign } from 'node:crypto';
import { chmodSync, existsSync, mkdtempSync, readFileSync, symlinkSync } from 'node:fs';
import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'units-'));
const gateway = 'examples/econet/shop_mesh/gateway';
const program = join(dir, 'mesh.tdx');
const reference = join(dir, 'mesh-ref.tdx');
const native = args => evaluate(stage2, args);
const data = path => readFileSync(path).subarray(41, -64);
const fingerprint = path => createHash('sha256').update(
  readFileSync(path).subarray(9, 41)
).digest('hex');

native(['build', '-I', '.', '--emit=todex', gateway, '-o', program]);
evaluate(stage0, ['build', '--emit=todex', '-o', reference, gateway]);
assert.deepEqual(data(program), data(reference));
assert.equal(data(program).toString('latin1').split('p1:').length, 5);
native(['run', '--trust-signer', fingerprint(reference), reference]);
evaluate(stage0, ['run', '--trust-signer', fingerprint(program), program]);
const web = join(dir, 'gateway.wasm');
native(['materialize', '--target', 'wasm32-web', reference, '-o', web]);
const wasm = new WebAssembly.Module(readFileSync(web));
const { exports: app } = new WebAssembly.Instance(wasm);
assert.equal(app.tetra_main(), 0);

const { privateKey, publicKey } = generateKeyPairSync('ed25519');
const author = publicKey.export({type: 'spki', format: 'der'}).subarray(-32);
const key = join(dir, 'dev seed');
const seed = privateKey.export({type: 'pkcs8', format: 'der'}).subarray(-32);
const tagged = join(dir, 'tagged.tdx');
const goTagged = join(dir, 'seed-ref.tdx');
const seal = ['build', '--emit=todex', '--sign-key', key, '-o'];
writeFileSync(key, seed, { mode: 0o600 });
native([...seal, tagged, gateway]);
evaluate(stage0, [...seal, goTagged, gateway]);
assert.deepEqual(readFileSync(tagged).subarray(9, 41), author);
assert.deepEqual(readFileSync(tagged), readFileSync(goTagged));
seed.fill(0);
const unused = join(dir, 'invalid.tdx');
const invalid = () => {
  evaluate(stage2, [...seal, unused, gateway], false);
  assert.ok(!existsSync(unused));
};
chmodSync(key, 0o644);
invalid();
chmodSync(key, 0o600);
for (const size of [0, 31, 33]) {
  writeFileSync(key, Buffer.alloc(size));
  invalid();
}
const link = key + '.link';
symlinkSync(key, link);
writeFileSync(key, Buffer.alloc(32));
const linked = ['build', '--sign-key=' + link, '-o', unused, gateway, '--emit=todex'];
assert.match(evaluate(stage2, linked, false), /private/);
assert.match(evaluate(stage2, ['build', '--sign-key', key, gateway], false), /requires/);
assert.ok(!existsSync(unused));
const bad = join(dir, 'bad.tdx');
const dest = join(dir, 'bad');
function reject(change, reason) {
  const body = readFileSync(program).subarray(0, -64);
  author.copy(body, 9);
  change(body);
  writeFileSync(bad, Buffer.concat([body, sign(null, body, privateKey)]));
  const args = ['materialize', '--target', 'linux-x64', bad, '-o', dest];
  assert.match(evaluate(stage2, args, false), reason);
  assert(!existsSync(dest));
  evaluate(stage0, args, false);
  assert(!existsSync(dest));
}
const find = (b, s) => {
  const pos = b.indexOf(s, 41);
  assert(pos >= 41, s);
  return pos;
};
reject(b => b[find(b, 'p1:') + 3] ^= 1, /memory plan/);
reject(b => b[find(b, 'e3b0c44298fc1c14')] ^= 1, /provider content mismatch/);
reject(b => b[find(b, 'gateway.main') + 12] |= 16, /TSIR/);
reject(b => b[find(b, 'service:Auth')] = 88, /definition/);
reject(b => b[find(b, 'auth.accepted')] = 120, /unknown|unresolved|undefined|missing/);

const source = join(dir, 'contracts.t4');
const conditional = guard => `module contracts

func positive(value: Int where value > 0) -> Int:
    return value

func forward(value: Int, ok: Bool) -> Int:
    if ${guard}:
        return positive((value))
    return 0

func main() -> Int:
    return forward(9, false) - 9
`;
writeFileSync(source, conditional('((value > 0) && (value < 20))'));
native(['run', source]);
writeFileSync(source, conditional('((value > 0) && (value < 20)) || ok'));
assert.match(evaluate(stage2, ['check', source], false), /does not prove where/);
console.log('Bidirectional structured service graphs, proof checks and invalid plans passed.');
