# Tetra v1 Native Toolchain Capsule V15

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V15`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v14.md`

Parent SHA-256: `dd86727653539814c917db9309334efd423f722cdb88e0da881d992c7efdab3a`

Design record:
`docs/plans/2026-07-23-native-toolchain-v15-build-publication-closure-design.md`.

## Scope and precedence

V15 is a bounded implementability successor. Every V14 source byte, source
identity, authentication and transport rule, patch, repair row, Phase-P cell,
lane, task, capability boundary, and nonclaim remains selected.

V15 replaces only:

1. the final local A8 publication ABI and transaction with the complete
   descriptor/WAL contract of
   `TD-010F-A8-PRODUCT-CAPSULE-V3-P339`; and
2. the static-to-executable recipe boundary described below.

For publication semantics, P339 remains normative except for two mechanically
proved constructibility repairs frozen here: descriptor roles are not limited
to the four mandatory root/lock observations because P339 itself requires
claim-parent, receipt-parent, archive-directory, and journal identities; and a
FAILED or UNEQUAL_CONFLICT attempt that never reserved a generation carries
null `generation` and `generation_record` in its transaction receipt.
The same early-failure arm carries null `candidate`: the publisher must not
synthesize candidate bytes that were never sealed in the journal. Successful
receipts require all three values. Publisher paths use the real hyphenated
`/root/publish-a8-product-binding` spelling.
Successful arms still require both values. These repairs preserve P339
durability, identity, commit, and recovery semantics and remove impossible
schema states.

One further forward-progress repair is mandatory. P339 says every precommit
WAL state advances to FAILED_PRECOMMIT, but a capsule-keyed immutable claim
installed before the commit point cannot be deleted or reused at a new
generation. Failing `GENERATION_RESERVED`, `CLAIM_INSTALLED`, or
`IMMUTABLE_POINTER_INSTALLED` would therefore permanently wedge that capsule.
V15 resumes any byte-equal PREFLIGHT_VALIDATED-or-later attempt forward under
the same verified lock and immutable attempt identity. Only INDEX_ONLY or an
empty attempt without the sealed preflight bindings may terminate
FAILED_PRECOMMIT. No accepting object is rolled back or replaced.

## Final P339 materialization

The release schema root contains the complete closed P339 family:

```text
descriptor-identity.v2
publication-root-capability.v2
a8-product-publication-lock.v2
a8-product-claim-target.v1
acceptance-receipt.v2
a8-product-publication-claim.v2
a8-product-attempt-index-row.v2
a8-product-archive-binding.v1
a8-product-attempt-terminal-summary.v1
a8-product-journal-entry.v2
a8-product-transaction-outcome.v2
a8-product-publication-step.v2
a8-product-publication-transaction.v2
```

The publisher owns only the local immutable binding transaction. It uses the
fixed inherited descriptor profile from command row 7, descriptor-only
`statx(AT_EMPTY_PATH)`, openat2 confinement, an exclusive permanent OFD lock,
durable immutable attempt indices, append-only WAL entries installed by
`O_TMPFILE` plus `linkat(AT_EMPTY_PATH)`, the one current-pointer commit point,
a non-self-certifying receipt, and forward-only terminal archive recovery.

The active row-7 roles are:

```text
PUBLICATION_ROOT, STAGING_ROOT -> publication-root-capability.v2
GENERATION -> a8-product-publication-generation.v1
CLAIM -> a8-product-publication-claim.v2
POINTER -> a8-product-publication-pointer.v1
TRANSACTION_RECEIPT -> a8-product-publication-transaction.v2
```

The historical `directory-capability.v1`,
`a8-product-claim.v1`, and `a8-product-current-pointer.v1` aliases are not V15
publication roles.

The V14 `native-command-source-registry.v1.json`,
`a8-product-publication-lock.v1`, `acceptance-receipt.v1`, and
`a8-product-publication-claim.v1` bytes remain immutable replay inputs. V15
publishes V2 successors for all four surfaces; no V1 object is edited in
place.

## Executable-recipe boundary

V14's zero-command object is a static source/acquisition expectation and is not
an executable compiler recipe. V15 never fills it with guessed future output
digests or ambient host tools.

The executable-recipe successor separates:

- immutable command topology and typed object references;
- current source-lock and G0 command-source bindings;
- concrete prior-output bindings observed during the same sealed build.

A command may execute only a recomputed G0 binding, an admitted source-lock
member, or an earlier command output named by an acyclic dependency edge.
Every concrete executable and read binding is rehashed before `execveat`;
every write is new, descriptor-confined, read back, and rebound before it may
feed a successor. The materialized graph is nonempty, single-job, total over
declared I/O, and contains the complete Phase-C, Rust, Go, five-lane, and test
closure.

This record authorizes the versioned successor interface. It does not assert
that source-built output bytes exist before the required two-site capture and
host-pair capabilities.

## Failure and nonclaims

Unsupported or drifting descriptor identity, mount mismatch, aliasing,
malformed attempt residue, index gap, illegal WAL transition, unsupported
unnamed-object install, stale predecessor, unequal existing bytes, durability
failure, or recovery ambiguity fails closed with the exact P339 class.

No source capture, G0 executable binding, host qualification, build,
byte-equality, review, accepted binding, local publication, RC/final release,
credential, signature, or legal evidence is supplied by this architecture
successor.
