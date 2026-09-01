# Surface Host implementation-boundary successor v1

Decision ID:
`ADR-SURFACE-HOST-IMPLEMENTATION-BOUNDARY-SUCCESSOR-V1`

Status: `ACTIVE_NORMATIVE_SUCCESSOR`

Owner: `V1-100`

Predecessor:
`docs/contracts/release/v1-authority-manifest.v97.json`

Predecessor SHA-256:
`2264b5a5173ad6b0303506122b6d9bf886837e42661c9d511186d10cff3734c4`

## Reproduced counterexample

The V97 V1-050 implementation producer owns 60 outputs. Forty-seven of their
task-I/O and local-output catalog rows are evidence-only. The product
controller therefore rejects the first such edge before it creates a private
stage:

```text
implementation output edge "docs/contracts/surface/a11-lt1-n100-cap-v3.schema.json" lacks a task-owned writable path
```

Changing only those phases would still leave an impossible product task.
V1-050 must source-build the private Surface Host closure offline. The active
Surface Host contract requires the exact toolchain lock, authenticated source
lock, source CAS, capsule tree, and independent acquisition receipt. V97
requires only V1-000 implementation and declares none of those direct task-I/O
inputs. The lock instance and all causal source and capsule artifacts remain
evidence outputs and are absent. V1-050 cannot derive or simulate them.

## Selected repair

V98 makes exactly the forty-seven implementation-producer outputs available
and consumable during implementation. It does not change their owner or
producer edge. It keeps `reports/v1_0/surface/base-waves.json` evidence-only
and bound to `V1-050.producer.0`.

V98 adds `V1-000#evidence:DONE` as a V1-050 implementation predecessor. It
also adds eight generated, digest-bound, read-only implementation inputs:

1. the V1-000A source-lock v2 schema;
2. the V1-000 toolchain-lock v2 schema;
3. the V1-000A source-lock v2 instance;
4. the V1-000 toolchain-lock v2 instance;
5. the V1-000 independent acquisition receipt;
6. the V1-000 published capsule tree; and
7. both V1-000A authenticated source-CAS roots.

The two schemas are implementation-available. The other six inputs remain
evidence-available. All eight are consumed only during V1-050 implementation.
No compatibility path, alias, ambient tool, network fallback, stale receipt,
mock source tree, or guessed lock is permitted.

## Invalidation and scheduling

The successor invalidates the exact transitive phase closure rooted at
`V1-050#implementation`. It preserves completed V1-063A and all work outside
that closure. V1-050 is not ready after this repair because V1-000 evidence is
not done. The next repository-local phase in canonical order is
`V1-064Q#implementation` at `(1,29,19,V1-064Q)`.

This successor supplies no source capture, source CAS, compiler build,
capsule equality, toolchain lock, Surface Host implementation, product
evidence, external capability, publication, release, credential, signature,
or legal evidence.

## Normative projection

<!-- BEGIN SURFACE_HOST_IMPLEMENTATION_BOUNDARY_SUCCESSOR_V1 -->
```text
schema=tetra.surface.surface-host-implementation-boundary-successor.v1
decision=ADR-SURFACE-HOST-IMPLEMENTATION-BOUNDARY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v97.json
predecessor_sha256=2264b5a5173ad6b0303506122b6d9bf886837e42661c9d511186d10cff3734c4
predecessor_source_commit=addb601ab60f2e27eca6af2ed63b66f7f0abf6eb
task_id=V1-050
source_phase=V1-050#implementation
next_ready_phase=V1-064Q#implementation
implementation_predecessor_added=V1-000#evidence:DONE
implementation_producer=V1-050.implementation_producer.0
implementation_output_count=60
repaired_output_count=47
repaired_output_set_sha256=9d7bd3800dbe2fa30ca591ca1cf43416755f2a78038a1b678cc77d56b9c4a295
repaired_availability_phase=implementation
repaired_consumption_phase=implementation
evidence_report=reports/v1_0/surface/base-waves.json
evidence_report_phase=evidence
evidence_report_producer=V1-050.producer.0
added_input_count=8
added_input_set_sha256=62e37e209d0720fe9433aa5326ae1a898f58eb361eabf6657d46d66e15408900
added_input_1=V1-000A|implementation|docs/contracts/release/native-bootstrap-source-lock.v2.schema.json
added_input_2=V1-000|implementation|docs/contracts/release/toolchain-lock.v2.schema.json
added_input_3=V1-000A|evidence|docs/release/v1_0/native-bootstrap-source-lock.v2.json
added_input_4=V1-000|evidence|docs/release/v1_0/toolchain-lock.v2.json
added_input_5=V1-000|evidence|reports/v1_0/provenance/native-toolchain-v16/acquire.v1.json
added_input_6=V1-000|evidence|reports/v1_0/provenance/native-toolchain-v16/publication-staging
added_input_7=V1-000A|evidence|reports/v1_0/provenance/native-toolchain-v16/source-amd
added_input_8=V1-000A|evidence|reports/v1_0/provenance/native-toolchain-v16/source-intel
output_owner_change=NONE
command_output_edge_change=NONE
focused_command_change=NONE
invalidation_source=V1-050#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
```
<!-- END SURFACE_HOST_IMPLEMENTATION_BOUNDARY_SUCCESSOR_V1 -->
