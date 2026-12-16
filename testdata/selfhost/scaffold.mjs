import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'projects-'));
const run = (...args) => evaluate(stage2, args);
const contents = (dir, name) => readFileSync(join(dir, name), 'utf8');

for (const target of ['linux-x64', 'wasm32-web', 'wasm32-wasi']) {
  const file = 'testdata/selfhost/global_record.t4';
  for (const opt of ['-O0', '-O3']) run('run', '--target', target, opt, file);
}

function create(kind, folder, ...flags) {
  const name = '2-new_' + folder;
  const target = join(root, 'native', name);
  const original = join(root, 'seed', name);
  for (const [stage, path] of [[stage0, original], [stage2, target]]) {
    evaluate(stage, ['new', kind, ...flags, path]);
  }
  const files = dir => readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter(e => e.isFile()).map(e => join(e.parentPath, e.name).slice(dir.length + 1)).sort();
  assert.deepEqual(files(target), files(original));
  for (const file of files(target)) {
    const expected = contents(original, file).replaceAll(original, target);
    assert.equal(contents(target, file), expected, file);
  }
  evaluate(stage2, ['new', kind, target], false);
  return target;
}

const app = create('app', 'desktop', '--lock');
const info = dir => ['project', 'info', '--format=json', dir];
for (const dir of [app, 'examples/apps/tetra_studio']) {
  for (const args of [info(dir), ['project', 'deps', 'list', '--format=json', dir]]) {
    assert.deepEqual(JSON.parse(run(...args)), JSON.parse(evaluate(stage0, args)));
  }
}
const locked = dir => ['project', 'sync', '--check', dir];
evaluate(stage0, locked(app));
run(...locked(app));
run('check', app);
run('run', app);
assert.match(run('test', app), /1\/1 passed/);
const header = contents(app, 'Capsule.t4');
writeFileSync(join(app, 'Capsule.t4'), header.replace('0.1.0', '0.1.1'));
evaluate(stage2, locked(app), false);
run('project', 'sync', app);
evaluate(stage0, locked(app));
run(...locked(app));

for (const kind of ['lib', 'workspace', 'driver-linux', 'driver-freestanding']) {
  const path = create(kind, kind);
  if (kind === 'workspace') run('run', join(path, 'app'));
  else if (kind === 'driver-linux') run('run', path);
  else if (kind === 'driver-freestanding') {
    const driver = join(root, 'driver.o');
    run('build', '--freestanding', '--emit=obj', '-o', driver, path);
    assert.ok(readFileSync(driver).includes('driver_init'));
  }
  else run('check', '--interface-only', path);
}

