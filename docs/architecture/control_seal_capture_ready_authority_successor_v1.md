# Control-seal CaptureReady authority successor v1

Owner: V1-100

Immutable predecessor:

- docs/contracts/release/v1-authority-manifest.v80.json
- SHA-256: 33d8dbb9ac88cc10fe3103eec4159bfdda2c450192b9ca5cbf1509540a33107a

## Observed contradiction

V80 C14 consumes the original CaptureReadyV1 design. That design says the
controller independently revalidates every asserted terminal value before it
sends CaptureReadyAcceptedV1. The asserted values include three page digests,
the terminal-state digest, the frozen terminal deadline and three runtime page
bases.

The exact C14 producer boundary supplies only descriptor fds 3 through 19.
Those descriptors contain the static contract, trace authority, three ELF
objects, seccomp inputs, RTM inputs, output object and current executable.
None contains the per-execution terminal page bytes, hashes, bases or deadline.
TetraTraceIsolationReceiptV1 completes before the workload and cannot contain
later terminal values. The controller is forbidden to read candidate memory,
use ptrace or process_vm, or own the delegated proc descriptions before
ReadyAccepted.

The only pre-accept source for those dynamic values is CaptureReadyV1 itself.
Copying its values into a controller expectation would compare the candidate
with itself. It would not be independent revalidation. C14 also does not
preserve the exact 512 Ready bytes in L10, so the later independent validator
cannot reconstruct the candidate claim and compare it with the stopped-worker
capture.

No correct implementation can satisfy both rules. A hidden descriptor,
provider-authored value, inferred pathname, candidate-value expectation or
digest-only acceptance would invent authority. This successor repairs the
claim instead of simulating the missing authority. C14, L10 and V80 remain
immutable historical inputs.

## C15 pre-accept authority

docs/contracts/release/control-seal-capture-contract.v15.schema.json retains
the exact CaptureReadyV1 and CaptureReadyAcceptedV1 wire ABIs and every C14
static input. It changes only the producer and validator executable names and
adds ControlSealCaptureReadyAuthorityV1.

Before acceptance, the controller independently owns and checks:

- attempt and execution-generation identity;
- candidate and controller process identity;
- the exact candidate trace receipt and current immutable trace state;
- the C15 contract, sink-policy and fixed Ready callsite digests;
- the fixed Ready ABI, byte count, flags, task count, sequence, extents and
  reserved zero bytes;
- one kernel-validated candidate credential, zero rights and no truncation;
- current pidfd/start identity;
- the exact internal TerminalStateV1 preimage made from fixed terminal control
  0x000000000001000c and the Ready fields;
- a nonzero terminal deadline that is unexpired at receipt and has at most
  30,000,000,000 nanoseconds remaining.

The three page digests, terminal-state components, terminal deadline and three
page bases are authenticated candidate terminal claims. They are not
controller-held expected values. The controller must not read candidate
memory to manufacture pre-accept equality. It must not copy a claim into an
expectation and call the comparison independent.

CaptureReadyAcceptedV1 means only that the controller accepted one
authenticated, structurally valid and bounded terminal claim for the bounded
capture transaction. It does not prove page contents, protection, stable
terminal state or promotion eligibility. The existing post-Ready resource
boundary remains unchanged: the controller creates no sensitive object and
transfers no sensitive right before the accepted packet.

## L11 exact Ready preservation

docs/contracts/release/control-seal-evidence-launch-receipt.v11.schema.json
retains every L10 field and meaning. It adds:

- capture_ready_hex: exactly 1,024 lowercase hexadecimal characters encoding
  the exact 512-byte CaptureReadyV1 packet;
- capture_ready_replay_profile:
  ControlSealCaptureReadyReplayV1.

The launch producer copies the kernel-received packet bytes without rebuilding
them. It recomputes capture_ready_sha256 from those exact bytes. A digest-only
Ready, reconstructed JSON or producer-selected field set is forbidden.

## Deferred independent replay

The independent validator performs these checks before any technical
promotion:

1. Decode the exact L11 Ready bytes and validate every fixed byte.
2. Recompute the CaptureReadyV1 digest and every C15 static equality.
3. Replay the kernel credential, pidfd/start, trace and timing evidence in L11.
4. Require both stopped-worker capture passes to be byte-identical.
5. Hash the exact control, evidence and Plan extents from both passes.
6. Compare all six pass digests with the three Ready digest claims.
7. Parse the independently captured maps snapshots and require the three Ready
   bases and fixed extents to identify the exact captured mappings.
8. Parse the captured terminal control/evidence/Plan bytes, recompute the
   root and lifecycle generations, terminal evidence sequence, page digests
   and TerminalStateV1 digest, and compare them with the Ready claim.
9. Require one byte-equal deadline through Ready, L11, bootstrap envelope and
   S3, plus unexpired pre-accept and bounded capture timing.
10. Require the exact Ready digest through ReadyAccepted, L11, S3, X3, Y2 and
    V3.

S3 already preserves the two independent page-pass digests, exact raw snapshot
container, maps and status snapshots, terminal deadline, Ready digest and L11
digest. It therefore keeps schema version 3. X3, Y2 and V3 also keep their
versions because they bind the exact upstream digests without reinterpreting
them.

Technical promotion is forbidden until the whole deferred replay succeeds.
An accepted claim followed by a mismatch is terminal and nonpromotable. There
is no compatibility fallback, evidence restamp, second capture or retry.

The active chain is C15->L11->S3->X3->Y2->V3.

## Required negative coverage

The implementation, producer and validator must reject:

- a missing, short, long, noncanonical or digest-only Ready wire image;
- a Ready with wrong credentials, rights, ABI, flags, task count or sequence;
- an identity, trace, contract, sink-policy or callsite mismatch;
- a zero, expired, wrapped or more-than-30-second remaining terminal deadline;
- a malformed or mismatched TerminalStateV1 preimage;
- any target-memory read used to create a pre-accept controller expectation;
- any candidate claim copied into a controller expected-value field;
- a producer verdict, hidden provider or undeclared descriptor;
- either capture pass differing from the other;
- a Ready page digest differing from either independent pass;
- a Ready base or extent differing from independently parsed maps;
- a captured root generation, lifecycle generation or evidence sequence
  differing from Ready;
- a deadline mismatch across Ready, L11, bootstrap envelope or S3;
- a Ready digest mismatch across Accepted, L11, S3, X3, Y2 or V3;
- promotion before complete deferred replay;
- an old C14/L10 profile or any existing V80 failure.

## Invalidation and continuation

The repair source is V1-042S#implementation. V81 invalidates exactly that phase
and its transitive phase descendants. It preserves completed work outside that
closure and immutable V80. Existing C14/L10 product code remains reusable
where C15/L11 retain the same behavior. V80 product evidence is not reusable
for the active lineage. The next canonical phase remains
V1-042S#implementation.
