# Closed-Island Auto source admission successor v1

> Some documents that this record names left the repository.
> See [how to read them](../spec/policy/reference_names.md#removed-documents).

## Authority and predecessors

This successor records the Wave 4 turn 2 D1 decision and the turn 3 fatal-path
rule. It authorizes Linux x64
Auto admission of closed-Island source accepted by the closed-product classifier.

Its immutable predecessors are V105, recorded in
`docs/architecture/memory_production_evidence_successor_v1.md`, and the explicit
source-admission receipt in
`docs/plans/2026-09-26-linux-x64-memory-completion.md:553-557`. It supersedes only
the restriction that the closed Island product requires an explicit flag.
It does not edit or restate the predecessor's other contracts.

## Selected behavior

An Auto build may select the closed-Island source route only when
`autoIslandClosedSourceProductEligibleV2` accepts the complete parsed source
product. Unknown modules, operations or features do not acquire this admission.

Source outside the closed product still stops at the exact `ISLANDV2001` gate.
An earlier, stronger source or allocation refusal retains its exact diagnostic.
The explicit `--memory-runtime-v2` lane is unchanged. Every admitted Island birth
is released exactly once on every non-fatal path.

A fatal trap terminates the whole process. The process teardown reclaims every
live Island, and no owner release is required on that path. This rule retains
the live-trap outcome accepted by frozen V105.

Source classification alone does not authorize an executable. The selected
route must retain the checked ownership proof, ordered release guards, physical
CallABI, authenticated source objects and provider objects, and linker checks.
No failed proof may fall back to another native route.

The source classifier is a preliminary source check. A candidate that lacks a
checked ownership or physical proof is outside the admitted native product.
Keep its exact earlier refusal. This includes the existing control-flow,
non-leaf assignment release and unsafe-operation refusals measured against the
pre-wave compiler. A test for one of these boundaries must name that exact
refusal and require no executable output. It must not accept an arbitrary error.

## Acceptance

For each historical Auto gate fixture, determine closed-product membership.
If the source is inside the product, require a successful build, the expected
native result and a balanced Island birth/release trace on every non-fatal path.
For the fatal allocation fixtures, require build success, exit 70, empty stdout,
and exact stderr `island_resource_exhausted\n`. Require no births after the fatal
check and no release counted twice. No other exit code or diagnostic is accepted.
If the source is
outside the product, retain the exact physical gate or its exact earlier refusal.
An arbitrary build or native failure is not an accepted outcome.

The default Island corpus must retain the observable outputs of the pinned
pre-wave compiler. This includes `islands_i32`, `islands_overflow`,
`memory_island_optional_struct_box_service`, `memory_u16_lane_service`,
`for_collection_smoke` and `for_collection_u8_smoke`.

This decision grants no new explicit-v2 shape, default runtime flip, unchecked
physical capability, or release ABI. Other source and runtime gates remain closed.
