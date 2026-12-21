# Replay the historical compiler corpus

This Linux x64 comparison tool runs the pinned 2026-12-14 inputs. It does not
execute compiled products, update reviews or test the live inventory. It does
not replace the source gate, the historical reference or compiler unit tests.

Use a trusted bundled Tetra compiler and a private directory outside the source
tree. Set `compiler` and `work` to absolute paths. Follow the [baseline
instructions](../native_baseline/README.md) to export `$work/corpus` once.
Keep the full recovery package separately. Only the portable file is needed
during replay.

```sh
env PATH='' "$compiler" build -I tetra-compiler -I . tools/native_parity/main.t4 \
  -o "$work/parity"
env PATH='' "$work/parity" index "$work/corpus" >"$work/index.tsv"
env PATH='' "$work/parity" run "$work/corpus" "$compiler" "$work/single" 1 003a05469e64
env PATH='' "$work/parity" run "$work/corpus" "$compiler" "$work/all" 4
```

The last argument after the job count is an optional **exact** key. Unknown
keys fail. Choose 1–4 jobs and never exceed four concurrent compilers across
all work. Use a new directory for every run. Allow space for all products,
diagnostics and source trees. No attempt resumes or reuses old observations.

## Inputs and output

The portable file starts with `tetra.corpus.20261214.v1\n`. Each frame has a
four-byte big-endian size followed by its exact bytes. The first three frames
are the original manifest, inventory and ledger. For the remaining frames use
the manifest order and [projection rule](../native_corpus.t4). This retains
2,266 support files, including Capsule inputs and object assets, as a
conservative closure. Original Go names, lines and hashes remain as provenance.
The file contains normalized literals in JSON, not Go test source files.

The reader checks the complete file digest before reading paths. It then
checks file hashes, the canonical inventory, target overrides, both verdict
maps and the combined index. Each index row contains, in order:

- Ordinal, key, origin, line (zero for file cases), input path, full source
  or Capsule manifest SHA-256 and target.
- Two historical bits and two reviewed bits: check then build, with 0 for
  acceptance and 1 for rejection. The last fields are review group and reason.

The run directory contains that index, the compiler and verified providers,
the historical working tree under `source/`, and `trials/ORDINAL/` for each
selected key. Each trial holds any normalized source, nonempty captured
streams and generated products. Compiler stdin is closed. PATH points to an
empty directory. The compiler has 45 seconds per mode. Both modes run even
when a language check rejects the source. Capture is limited to 1 MiB per
stream and products to 16 MiB. An exceeded limit fails the comparison.

The parent publishes `results.tsv` after checking all workers and slots. The
first two lines identify the corpus and compiler. The table records both
modes in ordinal order. Distinguish process status, signal and exit code.
Only exit zero from the comparison indicates success. A failed comparison
can also produce a complete table. A single key is never a full gate.

Use an isolated host for evidence. The plain `run` command does not create a sandbox.
Linux needs procfs, libc and its loader, the system libraries used by the
linked programs and the requested binutils. Empty PATH does not disable
absolute tools. Record the host inputs separately. The WebAssembly reader
checks section layout, function types, bodies and exports for the historical
subset. Other valid Wasm features can fail as unsupported. It never starts
Node or instantiates a module.

## Isolated Linux x64 replay

For the historical Linux profile, run the Tetra supervisor from the checkout.
Use an approved compiler, the portable corpus and a new private directory.
The fourth operand is the [pinned host list](linux-x64.sha256). This profile
needs bwrap, Linux namespaces and the exact listed host files. A different
system library build requires separate review, even with the same filename.

```sh
profile=tools/native_parity/linux-x64.sha256
env PATH='' "$work/parity" isolated "$work/corpus" "$compiler" "$work/one" "$profile" 003a05469e64
env PATH='' "$work/parity" isolated "$work/corpus" "$compiler" "$work/full" "$profile"
```

The supervisor authenticates the profile before using any paths. It measures
the files and reproduces the historical two-space hash list. It passes the
mount options through a sealed descriptor and launches a new copy of the
reader in a private namespace. The child sees only the named system files,
procfs, devices, the reader, corpus, compiler and fresh output. It cannot
read the checkout or original result store. Use a quiescent host. This is
for trusted comparison inputs, not untrusted code.

The full run uses four workers. One key uses one worker. Keep the outer
`mounts.argv`, `launch.argv` (NUL-delimited), `host.sha256`, `stdout`,
`stderr`, `exit` and `replay/` together. The supervisor rechecks host files
and binaries after execution. For a full run it checks the two identity
lines separately, then compares the exact header and every ordered row
against the M09.5–6 [prior replay](../../docs/testing/native_progress.md).
The baseline is the SHA-256 of all bytes after the second LF in the prior
`results.tsv`, whose complete digest starts with `9f0e507b`. The candidate
cannot set the expected hash. Only a complete successful comparison writes
`full.sha256`. An exact selection can only write `single.sha256`.

## Failure controls

From the project root, build the controlled candidate and driver into a
new private directory containing the parity binary and portable corpus.
The candidate deliberately crashes, hangs or emits wrong results. Use it
only with the controls. The real deadline test takes at least 45 seconds.

```sh
env PATH='' "$compiler" build --bundle-toolchain -I tetra-compiler -I . \
  tools/native_parity/controls/candidate.t4 -o "$work/fault"
env PATH='' "$compiler" build -I tetra-compiler -I . \
  tools/native_parity/controls/main.t4 -o "$work/controls"
cd "$work"
env PATH='' ./controls
```

The controls change a private copy of the corpus. They check altered keys,
provenance, a literal, a review, an override and a Capsule dependency. They
also require explicit failures for process and product faults, an absent
selection, missing host inputs, incorrect diagnostics and stale decisions.
