# Native compiler assets

Use this Linux x64 tool to check the provider indexes, template bytes and
runtime pins, or to regenerate the three indexes without Python or Git.
Use a trusted compiler, quiescent source tree and a new private work
directory. The tool never replaces any file. The existing self-host gate
still runs [the reference generator](../../scripts/tools/selfhost_assets.py).

```sh
env PATH='' "$compiler" build -I tetra-compiler -I . tools/native_assets/main.t4 -o "$work/assets"
env PATH='' "$work/assets"
env PATH='' "$work/assets" --emit library
env PATH='' "$work/assets" --emit standard
env PATH='' "$work/assets" --emit toolchain
```

The default command checks all three installed index files, their owners,
the template digest and the runtime consumers. It reports each catalog
digest and refuses stale assets. An emit command writes only the requested
index to stdout. Like the reference, `--emit toolchain` hashes the two
provider indexes **on disk**. Review provider changes and pins before
emitting the toolchain index. An emitted index is not approval.

The portable catalog merges the primary and its sorted sibling fragments.
It deduplicates imports by path and alias, removes redundant aliases and
preserves the ordered bodies. The standard catalog excludes portable
modules. Both retain individual raw file hashes. The template pin uses
little-endian 32-bit lengths followed by each name and body in declaration
order. The toolchain index binds the selected files by name, size and hash.

## Clean generation and comparison

```sh
env PATH='' "$work/assets" snapshot "$work/source"
env PATH='' "$work/assets" --root "$work/source" generate "$work/new"
env PATH='' "$work/assets" verify "$work/new"
```

Use a fresh destination whose parent exists. A snapshot copies the checked
input files only. It excludes the three derived indexes. Generation builds
both provider indexes in memory before hashing them for the toolchain
index. It requires the original owner pins. It does not use an existing
catalog to discover files. The reference root for `verify` is the checkout,
not the new output. Verification recomputes the input set, compares against
the installed indexes and checks every generated file and the receipt.

Keep `inputs.sha256`, `pins.txt`, the generated indexes and
`evidence.sha256` together. The last row identifies the actual generator
image read via procfs. Use the same binary for generation and verification.
Changes to discovery-only inputs invalidate comparison even if none of the
installed bytes change. These local records are not signatures.

The walker opens each component without following links. It uses the
declared source roots and omits hidden entries, without applying arbitrary
Git or ripgrep ignore rules. A new ignored source may therefore cause a
refusal. It requires printable ASCII asset paths, ASCII module names and
aliases, UTF-8 provider text and nonempty files smaller than 16 MiB. The
roster is bounded at 8,192 paths and the interned data pool at 32 MiB.
The web asset roots are restricted to the two current directories.

## Isolated controls

Build the [test driver](../../testdata/selfhost/native_assets.t4). Use
independently recorded SHA-256 values for the generator and compiler.
Each child runs under bwrap with a 30-second deadline, private filesystem,
no external network and an empty executable search directory.

```sh
env PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_assets.t4 \
  -o "$work/fixture"
env PATH='' "$work/fixture" "$work/assets" "$generator_hash" "$work/source" "$work/cases"
env PATH='' "$work/assets" verify "$work/cases/clean/generated"
env PATH='' "$work/assets" verify "$work/cases/orphan/generated"
```

The last command must fail on `inputs.sha256`. The fixture also changes a
template, web input, heap fragment, portable module part and owner, and
creates a second primary for a module. Refusals must leave no output.
Only the seven input subtrees are mounted. Neither prior catalogs nor
snapshot receipts are available to the generator in this mode.

To test the compiler as a consumer, use a verified
[bootstrap proof](../native_bootstrap/README.md) working directory with
`source/` and `source.sha256`. Verify the source manifest before use.

```sh
env PATH='' "$work/fixture" bundle "$compiler" "$compiler_hash" "$bootstrap_proof" \
  "$work/cases/clean/generated" "$work/bundle"
```

The child sees the regenerated indexes mounted over the three original
paths. Substituting the wrong toolchain or library index must fail with
the expected diagnostic and no product. The undamaged build must reproduce
the complete approved bundled compiler. Retain the arguments, raw streams,
exit records and `proof.sha256`. Exit fields are capture status, wait status,
signal and exit code, separated by tabs.
