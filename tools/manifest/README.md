# Compiler manifest

`manifest` writes `docs/generated/manifest.json`: targets, builtins, features, formats and the
runtime interface of the compiler. Documentation tools read this file. Run it from the root of the
repository after a change of these tables. Builtins that `tetra-compiler/runtime/builtins.t4`
declares come from that file and need no row here:

```sh
./tetra build -I tetra-compiler -I . -o /dev/shm/manifest tools/manifest/main.t4
/dev/shm/manifest
```

`manifest --check` compares the file with the compiler and changes nothing.
`scripts/dev/verify run manifest` does the same in the test core.
