# Benchmark vNext Fallback Backend Track

Status: follow-up plan opened from the fresh memory-aware Tier 1 baseline.

Primary audit:
`docs/audits/benchmark-vnext-memory-baseline.md`.

## Goal

Reduce the highest-leverage `blocked by fallback backend` rows without
weakening validation, safety reporting, bounds checks, or memory evidence.

## Current Evidence

Fresh report:
`reports/benchmark-vnext-memory-baseline/tier1-rss-current-head/report.json`.

Rows use artifacts under:
`reports/benchmark-vnext-memory-baseline/tier1-rss-current-head/artifacts/bin/`.

- **Row:** `integer_loops_tetra`
  - **Current cause:** `unsupported_control_flow`, one stack fallback function
  - **Artifact:**
    `reports/benchmark-vnext-memory-baseline/tier1-rss-current-head/artifacts/bin/integer_`<!--
-->`loops_tetra.backend.json`

- **Row:** `function_calls_tetra`
  - **Current cause:** `main` uses `unsupported_control_flow`; helper is already register path
  - **Artifact:**
    `reports/benchmark-vnext-memory-baseline/tier1-rss-current-head/artifacts/bin/`<!--
-->`function_calls_tetra.backend.json`

- **Row:** `recursion_tetra`
  - **Current cause:** `fib` and `main` use `unsupported_control_flow`
  - **Artifact:**
    `reports/benchmark-vnext-memory-baseline/tier1-rss-current-head/artifacts/bin/`<!--
-->`recursion_tetra.backend.json`

- **Row:** `allocation_tetra`
  - **Current cause:** `unsupported_effect_runtime_call`
  - **Artifact:**
    `reports/benchmark-vnext-memory-baseline/tier1-rss-current-head/artifacts/bin/`<!--
-->`allocation_tetra.backend.json`

Secondary fallback rows exist in invalid/inconclusive helper categories, but
those should not drive this track before the primary matrix rows.

## Proposed Slice

Start with scalar control-flow fallback, not runtime calls.

Acceptance for the first patch should target one narrow behavior:

- `integer_loops_tetra` moves from stack fallback to register path, or
- `function_calls_tetra.main` moves from stack fallback to register path while
  keeping `mix` unchanged as a passing control.

The first slice should not include actor calls, task spawn ABI, heap runtime
calls, multi-slot returns, or service benchmark helper rows.

## Implementation Boundary

Likely files to inspect before editing:

- `compiler/reports_backend.go`
- `compiler/reports_internal_test.go`
- `compiler/internal/backend/linux_x86/codegen*.go`
- `compiler/internal/backend/x64core/emit*.go`
- `compiler/internal/lower`
- `compiler/internal/validation`
- `tools/cmd/local-benchmark-tier1/tetra_sources.go`

Required behavior:

- Preserve translation/differential validation.
- Keep stack fallback visible when a function is still outside the register
  backend subset.
- Preserve backend artifact reasons; do not relabel stack fallback as register
  evidence.

## Tests First

Add or extend focused tests that fail before the implementation:

- backend report test for a simple loop function that should be register-path
  eligible;
- benchmark-row regression that confirms `integer_loops_tetra` no longer reports
  `unsupported_control_flow` after the patch;
- negative test for an unsupported runtime call still reporting stack fallback.

## Verification

Focused:

```sh
GOCACHE=$(pwd)/.cache/go-build-benchmark-vnext-backend go test ./compiler/internal/backend/... \
  ./compiler/internal/validation/... ./compiler -run \
  'Backend|Fallback|Register|Stack|Translation|Differential' -count=1
```

Benchmark:

```sh
GOCACHE=$(pwd)/.cache/go-build-benchmark-vnext-backend go run ./tools/cmd/local-benchmark-tier1 \
  --out-dir reports/benchmark-vnext-memory-baseline/tier1-after-fallback-track --iterations 3
GOCACHE=$(pwd)/.cache/go-build-benchmark-vnext-backend go run \
  ./tools/cmd/validate-local-benchmark-tier1 --report \
  reports/benchmark-vnext-memory-baseline/tier1-after-fallback-track/report.json
```

## Nonclaims

- No speed claim from a backend-path change alone.
- No actor/runtime-call promotion in this first slice.
- No weakening of bounds, allocation, memory, or validator evidence to improve
  classification.
