# Pre-Actor Safety Foundation Checkpoint

```yaml
schema: tetra.safety.pre_actor_foundation_checkpoint.v1
base_memory_core_merge: 3d101fbc3e1d8d9a9710c44725372ea086287c9c
ssc_t08: 73913f15e42d5f1c56b4e5b506027c73ad143d33
ssc_t09: ca85aedfe8bfbaee79b941c12d347e39eb2c1ad1
ssc_t10: 4567d1bb8a37bbc5819cd5bf24979b8691aeb10e
ssc_t11: fdd2426c3965735e4e7a0c680f97321065c495c0
ssc_t12: 19e0e4a87708cd4fbe1c7fb1727189456c4490de
ssc_t13: 2c0feb0da475f2667878288527564f002b60e76c
inherited_broad_blockers: documented
actor_branch_allowed: true
release_approval: false
security_signoff: false
```

## Scope

This checkpoint freezes the local semantic foundation that Actor Core v1 may
build on. It is not a release, not a security approval, and not a tag.

Actor Core v1 may begin from this checkpoint.

Remaining SSC-T14+ work is deferred to hardening unless directly required by
actor implementation.

## Foundation Commits

- **Phase:** Memory Core merge
  - **Implementation commit:** `3d101fbc3e1d8d9a9710c44725372ea086287c9c`
  - **Final evidence commit:** same
  - **Status:** foundation base

- **Phase:** SSC-T08 interprocedural fixed point
  - **Implementation commit:** `73913f15e42d5f1c56b4e5b506027c73ad143d33`
  - **Final evidence commit:** same
  - **Status:** pass

- **Phase:** SSC-T09 `.t4i` contract metadata
  - **Implementation commit:** `7cb90dc9a98fc3705d30ee4cec5c33bd08a676d6`
  - **Final evidence commit:** `ca85aedfe8bfbaee79b941c12d347e39eb2c1ad1`
  - **Status:** pass with inherited baseline blockers

- **Phase:** SSC-T10 TOBJ contract digest integrity
  - **Implementation commit:** `16a5a7c1fcd9d0ae5c5376da0c905801bc5eb31e`
  - **Final evidence commit:** `4567d1bb8a37bbc5819cd5bf24979b8691aeb10e`
  - **Status:** pass with inherited baseline blockers

- **Phase:** SSC-T11 async suspension safety closure
  - **Implementation commit:** `fdd2426c3965735e4e7a0c680f97321065c495c0`
  - **Final evidence commit:** same
  - **Status:** pass

- **Phase:** SSC-T12 callable contract consolidation
  - **Implementation commit:** `5237aafc08dd02146945c2adb5cd4329fedebc02`
  - **Final evidence commit:** `19e0e4a87708cd4fbe1c7fb1727189456c4490de`
  - **Status:** pass with inherited baseline blockers

- **Phase:** SSC-T13 deterministic cleanup plan
  - **Implementation commit:** `2c0feb0da475f2667878288527564f002b60e76c`
  - **Final evidence commit:** same
  - **Status:** delta-clean pass with inherited baseline blockers

## Inherited Blockers

Inherited broad-suite blockers are documented in:

- `docs/reviews/safety-semantics/t09-baseline-delta.md`
- `docs/reviews/safety-semantics/t10-baseline-delta.md`
- `docs/reviews/safety-semantics/t12-baseline-delta.md`

The inherited classes remain out of scope for this checkpoint:

- flow fixed-point convergence failures;
- ownership diagnostic mismatches;
- resource provenance diagnostic gaps;
- capsule/effects diagnostic mismatches;
- selective-import actor payload failures;
- CLI smoke wrappers over the same compiler diagnostics.

SSC-T13 did not add a new delta document because its broad failure set matches
the SSC-T12 inherited delta record. Its plan-minimum source/runtime regex
commands also expose only inherited failures already listed in the same delta
record: `TestDeferRunsWhenLoopScopeExitsByContinue` and
`TestIslandFinalizationRejectsStructFieldMergeAmbiguity`.

## Actor Branch Policy

Actor Core v1 may start from this checkpoint branch only:

```text
checkpoint/pre-actor-safety-foundation-v1
```

The actor branch may implement typed local actors, typed local messages,
ownership-checked transfer, bounded mailbox semantics, mailbox memory-domain
accounting, lifecycle state, deterministic shutdown/cleanup, minimal
supervision, and evidence gates.

The actor branch must not treat this checkpoint as approval for release,
security signoff, public syntax changes, Memory Core schema changes, optimizer
proof-rule changes, `.t4i` schema changes, `.tobj` schema changes, distributed
actors, or SSC-T14+ hardening work.

## Validation Evidence

Checkpoint validation should be run at the checkpoint commit:

```sh
go test -buildvcs=false ./compiler/internal/t4iface -count=3
go test -buildvcs=false ./compiler/internal/format/tobj -count=3
go test -buildvcs=false ./compiler/tests/callables/... -run \
  'CallableContractConsolidation|Callable|Closure|Capture' -count=3
go test -buildvcs=false ./compiler/tests/semantics -run \
  'AsyncAwaitBoundary|DeterministicCleanupPlan|Cleanup|Await|Callable' -count=3
go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json
git diff --check
git status --porcelain=v1 --untracked-files=all
```

No release tag, push, or security signoff is created by this document.
