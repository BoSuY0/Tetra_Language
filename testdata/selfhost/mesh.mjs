import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, readlinkSync, writeFileSync }
  from 'node:fs';
import { join } from 'node:path';
import { createInterface } from 'node:readline';
import { setTimeout as delay } from 'node:timers/promises';
import { stage2, work, evaluate } from './cli.mjs';

const shop = 'examples/econet/shop_mesh';
const workspace = mkdtempSync(join(work, 'mesh-'));
const root = join(workspace, 'gateway');
copyFileSync(join(shop, 'Tetra.workspace'), join(workspace, 'Tetra.workspace'));
for (const name of ['auth', 'billing', 'gateway', 'inventory']) {
  mkdirSync(join(workspace, name));
  for (const file of [name + '.t4', 'Capsule.t4']) {
    copyFileSync(join(shop, name, file), join(workspace, name, file));
  }
}
const scope = ['--workspace', workspace];
const client = (command, ...args) => ['net', command, ...scope, ...args.map(String)];
const status = () => JSON.parse(evaluate(stage2, client('status')));
const checkout = (...args) => client('call', 'checkout', ...args);
const cases = [[42, 4, 28], [5, 4, -1], [-1, 3, -1], [42, 20, -2], [42, 10, 70]];
const details = (pid) => readFileSync('/proc/' + pid + '/status', 'utf8');
const parent = pid => Number(/^PPid:\s+(\d+)/m.exec(details(pid))[1]);
const peak = pid => Number(/^VmHWM:\s+(\d+)/m.exec(details(pid))[1]);

function deploy() {
  const billing = join(workspace, 'billing');
  const source = join(billing, 'billing.t4');
  const manifest = join(billing, 'Capsule.t4');
  const gateway = join(root, 'Capsule.t4');
  const config = readFileSync(manifest, 'utf8');
  const original = readFileSync(source, 'utf8');
  const links = readFileSync(gateway, 'utf8');
  const pin = () => evaluate(stage2, ['eco', 'pin', billing]);
  const baseline = pin();
  const previous = status().find(n => n.Name === 'gateway').PID;
  // A caller cannot authorize new privileges by editing its own pin at deployment.
  for (const change of ['permission', 'schema']) {
    if (change === 'permission') {
      writeFileSync(manifest, config.replace('ffi.deny', 'ffi.deny\n        io'));
    } else {
      writeFileSync(source, original.replaceAll('price', 'cost'));
    }
    const current = pin();
    assert.notEqual(current, baseline);
    writeFileSync(gateway, links.replace(baseline, current));
    assert.match(evaluate(stage2, client('deploy'), false), /deployment rejected/);
    assert.equal(status().find(n => n.Name === 'gateway').PID, previous);
    assert.equal(evaluate(stage2, checkout(42, 4)), '28');
    writeFileSync(gateway, links);
    writeFileSync(manifest, config);
    writeFileSync(source, original);
  }
  writeFileSync(source, original.replace('* invoice.price', '* invoice.price + 1')
    .replace('charge(invoice) - 28', 'charge(invoice) - 29'));
  assert.equal(JSON.parse(evaluate(stage2, client('deploy'))), 'deployed');
  assert.notEqual(status().find(n => n.Name === 'gateway').PID, previous);
  assert.equal(evaluate(stage2, checkout(42, 4)), '29');
  writeFileSync(source, original);
}

async function check(topology) {
  const cluster = topology === 'cluster';
  const args = ['net', 'up', ...scope, '--topology=' + topology, '-I', '.', root];
  const server = spawn(stage2, args, {
    stdio: ['ignore', 'pipe', 'inherit'], env: { PATH: join(work, 'empty') }
  });
  const closed = once(server, 'exit');
  const lines = createInterface({ input: server.stdout });
  const ready = once(lines, 'line');
  const assertion = new AbortController();
  const timeout = delay(15000, 'timeout', { signal: assertion.signal });
  try {
    const outcome = await Promise.race([ready, closed, timeout]);
    assert.deepEqual(outcome, ['ready ' + topology + ' gateway']);
    const nodes = status();
    assert.deepEqual(nodes.map(n => n.Name).sort(),
      cluster ? ['auth', 'billing', 'gateway', 'inventory'] : ['gateway']);
    for (const n of nodes) {
      assert.equal(n.Healthy, true);
      assert.equal(n.Restarts, 0);
      assert.equal(parent(parent(n.PID)), server.pid);
      assert.match(readlinkSync('/proc/' + n.PID + '/exe'), /^\/memfd:tetra-mesh/);
    }
    for (const [id, quantity, result] of cases) {
      assert.equal(evaluate(stage2, checkout(id, quantity)), String(result));
    }
    assert.match(evaluate(stage2, checkout(42), false), /argument count/);
    assert.match(evaluate(stage2, checkout(2147483648, 2), false), /out of range/);
    const trace = evaluate(stage2, client('trace'));
    assert.match(trace, /gateway\.checkout reply/);
    if (cluster) {
      for (const name of ['inventory.available', 'billing.charge', 'auth.accepted']) {
        assert.ok(trace.includes(name + ' reply'), trace);
      }
    } else {
      const pid = nodes[0].PID;
      const total = peak(pid) + peak(parent(pid)) + peak(server.pid);
      console.log('Local service peak: %d KiB; sum with native supervisors: %d KiB',
        peak(pid), total);
      assert.ok(total < 20480);
    }
    const target = nodes.find(n => n.Name === (cluster ? 'inventory' : 'gateway'));
    assert.equal(parent(parent(target.PID)), server.pid);
    process.kill(target.PID, 'SIGKILL');
    const deadline = Date.now() + 5000;
    let next;
    do {
      await delay(50);
      next = status().find(n => n.Name === target.Name);
    } while (next.PID === target.PID && Date.now() < deadline);
    assert.notEqual(next.PID, target.PID);
    assert.equal(next.Restarts, 1);
    assert.equal(next.Healthy, true);
    assert.equal(evaluate(stage2, checkout(42, 4)), '28');
    assert.ok(evaluate(stage2, client('trace')).includes(target.Name + ' restart'));
    deploy();
    console.log('Native ' + topology + ' checkout, recovery and verified deployment passed.');
  } finally {
    assertion.abort();
    lines.close();
    server.kill('SIGTERM');
    await closed;
  }
}

await check('local');
await check('cluster');
