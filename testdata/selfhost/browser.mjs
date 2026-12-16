// Real native builds, Wasm execution and font rasterization. Instrument the
// Canvas2D in Node and exercise the CLI's own loopback Chromium host.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { readFileSync, writeFileSync, existsSync, mkdtempSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { createHash } from 'node:crypto';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'browser-'));
const flags = ['build', '-O3', '--target', 'wasm32-web', '-I', '.', '-I', 'packages/tetra-surface'];
function build(name, path, text, error) {
  const stem = join(root, name);
  if (text) {
    path = stem + '.t4';
    writeFileSync(path, text);
  }
  const report = evaluate(stage2, [...flags, '-o', stem + '.wasm', path], !error);
  if (error) {
    assert.match(report, error);
    assert(!existsSync(stem + '.wasm'));
  }
  return stem;
}

function verify(stem, ...extras) {
  const path = stem + '.wasm-web-generation.json';
  const manifest = JSON.parse(readFileSync(path, 'utf8'));
  const base = pathToFileURL(stem);
  const sha = bytes => createHash('sha256').update(bytes).digest();
  const hashes = ['app', 'loader', ...extras].map(key => {
    const part = manifest[key];
    const bytes = readFileSync(new URL(encodeURIComponent(part.file), base));
    assert.equal(bytes.length, part.bytes);
    const digest = sha(bytes);
    assert.equal(digest.toString('hex'), part.sha256);
    return digest;
  });
  assert.equal(sha(Buffer.concat(hashes)).toString('hex'), manifest.generation_sha256);
}

const document = { createElement(tag) { return new Element(tag); } };
let glyphs = 0, images = 0, ticks = 0, rects = 0;
class Element extends EventTarget {
  constructor(tag) {
    super();
    this.tag = tag;
    this.style = {};
    this.ownerDocument = document;
  }
  setAttribute() {}
  appendChild(element) { element.parentNode = this; }
  remove() { this.parentNode = null; }
  getBoundingClientRect() { return { width: 920, height: 640, left: 0, top: 0 }; }
  focus() { document.activeElement = this; }
  getContext(name) {
    if (name !== '2d') return null;
    return {
      canvas:this, save(){}, restore(){}, clip(){}, beginPath(){}, rect(){}, clearRect(){},
      fillRect(){ rects++; }, fill(){ rects++; }, roundRect(){},
      drawImage(){ images++; }, putImageData(){ glyphs++; },
    };
  }
}
globalThis.ImageData = class {
  constructor(pixels, w, h) {
    assert.equal(pixels.length, w * h * 4);
    this.data = pixels;
    this.width = w;
    this.height = h;
  }
};
document.body = document.activeElement = new Element('body');
const browser = new EventTarget();
browser.document = document;
browser.devicePixelRatio = 1.25;
browser.requestAnimationFrame = tick => setImmediate(() => {
  if (++ticks < 4) tick(ticks * 17);
  else browser.dispatchEvent(new Event('pagehide'));
});
browser.cancelAnimationFrame = id => clearImmediate(id);

