# TOON Support Boundary

Status: official TOON v3.3.0 conformance contract for supported Tetra surfaces.

This document locks the format boundary for TOON as an opt-in structured
output/input format beside JSON. Public support is scoped to the surfaces below
that have matching code, tests, validators, scripts, and evidence.

## Spec Lock

Tetra targets the official TOON specification:

| Field | Value |
| --- | --- |
| Name | Token-Oriented Object Notation |
| Source | `https://github.com/toon-format/spec` |
| Specification file | `SPEC.md` |
| Version/tag | `v3.3.0` |
| Commit | `07161ccc84242a5571f14d33504fc0b4b84da0b2` |
| Date | `2026-05-21` |
| Status | Working Draft |
| Media type | `text/toon` (provisional, UTF-8) |
| File extension | `.toon` |

`SPEC.md`, the upstream license, schema, and all 389 encode/decode fixtures are
vendored under `internal/toon/testdata/upstream/v3.3.0`. The default codec does
not fall back to the historical Tetra dialect. Future upstream changes require
an explicit version update, fixture refresh, and compatibility review.

## Core Policy

JSON remains the default and canonical format for existing Tetra artifacts.
TOON is an opt-in adapter over the JSON data model. Existing JSON output shape,
schemas, diagnostics codes, report paths, release manifests, artifact hashes,
LSP JSON-RPC, HTTP `application/json`, and Eco lock/trust/package metadata must
not change as a side effect of TOON support.

TOON encoders and decoders must normalize through the same JSON-shaped data
model used by existing typed structs and validators. Validators that accept
TOON must decode TOON into the existing typed struct or canonical JSON value
and then reuse existing validation logic.

## v3.3 Data Model And Defaults

The default codec implements the complete JSON-shaped v3.3 fixture contract:

- `null`, booleans, Unicode strings, and exact decimal JSON numbers.
- Objects with string keys.
- Arrays, including empty arrays, mixed arrays, nested arrays, and nested
  objects.
- Uniform tabular arrays, non-uniform list arrays, comma/tab/pipe delimiters,
  configurable indentation, safe key folding, and safe path expansion.
- Strict decoding by default; explicit lenient mode provides the v3.3
  last-write-wins and count/blank-row behavior.

Host NaN and infinities normalize to `null`, matching the v3.3 host
normalization contract. The implementation rejects unsupported host values,
pointer cycles, malformed indentation, bad array lengths, row or column
count mismatches, duplicate sibling keys in strict mode, invalid string
escapes, invalid UTF-8, multiple unsupported top-level values, and configured
limit violations.

Default limits are 64 MiB input/output, depth 256, 1,000,000 array items,
100,000 object keys, 2,000,000 total values, and 16 MiB per line/string.
`UnlimitedLimits()` is reserved for migration and tests, not production
validators. Encoder defaults are comma delimiter and two-space indentation;
key folding and path expansion are off.

## Scoped Product Surfaces

Supported structured CLI/report/validator paths are JSON-compatible and
testable:

- `tetra targets --format=toon`
- `tetra features --format=toon`
- `tetra formats --format=toon`
- `tetra doctor --format=toon`
- `--diagnostics=toon` for commands that already emit structured JSON
  diagnostics
- `tetra test --report=toon` and `tetra test --format=toon`
- `tetra smoke --list --format=toon`
- `tetra smoke --report <path> --report-format=toon|both`
- `tetra lsp --stdio-smoke --format=toon`
- `tetra eco verify --lock-format=toon|both`
- `tetra eco seed export --format=toon|both`
- `tetra eco seed import --seed-format=toon|auto`
- `tetra eco needmap --format=toon|both`
- `tetra eco trust snapshot --format=toon|both`
- `tetra eco materialize --metadata-format toon|both`
- `tetra eco tetrahub mirror|fetch --format=toon|both`
- `tools/cmd/gen-manifest --format=toon|both`
- `scripts/ci/test-all.sh --report-format toon|both`
- selected validators that accept TOON by decoding into existing validation
  models

HTTP support is limited to tested Tetra-owned JSON-shaped endpoints. All
`Accept` qualities are considered: TOON is selected only when its effective
quality is strictly higher; ties, wildcards, and missing headers choose JSON,
and `q=0` excludes a representation.

## JSON-Canonical Boundaries

TOON does not replace:

- LSP JSON-RPC wire frames. `tetra lsp --stdio` remains Content-Length framed
  JSON-RPC.
- Default HTTP API `application/json` payloads.
- Canonical Eco package/store/index files such as `tetra.package.json`,
  registry/TetraHub `metadata.json`, vault `records.json`, and Todex archive
  compatibility metadata.
- Canonical release manifests such as `docs/generated/manifest.json` and
  `artifact-hashes.json`; TOON is a mirror/input format only where a validator
  or generator explicitly supports it.
- Third-party fixtures or `.ui.json` artifacts.
- Any secret/config migration path.

For path-based reports, `both` serializes and validates both payloads before
writing, fsyncs temporary files, replaces both targets, and rolls both back on
failure. It writes canonical JSON plus a `.toon` mirror.
Existing `.json` paths, release gates, and `--json-only` stdout contracts remain
JSON unless the command explicitly documents a TOON mirror.

## Claims Policy

This repository must not claim that TOON is faster, always smaller, cheaper, or
token-saving unless measured benchmark artifacts are added and validated in the
same change series. Byte-size examples are not token claims.

Allowed claim after evidence passes:

```text
TOON is an opt-in structured output/input format for the scoped Tetra surfaces
listed in this document. JSON remains default and canonical.
```

Forbidden without additional evidence:

```text
TOON replaces JSON.
TOON is supported everywhere.
TOON is faster.
TOON always saves tokens.
TOON is Tetra's internal protocol.
```

## Legacy Migration

Historical Tetra-produced TOON is accepted only by
`go run ./tools/cmd/toon-migrate --in <old> --out <new> --input-format=legacy-toon`.
The tool emits canonical v3.3 atomically and fails on damaged or ambiguous
input. Runtime decoders and validators never invoke it implicitly.

## Evidence Required Before Public Support

TOON support is public only when the implementation series provides:

- pinned upstream provenance and fixtures;
- `internal/toon` encoder/decoder/conversion tests;
- deterministic encoder tests;
- strict decoder and negative/security tests;
- JSON/TOON roundtrip tests;
- selected CLI tests proving JSON behavior remains unchanged and TOON is opt-in;
- selected validator tests proving TOON input reuses existing validation;
- focused script/CI gate evidence;
- docs/generated manifest validation if generated docs change;
- final evidence under `reports/toon-v33-conformance/`.
