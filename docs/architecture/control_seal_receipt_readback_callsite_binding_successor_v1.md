# Control-seal receipt-readback callsite-binding successor v1

Owner: V1-100

Immutable predecessor:

- docs/contracts/release/v1-authority-manifest.v78.json
- SHA-256: 1432228d3f7d28a28ea7b39bf7e563682a614bc9704e04110854810cb328c020

## Observed contradiction

V78 C12 and L8 require the producer and independent validator to recompute
four receipt-readback callsite digests from the exact C7_R2 program and
terminal callsite manifest. V78 does not define a callsite digest domain or
byte preimage. It does not map the four record fields to manifest callsite
identifiers, operation ordinals, syscall numbers or resolved ELF rows.

The immutable V78 manifest has no receipt-readback-specific C7 callsite ID.
Its controller role has one generic post-Ready object callsite. Multiple
different digests and operation mappings therefore satisfy the same V78
inputs. A producer must invent an unowned preimage, or a validator must
accept four self-reported values. Both choices violate V78 independent
replay.

For the V79 lineage, this successor replaces only the incomplete
receipt-readback callsite meaning. It keeps the exact 768-byte
ControlSealReceiptSealReadbackV2 wire, its V2 digest domain, the 160-byte
runtime receipt, both 64-byte monitor observations and
CandidateReceiptSinkAdoptionV2 unchanged. C12 and L8 remain immutable
historical inputs.

## C13 exact callsite-binding profile

docs/contracts/release/control-seal-capture-contract.v13.schema.json retains
every C12 runtime input, wire record and lifecycle rule. It changes only the
producer and validator executable names to v13, replaces the vague callsite
invariant, and adds ControlSealReceiptReadbackCallsiteBindingV1.

The profile has target linux-x64, role CONTROLLER, selected program C7_R2,
and these exact ordered mappings:

| Ordinal | Record field | Syscall | Manifest callsite ID |
|---:|---|---:|---|
| 0 | before_fstat_callsite_sha256 | 5 (fstat) | C7_RECEIPT_READBACK_BEFORE_FSTAT |
| 1 | pread64_callsite_sha256 | 17 (pread64) | C7_RECEIPT_READBACK_PREAD64 |
| 2 | after_fstat_callsite_sha256 | 5 (fstat) | C7_RECEIPT_READBACK_AFTER_FSTAT |
| 3 | seal_readback_callsite_sha256 | 72 (fcntl) | C7_RECEIPT_READBACK_GET_SEALS |

Each callsite digest is:

~~~text
SHA256(
  "tetra.control-seal.receipt-readback-callsite.v1\0" ||
  C7_R2_program_sha256 ||
  terminal_callsite_manifest_sha256 ||
  u32le(operation_ordinal) ||
  u32le(syscall_nr) ||
  u32le(len(manifest_callsite_id_ascii)) ||
  manifest_callsite_id_ascii ||
  resolved_callsite_elf_sha256 ||
  u64le(resolved_callsite_load_bias) ||
  u64le(resolved_callsite_post_ip) ||
  0x0f || 0x05
)
~~~

The manifest ID is printable ASCII. Its length is the exact byte length.
The terminal callsite manifest must contain each ID exactly once in the
controller role and no other role. The controller role must select C7_R2.
The four resolved post-IP values must be distinct. Each row must resolve
against the exact controller ELF bytes with opcode 0f05. The independent
static closure must recompute the exact C7_R2 program digest and exact
terminal callsite manifest digest before it computes any callsite digest.
A path, unresolved manifest row, producer-supplied resolved row or digest-only
binding is forbidden.

The fcntl callsite binds the fixed monitor metadata sequence. The controller
uses that one exact site for F_GETFL, F_GETFD and F_GET_SEALS. The successful
observation order is before fstat, F_GETFL, F_GETFD, pread64, F_GET_SEALS,
and after fstat. C7_R2 must constrain the exact monitor descriptor and
commands. The record still requires access mode O_RDONLY, O_APPEND clear,
FD_CLOEXEC one, seals 15 and stable before and after object metadata.

## L9 independent replay

docs/contracts/release/control-seal-evidence-launch-receipt.v9.schema.json
retains every L8 evidence field and byte meaning. It changes the reservation
replay profile to ControlSealBootstrapReservationReplayV3.

The independent validator first validates the exact C13 runtime input
closure. It parses and resolves the four fixed manifest rows against the
exact controller ELF. It recomputes the C7_R2 program, terminal manifest and
four callsite digests with the C13 preimage. It then performs the unchanged
L8 row-0, stat, runtime-receipt, ReceiptSealReadbackV2 and
CandidateReceiptSinkAdoptionV2 replay. A record field is accepted only when
it equals its recomputed callsite digest.

The active chain is C13->L9->S3->X3->Y2->V3. S3, X3, Y2 and V3 keep their
schema versions because they bind exact capture-contract and launch-receipt
digests without reinterpreting them.

## Required negative coverage

The implementation, producer and validator must reject:

- an absent, duplicate, cross-role, reordered or substituted callsite ID;
- a controller manifest role that does not select C7_R2;
- a changed operation ordinal, record-field mapping or syscall number;
- a changed digest domain, preimage field, ASCII length or ID byte;
- an unresolved, path-resolved, producer-supplied or non-controller ELF row;
- a changed ELF digest, load bias, post-IP, opcode or repeated post-IP;
- a changed C7_R2 program or terminal callsite manifest digest;
- a self-reported or digest-only callsite binding;
- a missing F_GETFL, F_GETFD or F_GET_SEALS observation;
- a changed monitor descriptor, fcntl command, result or observation order;
- an old C12/L8 replay profile or any existing V78 readback failure.

## Invalidation and continuation

The repair source is V1-042S#implementation. V79 invalidates exactly that
phase and its transitive phase descendants. It preserves completed work
outside that closure and immutable V78. The next canonical phase remains
V1-042S#implementation.