const studio = 'examples/apps/tetra_studio';
const direct = build('studio #1', studio);
const bundle = join(root, 'studio.tdx');
const reference = join(root, 'studio-ref.tdx');
evaluate(stage2, ['build', '--emit=todex', '-I', '.', studio, '-o', bundle]);
evaluate(stage0, ['build', '--emit=todex', '-o', reference, studio]);
const payload = path => readFileSync(path).subarray(41, -64);
assert.deepEqual(payload(bundle), payload(reference));
assert.deepEqual(payload(bundle), payload(join(studio, 'tetra_studio.tdx')));
assert(!payload(bundle).includes('func main('));
for (const target of ['linux-x64', 'wasm32-web']) {
  const file = join(root, target);
  const output = target === 'wasm32-web' ? file + '.wasm' : file;
  const checked = join(studio, 'tetra_studio.tdx');
  evaluate(stage2, ['materialize', '-O3', '--target', target, checked, '-o', output]);
  if (target === 'linux-x64') {
    evaluate(stage2, ['build', '-O3', '-I', '.', studio, '-o', file + '.direct']);
    assert.deepEqual(readFileSync(output), readFileSync(file + '.direct'));
  } else {
    assert.deepEqual(readFileSync(output), readFileSync(direct + '.wasm'));
  }
}
const stem = join(root, 'wasm32-web');
verify(stem, 'text_runtime', 'surface_page');
const web = await import(pathToFileURL(stem + '.mjs'));
const bytes = readFileSync(stem + '.wasm');
const sidecar = pathToFileURL(stem + '.surface-v2-text.wasm');
const fetchURL = globalThis.fetch;
globalThis.fetch = async src => {
  assert.equal(src.href, sidecar.href);
  return new Response(Uint8Array.of(1));
};
await assert.rejects(web.runTetra(undefined, { verifiedModuleBytes: bytes }), /SHA-256 mismatch/);
globalThis.fetch = async src => {
  assert.equal(src.href, sidecar.href);
  return new Response(readFileSync(sidecar));
};
const diagnostics = [];
const status = await web.runTetra(undefined, {
  verifiedModuleBytes: bytes,
  surfaceWeb: { browser, enableWebGPU: false, fillRoot: true,
    onDiagnostic: msg => diagnostics.push(msg),
  },
  onInstance: handle => {
    assert.equal(web.readTetraWGSL(handle.module).length, 8);
    assert.equal(handle.memoryMiB, handle.instance.exports.memory.buffer.byteLength / 1048576);
    assert.equal(handle.instance.exports.memory.buffer.byteLength, 65536);
    const names = WebAssembly.Module.imports(handle.module).map(i => i.module + '.' + i.name);
    assert.deepEqual(names.sort(), [
      'tetra_web_v0.4.0.console_log', 'tetra_web_v0.4.0.panic', 'tetra.runtime.scalar_trap_v1',
      'tetra_surface_runtime_v2.__tetra_surface_v2_text_capabilities',
      'tetra_surface_web_v1.tetra_surface_web', 'tetra_surface_web_v1.tetra_surface_web_poll_frame',
    ].sort());
  },
});
assert.deepEqual(diagnostics, []);
assert.equal(status, 0);
assert.equal(ticks, 4);
assert(glyphs && images && rects);

// The direct v2 packet ABI also handles zero-length slices, multi-slot
// outputs, real font shaping and the digest of "abc".
const provider = build('provider', 'testdata/selfhost/surface_providers.t4');
verify(provider, 'text_runtime');
assert(!existsSync(provider + '.surface.html'));
const runtime = await import(pathToFileURL(provider + '.mjs'));
globalThis.fetch = async src => {
  assert.equal(src.href, pathToFileURL(provider + '.surface-v2-text.wasm').href);
  return new Response(readFileSync(sidecar));
};
assert.equal(await runtime.runTetra(undefined, {
  verifiedModuleBytes: readFileSync(provider + '.wasm'), surfaceHostV2: {},
}), 0);
// A data URL cannot serve as a base for resolving a sibling text runtime.
globalThis.fetch = fetchURL;
const inline = file => 'data:application/wasm;base64,' + readFileSync(file).toString('base64');
assert.equal(await runtime.runTetra(inline(provider + '.wasm'), {
  textRuntimeURL: inline(sidecar), surfaceHostV2: {},
}), 0);

// Unlike a console-only runner, the Web CLI must really open a canvas,
// suspend the guest across animation frames, present bytes and resume.
const live = join(root, 'live #1');
const scratch = mkdtempSync(join(root, 'profile-'));
writeFileSync(live + '.t4', `module live
import lib.platform.web.host as web
import lib.platform.web.frame_wait as frames
import lib.engine.target_caps as target

func main() -> Int
uses alloc, io, link, mem:
    var req = core.make_i32(web.REQUEST_WORDS)
    let handle = web.open(req, 8, 8, "Frame test")
    if handle <= 0:
        return 1
    var pixels = core.make_u8(256)
    for i in 0..<3:
        if frames.poll(handle) != web.OK:
            return 2
        req[0] = web.PRESENT_LINEAR
        req[1] = handle
        req[2] = 8
        req[3] = 8
        req[4] = target.BGRA8
        req[5] = 32
        pixels[2] = (i * 80) as u8
        pixels[3] = 255u8
        if web.input_bytes(req, 6, pixels) != web.OK:
            return 3
        print("Ж")
    req[0] = web.CLOSE
    if web.action(req, 2) != web.OK:
        return 4
    return 42
`);
const result = spawnSync(stage2, [
  'run', ...flags.slice(1), '-o', live + '.wasm', live + '.t4',
], { env: { PATH: '', TMPDIR: scratch }, encoding: 'utf8', timeout: 15000 });
assert.ifError(result.error);
assert.equal(result.status, 42, result.stderr);
assert.equal(result.stdout, 'ЖЖЖ');
assert.equal(result.stderr, '');
assert.deepEqual(readdirSync(scratch), []);
verify(live, 'surface_page');
assert.equal(evaluate(stage2, [
  'run', ...flags.slice(1), 'testdata/selfhost/surface_providers.t4',
]), '');

