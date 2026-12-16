// Exercise the package graph with both compiler generations. A seed must
// reconstruct the lock without opening locations named by its contents.
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { gunzipSync, gzipSync } from 'node:zlib';
import { stage0, stage2, work, evaluate } from './cli.mjs';

const root = mkdtempSync(join(work, 'eco-'));
const path = name => join(root, name);
const run = (...args) => evaluate(stage2, ['eco', ...args]);
const bad = (...args) => evaluate(stage2, ['eco', ...args], false);
const seed = (...args) => evaluate(stage0, ['eco', ...args]);
const read = file => readFileSync(file, 'utf8');
const data = file => JSON.parse(read(file));
const same = (file, ref) => assert.equal(read(file), read(ref));
const app = path('Client');
const lib = path('Common');
const a = join(app, 'Capsule.t4');
const b = join(lib, 'Capsule.t4');
const lock = path('output.lock');
evaluate(stage2, ['new', 'app', app]);
evaluate(stage2, ['new', 'lib', lib]);
evaluate(stage2, ['project', 'deps', 'add', '--path=../Common', app]);
const artifacts = ['--lock', lock, '--target=linux-x64', a];
bad('artifacts', 'build', '--check', ...artifacts);
assert.equal(existsSync(lock), false);
run('artifacts', 'build', '--jobs', '2', ...artifacts);
run('artifacts', 'check', ...artifacts);
seed('artifacts', 'check', ...artifacts);
bad('verify', '--target=linux-arm64', a);
bad('verify', a, a);
assert.equal(run('verify', a), seed('verify', a));
for (const [invoke, prefix] of [[seed, 'go'], [run, 'native']]) {
  invoke('verify', '--lock-format=both', '--lock', path(prefix), a);
  invoke('seed', 'export', '--out', path(prefix + '-seed'), '--format=both', b, a);
  invoke('needmap', '--lock', lock, '-o', path(prefix + '-map'));
  invoke('needmap', '-o', path(prefix + '-derived'), b, a);
}
for (const suffix of ['.json', '.toon', '-seed.json', '-seed.toon', '-map', '-derived']) {
  same(path('native' + suffix), path('go' + suffix));
}
same(path('native.json'), lock);
const graph = data(path('native-map'));
assert.equal(graph.edges.length, 1);
assert.deepEqual(graph.capsules[0].transitive_need_ids, [graph.capsules[1].id]);
seed('seed', 'import', '--lock', path('recovered'), path('native-seed.json'));
run('seed', 'import', '--lock', path('imported'), '--seed', path('go-seed.toon'),
  '--capsules-dir', path('manifests'));
same(path('recovered'), path('imported'));
run('verify', path('manifests/Client.t4'), path('manifests/Common.t4'));
const input = path('invalid');
const rejected = path('rejected');
const tampered = data(path('native-seed.json'));
tampered.lock.capsules[1].version = '0.1.1';
writeFileSync(input, JSON.stringify(tampered));
bad('seed', 'import', '--lock', rejected, input);
writeFileSync(input, read(path('go-seed.toon')).replace('capsules[2]', 'capsules[3]'));
bad('seed', 'import', '--lock', rejected, input);
assert.equal(existsSync(rejected), false);

const store = ['--store', path('vault')];
const add = ['vault', 'add', ...store];
run(...add, '--kind=interface', join(app, 'interfaces/api.t4i'));
seed(...add, a);
run(...add, a);
run(...add, '--kind=test', a);
assert.equal(run('vault', 'list', ...store), seed('vault', 'list', ...store));
assert.equal(run('vault', 'verify', ...store), 'Vault OK: 3 records');
const trust = ['trust', 'snapshot', '--lock', lock, ...store, '-o'];
seed(...trust, path('expected'));
run(...trust, path('actual'));
same(path('expected'), path('actual'));

