# Line Length Validator

`validate/line-length` enforces the repository line-length rule for maintained
source, scripts, docs, and CI files.

CI rejects new long lines with the changed-content gate. The canonical local
suite uses the checked-in migration baseline while existing debt is reduced:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length \
  --max 100 \
  --baseline tools/cmd/validate/line-length/baseline.json
```

Use changed-content mode to enforce the ratchet against a Git base:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length \
  --changed-from HEAD^ \
  --max 100
```

Strict mode remains the final debt-free target and audits the whole repository:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length \
  --max 100 \
  --strict
```

Regenerate a migration baseline deterministically:

```sh
go run -buildvcs=false ./tools/cmd/validate/line-length \
  --max 100 \
  --write-baseline tools/cmd/validate/line-length/baseline.json
```

The validator counts Unicode runes after stripping the newline. It scans
`compiler`, `cli`, `tools`, `lib`, `examples`, `docs`, `scripts`, and
`.github` by default.

Generated docs and evidence snapshots such as `docs/generated` and
`docs/baselines` are skipped because wrapping them would change machine-readable
fixtures instead of improving maintained prose.

Versioned roadmap JSON snapshots under `docs/contracts/release` and the generated
Rust repair corpus are skipped by migration and changed-content scans. Strict
authority mode still checks registered or current V1 snapshots against their
bound digests.

Machine report JSON files ending in `_report.json` are skipped for the same
reason.

Historical prompt snapshots ending in `-prompt.md` are skipped; they are
archival inputs, not prose to hand-wrap during cleanup.

Release data JSON under `docs/release/*/data` is also skipped where the current
repo stores machine-readable release state.

Allowed automatic exceptions are long URLs, checksum evidence lines, Markdown
table separator lines, and fenced Markdown code blocks during baseline mode.

Use same-line `line-length: ignore` only when a long line is unavoidable and
reviewable. The validator reports how many manual ignores were used.

For an indivisible syntax atom that the formatter cannot wrap, such as a long
Tetra `module` declaration, place the standalone
`// line-length: ignore-next-line` comment immediately before it. The directive
ignores exactly the next physical line and contributes one manual ignore. Extra
text on the directive line disables its next-line behavior.

A dangling `ignore-next-line` at end of file still contributes one manual ignore
but ignores no line. Its state never carries into another file.
