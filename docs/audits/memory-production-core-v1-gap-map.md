# Memory Production Core v1 Gap Map

Status: MPC-0 gap map for the Memory Production Core v1 plan.

The map keeps supported claims separate from future work. A gap is not a bug by
itself; it becomes a bug only if the compiler, docs, or reports claim the gap is
already solved.

## Current Gaps

- **Gap:** General representation metadata namespace validator
  - **Status:** partial
  - **Required future MPC:** MPC-3
  - **Conservative behavior now:** Reject known unsupported assignments; do not expose metadata as
    normal user fields.

- **Gap:** Full borrow/lifetime model beyond safe byte views
  - **Status:** future
  - **Required future MPC:** MPC-4
  - **Conservative behavior now:** Keep named lifetimes, generic lifetime parameters, arbitrary
    borrowed aggregates, and FFI lifetimes outside current claims.

- **Gap:** Full mutable alias model
  - **Status:** partial
  - **Required future MPC:** MPC-5
  - **Conservative behavior now:** Reject ambiguous inout/mutable escape and aliasing paths.

- **Gap:** Provenance/resource summaries v2
  - **Status:** partial
  - **Required future MPC:** MPC-6
  - **Conservative behavior now:** Preserve existing summaries, and fall back to conservative
    rejection when summaries are missing.

- **Gap:** Unsafe fact class promotion rules across all unsafe gateways
  - **Status:** partial
  - **Required future MPC:** MPC-7
  - **Conservative behavior now:** Unknown unsafe memory stays `unsafe_unknown`; only verified roots
    may produce bounded metadata.

- **Gap:** Broader raw pointer verified-root operations
  - **Status:** complete_narrow_slice
  - **Required future MPC:** MPC-8
  - **Conservative behavior now:** `core.alloc_bytes` roots are bounded; external pointers remain
    conservative.

- **Gap:** Raw slice gateway hardening for all element widths and targets
  - **Status:** complete_narrow_slice
  - **Required future MPC:** MPC-9
  - **Conservative behavior now:** Raw slices from unknown parts remain external/unknown and require
    unsafe.

- **Gap:** Storage truth across stack/heap/island/regions
  - **Status:** complete_narrow_slice
  - **Required future MPC:** MPC-10
  - **Conservative behavior now:** Do not mark storage as validated unless actual lowering and
    validator agree.

- **Gap:** Function-temp implicit region lowering
  - **Status:** complete_narrow_slice
  - **Required future MPC:** MPC-11
  - **Conservative behavior now:** Linux-x64 can validate `FunctionTempRegion` only when planned and
    actual lowering storage match and lowered IR contains function-temp region enter/make/reset
    evidence. Heap fallback remains evidence-only or conservative.

- **Gap:** Actor/task/request memory boundary production semantics
  - **Status:** complete_narrow_slice
  - **Required future MPC:** MPC-12
  - **Conservative behavior now:** Copy or reject borrowed/unsafe crossings when ownership is
    unclear; actor zero-copy move rows are evidence-only unless production runtime validation
    exists.

- **Gap:** Target capability matrix for memory behavior
  - **Status:** partial
  - **Required future MPC:** MPC-13
  - **Conservative behavior now:** Non-linux-x64 targets remain build/lower/artifact scoped unless
    runtime evidence exists.

- **Gap:** Memory cost model
  - **Status:** future
  - **Required future MPC:** MPC-14
  - **Conservative behavior now:** No performance claim or storage optimization claim without
    validation.

- **Gap:** Memory fuzz/property/stress oracle
  - **Status:** partial
  - **Required future MPC:** MPC-15
  - **Conservative behavior now:** Existing differential/property checks are bounded, not
    exhaustive.

- **Gap:** Production gate and release audit
  - **Status:** future
  - **Required future MPC:** MPC-16
  - **Conservative behavior now:** Do not promote “Memory Production Core v1 complete” until all
    gates pass.

## Immediate Closure

This goal closes the first vertical slice:

- compiler-owned `MemoryFactGraph` v0;
- `tetra.memory-report.v1` schema and validators;
- build integration for `.memory.json` report emission;
- verified-root projection for `core.alloc_bytes`;
- conservative projection for unknown raw pointers.

## Risk Controls

- Reports require `source_fact_id`, so they cannot invent truth.
- Storage and lowering rows require `lowered_artifact_id`.
- `safe_known` cannot be paired with `unsafe_unknown`.
- Validated claims require `validator_status: pass`.
- Planned stack, function-temp region, region, explicit-island, register, or
  eliminated storage that actually lowers as heap cannot be presented as a
  validated storage optimization.
- `FunctionTempRegion` allocation rows require matching actual
  `FunctionTempRegion` lowering plus lowered `IRRegionEnter`,
  `IRRegionMakeSlice*`, and `IRRegionReset` evidence before they can be
  validated.
- Explicit island storage claims require a named lowered island slice, region
  id, lifetime, active island handle, and validator rejection for return escape,
  use-after-free, or double-free paths in the supported IR surface.
- Actor/task/request boundary claims stay compiler-owned and conservative:
  borrowed actor payloads require `.copy()`, typed task String/slice payload
  transfer is not validated by the current payload-less spawn API, request/task
  region views cannot escape their entry scopes, and actor zero-copy report
  rows must remain `evidence_only` without production runtime validation.
