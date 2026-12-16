// Execute the same register constraints as the bootstrap compiler. No
// assembler, linker or executable may be selected through the user's PATH.
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { evaluate, stage0, stage2, work } from './cli.mjs';

const dir = mkdtempSync(join(work, 'asm-'));
const input = join(dir, 'main.t4');

function exercise(source, wide = false) {
  writeFileSync(input, source + '\n');
  for (const mode of ['-O0', '-O3']) {
    for (const compiler of [stage0, stage2]) {
      const file = join(dir, compiler === stage0 ? 'ref' : 'native');
      evaluate(compiler, ['build', mode, '-o', file, input]);
      evaluate(file, []);
      if (compiler === stage2) {
        const copy = join(dir, 'second');
        evaluate(compiler, ['build', mode, input, '-o', copy]);
        assert.deepEqual(readFileSync(file), readFileSync(copy));
      }
    }
    if (!wide) {
      const file = join(dir, 'compat');
      evaluate(stage2, ['build', '--target=linux-x86', mode, input, '-o', file]);
      if (existsSync('/proc/sys/abi/vsyscall32')) evaluate(file, []);
      else evaluate('qemu-i386', [file]);
    }
  }
}

exercise(`func main() -> Int:
    var answer: u32 = 0u32
    unsafe:
        asm("lea {1}, [{0} + 2]", in(reg) 40u32, out(reg) answer,
            options(nomem, nostack, preserves_flags, volatile))
    return (answer as Int) - 42`);

exercise(`func main() -> Int:
    var left = 0
    var right = 0
    unsafe:
        asm("xchg eax, edx",
            in("eax", 9), in("edx", 10),
            lateout("eax", left), lateout("edx", right),
            options(nomem, nostack, preserves_flags))
    return (left - 10) * 2 + right - 9`);

exercise(`func main() -> Int:
    var total: u64 = 0u64
    unsafe:
        asm("mov {2}, {0}; imul {2}, {1}", in("r10", 21u64), in("r12", 2u64),
            out("rbx", total), options(nomem, nostack))
    return (total as Int) - 42`, true);

exercise(`func main() -> Int:
    var first: u8 = 0u8
    var second: u16 = 0u16
    var third: u32 = 0u32
    unsafe:
        asm("mov {0:b}, 42; mov {1:w}, 300; mov {2:e}, 50000",
            out(reg, first), out(reg, second), out(reg, third))
    if first != 42u8 || second != 300u16 || third != 50000u32:
        return 1
    return 0`);

exercise(`func main() -> Int:
    var value: i32 = 0
    unsafe:
        asm("mov {1}, {0}; 1: sub {1}, 2; jnz 1b", in(reg) 50, out(reg) value,
            options(nomem, nostack))
    return value`);

exercise(`func main() -> Int uses alloc, mem:
    var data = core.make_u8(8)
    var before: u8 = 0u8
    unsafe:
        data[0] = 33
        asm("mov {1}, BYTE PTR [{0:r}]; add BYTE PTR [{0:r}], 9",
            in(reg, data.ptr), out(reg, before), options(nostack, volatile))
    if before != 33u8 || data[0] != 42u8:
        return 1
    return 0`);

// Check REX.W/R/B, the low half of an exchange and the implicit accumulator.
exercise(`func main() -> Int uses alloc, mem:
    var data = core.make_u8(8)
    let original = 0x1122334455667788u64
    var old = 0u64
    var failed = 0u64
    var matched = 0u64
    var result = 0u64
    unsafe:
        asm("mov [r9], r11", in("r9", data.ptr), in("r11", original),
            options(nostack, volatile, preserves_flags))
        asm("xchg [r9], r10d", in("r9", data.ptr), in("r10", 3u64),
            lateout("r10", old), options(nostack, volatile))
        asm("lock cmpxchg [r9], r8", in("r9", data.ptr), in("rax", original),
            in("r8", 7u64), lateout("rax", failed), options(nostack, volatile))
        asm("lock cmpxchg [r9], r8d", in("r9", data.ptr), in("rax", 3u64),
            in("r8", 9u64), lateout("rax", matched), options(nostack, volatile))
        asm("mov r11, [r9]", in("r9", data.ptr), out("r11", result),
            options(nostack, volatile))
    if old != 0x55667788u64 || failed != 0x1122334400000003u64:
        return 1
    if matched != 3u64 || result != 0x1122334400000009u64:
        return 2
    return 0`, true);

function reject(source, reason, ...flags) {
  writeFileSync(input, source + '\n');
  const out = join(dir, 'rejected');
  const detail = evaluate(stage2, ['build', ...flags, input, '-o', out], false);
  assert.match(detail, reason);
  assert.equal(existsSync(out), false);
}

const statement = args => `func main() -> Int:
    var value = 0u64
    unsafe:
        asm(${args})
    return 0`;

