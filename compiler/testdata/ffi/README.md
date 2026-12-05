# C interop fixtures

The tests in `compiler/tests/ffi` use these C and Tetra programs to check
scalar values, variadic calls, native library exports, and system linking.
The linker script adds a section whose contents the test linker must keep.
