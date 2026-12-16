import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'code-models-'));
const source = 'testdata/selfhost/code_models.t4';
const ring = 'examples/drivers/tetra-linux-drv/module/ring.t4';
const target = ['--target', 'x86_64-freestanding'];
const thunk = '--kernel-return-thunk';
const client = join(dir, 'client.o');
const script = join(dir, 'far.ld');
evaluate('clang', ['-fno-pic', '-mcmodel=large', '-O2', '-ffreestanding', '-fno-stack-protector',
  '-c', 'testdata/selfhost/code_models.c', '-o', client]);
// Force both an external call and BSS references outside the signed 32-bit range.
writeFileSync(script, `ENTRY(_start)
PHDRS { text PT_LOAD FLAGS(5); far PT_LOAD FLAGS(5); data PT_LOAD FLAGS(6); }
SECTIONS {
  .text 0x400000 : { *(.text*) *(.ltext*) *(.rodata*) *(.lrodata*) } :text
  .foreign 0x100000000 : AT(0x410000) { *(.foreign) } :far
  .bss 0x120000000 : AT(0x420000) { *(.bss*) *(.lbss*) } :data
}
`);

function object(name, file, options) {
  const obj = join(dir, name + '.o');
  evaluate(stage2, ['build', ...target, '--emit', 'obj', ...options, file, '-o', obj]);
  const table = evaluate('readelf', ['-Wr', obj]);
  const code = evaluate('objdump', ['-d', obj]);
  assert.doesNotMatch(code, /\b[xyz]mm\d+/);
  if (options.includes(thunk)) {
    if (file === ring) {
      const symbols = evaluate('readelf', ['-Ws', obj]);
      assert.equal((symbols.match(/FUNC\s+LOCAL\s+DEFAULT\s+1 tetra_body_\d+/g) || []).length, 5);
    }
    assert.match(table, /R_X86_64_PLT32.*__x86_return_thunk - 4/);
    assert.doesNotMatch(code, /\bretq?\b/);
  } else {
    assert.doesNotMatch(table, /__x86_return_thunk/);
    assert.match(code, /\bretq?\b/);
  }
  if (file === source) {
    if (options.includes('large')) {
      for (const symbol of ['.bss', 'delta', 'project']) {
        assert.match(table, new RegExp('R_X86_64_64.*' + symbol));
      }
    } else {
      assert.match(table, /R_X86_64_PLT32.*project/);
      assert.match(table, /R_X86_64_PC32.*\.bss/);
      if (options.includes(thunk)) assert.match(table, /R_X86_64_PC32.*delta/);
    }
  }
  return obj;
}

for (const model of ['small', 'kernel', 'large']) {
  const exe = join(dir, 'run-' + model);
  const options = ['--code-model', model, '--no-red-zone'];
  if (model === 'kernel') options.push(thunk);
  const api = object(model, source, options);
  const driver = object(model + '-driver', ring, options);
  const extra = model === 'large' ? ['-T', script] : [];
  evaluate('ld.lld', ['-static', ...extra, client, driver, api, '-o', exe]);
  evaluate(exe, []);
}

const input = join(dir, 'entry.t4');
const image = join(dir, 'kernel');
writeFileSync(input, '@export("kernel_main")\nfunc enter() -> Int:\n    return 42\n');
evaluate(stage2, ['build', ...target, '--code-model=kernel', input, '-o', image]);
assert.equal(readFileSync(image).readBigUInt64LE(24), 0xffffffff80000000n);
const bad = image + '.bad';
for (const args of [['--code-model=kernel'], [...target, '--code-model=unknown'],
  [...target, '--emit=obj', thunk], [...target, '--code-model=kernel', thunk],
  ['--target=i386-freestanding', '--code-model=large']]) {
  assert.match(evaluate(stage2, ['build', ...args, input, '-o', bad], false), /code-model/);
  assert.ok(!existsSync(bad));
}
console.log('Freestanding ELF: kernel, small, >4 GiB large and Linux ring calls passed.');
