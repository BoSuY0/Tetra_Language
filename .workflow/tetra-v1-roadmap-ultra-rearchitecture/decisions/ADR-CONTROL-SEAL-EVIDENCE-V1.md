# ADR-CONTROL-SEAL-EVIDENCE-V1 — Trace-isolated control-seal evidence

Status: `DECIDED`.

Implementation state: `PLANNED_NOT_IMPLEMENTED`.

Decision ID: `ADR-CONTROL-SEAL-EVIDENCE-V1`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This is an internal technical decision. It is not a human approval, legal
signature, credential authorization, private-key use or publication token.

## Problem

The earlier control-seal design made the stopped candidate dumpable, granted a
named Yama ptracer exception and allowed a sibling worker to call
`process_vm_readv`. That design conflicts with the accepted Linux trace-
isolation architecture, which commits protection before the new mm becomes
visible, centrally clamps dumpability to zero, revokes old-mm observation and
permits sensitive capabilities only after an external two-sample receipt.

The control-seal evidence must still capture two independent raw images of the
control, lifecycle-evidence and PlanV5 extents while the candidate is stopped.
It must do so without a ptracer, a cross-process memory syscall, a writable
target-memory capability, a second thread pool or a self-authored promotion
verdict.

## Current observed state

- Repository baseline is branch `main` at
  `72d0c0f6646b8c0e08b45cac2852f735ffd28a09`.
- `ADR-CSE-006` and `ADR-CSE-007` retain the old Yama/ptracer authority.
- P95 selected candidate-delegated read-only procfs descriptions, but still
  assigns a post-exec `PR_SET_DUMPABLE(0)` call to the candidate and does not
  place the P123 receipt before proc-directory delivery.
- P123 freezes kernel-owned trace isolation, old-mm revocation, internal
  proc-mem `fmode_t` bit 30 and post-receipt capability release.
- The v1/v2 schemas still require process-VM counters, ptracer authorization
  and Yama fields.
- Historical v1/v2 reports are useful mutation inputs but cannot prove the
  selected product architecture.

## Hard constraints

1. The pinned kernel alone owns trace state and dumpability.
2. A protected candidate never calls `PR_SET_DUMPABLE` or `PR_SET_PTRACER`.
3. No production participant calls `ptrace`, `process_vm_readv`,
   `process_vm_writev` or `pidfd_getfd` against the candidate.
4. Candidate and worker exec with immutable image closure plus their distinct
   authenticated fd3 channels only.
5. The candidate runs the normal workload without receipt, procfs, result or
   direct-transfer authority. No such authority exists or crosses until
   terminal `SEALED/NONE/1`, three-extent rehash, authenticated
   `CaptureReadyV1` and exact `CaptureReadyAcceptedV1`.
6. The controller remains sole wait, deadline, continue, kill, join and reap
   owner.
7. The candidate alone opens its `mem`, `maps`, `stat` and `status` views.
8. The worker receives exactly seven ordered descriptions and no writable
   target-memory capability.
9. Capture is exactly two passes, eleven `pread64` calls per pass and
   1,073,152 target bytes total.
10. Every descriptor, offset, byte count, object, deadline and failure path is
    bounded.
11. Raw evidence is sealed before a separate validator emits a verdict.
12. Old schemas and reports remain historical and cannot be translated or
    restamped into the successor.

## Affected modules and contracts

- `docs/architecture/linux_trace_isolation_v1.md`;
- `docs/architecture/execution_kernel_v1.md`;
- `docs/architecture/execution_kernel_memrt_binding_v1.md`;
- `docs/architecture/runtime_object_trust_manifest_v1.md`;
- `docs/architecture/release_evidence_v1.md`;
- `docs/architecture/security_privacy_v1.md`;
- `docs/architecture/object_contract_digest_table_v1.md`;
- the six versioned successor schemas named in this record;
- `scripts/release/v1_0/verify-control-seal-successor.py`;
- focused release-v1.0 schema and semantic tests;
- seccomp compiler owner `V1-041P`, v2 receipt consumer `V1-041S`, terminal
  policy/callsite owner `V1-042S`, and downstream owners `V1-064S`, `V1-075`
  and `V1-084H`.

This packet intentionally does not edit the architecture consumers above. They
must consume this record in their separately owned integration packets.

## Alternatives and weighted decision matrix

Weights follow the project adjudication order:

```text
C  correctness and memory safety       240
S  security and fail-closed behavior   190
V  full-v1 semantics                   120
O  single ownership                    100
B  bounded deterministic resources      90
A  ABI and migration                     70
E  machine-checkable evidence            80
P  performance                           50
M  maintainability                       35
I  implementation cost                   25
```

Scores are weighted points, not votes:

```text
A terminal-Ready-gated direct delegated procfs
  C238 S188 V120 O100 B90 A64 E79 P48 M32 I18 = 977 SELECTED
B immediate-post-trace direct delegated procfs
  C212 S151 V118 O96  B82 A66 E71 P46 M30 I21 = 893 REJECTED
C per-attempt microVM introspection
  C222 S184 V112 O68  B72 A35 E74 P24 M20 I4  = 815 REJECTED
D Yama + named ptracer + process-VM
  C118 S76  V110 O63  B80 A68 E51 P47 M25 I21 = 659 REJECTED
E candidate self-copy and self-verdict
  C175 S124 V94 O85  B88 A67 E24 P49 M31 I23 = 760 REJECTED
```

The selected design is not the cheapest. It wins because it preserves
independent observation without introducing a trace authority that invalidates
the property being observed.

## Selected design

The selected design is a trace-receipt-gated delegated procfs capability. It
combines P123 kernel isolation, the safe portion of P95 descriptor delegation
and the typed raw-bundle/equality protections of ADR-CSE-007.

This decision supersedes the live authority portions of `ADR-CSE-006` that
require dumpable one, Yama, ptracer or process-VM access.

This decision supersedes the live authority portions of `ADR-CSE-007` that
retain Yama scope, ptracer policy or pre-receipt worker fds 192..198.

It also supersedes P95's userspace dumpability action and inserts the P123
trace-receipt boundary before the proc-directory binding.

The causal sequence is exact:

```text
protected candidate and worker exec
-> one TetraTraceHelloV1 from each endpoint
-> two distinct external TetraTraceIsolationReceiptV1 verifications
-> candidate executes the workload with zero sensitive evidence rights
-> memrt reaches SEALED/NONE/1 and rehashes all three terminal extents
-> candidate sends exact zero-rights CaptureReadyV1
-> controller reauthenticates identity, trace, pages and terminal deadline
-> controller sends exact zero-rights CaptureReadyAcceptedV1
-> only now controller creates all sink/proc/socket/result objects
-> controller freezes one ControlSealBootstrapCapabilityEnvelopeV1
-> candidate and worker PREPARE their exact descriptor subsets
-> controller verifies both PREPARE_ACK records and COMMITs both endpoints
-> candidate closes fd3 and freezes CandidateControlCloseProofV1
-> candidate moves the receipt sink to private fd199
-> candidate writes, seals, full-rereads and hashes the receipt
-> candidate moves the bound procdir to source fd200
-> candidate opens six self views at source fds201..206
-> candidate transfers the ordered seven-fd bundle directly to worker
-> candidate closes sources 200..206, proves seven EBADF results
-> candidate sends exact CandidateProcSourceCloseV1
-> worker validates, stages and adopts target fds200..206
-> worker returns CaptureFdAdoptionAckV2 over the direct pair
-> candidate validates ACKv2, closes fd196 and self-stops
-> worker observes direct-channel EOF, closes fd199 and sends WorkerProcReadyV1
-> controller requires WorkerProcReadyV1 and WSTOPPED in either arrival order
-> controller samples the distinct capture deadline and activates the worker
-> worker performs two exact eleven-pread64 passes
-> worker seals snapshot objects and closes fds 200..206
-> controller replays snapshot and revocation evidence
-> controller continues, joins and reaps the candidate
-> producer seals the 14-object raw bundle and Y2 receipt
-> independent validator reads only sealed evidence and emits V3
```

