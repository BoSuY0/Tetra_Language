# Control-seal receipt-readback barrier successor v1

Status: active authority successor.

Owner: V1-100.

Affected product phase: `V1-042S#implementation`.

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v85.json`
- SHA-256: `c5189a1269c4e6b80933aa582468fd895387351920d495e78427dec6bcf65a43`

## Observed contradiction

C16 requires the controller to perform exactly one fixed-callsite
`ControlSealReceiptSealReadbackV2` observation after both COMMIT sends and
before the first candidate proc open. It forbids polling, retry, sleep, peek,
and a second readback. The candidate alone writes and seals the runtime receipt.

C16 also requires the candidate to close and prove fd3 before it uses the
receipt sink. After that close, the controller has no authorized packet that
means the receipt is sealed. The direct fd196-to-fd199 proc-transfer channel is
not visible to the controller. `WorkerProcReadyV2` occurs after the candidate
has opened proc and transferred the descriptions, so it is too late.

The controller therefore cannot know when its one readback can succeed. The
candidate also cannot know when that readback completed before it opens proc.
A timer, polling loop, retry, hidden channel, candidate self-report without a
controller response, or reordered proc open violates C16. This is a causal
authority defect, not an implementation choice.

## C17 exact barrier

`docs/contracts/release/control-seal-capture-contract.v17.schema.json` keeps
all C16 records and meanings except the receipt-readback boundary and the two
new zero-rights fd3 packets below. `ControlSealReceiptSealReadbackV2` remains
exactly 768 bytes. WorkerProcReadyV2, CaptureWorkerStartV3, the direct channel,
the snapshot layout, and all delegated-proc records remain unchanged.

The controller sends the worker COMMIT first and the candidate COMMIT last.
Receipt of the candidate COMMIT therefore proves that both sends completed.
The candidate then adopts fd198 as private fd199, writes
the exact 160-byte runtime receipt, sets and rereads the exact terminal seals,
and sends `CandidateReceiptSealedV1` on candidate fd3. The exact 160-byte
little-endian record is:

```text
offset 0    u8[8]   magic "T4CSRSL1"
offset 8    u32le   abi 1
offset 12   u32le   bytes 160
offset 16   u32le   flags 0x0f
offset 20   u32le   sequence 1
offset 24   u64le   reserved zero
offset 32   u8[32]  attempt_binding_sha256
offset 64   u8[32]  execution_generation_id
offset 96   u8[32]  bootstrap_commit_sha256
offset 128  u8[32]  runtime_receipt_sha256
```

Its digest is:

```text
SHA256(
  "tetra.control-seal.candidate-receipt-sealed.v1\0" ||
  exact_CandidateReceiptSealedV1_160_bytes)
```

The controller receives exactly 160 bytes with zero rights and exactly one
kernel `SCM_CREDENTIALS`. It authenticates the launch-bound candidate, attempt,
generation, COMMIT, flags, sequence, reserved bytes, and receipt digest. It
then performs the one exact C7_R2 readback sequence. If that readback is valid,
the controller sends `ControllerReceiptReadbackAcceptedV1` on the same fd3.
The exact 160-byte little-endian record is:

```text
offset 0    u8[8]   magic "T4CSRBA1"
offset 8    u32le   abi 1
offset 12   u32le   bytes 160
offset 16   u32le   flags 0x0f
offset 20   u32le   sequence 1
offset 24   u64le   reserved zero
offset 32   u8[32]  attempt_binding_sha256
offset 64   u8[32]  execution_generation_id
offset 96   u8[32]  candidate_receipt_sealed_sha256
offset 128  u8[32]  receipt_seal_readback_sha256
```

Its digest is:

```text
SHA256(
  "tetra.control-seal.controller-receipt-readback-accepted.v1\0" ||
  exact_ControllerReceiptReadbackAcceptedV1_160_bytes)
