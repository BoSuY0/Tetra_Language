# Control-seal bootstrap-reservation successor v1

Owner: V1-100

Immutable predecessor:

- docs/contracts/release/v1-authority-manifest.v75.json
- SHA-256: e7c48fb7d72660dedcd85c22dabc5aa21183fdcdf78865398579aae17db7504d

## Observed contradiction

V75 C9 requires the candidate PREPARE_ACK adopted-subset digest to bind
CandidatePrivateSinkReservationV1. Its preimage contains both the fd199 EBADF
result observed before PREPARE_ACK and the fd199 EBADF result observed
immediately before dup3(198,199,O_CLOEXEC).

The same authority requires both PREPARE_ACK records before either COMMIT. It
forbids capability use before COMMIT. The candidate moves the receipt sink
from fd198 to fd199 only after COMMIT, and the second fd199 check must occur
immediately before that move. The second observation therefore does not exist
when the candidate computes its PREPARE_ACK.

No correct implementation can bind a future observation into that ACK. A
placeholder, prediction, later digest replacement, hidden packet, reordered
adoption, or use before COMMIT would violate the active wire and lifecycle
contracts.

For the V76 lineage, this successor replaces only the conflicting reservation
preimage and its launch-receipt replay meaning. It supersedes the conflicting
preimage text in ADR-CONTROL-SEAL-EVIDENCE-V1 and execution-kernel section
8.12M. Those predecessor sources remain immutable historical inputs.

## C10 prepare-time reservation

docs/contracts/release/control-seal-capture-contract.v10.schema.json retains
all C9 descriptors, wire sizes, packet counts, packet order, identities,
pre-trace contexts, final ELF-set rules, and use-before-COMMIT prohibition.
It changes the producer and validator executable names to v10.

The candidate adopted-subset extension is:

    private_sink_reservation_sha256 || candidate_fd3_binding_sha256

CandidatePrivateSinkReservationV2 completes before the candidate PREPARE_ACK.
Its digest is:

    SHA256(
      "tetra.control-seal.candidate-private-sink-reservation.v2\0" ||
      attempt_binding_sha256 ||
      execution_generation_id ||
      u32le(199) ||
      i32le(pre_PREPARE_fcntl_F_GETFD_errno_EBADF) ||
      pre_PREPARE_fcntl_callsite_sha256
    )

The pre-PREPARE check must return exact EBADF. The check uses the exact bound
C5_R2 callsite. The digest does not contain the post-COMMIT pre-dup3
observation. A candidate ACK that claims any future result rejects.

The existing 128-byte PREPARE_ACK, its digest domain, the ordered ACK-pair
digest, and the existing 128-byte COMMIT do not change.

## Post-COMMIT sink adoption

After both ACKs verify and both COMMIT sends succeed, exact C5_R2 candidate
control flow performs these operations in order:

1. Check fd199 with fcntl(F_GETFD) and require exact EBADF.
2. Immediately call dup3(198,199,O_CLOEXEC).
3. Prove fd199 names the exact row-0 sink object and the same open-file
   description that fd198 named.
4. Close fd198 through the exact bound close callsite.
5. Write the exact 160-byte runtime receipt through fd199.
6. Set and reread the exact terminal size and seal mask.
7. Let the controller's retained read-only monitor replay the exact receipt,
   object identity, size, seals, and before/after stat bindings.

No candidate use of fd198 or fd199 is permitted before COMMIT. The second
fd199 check and dup3 are adjacent in the successful C5_R2 control-flow path.
Any failure terminates the cohort without L6, S3, X3, Y2, or V3.

CandidateReceiptSinkAdoptionV1 completes only after controller read-only
receipt seal/readback. Its digest is:

    SHA256(
      "tetra.control-seal.candidate-receipt-sink-adoption.v1\0" ||
      attempt_binding_sha256 ||
      execution_generation_id ||
      private_sink_reservation_sha256 ||
      bootstrap_commit_sha256 ||
      sink_object_identity_sha256 ||
      receipt_seal_readback_sha256 ||
      C5_R2_program_sha256 ||
      pre_dup3_fcntl_callsite_sha256 ||
      dup3_198_to_199_callsite_sha256 ||
      close_198_callsite_sha256 ||
      u32le(198) ||
      u32le(199) ||
      i32le(EBADF)
    )

The exact C5_R2 program and its bound callsites prove that a successful
controller-observed receipt is reachable only through the required second
check, fd move, identity proof, and source close. The controller does not
accept a candidate assertion as proof.

## L6 causal replay

docs/contracts/release/control-seal-evidence-launch-receipt.v6.schema.json
retains every L5 field and meaning. It adds the required const
bootstrap_reservation_replay_profile.

L6 keeps the existing fields candidate_private_sink_reservation_sha256 and
candidate_receipt_sink_adoption_sha256. It assigns them these exact phases:

    PRE_PREPARE_FD199_EBADF
    -> CANDIDATE_PREPARE_ACK
    -> WORKER_PREPARE_ACK
    -> CANDIDATE_COMMIT
    -> WORKER_COMMIT
    -> PRE_DUP3_FD199_EBADF
    -> DUP3_198_TO_199_O_CLOEXEC
    -> CLOSE_198
    -> RUNTIME_RECEIPT_WRITE_AND_SEAL
    -> CONTROLLER_RO_RECEIPT_SEAL_READBACK
    -> CANDIDATE_RECEIPT_SINK_ADOPTION_DIGEST

The launch producer and independent validator recompute both digests. They
bind the same attempt, generation, ACK, COMMIT, sink object, C5_R2 program,
callsites, receipt, size, seals, and controller observation. A phase inversion
or equality mismatch fails closed.

The active chain is C10->L6->S3->X3->Y2->V3. S3, X3, Y2, and V3 keep their
schema versions because they bind the exact launch-receipt and capture-contract
digests without reinterpreting either digest. C9 and L5 remain immutable
historical inputs.

## Required negative coverage

The implementation, producer, and validator must reject:

- a future pre-dup3 observation in the prepare-time reservation digest;
- a missing or non-EBADF pre-PREPARE fd199 check;
- fd198 or fd199 use before COMMIT;
- a missing, non-EBADF, or non-immediate post-COMMIT fd199 check;
- a substituted fcntl, dup3, close, or C5_R2 program binding;
- a source other than fd198 or target other than fd199;
- a pre-existing target silently closed by dup3;
- a different sink object or open-file description;
- a missing fd198 close;
- a missing, partial, unsealed, wrong-size, or mismatched receipt readback;
- a candidate self-report without controller read-only observation;
- a missing, reordered, copied, or mismatched L6 digest.

## Invalidation and continuation

The repair source is V1-042S#implementation. V76 invalidates exactly that
phase and its transitive phase descendants. It preserves completed work
outside that closure and immutable V75. The next canonical phase remains
V1-042S#implementation.
