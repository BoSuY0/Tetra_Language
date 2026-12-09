# Fuzz / Property / Differential Expansion v1

Status: P23.1 evidence/report closure for the Ideal Master Plan.

Schema: `tetra.fuzz.property.differential.v1`

Scope: `p23.1_fuzz_property_differential`

## Summary

P23.1 records the current fuzz, property, and differential expansion as a
machine-checkable coverage ledger. It connects deterministic generated compiler
pipeline cases, Go fuzz/nightly infrastructure, backend differential matrix
randomized samples, first-mismatch reducer metadata, runtime allocator
properties, native-backend host boundaries, and actor-transfer stress
diagnostics.

## Coverage Rows

- **Row:** `parser_checker_generated_programs`
  - **Evidence:** Generated source snippets run through `compiler.Parse` and `compiler.Check`;
    existing Go fuzz targets mutate frontend and lowering seeds.
  - **Boundary:** Bounded generated snippets, not exhaustive parser/checker proof.

- **Row:** `plir_lowering_verifier_pipeline`
  - **Evidence:** The same generated snippets run `BuildPLIR`, `Lower`, and `VerifyIRProgram`.
  - **Boundary:** Supported snippets and existing PLIR verifier coverage only.

- **Row:** `backend_differential_matrix_expansion`
  - **Evidence:** `differential.CheckBackendMatrix` compares source, Stack IR, optimized Stack IR,
    SSA, and Machine IR with deterministic randomized samples.
  - **Boundary:** Current stable i32 subset only.

- **Row:** `native_backend_boundary`
  - **Evidence:** Linux x64 native lane is compared when the host supports it; otherwise an explicit
    unavailable boundary is recorded.
  - **Boundary:** Not a full native differential suite for every target.

- **Row:** `runtime_allocator_properties`
  - **Evidence:** `runtimeabi.AlignRegionBytes` accepts aligned valid sizes and rejects
    negative/overflow sizes.
  - **Boundary:** Region ABI arithmetic, not a full allocator stress campaign.

- **Row:** `actor_transfer_stress_boundary`
  - **Evidence:** `actorsafety.TypedActorOwnershipTransferCoverage` validates stress diagnostics and
    PLIR moved facts.
  - **Boundary:** No distributed pointer/region zero-copy promotion.

- **Row:** `fuzz_nightly_summary_gate`
  - **Evidence:** `scripts/dev/fuzz-nightly.sh` and `tools/internal/repocmd/validate-fuzz-summary` define
    required summary/log/unstable-seed artifacts.
  - **Boundary:** Nightly long fuzz remains a separate bounded gate.

- **Row:** `reducer_failure_artifacts`
  - **Evidence:** Backend matrix mismatch records `reduced_to_single_sample` and a reproducer
    string.
  - **Boundary:** First-mismatch metadata, not a general-purpose reducer.

## Validator Contract

`ValidateP23FuzzPropertyDifferentialReport` rejects:

- wrong schema or scope;
- missing or duplicate rows;
- missing witness references;
- placeholder evidence;
- missing parser/checker generated cases;
- missing PLIR/lowering verifier cases;
- missing backend matrix or randomized samples;
- missing reducer evidence;
- missing native-host sample or explicit non-host boundary;
- missing runtime allocator property evidence;
- missing actor-transfer stress diagnostics;
- missing fuzz summary artifacts or nightly boundary;
- fake full program correctness claims;
- fake exhaustive fuzzing claims;
- fake full native differential claims;
- fake performance claims;
- runtime behavior changes;
- safe-program semantics changes.

## Non-claims

- No full program correctness claim is made.
- No exhaustive fuzzing is claimed.
- No full native differential suite is claimed.
- No broad random program generator beyond bounded snippets is claimed.
- No performance claim is made.
- Runtime behavior does not change.
- Safe-program semantics do not change.

## Verification

Focused evidence:

```text
GOCACHE=$(pwd)/.cache/go-build-ideal-plan go test ./compiler -run
'P23FuzzPropertyDifferential|ValidateP23FuzzPropertyDifferential' -count=1
GOCACHE=$(pwd)/.cache/go-build-ideal-plan go test ./compiler/driver/differential -run
'CheckBackendMatrix|Reducer' -count=1
GOCACHE=$(pwd)/.cache/go-build-ideal-plan go test ./compiler/runtime/runtimeabi -run
'RegionAllocator|AlignRegionBytes' -count=1
GOCACHE=$(pwd)/.cache/go-build-ideal-plan go test ./compiler/runtime/actorsafety -run
'TypedActorOwnershipTransfer' -count=1
GOCACHE=$(pwd)/.cache/go-build-ideal-plan go test ./tools/internal/repocmd/validate-fuzz-summary -count=1
```