// Different compressors need not choose the same blocks. The uncompressed
// PAX stream is canonical, including headers, padding and package metadata.
const pack = ['pack', '--project', '-o'];
const pkg = path('client.tdx');
const fromSeed = path('reference.tdx');
run(...pack, pkg, a);
const publish = ['--trust', path('actual'), '--channel=stable', pkg];
seed('publish', '--registry', path('original'), ...publish);
run('publish', '--registry', path('local'), ...publish);
bad('publish', '--registry', path('local'), ...publish);
const relative = 'packages/tetra_apps_client/0.1.0/linux-x64/';
const item = name => join(path(name), relative);
const metadata = name => join(item(name), 'metadata.json');
same(metadata('local'), metadata('original'));
const key = ['--id=tetra://apps/client', '--version=0.1.0', '--target=linux-x64'];
for (const [op, storeName] of [[run, 'original'], [seed, 'local']]) {
  const out = path(storeName + '.tdx');
  op('download', '--registry', path(storeName), ...key, '-o', out);
  assert.deepEqual(readFileSync(pkg), readFileSync(out));
}
const mirror = ['tetrahub', 'mirror', '--from', path('original'), ...key];
run(...mirror, '--to', path('copy'), '-o', path('mirror.json'));
same(metadata('copy'), metadata('original'));
assert.equal(data(path('mirror.json')).target, 'linux-x64');
writeFileSync(join(item('copy'), 'trust.snapshot.json'), read(path('actual')) + ' ');
bad('tetrahub', 'download', '--store', path('copy'), ...key, '-o', rejected);
assert.equal(existsSync(rejected), false);
run(...pack, path('again.tdx'), a);
seed(...pack, fromSeed, a);
const raw = gunzipSync(readFileSync(pkg));
assert.deepEqual(raw, gunzipSync(readFileSync(fromSeed)));
assert.deepEqual(readFileSync(pkg), readFileSync(path('again.tdx')));
run('unpack', fromSeed, '-C', path('unpacked'));
seed('unpack', pkg, '-C', path('consumer'));
same(path('unpacked/tetra.package.json'), path('consumer/tetra.package.json'));
same(path('unpacked/Capsule.t4'), a);
same(path('consumer/Capsule.t4'), a);
bad('unpack', pkg, '-C', path('consumer'));
const materialize = ['materialize', pkg, '-C', path('target')];
bad(...materialize, '--target', 'linux-arm64');
assert.equal(existsSync(path('target')), false);
run(...materialize, '--target', 'linux-x64', '--trust', path('actual'));
assert.equal(data(path('target/tetra.materialization.json')).lock_sha256,
  data(path('actual')).lock_sha256);
const corrupt = readFileSync(pkg);
corrupt[corrupt.length - 8] ^= 1;
writeFileSync(input, corrupt);
bad('unpack', input, '-C', rejected);
const pos = raw.indexOf(readFileSync(a));
assert.ok(pos > 0);
raw[pos] ^= 1;
writeFileSync(input, gzipSync(raw));
bad('unpack', input, '-C', rejected);
assert.equal(existsSync(rejected), false);

const independent = path('Independent');
evaluate(stage2, ['new', 'app', independent]);
const long = 'page-\u03bb'.repeat(22);
const bytes = Buffer.from(Array.from({ length: 81920 }, (_, i) => (i * 17) & 255));
writeFileSync(join(independent, long), bytes);
run(...pack, path('long.tdx'), join(independent, 'Capsule.t4'));
seed('unpack', path('long.tdx'), '-C', path('long-ref'));
run('unpack', path('long.tdx'), '-C', path('long'));
assert.deepEqual(readFileSync(join(path('long'), long)), bytes);
assert.deepEqual(readFileSync(join(path('long-ref'), long)), bytes);
assert.equal(evaluate(stage2, ['run', path('long')]), evaluate(stage0, ['run', independent]));
const index = data(path('vault/records.json'));
const object = index.records.find(r => r.source === a);
writeFileSync(path('vault/objects/sha256/' + object.hash.slice(7)), 'corrupt');
bad('vault', 'verify', ...store);
bad(...add, a);
console.log('Eco graphs, locks, seeds, vault, packages and materialization passed.');