There is no fallback branch.

## Exact invariants

1. Trace receipt ABI is one; each receipt is 512 bytes and the ordered pair is
   1,024 bytes.
2. Two samples have an observed gap of at least 100 ms and complete within one
   absolute one-second window.
3. Both endpoint receipts validate before workload admission. Receipt
   validation alone transfers no sensitive evidence authority.
4. Candidate reaches terminal `SEALED/NONE/1`, page-protects R--/NX and
   rehashes exact 4,096/4,096/528,384-byte extents before Ready.
5. `CaptureReadyV1` is exact 512 bytes, has zero rights, task count one and the
   already-frozen memrt terminal deadline. The controller independently
   revalidates all asserted state.
6. Before accepted Ready, sensitive right count and created sensitive-object
   count are both zero. Object creation begins only after the accepted record.
7. Candidate fd199 is `EBADF` before PREPARE_ACK and immediately before
   `dup3(198,199,O_CLOEXEC)`; `dup3` never closes an inherited object.
8. Candidate fd3 closes immediately after COMMIT and before receipt or proc
   use. Transfer byte 480 binds its exact close proof.
9. The receipt is written, all four memfd seals are added, and the exact 160
   bytes are full-reread and hashed before any proc view opens.
10. Candidate source descriptions are exactly fd200..206. Candidate opens
    `mem` once, `maps` twice, `stat` once and `status` twice.
11. The ordered transfer is procdir, mem, maps-A, maps-B, stat, status-A,
    status-B. Worker target descriptions are exactly fd200..206.
12. Candidate sends the transfer successfully, closes all source fd200..206,
    proves `EBADF`, then sends `CandidateProcSourceCloseV1` before ACKv2.
13. Worker ACKv2 commits transfer, source-close and delegated-table digests
    through one `ProcExchangeRootV1`.
14. Candidate closes fd196 after authenticated ACKv2. Worker requires peer EOF,
    closes fd199, and only then sends `WorkerProcReadyV1` on worker fd3.
15. Activation requires authenticated WorkerProcReady, source/channel closure,
    sealed receipt and WSTOPPED. Worker closes fd3 before its first proc read.
16. Only target-self-opened read-only proc-mem receives internal fmode bit 30.
17. An exact `pwrite64` probe on fd201 returns `EBADF` and changes no byte.
18. Old-mm revoked bit 33 is checked before every proc-mem read chunk.
19. Capture has two passes of eleven successful calls, no retry and no short,
    zero, interrupted or fault-tolerant read.
20. Each pass is exactly 536,576 bytes; total target bytes are 1,073,152.
21. Both maps and status descriptions are independent and byte-stable.
22. Candidate source descriptions close before ACKv2. Worker target
    descriptions close before worker exit.
23. No proc capability is live when X3 or Y2 is sealed.
24. Candidate fd196 and worker fd199 are opposite endpoints of one fresh
    per-attempt `SOCK_SEQPACKET` pair and are never controller relay endpoints.
25. A receiver requires exactly one kernel-validated `SCM_CREDENTIALS` value.
    Runtime does not claim whether it was auto-attached or explicitly supplied.
26. Static sender callsite evidence separately proves that user code never
    emits an `SCM_CREDENTIALS` cmsg. `SO_PEERCRED` is never message-origin proof.
27. Y2 states that no verdict exists; V3 is produced only after Y2 seal and
    readback.
28. A technical PASS never authorizes external publication.

## Ownership and lifecycle

The pinned kernel owns trace isolation, dumpability clamp, fmode bit 30 and
old-mm bit 33. It has no userspace substitute.

The controller owns pidfds, external sampling, WSTOPPED proof, the distinct
absolute 30-second capture deadline, activation, SIGCONT, SIGKILL, join and
reap. It never reads target memory. It creates no sink, proc, socket or result
object before accepted Ready. After acceptance it creates the private
candidate-worker socketpair, enables and verifies `SO_PASSCRED` on both ends,
freezes the bootstrap envelope and runs the prepare/commit transaction.

The candidate executes the workload without sensitive evidence rights. After
COMMIT it closes control fd3, moves sink fd198 to reserved private fd199,
seals/rereads the receipt, moves procdir fd197 to source fd200, opens source
fds201..206, sends the exact transfer and then closes all seven sources. It
sends the close record, authenticates ACKv2, closes fd196 and self-stops. It
never promotes its own evidence.

The worker owns post-Ready result fds197/198, direct endpoint fd199, proc-bundle
adoption, source-close verification, exact bounded preads, snapshot sealing
and target-fd closure. It ACKs only the combined exchange root, observes peer
EOF, closes fd199, reports WorkerProcReady over its separate fd3 and closes fd3
before capture. It owns no signal, wait, continue, kill, exec, network,
process-creation or pathname-open authority.

The evidence producer owns the closed raw bundle and Y2. The independent
validator owns only V3. No object has two writers and no verdict writer can
mutate an ancestor.

## ABI and data layout

Protocol ABI is exactly three. The versioned schemas are:

```text
C3 control-seal-capture-contract.v3.schema.json
L2 control-seal-evidence-launch-receipt.v2.schema.json
S3 control-seal-snapshot-receipt.v3.schema.json
X3 control-seal-capture-receipt.v3.schema.json
Y2 control-seal-raw-evidence-receipt.v2.schema.json
V3 control-seal-domain-verdict.v3.schema.json
```

### Terminal Ready transaction

`CaptureReadyV1` is exactly 512 little-endian bytes. Its digest is
`SHA256("tetra.control-seal.capture-ready.v1\0" || exact_record_512)`.

```text
0    u8[8]  magic = "T4CSRDY1"
8    u32    abi = 1
12   u32    bytes = 512
16   u32    flags = 0x1f
20   u32    task_count = 1
24   u64    ready_sequence = 1
32   u8[32] attempt_binding_sha256
64   u8[32] execution_generation_id
96   u8[32] candidate_identity_sha256
128  u8[32] controller_identity_sha256
160  u8[32] candidate_trace_receipt_sha256
192  u8[32] capture_contract_sha256
224  u8[32] control_page_sha256
256  u8[32] evidence_page_sha256
288  u8[32] plan_extent_sha256
320  u8[32] terminal_state_sha256
352  u8[32] receipt_sink_policy_sha256
384  u64    memory_root_generation
392  u64    lifecycle_generation
400  u64    terminal_evidence_sequence
408  u64    terminal_deadline_monotonic_ns
416  u64    control_page_base
424  u64    evidence_page_base
432  u64    plan_extent_base
440  u64    control_page_extent = 4096
448  u64    evidence_page_extent = 4096
456  u64    plan_extent = 528384
464  u8[32] capture_ready_callsite_sha256
496  u8[16] zero
```

Flags are SEALED, REHASHED, TERMINAL_DEADLINE_FROZEN, SINGLE_TASK and
NO_RIGHTS. Candidate sends no user ancillary data. Controller requires one
kernel-validated candidate ucred, no rights, no truncation, matching
pidfd/start/trace identity, byte-equal unexpired deadline and exact page
rehashes. It then sends exactly one 128-byte `CaptureReadyAcceptedV1`:

```text
0   u8[8]  magic = "T4CSRAC1"
8   u32    abi = 1
12  u32    bytes = 128
16  u32    status = 1 ACCEPTED
20  u32    flags = 1 NO_RIGHTS
24  u64    accepted_sequence = 1
32  u8[32] attempt_binding_sha256
64  u8[32] capture_ready_sha256
96  u8[32] controller_reauthentication_sha256
```

Its domain is
`tetra.control-seal.capture-ready-accepted.v1\0`. This accepted record occurs
before any sensitive object is created. The candidate then blocks on fd3 for
PREPARE; timeout or controller loss kills the complete attempt.

### Bootstrap capability transaction

`ControlSealBootstrapCapabilityEnvelopeV1` is one exact 2,048-byte
little-endian record. Its digest is
`SHA256("tetra.control-seal.bootstrap-envelope.v1\0" || record)`. The header
is exact:

```text
0    u8[8]  magic = "T4CSBSP1"
8    u32    abi = 1
12   u32    record_bytes = 2048
16   u32    header_bytes = 512
20   u32    descriptor_row_bytes = 128
24   u32    descriptor_row_count = 9
28   u32    flags = 0x0000001f; all other bits zero
32   u32    candidate_rights_count = 3
36   u32    worker_rights_count = 6
40   u32    candidate_first_ordinal = 0
44   u32    worker_first_ordinal = 3
48   u8[32] attempt_binding_sha256
80   u8[32] execution_generation_id
112  u8[32] candidate_trace_receipt_sha256
144  u8[32] worker_trace_receipt_sha256
176  u8[32] trace_receipt_pair_sha256
208  u8[32] candidate_identity_sha256
240  u8[32] worker_identity_sha256
272  u8[32] controller_identity_sha256
304  u8[32] capture_contract_sha256
336  u8[32] descriptor_table_sha256
368  u8[32] source_tree_sha256
400  u8[32] head_commit_sha256
432  u64    terminal_deadline_monotonic_ns
440  u32    controller_pid
444  u32    controller_tid
448  u32    candidate_packet_sequence = 0
452  u32    worker_packet_sequence = 1
456  u32    candidate_private_sink_fd = 199
460  u32    candidate_control_fd = 3
464  u32    worker_control_fd = 3
468  u32    control_fd_policy_flags = 7
472  u8[32] capture_ready_sha256
504  u8[8]  reserved_zero
```

Header flag bits are BOTH_TRACE_RECEIPTS_VERIFIED, CAPTURE_READY_ACCEPTED,
DESCRIPTOR_TABLE_BOUND, DISTINCT_OFD_REQUIRED and USE_BEFORE_COMMIT_FORBIDDEN.
The deadline byte-equals Ready and is distinct from the later capture deadline.

The nine rows occupy bytes 512..1663 and the 384-byte tail at 1664..2047 is
zero. Every 128-byte row is:

```text
0    u32    ordinal
4    u32    recipient: 1 CANDIDATE, 2 WORKER
8    u32    target_fd
12   u32    role
16   u32    access
20   u32    raw_F_GETFL
24   u32    raw_F_GETFD = FD_CLOEXEC
28   u32    initial_seals
32   u32    terminal_seals
36   u32    st_mode
40   u32    st_uid
44   u32    st_nlink
48   u64    st_dev
56   u64    st_ino
64   u64    initial_size
72   u64    terminal_size_min
80   u64    terminal_size_max
88   u8[32] object_identity_sha256
120  u32    policy_flags
124  u32    st_gid
```

Role values 1..9 are receipt sink, target proc directory, candidate transfer
endpoint, receipt reader, candidate ELF, contract/link evidence, snapshot
container result, snapshot receipt result and worker transfer endpoint.
Access values 1..7 are private RW writer, path-only, distinct-OFD RO reader,
immutable RO input, exclusive RW result writer, authenticated seqpacket sender
and authenticated seqpacket receiver.

`policy_flags` bits are: same raw object 0, distinct OFD 1, content digest 2,
controller RO monitor 3, close before exit 4, seqpacket endpoint 5,
`SO_PASSCRED` required 6, exact opposite endpoint 7 and exclusive writer 8.
Bits 9..31 are zero. The exact descriptor matrix is:

| Row | Recipient/fd | Role | Access | Flags | Size | Seals |
| ---: | --- | --- | --- | ---: | --- | --- |
| 0 | candidate/198 | receipt sink | private RW | 285 | 0 -> 160 | 0 -> 15 |
| 1 | candidate/197 | target procdir | path | 16 | N/A | N/A |
| 2 | candidate/196 | transfer send | seqpacket | 240 | N/A | N/A |
| 3 | worker/192 | receipt reader | distinct RO | 31 | 0 -> 160 | 0 -> 15 |
| 4 | worker/193 | candidate ELF | immutable RO | 20 | exact | N/A |
| 5 | worker/194 | contract/link | immutable RO | 20 | exact | N/A |
| 6 | worker/197 | snapshot result | exclusive RW | 284 | 0 -> 3178496 | 0 -> 15 |
| 7 | worker/198 | receipt result | exclusive RW | 284 | 0 -> 1..65536 | 0 -> 15 |
| 8 | worker/199 | transfer receive | seqpacket | 240 | N/A | N/A |

Wire N/A is `UINT32_MAX` for seals and `UINT64_MAX` for every size. Seal mask
15 is `F_SEAL_SEAL|F_SEAL_SHRINK|F_SEAL_GROW|F_SEAL_WRITE`. Rows 0 and 3 name
one memfd through distinct RW and RO open-file descriptions. Rows 6 and 7 have
one worker writer and a controller-retained preopened RO monitor; the controller
closes every RW source copy after the corresponding PREPARE_ACK.

Only after accepted Ready the controller creates every object, including the
rows 2/8 socketpair, sets and rereads `SO_PASSCRED=1` on both endpoints and
freezes the record. It sends the identical record twice: one candidate packet
with rows0..2 in one `SCM_RIGHTS`, then one worker packet with rows3..8 in one
`SCM_RIGHTS`. There is no `MSG_PEEK`, second rights cmsg, placeholder right or
unused wire row. Each endpoint stages rights at or above fd256, requires every
target `EBADF`, validates the whole subset and uses `dup3(...,O_CLOEXEC)`.
Candidate additionally proves private fd199 `EBADF` before PREPARE_ACK and
immediately before sink adoption. In-place rename and alternate numbers reject.

The exact 128-byte PREPARE_ACK is:

```text
0   u8[8]  magic = "T4CSACK1"
8   u32    abi = 1
12  u32    bytes = 128
16  u32    endpoint_role = 1 candidate or 2 worker
20  u32    status = 1 PREPARED
24  u32    rights_count = 3 or 6
28  u32    first_ordinal = 0 or 3
32  u8[32] attempt_binding_sha256
64  u8[32] envelope_sha256
96  u8[32] adopted_subset_sha256
```

Its digest domain is
`tetra.control-seal.bootstrap-prepare-ack.v1\0`. The ACK-pair digest uses
`tetra.control-seal.bootstrap-prepare-ack-pair.v1\0`, candidate ACK then
worker ACK. After verifying both, the controller sends the same exact 128-byte
COMMIT to both endpoints without ancillary data:

```text
0   u8[8]  magic = "T4CSCMT1"
8   u32    abi = 1
12  u32    bytes = 128
16  u32    status = 1 COMMIT
20  u32    endpoint_mask = 3
24  u32    candidate_rights_count = 3
28  u32    worker_rights_count = 6
32  u8[32] attempt_binding_sha256
64  u8[32] envelope_sha256
96  u8[32] prepare_ack_pair_sha256
```

The COMMIT digest uses
`tetra.control-seal.bootstrap-commit.v1\0` followed by the exact 128 bytes.

