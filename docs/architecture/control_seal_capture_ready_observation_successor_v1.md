# Control-seal CaptureReady observation successor v1

Owner: V1-100

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v81.json`
- SHA-256: `dcf8c9b8dde8357a0b73005ab274eccdf8b5a6f37153c78eab5c074ea3ac183b`

## Observed contradiction

V81 correctly separates controller-held pre-accept facts from candidate
terminal claims. C15 authenticates the exact Ready packet and current process
state. L11 preserves the exact 512-byte Ready wire for deferred replay.

However, L11 does not preserve the kernel observation for that Ready packet.
It has no Ready credential PID, UID or GID. It also has no Ready payload length,
rights count, credential cmsg count, receive flags or message flags. Earlier
launch-context, trace-Hello, trace-request, trace-response and attestation
credentials authenticate different packets. They cannot prove the credential
on Ready.

L11 also preserves only the resulting controller reauthentication digest. It
does not preserve that digest's current pidfd-identity, starttime and trace-state
inputs. The independent validator cannot recompute the digest from L11 and the
exact TRACE object. A digest-only assertion cannot prove its missing preimage.

V81 requires the independent validator to replay the Ready kernel credential,
pidfd/start, trace and timing evidence before promotion. No correct validator
can perform that replay from L11. Reusing an earlier packet credential,
restamping constants or trusting the opaque reauthentication digest would be a
false green. C15, L11 and V81 remain immutable historical inputs.

## L12 complete Ready observation

`docs/contracts/release/control-seal-evidence-launch-receipt.v12.schema.json`
retains every L11 field. It replaces `ControlSealCaptureReadyReplayV1` with
`ControlSealCaptureReadyReplayV2` and adds these required fields:

- `capture_ready_payload_bytes`, fixed at 512;
- `capture_ready_rights_count`, fixed at zero;
- `capture_ready_credentials_cmsg_count`, fixed at one;
- `capture_ready_receive_flags`, fixed at `MSG_CMSG_CLOEXEC`;
- `capture_ready_message_flags`, fixed at zero;
- `capture_ready_credential_pid`, `capture_ready_credential_uid` and
  `capture_ready_credential_gid` from the Ready `SCM_CREDENTIALS` record;
- `capture_ready_candidate_pidfd_identity_sha256`;
- `capture_ready_candidate_starttime_ticks_u64`;
- `capture_ready_candidate_trace_state_sha256`.

The launch producer copies these values from the exact admission result. It
must not rebuild the packet observation from C15 constants or an earlier
packet. The three process-state fields are the values that C15 read after Ready
receipt and before ReadyAccepted.

## Independent replay

Before any technical promotion, the independent validator must:

1. Require every L12 packet-shape field and the exact credential triplet.
2. Compare the Ready credential with the C15 bootstrapped candidate PID, UID
   and GID and with both preserved L12 candidate Hello/request kernel
   credentials. The earlier credentials are equality references, not a
   substitute for the Ready observation.
3. Parse the exact candidate `TetraTraceIsolationReceiptV1` from TRACE.
4. Compare the L12 pidfd identity and trace-state digest with the C15 candidate
   process identity and the TRACE receipt process-identity digest.
5. Compare the L12 starttime with the exact TRACE receipt starttime.
6. Recompute `controller_reauthentication_sha256` with domain
   `tetra.control-seal.capture-ready-reauth.v1\0` and this exact preimage:
   attempt binding, execution generation, Ready digest, candidate pidfd
   identity, candidate starttime as u64 little-endian, candidate trace-state
   digest, controller identity and Ready receive time as u64 little-endian.
7. Compare that digest with the exact reconstructed ReadyAccepted record and
   its L12 digest.
8. Continue the retained Ready, S3 two-pass, maps, terminal-state, deadline and
   downstream digest replay only after all observation checks pass.

The candidate process-identity digest binds the boot ID, PID namespace, TGID,
starttime and protected-exec generation. C15 produces it only after exact live
trace-state checks. Comparing the captured C15 observation with the exact TRACE
receipt makes process replacement or trace-state drift terminal.

## Required negative coverage

The implementation, producer and validator must reject:

- a missing or changed Ready payload length, rights count, credential cmsg
  count, receive flags or message flags;
- a missing, zero, substituted or mismatched Ready credential PID, UID or GID;
- reuse of any launch, trace-Hello, request, response, finalize or attestation
  credential as the Ready credential;
- a missing, zero or mismatched pidfd identity, starttime or trace-state value;
- a process-state value that differs from C15 or the exact TRACE receipt;
- an unrecomputable or mismatched controller reauthentication digest;
- a digest-only packet or process observation;
- a producer-selected verdict, restamp, retry or compatibility fallback;
- promotion before complete L12 observation and retained deferred replay;
- an old C15/L11 active profile or any existing V81 failure.

## Invalidation and continuation

The repair source is `V1-042S#implementation`. V82 invalidates that phase and
its exact transitive phase descendants. It preserves completed work outside
that closure and all immutable V81 inputs. Existing C15/L11 product work is
reusable where L12 retains its behavior, but V81 product evidence is not
reusable for the active lineage.

The active chain is `C15->L12->S3->X3->Y2->V3`. The next canonical phase
remains `V1-042S#implementation`.
