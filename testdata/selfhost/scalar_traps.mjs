// Exercise fatal integer operations through both a Tetra entry point and a C ABI
// caller. A literal zero alone would not cover the generated divisor check.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const root = mkdtempSync(join(work, 'scalar-traps-'));
const path = file => join(root, file);
const source = path('main.t4');
const diagnostic = 'tetra: fatal scalar INTEGER_DIVIDE_BY_ZERO\n';
const windows = 'windows-x64';
const intel = 'macos-x64';
const hosted = ['linux-x64', 'linux-x86', 'linux-x32', 'linux-arm64',
  intel, 'macos-arm64', windows];
let index = 0;
function build(target, opt, emit = 'exe') {
  const out = path(target + '-' + ++index + (target === windows ? '.exe' : ''));
  evaluate(stage2, ['build', opt, '--emit=' + emit, '--target', target, '-o', out, source]);
  const bytes = readFileSync(out);
  assert(bytes.includes(diagnostic), target);
  return out;
}

function run(exe, emulator) {
  const command = emulator || exe;
  const r = spawnSync(command, emulator ? [exe] : [], {
    env: { PATH: process.env.PATH }, timeout: 8000, encoding: 'utf8',
  });
  assert.ifError(r.error);
  assert.equal(r.signal, null, exe);
  assert.equal(r.status, 70, exe + ': ' + r.stderr);
  assert.equal(r.stderr, diagnostic);
  assert.equal(r.stdout, '');
}

const routine = 'func divide(n: Int) -> Int:\n    return 6 / n\n';
const entry = 'func main() -> Int:\n    return divide(0)\n';
const remainder = 'func zero() -> Int:\n    return 0\n\n' +
  'func main() -> Int:\n    return 7 % zero()\n';
const cross = process.env.TETRA_SELFHOST_CROSS === '1';
const i386 = existsSync('/proc/sys/abi/vsyscall32') ? null : ['qemu-i386-static', 'qemu-i386']
  .find(name => spawnSync(name, ['--version']).status === 0);
const arm = process.env.TETRA_QEMU_LINUX_ARM64 || 'qemu-aarch64';
for (const program of [remainder, routine + '\n' + entry]) {
  writeFileSync(source, program);
  for (const opt of ['-O0', '-O3']) {
    for (const target of hosted) {
      const app = build(target, opt);
      if (target === 'linux-x64') run(app);
      if (cross && target === 'linux-x86') run(app, i386);
      if (cross && target === 'linux-arm64') run(app, arm);
      if (target === windows) {
        const names = evaluate('llvm-readobj', ['--coff-imports', app]);
        for (const key of ['GetStdHandle', 'ExitProcess', 'WriteFile']) assert(names.includes(key));
        if (program === remainder && opt === '-O3' && process.env.TETRA_SELFHOST_WINE === '1') {
          writeFileSync(join(work, 'scalar-trap.exe'), readFileSync(app), {flag: 'wx'});
        }
      }
    }
  }
}

writeFileSync(source, 'func main() -> Int:\n    return 0\n');
const plain = path('plain');
evaluate(stage2, ['build', '-O3', source, '-o', plain]);
assert(!readFileSync(plain).includes(diagnostic));

const client = path('client.c');
writeFileSync(client, 'int tetra_divide(int);\nint main(void) { return tetra_divide(0); }\n');
writeFileSync(source, '@export("tetra_divide")\n' + routine);
for (const kind of ['obj', 'staticlib', 'sharedlib']) {
  const obj = build('linux-x64', '-O3', kind);
  const app = path(kind + '-client');
  evaluate('clang', [client, obj, '-o', app]);
  run(app);
}
const archive = build(windows, '-O3', 'staticlib');
const symbols = evaluate('llvm-nm', ['-u', archive]);
const imports = ['GetStdHandle', 'WriteFile', 'ExitProcess'];
for (const key of imports) assert(symbols.includes(key));
const mac = build(intel, '-O3', 'obj');
const undefinedNames = evaluate('llvm-nm', ['-u', mac]).split('\n').map(s => s.trim());
assert.deepEqual(undefinedNames.sort(), ['_exit', '_write']);
if (process.env.TETRA_SELFHOST_WINE === '1') {
  const def = path('kernel32.def');
  const kernel = path('kernel32.lib');
  writeFileSync(def, ['LIBRARY kernel32.dll', 'EXPORTS', ...imports, ''].join('\n'));
  evaluate('llvm-dlltool', ['-m', 'i386:x86-64', '-d', def, '-l', kernel]);
  const obj = path('client.obj');
  evaluate('clang', ['--target=x86_64-pc-windows-msvc', '-ffreestanding', '-c', client, '-o', obj]);
  evaluate('lld-link', ['/nologo', '/subsystem:console', '/nodefaultlib', '/entry:main',
    '/out:' + join(work, 'scalar-client.exe'), obj, archive, kernel]);
}
console.log('Scalar provider selection, fatal exits and C entry points passed.');
