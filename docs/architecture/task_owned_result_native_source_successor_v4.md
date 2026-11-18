# Post-validator Task native source successor v4

## Status and predecessor

This document succeeds
`docs/architecture/task_owned_result_native_source_successor_v3.md`. The v3
document and implementation remain unchanged. This successor is unselected.
It grants no source admission, runtime selection, terminal authority, or
final-image permit.

## Corrected activation point

The v3 source leaf embedded the fresh-entry activation snapshot. That snapshot
requires `ActorSlot.dispatch_count` at offset 264 to be zero. The exact Task
validator is the sole owner of the `0 -> 1` transition. The leaf then requires
the same field to be one. A source leaf that runs after the validator cannot
satisfy both checks.

The v4 leaf uses a replayed post-validator activation snapshot. It preserves
all other P68 and P61 checks, register results, ticket identity, lifecycle
identity, mapping identity, locator identity, and candidate identity. It changes
the dispatch requirement to exactly one. Zero, two, and all other values fail.

## Validator-order proof

The constructor-owned scheduler state contains a one-way proof word at offset
464. Construction initializes it to `CONSTRUCTED(1)`. The protected caller
changes it to `PUBLISHED(2)` only after the exact validator returns. The v4
snapshot atomically consumes `PUBLISHED(2) -> CONSUMED(3)`. A terminal recheck
accepts only `CONSUMED(3)`. No other closed object writes these values.

The proof does not replace the validator. It only proves call order. A caller
that writes dispatch count one without the validator still lacks the published
proof and fails.

## Replay and object identity

`BuildTaskOwnedSourceLeafV4` first rebuilds and verifies the complete v3 leaf.
It appends one owned v4 snapshot and retargets exactly the two direct calls to
the unique v3 snapshot. It adds one `RelocDataDisp32` reference to
`__tetra_task_owner_native_state_v3`. It preserves the checked source, PLIR,
P61 row, candidate layout, external call edges, and private locator site.

The v4 manifest binds the v3 manifest digest, the v4 activation digest, the
complete Code digest, all relocations, the proof displacement, and the existing
source identities. `VerifyReplayV4` reconstructs and compares the complete
artifact. Equal source text or a copied digest is not replay authority.

## Evidence boundary

Native tests prove the original v3 contradiction, v4 acceptance after the
validator, and rejection of dispatch counts zero and two. They also reject a
count of one without the validator-order proof. Package A's isolated native
route reaches positive handoff with this successor. Packages B and C must still
join the terminal transaction and final-image placements before admission.
