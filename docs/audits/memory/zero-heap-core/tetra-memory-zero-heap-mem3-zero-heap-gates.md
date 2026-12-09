# MEM-3 Zero-Heap Gates Audit

Date: 2026-06-16. Scope: MEM-3 of
`docs/plans/2026-06/memory/2026-06-16-tetra-memory-zero-heap-optimization-plan.md`.

## Result

MEM-3 is implemented for the approved simple Tier 1 rows.

The current zero-heap-required categories are defined in
`docs/spec/telemetry/zero_heap_benchmark_policy.md`:

```text
integer loops
function calls
hash table
startup time
```

The validator gate is implemented in `tools/cmd/validate-local-benchmark-tier1/main.go`.

## Validator Behavior

For a measured Tetra row in a zero-heap-required category, validation now requires:

```text
tetra_metadata.heap_allocations == 0
heap_alloc_bytes.evidence_class == runtime_measured
heap_alloc_bytes.total_alloc_bytes == 0
heap_alloc_bytes.allocation_count == 0
heap_alloc_bytes bytes/current/peak fields == 0
runtime heap sidecar total/count/current/peak fields == 0
```

Excluded rows still require truthful memory evidence, but they do not fail merely because they
allocate heap.

## Fresh Report Evidence

Fresh local report:

```text
reports/benchmark-vnext-memory-baseline/tier1-after-zero-heap-gates/report.json
```

Protected Tetra row evidence:

- **Category:** integer loops
  - **Row:** `integer_loops_tetra`
  - **Status:** measured
  - **Metadata heap:** 0
  - **Heap evidence:** runtime_measured
  - **Total alloc bytes:** 0
  - **Allocation count:** 0

- **Category:** function calls
  - **Row:** `function_calls_tetra`
  - **Status:** measured
  - **Metadata heap:** 0
  - **Heap evidence:** runtime_measured
  - **Total alloc bytes:** 0
  - **Allocation count:** 0

- **Category:** hash table
  - **Row:** `hash_table_tetra`
  - **Status:** measured
  - **Metadata heap:** 0
  - **Heap evidence:** runtime_measured
  - **Total alloc bytes:** 0
  - **Allocation count:** 0

- **Category:** startup time
  - **Row:** `startup_time_tetra`
  - **Status:** measured
  - **Metadata heap:** 0
  - **Heap evidence:** runtime_measured
  - **Total alloc bytes:** 0
  - **Allocation count:** 0

Runtime heap sidecars for those rows report:

```text
heap_current_bytes = 0
heap_peak_bytes = 0
heap_total_alloc_bytes = 0
heap_allocation_count = 0
```

Rows deliberately excluded by policy still include measured heap allocation in the fresh report, for
example:

- **Category:** slice sum
  - **Heap allocations:** 1
  - **Total alloc bytes:** 16384
  - **Allocation count:** 1

- **Category:** bounds-check loops
  - **Heap allocations:** 1
  - **Total alloc bytes:** 16384
  - **Allocation count:** 1

- **Category:** JSON parse/stringify
  - **Heap allocations:** 1
  - **Total alloc bytes:** 128
  - **Allocation count:** 1

- **Category:** HTTP plaintext/json
  - **Heap allocations:** 2
  - **Total alloc bytes:** 384
  - **Allocation count:** 2

- **Category:** PostgreSQL single/multiple/update
  - **Heap allocations:** 1
  - **Total alloc bytes:** 64
  - **Allocation count:** 1

## Verification

Passed:

```sh
GOCACHE=$(pwd)/.cache/go-build-zero-heap-validator-green go test \
  ./tools/cmd/validate-local-benchmark-tier1 -run 'ZeroHeap|MemoryEvidence|Heap' -count=1
GOCACHE=$(pwd)/.cache/go-build-zero-heap-validator-green go test ./tools/cmd/local-benchmark-tier1 \
  ./tools/cmd/validate-local-benchmark-tier1 -count=1
GOCACHE=$(pwd)/.cache/go-build-zero-heap-validator-green go run \
  ./tools/cmd/validate-local-benchmark-tier1 --report \
  reports/benchmark-vnext-memory-baseline/tier1-after-const-length-track-final/report.json
GOCACHE=$(pwd)/.cache/go-build-zero-heap-suite go run ./tools/cmd/local-benchmark-tier1 --out-dir \
  reports/benchmark-vnext-memory-baseline/tier1-after-zero-heap-gates --iterations 3
GOCACHE=$(pwd)/.cache/go-build-zero-heap-suite go run ./tools/cmd/validate-local-benchmark-tier1 \
  --report reports/benchmark-vnext-memory-baseline/tier1-after-zero-heap-gates/report.json
git diff --check -- tools/cmd/validate-local-benchmark-tier1/main.go \
  tools/cmd/validate-local-benchmark-tier1/main_test.go \
  docs/spec/telemetry/zero_heap_benchmark_policy.md
graphify update .
```

Failed outside MEM-3 scope:

```sh
GOCACHE=$(pwd)/.cache/go-build-zero-heap-docs go run ./tools/cmd/repo verify-docs --manifest \
  docs/generated/manifest.json
```

Failure:

```text
verify-docs: lib/core/block/block.tetra: effects metadata mismatch: got alloc, mem want none
```

The failure is not caused by the zero-heap validator or policy files, but it remains a final
verification risk for MEM-12.

## Remaining Work

MEM-4 is still open: dedicated zero-heap microbenchmarks must either be added outside the comparable
Tier 1 matrix or the plan must record a final placement decision with evidence.