Use before COMMIT is forbidden. A send or COMMIT failure after the other
endpoint advances still produces only fail-closed cohort death and no L2; the
record does not claim impossible simultaneous delivery across two processes.

### Direct procfs transfer

Candidate fd196 and worker fd199 are the private channel endpoints. Candidate
fd3 is already closed. `CandidateControlCloseProofV1` is exact 128 bytes:

```text
0   u8[8]  magic = "T4CSCCL1"
8   u32    abi = 1
12  u32    bytes = 128
16  u32    closed_fd = 3
20  u32    fcntl_errno = 9 EBADF
24  u64    close_sequence = 1
32  u8[32] attempt_binding_sha256
64  u8[32] fd3_channel_binding_sha256
96  u8[32] bootstrap_commit_sha256
```

Its domain is `tetra.control-seal.candidate-control-close.v1\0`. The candidate
then sends exactly one 512-byte `CaptureFdTransferV1` with one ordered seven-fd
`SCM_RIGHTS`. It supplies no user credential cmsg. Worker performs one
`recvmsg(MSG_CMSG_CLOEXEC)` and requires one kernel-validated ucred matching
the bound live candidate PID, UID, GID, namespaces, pidfd/start identity,
attempt, generation, channel and type-sequence. Runtime cannot distinguish an
auto-attached ucred from a sender-supplied but kernel-validated equal value, so
it does not make that impossible claim. Static callsite/CFG evidence separately
proves the sender control buffer contains only the exact `SCM_RIGHTS` cmsg.
`MSG_PEEK`, truncation, a second rights cmsg and a controller relay reject.

The 512-byte transfer record is exact:

```text
0    u32    abi = 1
4    u32    bytes = 512
8    u32    fd_count = 7
12   u32    flags = 7: ordered rights, receipt sealed, fd3 closed
16   u8[32] attempt_binding_sha256
48   u8[32] execution_generation_id
80   u8[32] proc_binding_sha256
112  u8[32] candidate_image_sha256
144  u8[32] worker_image_sha256
176  u32    candidate_tgid
180  u32    worker_tgid
184  u64    candidate_starttime
192  u8[224] seven ordered fd-identity digests
416  u8[32] transfer_sha256; zero while hashing
448  u8[32] channel_pair_sha256
480  u8[32] candidate_control_close_proof_sha256
```

Its digest is SHA-256 of domain
`tetra.control-seal.proc-fd-transfer.v1\0` and the exact record with bytes
416..447 zero. Candidate closes fd200..206 after successful send, requires all
seven `fcntl(F_GETFD)` calls to fail `EBADF`, and sends exact
`CandidateProcSourceCloseV1` before ACK:

```text
0    u8[8]  magic = "T4CSCLS1"
8    u32    abi = 1
12   u32    bytes = 256
16   u32    source_count = 7
20   u32    closed_bitmap = 0x7f
24   u8[32] attempt_binding_sha256
56   u8[32] execution_generation_id
88   u8[32] candidate_identity_sha256
120  u8[32] transfer_sha256
152  u8[32] delegated_table_sha256
184  u8[32] ordered_source_identity_set_sha256
216  u8[32] close_callsite_sha256
248  u64    close_sequence = 1
```

Its domain is `tetra.control-seal.proc-source-close.v1\0`. Worker receives it
after the transfer packet, validates source closure, adopts target fd200..206,
performs the fd201 `EBADF`/no-change write probe and sends exact
`CaptureFdAdoptionAckV2`:

```text
0   u32    abi = 2
4   u32    bytes = 128
8   u32    status = 1 PASS
12  u32    fd_count = 7
16  u8[32] attempt_binding_sha256
48  u8[32] proc_exchange_root_sha256
80  u8[32] worker_filter_sha256
112 u8[16] zero
```

`ProcExchangeRootV1` is SHA-256 of domain
`tetra.control-seal.proc-exchange-root.v1\0`, transfer digest, source-close
digest and delegated-table digest. ACKv2 uses domain
`tetra.control-seal.proc-adoption-ack.v2\0` plus the exact 128 bytes. It carries
no user cmsg; candidate validates one worker ucred and then closes fd196.

Worker requires peer EOF with zero result, flags and ancillary count, closes
fd199, proves `EBADF`, then sends exact `WorkerProcReadyV1` on worker fd3:

```text
0    u8[8]  magic = "T4CSWPR1"
8    u32    abi = 1
12   u32    bytes = 256
16   u32    flags = 0x0f
20   u32    ready_sequence = 1
24   u8[32] attempt_binding_sha256
56   u8[32] execution_generation_id
88   u8[32] worker_identity_sha256
120  u8[32] proc_exchange_root_sha256
152  u8[32] adoption_ack_v2_sha256
184  u8[32] worker_filter_sha256
216  u8[32] channel_close_proof_sha256
248  u64    adopted_ordinal_bitmap = 0x7f
```

The channel-close domain is
`tetra.control-seal.proc-channel-close.v1\0`; WorkerProcReady uses
`tetra.control-seal.worker-proc-ready.v1\0` plus its exact 256 bytes. Flags are
ADOPTED, SOURCE_CLOSE_VERIFIED, WRITE_PROBE_EBADF_NO_CHANGE and
DIRECT_CHANNEL_CLOSED. Controller validates one worker ucred. `SO_PEERCRED`
binds only controller creation provenance and is forbidden as message origin.

### Worker activation after WSTOPPED

Worker fd3 remains its distinct authenticated controller bootstrap/control
`SOCK_SEQPACKET`; candidate fd3 is already closed. Neither fd3 is the private
fd196/fd199 pair. After COMMIT, receipt seal, source-close, ACKv2, direct-channel
close, authenticated WorkerProcReady, self-stop and pidfd WSTOPPED proof, the
controller samples a new checked-add 30-second capture deadline and sends one
`CaptureWorkerStartV3`. It is exactly 512 little-endian bytes:

```text
0    u8[8]  magic = "T4CSACT3"
8    u32    abi = 3
12   u32    bytes = 512
16   u32    flags = 0x0000000f; all other bits zero
20   u32    proc_fd_count = 7
24   u32    pread_passes = 2
28   u32    reads_per_pass = 11
32   u8[32] attempt_binding_sha256
64   u8[32] execution_generation_id
96   u8[32] candidate_identity_sha256
128  u8[32] worker_proc_ready_sha256
160  u8[32] controller_identity_sha256
192  u8[32] trace_receipt_pair_sha256
224  u8[32] bootstrap_envelope_sha256
256  u8[32] bootstrap_commit_sha256
288  u8[32] proc_binding_sha256
320  u8[32] proc_transfer_sha256
352  u8[32] proc_adoption_ack_sha256
384  u8[32] stop_observation_sha256
416  u8[32] capture_contract_sha256
448  u64    capture_deadline_monotonic_ns
456  u64    activation_sequence = 1
464  u8[32] snapshot_container_authority_binding_sha256
496  u8[16] reserved_zero
```

Flags are WSTOPPED proved, bootstrap committed, proc adoption ACKed and no
rights. WorkerProcReady transitively binds the worker identity and closed direct
channel. Snapshot authority binding commits bootstrap row6, its controller RO
monitor, attempt, zero initial size, exact 3,178,496 terminal size and seal mask
15; it is not a false future-content digest. Activation digest is
`SHA256("tetra.control-seal.capture-worker-start.v3\0" || record)`. The worker
receives one seqpacket with `MSG_CMSG_CLOEXEC`, zero rights and one
kernel-validated controller `SCM_CREDENTIALS`, rejects truncation, PEEK, a
second activation or wrong sequence, then closes fd3 before its first proc
read. S3 binds the activation digest, receive time, control-channel identity
and close proof.

