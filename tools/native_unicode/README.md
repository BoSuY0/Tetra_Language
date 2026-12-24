# Offline Unicode 17 tables and tests

Use the Linux x64 native compiler from a verified recovery. Set `compiler`
to its absolute path and `work` to a new private directory. Run from the
checkout root. No downloads, language interpreter or reference helper are required.
The file operations below stage a local comparison; the generator itself
only uses Tetra. Do not run these commands over an existing source tree.

```sh
"$compiler" build -I tetra-compiler -I . tools/native_unicode/main.t4 -o "$work/unicode"
PATH='' "$work/unicode"
PATH='' "$work/unicode" generate "$work/out"
PATH='' "$work/unicode" verify "$work/out"
```

The default check compares both installed tables. Generation needs no
installed table. Supply `--data DIR` before the operation to use a clean
copy of `tools/native_unicode/data/17.0.0`. Keep the copies separate.
The ten plain inputs must match the pinned hashes in `tools/unicodegen`.
The two gzip inputs must decompress to the approved text, header and
row count. The manifest identifies the compressed bytes as read.

The three products are pinned to the accepted reference and Python outputs,
including their existing header comments. Use `--emit surface`, `--emit engine`
or `--emit corpus` for one product on stdout. Generation creates a fresh
directory and writes `unicode.sha256` last. Verification recomputes and
compares every product and the manifest. Discard any incomplete directory.
Changing Unicode versions needs a separate review of the inputs, property
codes, output pins and corpus. There is no sync or pin update mode.

## Exercise the generated code

Stage the consumer under its own root. A test beside the original modules
can resolve those modules first even with another include directory.

```sh
root="$work/consumer"
mkdir -p "$root/lib/engine" "$root/tests/surface.parts"
src=packages/tetra-surface/lib
cp -R "$src/core" "$root/lib/core"
cp "$work/out/grapheme_data.tetra" "$root/lib/core/surface/text.parts/"
cp -R "$src/engine/storage.t4" "$src/engine/text_metrics.t4" \
    "$src/engine/text_metrics.parts" "$work/out/grapheme_data.t4" "$root/lib/engine/"
cp "$work/out/engine_grapheme_corpus.t4" "$root/tests/"
cp tools/native_unicode/testdata/surface.t4.in "$root/tests/surface.t4"
PATH='' "$work/unicode" --emit rows >"$root/tests/surface.parts/rows.t4"
PATH='' "$compiler" build --target linux-x64 --allocator=global -I "$root" -I . \
    -o "$work/engine" "$root/tests/engine_grapheme_corpus.t4"
PATH='' "$work/engine"
PATH='' "$compiler" build --target linux-x64 --allocator=global -I "$root" -I . \
    -o "$work/surface" "$root/tests/surface.t4"
PATH='' "$work/surface"
```

Engine checks both directions and prints
`Unicode 17 grapheme corpus: 766/766 passed` with exit 0. Surface uses the
same array, inserts each input and checks the boundary at **every** byte
offset. Expect no output and exit **42**. This exercises the Surface API
without reproducing the reference test's unrolled compiler workload.

For failure controls, work on separate copies:

- Replace the grapheme property input with the grapheme test file or the
  bidi gzip file with the line-break gzip file. Expect exit 1 before creation.
- Change the grapheme class for code point 13 from 1 to 0 in both staged
  tables. Rebuild using the tests inside that changed root. Engine must print
  `Unicode grapheme corpus failed`; Surface must emit `F000001000001`
  (zero-based row 1, assertion 1). Both exit 1.

## Whole-file bidi and line-break tests

Use the same Linux x64 compiler with bundled libraries. The driver requires
Bubblewrap, user namespaces, glibc and the system loader. Set `approved` to
the independently reviewed compiler SHA-256. Keep the output outside the
source inputs. Each run needs a new directory.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . \
    tools/native_unicode/conformance/main.t4 -o "$work/conformance"
PATH='' "$work/conformance" run "$work/live" trial "$compiler" "$approved"
```

The driver checks ten malformed rows, decompresses both pinned fixtures,
packs every row and checks each call map before building its checker.
The maps contain sorted tab-separated case ID, control (possibly empty),
frame SHA-256 and protocol status fields with LF endings. Their digests
come from the accepted whole-file reference calls. They include 23 bidi
and 5 line-break batches, plus 4 and 8 deliberate rejections respectively.
Each checker gets a new process and a single frame on stdin. The process
must print exactly 13 bytes, leave stderr empty and exit 42 for a passing
batch or 1 for the expected rejection. Each launch has a 30-second limit.

Keep stdout's digest separately as `proof`. Keep the same driver, paths,
compiler, host facilities and inputs for readback. A different attempt ID,
an altered frame or an extra facts file must fail. Readback is local
integrity evidence only. It does not launch the checkers or grant a pass
to another run.

```sh
PATH='' "$work/conformance" verify "$work/live" trial "$compiler" "$approved" "$proof"
```

For the frozen Linux x64 reference only, set `facts` to the parent of
`original.bidi` and `original.line-break`. The read-only command checks
all 40 original JSON records byte for byte, including their original
checker identities. It does not require the TSV files or an installed reference.

```sh
PATH='' "$work/conformance" reference "$facts" original
```

For negative controls, use a separate copy of the reference. Remove the
last line-break batch or truncate its record. Both must exit 1. Never
substitute reference facts for fresh execution. Neither mode implements
admission or the shared time budget for exact cold verification.
- Substitute the changed engine table in a copy of the generated directory.
  Verification must reject the stale file. Generation must refuse reuse.
