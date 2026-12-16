// Exercise the real Linux packet host in headless mode. The same IR must
// bind only the browser imports used by the program on wasm32-web.
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'packets-'));
const file = join(dir, 'main.t4');
const source = readFileSync('compiler/driver/materialize/testdata/surface_window/main.t4', 'utf8')
  .replace('request[2] = 420', 'request[1] = 3\n    request[2] = 420')
  .replace('let info = core.surface_exchange_text(core.slice_prefix_i32(request, 2), "", reply)',
    `let data = core.make_u8(0)
    let info = core.surface_exchange(core.slice_prefix_i32(request, 2), data, reply)
    let empty = core.make_i32(0)
    if core.surface_exchange(empty, data, reply) != -1:
        return 5
    request[0] = 7
    if core.surface_exchange(request, data, reply) != -1:
        return 6`);
assert.match(source, /request\[1\] = 3/);
assert.match(source, /core.surface_exchange\(empty/);
writeFileSync(file, source);
for (const compiler of [stage0, stage2]) {
  for (const mode of ['-O0', '-O3']) {
    assert.equal(evaluate(compiler, ['run', mode, file]), 'Signed Surface window OK');
  }
}

function imports(name) {
  const wasm = join(dir, name + '.wasm');
  evaluate(stage2, ['build', '-O3', '--target', 'wasm32-web', '-o', wasm, file]);
  const module = new WebAssembly.Module(readFileSync(wasm));
  return WebAssembly.Module.imports(module)
    .filter(i => i.module === 'tetra_surface_web_v1').map(i => i.name).sort();
}
assert.deepEqual(imports('window'), ['tetra_surface_web', 'tetra_surface_web_poll_frame']);
writeFileSync(file, source.replaceAll(/core\.surface_wait_frame\(.*\)/g, '0'));
assert.deepEqual(imports('no_wait'), ['tetra_surface_web']);

for (const [bad, reason] of [
  [source.replace('2), data, reply', '2), reply, reply'), /borrow|overlap|loan|alias/],
  [source.replace('var reply', 'let reply'), /mutable|inout|writable/],
  [source.replace(', surface:', ':'), /effect/],
]) {
  assert.notEqual(bad, source);
  writeFileSync(file, bad);
  assert.match(evaluate(stage2, ['check', file], false), reason);
}
console.log('Linux Surface packets, browser imports and exclusive replies passed.');
