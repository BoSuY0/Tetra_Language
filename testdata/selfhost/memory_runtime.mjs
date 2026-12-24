// Exercise public and internal memory entry points with a native caller.
// The normal provider injection accepts privileged intrinsics only in pinned
// modules. Use the public Linux syscall API in the standalone test image.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdtempSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'memory-runtime-'));
const base = 'tetra-compiler/runtime/heap';
const parts = readdirSync(base + '.parts').filter(f => f.endsWith('.t4')).sort();
function publicCalls(code) {
  return code.replace(/core\.heap_syscall\((\d+)([^()]*)\)/g, (_, number, tail) => {
    const args = tail.split(',').slice(1).map(a => ', (' + a.trim() + ') as u64');
    return 'linux.syscall' + args.length + '(' + number + 'u64' + args.join('') + ')';
  });
}
const telemetry = publicCalls(readFileSync('tetra-compiler/runtime/telemetry.t4', 'utf8'))
  .replace('module runtime.telemetry', 'module metrics\nimport lib.sys.linux as linux');
writeFileSync(join(dir, 'metrics.t4'), telemetry);
// A program has the part for one heap or the part for a heap of each thread.
const variant = unused => publicCalls([base + '.t4', ...parts.filter(f => f !== unused)
  .map(f => join(base + '.parts', f))].map(f => readFileSync(f, 'utf8')).join('\n'))
  .replace(/^module runtime\.heap$/gm, '')
  // Always exercise the full portable hash in the unprivileged caller.
  .replace(/^ +at = core\.heap_blocks\(.*\)$/m, '')
  .replaceAll('core.heap_cas(', 'compare_control(')
  .replaceAll('core.heap_event(', 'metrics.heap_event(')
  .replaceAll('core.owner_event(', 'owner_event(');
const provider = variant('heaps.t4');
assert(!provider.includes('core.heap_'));
const test = readFileSync(new URL('./memory_runtime.t4.in', import.meta.url), 'utf8');
const source = join(dir, 'main.t4');
const imports = 'module app\nimport lib.sys.linux as linux\nimport metrics as metrics\n';
writeFileSync(source, imports + provider + '\n' + test);
for (const mode of ['-O0', '-O3']) {
  const path = join(dir, 'run' + mode);
  evaluate(stage2, ['build', mode, '-I', '.', source, '-o', path]);
  const r = spawnSync(path, [], { env: { PATH: '' }, timeout: 10000 });
  assert.ifError(r.error);
  assert.equal(r.signal, null, mode);
  assert.equal(r.status, 0, mode + ': ' + r.stderr);
  const bytes = Number(r.stdout.readBigUInt64LE(16));
  const snap = r.stdout.subarray(0, bytes);
  assert.equal(snap.subarray(0, 8).toString(), 'TETMEM4\0');
  assert.equal(snap.readUInt32LE(40), 52);
  assert.equal(snap.length, 96 + 52 * 48 + (52 * 30 + 6) * 16);
  const values = (scope, count) => {
    const start = Number(snap.readBigUInt64LE(96 + scope * 48 + 24));
    return Array.from({ length: count }, (_, k) => {
      assert.equal(snap.readBigUInt64LE(start + k * 16), BigInt(k + 1));
      return Number(snap.readBigUInt64LE(start + k * 16 + 8));
    });
  };
  const live = values(0, 11);
  assert.deepEqual(live.slice(0, 3), [17, 20, 20]);
  assert.equal(live[4], 1);
  assert.equal(live[5] - live[6], 1);
  assert.deepEqual(live.slice(8, 11), [1, 1, 0]);
  assert.deepEqual(values(5, 5), [17, 20, 20, 20, 1]);
  assert.deepEqual(values(7, 3), [17, 20, 20]);
  const lengths = [0, 8, 56, 64, 160, 192, 256, 512, 576];
  const sums = lengths.map(n => createHash('sha256').update(Buffer.alloc(n)).digest());
  assert.deepEqual(r.stdout.subarray(bytes), Buffer.concat(sums));
}
// The same block checks and the steps of several threads on a heap for each of them.
const heaps = variant('single.t4');
assert(!heaps.includes('core.heap_'));
const shared = test.slice(0, test.indexOf('// One heap for the whole program:'));
const each = readFileSync(new URL('./memory_heaps.t4.in', import.meta.url), 'utf8');
writeFileSync(source, imports + heaps + '\n' + shared + each);
for (const mode of ['-O0', '-O3']) {
  const path = join(dir, 'heaps' + mode);
  evaluate(stage2, ['build', mode, '-I', '.', source, '-o', path]);
  const r = spawnSync(path, [], { env: { PATH: '' }, timeout: 20000 });
  assert.ifError(r.error);
  assert.equal(r.status, 0, 'heaps ' + mode + ': ' + r.stderr);
}
// A failed provenance check cannot return a recoverable allocation error.
const setup = `    let d = load(root, HANDLE)
    if allocate_v2(32usize, 8usize, d, d, p) != 0usize:
        return 89
    let address = load(p, 0)
    let token = load(p, 8)
`;
const drop = 'drop_begin_v2(address, token, d, d)';
const freeze = `    worker_detach_v2(main_tls, 1usize)
    transition(3, 4)
    freeze_evidence(freeze_plan())
`;
for (const [code, body, prefix = setup] of [
  [2001, 'drop_begin_v2(8usize, token, d, d)'],
  [2002, 'drop_begin_v2(address + 1usize, token, d, d)'],
  [2003, 'drop_begin_v2(address, 0usize, d, d)'],
  [2004, 'drop_begin_v2(address, token + pair(0, 1), d, d)'],
  [2005, 'drop_begin_v2(address, token + 1usize, d, d)'],
  [2006, drop + '\n    ' + drop],
  [2006, 'free_pair(address, token, d)\n    ' + drop],
  [2007, 'drop_begin_v2(address, token, d + 1usize, d)'],
  [2015, 'drop_begin_v2(address, token, d, d + 1usize)'],
  [2010, 'put(root, 24, 0usize)\n    trim_v2()', ''],
  [2011, 'stop_process()'],
  [2011, 'put(root, 11864, 0usize)\n    stop_process()', ''],
  [2013, 'shutdown_v2()', ''],
  [2013, 'put(lifecycle, 272, 2usize)\n    shutdown_v2()', freeze],
  [2013, 'put(root, AUTH_ARENA, PAGE)\n    shutdown_v2()', freeze],
  [2014, 'shutdown_v2()\n    put(lifecycle, 192, 3usize)\n    seal_control()', freeze],
]) {
  const file = join(dir, 'fault');
  const start = test.indexOf('    let pages = check_pages(p)');
  assert(start > 0);
  const code0 = test.slice(0, start) + prefix + '    ' + body + '\n    return 91\n';
  writeFileSync(source, imports + provider + '\n' + code0);
  evaluate(stage2, ['build', '-O3', '-I', '.', source, '-o', file]);
  const r = spawnSync(file, [], { env: { PATH: '' }, timeout: 10000 });
  assert.ifError(r.error);
  assert.equal(r.status, 70, body + ': ' + r.stderr);
  assert.match(String(r.stderr), new RegExp('^tetra: fatal memory MEMRT' + code + ' [a-z_]+\\n$'));
}
console.log('Memory runtime: TLS, domains, ownership, V4 snapshots, seals, thread heaps and faults passed.');
