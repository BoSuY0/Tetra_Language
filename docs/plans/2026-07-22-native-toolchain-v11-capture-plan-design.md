# Native Toolchain V11 capture-plan design

## Problem

Native Toolchain V10 closes the fd-only row 2 transport and authentication
boundary, but the inherited V3 recipe/source-lock model is not constructible.
`NativeBootstrapRecipeV2.source_rows` accepts only complete
`SourceLockRowV2` values, while the selected Debian and live-bootstrap source
closures are required to be derived from authenticated indexes during capture
and must not be invented before capture. The receipt text simultaneously
requires the recipe and observed source rows to have identical cardinality and
order. The final `NativeBootstrapSourceLockV2` is permitted only after two
independent site receipts agree, so it cannot be a static G0 input to either
site producer.

There is a second closed-set contradiction. V1-000A declares
`tools/cmd/verify-native-bootstrap-capture/main.go` as an implementation
output, but the exhaustive Native command registry contains exactly fourteen
paths and omits that verifier. The retained verifier is path-based, consumes a
final source lock before checking the site receipts that are supposed to
produce it, and therefore also contains a source-lock digest cycle.

## Hard constraints retained

- The literal upstream identities, authentication rules, Debian resolver,
  live-bootstrap reachability algorithm, normalized Git archive rules and
  terminal Rust identity remain exactly those selected by Native V3/V10.
- A static expected acquisition plan is not a source lock and never carries
  `V1_000A_AUTHENTICATED`.
- Each site producer remains fd-only, single-attempt, capability-bound and
  receipt-last. It may emit only an immutable CAS, response set and candidate
  receipt.
- The final source lock is emitted only after an independent verifier compares
  both complete candidate locks, both CAS manifests and every semantic row.
- Historical V2 recipes, V1 site receipts and V3-V10 authority bytes remain
  immutable and nonpromotable.
- No source, lease, network observation, capture PASS or promotion evidence is
  fabricated by this repair.

## Selected design

V11 introduces a static `NativeBootstrapAcquisitionPlanV1` and a versioned
`NativeBootstrapRecipeV3` instead of overloading final source-lock rows.

The acquisition plan contains two ordered collections:

1. literal acquisition rows with exact locator, size, digest,
   authentication-object and VCS/index identities; and
2. closed derivation rules for
   `DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1`,
   `LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1`, and
   `NORMALIZED_GIT_ARCHIVE_V1`.

Each derivation rule binds its authenticated roots, exact algorithm token,
ordered root set, output-row namespace, limits and invalidation consumers.
It does not contain future observed package/archive rows. The plan is a static
expectation and has no evidence or authenticated-source claim.

`NativeBootstrapRecipeV3` replaces `source_rows` with one complete acquisition
plan and otherwise retains the patch, phase, chain, command, test, lane, limit
and nonclaim closures. Row 2 accepts only this schema and exact V11 registry.

Each site emits `NativeBootstrapCaptureReceiptV2`. It embeds the recipe,
transport response set, CAS root and a complete candidate
`NativeBootstrapSourceLockV2`. Candidate rows use
`AUDIT_BYTES_VERIFIED`; they cannot feed a host or product consumer. The
candidate lock must equal the deterministic expansion of the acquisition
plan, including every derived Debian/live-bootstrap row and normalized Git
archive.

The independent `verify-native-bootstrap-capture` command becomes registry
row 14 with an exact fd-only ABI. It consumes both sealed V2 receipts and both
read-only CAS roots, replays plan expansion and authentication equality,
requires transport-disjoint sites, and writes the final source lock, source
authentication matrix, pinned Sigstore trust object and verification receipt.
It upgrades rows to `V1_000A_AUTHENTICATED` only after all comparisons pass and
publishes outputs transactionally with the verification receipt last.

The active command registry therefore has fifteen rows. Existing row IDs stay
unchanged except where their exact schema/decision/failure closure changes;
the outer registry identity and every consumer binding advance to V11.

## Rejected alternatives

- Pre-materializing derived package rows: violates the signed-index derivation
  rule and fabricates future capture bytes.
- Treating the final source lock as G0: creates a causal cycle and an
  authentication claim without two site receipts.
- Keeping the verifier outside the exhaustive registry: violates the closed
  implementation path set and permits an ambient executable.
- Reusing the legacy path-based verifier: retains the source-lock digest cycle
  and bypasses the fd-only publication boundary.
- Widening `SourceLockRowV2` with nullable derivation fields: mixes static
  instructions with observed authenticated rows and permits invalid union
  combinations.

## Verification gates

- Schema mutation tests reject mixed literal/derivation arms, observed rows in
  the static plan, candidate rows marked authenticated and final rows marked
  audit-only.
- Registry tests require exactly fifteen ordered executable/source pairs and
  the exact row 14 fd map.
- Row 2 tests prove deterministic plan expansion dispatch and no final-lock
  publication.
- Verifier tests prove site/CAS/plan equality, disjoint transport identity,
  transactional output order and empty rollback on every mismatch.
- Product Orchestration V11 must retain 140 product plus six bootstrap tasks,
  286 acyclic phase nodes and immutable V10 predecessor bytes.
- Real source bytes, two site leases and final promotion remain explicit
  external evidence gates.