```

The candidate receives exactly 160 bytes with zero rights and exactly one
kernel credential for the launch-bound controller. It checks every fixed
field, the digest of the exact signal it sent, and the readback digest. It can
then complete `CandidateReceiptSinkAdoptionV2`, close fd3, prove EBADF, and
open proc. There is no retry or alternate path.

The successful causal order is:

1. The controller sends worker COMMIT and then candidate COMMIT.
2. The candidate adopts the receipt sink, writes the receipt, and seals it.
3. The candidate sends `CandidateReceiptSealedV1` with zero rights.
4. The controller authenticates the signal and performs the one C7 readback.
5. The controller sends `ControllerReceiptReadbackAcceptedV1` with zero rights.
6. The candidate authenticates the response and completes the adoption digest.
7. The candidate closes and proves fd3.
8. The candidate performs the first proc open.

The fixed C5_R2 path adds the signal send and accepted receive between COMMIT
and fd3 close. The fixed C7_R2 path adds the signal receive and accepted send
between both COMMIT sends and WorkerProcReadyV2. C5 has ten terminal fd3/direct
operations. C6 remains at nine. C7 has twelve controller terminal operations.

## L14 independent replay

`docs/contracts/release/control-seal-evidence-launch-receipt.v14.schema.json`
preserves every L13 field and adds these required values:

- exact `candidate_receipt_sealed_hex` and its SHA-256;
- payload bytes, rights count, credentials cmsg count, receive flags, message
  flags, candidate credential PID/UID/GID, and receive monotonic time;
- exact `controller_receipt_readback_accepted_hex` and its SHA-256; and
- the controller send monotonic time.

The independent validator parses both exact wires. It authenticates the
candidate kernel observation against the bootstrapped candidate, CaptureReady,
and candidate trace Hello. It replays the unchanged exact 768-byte readback.
It compares the attempt, generation, COMMIT, runtime receipt, signal digest,
and readback digest across all three records. It resolves the exact C7 receive,
readback, and send order and the exact C5 send, receive, fd3-close, and proc-open
order from the final ELFs, callsite manifest, and selected policies. The static
C5 success path proves that the candidate received and authenticated the
controller packet before later candidate output. A producer assertion is not
a substitute for that path.

The L14 close invariant is
`candidate_control_channel_closed_before_proc_open=true`. The superseded C16
invariant that closed fd3 before receipt use is historical and nontranslatable.

## Required negative coverage

The candidate, controller, producer, and independent validator reject:

- a missing, short, long, noncanonical, wrong-magic, wrong-ABI, wrong-size,
  wrong-flag, wrong-sequence, or nonzero-reserved barrier record;
- any right, user-supplied credential, missing kernel credential, extra control
  message, message flag, truncation, duplicate, reorder, retry, or extra packet;
- a sender PID, UID, GID, identity, attempt, generation, COMMIT, runtime receipt,
  signal digest, readback digest, or digest domain mismatch;
- the signal before both COMMIT sends or before the exact receipt is sealed;
- readback before the authenticated signal, more than one readback, a writable
  or same-OFD monitor, or any changed C7 operation;
- acceptance before successful readback or after the first candidate proc open;
- fd3 close, sink-adoption completion, proc open, or proc transfer before the
  authenticated controller response;
- poll, sleep, peek, retry, pathname, pidfd-getfd, target-memory, result-memfd,
  hidden channel, producer verdict, self-report, or compatibility fallback; and
- an old C16/L13 active profile or technical promotion before exact L14 replay.

All failures are fail-closed CSE3004 or CSE3005 failures. The controller kills,
joins, and reaps the cohort. It emits no S3, X3, Y2, or V3 success artifact.

## Invalidation and continuation

The active chain is `C17->L14->S3->X3->Y2->V3`. C16, L13, and V85 remain
immutable historical inputs. This successor invalidates
`V1-042S#implementation` and its exact transitive evidence, release, package,
and publication descendants. It preserves completed predecessors and product
bytes outside that closure. The next canonical phase remains
`V1-042S#implementation`.
