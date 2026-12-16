// Verify the exact job contract and repeated dispatch with no graphical session.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'execution-'));
const sample = 'testdata/selfhost/execution.t4';
const source = readFileSync(sample, 'utf8');
const flags = ['--emit-runtime-heap-telemetry', '--runtime-heap-telemetry-dir', root];
const registry = ['tetra.exec.program-dispatch-registry.v1', 'entry_count|3'];
const digest = '58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2';
for (let i = 1; i <= 3; i++) registry.push('entry|0000000' + i + '|1|' + digest + '|lanes=4');

function build(name, text, options, exitCode = 0) {
  const dir = join(root, name);
  mkdirSync(dir);
  const code = join(dir, 'execution.t4');
  const path = join(root, 'bin-' + name);
  writeFileSync(code, text);
  evaluate(stage2, ['build', ...options, code, '-o', path]);
  assert.ok(readFileSync(path).includes(registry.join('\n') + '\n'));
  const r = spawnSync(path, [], { env: {}, cwd: root, encoding: 'utf8', timeout: 15000 });
  assert.ifError(r.error);
  assert.equal(r.signal, null);
  assert.equal(r.status, exitCode, name + ': ' + r.stderr);
  return path;
}

function measure(name, frames) {
  const text = source.replace('mode in 0..<8:', 'mode in 0..<' + frames + ':');
  if (frames !== 8) assert.notEqual(source, text);
  const bin = build(name, text, ['-O3', '--allocator=global', ...flags]);
  return JSON.parse(readFileSync(bin + '.heap.json', 'utf8'));
}

const short = measure('short', 8);
const long = measure('long', 64);
assert.ok(short.heap_allocation_count > 0);
assert.equal(long.heap_allocation_count, short.heap_allocation_count);
assert.equal(long.bytes_requested, short.bytes_requested);
build('arena', source, ['-O0', '--allocator=arena']);

const before = 'put(result, 60, -1)';
const pending = source.replace(before, 'put(base, 184, 0)');
assert.notEqual(pending, source);
build('corrupt-pending', pending, ['-O3'], 70);
const after = '    if core.exec_v1_join(ticket, 0, result) != 0';
const done = source.replace(after, '    if mode == 2:\n        put(base, 184, 0)\n' + after);
assert.notEqual(done, source);
build('corrupt-completed', done, ['-O3'], 70);

// Imports discovered only through core.exec_v1_* must also resolve with -I.
const isolated = join(root, 'isolated.t4');
writeFileSync(isolated, `module isolated
func main() -> Int
uses mem, surface:
    if core.exec_v1_submit(0) != 3:
        return 1
    return 0
`);
evaluate(stage2, ['run', '-I', root, isolated]);

// An application import that predates the kernel must match the installed bytes.
const fake = join(root, 'lib/core');
mkdirSync(fake, { recursive: true });
writeFileSync(join(fake, 'surface_renderer.t4'), 'module lib.core.surface_renderer\n');
const input = join(root, 'execution.t4');
writeFileSync(input, source);
const failure = evaluate(stage2, ['build', input, '-o', join(root, 'forged')], false);
assert.match(failure, /provider content mismatch/);
console.log('Surface execution: four lanes, bounded heap, rollback and pinned imports passed');
