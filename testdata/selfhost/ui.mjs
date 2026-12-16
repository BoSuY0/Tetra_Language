import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'ui-'));
const counter = 'examples/apps/ui/ui_web_smoke.tetra';
const hash = (data) => createHash('sha256').update(data).digest();
mkdirSync(join(dir, 'seed'));
mkdirSync(join(dir, 'native'));

function compare(source, name, web) {
  const seed = join(dir, 'seed', name);
  const native = join(dir, 'native', name);
  const options = web ? ['--target', 'wasm32-web'] : [];
  const output = web ? '.wasm' : '';
  for (const [exe, stem] of [[stage0, seed], [stage2, native]]) {
    evaluate(exe, ['build', ...options, '-o', stem + output, source]);
  }
  const extra = web ? ['.web.mjs', '.html'] : ['.shell.txt', '.shell.json'];
  for (const suffix of ['.json', '.toolkit.json', ...extra]) {
    const load = stem => readFileSync(stem + '.ui' + suffix, 'utf8');
    assert.equal(load(native), load(seed), name + suffix);
  }
  return native;
}

compare('examples/apps/ui/ui_native_shell_smoke.tetra', 'shell', false);
compare('examples/apps/ui/ui_desktop_runtime_smoke.tetra', 'desktop', false);
const web = compare(counter, 'web', true);

// Lower scalar operations and preserve canonical expression summaries on
// both targets. Shell counters use host-sized decimal text, not i32 math.
const values = join(dir, 'metrics.t4');
writeFileSync(values, `struct Pair:
    left: Int
    right: Int

state Sample:
    var count: Int = 2_000_000_000
    var backup: Int = 0x00Af
    var narrow: i16 = 2i16
    var wide: i64 = 9000000000i64
    var size: usize = 8usize
    var pair: Pair = Pair(left: 1, right: 2)
    var ready: Bool = false
    var ratio: f64 = 1.25

view Metrics(state: Sample):
    bind label: Int = (state.count)
    bind items: Int = state.backup + 1
    event submit -> step
    command step:
        state.count += (2000000000)
        state.count = (state.count + 2_000_000_000)
        state.backup = (state.count)
        state.count -= 1
        state.count *= 2
        state.count += state.backup
        state.count = (state.count + 2) as Int
        state.wide += 8589934592i64
        state.ready = !state.ready
        state.pair = Pair(left: 3, right: 4)

func main() -> Int:
    return 0
`);
const metrics = compare(values, 'metrics', false);
compare(values, 'metrics-web', true);
const shell = JSON.parse(readFileSync(metrics + '.ui.shell.json'));
const steps = shell.views[0].events[0].operations;
assert.equal(steps[1].state_value, '6000000000');
assert.equal(steps[2].state_value, '6000000000');
assert.equal(steps[3].state_value, '5999999999');
assert.equal(steps[4].value, 'state.count * 2');
assert.equal(steps[6].value, '<as>(...)');
assert.equal(steps.at(-1).value, 'Pair{...}');

function verify(stem) {
  const info = JSON.parse(readFileSync(stem + '.wasm-web-generation.json', 'utf8'));
  assert.equal(info.schema, 'tetra.wasm-web-generation.v1');
  const hashes = [];
  for (const [key, ext] of [['app', '.wasm'], ['loader', '.mjs']]) {
    const blob = readFileSync(stem + ext);
    const sum = hash(blob);
    hashes.push(sum);
    assert.deepEqual(info[key], {
      file: basename(stem + ext), bytes: blob.length, sha256: sum.toString('hex'),
    });
  }
  assert.equal(info.generation_sha256, hash(Buffer.concat(hashes)).toString('hex'));
}

class Element extends EventTarget {
  children = [];
  style = {};
  attributes = new Map();
  appendChild(child) { this.children.push(child); }
  getAttribute(name) { return this.attributes.get(name) ?? null; }
  setAttribute(name, value) { this.attributes.set(name, value); }
  querySelectorAll(selector) {
    const name = selector.slice(1, -1);
    return this.children.filter(child => child.attributes.has(name));
  }
}

globalThis.fetch = async url => {
  const path = fileURLToPath(url);
  assert.equal(dirname(path), join(dir, 'native'));
  return new Response(readFileSync(path));
};
globalThis.document = { createElement: () => new Element(), body: new Element() };
const load = path => import(pathToFileURL(path));
verify(web);
const { mountTetraUI } = await load(web + '.ui.web.mjs');
const { runtime: { host, state } } = await mountTetraUI();
assert.equal(host.getAttribute('data-tetra-async'), 'complete');
assert.equal(state.CounterState.count, 0);
assert.equal(state.CounterState.title, 'Wave 9 Web');
assert.equal(host.querySelectorAll('[data-tetra-input-binding]').length, 0);
const button = host.querySelectorAll('[data-tetra-event]')
  .find(node => node.getAttribute('data-tetra-event') === 'click');
button.dispatchEvent(new Event('click'));
assert.equal(state.CounterState.count, 1);
const line = host.querySelectorAll('[data-tetra-binding]')[0];
assert.match(line.textContent, /countValue: i32 = 1$/);
assert.equal(await (await load(web + '.mjs')).runTetra(), 0);

const cli = join(dir, 'native', 'cli #%');
const shared = 'examples/cli/platforms/shared_cli.t4';
evaluate(stage2, ['build', '--target', 'wasm32-web', '-o', cli + '.wasm', shared]);
verify(cli);
let output = '';
let started = false;
const app = await load(cli + '.mjs');
assert.equal(await app.runTetra(undefined, {
  stdout: s => { output += s; },
  onInstance(handle) {
    started = true;
    const initial = handle.memoryMiB;
    assert(initial > 0);
    handle.instance.exports.memory.grow(1);
    assert.equal(handle.memoryMiB, initial + 1 / 16);
  },
}), 0);
assert(started);
assert.equal(output, 'Tetra cross-platform CLI OK\n');

const reserved = join(dir, 'collision');
writeFileSync(reserved + '.mjs', 'preserve');
evaluate(stage2, ['build', '--target', 'wasm32-web', '-o', reserved + '.wasm', shared], false);
assert(!existsSync(reserved + '.wasm'));
assert.equal(readFileSync(reserved + '.mjs', 'utf8'), 'preserve');

const sample = readFileSync(counter, 'utf8');
const empty = join(dir, 'empty.t4');
writeFileSync(empty, sample.replace('Wave 9 Web', ''));
compare(empty, 'empty', false);
const bad = join(dir, 'invalid.t4');
const assign = 'state.count = state.count + 1';
for (const [from, to] of [
  ['click -> increment', 'click -> missing'],
  ['var count', 'val count'],
  ['var count', 'const count'],
  ['titleText', 'countValue'],
  ['width: Int', 'width: Bool'],
  [assign, 'return 1'],
]) {
  writeFileSync(bad, sample.replace(from, to));
  evaluate(stage2, ['check', bad], false);
}
writeFileSync(bad, sample.replace(assign, 'let x = state.count'));
evaluate(stage2, ['check', bad]);
const reject = join(dir, 'reject');
const message = evaluate(stage2, ['build', '-o', reject, bad], false);
assert.match(message, /unsupported UI toolkit command/);
assert(!existsSync(reject));
assert(!existsSync(reject + '.ui.json'));
console.log('UI: matching native and web bundles, events, Wasm loader and invalid commands');
