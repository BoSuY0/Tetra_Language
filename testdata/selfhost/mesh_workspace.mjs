// Use the same public invocation for both compilers. No explicit gateway or library path.
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { createInterface } from 'node:readline';
import { setTimeout as delay } from 'node:timers/promises';
import { stage0, stage2, nativeSeed, work } from './cli.mjs';

const shop = 'examples/econet/shop_mesh';
const services = ['auth', 'billing', 'gateway', 'inventory'];
const requests = [[42, 4, 28], [5, 4, -1], [42, 20, -2]];

function fixture(topology) {
  const tmp = mkdtempSync(join(work, 'mesh workspace '));
  const cwd = join(tmp, 'shop');
  const rows = ['workspace "tetra.workspace.v1"'];
  mkdirSync(cwd);
  for (const name of services) {
    const path = topology === 'local' ? name : 'services/' + name + '-backend';
    rows.push('member "' + path + '"');
    mkdirSync(join(cwd, path), { recursive: true });
    for (const f of ['Capsule.t4', name + '.t4']) {
      copyFileSync(join(shop, name, f), join(cwd, path, f));
    }
  }
  writeFileSync(join(cwd, 'Tetra.workspace'), rows.join('\n') + '\n');
  return { tmp, cwd, rows };
}

function environment(exe, tmp) {
  return {
    TMPDIR: tmp, XDG_CACHE_HOME: tmp, GOMAXPROCS: '2',
    PATH: exe === stage0 && !nativeSeed ? process.env.PATH : '',
  };
}

async function verify(exe, topology) {
  const { tmp, cwd } = fixture(topology);
  const env = environment(exe, tmp);
  const clientRoot = topology === 'local' ? 'auth' : 'services/auth-backend';
  const args = topology === 'local' ? ['net', 'up'] :
    ['net', 'up', '--workspace=' + cwd, '--topology=cluster'];
  const p = spawn(exe, args, {
    env, cwd: topology === 'local' ? cwd : tmp, stdio: ['ignore', 'pipe', 'pipe'],
  });
  const closed = once(p, 'exit');
  const lines = createInterface({ input: p.stdout });
  let errors = '';
  p.stderr.on('data', b => { errors += b; });
  const abort = new AbortController();
  const limit = delay(30000, 'timeout', { signal: abort.signal });
  function client(op, ...args) {
    const cli = spawnSync(exe, ['net', op, ...args.map(String)], {
      cwd: join(cwd, clientRoot), env, encoding: 'utf8', timeout: 26000,
    });
    assert.ifError(cli.error);
    assert.equal(cli.status, 0, [exe, op, cli.stderr, errors].join(' '));
    return JSON.parse(cli.stdout);
  }
  try {
    const ready = await Promise.race([once(lines, 'line'), closed, limit]);
    assert.deepEqual(ready, ['ready ' + topology + ' gateway'], exe + ': ' + errors);
    const status = client('status');
    assert.deepEqual(status.map(n => n.Name), topology === 'local' ? ['gateway'] : services);
    for (const node of status) {
      assert.ok(node.Healthy && node.PID > 0 && node.Restarts === 0);
      assert.ok(Number.isInteger(node.LatencyUS) && node.LatencyUS >= 0);
      assert.ok(node.PeakKiB >= node.RSSKiB && node.RSSKiB > 0);
    }
    const results = requests.map(([a, b, expected]) => {
      const value = client('call', 'checkout', a, b);
      assert.equal(value, expected);
      return value;
    });
    const trace = client('trace');
    assert.ok(Array.isArray(trace));
    const calls = trace.filter(s => s.includes('gateway.checkout') && s.includes('success=true'));
    assert.equal(calls.length, requests.length);
    for (const call of calls) {
      assert.match(call, /latency_us=\d+/);
      assert.ok(Number.isFinite(Date.parse(call.split(' ')[0])));
    }
    assert.equal(client('deploy'), 'deployed');
    assert.equal(client('call', '--workspace', cwd, 'checkout', 42, 4), 28);
    console.log(exe, topology, status.map(n => n.Name), results, calls.length, 'successful calls');
    return results;
  } finally {
    abort.abort();
    lines.close();
    p.kill('SIGTERM');
    await closed;
  }
}

for (const topology of ['local', 'cluster']) {
  const expected = await verify(stage0, topology);
  assert.deepEqual(await verify(stage2, topology), expected);
}

// Fail before publishing a listener, even with valid source for all reachable services.
const { tmp, cwd, rows } = fixture('local');
const gateway = join(cwd, 'gateway', 'Capsule.t4');
const manifest = readFileSync(gateway, 'utf8');
function reject(reason) {
  for (const exe of [stage0, stage2]) {
    const result = spawnSync(exe, ['net', 'up'], {
      cwd, env: environment(exe, tmp), encoding: 'utf8', timeout: 12000,
    });
    assert.ifError(result.error);
    assert.ok(result.status > 0 && result.stderr.length > 0, exe + ': ' + reason);
    assert.doesNotMatch(result.stdout, /^ready /m);
  }
}
writeFileSync(gateway, manifest.replace(/sha256:\w+/, 'sha256:' + '0'.repeat(64)));
reject('wrong service pin');
writeFileSync(gateway, manifest);
const workspace = join(cwd, 'Tetra.workspace');
writeFileSync(workspace, rows.filter(s => !s.includes('billing')).join('\n') + '\n');
reject('service outside workspace');
writeFileSync(workspace, rows.filter(s => !s.includes('gateway')).join('\n') + '\n');
reject('multiple ingress services');
writeFileSync(workspace, rows.join('\n') + '\nmember "missing"\n');
reject('missing member');
console.log('Rejected four invalid service graphs with each compiler.');
