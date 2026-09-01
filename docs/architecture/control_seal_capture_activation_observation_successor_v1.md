# Control-seal capture activation observation successor v1

Status: active authority successor.

Owner: V1-100.

Affected product phase: `V1-042S#implementation`.

This successor repairs two missing digest preimages in the active
`C15->L13->S3->X3->Y2->V3` control-seal chain. It does not change any wire
size, field offset, object layout, sender role, or completed predecessor.

## Defect

C15 names `stop_observation_sha256` and
`snapshot_container_authority_binding_sha256`, but the V83 authority does
not define either byte preimage. The worker and the independent validator
therefore cannot recompute these values from the same facts. An opaque
controller-selected digest would make the required independent replay
impossible.

## Initial WSTOPPED observation

The controller obtains the first stop only with
`waitid(P_PIDFD, candidate_pidfd, ..., WSTOPPED|WNOWAIT)`. It requires:

- `si_code=CLD_STOPPED=5`;
- `si_status=SIGSTOP=19`;
- `si_pid` equal to the launch-bound candidate TGID;
- `si_uid` equal to the launch-bound candidate real UID;
- the current candidate pidfd identity and starttime equal to L13 and TRACE;
- the current candidate task count equal to one; and
- the event remains unconsumed.

Immediately after those checks, the controller samples one
`CLOCK_MONOTONIC` value. It computes the capture deadline with checked
addition of exactly 30,000,000,000 ns. It never resets or extends that
deadline. The independent replay obtains the same stop time through the exact
checked subtraction:

`stop_observed_monotonic_ns_u64le =
capture_deadline_monotonic_ns_u64le - 30000000000`.

The exact digest is:

```text
stop_observation_sha256 = SHA256(
  "tetra.control-seal.initial-wstopped-observation.v1\0" ||
  attempt_binding_raw32 ||
  execution_generation_raw32 ||
  candidate_pidfd_identity_raw32 ||
  candidate_starttime_ticks_u64le ||
  candidate_tgid_u32le ||
  candidate_real_uid_u32le ||
  P_PIDFD_u32le_3 ||
  CLD_STOPPED_u32le_5 ||
  SIGSTOP_u32le_19 ||
  waitid_flags_u32le_0x01000002 ||
  candidate_task_count_u32le_1 ||
  stop_observed_monotonic_ns_u64le)
```

All integers are fixed-width little-endian values. The domain includes the
terminating NUL byte. A PIDFD number is not evidence and does not occur in the
preimage. L13 supplies the TGID, UID, starttime, task count, attempt,
generation, and pidfd identity. S3 supplies the capture deadline and exact
30-second timeout. TRACE and C15 independently close the identity equalities.

## Snapshot-container authority binding

The snapshot-container authority binding commits the activation authority
without creating a digest cycle. It contains every 32-byte activation digest
at offsets 32 through 447, in wire order. It does not contain the activation
digest or mutable captured bytes.

The exact digest is:

```text
snapshot_container_authority_binding_sha256 = SHA256(
  "tetra.control-seal.snapshot-container-authority-binding.v1\0" ||
  attempt_binding_raw32 ||
  execution_generation_raw32 ||
  candidate_identity_raw32 ||
  worker_proc_ready_raw32 ||
  controller_identity_raw32 ||
  trace_pair_raw32 ||
  bootstrap_envelope_raw32 ||
  bootstrap_commit_raw32 ||
  proc_binding_raw32 ||
  proc_transfer_raw32 ||
  proc_adoption_ack_raw32 ||
  stop_observation_raw32 ||
  capture_contract_raw32 ||
  snapshot_magic_raw8_T4CSSNP1 ||
  snapshot_abi_u32le_1 ||
  snapshot_header_bytes_u32le_4096 ||
  snapshot_container_bytes_u64le_3178496 ||
  snapshot_object_count_u32le_9 ||
  snapshot_index_entry_bytes_u32le_64 ||
  nine fixed snapshot layout rows)
```

Each of the nine fixed snapshot layout rows is encoded in kind order as:

```text
kind_u32le || reserved_zero_u32le ||
offset_u64le || slot_bytes_u64le ||
minimum_logical_bytes_u64le || maximum_logical_bytes_u64le
```

The rows are:

| Kind | Offset | Slot bytes | Minimum logical bytes | Maximum logical bytes |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 4096 | 1048576 | 1 | 1048576 |
| 2 | 1052672 | 1048576 | 1 | 1048576 |
| 3 | 2101248 | 4096 | 160 | 160 |
| 4 | 2105344 | 4096 | 4096 | 4096 |
| 5 | 2109440 | 4096 | 4096 | 4096 |
| 6 | 2113536 | 528384 | 528384 | 528384 |
| 7 | 2641920 | 4096 | 4096 | 4096 |
| 8 | 2646016 | 4096 | 4096 | 4096 |
| 9 | 2650112 | 528384 | 528384 | 528384 |

The worker recomputes this binding before it accepts
`CaptureWorkerStartV3`. The controller recomputes it before send. The
independent validator recomputes it from the exact activation, L13, S3, C15,
and fixed container layout before technical promotion.

## Failure and invalidation

A missing field, zero digest, arithmetic underflow or overflow, wrong wait
class, wrong sender identity, consumed or duplicate stop, changed timeout,
changed row, changed row order, opaque digest, or unrecomputable binding is a
fail-closed CSE3005 activation failure. The controller kills, joins, and reaps
the cohort. It emits no S3, X3, Y2, or V3 success artifact.

This successor invalidates V1-042S implementation and every transitive
evidence, release, package, and publication descendant. It preserves completed
predecessors and all product bytes outside that invalidation closure.