for (const [op, reason] of [
  ['mov rax, [rdi]', /nomem/],
  ['add rax, 1', /preserves_flags/],
  ['mov rdx, 1', /undeclared register/],
  ['ret', /changes control flow/],
  ['jmp rax', /cannot branch/],
  ['lea rax, [rsp]', /nostack/],
  ['.byte 0xc3', /assembler directives/],
  ['mov rax, [external_symbol]', /external symbols/],
  ['cpuid', /undeclared register/],
  ['xgetbv', /undeclared register/],
  ['mov rbp, rax', /nostack|stack or frame/],
  ['mov {1}, 42', /unknown asm operand/],
]) {
  reject(statement(`"${op}", out("rax", value), options(nomem, nostack, preserves_flags)`), reason);
}
for (const [args, reason] of [
  ['"nop", in("rax", 7), out("eax", value)', /overlapping/],
  ['"nop", out(reg) value, out(reg) value', /distinct mutable/],
  ['"nop", out(reg) _', /discarded/],
  ['"mov [r9], r8d", options(nomem)', /nomem/],
  ['"xchg [r9], r10d", out("rax", value)', /undeclared register/],
  ['"lock cmpxchg [r9], r8d"', /undeclared register/],
  ['"lock cmpxchg [r9], r8", out("rax", value), options(preserves_flags)', /preserves_flags/],
  ['"mov r8, [r9]; mov r10, 0", out("r8", value)', /undeclared register/],
  ['"nop", options(nostack, nostack)', /duplicate/],
  ['"nop", options(unknown)', /unknown/],
  ['"nop", clobber_abi("other")', /expected/],
  ['"mov rax, rsp", out("rsp", value)', /invalid asm register/],
  ['"mov rax, rsp", out("rax", value), options(nostack)', /nostack/],
  ['"nop", in(reg) "x"', /integer or raw pointer/],
  ['"jmp 1f + 1; 1: mov eax, 42", out("eax", value)', /instruction/],
]) reject(statement(args), reason);

const kernel = ['--target=x86_64-freestanding', '--emit=obj', '--code-model=kernel'];
for (const [args, reason] of [
  ['"pxor xmm0, xmm0"', /--no-sse/],
  ['"mov rax, rsp"', /cannot alias the stack/],
  ['"syscall", clobber_abi("C")', /userland system calls/],
]) {
  reject(`@export("entry")
func driver() -> void:
    unsafe:
        asm(${args})`, reason, ...kernel);
}

// The linker must resolve an actual call from a separately assembled section.
const client = join(dir, 'client.c');
writeFileSync(client, 'extern int from_asm(void); int main(void) { return from_asm() - 42; }\n');
const moduleSource = body => `module main

unsafe global_asm(${JSON.stringify(body)})
@export("answer")
func answer() -> i32:
    return 40
`;
const section = '.section .text.asm,"ax"\n.globl from_asm\nfrom_asm:\n';
const body = 'sub $8, %rsp\ncall answer\nadd $8, %rsp\nadd $2, %eax\nret\n';
writeFileSync(input, moduleSource(section + body));
for (const [name, compiler] of [['bootstrap', stage0], ['native', stage2]]) {
  const object = join(dir, name + '.o');
  const exe = join(dir, name + '-client');
  evaluate(compiler, ['build', ...kernel, '-o', object, input]);
  assert.match(evaluate('readelf', ['-r', object]), /R_X86_64_PLT32.*answer/);
  evaluate('cc', ['-no-pie', '-Wl,-z,noexecstack', client, object, '-o', exe]);
  evaluate(exe, []);
}
writeFileSync(input, moduleSource('.text\n.globl _start\n_start:\ncall answer\nhlt\n'));
for (const arch of ['x86_64', 'i386']) {
  const output = join(dir, arch);
  const target = '--target=' + arch + '-freestanding';
  evaluate(stage2, ['build', target, '--emit=obj', input, '-o', output]);
  assert.match(evaluate('readelf', ['-rs', output]), /R_(386_PC|X86_64_PLT)32.*answer/);
  evaluate(stage2, ['build', target, input, '-o', output]);
  const info = evaluate('readelf', ['-hs', output]);
  assert.match(info, /Type:\s+EXEC/);
  const address = info.match(/Entry point address:\s+0x([a-f0-9]+)/)[1];
  assert.match(info, new RegExp('0*' + address + '\\s+0\\s+NOTYPE.*_start'));
}
for (const [source, reason] of [
  ['.include "untrusted"', /cannot include/],
  ['.INCBIN "untrusted"', /cannot include/],
  ['.text\npxor %xmm0, %xmm0', /--no-sse/],
  ['.text\nsyscall', /userland system calls/],
  ['.text\nmov %rax, -8(%rsp)', /--no-red-zone/],
]) reject(moduleSource(source), reason, ...kernel);
reject(moduleSource('.text\nnop'), /freestanding/);