### Digest preimages

Every protocol digest below is raw SHA-256. `DOMAIN` is the listed ASCII domain
including its terminal NUL; `||` is byte concatenation; integers are fixed-width
little-endian; `SHA32` is 32 raw bytes. Exact records include every reserved
zero. These binary preimages are never JCS, hex text or length-prefixed unless
the row explicitly names a length.

```text
CaptureReady
  domain tetra.control-seal.capture-ready.v1\0
  DOMAIN || exact CaptureReadyV1[512]
ReadyAccepted
  domain tetra.control-seal.capture-ready-accepted.v1\0
  DOMAIN || exact CaptureReadyAcceptedV1[128]
TerminalState
  domain tetra.control-seal.terminal-state.v1\0
  DOMAIN || control_u64 || root_gen_u64 || lifecycle_gen_u64 || evidence_seq_u64
  || terminal_deadline_u64 || control_sha32 || evidence_sha32 || plan_sha32
ReceiptSinkPolicy
  domain tetra.control-seal.receipt-sink-policy.v1\0
  DOMAIN || mode_0600_u32 || mfd_flags_3_u32 || initial_size_0_u64
  || terminal_size_160_u64 || terminal_seals_15_u32
ReadyReauthentication
  domain tetra.control-seal.capture-ready-reauth.v1\0
  DOMAIN || attempt32 || generation32 || ready_sha32 || candidate_pidfd32
  || starttime_u64 || trace_state32 || controller_id32 || received_time_u64
ReadyCallsite
  domain tetra.control-seal.capture-ready-callsite.v1\0
  DOMAIN || C5_R2_program_sha32 || sendmsg_rule_semantic_sha32
  || sendmsg_resolved_tuple_sha32 || syscall_site_bytes_sha32
```

Bootstrap object identity uses domain
`tetra.control-seal.bootstrap-object-identity.v1\0` and:

```text
DOMAIN || attempt32 || generation32
|| exact row128 with object_identity bytes88..119 zero
|| class_u32 || class_flags_u32 || primary_sha32 || secondary_sha32
```

Classes are MEMFD=1, IMMUTABLE_FILE=2, BOUND_PROC_DIRECTORY=3 and
UNIX_SEQPACKET_ENDPOINT=4. Immutable files bind content; procdir binds procfs
mount plus TGID/start; sockets bind endpoint options/cookie. Mutable memfd class
extensions are zero. There is no variable extension or cyclic self-hash.

```text
DescriptorTable
  domain tetra.control-seal.bootstrap-descriptor-table.v1\0
  DOMAIN || attempt32 || generation32 || row_count_9_u32 || exact rows0..8
Envelope
  domain tetra.control-seal.bootstrap-envelope.v1\0
  DOMAIN || exact envelope2048
AdoptedSubset
  domain tetra.control-seal.bootstrap-adopted-subset.v1\0
  DOMAIN || envelope_sha32 || endpoint_role_u32 || first_ordinal_u32 || count_u32
  || exact contiguous rows || endpoint_extension64
  candidate extension = fd199_EBADF_proof32 || candidate_fd3_binding32
  worker extension = zero32 || worker_fd3_binding32
CandidatePrivateSinkReservation
  domain tetra.control-seal.candidate-private-sink-reservation.v1\0
  DOMAIN || attempt32 || generation32 || fd_199_u32
  || pre_PREPARE_EBADF_i32 || pre_dup3_EBADF_i32 || fcntl_callsite_sha32
PrepareAck
  domain tetra.control-seal.bootstrap-prepare-ack.v1\0
  DOMAIN || exact ack128
PrepareAckPair
  domain tetra.control-seal.bootstrap-prepare-ack-pair.v1\0
  DOMAIN || candidate_ack_sha32 || worker_ack_sha32
BootstrapCommit
  domain tetra.control-seal.bootstrap-commit.v1\0
  DOMAIN || exact commit128
ControllerSourceClose
  domain tetra.control-seal.controller-source-close.v1\0
  DOMAIN || attempt32 || prepare_ack_pair_sha32
  || nine_ordered_source_close_results
  || two_original_direct_endpoint_close_results
```

The channel-pair digest domain is
`tetra.control-seal.proc-channel-pair.v1\0`. Its preimage is attempt,
generation, candidate/worker `SO_COOKIE` u64 values, both socket dev/inode u64
pairs, AF_UNIX/SOCK_SEQPACKET/protocol-zero u32 values, both PASSCRED-one u32
values, controller PID and creator TID. Endpoint order is candidate then worker.

The ucred-observation domain is
`tetra.control-seal.kernel-ucred-observation.v1\0`. Its preimage is attempt,
generation, channel digest, message-role u32, bound sender-identity digest,
PID/UID/GID u32, PID/user namespace inode u64 and type-specific sequence u64.
It records the receiver's kernel-validated observation, never a sender claim.

Control-channel binding uses domain
`tetra.control-seal.control-channel-binding.v1\0` and attempt, generation, role,
child/controller identities, socket cookie, dev/inode and PASSCRED one. The
close-proof digest is its domain plus exact `CandidateControlCloseProofV1`.
The controller close observation uses domain
`tetra.control-seal.candidate-control-close-observation.v1\0` and attempt,
channel binding, COMMIT, EOF sequence, zero receive result, zero message flags
and zero ancillary count.

```text
Transfer
  domain tetra.control-seal.proc-fd-transfer.v1\0
  DOMAIN || exact transfer512 with bytes416..447 zero
DelegatedProcFdIdentity
  domain tetra.control-seal.delegated-proc-fd-identity.v1\0
  DOMAIN || attempt32 || ordinal_u32 || source_fd_u32 || target_fd_u32
  || role_u32 || access_u32 || raw_F_GETFD_u32 || raw_F_GETFL_u32
  || st_dev_u64 || st_ino_u64 || st_mode_u32 || st_uid_u32 || st_gid_u32
  || st_nlink_u32 || initial_offset_u64 || fmode_bit_u32 || proc_binding_sha32
DelegatedProcTable
  domain tetra.control-seal.delegated-proc-table.v1\0
  DOMAIN || RFC8785_JCS_exact_seven_C3_rows
ReceiptSealReadback
  domain tetra.control-seal.receipt-seal-readback.v1\0
  DOMAIN || attempt32 || sink_object_id32 || exact_runtime_receipt160
  || size_160_u64 || seals_15_u32 || before_fstat_sha32 || after_fstat_sha32
SourceIdentitySet
  domain tetra.control-seal.proc-source-close-set.v1\0
  DOMAIN || attempt32 || generation32 || count_7_u32
  || seven ordered (ordinal_u32, source_fd_u32, identity32, EBADF_i32)
SourceClose
  domain tetra.control-seal.proc-source-close.v1\0
  DOMAIN || exact source_close256
SourceCloseCallsite
  domain tetra.control-seal.proc-source-close-callsite.v1\0
  DOMAIN || C5_R2_program_sha32 || seven_ordered_close_rule_sha32s
  || seven_ordered_EBADF_rule_sha32s || source_fd_set_200_to_206_sha32
ProcExchangeRoot
  domain tetra.control-seal.proc-exchange-root.v1\0
  DOMAIN || transfer_sha32 || source_close_sha32 || delegated_table_sha32
AdoptionAckV2
  domain tetra.control-seal.proc-adoption-ack.v2\0
  DOMAIN || exact ack128
WorkerFilterBinding
  domain tetra.control-seal.worker-filter-binding.v1\0
  DOMAIN || attempt32 || generation32 || C6_W2_program_sha32
  || terminal_callsite_manifest_sha32 || delegated_table_sha32
  || worker_identity_sha32
DirectChannelClose
  domain tetra.control-seal.proc-channel-close.v1\0
  DOMAIN || attempt32 || generation32 || channel_pair_sha32 || source_close_sha32
  || ack_v2_sha32 || eof_sequence_u64 || recv_result_i64_zero
  || msg_flags_u32_zero || ancillary_count_u32_zero
WorkerProcReady
  domain tetra.control-seal.worker-proc-ready.v1\0
  DOMAIN || exact worker_proc_ready256
SnapshotAuthorityBinding
  domain tetra.control-seal.snapshot-authority-binding.v1\0
  DOMAIN || attempt32 || envelope_sha32 || exact ordinal6_row128
  || controller_RO_monitor_id32 || initial_size_0_u64
  || terminal_size_3178496_u64 || terminal_seals_15_u32
CaptureWorkerActivation
  domain tetra.control-seal.capture-worker-start.v3\0
  DOMAIN || exact activation512
WorkerDescriptorClose
  domain tetra.control-seal.worker-descriptor-close.v1\0
  DOMAIN || attempt32 || worker_identity32
  || seven_ordered_target_fd_EBADF_results || direct_channel_close_sha32
  || worker_control_close_sha32
```

