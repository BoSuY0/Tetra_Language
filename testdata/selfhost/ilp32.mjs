import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage2, work } from './cli.mjs';
import {
  emptySlots, filledSlots,
  asyncCopies, boxes, cells, destructors, detach, escapedBytes, fields, indirectError, installed,
  invalidExtent, pending, rawBytes, rebinding, rebindViews, repeatedBytes, returns, rotations,
  snapshots, temporary,
} from './lifetime_cases.mjs';

const dir = mkdtempSync(join(work, 'ilp32-'));
const test = file => 'testdata/selfhost/' + file + '.t4';
const i386 = 'linux-x86';
const x32 = 'linux-x32';
const emulator = ['qemu-i386-static', 'qemu-i386'].find(name =>
  spawnSync(name, ['--version'], { encoding: 'utf8' }).status === 0);
const direct = existsSync('/proc/sys/abi/vsyscall32');
const build = (source, target, emit = 'exe', ...flags) => {
  const out = join(dir, target + '-' + source.split('/').at(-1) + '-' + emit);
  evaluate(stage2, ['build', '--target', target, '--emit=' + emit, '-I', '.', '-O3',
    ...flags, source, '-o', out]);
  return out;
};
const run = (exe, input, status = 0, emulate = !direct) => {
  const tool = emulate ? emulator : exe;
  const args = emulate ? [exe] : [];
  assert.ok(tool, 'a 32-bit kernel compatibility layer or qemu-i386 is required');
  const r = spawnSync(tool, args, { input, encoding: 'utf8', timeout: 6000 });
  assert.ifError(r.error);
  assert.equal(r.signal, null, exe);
  assert.equal(r.status, status, exe + ' ' + r.stderr);
  return r.stdout.trim();
};

const aliases = join(dir, 'aliases.t4');
writeFileSync(aliases, `func count(n: size_t, delta: ssize_t) -> native_uint:
    let total: c_ulong = n + delta
    return total
func main() -> Int:
    let a: rawptr = 0
    let b: nullable_ptr = 0
    let offset: c_long = -2
    let result: native_int = count(44, offset)
    if result != 42 || sizeof(ref) != 4usize || sizeof(native_uint) != 4usize:
        return 1
    if sizeof(rawptr) != 4usize || sizeof(nullable_ptr) != 4usize:
        return 2
    return 0
`);
for (const [target, machine, entry] of [[i386, 3, 0x8048094], [x32, 62, 0x400094]]) {
  const aliasExe = build(aliases, target);
  if (target === i386) assert.equal(run(aliasExe), '');
  const output = build('examples/cli/smoke/basic/hello.tetra', target);
  const image = readFileSync(output);
  assert.equal(image.readUInt32LE(0), 0x464c457f);
  assert.equal(image[4], 1);
  assert.equal(image.readUInt16LE(18), machine);
  assert.equal(image.readUInt32LE(24), entry);
  if (target === x32) {
    assert.ok(image.includes(Buffer.from('b8010000400f05', 'hex')));
    assert.ok(image.includes(Buffer.from('b83c0000400f05', 'hex')));
  } else {
    assert.equal(run(output), 'Hello from Tetra!');
    if (emulator && direct) assert.equal(run(output, '', 0, true), 'Hello from Tetra!');
  }
  const unit = readFileSync(build(test('object_math'), target, 'tobj'));
  assert.equal(unit.subarray(0, 4).toString(), 'TOBJ');
  assert.equal(unit.subarray(7, 7 + unit.readUInt16LE(5)).toString(), target);
  const obj = build(test('ilp32'), target, 'obj');
  assert.equal(readFileSync(obj).readUInt16LE(18), machine);
  const sections = evaluate('readelf', ['-rWsS', obj]);
  assert.match(sections, /advance_counter/);
  assert.match(sections, /scale_value/);
  assert.match(sections, target === i386 ? /R_386_PC32/ : /R_X86_64_PC32/);
}

if (direct) {
  const actor = name => build('examples/actors/distributed/' + name + '.tetra', i386);
  evaluate('python3', ['-B', 'testdata/selfhost/actor_packets.py',
    actor('sender'), actor('receiver')]);
}

