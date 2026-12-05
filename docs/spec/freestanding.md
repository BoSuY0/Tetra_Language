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
