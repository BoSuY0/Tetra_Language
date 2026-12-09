# C interop examples

From the repository root, build and run the Linux x64 system library example:

~~~sh
mkdir -p .cache/ffi-example
./tetra build --target linux-x64 -lsqlite3 -lm -lc \
    -o .cache/ffi-example/system-libraries examples/cli/ffi/system_libraries.tetra
.cache/ffi-example/system-libraries
~~~

The program reads a file with libc, checks results from libm, and runs a
SQLite query. SQLite calls a Tetra function to check the returned row.
Exit status 0 means all three checks passed.

Build the callback library and call it from C:

~~~sh
./tetra build --target linux-x64 --emit staticlib \
    -o .cache/ffi-example/libreading.a examples/cli/ffi/callback_library.tetra
./tetra build --target linux-x64 --emit sharedlib \
    -o .cache/ffi-example/libreading.so examples/cli/ffi/callback_library.tetra
cc -o .cache/ffi-example/read-static examples/cli/ffi/callback_client.c \
    .cache/ffi-example/libreading.a
cc -o .cache/ffi-example/read-shared examples/cli/ffi/callback_client.c \
    -L.cache/ffi-example -lreading -Wl,-rpath,'$ORIGIN'
.cache/ffi-example/read-static
.cache/ffi-example/read-shared
~~~

Both clients pass records by value and by pointer. They pass a C callback
to Tetra and call a Tetra callback returned by the library.
