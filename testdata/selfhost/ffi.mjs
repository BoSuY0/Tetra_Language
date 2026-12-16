// Feed the native compiler's artifacts to the platform linkers. The compiler
// runs with an empty PATH; C compilers are only used for independent clients.
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'ffi-'));
const native = (...args) => evaluate(stage2, args);
// All volatile accesses point into the same local allocation. No hardware or
// elevated privilege is needed to check their width, order and permissions.
const access = join(dir, 'access.t4');
const devices = `func main() -> Int uses alloc, mem, mmio:
    unsafe:
        var data = core.make_u8(16)
        let p = data.ptr as usize
        core.mmio_write_u8(p as *mut u8, 1u8)
        core.mmio_write_u16((p + 2usize) as *mut u16, 513u16)
        core.memory_barrier_write()
        core.mmio_write_u32(p + 4usize, 42u32)
        core.memory_barrier_full()
        core.volatile_write<u8>(p as *mut u8, 23u8)
        core.compiler_fence()
        let value = core.mmio_read_u32((p + 4usize) as *const u32)
        core.memory_barrier_read()
        core.cpu_relax()
        if core.mmio_read_u16(p + 2usize) != 513u16:
            return 1
        if core.volatile_read<u8>(p as *const u8) != 23u8:
            return 2
        return (value as Int) - 42
`;
writeFileSync(access, devices);
for (const opt of ['-O0', '-O3']) {
  const exe = join(dir, 'access');
  native('build', opt, '-o', exe, access);
  evaluate(exe, []);
  const data = readFileSync(exe);
  for (const code of [0xe8, 0xf8, 0xf0]) assert.ok(data.includes(Buffer.from([0x0f, 0xae, code])));
}
for (const [change, reason] of [
  [devices.replace('mem, mmio', 'mem'), /missing uses effect/],
  [devices.replace('as *mut u8', 'as *const u8'), /mutable|type mismatch/],
  [devices.replace('as *mut u16', 'as *mut u32'), /type mismatch/],
  [devices.replace('513u16)', '513u32)'), /type mismatch/],
  ['func main() -> Int:\n    core.cpu_relax()\n    return 0\n', /requires unsafe/],
  ['func main() -> Int:\n    core.memory_barrier_read()\n    return 0\n', /requires unsafe/],
]) {
  writeFileSync(access, change);
  assert.match(evaluate(stage2, ['check', access], false), reason);
}
writeFileSync(access, `func main() -> Int uses mmio:
    unsafe:
        return core.volatile_read<u64>(0usize as *const u64) as Int
`);
assert.match(evaluate(stage2, ['build', '--target=linux-x86', access,
  '-o', join(dir, 'too-wide')], false), /64-bit/);
const sample = 'examples/cli/ffi/c_boundary.tetra';
const callback = 'examples/cli/ffi/callback_library.tetra';
const probe = 'compiler/testdata/ffi/abi_values.tetra';
const client = 'compiler/testdata/ffi/library_client.c';
const compile = (input, name, emit, target = 'linux-x64', ...flags) => {
  const path = join(dir, name);
  native('build', '-O3', '--target', target, '--emit=' + emit, ...flags, input, '-o', path);
  return path;
};

for (const [type, args] of [[3, []], [2, ['--no-pie']]]) {
  const exe = compile(sample, 'app-' + type, 'exe', 'linux-x64', ...args);
  assert.equal(readFileSync(exe).readUInt16LE(16), type);
  evaluate(exe, []);
  const system = compile('examples/cli/ffi/system_libraries.tetra', 'dynamic-' + type,
    'exe', 'linux-x64', '-lm', '-lc', '-lsqlite3', ...args);
  assert.equal(readFileSync(system).readUInt16LE(16), type);
  evaluate(system, []);
}

for (const [emit, ext] of [['obj', 'o'], ['staticlib', 'a'], ['sharedlib', 'so']]) {
  for (const [input, consumer] of [
    [sample, client],
    [callback, 'examples/cli/ffi/callback_client.c'],
    [probe, 'compiler/testdata/ffi/abi_values.c'],
  ]) {
    const stem = input.split('/').pop().split('.')[0] + '-' + ext;
    const lib = compile(input, stem + '.' + ext, emit);
    const copy = compile(input, stem + '-copy.' + ext, emit);
    assert.deepEqual(readFileSync(lib), readFileSync(copy));
    const exe = join(dir, stem + '.client');
    evaluate('cc', ['-O2', '-Wl,-z,noexecstack', '-o', exe, consumer, lib]);
    evaluate(exe, []);
  }
}

