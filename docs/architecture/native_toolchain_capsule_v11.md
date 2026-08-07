# Tetra v1 Native Toolchain Capsule V11

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V11`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v10.md`

Parent SHA-256: `42cccf9b04ab9fedb098902b168c9a8c02b5d3007dc7f3fd350f742378f0ea28`

Design record:
`docs/plans/2026-07-22-native-toolchain-v11-capture-plan-design.md`.

## Scope

V11 is a bounded implementability successor. It changes only the capture-plan,
candidate-receipt and independent pair-verification boundary found
nonconstructible after V10 row 2. Every V3-V10 source identity,
authentication rule, terminal Rust value, build topology, product task ID,
external capability boundary and nonclaim remains selected unless this record
states an exact mechanical successor.

## Counterexample

`NativeBootstrapRecipeV2.source_rows` requires complete observed
`SourceLockRowV2` values before capture. Debian and live-bootstrap rows must
instead be derived from authenticated indexes during capture and are forbidden
from being invented before it. The V3 receipt rule then equates recipe and
observed row cardinality, while the final source lock may be published only
after two independent site receipts agree. No value can satisfy all three
requirements.

The roadmap also owns `verify-native-bootstrap-capture`, but the exhaustive
fourteen-path registry omits it. The retained path-based verifier consumes a
final source-lock digest before checking the two receipts that produce that
lock. This is both an unregistered executable and a digest cycle.

## Static acquisition authority

`NativeBootstrapAcquisitionPlanV1` is a static expectation, never a source
lock. It contains the complete literal rows selected by V3/V10 and exactly
three ordered `SourceDerivationRuleV1` values:

1. `DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1`;
2. `LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1`; and
3. `NORMALIZED_GIT_ARCHIVE_V1`.

Each rule binds ordered root source IDs, an ordered closed parameter vector,
an output-row limit and the complete direct/invalidation consumer closure.
Literal rows in this plan have `AUDIT_BYTES_VERIFIED`. A plan containing
`V1_000A_AUTHENTICATED`, an observed package row, a fourth rule, a reordered
rule, an unknown parameter or a copied identity rejects.

The schema is
`docs/contracts/release/native-bootstrap-acquisition-plan.v1.schema.json`.

## Recipe and candidate receipt

`NativeBootstrapRecipeV3` replaces V2 `source_rows` with one complete
`acquisition_plan`; all patch, environment, phase, Rust, Go, command, test,
lane, limit and nonclaim fields remain closed. Its schema is
`docs/contracts/release/native-bootstrap-recipe.v3.schema.json`.

Each site row 2 producer emits `NativeBootstrapCaptureReceiptV2`. The receipt
embeds the V3 recipe, complete transport/CAS closure and one candidate
`NativeBootstrapSourceLockV2`. Every candidate row is exactly
`AUDIT_BYTES_VERIFIED`; no candidate is consumable by host qualification,
build, lane, review or publication. Its schema is
`docs/contracts/release/capture-receipt.v2.schema.json`.

The candidate lock is the deterministic expansion of the plan. Literal rows
remain in declared order; derived rows use the exact V3 Debian resolver,
live-bootstrap reachability order and normalized Git archive algorithm. An
omitted, extra, duplicate, reordered, unbounded or unauthenticated derived row
rejects before candidate receipt publication.

## Independent two-site verifier

The active Native command registry contains fifteen rows. Row 14 is
`verify-native-bootstrap-capture`, role `INDEPENDENT_VERIFIER`, Go binding,
empty sandbox, no network and this exact argv:

```text
tools/cmd/verify-native-bootstrap-capture
--intel-receipt-fd=3
--amd-receipt-fd=4
--recipe-fd=5
--intel-cas-root-fd=6
--amd-cas-root-fd=7
--source-lock-fd=8
--authentication-matrix-fd=9
--trusted-root-fd=10
--receipt-fd=11
```

Fds 3 through 5 are sealed read-only regular files. Fds 6 and 7 are read-only
directory descriptors. Fds 8 through 11 are new write-only regular files.
The verifier receives no repository root, path lookup, HOME, credential,
proxy, network, compiler or mutable input.

It recomputes both receipt IDs, candidate-lock IDs, source-digest sets,
transport rows, CAS manifests and every referenced object. It requires
`HOST_I` versus `HOST_A`, distinct receipt/response/CAS identities, equal
recipe and expanded semantic rows, exact authentication objects and equal
candidate bytes outside site/transport fields. It then writes, in order, the
final `NativeBootstrapSourceLockV2`, authentication matrix, pinned Sigstore
trust object and verification receipt. The final receipt is written last.

Only this verifier changes complete rows from `AUDIT_BYTES_VERIFIED` to
`V1_000A_AUTHENTICATED`. Failure truncates every output, leaves no named
publication and emits one bounded failure receipt when fd 11 remains usable.
Closed failures are `CAPTURE_SITE_IDENTITY_MISMATCH`,
`CAPTURE_PLAN_EXPANSION_MISMATCH`, `CAPTURE_CAS_MISMATCH`,
`CAPTURE_AUTHENTICATION_MISMATCH`, `CAPTURE_TRANSPORT_NOT_DISJOINT`,
`CAPTURE_OUTPUT_PUBLICATION_FAILED`, and `NATIVE_SCHEMA_MISMATCH`.

## Invalidation and nonclaims

V11 invalidates the active Native authority, recipe role, capture receipt role,
outer registry identity, row 2 registry binding, all pair-verifier consumers
and Product Orchestration generation. V10 and every predecessor remain
byte-identical historical authority.

This decision provides no source bytes, CAS, capture PASS, source lock, site
lease, capability receipt, G0 executable binding, host qualification, build,
review, accepted binding or promotion evidence. Static fixtures remain
`STATIC_FIXTURE`; registry evidence remains `STATIC_EXPECTATION` until all
fifteen real source/build bindings exist.