// Event-driven adapter without a suspending import. Drive three frames, and
// inspect the scalar @export entry points without invoking JavaScript shims.
const smoke = build('adapter', 'packages/tetra-surface/tests/web_adapter_smoke.t4');
verify(smoke, 'surface_page');
assert(!existsSync(smoke + '.surface-v2-text.wasm'));
const loader = await import(pathToFileURL(smoke + '.mjs'));
const statuses = [];
let stopped;
const quit = new Promise(resolve => { stopped = resolve; });
ticks = 0;
browser.requestAnimationFrame = tick => setImmediate(() => {
  if (++ticks < 4) tick(ticks * 17);
  else stopped();
});
const adapter = await loader.instantiateTetra(undefined, null, null, null,
  readFileSync(smoke + '.wasm'), {
    browser, onFrame: value => statuses.push(value), onDiagnostic: msg => diagnostics.push(msg),
  });
try {
  const api = adapter.instance.exports;
  assert.equal(api.tetra_main(), 0);
  await quit;
  assert.deepEqual(diagnostics, []);
  assert.deepEqual(statuses, [0, 0, 0]);
  assert.equal(api.web_adapter_backend(), 3);
  assert.equal(api.web_adapter_frames(), 3);
  assert.equal(api.memory.buffer.byteLength, 65536);
} finally {
  adapter.surfaceWeb.dispose();
}

const callable = build('export', null, `module exported
var calls: Int = 5
var numbers: [8]Int

@export("set")
func set(index: Int, n: u8) -> void
uses mem:
    numbers[index] = n as Int

@export("get")
func get(index: Int) -> Int
uses mem:
    return numbers[index] + calls

@export("math")
func add(a: f32, b: f64) -> f64:
    return a as f64 + b

@export("wide")
func wide(a: i64, b: i16) -> i64:
    return a + b as i64

func main() -> Int:
    calls += 1
    return calls
`);
const module = new WebAssembly.Module(readFileSync(callable + '.wasm'));
assert.deepEqual(WebAssembly.Module.imports(module), []);
const e = new WebAssembly.Instance(module).exports;
e.set(3, -1);
assert.equal(e.get(3), 260);
assert.equal(e.math(1.25, -4.5), -3.25);
assert.equal(e.wide(2147483649n, 65535), 2147483648n);
assert.equal(e.tetra_main(), 6);
assert.equal(e.tetra_main(), 7);
assert.equal(e.get(3), 262);

// Cross the Web ABI in both directions. Record fields are individual
// slots and internal record addresses must never escape to JavaScript.
const records = build('records', null, `module records
repr(C) struct Pair:
    x: Int
    y: Int

repr(C) struct Sample:
    wide: i64
    pos: Pair
    value: f32

@export("move")
func shift(a: Sample, delta: Int, b: Pair) -> Sample:
    let pos = Pair(x: a.pos.x + b.x + delta, y: a.pos.y + b.y)
    return Sample(wide: a.wide + 1i64, pos: pos, value: a.value)

@export("make")
func pair(x: Int, y: Int) -> Pair:
    return Pair(x: x, y: y)

@export("sum")
func sum(p: Pair) -> Int:
    return p.x + p.y

func main() -> Int:
    return 0
`);
const api = new WebAssembly.Instance(new WebAssembly.Module(readFileSync(records + '.wasm')));
const { move, make, sum } = api.exports;
assert.equal(move.length, 7);
const before = api.exports.__tetra_heap_cursor.value;
for (let i = 0; i < 2048; ++i) {
  assert.deepEqual(move(4294967297n, 8, -2, 0x3fa00000, 3, i, 2),
    [4294967298n, 11 + i, 0, 0x3fa00000]);
  assert.equal(sum(...make(i, 42 - i)), 42);
}
assert.equal(api.exports.__tetra_heap_cursor.value, before);
build('unmarked', null, `struct Hidden:
    raw: Int

@export("leak")
func leak(p: Hidden) -> Hidden:
    return p

func main() -> Int:
    return 0
`, /require explicit repr\(C\)/);

build('duplicate', null, `module duplicate
@export("bad")
func a() -> Int:
    return 42

@export("bad")
func b() -> Int:
    return 0

func main() -> Int:
    return b()
`, /duplicate WebAssembly export/);
build('malformed', null, `module malformed
extern "C":
    func tetra_surface_web_poll_frame(value: i64) -> i32 uses io, link

func main() -> Int
uses io, link:
    unsafe:
        return tetra_surface_web_poll_frame(0i64)
`, /C calls require/);