### Distinct terminal seccomp profiles

The current seccomp v1 bundle has 20 B0/C1/W2/R2/H0..H3 objects and remains
historical input only for this path. It is not widened and reactor R006/R007
send/recv ranges are not reused. `V1-041P` owns compiler v2 and must emit the
exact `V1-041P_FINAL_V2_32_OBJECT_RECEIPT`: Host variant zero, C variants1..7,
four programs per C variant and 32 program objects total. `V1-041S` consumes
that receipt. `V1-042S`, descending through V1-041S/V1-041/V1-042, owns exact
terminal sources, callsite resolution and these distinct final programs:

```text
C5_R2_CONTROL_CANDIDATE_V1
C6_W2_CONTROL_WORKER_V1
C7_R2_CONTROL_CONTROLLER_V1
```

The evidence-required candidate selects C5 before workload role publication;
ordinary R2 remains byte-identical. C5 contains the normal candidate runtime
R2 authority plus unique exact terminal callsites. C6 contains only capture-
worker bootstrap, direct exchange, result-write/seal and bounded capture calls.
C7 contains controller pidfd/wait/timerfd/object/IPC lifecycle calls and no
target-memory read/write call. No process consumes another process's profile.

Candidate terminal callsites are exact `sendmsg`, `recvmsg`, `close`, `fcntl`,
`dup3`, `fstat`, `getsockopt`, `pwrite64`, `pread64`, `openat2`,
`clock_gettime`, `tgkill(SIGSTOP)` and exit tuples. Worker callsites are exact
`sendmsg`, `recvmsg`, EOF receive, close/fcntl/dup3/fstat/getsockopt, the one
EBADF write probe, bounded preads, result writes/seals/readback, clock and exit
tuples. Controller lifecycle tuples are separately manifested by V1-042S.
Every rule has one unique syscall IP and `TUPLE6 count=1`; unused arguments are
zero. No wildcard, PRODUCT6 reactor range, post-install filter, callback, heap,
path fallback or second thread is allowed.

Each process owns one preallocated 4,096-byte RW/NX terminal page:

```text
0..2047     exact record region
2048..2303  ancillary region
2304..2319  x86-64 iovec
2320..2375  x86-64 msghdr
2376..2387  ucred observation mirror
2388..4095  zeroed scratch
```

The 17 candidate/worker IPC callsite rows and ten controller IPC rows in C3
freeze fd, direction, record type, rights count and ancillary policy. Sender
CFG evidence proves no user credential cmsg. Any compiler, variant, source,
callsite, buffer or program-byte change invalidates the V1-041P receipt,
V1-042S evidence, P75 descendants and every control-seal release artifact.

Every schema is closed at the root. Every root property is required. Schema IDs
and `schema` values are version-specific. Old field names are additional
properties and reject.

The ordered delegated-fd row is closed and contains ordinal, target fd, role,
relative name, open flags, access class, origin, transfer stage, write-
capability flag and kernel fmode bit.

```text
0 fd200 PROC_DIRECTORY .      PATH_ONLY controller-bound fmode0
1 fd201 PROC_MEM       mem    READ_ONLY candidate-self-opened fmode30
2 fd202 PROC_MAPS_A    maps   READ_ONLY candidate-self-opened fmode0
3 fd203 PROC_MAPS_B    maps   READ_ONLY candidate-self-opened fmode0
4 fd204 PROC_STAT      stat   READ_ONLY candidate-self-opened fmode0
5 fd205 PROC_STATUS_A  status READ_ONLY candidate-self-opened fmode0
6 fd206 PROC_STATUS_B  status READ_ONLY candidate-self-opened fmode0
```

Every row has transfer stage
`AFTER_CANDIDATE_RECEIPT_SEALED_READBACK` and `write_capability=false`.

The successor raw bundle has 14 typed objects:

```text
TRACE,L,M,S,E,X,MAPS1,MAPS2,CONTROL1,EVIDENCE1,PLAN1,
CONTROL2,EVIDENCE2,PLAN2
```

The snapshot container remains 3,178,496 bytes. The new bundle places five
65,536-byte receipt slots after it in causal order:

```text
TRACE offset 3182592
L     offset 3248128
S     offset 3313664
E     offset 3379200
X     offset 3444736
bundle bytes 3510272
```

The 4,096-byte header has capacity for all 14 fixed 96-byte rows. Y2 and V3 are
not members of the bundle: Y2 authenticates the sealed bundle and V3 evaluates
Y2 afterward.

## Failure behavior

Any missing receipt, ordering violation, identity drift, extra or reordered fd,
wrong fmode, writable description, short read, `EINTR`, byte drift, close
failure, revocation failure, timeout, premature continue, seal mismatch,
schema substitution or verifier mismatch is terminal for the attempt.

Rollback is phase-indexed and deterministic:

| Last reached phase | Reverse close order |
| --- | --- |
| before accepted Ready | fd3 peers, pidfds; kill/join/reap |
| objects created, not PREPARED | rows8..0 sources, RO monitors, objects |
| PREPARE partial | adopted targets descending, staging descending, sources |
| one-sided COMMIT | both cohorts killed; same reverse table; no L2 |
| candidate fd3 closed | candidate198/197/196 then worker199/198/197/194..192 |
| sink moved to199 | candidate proc sources, fd196, private199 after kill |
| proc packets queued | worker206..200, worker199, candidate196, private199 |
| WorkerProcReady sent | worker206..200/fd3, private199 after candidate reap |
| activation/capture | worker206..200/fd3/results, private199 after reap |

The controller closes only descriptors it owns. It never claims to close a
child descriptor. For an unresponsive child, closure is proven only after
pidfd SIGKILL, join, reap and dead-process observation. Prepare/commit is a
fail-closed cohort transaction, not a false simultaneous-delivery guarantee.
A one-sided COMMIT is possible, terminal and nonpromotable. No target is reused,
no transaction is retried and no partial launch receipt is emitted.

There is no retry, Yama relaxation, capability escalation, ptrace path,
process-VM path, core-dump path, schema translation or degraded evidence mode.

## Concurrency and memory ordering

Both trace-receipt verifications happen-before workload admission. Workload
completion, terminal seal and extent rehash happen-before Ready. Ready
reauthentication and ReadyAccepted happen-before sensitive-object creation,
envelope freeze and either PREPARE. Both PREPARE_ACK records happen-before
either COMMIT. COMMIT happens-before candidate fd3 close, receipt sink adoption,
proc open, worker result write or activation.

