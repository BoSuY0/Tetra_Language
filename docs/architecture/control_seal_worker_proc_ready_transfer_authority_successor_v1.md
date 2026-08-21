# Control-seal WorkerProcReady transfer authority successor v1

Status: active authority successor.

Owner: V1-100.

Affected product phase: `V1-042S#implementation`.

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v84.json`
- SHA-256: `78f6ff0396c1fcb5c4ea053066363b40f36f1768f154692db16d0c5db59a0928`

## Observed contradiction

The immutable C15 terminal topology sends `CaptureFdTransferV1` directly from
candidate fd196 to worker fd199. The controller must not relay, receive, peek,
reopen, or copy that packet. C15 then requires the controller to put
`proc_transfer_sha256` at offset 320 of `CaptureWorkerStartV3`.

The only post-transfer worker packet visible to the controller is the exact
256-byte `WorkerProcReadyV1`. It contains the process-exchange root, adoption
ACK digest, worker-filter digest, and direct-channel close proof. It does not
contain `proc_transfer_sha256`. A SHA-256 process-exchange root or ACK digest
cannot be inverted to recover that missing digest. No L13 field, result memfd,
snapshot memfd, or later evidence artifact exists before activation as an
authorized transfer channel.

Thus, every conforming C15 controller lacks one mandatory activation input.
Relaying the direct packet would violate the topology. Inventing, inferring,
restamping, or accepting an opaque value would violate the activation and
independent-replay contracts.

## C16 WorkerProcReadyV2

`docs/contracts/release/control-seal-capture-contract.v16.schema.json` retains
every C15 field and constraint except the schema identity and the exact
WorkerProcReady changes below:

- the wire remains exactly 256 little-endian bytes;
- magic changes from `T4CSWPR1` to `T4CSWPR2`;
- ABI changes from 1 to 2;
- bytes, flags, sequence, all offsets, ancillary rules, sender role, and
  terminal order remain unchanged;
- offset 184 changes from `worker_filter_sha256` to
  `proc_transfer_sha256`;
- the digest domain changes to
  `tetra.control-seal.worker-proc-ready.v2\0`; and
- the terminal callsite message name changes to `WorkerProcReadyV2`.

The exact V2 record is:

```text
offset 0    u8[8]   magic "T4CSWPR2"
offset 8    u32le   abi 2
offset 12   u32le   bytes 256
offset 16   u32le   flags 0x0f
offset 20   u32le   ready_sequence 1
offset 24   u8[32]  attempt_binding_sha256
offset 56   u8[32]  execution_generation_id
offset 88   u8[32]  worker_identity_sha256
offset 120  u8[32]  proc_exchange_root_sha256
offset 152  u8[32]  adoption_ack_v2_sha256
offset 184  u8[32]  proc_transfer_sha256
offset 216  u8[32]  channel_close_proof_sha256
offset 248  u64le   adopted_ordinal_bitmap 0x7f
```

Its exact digest is:

```text
worker_proc_ready_sha256 = SHA256(
  "tetra.control-seal.worker-proc-ready.v2\0" ||
  exact_WorkerProcReadyV2_256_bytes)
```

The domain includes the terminating NUL byte.

## Authority and replay

The worker computes `proc_transfer_sha256` from the exact 512-byte direct
packet it received with seven rights and one kernel credential. It sends V2
only after it has verified source close, emitted the exact adoption ACK,
observed direct-channel EOF, closed fd199, and retained its exact transfer
digest.

The controller receives V2 with one kernel credential on worker fd3. It
requires the launch-bound worker PID, UID, GID, identity, attempt, generation,
fixed flags, sequence, nonzero process-exchange root, ACK digest, transfer
digest, close proof, and bitmap. The controller already has the exact C6 worker
filter digest from C16 and the committed bootstrap/security profile. It
reconstructs `CaptureFdAdoptionAckV2` from that filter, the authenticated
process-exchange root, and the fixed ACK fields, then compares its digest with
the V2 ACK digest. The removed worker-filter wire field was only a duplicate of
that precommitted value.

The controller copies the authenticated V2 transfer digest into unchanged
`CaptureWorkerStartV3` offset 320. It recomputes the V84 stop observation and
snapshot-container authority binding, then sends the unchanged 512-byte
activation without rights. It never reads or relays fd196 or fd199.

The worker accepts activation only if its transfer field equals the digest of
the direct packet that the worker received and its worker-ready field equals
the digest of the exact V2 packet that it sent. L13 already preserves the
process-exchange root, transfer digest, ACK digest, close proof, worker-ready
digest, worker identity, attempt, and generation. The independent validator
therefore reconstructs V2 and the unchanged activation before technical
promotion. L13, S3, X3, Y2, V3, the snapshot layout, and all activation offsets
remain unchanged.

## Required negative coverage

The controller, worker, producer, and independent validator reject:

- `WorkerProcReadyV1`, magic V1, ABI 1, or the V1 digest domain;
- a missing, zero, changed, self-reported, or unrecomputable transfer digest;
- a V2 transfer digest that differs from the worker's exact direct packet,
  L13, activation offset 320, or the snapshot authority binding;
- a missing or mismatched fixed C6 worker filter or reconstructed ACK digest;
- any controller receive, relay, peek, reopen, pidfd-getfd, target-memory read,
  pathname lookup, result-memfd side channel, or extra packet for the direct
  transfer;
- a short, long, noncanonical, rights-bearing, uncredentialled, reordered,
  duplicate, or retried V2 packet;
- activation before source close, ACK, direct EOF, WorkerProcReadyV2, receipt
  seal readback, and the initial unconsumed WSTOPPED join; and
- an old C15 active profile, compatibility fallback, producer verdict,
  restamp, or promotion before complete independent replay.

All failures are fail-closed CSE3004 or CSE3005 failures. The controller kills,
joins, and reaps the cohort. It emits no S3, X3, Y2, or V3 success artifact.

## Invalidation and continuation

The active chain is `C16->L13->S3->X3->Y2->V3`. C15 and V84 remain immutable
historical inputs. This successor invalidates `V1-042S#implementation` and its
exact transitive evidence, release, package, and publication descendants. It
preserves completed predecessors and product bytes outside that closure. The
next canonical phase remains `V1-042S#implementation`.
