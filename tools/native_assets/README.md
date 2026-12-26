# Files that the compiler embeds

[pins.t4](../../tetra-compiler/runtime/pins.t4) is the only list of files that the compiler embeds
or trusts by name: runtime source, objects, browser files, metadata and four indexes. A row holds
the path and the SHA-256 of the file. The compiler reads such a file only through its row, with
`host.verified(pins.NAME)` or `host.pinned(offset, pins.NAME)`. It cannot name a file and forget
the digest.

This tool finds the files in that list and computes everything that depends on their bytes:

| File | Content |
|---|---|
| `runtime/library.index` | portable library modules with the digest of their merged source |
| `runtime/standard.index` | the other library modules |
| `runtime/templates.index` | every file below `assets/templates` |
| `runtime/toolchain.index` | size and digest of all files that an installed compiler carries |
| `runtime/pins.t4` | the digests of the rows |

```sh
./tetra build -I tetra-compiler -I . tools/native_assets/main.t4 -o "$work/assets"
"$work/assets"                    # name every stale file and exit with 1
"$work/assets" renew              # write what is stale
"$work/assets" --emit toolchain   # print one result: library, standard, templates, toolchain, pins
```

[reseed.sh](../../scripts/dev/reseed.sh) runs `renew` and keeps the seed. The test `compiler_assets`
runs the check.

## Add a file

1. Add a row to `pins.t4` with the path and any 64 hexadecimal digits.
2. Use the row in the compiler.
3. Run `bash scripts/dev/reseed.sh`.

A new library module or project template needs no row. The indexes find it by its folder.

## Rules

The portable catalog merges a module and its sorted parts. It keeps each import once, removes
redundant aliases and preserves the ordered bodies. The standard catalog leaves out portable
modules. Both hold the digest of each raw file.

The tool opens each folder without following links and leaves out hidden entries. It does not read
ignore rules of Git, so a stray source file in a library folder becomes part of an index. It needs
printable ASCII paths, UTF-8 library source and nonempty files below 16 MiB. A changed digest is no
approval: read the change of the file itself.
