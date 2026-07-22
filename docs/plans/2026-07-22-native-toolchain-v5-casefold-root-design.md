# Native Toolchain V5 exact collision and root-row design

## Status and authority

This is the second bounded implementability repair authorized by section 7 of
`2026-07-20-tetra-v1-single-agent-implementation-prompt.md`. The exact pinned
archive disproves two inherited extraction assumptions after V4 corrected its
entry cap, so autonomous versioned adjudication is required before row 4 can
produce a valid object.

Parent authority is `docs/architecture/native_toolchain_capsule_v4.md`,
decision `TD-010F-A8-PRODUCT-CAPSULE-V4`, SHA-256
`3e299a5c6470e188d7822452f38c123612bb293e0c2857a0839b76bc1fdd935d`.

## Reproducible counterexamples

The exact Rust 1.97.1 member table contains 323,914 entries and ten pairs of
distinct raw paths with equal Unicode-NFC case-fold keys. V3 section 16.3 and
V4 section 4 require all case-fold collisions to reject, so the exact archive
still cannot produce a positive tree under V4. The JCS SHA-256 of the ordered
ten-pair table is
`dbab6c15eb7718bf6900b5b0a64fc322f947f72209bde0248860aa212a3e8a4b`.

The first archive member is the stripped directory
`rustc-1.97.1-src`. Omitting it would yield 323,913 rows and 42,426 directory
rows, contradicting V4's exact 323,914/42,427 schema. Retaining its unstripped
name would contradict the one-root strip rule.

## Alternatives

1. Remove case-fold rejection globally. This silently weakens every archive
   profile and permits unknown collisions.
2. Allow every case-fold collision for terminal Rust. This accepts the pinned
   source but leaves an open-ended, filesystem-dependent collision surface.
3. Version the terminal profile, admit only the exact ten-pair set, require a
   case-sensitive destination with distinct inode identities, and represent
   the stripped root member as the reserved `.` directory row.

Alternative 3 is selected. It preserves complete source rows, bounds the only
exception to exact current bytes, and fails closed on a destination that
cannot represent them distinctly.

## Selected contract

- Profile token: `RUST_1_97_1_SOURCE_V2`.
- Counts and byte/depth limits remain V4-exact.
- Duplicate raw paths, non-NFC paths, Unicode-normalization collisions and all
  case-fold collisions outside the exact ten-pair table reject.
- Every admitted pair must materialize as two distinct descriptor-opened inode
  identities; a case-insensitive destination rejects and is scrubbed empty.
- The stripped top-level directory maps to exactly one `DIRECTORY` row whose
  path is `.` and whose archive mode is retained. `.` is never passed to a
  child-creation syscall; it denotes fd 5 itself.
- Command row 4 changes only its archive-profile token from V1 to V2. Row 13
  retains its isolated historical argv and enforces V2 against the candidate.
- V4 and all predecessors remain immutable; a Product Orchestration V5
  successor binds the new authority and evidence root.

No extraction, G0, capture, build, review, acceptance, publication, release,
or external evidence is inferred by this design.
