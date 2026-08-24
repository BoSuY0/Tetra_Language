# Line Length Validator

`validate/line-length` enforces the repository line-length rule for maintained
source, scripts, docs, and CI files.

Final strict usage, after the baseline is empty:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length --max 100 --strict
```

Current rollout usage blocks new long lines while old debt is removed:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length \
  --max 100 \
  --baseline tools/cmd/validate/line-length/baseline.json
```

Regenerate the baseline deterministically:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length \
  --max 100 \
  --write-baseline tools/cmd/validate/line-length/baseline.json
```

Write a compact v2 baseline from the current scan:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length \
  --max 100 \
  --write-baseline tools/cmd/validate/line-length/baseline-v2.json \
  --baseline-schema v2
```

Convert the legacy v1 baseline to compact v2 without rescanning the tree:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length \
  --convert-baseline tools/cmd/validate/line-length/baseline.json \
  --write-baseline tools/cmd/validate/line-length/baseline-v2.json
```

Check a baseline update without scanning or rewriting the repository:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length \
  --check-baseline-update previous-baseline.json \
  --baseline tools/cmd/validate/line-length/baseline.json
```

The update check fails when the candidate baseline has more allowances than
the previous baseline. Its report lists added, removed, and moved fingerprints
so reviewers can distinguish real debt reduction from a blind refresh.

Explain why one line passes, fails, or is exempt:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length \
  --max 100 \
  --baseline tools/cmd/validate/line-length/baseline.json \
  --explain docs/guide.md:42
```

`--explain` reads the requested file and reports the selected line length,
content fingerprint, status, and reason. The reasons include automatic
exceptions, manual-ignore metadata problems, and baseline allowances.

The compact v2 schema groups long-line debt by content fingerprint and
occurrence count, so unchanged offending lines remain matched when paths or
nearby line numbers move. Extra copies or changed long lines still report as
new debt.

The validator counts Unicode runes after stripping the newline. It scans
`compiler`, `cli`, `tools`, `lib`, `examples`, `docs`, `scripts`, and
`.github` by default.

Generated docs and evidence snapshots such as `docs/generated` and
`docs/baselines` are skipped because wrapping them would change machine-readable
fixtures instead of improving maintained prose.

Machine report JSON files ending in `_report.json` are skipped for the same
reason.

Historical prompt snapshots ending in `-prompt.md` are skipped; they are
archival inputs, not prose to hand-wrap during cleanup.

Release data JSON under `docs/release/*/data` is also skipped where the current
repo stores machine-readable release state.

Allowed automatic exceptions are long URLs, checksum evidence lines, valid
strict JSON documents, Markdown table separator lines, and fenced Markdown code
blocks during baseline mode. Strict authority mode still validates its bound
JSON artifacts through the authority registry.

Use `line-length: ignore` only when a long line is unavoidable and reviewable.
Manual ignores must include metadata:

```text
line-length: ignore owner=<team-or-domain> reason=<short-slug> expires=YYYY-MM-DD
line-length: ignore owner=<team-or-domain> reason=<short-slug> review=YYYY-MM-DD
```

The validator rejects ignores that are missing `owner`, missing `reason`,
missing both `expires` and `review`, using an invalid date, or using a past
date. It reports how many manual ignores were used.