Receipt seal/readback happens-before the first proc open. Transfer send
happens-before candidate source close, and source-close record happens-before
worker ACKv2. ACKv2 happens-before candidate fd196 close. Candidate close causes
the worker EOF observation; EOF and worker fd199 close happen-before
WorkerProcReady. WorkerProcReady and WSTOPPED may reach the controller in either
order, but both acquire-validations happen-before activation.

Controller WSTOPPED proof happens-before activation. Candidate remains stopped
through both read passes. Worker seal/readback and release publication happen-
before controller acquire replay. Worker close proof and exit happen-before X3.
X3 and the raw-bundle seal happen-before Y2. Y2 seal/readback happens-before
validator exec and V3.

No hash races a writer. No state word, descriptor generation or attempt ID may
wrap or be reused.

## Resource limits

- controller processes: one;
- capture workers: one;
- candidates: one task at stop;
- CaptureReady records: one exact 512-byte request and one 128-byte acceptance;
- sensitive objects/rights before ReadyAccepted: exactly zero;
- bootstrap capability record: one exact 2,048-byte record;
- bootstrap descriptor rows: exactly nine;
- bootstrap PREPARE packets: exactly two;
- bootstrap PREPARE_ACK records: exactly two of 128 bytes;
- bootstrap COMMIT record: one 128-byte value delivered twice;
- candidate bootstrap rights: exactly three;
- worker bootstrap rights: exactly six;
- private candidate-worker channels: one socketpair, two endpoints;
- candidate control-close proofs: one exact 128-byte record;
- proc-transfer records: one exact 512-byte record plus seven rights;
- source-close records: one exact 256-byte record;
- adoption ACKv2 records: one exact 128-byte record;
- WorkerProcReady records: one exact 256-byte record;
- worker activation records: one exact 512-byte `CaptureWorkerStartV3`;
- proc descriptions transferred: exactly seven;
- worker target fds: exactly 200..206;
- proc-mem passes: exactly two;
- preads per pass: exactly eleven;
- target bytes per pass: exactly 536,576;
- target bytes total: exactly 1,073,152;
- maps snapshots: two, each at most 1,048,576 bytes;
- status snapshots: two, each at most 65,536 bytes;
- stat snapshots: one, at most 4,096 bytes;
- capture scratch: one fixed 65,536-byte region;
- terminal IPC pages: one fixed 4,096-byte page per process;
- child terminal IPC callsites: exactly 17; controller IPC callsites: ten;
- seccomp v2 program objects: exactly 32; final C5/C6/C7 profiles: three;
- memrt terminal deadline: one frozen absolute value, never extended;
- capture deadline: a distinct absolute checked-add 30 seconds after WSTOPPED;
- raw-bundle objects: exactly 14;
- raw-bundle bytes: exactly 3,510,272;
- verdicts: exactly one terminal V3 per accepted Y2.

Cap-plus-one, integer wrap, generation wrap, deadline extension or resource
fallback rejects.

## Migration path and compatibility

The migration is rebuild plus fresh evidence:

1. retain v1/v2 schemas and reports as immutable historical inputs;
2. finish V1-041P compiler v2 and its exact 32-object final receipt;
3. make V1-041S consume that receipt and V1-042S emit C5/C6/C7 policies;
4. implement C3/L2/S3/X3/Y2/V3 producers and validator together;
5. add the 1,024-byte trace pair to the raw bundle and regenerate goldens;
6. regenerate exact schema pins and equality edges from the new files;
7. replay on the pinned kernel with both distinct deadlines;
8. invalidate every old RTM, package, hardware and release aggregate.

Compatibility is exact within one ABI generation. There is no field adapter,
mixed-version bundle, old-to-new JSON translation or report restamping. A v1
or v2 artifact fails current validation even when its `schema` string is
changed.

## Negative tests

The implementation and independent verifier must reject at least:

- missing, stale, one-sample or timing-invalid trace receipt;
- any sensitive object creation or right before ReadyAccepted;
- Ready before workload completion, terminal seal or exact three-extent rehash;
- 256/511/513-byte Ready, wrong extent/base/generation/deadline or right-bearing
  Ready/acceptance;
- one endpoint receipt omitted, duplicated or substituted for the other;
- any sensitive candidate/worker result fd inherited through protected exec;
- a 2,047/2,049-byte envelope, wrong header/row/tail or nonzero reserved byte;
- eight or ten bootstrap rows, 2/5 rights, reordered subsets or second cmsg;
- candidate/worker use before both ACKs and exact COMMIT;
- missing ACK, early COMMIT, split-brain COMMIT or partial rollback;
- wrong bootstrap target fd, occupied target, in-place rename or fd fallback;
- candidate fd199 occupied before PREPARE or immediately before sink move;
- candidate fd3 live at receipt write or absent/wrong close proof at transfer480;
- wrong access, OFD, identity, size, seal or policy-mask row;
- `SO_PASSCRED` set by a child, set after PREPARE or cleared after adoption;
- transfer through controller fd3 or any relay instead of fd196 to fd199;
- `SO_PEERCRED` accepted as candidate message-origin authority;
- missing, duplicate or wrong kernel-validated `SCM_CREDENTIALS`;
- sender CFG with any user credential cmsg, or receiver claim that distinguishes
  auto-attached from explicit kernel-validated identical credentials;
- source-close after ACKv2, missing fd200..206 `EBADF`, wrong bitmap or identity;
- ACKv1, ACKv2 without exchange root, fd196 close before ACK or worker fd199
  close before the source-close packet;
- WorkerProcReady before peer EOF/fd199 close, wrong bitmap/filter/ucred;
- activation before WorkerProcReady, direct-channel close, receipt seal or
  WSTOPPED proof;
- activation over fd196/fd199, with any right, wrong controller credentials,
  wrong sequence, a second packet or fd3 live at the first proc read;
- nonzero dumpability, tracer or extra task;
- any dumpability/ptracer/process-VM/pidfd-getfd production callsite;
- procdir from another PID, mount, device, inode, TGID or starttime;
- six or eight fds, reordering, duplication, collision or extra ancillary data;
- any non-candidate origin for mem/maps/stat/status;
- fd201 without fmode bit 30, with write access or successful pwrite;
- wrong fd200..206 mapping or retained staging/source description;
- reuse of generic R006/R007 ranges, one shared candidate/worker profile,
  v1 20-object receipt accepted as V1-042S predecessor, or any program count
  other than 32;
- activation before WSTOPPED or read while the candidate runs;
- 10 or 12 calls per pass, wrong order/offset/count or retry;
- 1,073,151 or 1,073,153 target bytes;
- maps/status drift, short/zero/EINTR/EIO read or nonzero unused tail;
- missing close proof, live proc capability or failed old-mm revocation replay;
- Y2 claiming a verdict or V3 emitted before Y2 seal/readback;
- an old field injected into any successor object;
- old object with only its schema string changed;
- new pread field renamed to a process-VM predecessor field;
- copied schema digest, translated report or restamped status token;
- raw object count 13, trace receipt omitted from bundle or bundle size drift;
- a PASS V3 with non-NONE failure, or FAIL with technical promotion true.

## Evidence gates

Before implementation, the pinned-kernel procfs transfer probe must prove in
one attempt that a protected dumpable-zero candidate can open its own proc-mem
read-only, the delegated description remains readable by the sibling while the
candidate is stopped, every write returns `EBADF`, old-mm revocation rejects a
stale description and a same-UID ancestor cannot attach.

The implementation producer command shape is frozen by C3. It emits C3, L2,
S3, X3, the 14-object bundle and Y2. The independent validator accepts only
sealed read-only evidence and emits V3 through a separate fd.

