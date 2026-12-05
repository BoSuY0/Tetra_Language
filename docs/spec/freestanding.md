# Freestanding x86 builds

Use `--target x86_64-freestanding` for ELF64. Use `--target i386-freestanding`
for ELF32. On the corresponding Linux target, `--freestanding` and `--no-std`
select the same mode. A freestanding build does not supply a startup routine,
heap, or system-call runtime. Set up the stack before calling a Tetra function.
An exported `kernel_main` can be called from a boot routine. The default
link looks for `_start`, then uses an exported `kernel_main` if there is no
separate boot object.

Use `--emit obj` to build a relocatable object. Use `--emit exe` to link a
static ELF image with GNU ld or `--linker=lld`. Pass `--link-obj` for a boot
object and `--linker-script` to set section addresses and the entry symbol.
Use `--emit bin` to write the linked bytes without ELF headers or entry
metadata. The boot routine must initialize any zero-fill sections when the
image format does not carry them.

Compiler checks that cannot continue, such as a check for integer division by
zero, raise an invalid-opcode exception. The boot environment owns its handler.

The x86-64 small model uses PC-relative symbol references. The kernel model
also uses PC-relative references and places the default linked image in the
negative 2 GiB of the address space. The large model uses 64-bit absolute
addresses for calls and symbol addresses across sections. Freestanding
code never uses the stack red zone. `--no-sse` (also `--soft-float`) rejects
floating-point and vector instructions. The kernel model sets this restriction
automatically.

## Inline and module assembly

`asm` is a statement inside an `unsafe` block. Use Intel syntax. An input
uses `in(reg) value` or a named register such as `in("rax") value`. An output
uses `out(reg) local` on a mutable local. A fixed output can use `_` to
discard its value. `lateout` permits reuse of an input register after the
template has finished reading its inputs. Numbered placeholders count
only operands. For example:

```tetra
var answer: u32 = 0u32
unsafe:
    asm("lea {1}, [{0} + 2]", in(reg) 40u32, out(reg) answer,
        options(nomem, nostack, preserves_flags, volatile))
```

`clobber_abi("C")` declares the volatile integer registers of the C ABI.
Each assembly statement stays ordered with memory operations. `nomem`,
`nostack`, and `preserves_flags` restrict the template; they do not restrict
the code that moves operands between Tetra and registers.

Use a module-level `unsafe global_asm("...")` declaration for boot code
and standalone routines. It uses GNU assembler syntax and can define
ELF sections and symbols. This form needs a freestanding target. Both
forms use GNU `as` from the build host.

## Device access

Use `core.volatile_read<T>` and `core.volatile_write<T>` with a raw pointer
to a scalar. Writes require a mutable pointer. The `core.mmio_read_u8`,
`core.mmio_read_u16`, `core.mmio_read_u32`, and `core.mmio_read_u64` functions
and their write counterparts also accept a device address as `usize`.
These calls and the `core.port_in_*` and `core.port_out_*` functions require
an `unsafe` block and `uses mmio`. Port numbers have type `u16`; port values
have type `u8`, `u16`, or `u32`.

Each volatile access uses one instruction at the selected width. The i386
target rejects 64-bit accesses instead of dividing them into two operations.
Use `core.memory_barrier_read()`, `core.memory_barrier_write()`, or
`core.memory_barrier_full()` for x86 hardware fences. `core.compiler_fence()`
orders compiler operations without emitting an instruction. `core.cpu_relax()`
uses `pause`. The caller must arrange the hardware memory mapping and alignment.
