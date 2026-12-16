// All identities and cache entries belong to these two private cache homes.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash, randomBytes } from 'node:crypto';
import {
  chmodSync, existsSync, mkdtempSync, readFileSync, statSync, symlinkSync, writeFileSync,
} from 'node:fs';
import { join } from 'node:path';
import { stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'tdx-cache-'));
const local = join(dir, 'local');
const foreign = join(dir, 'foreign');
const fixture = join(dir, 'series.t4');
const first = join(dir, 'loop.tdx');
const second = join(dir, 'repeat.tdx');
const other = join(dir, 'other.tdx');
const hash = bytes => createHash('sha256').update(bytes).digest('hex');
const sign = out => ['build', '--emit=todex', '-o', out, fixture];
writeFileSync(fixture, `module series

func step(i: Int) -> Int:
    if i > 0:
        return 1
    return 0

func main() -> Int
uses io:
    var sum = 0
    var i = 0
    while i < 64:
        sum += step(i)
        i += 1
    print("one run")
    return sum - 56
`);

function invoke(args, status = 0, home = local, exe = stage2) {
  const env = { XDG_CACHE_HOME: home, TMPDIR: dir, PATH: '', GOMAXPROCS: '2' };
  const r = spawnSync(exe, args, { env, encoding: 'utf8', timeout: 12000 });
  assert.ifError(r.error);
  assert.equal(r.signal, null, r.stderr);
  assert.equal(r.status, status, args.join(' ') + '\n' + r.stderr);
  if (status === 7) assert.equal(r.stdout, 'one run');
  return r.stderr;
}

invoke(sign(first));
invoke(sign(second));
const seed = join(local, 'tetra/todex-signing.seed');
assert.equal(statSync(seed).mode & 0o777, 0o600);
assert.equal(statSync(seed).size, 32);
const raw = readFileSync(first);
assert.deepEqual(raw, readFileSync(second));
invoke(sign(other), 0, foreign);
const pin = hash(readFileSync(other).subarray(9, 41));
assert.notEqual(pin, hash(raw.subarray(9, 41)));
assert.match(invoke(['run', other], 1), /permission card[\s\S]+untrusted Todex signer/);
const trusted = ['run', other, '--trust-signer=sha256:' + pin];
assert.match(invoke([...trusted, '--sandbox=off'], 1), /foreign signer requires/);
for (const cli of [stage0, stage2]) {
  assert.match(invoke([...trusted, '--adaptive-opt'], 2, local, cli), /unsandboxed/);
}
assert.match(invoke(trusted, 7), /allow: io \(write to stdout\)/);
assert.match(invoke(['run', '--trust-signer', pin, first], 1), /does not match/);

const run = (...flags) => invoke(['run', first, ...flags], 7);
assert.match(run(), /cache miss/);
assert.match(run(), /cache hit/);
assert.match(run('--sandbox=on'), /cache miss/);
assert.match(run('--sandbox=off'), /cache hit/);
const folder = join(local, 'tetra/materialized', hash(raw));
const record = join(folder, 'tetra-linux-x64-0.native');
assert.equal(statSync(record).mode & 0o777, 0o600);
const image = readFileSync(record);
writeFileSync(record, Buffer.alloc(64));
assert.match(run(), /cache miss/);
assert.deepEqual(readFileSync(record), image);
const damaged = Buffer.from(image);
damaged[damaged.length - 34] ^= 1;
writeFileSync(record, damaged);
assert.match(run(), /cache miss/);
assert.deepEqual(readFileSync(record), image);
const trained = run('--adaptive-opt');
assert.match(trained, /adaptive launch \(-O1\)/);
assert.match(trained, /published -O3 PGO/);
assert.match(run(), /cache hit \(-O3 PGO\)/);
assert.match(run('--adaptive-opt'), /cache hit \(-O3 PGO\)/);
assert.match(run('-O1'), /cache miss/);
assert.match(run('-O1'), /cache hit\n/);
assert.match(run('--sandbox=on'), /cache hit\n/);
for (const cli of [stage0, stage2]) {
  assert.match(invoke(['run', '--adaptive-opt', '-O3', first], 2, local, cli), /-O1/);
}

const profile = join(dir, 'branch.pgo');
const generate = join(dir, 'gen');
const optimize = join(dir, 'pgo');
const build = ['materialize', '-O3', first];
invoke([...build, '--pgo-gen', profile, '-o', generate]);
invoke([], 7, local, generate);
assert.equal(readFileSync(profile).subarray(0, 8).toString(), 'TETRAPG1');
invoke([...build, '--pgo-use', profile, '-o', optimize]);
invoke([], 7, local, optimize);
assert.ok(!readFileSync(optimize).includes(Buffer.from(profile)));

// The two compilers use the same private development identity.
const fromGo = join(dir, 'go.tdx');
invoke(sign(fromGo), 0, local, stage0);
assert.deepEqual(readFileSync(fromGo).subarray(9, 41), raw.subarray(9, 41));
invoke(['run', fromGo], 7);
const denied = join(dir, 'denied');
const guard = join(dir, 'kept');
writeFileSync(guard, randomBytes(41));
const untouched = readFileSync(guard);
symlinkSync(guard, join(folder, 'tetra-linux-x64-2.native'));
assert.match(invoke(['run', first, '-O2'], 1), /invalid cache file/);
assert.deepEqual(readFileSync(guard), untouched);
chmodSync(seed, 0o644);
assert.match(invoke(['run', first], 1), /untrusted Todex signer/);
assert.match(invoke(sign(denied), 1), /could not sign/);
assert.ok(!existsSync(denied));
console.log('Todex: identity, trust, sandbox, integrity, adaptive PGO and profile reuse passed.');
