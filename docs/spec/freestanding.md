# Freestanding builds

For microcontrollers see [the guide](../guides/microcontrollers.md). The rest of this page
describes x86.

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
func answer() -> u32:
    var value: u32 = 0u32
    unsafe:
        asm("lea {1}, [{0} + 2]", in(reg) 40u32, out(reg) value,
            options(nomem, nostack, preserves_flags, volatile))
    return value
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

Each volatile access uses one instruction at the selected width. `linux-x86`
moves 64 bits with the x87 unit. `i386-freestanding` rejects 64-bit accesses
instead of dividing them into two operations.
Use `core.memory_barrier_read()`, `core.memory_barrier_write()`, or
`core.memory_barrier_full()` for x86 hardware fences. `core.compiler_fence()`
orders compiler operations without emitting an instruction. `core.cpu_relax()`
uses `pause`. The caller must arrange the hardware memory mapping and alignment.

## Driver symbols and interrupt handlers

`@section("name")` places a function or global in an ELF section.
`@align(N)` sets a power-of-two alignment in bytes. `@used` retains the
section at link time, and `@weak` declares a replaceable ELF symbol.
`@no_mangle` publishes the declaration name. `@link_name("name")` supplies
an explicit link name. A published function takes its arguments and gives its
result as C does, in a relocatable object and in a linked image.
`@cold` groups code in `.text.unlikely`.
`@inline(never)` blocks inlining. `@inline(always)` requires the inliner to
expand each direct Tetra call; the build reports a call it cannot expand.

A `@naked` function has one operand-free `asm` statement. Its author owns
registers, the stack, and return control. Use `global_asm` if the routine
needs assembly relocations.

A freestanding x86-64 `@interrupt` function returns `void` and takes a
`*const InterruptStackFrame`. Declare the frame as five consecutive `u64`
fields: instruction pointer, code segment, flags, stack pointer, and stack
segment. Add a second `u64` parameter only for a vector that pushes an error
code. Use `noalloc noblock realtime`. The compiler saves the integer registers
and returns with `iretq`. Install the exported symbol in the interrupt table;
do not call it as a function.

## Driver smoke test

Bootstrap the compiler, then run `bash scripts/tests/driver-qemu-smoke.sh`.
The test needs x86-64 QEMU, GNU as, GRUB's x86-64 EFI tools, OVMF, and mtools.
For the Linux guest, it also needs kmod, cpio, a static C toolchain, and a
kernel image that matches a prepared kbuild tree and accepts unsigned modules.
Set `TETRA_DRIVER_KDIR` and `TETRA_DRIVER_KERNEL` if these files are outside
the running kernel's module directory. Set `TETRA_DRIVER_OVMF_CODE` and
`TETRA_DRIVER_OVMF_VARS` when the firmware is outside the default locations.

Use `--bare-only` or `--linux-only` to run one guest. With
`TETRA_DRIVER_KEEP_LOGS=1`, the test prints the location of the serial and
kbuild logs under `.cache/`. The test does not load a module on the host.