for (const mode of ['minimal', 'dashboard', 'settings', 'studio']) {
  const dir = create('surface-app', mode, '--template', mode, '--lock');
  run('check', dir);
  run(...locked(dir));
  if (mode !== 'studio') {
    run('run', dir);
    run('run', '--target=wasm32-web', dir);
    continue;
  }
  // The generated desktop template normally runs an unbounded UI loop.
  // Execute its actual headless state, event and view checks instead.
  const entry = join(dir, 'src/main.tetra');
  const release = join(root, 'studio');
  run('build', '-O3', '--allocator=arena', dir, '-o', release);
  const compiled = readFileSync(release);
  for (const marker of ['awaiting committed frame', ' history=', 'src/main.tetra', 'node=']) {
    assert.ok(!compiled.includes(marker), 'release includes inspector payload: ' + marker);
  }
  const launch = 'let app_status: Int = run_studio_application(-1)';
  const text = readFileSync(entry, 'utf8');
  assert.ok(text.includes(launch));
  const checks = `let app_status: Int = 0
    if verify_studio_workspace_surfaces() != 0:
        return 90
    if !verify_studio_close_route():
        return 91
    if !verify_studio_keyboard_route():
        return 92
    if !verify_studio_state_round_trip():
        return 93
    if verify_studio_inspector_pointer_route() != 0:
        return 94`;
  writeFileSync(entry, text.replace(launch, checks));
  run('run', '--allocator=arena', dir);
  writeFileSync(entry, text.replace(launch, 'let app_status: Int = run_studio_application(0)'));
  const file = join(root, 'studio.wasm');
  run('build', '--target=wasm32-web', dir, '-o', file);
  const module = new WebAssembly.Module(readFileSync(file));
  const imports = WebAssembly.Module.imports(module);
  assert.ok(imports.some(i => i.name === '__tetra_surface_host_v2_frame_mapping'));
  assert.ok(imports.some(i => i.name === '__tetra_surface_now_ms'));
  const runtime = await import(pathToFileURL(join(root, 'studio.mjs')));
  const textURL = pathToFileURL(join(root, 'studio.surface-v2-text.wasm'));
  globalThis.fetch = async src => {
    assert.equal(src.href, textURL.href);
    return new Response(readFileSync(textURL));
  };
  const frames = [];
  const diagnostics = [];
  const canvas = new EventTarget();
  canvas.style = {};
  canvas.getContext = name => name !== '2d' ? null : {
    createImageData: (w, h) => ({
      width: w, height: h, data: new Uint8ClampedArray(w * h * 4),
    }),
    putImageData: image => frames.push(image),
  };
  const status = await runtime.runTetra(undefined, {
    verifiedModuleBytes: readFileSync(file),
    surfaceHostV2: {
      canvas, storage: new Map(), enableWebGPU: false, synchronousPresent: true,
      diagnosticSink: text => diagnostics.push(text),
    },
  });
  assert.deepEqual(diagnostics, []);
  assert.equal(status, 0);
  assert.ok(frames.length);
  assert.deepEqual([frames[0].width, frames[0].height], [320, 640]);
  assert.ok(new Set(new Uint32Array(frames[0].data.buffer)).size > 4);

  // The desktop template does not export Web callbacks. Give this test host
  // explicit entry points to the same UI loop; exercise real commits and close.
  const adapter = `@export("tetra_surface_web_step")
func web_step() -> Int
uses alloc, capability, mem, surface:
    if !studio_runtime.initialized:
        return 1
    let status = step_studio_application(studio_runtime, 0)
    if status != 0:
        let closed = shutdown_studio_application(studio_runtime)
        if closed != 0:
            return -closed
    return status

@export("tetra_surface_web_animation_active")
func animation_active() -> Int:
    if studio_runtime.initialized && studio_runtime.scheduler.animations > 0:
        return 1
    return 0

@export("tetra_surface_web_profile")
func profile_word(index: Int) -> Int
uses mem:
    if !studio_runtime.initialized || index < 0 || index >= studio_runtime.profile_words.len:
        return -1
    return studio_runtime.profile_words[index]

`;
  const start = 'func run_studio_application(';
  assert.ok(text.includes(start));
  writeFileSync(entry, text.replace(start, adapter + start));
  const live = join(root, 'interactive.wasm');
  run('build', '-O3', '--target=wasm32-web', dir, '-o', live);
  const trace = join(root, 'interactive.json');
  evaluate(process.execPath, [
    'scripts/tools/web_run_module.mjs', '--surface-default-bootstrap',
    '--surface-run-index', '1', '--surface-trace', trace,
    '--surface-ime', 'Ж', '--surface-ime', 'T', '--surface-close', live,
  ]);
  const events = JSON.parse(readFileSync(trace, 'utf8'));
  assert.equal(events.stage, 'complete');
  assert.deepEqual(events.application_steps, [0, 0, 1]);
  assert.deepEqual(events.frame_metrics.map(m => m.inputSerial), [0, 3, 6]);
  assert.equal(new Set(events.frames.map(f => f.checksum)).size, 3);
  for (const frame of events.frame_metrics.slice(1)) {
    assert.ok(frame.flags & 4);
    assert.ok(frame.inputTimestampMS > 0 && frame.inputToPresentMS >= 0);
  }
}
