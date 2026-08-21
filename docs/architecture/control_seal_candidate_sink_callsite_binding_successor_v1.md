# Control-seal candidate-sink callsite-binding successor v1

Owner: V1-100

Immutable predecessor:

- docs/contracts/release/v1-authority-manifest.v79.json
- SHA-256: 058d907ee2f01b628d361f6e6ae07a3ef5cfb63c82eda6204fb1110bf7ea96b6

## Observed contradiction

V79 C13 and L9 require the producer and independent validator to recompute
CandidatePrivateSinkReservationV2 and CandidateReceiptSinkAdoptionV2. Their
preimages contain four C5_R2 callsite digests: the pre-PREPARE fd199 fcntl
site, the post-COMMIT pre-dup3 fd199 fcntl site, the dup3(198,199,O_CLOEXEC)
site and the close(198) site.

V79 defines a digest domain and byte preimage only for the four C7_R2
receipt-readback callsites. It does not define a domain or byte preimage for
any C5_R2 callsite digest. It does not map the four reservation and adoption
fields to the C5_ADOPTION_TUPLES manifest rows. In particular, it does not
state whether the two required fd199 checks use one fixed fcntl instruction
twice or two different instructions.

The immutable terminal manifest contains C5_ADOPTION_TUPLES_00, _01 and _02,
but those rows do not define the missing logical mapping or digest preimage.
Multiple different callsite digests therefore satisfy the same V79 inputs.
The producer must invent an unowned preimage, or the validator must accept
digest-only assertions. Both choices violate independent replay.

For the V80 lineage, this successor replaces only the incomplete candidate
sink callsite meaning. It keeps CandidatePrivateSinkReservationV2,
CandidateReceiptSinkAdoptionV2, the exact bootstrap wire, the exact 768-byte
receipt-readback wire and ControlSealReceiptReadbackCallsiteBindingV1
unchanged. C13 and L9 remain immutable historical inputs.

## C14 exact candidate-sink callsite-binding profile

docs/contracts/release/control-seal-capture-contract.v14.schema.json retains
every C13 runtime input, wire record and lifecycle rule. It changes only the
producer and validator executable names to v14 and adds
ControlSealCandidateSinkCallsiteBindingV1.

The profile has target linux-x64, role CANDIDATE and selected program C5_R2.
It defines these exact ordered logical mappings:

| Ordinal | Digest field | Syscall | Manifest callsite ID | Runtime phase |
|---:|---|---:|---|---|
| 0 | candidate_private_sink_reservation.pre_prepare_fcntl_callsite_sha256 | 72 (fcntl) | C5_ADOPTION_TUPLES_00 | before candidate PREPARE_ACK |
| 1 | candidate_receipt_sink_adoption.pre_dup3_fcntl_callsite_sha256 | 72 (fcntl) | C5_ADOPTION_TUPLES_00 | after both COMMIT sends, immediately before dup3 |
| 2 | candidate_receipt_sink_adoption.dup3_callsite_sha256 | 292 (dup3) | C5_ADOPTION_TUPLES_01 | immediately after ordinal 1 |
| 3 | candidate_receipt_sink_adoption.close_source_callsite_sha256 | 3 (close) | C5_ADOPTION_TUPLES_02 | immediately after sink identity proof |

Each logical callsite digest is:

~~~text
SHA256(
  "tetra.control-seal.candidate-sink-callsite.v1\0" ||
  C5_R2_program_sha256 ||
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
C5_ADOPTION_TUPLES_00 is one fixed fcntl instruction that the candidate
invokes exactly twice. Operation ordinals 0 and 1 bind the two different
runtime phases and produce different logical digests. The physical resolved
row is identical for those two operations. No other row reuse is permitted.
The three physical manifest IDs and post-IP values are distinct.

The terminal callsite manifest must contain each physical ID exactly once in
the candidate role and no other role. The candidate role must select C5_R2.
Each row must resolve against the exact candidate ELF bytes with opcode 0f05.
The independent static closure must recompute the exact C5_R2 program digest
and terminal callsite manifest digest before it computes a logical callsite
digest. A path, unresolved row, producer-supplied resolved row, generic C7
binding or digest-only value is forbidden.

The first fcntl invocation must return EBADF before the candidate PREPARE_ACK.
The second must return EBADF after both COMMIT sends and immediately before
dup3. A successful dup3 must use source 198, target 199 and O_CLOEXEC. The
candidate must prove the exact sink object and open-file description before
it invokes close(198) through the fixed close row.

## L10 independent replay

docs/contracts/release/control-seal-evidence-launch-receipt.v10.schema.json
retains every L9 evidence field and byte meaning. It changes the reservation
replay profile to ControlSealBootstrapReservationReplayV4.

The independent validator first validates the exact C14 runtime-input closure.
It resolves the three fixed candidate manifest rows against the exact
candidate ELF. It recomputes C5_R2, the terminal manifest and the four logical
ControlSealCandidateSinkCallsiteBindingV1 digests. It recomputes
CandidatePrivateSinkReservationV2 before it accepts the candidate PREPARE_ACK
digest.

After both COMMIT sends, the validator preserves the existing L9 C7_R2
receipt-readback replay. It then recomputes CandidateReceiptSinkAdoptionV2
from the exact row-0 sink identity, bootstrap commit, exact readback digest,
C5_R2 program and three post-COMMIT logical callsite digests. It checks every
existing L10 digest field for exact equality. It does not accept a producer
verdict, path lookup, generic callsite digest, record self-report or
compatibility fallback.

The active chain is C14->L10->S3->X3->Y2->V3. S3, X3, Y2 and V3 keep their
schema versions because they bind exact capture-contract and launch-receipt
digests without reinterpreting them.

## Required negative coverage

The implementation, producer and validator must reject:

- an absent, duplicate, cross-role, reordered or substituted physical C5 ID;
- a candidate manifest role that does not select C5_R2;
- a changed logical operation ordinal, digest-field mapping or syscall number;
- a changed digest domain, preimage field, ASCII length or ID byte;
- separate physical rows for the two fixed fcntl invocations;
- reuse of any physical row other than C5_ADOPTION_TUPLES_00 for ordinals 0 and 1;
- a missing first or second invocation of C5_ADOPTION_TUPLES_00;
- a first invocation after PREPARE_ACK or a second invocation before COMMIT;
- a second fcntl invocation that is not immediately followed by the fixed dup3;
- an unresolved, path-resolved, producer-supplied or non-candidate ELF row;
- a changed ELF digest, load bias, post-IP, opcode, C5_R2 program or manifest;
- fewer or more than three distinct physical post-IP values;
- a changed fd199 EBADF result, dup3 source, target, flag or close source;
- a self-reported, generic or digest-only candidate callsite binding;
- an old C13/L9 replay profile or any existing V79 failure.

## Invalidation and continuation

The repair source is V1-042S#implementation. V80 invalidates exactly that
phase and its transitive phase descendants. It preserves completed work
outside that closure and immutable V79. The next canonical phase remains
V1-042S#implementation.
