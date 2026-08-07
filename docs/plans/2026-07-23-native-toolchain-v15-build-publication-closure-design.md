# Native Toolchain V15 build/publication closure design

## Context

Native Toolchain V14 closes source transport and materializes the 47 literal
source rows, three derivation rules, patch set, eight-cell matrix, and Rust
repair corpus. Two current-byte counterexamples remain:

1. `native-bootstrap-recipe.v3.json` has zero command rows and explicitly
   carries `NO_COMPILER_BUILD`, while command row 1 requires a nonempty
   executable graph.
2. command row 7 names final P339
   `a8-product-publication-transaction.v2`, but the schema and its descriptor,
   attempt-index, WAL, outcome, receipt, archive, and terminal-summary family
   are absent. The row also retains predecessor schema-role aliases for the
   generation, claim, pointer, and root capabilities.

The first counterexample is deeper than an empty array. A
`RecipeCommandRowV2.executable` is an exact `ArtifactBindingV1`, but a static
pre-capture recipe cannot know the byte identity of a source-built compiler
that is produced by an earlier command. Filling the array with guessed hashes,
ambient host executables, a universal wrapper, or placeholders would fabricate
the build path. P339, by contrast, specifies its missing static ABI and Linux
transaction semantics without requiring external source or review evidence.

Implementation replay found two closed-shape contradictions inside those
otherwise complete semantics. P339 requires descriptor identities for owned
claim, receipt, archive, attempt, and journal directories after defining only
four mandatory root/lock observations; therefore the schema must admit those
exact runtime roles. It also requires INDEX_ONLY recovery to transition
directly to FAILED_PRECOMMIT and emit a transaction receipt, while the receipt
unconditionally required a positive generation and generation record that do
not exist at that cut. V15 admits all uppercase descriptor roles and makes the
generation pair nullable only on FAILED/UNEQUAL_CONFLICT arms. Successful arms
remain nonnull. No accepting behavior changes.

Replay also proves that failing an attempt after the immutable capsule-keyed
claim has been installed would strand that claim while generation reuse and
claim deletion are both forbidden. V15 therefore resumes every sealed
PREFLIGHT_VALIDATED-or-later attempt forward from its exact WAL bindings.
INDEX_ONLY/empty attempts may still terminate FAILED_PRECOMMIT. This retains
single ownership and monotonic recovery while avoiding an unrecoverable
namespace wedge.

## Alternatives

### A. Edit V14 objects in place and reuse publication V1

Rejected. It would destroy the reproduced V14 counterexample, retain the
self-certifying V1 receipt and mount-ID defects repaired by P339, and leave
active consumers bound to incompatible schema roles.

### B. Add only the missing transaction schema and keep the old publisher

Rejected. A receipt-only schema does not implement descriptor identity,
durable attempt allocation, append-only WAL, recovery grammar, the sole
current-pointer commit point, or non-self-certifying receipt durability.
It would be a compatibility wrapper around the wrong transaction.

### C. Native V15 coupled successor

Selected. V15 preserves every V14 source byte, source identity, transport
policy, patch, matrix cell, lane, task, and external evidence boundary. It
adds two direct closures:

- the complete final P339 publication schema family and the descriptor-rooted
  row-7 implementation, including crash recovery and exact registry roles;
- a versioned executable-recipe successor that separates static command
  topology from runtime artifact bindings. Runtime binding rows may name only
  a G0-bound command source, a source-lock member, or an earlier command
  output. The materializer recomputes every concrete binding before execution;
  no future output digest appears in a static recipe.

The P339 closure is implementable from current bytes and is completed first.
The executable recipe closure is then specified and implemented against the
real source-lock/CAS interface; positive compiler execution remains
`WAITING_EXTERNAL_CAPABILITY` until the already-required two-site capture and
host-pair inputs exist.

## Publication architecture

V14 registry V1 and the three existing publication V1 schema bytes are
immutable. V15 uses `native-command-source-registry.v2`,
`a8-product-publication-lock.v2`, `acceptance-receipt.v2`, and
`a8-product-publication-claim.v2`; the successor never rewrites a V1 replay
input.

The publisher receives only inherited FDs 10 through 17 from the active
command row. It:

1. validates candidate, qualification, review sets, and source set before any
   accepting mutation;
2. never fabricates a candidate binding during early recovery: an indexed-only
   failed receipt carries null candidate and generation evidence;
3. obtains mount identity only with descriptor `statx(AT_EMPTY_PATH,
   STATX_BASIC_STATS|STATX_MNT_ID)`;
4. opens the permanent no-follow lock beneath FD 10, takes the exclusive OFD
   whole-file lock, and rechecks all four descriptor identities;
5. reconciles every indexed attempt in ordinal order using fresh
   descriptor-relative opens;
6. reserves the next ordinal with `O_TMPFILE` plus
   `linkat(AT_EMPTY_PATH)` and a parent fsync;
7. appends immutable, contiguous P339 WAL entries;
8. installs generation, claim, and immutable pointer before the sole commit
   point, then installs and fsyncs `current.v1.json`;
9. constructs the transaction receipt only from the
   `RECEIPT_PREPARED` basis, makes it durable, exports byte-equal bytes to
   FD 14, and archives the attempt;
10. releases the lock only after terminal archive, identity, receipt, and
   double-read current verification.

All owned names are compile-time literals or recomputed bounded hex/decimal
identities. There is no pathname reopen, symlink traversal, named temporary,
rename-overwrite fallback, ordinal reuse, receipt self-certification, or
rollback after the current-pointer commit.

## Schema and authority migration

V15 materializes closed Draft 2020-12 schemas for:

- descriptor identity and publication-root capability;
- the missing ClaimTarget projection plus corrected acceptance-receipt and
  publication-claim projections required by that target;
- attempt index, archive binding, and terminal summary;
- journal entry and its state-tagged payload union;
- transaction outcome and publication step;
- final publication transaction receipt V2.

The command registry advances to V15 and corrects row 7 to the actual
publication-generation, publication-claim, publication-pointer, P339
capability, and transaction schemas. Product Orchestration V15 mechanically
rebases the active native task consumers and schema store over immutable V14
generation bytes. Historical V14 files remain available through Git
provenance and are never restamped as runtime evidence.

## Failure and recovery

The exact P339 failure classes remain closed. Any unsupported `statx`,
`openat2`, `O_TMPFILE`, `linkat(AT_EMPTY_PATH)`, OFD lock, no-replace rename,
durability operation, schema validation, identity check, WAL transition, or
recovery reconciliation fails closed. A precommit failure may emit `FAILED`
with zero canonical changes. A postcommit interruption never becomes FAILED;
it returns recovery-required failure to the controller and a later invocation
advances the same attempt only forward.

## Verification

Static tests validate every schema with Draft 2020-12, all identity domains,
closed unions, active registry roles, renderer idempotence, and immutable V14
parent digests. Go tests cover descriptor vectors, attempt-ID framing, the
complete reconciliation truth table, legal and illegal WAL transitions,
equal replay, unequal conflict, generation exhaustion, receipt nonrecursion,
every pre-index/commit/receipt/archive crash cut, two fresh restarts, and
concurrent writer serialization. Product orchestration, focused race/vet,
release_v10 discovery, `git diff --check`, and Graphify refresh close the
integration boundary.

This design supplies no source capture, host pair, G0 binding, review,
promotion, RC/final publication, credential, signature, or legal evidence.
