# Native line-length checks (Linux x64)

Run from the root of a trusted, quiescent checkout. Use the verified bundled
compiler and a private work directory outside the scanned roots. This is a
candidate for the migration scan and baseline update check. Keep the
[required validator](../cmd/validate/line-length/README.md) and CI callers.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_lines/main.t4 -o "$work/lines"
PATH='' "$work/lines" audit
PATH='' "$work/lines" controls "$work/controls"
base=tools/cmd/validate/line-length/baseline.json
PATH='' "$work/lines" --max 100 --baseline "$base" --ratchet \
  --root compiler --root cli --root tools --root lib --root packages --root examples \
  --root scripts --root .github --root docs/testing --root docs/architecture --root docs/spec
PATH='' "$work/lines" --check-baseline-update "$base" --baseline "$base"
```

The example selects eight non-documentation roots and three documentation
subtrees. To compare existing debt, omit both `--baseline` and `--ratchet`.
Run both readers with the same explicit roots. Compare exit codes and both
streams. For a machine-readable report add `--format json`. With `--inventory`,
stderr also receives the ordered input list as repeated SHA-256, NUL, path,
NUL records. Compare this stream separately and discard incomplete records
on an operational failure. Do not infer equal selection from a clean verdict.

## Selection and exceptions

- The default profile has nine roots, including packages and docs. Use
  explicit `--root` arguments where a full walk is not authorized. Use
  canonical relative paths, not symlinks. The legacy extension list includes
  `.tetra` but not `.t4`. Enforce the project limit on new Tetra code separately.
- Counts are Unicode code points, not bytes or display columns. Default
  maximum: 100. Standalone ignore-next-line directives apply to exactly
  one physical line. Fence state resets at the next file. The registered
  URL rule accepts prose and table forms, not arbitrary embedded URLs.
- [exceptions.txt](exceptions.txt) is a frozen export of the initialized
  Go tables, not just the literals in main.go. Each entry occupies four
  lines: directory with trailing slash, leaf, marker (empty for a whole
  file), SHA-256. Preserve order. Refresh only from an independently
  reviewed reference. All actions check the catalog hash. Only `audit`
  additionally reads the Go sources. The validator never runs Go.
- Valid JSON documents within the canonical classifier's 16 MiB ceiling
  are exempt. Check decoded duplicate keys, depth and finite binary64
  range. Invalid JSON still goes through the physical line scan.

## Baselines

The scan accepts a v1 baseline. Matching uses the exact relative path and
SHA-256 of the line. Matching rows allow all identical occurrences on that
path. `--ratchet` requires a baseline. No command writes the baseline.

`--check-baseline-update PREVIOUS --baseline CANDIDATE` uses a separate
closed-schema reader. It accepts legacy v1 and compact v2. V1 counts rows,
including duplicates. V2 sums occurrence counts per fingerprint. The
update fails on total growth. A replacement at equal total is allowed;
changes and moves are reported in sorted order. This action does not
select a Git revision or apply the workflow's one-time bootstrap exception.

`controls NEW_DIR` requires a fresh directory. It creates good and bad
trees, runs ten supervised child processes with empty PATH and retains
their streams and status records (capture, wait, signal, exit). It checks
the default roots, violations above baseline, malformed baselines, missing
ratchet input, additions, removals, moves and invalid compact entries.

## Limits and open comparisons

Use space-separated flag values. No strict authority, changed-content,
explain, conversion, custom-extension or baseline-writing mode is implied.
Unsupported options fail. The candidate rejects linked maintained inputs,
noncanonical roots and malformed identities. It does not reproduce all
Go flag spellings, case-insensitive field aliases or parser error text.
Use trusted roots, one visit per file, up to 256 explicit roots, 64 directory
levels, 262,144 selected files, 64 MiB per file, physical lines below 10 MiB,
131,072 violations or legacy allowances, and the compiler's 32 MiB string
pool. The update comparison allows 262,144 combined rows and path hints,
2 MiB of distinct hints per fingerprint and side, positive 32-bit counts
and signed 32-bit totals. Exceeding a supported bound cannot grant approval.