const bare = 'i386-freestanding';
const entry = test('bare_entry');
const kernel = build(entry, bare, 'obj');
// Pin the distance from .text to .bss for both output formats.
const script = ['--linker-script', 'testdata/selfhost/ilp32.ld'];
const flat = build(entry, bare, 'bin', ...script);
const exe = build(entry, bare, 'exe', ...script);
assert.equal(readFileSync(exe).readUInt16LE(16), 2);
assert.ok(readFileSync(flat).length > 64);
assert.ok(readFileSync(exe).includes(readFileSync(flat)));
const lib = build(test('ilp32'), i386, 'staticlib');
const client = join(dir, 'client.o');
evaluate('clang', ['--target=i386-linux-gnu', '-ffreestanding', '-fno-pic', '-fno-stack-protector',
  '-O2', '-c', 'testdata/selfhost/ilp32.c', '-o', client]);
const linked = join(dir, 'client');
evaluate('ld.lld', ['-m', 'elf_i386', '-static', client, lib, kernel, '-o', linked]);
run(linked);

for (const file of ['integers', 'portable_values', 'dynamic_islands', 'island_pages',
  'initialization', 'outcomes', 'closures', 'copied_message', 'actors', 'raw_slices',
  'heap_workers', 'heap_lifetime', 'heap_nested', 'heap_iteration', 'columns', 'storage',
  'copy_into', 'callable_globals', 'atomic_heap', 'nested_try', 'vectors', 'frame_views']) {
  run(build(test(file), i386));
}
run(build(test('frame_view_bounds'), i386), '', 70);
for (const file of ['raw_bounds', 'raw_indirect_bounds', 'raw_slice_bounds', 'atomic_alignment',
  'atomic_bounds', 'island_bounds', 'task_contract']) run(build(test(file), i386), '', 70);
run(build(test('task_groups'), i386, 'exe', '--deterministic-clock', '--actor-limit', '2'));
run(build('examples/cli/numerics/scalar_arithmetic.tetra', i386));
run(build('examples/cli/stdlib/owned_vector.tetra', i386));
const concat = join(dir, 'concat.t4');
writeFileSync(concat, String.raw`func tail() -> String uses alloc, mem:
    return "🦊".copy()

func main() -> Int uses alloc, mem:
    let head = "T".copy()
    let text = head + "\x00" + tail()
    if text != "T\x00🦊" || head.len != 1:
        return 1
    return 0
`);
run(build(concat, i386));
const nested = join(dir, 'nested.t4');
writeFileSync(nested, `func main() -> Int uses alloc, mem:
    var outer = core.collection_new<[]String>(1)
    var inner = core.collection_new<String>(2)
    inner[0] = "word".copy()
    outer[0] = inner
    var taken = outer[0]
    let word = taken[0]
    taken[1] = word
    taken[0] = "other".copy()
    if taken[1] != "word" || taken[0] != "other":
        return 1
    outer[0] = taken
    return outer[0][1].len - 4
`);
run(build(nested, i386));
for (const [cases, status] of [[emptySlots, 70], [filledSlots, 0]]) {
  for (const text of cases) {
    const source = join(dir, 'ranges.t4');
    writeFileSync(source, text);
    run(build(source, i386), '', status);
  }
}
const invalidView = join(dir, 'invalid-extent.t4');
writeFileSync(invalidView, invalidExtent);
run(build(invalidView, i386), '', 70);
const managed = {
  asyncCopies, boxes, cells, destructors, detach, escapedBytes, fields, indirectError, installed,
  pending,
  rawBytes, rebinding, rebindViews, repeatedBytes, returns, rotations, snapshots, temporary,
};
for (const [name, text] of Object.entries(managed)) {
  const source = join(dir, name + '.t4');
  writeFileSync(source, text);
  run(build(source, i386));
}
run(build('examples/cli/memory/raw/mmio_smoke.tetra', i386), '', 123);
run(build('examples/cli/core/platform/core_net_smoke.tetra', i386), '', 42);
run(build(test('descriptor'), i386), 'x');
assert.equal(run(build(test('transfer'), i386), 'Tetra'), 'Te');
assert.equal(run(build(test('spans'), i386)), 'bounded buffers');
console.log('ILP32: i386 execution, raw ranges, workers, C ABI and x32 ELF inspection passed');