// Explicit native linker inputs use the platform tool requested on the CLI.
// Verify that external scalar loads, stores and address-taking agree with C.
const bias = join(dir, 'probe with spaces.o');
evaluate('cc', ['-O2', '-fPIC', '-c', 'compiler/testdata/ffi/system_link.c', '-o', bias]);
evaluate('ar', ['rcs', join(dir, 'libprobe.a'), bias]);
const system = 'compiler/testdata/ffi/system_link.tetra';
// Do not return success for an executable the dynamic loader cannot start.
// An extern declaration or an unrelated library is not a definition.
for (const [input, args] of [
  [system, []],
  [system, ['-lc']],
  ['examples/cli/ffi/system_libraries.tetra', ['-lc', '-lm']],
  ['examples/cli/platforms/windows_native.t4', ['-I', '.']],
]) {
  const path = join(dir, 'unresolved');
  assert.match(evaluate(stage2, ['build', '-O3', ...args, input, '-o', path], false),
    /unresolved C symbol/);
  assert.ok(!existsSync(path));
}
for (const [driver, args] of [
  ['cc', ['--link-obj', bias]],
  ['lld', ['--linker=lld', '-L' + dir, '-lprobe']],
  ['ld', ['--linker', 'ld', '--nostdlib', '--link-obj=' + bias,
    '--linker-script=compiler/testdata/ffi/native_section.ld']],
]) {
  const exe = compile(system, 'linked-' + driver, 'exe', 'linux-x64', ...args);
  evaluate(exe, []);
  if (driver === 'ld') assert.match(evaluate('readelf', ['-WS', exe]), /\.probe\b/);
}
const invalid = join(dir, 'rejected');
for (const args of [
  ['--linker=cc', '--link-obj', bias, '--link-obj', bias],
  ['--linker=internal', '--link-obj', bias],
  ['--linker=ld', '--link-obj', dir],
  ['--linker=cc', '--link-obj', join(dir, 'absent')],
  ['--linker=lld', '--link-obj', bias, '-lmissing_tetra_test_library'],
]) {
  evaluate(stage2, ['build', system, '-o', invalid, ...args], false);
  assert.ok(!existsSync(invalid));
}

const object = join(dir, 'c_boundary-o.o');
const elf = evaluate('readelf', ['-rWsS', object]);
for (const token of ['.note.GNU-stack', '.rela.text', 'R_X86_64_PC32', 'tetra_rotate_pair']) {
  assert.ok(elf.includes(token), token);
}
const win = 'windows-x64';
const mac = 'macos-x64';
const symbol = 'tetra_rotate_pair';
for (const target of [win, mac]) {
  const raw = compile(sample, target + '.obj', 'obj', target);
  const dump = evaluate('llvm-objdump', ['-rt', raw]);
  assert.ok(dump.includes(symbol));
  assert.ok(dump.includes(target === win ? 'IMAGE_REL_AMD64_REL32' : 'X86_64_RELOC_SIGNED'));
  const archive = compile(sample, target + '.lib', 'staticlib', target);
  assert.ok(evaluate('llvm-nm', ['--print-armap', archive]).includes(symbol + ' in module.'));
}
const dylib = compile(sample, 'libtest.dylib', 'sharedlib', mac);
const darwin = evaluate('llvm-objdump', ['--macho', '--exports-trie', dylib]);
assert.ok(darwin.includes('_' + symbol));
evaluate('ld64.lld', ['-dylib', '-arch', 'x86_64', '-platform_version', 'macos', '11', '11',
  '-u', '_' + symbol, '-o', join(dir, 'from-member.dylib'), join(dir, mac + '.lib')]);
const dll = compile(sample, 'tetra.dll', 'sharedlib', win);
assert.ok(evaluate('llvm-readobj', ['--coff-exports', dll]).includes('Name: ' + symbol));

// Build freestanding C clients with no Windows SDK or C runtime. Wine executes
// these in the same disposable prefix as the other native Windows programs.
if (process.env.TETRA_SELFHOST_WINE === '1') {
  const flags = ['--target=x86_64-pc-windows-msvc', '-ffreestanding', '-O2', '-c'];
  const constants = join(dir, 'float.c');
  writeFileSync(constants, 'int _fltused;\n');
  const constantObject = join(dir, 'float.obj');
  evaluate('clang', [...flags, constants, '-o', constantObject]);
  const link = (src, name, library) => {
    const file = join(dir, name + '.obj');
    evaluate('clang', [...flags, src, '-o', file]);
    evaluate('lld-link', ['/nologo', '/subsystem:console', '/nodefaultlib', '/entry:main',
      '/out:' + join(work, name + '.exe'), file, constantObject, library]);
  };
  link(client, 'win-archive', join(dir, win + '.lib'));
  const abi = compile(probe, 'probe.obj', 'obj', win);
  link('compiler/testdata/ffi/abi_values.c', 'win-varargs', abi);
  const def = join(dir, 'tetra.def');
  const imports = join(dir, 'imports.lib');
  writeFileSync(def, 'LIBRARY tetra.dll\nEXPORTS\ntetra_rotate_pair\ntetra_update_packet\n');
  evaluate('llvm-dlltool', ['-m', 'i386:x86-64', '-d', def, '-l', imports]);
  writeFileSync(join(work, 'tetra.dll'), readFileSync(dll), { flag: 'wx' });
  link(client, 'win-shared', imports);
}

for (const [name, source, pattern] of [
  ['duplicate', '@export("abc")\nfunc a() -> Int:\n    return 1\n' +
    '@export("abc")\nfunc b() -> Int:\n    return 2\n', /duplicate native export/],
  ['invalid', '@export("bad")\nfunc b(s: String) -> Int:\n    return s.len\n',
    /unsupported C export/],
  ['unsafe', 'extern "C":\n    static count: i32\nfunc main() -> Int:\n    return count\n',
    /unsafe x64/],
  ['empty', 'extern "C":\n    func invalid(...) -> Int\n', /fixed parameter/],
]) {
  const path = join(dir, name + '.t4');
  writeFileSync(path, source);
  const out = path + '.o';
  assert.match(evaluate(stage2, ['build', '--emit=obj', path, '-o', out], false), pattern);
  assert.ok(!existsSync(out));
}
console.log('Native C ABI: relocatable objects, libraries, callbacks, varargs and PIE passed');
