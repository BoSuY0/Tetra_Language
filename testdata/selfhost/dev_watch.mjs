import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {once} from 'node:events';
import {readFileSync, renameSync, watch, writeFileSync} from 'node:fs';
import {createInterface} from 'node:readline';
import {createHash} from 'node:crypto';
import {evaluate, stage2} from './cli.mjs';
import {create} from './dev_fixture.mjs';

const {entry, token, path, source, accent, dir} = create();
const report = path('watch.json');
const command = ['surface', 'dev', '--watch', '--source', entry,
  '--target=wasm32-web', '--poll-interval', '25ms', '--report', report,
  '--out-dir', path('output')];
assert.match(evaluate(stage2, [...command, '--listen=0.0.0.0:8080'], false), /loopback/);
assert.match(evaluate(stage2, [...command.slice(0, 6), '--poll-interval=1ms'], false), /25ms/);
const child = spawn(stage2, command, {env: {PATH: ''}, stdio: ['ignore', 'pipe', 'pipe']});
const exited = once(child, 'exit');
const lines = createInterface({input: child.stdout});
const signal = AbortSignal.timeout(12000);
const errors = [];
child.stderr.on('data', x => errors.push(String(x)));
const read = () => JSON.parse(readFileSync(report));
function change(target, edit, pass) {
  const length = read().steps.length;
  return new Promise((resolve, reject) => {
    const listener = watch(dir, {signal}, (_, name) => {
      if (name !== 'watch.json') return;
      const current = read();
      if (current.steps.length <= length) return;
      listener.close();
      try {
        assert.equal(current.pass, pass);
        assert.equal(current.steps.at(-1).pass, pass);
        resolve(current);
      } catch (e) { reject(e); }
    });
    signal.addEventListener('abort', () => reject(Error('missing rebuild')), {once: true});
    writeFileSync(path('edit'), edit);
    renameSync(path('edit'), target);
  });
}
try {
  const [line] = await Promise.race([
    once(lines, 'line', {signal}),
    exited.then(() => { throw Error('premature dev server exit'); }),
  ]);
  const url = line.replace('Surface dev live URL: ', '');
  assert.match(url, /^http:\/\/127\.0\.0\.1:\d+\/$/);
  const get = rel => fetch(new URL(rel, url), {signal});
  const page = await get('');
  assert.equal(page.headers.get('cache-control'), 'no-store');
  assert.match(await page.text(), /watchTetraDevGenerations/);
  assert.equal((await get('main.tetra')).status, 404);
  assert.equal((await get('watch.json')).status, 404);
  assert.equal((await get('app.wasm?t=1')).headers.get('content-type'), 'application/wasm');
  const load = async () => (await get('app.wasm-web-generation.json')).json();
  const first = await load();
  assert.equal(read().mode, 'live-hot-reload');
  assert.equal(read().hot_reload_claim, true);
  await change(token, 'module design.tokens\nfunc bad(\n', false);
  assert.deepEqual(await load(), first);
  writeFileSync(path('output/live/app.private'), 'unrelated user file');
  await change(token, accent.replace('17', '18'), true);
  assert.equal((await get('app.private')).status, 404);
  assert.equal(readFileSync(path('output/live/app.private'), 'utf8'), 'unrelated user file');
  const second = await load();
  assert.notEqual(second.generation_sha256, first.generation_sha256);
  const bytes = await (await get('app.wasm')).arrayBuffer();
  assert.equal(createHash('sha256').update(new Uint8Array(bytes)).digest('hex'),
    second.app.sha256);
  const {instance} = await WebAssembly.instantiate(bytes);
  assert.equal(instance.exports.tetra_main(), 43);
  const incompatible = source.replaceAll('revision', 'changed');
  await change(entry, incompatible, false);
  assert.deepEqual(await load(), second);
  await change(entry, source, true);
  assert.deepEqual(read().steps.map(s => s.pass), [true, false, true, false, true]);
  writeFileSync(path('output/live/app.mjs'), 'not a committed generation');
  assert.equal((await get('app.mjs')).status, 409);
} catch (error) {
  console.error(errors.join(''));
  throw error;
} finally {
  child.kill('SIGTERM');
  const [code, reason] = await exited;
  assert.equal(reason, null);
  assert.equal(code, 0);
}
console.log('Loopback generation watch, rejection, recovery and clean termination passed.');
