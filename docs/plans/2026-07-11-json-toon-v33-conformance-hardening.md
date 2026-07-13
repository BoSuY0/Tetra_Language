# JSON + TOON v3.3 Conformance Hardening Implementation Plan

**Goal:** make the repository's TOON codec conform to the pinned official TOON
v3.3.0 contract, strengthen strict JSON handling, and preserve JSON as the
canonical/default wire and artifact format.

**Execution:** implement sequentially with TDD and checkpointed verification. Do not
use subagents without explicit user approval.

## Decisions

- Official TOON v3.3.0 is the only default codec contract.
- Replace `toon.Options` atomically with separate `EncoderOptions` and
  `DecoderOptions`; no compatibility bridge remains in normal runtime paths.
- Vendor the pinned upstream spec, license, fixtures, and provenance so CI is offline
  and deterministic.
- Build a spec-first codec in this repository; do not depend on the unversioned
  community `toon-go` repository.
- Strict v3.3 decoding never silently falls back to the legacy dialect.
- Keep JSON canonical/default boundaries, including LSP JSON-RPC, Eco store metadata,
  and canonical release manifests.

## Work Packages

1. Vendor upstream v3.3.0 contract material and add fixture runners plus focused
   regression tests.
2. Introduce an ordered JSON/TOON value model, exact number canonicalization, and split
   encoder/decoder option types with enforced resource limits.
3. Replace the decoder with quote-aware root/header/string/row parsing, comma/tab/pipe
   delimiter scopes, strict/lenient behavior, and safe path expansion.
4. Add shared strict JSON preflight and complete the RFC 8259 behavior of `ParseValueView`.
5. Fix structured auto-detection, canonical TOON newlines, staged pair writes, HTTP
   quality negotiation, and absolute temp-root portability.
6. Add an explicit legacy migration tool, migrate all call sites and active fixtures,
   and keep legacy parsing out of validators/runtime paths.
7. Regenerate active goldens, add same-commit conformance evidence, synchronize docs,
   and run the full verification ladder.

## Default Limits

- Input/output: 64 MiB.
- Maximum depth: 256.
- Maximum array items: 1,000,000.
- Maximum object keys: 100,000.
- Maximum total values: 2,000,000.
- Maximum line/string size: 16 MiB.

`UnlimitedLimits()` is migration/test-only and must not be used by production validators.

## Acceptance

- All applicable upstream v3.3.0 fixtures pass byte-exact encoding, decoding, options,
  and strict-error checks.
- JSON → TOON → JSON preserves the JSON data model, including root empty arrays and
  exact supported numbers.
- Every option and limit has positive, negative, and boundary tests.
- Strict JSON rejects invalid UTF-8, duplicate keys, excessive depth/size, trailing
  values, and unknown typed fields.
- `ParseValueView` accepts all RFC 8259 string escapes and surrogate pairs and rejects
  invalid Unicode/UTF-8.
- CLI, HTTP, Eco, LSP smoke, manifest, path-report, and `both` flows preserve JSON
  defaults and produce canonical v3.3 TOON.
- Legacy inputs migrate only through the explicit migration tool.
- Focused tests, integration gate, fuzzing, docs/manifest checks, broad affected
  package tests, `git diff --check`, and `graphify update .` pass.

## Evidence Policy

- Do not rewrite historical `reports/toon-expanded-surfaces/P00`–`P09` evidence.
- Add fresh same-commit evidence under `reports/toon-v33-conformance/` with fixture
  counts, spec provenance, commands, hashes, migration results, and residual risks.
- Public v3.3 claims may be enabled only after the conformance and integration gates
  pass on the same commit.
