// TetraHub runs only on an ephemeral loopback address. Exercise its HTTP
// and TLS protocols with independent clients and test-only signing keys.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { createHash, generateKeyPairSync, sign } from 'node:crypto';
import { once } from 'node:events';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import * as http from 'node:http';
import * as https from 'node:https';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'hub-'));
const path = name => join(root, name);
const lib = path('Example');
const app = path('Project');
const archive = path('example.tdx');
evaluate(stage2, ['new', 'lib', lib]);
evaluate(stage2, ['new', 'app', app]);
evaluate(stage2, ['eco', 'pack', '--project', '-o', archive, join(lib, 'Capsule.t4')]);
const body = readFileSync(archive);
const sha256 = createHash('sha256').update(body).digest('hex');
const id = 'tetra://libs/example';
const version = '0.1.0';
const key = generateKeyPairSync('ed25519');
const public_key = key.publicKey.export({ type: 'spki', format: 'der' })
  .subarray(-32).toString('base64');
const msg = Buffer.from(['TetraHub release v1', id, version, sha256].join('\x00'));
const signature = sign(null, msg, key.privateKey).toString('base64');
const prefix = '/v1/packages/' + Buffer.from(id).toString('hex') + '/';
const token = 'local-registry-exchange-fixture';
const auth = { Authorization: 'Bearer ' + token };
const headers = { ...auth, 'Tetra-Release': [sha256, public_key, signature].join(' ') };
const publishers = path('publishers.json');
writeFileSync(publishers, JSON.stringify({ [id]: public_key }));
const cert = path('certificate.pem');
const pem = path('key.pem');
execFileSync('openssl', ['req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256',
  '-nodes', '-days', '1', '-keyout', pem, '-out', cert, '-subj', '/CN=localhost',
  '-addext', 'subjectAltName=IP:127.0.0.1'], { stdio: 'pipe', timeout: 8000 });

for (const secure of [false, true]) {
  const dir = path(secure ? 'tls' : 'http');
  const args = ['eco', 'tetrahub', 'serve', '--listen=127.0.0.1:0',
    '--store', dir, '--publishers', publishers];
  if (secure) args.push('--tls-cert', cert, '--tls-key', pem);
  const env = { PATH: path('empty'), TETRA_HUB_TOKEN: token };
  const server = spawn(stage2, args, { cwd: root, env, stdio: ['ignore', 'pipe', 'pipe'] });
  let error = '';
  server.stderr.on('data', bytes => { error += bytes; });
  const closed = once(server, 'close');
  const timer = setTimeout(() => server.kill('SIGKILL'), 12500);
  try {
    const ready = await Promise.race([
      once(server.stdout, 'data').then(([chunk]) => chunk.toString().trim()),
      closed.then(() => { throw new Error('server did not start: ' + error); }),
    ]);
    assert.match(ready, /^TetraHub listening on 127\.0\.0\.1:\d+$/);
    const port = Number(ready.split(':').pop());
    async function request(method, url, h, data) {
      const client = secure ? https : http;
      return await new Promise((resolve, reject) => {
        const req = client.request({ method, host: '127.0.0.1', port, path: url, agent: false,
          ca: readFileSync(cert), headers: h }, res => {
          const chunks = [];
          res.on('data', chunk => chunks.push(chunk));
          res.on('end', () => resolve([res.statusCode, Buffer.concat(chunks)]));
        });
        req.on('error', reject);
        req.end(data);
      });
    }
    assert.equal((await request('POST', '/v1/login'))[0], 401);
    assert.equal((await request('POST', '/v1/login', auth))[0], 204);
    assert.equal((await request('GET', prefix + 'index'))[0], 404);
    const upload = (...args) => request('PUT', prefix + version, ...args);
    assert.equal((await upload(headers, Buffer.from('mismatch')))[0], 400);
    assert.equal((await upload(headers, body))[0], 201);
    assert.equal((await upload(headers, body))[0], 409);
    const list = await request('GET', prefix + 'index');
    assert.equal(list[0], 200);
    assert.deepEqual(JSON.parse(list[1]), [{ id, version, sha256, public_key, signature }]);
    const files = await Promise.all(Array.from({ length: 6 },
      () => request('GET', prefix + version)));
    for (const result of files) assert.deepEqual(result, [200, body]);
    if (!secure) {
      const registry = 'http://127.0.0.1:' + port;
      execFileSync(stage2, ['add', '--project', app, id], {
        cwd: root, env: { ...env, TETRA_REGISTRY: registry }, timeout: 5000 });
      writeFileSync(join(app, 'src/main.t4'), [
        'module main', 'import api as library', 'func main() -> Int:',
        '    return library.identity(7) - 7', '',
      ].join('\n'));
      evaluate(stage2, ['run', app]);
      evaluate(stage0, ['run', app]);
    }
  } catch (err) {
    console.error(error);
    throw err;
  } finally {
    clearTimeout(timer);
    server.kill('SIGTERM');
    await closed;
  }
}
console.log('TetraHub loopback serving, TLS, signature policy and package round trip passed.');
