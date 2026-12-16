// A host that returns from a fatal trap must not resume the divide instruction.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { evaluate, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'wasm-traps-'));
const source = join(root, 'main.t4');
const diagnostic = 'tetra: fatal scalar INTEGER_DIVIDE_BY_ZERO\n';

function run(target, mode) {
  const r = spawnSync(stage2, ['run', '--target', target, mode, source], {
    env: { PATH: '', TMPDIR: root }, encoding: 'utf8', timeout: 5000,
  });
  assert.ifError(r.error);
  assert.equal(r.signal, null);
  assert.equal(r.status, 70, r.stderr);
  assert.equal(r.stderr, diagnostic);
  assert.equal(r.stdout, '');
}

function wasi(module) {
  const messages = [];
  const statuses = [];
  const { exports: app } = new WebAssembly.Instance(module, {
    wasi_snapshot_preview1: {
      fd_write(fd, vectors, count, written) {
        assert.equal(fd, 2);
        const memory = new DataView(app.memory.buffer);
        let total = 0;
        for (let i = 0; i < count; ++i) {
          const ptr = memory.getUint32(vectors + i * 8, true);
          const length = memory.getUint32(vectors + i * 8 + 4, true);
          const bytes = new Uint8Array(memory.buffer, ptr, length);
          messages.push(new TextDecoder('utf-8', { fatal: true }).decode(bytes));
          total += length;
        }
        memory.setUint32(written, total, true);
        return 0;
      },
      proc_exit(code) { statuses.push(code); },
    },
  });
  assert.throws(() => app._start(), WebAssembly.RuntimeError);
  assert.deepEqual(messages, [diagnostic]);
  assert.deepEqual(statuses, [70]);
}

async function web(stem, module) {
  const calls = [];
  const { exports: app } = new WebAssembly.Instance(module, {
    'tetra_web_v0.4.0': {
      console_log() { assert.fail('unexpected output'); },
      panic() { assert.fail('unexpected panic'); },
    },
    'tetra.runtime': { scalar_trap_v1(code) { calls.push(code); } },
  });
  assert.throws(() => app.tetra_main(), WebAssembly.RuntimeError);
  assert.deepEqual(calls, [1]);
  const loader = await import(pathToFileURL(stem + '.mjs'));
  const verifiedModuleBytes = readFileSync(stem + '.wasm');
  await assert.rejects(loader.runTetra(undefined, { verifiedModuleBytes }), {
    name: 'TetraScalarTrapV1', message: diagnostic, trapCode: 1,
    diagnosticUTF8: diagnostic, exitEquivalent: 70,
  });
}

for (const [label, ty, expression] of [
  ['rem', 'Int', '7 % zero()'], ['div', 'u64', '(7u64 / zero()) as Int'],
]) {
  const zero = ty === 'Int' ? '0' : '0u64';
  writeFileSync(source, [
    'func zero() -> ' + ty + ':', '    return ' + zero, '',
    'func main() -> Int:', '    return ' + expression, '',
  ].join('\n'));
  for (const mode of ['-O0', '-O3']) {
    for (const target of ['wasm32-wasi', 'wasm32-web']) {
      const stem = join(root, label + mode + '-' + target);
      evaluate(stage2, ['build', mode, '--target', target, source, '-o', stem + '.wasm']);
      const module = new WebAssembly.Module(readFileSync(stem + '.wasm'));
      if (target === 'wasm32-web') await web(stem, module);
      else wasi(module);
      run(target, mode);
    }
  }
}
console.log('WASI and browser scalar diagnostics, exits and post-call guards passed.');
