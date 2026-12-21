# Preserve the historical compiler inputs

This Linux x64 Tetra tool preserves one reviewed format of the
[2026-12-14 reference](../../tetra-compiler/MIGRATION.md#scope-and-evidence).
It does not capture the current checkout or run any of the preserved programs.
The reference contains Go source as historical data. Reading, packing and
restoring it do not require a Go toolchain, Git or a shell.

Build with the bundled native compiler. Use a new private working directory.
In these examples `work` and `compiler` are absolute paths.

```sh
env PATH='' "$compiler" build -I tetra-compiler -I . tools/native_baseline/main.t4 \
  -o "$work/baseline"
env PATH='' "$compiler" build -I tetra-compiler -I . tools/native_baseline/controls/main.t4 \
  -o "$work/controls"
```

## Reconcile the five selector projections

The [roster reader](roster/main.t4) is separate from the compiler archive.
It joins a frozen source table, independent syntax inventory and five
selector projections. It emits no rows until the complete register matches
the independently pinned digest. It does not run a Go parser or execute tests.

```sh
env PATH='' "$compiler" build -I tetra-compiler -I . tools/native_baseline/roster/main.t4 \
  -o "$work/roster"
tables="$PWD/.tetra/native-baselines/20261217-roster"
env PATH='' "$work/roster" "$tables" >"$work/frozen.tsv"
env PATH='' "$work/roster" "$tables" --sources >"$work/checked.tsv"
env PATH='' "$work/roster" "$tables" --sources --ledger "$work/parents.tsv"
```

The second invocation requires a quiescent source root. It checks the
2,857 recorded file digests, including files with no registered tests.
It cannot discover additions. A fresh selector capture is still necessary
when the candidate changes.

Use `--ledger FILE` to check an independently saved parent register before
mapping children. The reader compares every byte before writing any rows.
An unchanged count of ordinary tests cannot hide a missing tagged control,
benchmark or setup hook. A matching register alone says nothing about
generated children. See the [Flow example](../native_pilot/README.md#generated-flow-children).

All input tables are LF-terminated TSV sorted by their first column:

- `files.tsv`: repository path, SHA-256, build constraint or `-`.
- `syntax.tsv`: package/name ID, path, kind, declaration line.
- `linux-amd64.tsv`, `linux-arm64.tsv`, `darwin-amd64.tsv`,
  `darwin-arm64.tsv`, `windows-amd64.tsv`: ID and path.

Output columns: ID, path, line, kind, context mask, file digest, constraint.
The five context bits are 1, 2, 4, 8 and 16 in the order above. A zero
mask retains tagged declarations, setup hooks and benchmarks separately.
See the [capture evidence](../../docs/testing/native_progress.md#base-06-selector-projections).

## Restore

Use the owner-only package when available. Keep the output parent private.
Supply canonical paths, without redundant slashes, `./` or parent steps.
All output commands require an existing parent and an absent destination.

```sh
package=.tetra/native-baselines/20261214.t4pack
env PATH='' "$work/baseline" verify "$package"
env PATH='' "$work/baseline" restore "$package" "$work/frozen"
env PATH='' "$work/baseline" export "$package" "$work/corpus"
env PATH='' "$work/baseline" pack "$work/frozen" "$work/frozen/MIGRATION.md" "$work/copy"
cmp "$package" "$work/copy"
```

Verification reads every frame and checks every file digest. Restore checks the
whole package before creating any files. It writes under a new private sibling
directory and publishes with a no-replace rename. On interruption an unpublished
sibling may remain. See stderr for its path. Never use a staging tree as evidence.
Use a new destination after checking any existing result.

The output has `original/`, `original.sha256`, `cases.json` and `MIGRATION.md`.
The last file contains the original pinned verdict maps and review decisions.
Files are read-only data, without execute permission. The original manifest
binds names and bytes, not executable modes, timestamps or ownership.

For the reference comparison only, pass the restored directory to
`scripts/tests/selfhost_parity.py --frozen`. That Python reader still uses
the checkout's ledger. Compare it with the restored copy first. The package
reader itself checks raw bytes; it is not a replacement for semantic
validation of the maps, targets, compiled products or reviewed differences.

Use `export` to create a smaller [portable corpus](../native_parity/README.md).
It checks the original package before deriving the projection. The corpus
omits Go source payloads and is not a substitute for the recovery package.

## Create the first package

If the historical evidence and the matching ledger still exist, use:

```sh
env PATH='' "$work/baseline" pack .cache/tetra-cutover-ZRuZKEoX \
  tetra-compiler/MIGRATION.md "$work/first.t4pack"
```

The source directory must contain the exact manifest, serialized inventory
and original files. A newer ledger or a reserialized inventory is a different
input. Missing or changed inputs are errors. Do not replace the pins with
values observed on a candidate.

Keep the package outside disposable caches. This checkout reserves
`.tetra/native-baselines/` for local retention. The directory is ignored by
Git. A clone does not include the package. Only the local owner has been
granted access. Keep it through migration, independent review and rollback.
Do not publish it or assume a second copy exists on another host.

## Format and checks

The package has 81,595,307 bytes and SHA-256
`d6b8429808ff424361351ee36669c082add73d4d04dac6b06bdc28acd58c2d59`.
It starts with ASCII `tetra.baseline.20261214.v1` and one LF. Each following
frame is a four-byte big-endian unsigned length and exactly that many bytes.
First come the manifest, original inventory and ledger. Then come 6,681
files in manifest order. There are no directory scans, timestamps, padding,
executable commands or trailing records.

To run damage controls, place the built `baseline` and a read-only copy of
the package named `reference` in a fresh private fixture directory. Run:

```sh
env -C "$fixture" PATH='' "$work/controls"
```

Only the controls need the system C library. They change a private copy and
check rejection of missing metadata, a damaged header, an invalid length,
changed files, reordered inventory rows and an existing output. They also
check the intact digest before and after these edits.
