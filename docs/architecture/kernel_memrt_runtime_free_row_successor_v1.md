# Kernel-to-memrt Runtime owner successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v64.json`
- SHA-256: `62d8c30a5aca1ee90c7631440494fed630a25ff42f3c6f23b0d5fd5077890172`

## Observed contradictions

V64 requires V1-042 to initialize all five 64-byte
`RuntimeDomainOwnerSlotV1` rows. It also requires every row to have a nonzero
generation and subsystem digest loaded only from the exact final TD-003-O
union. The same task leaves handles two through five unpublished. The final
union contains only rows selected by the closed requirement bits and forbids
extra rows. A Kernel-only combined image therefore has no authoritative digest
for unpublished handles two through five.

V64 also requires the Runtime handle-one receipt to contain the digest of an
exact upstream subsystem terminal proof. The generated entry wrapper already
hands the coordinator one exact 192-byte post-Kernel-shutdown record, but V64
does not name that record as the handle-one proof preimage. Copying the
KERNEL_COMBINED contract digest into the terminal-proof field is not an
upstream terminal proof and violates the implementation-defined-preimage ban.

## Canonical FREE rows

V65 supersedes only the state-independent generation and digest statements for
an unselected Runtime owner row. The canonical FREE encoding is exact:

| Offset | Bytes | Value |
| ---: | ---: | --- |
| 0 | 4 | `state = FREE(0)` |
| 4 | 4 | exact zero-based row ordinal `0..4` |
| 8 | 8 | `generation = 0` |
| 16 | 8 | `domain_handle = 0` |
| 24 | 8 | `allocator_authority = 0` |
| 32 | 32 | zero subsystem-contract digest |

V1-042 initializes all five ordinal identities. It activates handle one from
ordinal zero. Handles two through five remain canonical FREE. An unselected
row does not authorize a digest and must not cause an extra TD-003-O union row.

The task that owns a selected handle must first validate its exact canonical
FREE row. It then changes only that row to `INITIALIZING`, installs a nonzero,
nonwrapping generation and the exact selected digest from the current final
union, opens the exact Memory pair, and publishes `ACTIVE` only after all row
fields validate. A wrong ordinal, nonzero FREE field, absent union row, mixed
generation, digest substitution, extra union row, or activation of another row
fails before Memory or row mutation.

Terminal Runtime scans accept canonical FREE only for handles absent from the
closed used-handle mask. They require the existing nonzero generation, exact
digest, `QUIESCING` state, and zero pair for each selected handle. Receipts
exist only for selected handles and remain in numeric handle order.

## Exact handle-one terminal proof

The existing 192-byte entry-wrapper handoff is named
`KernelCombinedTerminalProofV1`. The wrapper serializes it only after Kernel
shutdown returns `OK`, Runtime handle one changes from `ACTIVE` to `QUIESCING`,
its Memory pair closes successfully, and both pair words become zero. Its exact
little-endian layout is:

| Offset | Bytes | Value |
| ---: | ---: | --- |
| 0 | 4 | `abi_version = 1` |
| 4 | 4 | `proof_bytes = 192` |
| 8 | 8 | bound typed-owner class mask, exact `0x0e` |
| 16 | 8 | present external-owner mask, exact `0x1c` |
| 24 | 24 | REQUEST base, exact mapping bytes `4,198,400`, generation `1` |
| 48 | 24 | ISLAND base, exact mapping bytes `8,392,704`, generation `1` |
| 72 | 24 | RUNTIME base, exact mapping bytes `4,096`, generation `1` |
| 96 | 32 | exact REQUEST layout digest from the bound descriptor |
| 128 | 32 | exact ISLAND layout digest from the bound descriptor |
| 160 | 32 | exact RUNTIME layout digest from the bound descriptor |

The coordinator validates every field before external-owner scanning. It uses
`SHA-256` of these exact 192 bytes as the Runtime handle-one
`terminal_proof_digest`. It must not copy the KERNEL_COMBINED contract digest,
hash a predicate, or create another proof preimage. The private evidence
producer serializes this exact preimage with the Runtime receipt. It can
reconstruct the same bytes from the authenticated freeze-set and external-plan
records, then must prove byte equality and the same digest before accepting the
run.

## Invalidation and continuation

The source phase is `V1-042#implementation`. V65 invalidates exactly its
transitive phase descendants. It preserves bootstrap trust and completed work
outside that closure. The next canonical phase remains
`V1-042#implementation`.
