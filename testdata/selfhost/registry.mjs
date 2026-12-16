// Registry evidence uses ephemeral local keys and isolated package sources.
import assert from 'node:assert/strict';
import { createHash, generateKeyPairSync, sign } from 'node:crypto';
import { mkdirSync, mkdtempSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { join } from 'node:path';
import { stage0, stage2, work, evaluate } from './cli.mjs';

const root = mkdtempSync(join(work, 'registry-'));
const path = name => join(root, name);
const read = name => readFileSync(name, 'utf8');
const hash = data => createHash('sha256').update(data).digest('hex');
const key = generateKeyPairSync('ed25519');
const identity = pair => pair.publicKey.export({ type: 'spki', format: 'der' })
  .subarray(-32).toString('base64');

function release(id, version, bytes, pair = key) {
  const sha256 = hash(bytes);
  const msg = Buffer.from(['TetraHub release v1', id, version, sha256].join('\x00'));
  const signature = sign(null, msg, pair.privateKey).toString('base64');
  return { id, version, sha256, public_key: identity(pair), signature };
}

const version = '0.2.1';
const id = 'tetra://libs/shared';
const sample = release(id, version, Buffer.from('test'));
const pin = { id, version, origin: 'https://hub.invalid', sha256: sample.sha256, release: sample };
const lock = { schema: 'tetra.eco.resolution.v1', graph_sha256: 'sha256:' + hash('graph'),
  packages: [pin] };
const file = path('input.lock');
const snapshot = ['eco', 'trust', 'snapshot', '--lock', file, '-o'];
writeFileSync(file, JSON.stringify(lock));
evaluate(stage0, [...snapshot, path('expected')]);
evaluate(stage2, [...snapshot, path('actual')]);
assert.equal(read(path('expected')), read(path('actual')));
for (const change of [
  { ...pin, sha256: hash('different') },
  { ...pin, origin: 'http://hub.invalid' },
  { ...pin, unexpected: true },
  { ...pin, release: { ...sample, public_key: identity(generateKeyPairSync('ed25519')) } },
]) {
  writeFileSync(file, JSON.stringify({ ...lock, packages: [change] }));
  evaluate(stage2, [...snapshot, path('actual')], false);
  assert.equal(read(path('expected')), read(path('actual')));
}
const index = new Map();
const downloads = new Map();
const requests = [];
const url = name => '/v1/packages/' + Buffer.from(name).toString('hex') + '/';
function publish(name, ver, expr, dependencies = '') {
  const identity = 'tetra://libs/' + name;
  const dir = path(name + '-' + ver);
  const archive = dir + '.tdx';
  mkdirSync(join(dir, 'src'), { recursive: true });
  writeFileSync(join(dir, 'Capsule.t4'), [
    'manifest "tetra.capsule.v1"', 'capsule ' + name + ':', '    id "' + identity + '"',
    '    version "' + ver + '"', '    source "src"', '    target "linux-x64"', dependencies,
  ].join('\n'));
  const source = 'module ' + name + '\n' + expr + '\n';
  writeFileSync(join(dir, 'src', name + '.t4'), source);
  evaluate(stage2, ['eco', 'pack', '--project', '-o', archive, join(dir, 'Capsule.t4')]);
  const raw = readFileSync(archive);
  const entry = release(identity, ver, raw);
  const endpoint = url(identity);
  const key = endpoint + 'index';
  index.set(key, [...(index.get(key) ?? []), entry]);
  downloads.set(endpoint + ver, raw);
  return entry;
}

const uploads = [];
const token = 'ephemeral-loopback-fixture';
const server = createServer(async (req, res) => {
  requests.push(req.url);
  if (req.method === 'POST' || req.method === 'PUT') {
    if (req.headers.authorization !== 'Bearer ' + token) return res.writeHead(401).end();
    if (req.method === 'POST' && req.url === '/v1/login') return res.writeHead(204).end();
    const parts = [];
    for await (const bytes of req) parts.push(bytes);
    uploads.push([req.url, req.headers['tetra-release'], Buffer.concat(parts)]);
    return res.writeHead(201).end();
  }
  if (req.method === 'GET' && index.has(req.url)) res.end(JSON.stringify(index.get(req.url)));
  else if (req.method === 'GET' && downloads.has(req.url)) res.end(downloads.get(req.url));
  else res.writeHead(404).end();
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const origin = 'http://127.0.0.1:' + server.address().port;
const invoke = promisify(execFile);
const env = { PATH: path('empty'), TMPDIR: work, TETRA_REGISTRY: origin };
const online = (...args) => invoke(stage2, args, { env, timeout: 9000 });
const app = path('App');
const project = '--project=' + app;
const input = join(app, 'Capsule.t4');
const locked = join(app, 'Tetra.lock');
const pins = () => JSON.parse(read(locked)).packages;
try {
  evaluate(stage2, ['new', 'app', '--lock', app]);
  await online('update', project);
  const before = read(input);
  await assert.rejects(online('add', project, 'libs/missing'));
  assert.equal(read(input), before);
  const value = n => 'pub func value() -> Int:\n    return ' + n;
  const first = publish('common', '1.0.0', value(42));
  const session = path('session');
  mkdirSync(session);
  const login = ['eco', 'login'];
  const settings = { cwd: session, timeout: 8000 };
  await assert.rejects(invoke(stage2, login, { ...settings, env }));
  await invoke(stage2, login, { ...settings, env: { ...env, TETRA_REGISTRY_TOKEN: token } });
  assert.equal(statSync(join(session, '.tetra_cache/eco/session.json')).mode & 0o077, 0);
  const der = key.privateKey.export({ type: 'pkcs8', format: 'der' });
  const pem = key.privateKey.export({ type: 'pkcs8', format: 'pem' });
  const archive = path('common-1.0.0.tdx');
  const store = path('store');
  const source = 'packages/tetra_libs_common/1.0.0/linux-x64/';
  const hub = ['eco', 'tetrahub'];
  evaluate(stage2, [...hub, 'publish', '--store', store, '--channel=stable', archive]);
  const files = '/api/downloads/' + source;
  for (const name of ['metadata.json', 'package.todex']) {
    downloads.set(files + name, readFileSync(join(store, source, name)));
  }
  const dest = path('copy');
  const fetch = url => online(...hub, 'fetch', '--url', url, '--id', first.id,
    '--version', '1.0.0', '--target', 'linux-x64', '--to', dest, '-o', path('report.json'));
  const base = origin + '/api/downloads/';
  await assert.rejects(fetch(base + '..'), /invalid distribution store/);
  downloads.set(files + 'package.todex', 'tampered');
  await assert.rejects(fetch(base));
  downloads.set(files + 'package.todex', readFileSync(archive));
  await fetch(base);
  assert.deepEqual(readFileSync(join(dest, source, 'package.todex')), readFileSync(archive));
  assert.equal(JSON.parse(read(path('report.json'))).source_store, base.slice(0, -1));
  for (const privateBytes of [pem, der.subarray(-32).toString('base64')]) {
    writeFileSync(path('test-key'), privateBytes, { mode: 0o600 });
    const args = ['eco', 'publish', '--key', path('test-key'), archive];
    await invoke(stage2, args, { ...settings, env });
    const releaseHeader = [first.sha256, first.public_key, first.signature].join(' ');
    assert.deepEqual(uploads.pop(), [
      url(first.id) + '1.0.0', releaseHeader, readFileSync(archive)]);
  }
  publish('common', '2.0.0', value(43));
  publish('shared', '1.0.0', value(1), '    dependency "tetra://libs/common" "^1.0.0"');
  await online('add', project, 'libs/common');
  assert.equal(pins()[0].version, '2.0.0');
  await online('add', project, 'libs/shared@^1.0.0');
  assert.deepEqual(pins().map(p => p.version), ['1.0.0', '1.0.0']);
  assert.deepEqual(pins()[0].release, first);
  writeFileSync(join(app, 'src/main.t4'), [
    'module main', 'import common as a', 'import shared as b',
    'func main() -> Int:', '    return a.value() + b.value() - 43', '',
  ].join('\n'));
  const n = requests.length;
  await online('run', app);
  assert.equal(requests.length, n);
  evaluate(stage2, ['run', app]);
  evaluate(stage0, ['run', app]);
  const snapshot = read(locked);
  const ref = url('tetra://libs/common') + 'index';
  const listed = index.get(ref);
  const other = generateKeyPairSync('ed25519');
  index.set(ref, [release(first.id, '1.0.0', Buffer.from('new'), other)]);
  await assert.rejects(online('update', project), /publisher or immutable/);
  assert.equal(read(locked), snapshot);
  index.set(ref, listed);
  const cached = join(app, '.tetra_cache/eco/packages', first.sha256, 'source/src/common.t4');
  const original = read(cached);
  writeFileSync(cached, original + '// edited\n');
  evaluate(stage2, ['check', app], false);
  writeFileSync(cached, original);
  await online('remove', project, 'libs/shared');
  assert.equal(pins().length, 1);
  await online('remove', project, 'libs/common');
  assert.equal(JSON.parse(read(locked)).schema, 'tetra.eco.lock.v1');
} finally {
  server.close();
}
console.log('TetraHub signed resolution, backtracking, cache validation and updates passed.');
