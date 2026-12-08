# Call C code and link objects

Declare foreign functions in an `extern "C"` block. Use exact-width types for wire or kernel data.
Use C types such as `c_int` for C parameters whose type is defined by the target ABI.
Use `repr(C)` for shared structs. Use `repr(C, packed)` only if the protocol specifies packed
fields. Do not take an aligned reference to an unaligned field.

```tetra
extern "C":
    func getpid() -> c_int

func main() -> Int
uses io, link:
    unsafe:
        if getpid() > 0:
            return 0
    return 1
```

Build system-linked programs with `tetra build --linker cc main.t4`. Add `-l NAME` for
each shared library and `-L DIRECTORY` when it is outside the system search path.
Place source declarations and library headers next to each other for ABI review.
Check the result with `readelf -h -d` on Linux.

Use `--emit obj` for a native object to link with another build system. Mark functions that
the other system calls with `@export("name")`. Inspect the object with `readelf -s -r`.
For an example, the Linux driver uses kbuild to link a C kernel adapter with a Tetra object.

The system linker and the authenticated Tetra runtime are separate build routes. If a library
needs the system linker, keep it behind a narrow API or a process boundary. Do not bypass a
runtime-object trust error.
