# Strict JSON Adoption + JSON/TOON Fuzzing + Remote CI Proof

**Goal:** Build one assurance path for external JSON inputs, long-running JSON/TOON
fuzzing, and same-commit GitHub/release evidence.

**Execution order:** strict JSON contract, repository migration, fuzz expansion, remote
CI evidence, release gate.

## Strict JSON adoption

- Add extensible-schema and bounded-file entry points to `internal/strictjson`.
- Route closed external JSON schemas through strict typed decoding and JSON/TOON
  reports through `reportdecode`.
- Keep trusted internal decoding permissive only through a documented structural-test allowlist.
- Reject duplicate keys, invalid UTF-8, malformed Unicode, multiple values, and
  configured limit violations at every external ingress.

## Fuzzing

- Cover strict JSON validation, `ParseValueView`, TOON decoding, ordered JSON parsing,
  and JSON string encoding.
- Run a two-second PR smoke, five minutes per target nightly, and thirty seconds per
  target for release proof.
- Record exact commands, repository HEAD, runtime metadata, logs, corpus inventory,
  and crashers in machine-readable artifacts.

## CI and release proof

- Add a dedicated PR/push/nightly/manual JSON/TOON workflow with stable check name
  `json-toon-pr-gate`.
- Generate ephemeral evidence bound exactly to the checkout SHA and validate it before success.
- Run the same assurance contract on release tag SHA before package publication and
  include validated evidence in release artifacts.
- Preserve the tracked TOON v3.3 report as historical evidence.

## Acceptance

- All external production JSON ingress uses shared strict preflight; remaining direct
  decoders are test-only, serialization-only, or explicitly allowlisted trusted
  internals.
- All five required fuzz targets appear in short, nightly, and release profiles and
  incomplete summaries cannot pass.
- Focused and broad Go tests, workflow/script tests, shell syntax, actionlint,
  docs/manifest checks, `git diff --check`, and `graphify update .` pass.
- A GitHub PR run, manual nightly run, and dry-run release prove remote exact-SHA behavior.

## Constraints

- Preserve JSON output bytes, canonical TOON bytes, LSP JSON-RPC, and Eco metadata formats.
- Use persistent repository-local Go cache/temp paths and clean evidence caches after verification.
- Do not include user-owned `dumps/` deletions in this work.
- Execute sequentially without subagents.
