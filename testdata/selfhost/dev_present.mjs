import assert from 'node:assert/strict';
import {webcrypto} from 'node:crypto';
import {readFileSync, writeFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';
import {evaluate, stage0, stage2} from './cli.mjs';
import {create} from './dev_fixture.mjs';

const {entry, path, source} = create();
const support = readFileSync('testdata/selfhost/dev_present.t4', 'utf8');
writeFileSync(path('design/present.t4'), support.replace('testdata.selfhost.dev_present',
  'design.present'));
const body = source.slice(0, source.indexOf('func main')).replace('import design.tokens',
  'import design.present as presenter\nimport design.tokens');
function build(id) {
  const stem = path('native-' + id);
  const output = stem + '.wasm';
  writeFileSync(entry, body + 'func main() -> Int\nuses alloc, mem, surface:\n' +
    '    return presenter.show(' + id + ')\n');
  evaluate(stage2, ['build', '--target=wasm32-web', '-o', output, entry]);
  const manifest = JSON.parse(readFileSync(stem + '.wasm-web-generation.json'));
  return {manifest, loader: pathToFileURL(stem + '.mjs'), url: pathToFileURL(output)};
}

let presents = 0;
class Element extends EventTarget {
  style = {};
  children = [];
  appendChild(el) { this.children.push(el); }
  replaceChildren(...items) { this.children = items; }
  setAttribute() {}
  removeAttribute() {}
  getContext(kind) {
    assert.equal(kind, '2d');
    return {
      createImageData(w, h) { return {data: new Uint8ClampedArray(w * h * 4)}; },
      putImageData(image) {
        assert.equal(image.data.length, 64);
        presents++;
      },
    };
  }
}
globalThis.document = {body: new Element(), createElement() { return new Element(); }};
globalThis.crypto ??= webcrypto;
const load = url => new Response(readFileSync(url));
globalThis.fetch = async url => load(url);

function latch() {
  let resolve;
  const promise = new Promise(done => { resolve = done; });
  return {resolve, promise};
}

// The seed does not have a web adapter for the memory ABI used by show().
// Exercise its copy of the shared loader on an actual non-presenting guest.
{
  const stem = path('control');
  writeFileSync(entry, source.replace('return core + recipes.card()', 'return core - 17'));
  evaluate(stage0, ['build', '--target=wasm32-web', '-o', stem + '.wasm', entry]);
  const manifest = JSON.parse(readFileSync(stem + '.wasm-web-generation.json'));
  const url = pathToFileURL(stem + '.wasm');
  const {createTetraDevSession} = await import(pathToFileURL(stem + '.mjs'));
  const session = await createTetraDevSession(url, manifest, {firstPresentTimeoutMS: 50});
  await assert.rejects(session.reload(url, manifest), /first present timed out/);
  session.close();
}
{
  const original = build(1), changed = build(2);
  const failed = build(-42), silent = build(0);
  const {createTetraDevSession} = await import(original.loader);
  const root = new Element();
  const config = {enableWebGPU: false, surfaceRoot: root, firstPresentTimeoutMS: 50};
  const before = presents;
  const session = await createTetraDevSession(original.url, original.manifest, config);
  const initial = session.instance, canvas = root.children[0];
  assert.equal(root.children.length, 1);
  assert.equal(presents, before + 1);
  assert.ok(initial instanceof WebAssembly.Instance);
  await assert.rejects(session.reload(changed.url, {...changed.manifest, surface_state_slots: 2}),
    /schema mismatch/);
  await assert.rejects(session.reload(changed.url, {...changed.manifest, app: {
    ...changed.manifest.app, sha256: '1'.repeat(64),
  }}), /SHA-256 mismatch/);
  await assert.rejects(session.reload(failed.url, failed.manifest), /startup failed: 42/);
  await assert.rejects(session.reload(silent.url, silent.manifest), /first present timed out/);
  assert.equal(root.children[0], canvas);
  assert.equal(session.instance, initial);
  assert.equal(session.manifest, original.manifest);
  const begin = latch(), resume = latch();
  globalThis.fetch = async url => {
    begin.resolve();
    await resume.promise;
    return load(url);
  };
  const late = session.reload(original.url, original.manifest);
  await begin.promise;
  globalThis.fetch = async url => load(url);
  const result = await session.reload(changed.url, changed.manifest);
  assert.equal(result.status, 'committed');
  assert.equal(result.firstFramePresented, true);
  assert.equal(result.generation, changed.manifest.generation_sha256);
  assert.equal(presents, before + 2);
  assert.notEqual(root.children[0], canvas);
  assert.notEqual(session.instance, initial);
  const committed = session.instance;
  resume.resolve();
  await assert.rejects(late, /stale candidate/);
  assert.equal(session.instance, committed);
  assert.equal(session.manifest, changed.manifest);
  const pending = session.reload(original.url, original.manifest);
  session.close();
  await assert.rejects(pending, /stale candidate/);
  await assert.rejects(session.reload(original.url, original.manifest), /closed session/);
}
console.log('Real Wasm host frames commit atomically; rejected and stale candidates stay hidden.');