The focused schema verifier must:

1. validate all six successor schemas and IDs;
2. prove every root is closed and every root property required;
3. prove the exact nine-row bootstrap table, seven-row proc table, lifecycle
   order and numeric constants;
4. reject all seven predecessor field names in all six schemas;
5. reject four representative translation mutations;
6. reject restamping of each historical family;
7. label predecessor corpus replay `HISTORICAL_NONPROMOTABLE`;
8. reject all 18 bootstrap topology, count, ordering and origin mutations;
9. reject ten Ready, 15 digest-preimage, ten source-close and eight terminal-
   channel/profile mutations;
10. reject all eight worker-activation ABI/order/authority mutations;
11. record exact source digests and mutation counts.

V1-041P evidence must bind compiler-v2 schema, 32 ordered program objects,
independent oracle and final receipt. V1-042S evidence must consume that exact
receipt plus C3, resolve all 27 terminal IPC rows and every non-IPC callsite,
emit C5_R2/C6_W2/C7_R2 bytes and negative-test cross-profile substitution,
R006/R007 reuse, argument/range widening, user-ucred cmsg and program drift.
L2 consumes the v2 final receipt, terminal callsite manifest, all three exact
program digests, terminal-channel profile and runtime ucred observations. S3
consumes WorkerProcReady, activation and both channel-close proofs.

Hardware promotion later requires fresh same-commit trace, transfer, capture,
close, revocation, raw-bundle and verdict artifacts. Schema-only success is not
runtime evidence.

## Rejected alternatives

Yama scope one with a named ptracer is rejected because ptrace authority can
invalidate the shadow-stack/control-seal property and depends on an ancestor
relationship not held by the sibling worker.

Yama scope two plus `CAP_SYS_PTRACE`, controller ptrace, core dump,
`process_vm_readv`, `process_vm_writev`, writable proc mem and `pidfd_getfd` are
rejected because they add stronger cross-process authority than the evidence
requires.

Candidate self-copy is rejected as the sole observation because it is not
independent. A microVM is rejected for v1 because it adds a second scheduler,
memory owner and device lifecycle without improving the signed in-guest state
boundary enough to justify the new attack surface.

Report translation and restamping are rejected because they can manufacture a
new schema label without reproducing the new causal evidence.

Immediate-post-trace delivery of the direct pair is rejected even though its
topology is sound: it leaves proc-mem and result authority live across arbitrary
workload duration and forces an unnecessarily wide pre-materialized filter.
Terminal Ready gating minimizes capability lifetime without adding a dynamic
filter, second scheduler or controller memory authority.

Controller relay of the seven proc descriptions is rejected because it gives
the lifecycle owner an unnecessary target-memory capability and erases direct
candidate origin. Pre-exec or post-trace/pre-Ready candidate-worker endpoints
are rejected because they violate the terminal least-authority boundary. The
selected private pair is created only after ReadyAccepted and each receiver
authenticates the live sender with one kernel-validated ucred.

## Residual risks and nonclaims

The design depends on the pinned kernel's procfs open-description, fmode and
old-mm revocation behavior. The mandatory same-kernel probe gates that
assumption; failure marks the platform unsupported and does not select a
fallback.

The read-only proc-mem description is a powerful confidentiality capability
while held. Selected worker code, exact offsets, immutable filters, one stopped
candidate and prompt close bound it. Worker-image, kernel, root, hypervisor and
firmware compromise are outside the claim.

Candidate source-close is a credentialled self-attestation joined to exact
closed-callsite and worker EOF evidence; it is not an independent kernel proof
of another process's fd table. S3/V3 claim this bounded composite only. Worker
holds proc-mem for the terminal exchange/capture window; unsupported fmode30 or
old-mm33 behavior has no fallback.

Schema verification proves contract closure, not implementation or hardware
behavior. No technical PASS authorizes RC or final publication.

## Provenance, source digests and review evidence

Observed source digests at adjudication:

```text
ADR-CSE-006.md
512e863254a41f0841e84b8b3cf2b7b209fbc7518fff9335e0e5ccb9e5762086
P64-control-seal-immutable-raw-bundle-v1.md
2a0922a7f27b8c471b7b374724c7170866769fd85c6ecc2bac545d9dd3202f15
P95-read-only-procfs-control-seal-capture-v1.md
ed33b8edaba0d3a4ded3d6181253feafb7f0599753bde3cbbdde5e0743e98c30
P123-trace-bundle-source-replay.md
6bb8a0397ebeba6c561baea25961a6ac4297bf749e23752bcddf137eb8c4e4d3
P124-broker-surface-adjudication.md
46cf9fff5519584708c4dc1e5bd670c084ac44850567bbc75680784265492825
P129-live-contract-consistency.md
f6a6aee086617ddab7933bf9b0959e2e08f56fe71078bf1d5c4aa163b301650d
linux_trace_isolation_v1.md
0bb8a903a3b76e08736d377a9f7715d7b4237e7885861bfdcee5304699ab91e8
seccomp_policy_compiler_v1.md
7870e2f330034c63dd4a69fb3b31cbaf0d93cca453277234cbb8cdb56a7e316a
linux_x64_control_flow_security_profile_v1.md
85a30b79766326c3b340511803e659ac337864a0ca2264eee819387d93b87abf
execution_kernel_v1.md
9d120de61cafa3f40175b40437ec300304094bc52a4af735fa212b086fa8744e
execution_kernel_memrt_binding_v1.md
31f90eb5c5dda5dd8fc9cd468d1529e98ccac0931d60e09ace7e777a3d948206
```

Design-input independent reviewer agent IDs are:

- `/root/p118_allocator_trace_cross_rebuttal` for trace/capture ownership;
- `/root/p124_broker_surface_adjudication` for post-receipt capability and
  dumpability rebuttal;
- `/root/p136_bootstrap_crossreview` for a fresh non-author adversarial review
  of the terminal Ready, bootstrap, direct-channel and seccomp design.

P136 reported eight P1 findings. Accepted: terminal Ready gating, fd199
reservation, candidate fd3 close proof, observationally honest ucred semantics,
source-close/WorkerProcReady, exact digest preimages with `st_gid`, distinct
deadlines, distinct seccomp successors and stale-authority invalidation.
Adjudicated refinements: its proposed 256-byte Ready was rejected in favor of
the stronger bounded 512-byte direct page/generation/base/extent binding; its
proposal to delay receipt M until after ACK was rejected because sealing it
before proc open gives the shorter mutable-evidence window.

P123 source replay and P129 live-contract audit were performed by
`/root/p123_trace_bundle_verifier`, which is also the P131 integration author;
they are not misrepresented as non-author review of the final P131 bytes.

These identities are AI agents, not humans, signatures or publication gates.
The coordinator's later fresh non-author integration review must bind the final
schema/verifier source digest set before release evidence can consume it.

## Change-control rule

Any change to Ready/acceptance, trace receipt, bootstrap row/ACK/COMMIT,
control/source/channel-close proof, ACKv2, WorkerProcReady, activation byte,
digest domain/preimage, capability count, target fd, channel topology, ucred
authority, deadline, lifecycle order, fd role/origin, seccomp variant/program,
fmode bit, old-mm bit, read count/offset/bytes, raw object/bundle, schema ID,
producer, verifier, failure code or consumer requires a versioned successor.

That change invalidates C3/L2/S3/X3/Y2/V3, every schema pin and golden, Kernel
and memrt projections, RTM, security authority graph, package, hardware, RC and
final evidence. Historical artifacts remain immutable and nonpromotable.

No implementation agent may choose a different capture, retry, compatibility,
translation or fallback design.
