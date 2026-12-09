# Tetra v1 Release Evidence Architecture

Status: `DECIDED`

Contract ID: `tetra.release-evidence.v1`

Decision date: 2026-07-14

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This document freezes the internal evidence, invalidation, CI and retention
architecture. It neither claims a future run has occurred nor authorizes an
external publication.
The normative publication child contract is
`docs/architecture/release_publication_transaction_v1.md`, audited at SHA-256
`2f09853b9b569e4fb1d142267a1078d11c304411c946425c0799bfcb03b9c433`.

## 1. Provenance and observed state

Adjudication used branch `main`, source HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09` and preserved the user-owned dirty
overlay. Directly audited current paths include:

- `scripts/release/gate.sh`;
- `tools/internal/repocmd/validate-release-state/main.go`;
- `tools/internal/repocmd/run-gate/main.go`;
- `tools/internal/gatecontract/`;
- `tools/internal/reportdir/`;
- `.github/workflows/ci.yml`;
- `.github/workflows/release-packages.yml`;
- `scripts/release/security-review.sh`;
- `docs/generated/v1_0/`.

Current gates accept short SHAs, tolerate dirty tracked state, copy historical
performance data, treat prose as review authority, build a mutable aggregate and
mix proof with publication. Current generated reports are historical diagnostics
only. Green validation of their present schema does not prove v1 promotion.

Audited SHA-256 source seals are:

- `scripts/release/gate.sh`:
  `3e66733c0bb4dd8d1736c2ff63d8cdb2223add828b2a9616f6e6b44d47d5059a`;
- `tools/internal/repocmd/validate-release-state/main.go`:
  `7894dadf1d77d1de1ed40dd393e4b8d94393f364ff9d7f6d76876183769f9547`;
- `tools/internal/repocmd/run-gate/main.go`:
  `c4e0b9615b95100628842d14a009d43bfe49c9bfaed9aecd5493a5a5e83e6baa`;
- `.github/workflows/ci.yml`:
  `c3800c76d59be85695fc99ffbf90ab40ff1043679e594fd33cecfeeca71486c2`;
- `.github/workflows/release-packages.yml`:
  `4f3a338c7987f24250be42b0afecc06e5db1701b252e2c448490bc20cf2a94f3`;
- `scripts/release/security-review.sh`:
  `f7ac5066ca7d5891290d9bb0d0a96e5bd7ad6d5daed0e1f0f5c45c62c4611528`.

Directory seals hash the sorted `sha256sum` rows, including relative paths:

- `tools/internal/gatecontract/`:
  `63d73aae36e80b4927addd002a78515159a0e3542370b2d12cc5f5508f9a5c93`;
- `tools/internal/reportdir/`:
  `cb587c55f623e92ac8308d11d05f92eb2e788400d8555f54d7d8596b966d23a7`;
- `docs/generated/v1_0/`:
  `748bc567e228e3337c6274ea274414d38f46e739f3eee8540a6f66f400b31460`.

## 2. Hard constraints

1. Every production claim is derived from causal raw execution on one exact
   clean source state.
2. Source identity is a lower-case full 40-hex Git SHA plus tree/status digest.
3. Producer and independent validator are different authorities in the evidence
   envelope; neither a self-authored pass nor copied report is sufficient.
4. Evidence is immutable and content-addressed. Correction creates a new root
   and a supersession record; it never overwrites history.
5. Every schema, contract, ABI, runtime, provider, toolchain, Action, image,
   threshold, corpus, asset, font and environment input is digest-bound.
6. Any changed input invalidates its producer row and every transitive consumer.
7. Task dependency and evidence invalidation are separate acyclic graphs.
8. Unrecognized field, dependency cycle, undeclared output, path traversal,
   clock reversal, dirty tree or mixed candidate key fails closed.
9. CI transport retention is not durable evidence retention.
10. Public signing happens only after a GO A7 record under
    `security_supply_chain_v1.md` and
    `release_publication_transaction_v1.md`.
11. The only human publication decisions are `A7-RC` and `A7-FINAL`. Legal
    evidence and credentials are external publish-boundary inputs. Internal
    tasks, proof, packaging and architecture never wait for another human gate.
12. A7 observation is tri-state: authenticated `GO`, explicit `NO_GO`, or
    fail-closed `UNDECIDED`. Only GO is an authorization input; none of the
    three values is a publication-complete verdict.
13. Permission ceilings, credential profiles and execution-profile digests are
    evidence inputs. A called reusable workflow can only reduce caller
    permissions; identity substitution invalidates every publication descendant.
14. `PublicSignedReceiptV1` is acyclic and contains no WORM receipt. A separate
    sidecar binds its frozen digest to two exact archive object versions and
    full-byte readback.
15. V1-145 alone produces terminal publication verification and the redacted
    public projection. V1-146 is a network-denied consumer and cannot issue or
    modify a publication verdict.
16. A terminal Memory/Kernel seal claim requires the authenticated
    `evidence_required` launch profile, a four-sealed control-receipt memfd and
    an independent stopped-process extent capture. The runtime receipt alone is
    restricted raw evidence and is never a promotion verdict.
17. The ordinary and standalone-disabled profiles perform the same terminal
    control-page seal but emit no control receipt and make no release-evidence
    claim. Missing evidence capabilities cannot weaken runtime correctness or
    silently downgrade a promotable run.

## 3. Evidence stages

Each stage creates a fresh immutable bundle and consumes only sealed locators.
The publication boundary branches rather than treating NO_GO as permission to
continue:

```text
CI_INPUT
  -> SUBSYSTEM_EVIDENCE
  -> RELEASE_AGGREGATE
  -> PACKAGE
  -> SBOM_PROVENANCE
  -> SWARM_REVIEW
  -> FINAL_UNSIGNED
  -> PUBLICATION_INTENT
  -> WAIT_A7
       -> A7NoGoRecordV1(NO_GO) -> TERMINAL_ZERO_MUTATION
       -> A7UndecidedRecordV1(UNDECIDED) -> TERMINAL_ZERO_MUTATION
       -> A7RecordV1(GO)
            -> SIGNED_PUBLICATION_AUTHORIZATION
            -> PUBLIC_SIGNED_RECEIPT
            -> PUBLIC_RECEIPT_ARCHIVE_BINDING
            -> BYTE_IDENTICAL_PUBLISH
            -> V1_145_INDEPENDENT_REMOTE_VERIFY
            -> PUBLICATION_COMPLETE
            -> V1_146_OFFLINE_CONSUME
```

The signed authorization and receipt are produced by the privileged byte-only
publisher. Before A7, signing-policy and bundle parsers execute only checked
offline conformance vectors with `identity_class:test_vector`; no pre-A7 task
requests Sigstore/publication OIDC, invokes a signer or produces a
signature-bearing run artifact. A separate evidence archive job may request
only audience-`sts.amazonaws.com` OIDC for its prefix-scoped AWS roles.
Test-vector bytes are never an ancestor of `FINAL_UNSIGNED`, signed
authorization or publication.
`A7RecordV1` is GO-only. `A7NoGoRecordV1` and
`A7UndecidedRecordV1` are separate closed schemas with no authorization, legal
token, publication OIDC or signing deadline and permit only an append-only
zero-mutation receipt. Cancellation, timeout, missing or conflicting platform
events are `UNDECIDED`, never inferred rejection or approval.

These names are immutable bundle types, not mutable states of one directory.
Sealing is terminal for a bundle. Promotion, signing, publication and remote
verification each create a new receipt bundle that names the exact parent
digest. No operation adds a field or file to a sealed parent.

The candidate key is SHA-256 over the RFC 8785 canonical input manifest. Run ID
is canonical lowercase UUIDv7 allocated with exclusive archive creation. A run
ID or attempt is never reused after success or failure; there is no seal counter
on a sealed bundle.
This evidence `run_id` is distinct from publication `attempt_id`, whose exact
shape is `github:<run_id>:<run_attempt>` and comes from the protected workflow.

`PublicationIntentV1` expires exactly 24 hours after creation. After a GO gate,
the post-gate preflight is at most ten minutes old when signing begins; signing
begins within five minutes of gate release; and the first destination mutation
begins within 15 minutes of authorization issue. An expired intent creates a
new transaction. A stale preflight or missed signing deadline creates a fresh
A7 attempt while the intent remains valid. After public RC signing, any missed
first-mutation deadline burns that RC and requires `rc.(N+1)` plus fresh
evidence. A final retry preserves the exact subjects but requires fresh A7,
preflight and authorization. No timestamp or sealed object is edited.

## 4. Canonical envelope

Schema ID: `tetra.release.evidence-envelope.v1`.

Every envelope contains:

- stage, task ID, stable ordered `claim_ids`, `nonclaims`, verdict and one
  canonical failure code;
- exact source SHA, ref, clean-tree assertion, tree digest and raw status digest;
- producer and validator IDs, paths, source SHA-256 and executable digests;
- exact argv arrays, cwd, allowlisted environment and environment digest;
- caller and callee permission maps, credential-profile ID,
  `execution_profile_sha256` and a proof that no second credential domain was
  visible to the producer process;
- start/end timestamps, exit codes, stdout/stderr/log object locators;
- schema, decision, architecture, ABI, runtime, provider and target digests;
- toolchain, Action, OCI image and external fixture digests;
- target/host/hardware profile and calibration digest;
- ordered input and output objects with digest, size and schema;
- raw-sample root and ordered dependency-report roots;
- threshold/corpus/golden/asset/font digests;
- invalidation key, supersession relation, retention class and
  `archive_required`; the envelope never contains its own archive locator.

Encoding is canonical JSON under RFC 8785. IDs and paths use NFC-normalized
ASCII where the schema requires it. Duplicate keys, duplicate object IDs,
non-finite number, ambiguous timestamp, undeclared field or unordered set fail.

`verdict:pass` is valid only after the independent validator has recomputed all
derivable values from raw inputs. A producer's requested verdict is ignored.

The bundle-root formula has no self-reference. `object_manifest_digest` is
SHA-256 over RFC 8785 canonical JSON listing raw declared objects only; it omits
the manifest, envelope and archive receipts. `envelope_digest` is SHA-256 over
the canonical envelope naming that object-manifest digest; it omits itself.
`evidence_root_digest` is SHA-256 over the byte sequence
`tetra-evidence-root-v1\0`, then the 32 raw envelope-digest bytes, then the 32 raw
object-manifest-digest bytes. Compressed archive digest is a separate identity.
The manifest cannot list itself, a receipt cannot require itself and no fixed
point or archive digest may substitute for the evidence-root digest.

## 5. Producer and validator protocol

The top-level entrypoint is `run-gate` consuming
`tetra.gate-contract.v2`. A contract specifies:

- stage, claim IDs and nonclaims;
- canonical argv arrays, never shell command strings;
- explicit environment allowlist and secret-name denylist;
- exact dependencies, inputs, outputs and schemas;
- producer and validator executables;
- timeout, process-tree policy and resource bounds;
- invalidation fields and durable retention class;
- success and failure codes.

`run-gate` starts from a fresh root, verifies source identity, executes the
producer, freezes raw output, executes an independent validator and seals the
envelope. A second seal verifier reads only frozen bytes. Version-one contracts
remain diagnostic readers and cannot emit promotable envelopes.

A promotable run materializes the exact Git commit/tree into a private mode-0700
content-addressed snapshot, verifies its archive/Merkle digest and exposes it
read-only. Output, caches and temporary state use a separate writable filesystem.
Snapshot creation and evidence roots use descriptor-relative no-follow opens,
exclusive creation and `nlink==1`; hardlinks, links, sparse/special files and
open-handle substitution reject. The complete producer process tree is killed or
joined before validation. `run-gate` recomputes commit, tree, raw status and
snapshot digest before producer start, after producer exit, at validator start,
at validator end, immediately before sealing and after both archive readbacks. A
platform that cannot prove these boundaries may emit a diagnostic envelope only.

Producer and domain validator are distinct source packages, binaries, processes
and CI jobs. Their source and executable digests must differ. The validator gets
frozen raw bytes read-only plus declared schemas, contracts and thresholds, never
the producer verdict or derived summary, and independently recomputes each claim.
The producer cannot read validator output or invoke the validator. They may share
a versioned parser, schema library or mathematical primitive only when its digest
and strict limits are declared; verdict and aggregation code cannot be shared. A
second policy/seal verifier pinned by protected workflow and executable digest
runs without candidate execution. It checks canonical bytes and graph closure but
cannot replace the domain validator. Equal producer/validator identity, missing
raw root, validator-authored raw bytes or same-job validation fails closed.

No gate may copy a tracked or historical `status:pass` report into a fresh root.
A generated manifest is an input only when its current producer, source and all
input digests match; otherwise the candidate regenerates it.

### 5.1 Rejected historical cross-process lifecycle capture

Status: `REJECTED_HISTORICAL_NONAUTHORITY`.

This subsection preserves the former ADR-CSE-006/007 process-VM evidence
profile solely for audit provenance. No task, schema, validator, report or
release consumer may implement, translate or restamp it. The normative
successor is section 5.2 and `ADR-CONTROL-SEAL-EVIDENCE-V1`.

`ControlSealEvidenceLaunchV1` is an evidence-only execution profile. It is not
an ordinary program ABI and it does not alter the Memory provider. The
controller locks and retains one creator OS thread from before either child is
forked until both pidfds are reaped. That thread performs no credential-changing
exec and cannot return to a language scheduler. It first creates the raw receipt
sink as a fresh anonymous Linux memfd with
`MFD_ALLOW_SEALING|MFD_CLOEXEC`, applies mode 0600 and verifies type, identity,
size zero and seal set zero. It then reopens `/proc/self/fd/<creator-fd>` as a
separate `O_RDONLY|O_CLOEXEC` open-file description, verifies the same
device/inode tuple and retains both descriptions temporarily. It also preopens
the mode-0555 candidate ELF, mode-0400 canonical capture contract/link evidence
and `/proc`, creates one activation pipe, and creates fresh sealable result
memfds for the snapshot container and snapshot receipt. It retains separate
O_RDONLY descriptions of both result objects.

The controller then starts one sandboxed capture worker process with raw sink
O_RDONLY at fd 192, candidate ELF at 193, contract at 194, `/proc` at 195,
activation read pipe at 196 and O_RDWR result memfds at 197/198. It closes only
its O_RDWR result-memfd creator copies after worker fork; the raw-sink O_RDWR
description remains for candidate launch. The worker marks all fixed fds
CLOEXEC after startup, installs `PR_SET_PDEATHSIG(SIGKILL)`, performs the
parent-race check, denies ptrace, `process_vm_writev`, signal, exec and network
syscalls, and waits for one activation. It may call `process_vm_readv` only
while processing that record.

The controller next forks the candidate and passes the same raw-sink O_RDWR
object as its only ingress. After candidate spawn it closes the final
controller O_RDWR raw-sink description and retains only O_RDONLY references.
The launch receipt binds worker fd 192, candidate private fd 199 and controller
raw O_RDONLY to one device/inode tuple, both access modes, the unique attempt,
execution generation, exact executable, HEAD/tree/toolchain, child pidfd and
start identity, and the descriptor's fd/device/inode/uid/gid/mode/type/link
count/access flags/size/seals tuple. Both post-fork/pre-exec stubs immediately
establish `PR_SET_PDEATHSIG(SIGKILL)` and check parent and creator-thread
identity. After the non-setid exec, each requires
`PR_GET_PDEATHSIG==SIGKILL` and rechecks parent PID/start plus the bound creator
TID before READY. The candidate authenticates the exact prelaunched worker and calls
`PR_GET_DUMPABLE`, requires one, and calls `PR_SET_PTRACER` for that one PID.
Worker and candidate real credentials are equal and launch-bound; setid,
file-capability and later credential transitions are forbidden. Yama scope 1
therefore permits the bound worker without a global Yama downgrade. A
controller death cannot leave the worker or evidence child alive.

Before exec, the post-fork launch stub uses `dup3(..., 198, 0)` for the sole
non-CLOEXEC ingress and verifies `F_GETFD==0`. Before READY or user code, the
generated coordinator authenticates REQUIRED, uses
`dup3(198, 199, O_CLOEXEC)` for its one private descriptor, verifies
`F_GETFD==FD_CLOEXEC`, closes fd 198 and separately validates `F_GETFL`, O_RDWR
and absence of `O_APPEND`. Private fd 199 consumes one lifecycle-FD credit and
is outside ordinary `FdCapabilityRegistry` teardown. REQUIRED with a missing or
mismatched sink or occupied reserved fd fails before user code. DISABLED is
immutable for that attempt, writes no receipt and is nonpromotable.

After unconditional terminal control-page sealing, the sole retained main
creates the exact 160-byte `MemrtControlSealReceiptV1` frozen by
`execution_kernel_memrt_binding_v1.md`. It revalidates the complete descriptor
tuple, writes at offset zero, requires size 160, adds exactly
`F_SEAL_WRITE|F_SEAL_GROW|F_SEAL_SHRINK|F_SEAL_SEAL`, checks exact seal equality
and reads back the identical bytes. The runtime may retry an interrupted raw
receipt read or write at most eight times; every attempt, including an
interrupted one, remains inside the original Memory/Kernel terminal deadline.
Partial, zero-progress, appended, mapped-writable, reused-descriptor,
identity-drifted or ninth-interruption objects fail with exit 70. This bounded
runtime receipt-I/O rule is distinct from capture-worker reads: a
`process_vm_readv` interruption is an immediate nonpromotable capture failure
and is never retried. The runtime does not call a path API, allocator, callback,
provider or user handler in this window.

Only after successful memfd readback does the same manifest-pinned coordinator
block `SIGCONT` with raw `rt_sigprocmask` and execute raw
`tgkill(getpid(), gettid(), SIGSTOP)`. `SIGSTOP` is uncatchable; all other
threads are already joined and asynchronous signals are blocked and routed
through the closed Kernel signal path. The retained main keeps its exact `r15`,
`WorkerBinding`, main handle, controller/worker identities and private sink
descriptor across the stop. It does not publish Kernel SHUTDOWN, revoke
`PR_SET_PTRACER`, change credentials or exit first.

The launch-bound controller observes exactly one group stop through
`waitid(P_PIDFD, ..., WSTOPPED|WNOWAIT)`, requires status `SIGSTOP`,
reauthenticates the attempt, pidfd/start identity, executable, memfd and a
one-entry task directory, and starts a distinct exact 30-second
`CLOCK_MONOTONIC` capture deadline. This
deadline never resets or extends the runtime teardown deadline. The controller
owns an absolute timerfd, both pidfds and all signal authority. It verifies the
already-bound worker, writes exactly one 256-byte `CaptureWorkerStartV1` to the
activation pipe and closes its write end; the worker exact-reads 256 bytes and
then EOF. The little-endian record is:

```text
0 abi_version:u32=1
4 record_bytes:u32=256
8 attempt_binding_sha256[32]
40 execution_generation_id[32]
72 target_pid:u32
76 controller_pid:u32
80 target_starttime:u64
88 target_pidfd_identity_sha256[32]
120 stop_observation_sha256[32]
152 candidate_executable_sha256[32]
184 capture_worker_identity_sha256[32]
216 capture_deadline_monotonic_ns:u64
224 controller_real_uid:u32
228 worker_real_uid:u32
232 reserved_zero[24]
```

Using fd 195, the worker performs exactly two `openat2` calls for
`<target_pid>/maps` with O_RDONLY|O_CLOEXEC and
`RESOLVE_BENEATH|RESOLVE_NO_MAGICLINKS|RESOLVE_NO_SYMLINKS`. Other open paths,
dirfds or flags are blocked by seccomp and closed-callsite proof. The worker has
no continue/kill authority. The controller kills and joins the worker and
stopped candidate when the timerfd expires; a Go context or an inter-syscall
clock check cannot substitute for this preemptive bound. A timeout or controller
failure emits no passing capture.

While the child is stopped, the worker independently derives the control,
evidence and PlanV5 addresses from the same-commit ELF/link layout and current
load maps. Receipt addresses are cross-checks, never address authority. Two
byte-identical bounded map snapshots must describe exact nonoverlapping R--/NX
extents of 4,096, 4,096 and 528,384 bytes. The capture worker, not the
controller, performs two complete bounded `process_vm_readv` snapshots with its
single fixed 65,536-byte scratch buffer: one 4,096-byte control read, one
4,096-byte evidence read and nine Plan reads of eight 65,536-byte chunks plus
one 4,096-byte tail. Every requested chunk must be returned in full. A
promotable attempt has exactly 22 successful calls and 22 syscall attempts;
EINTR, short progress or any retry fails that attempt. The two byte snapshots
and both map snapshots must be identical.

Worker fd 197 is one fixed `ControlSealSnapshotContainerV1`, not an
implementation-selected archive. Its exact size is 3,178,496 bytes. Header slot
0..4,095 contains magic `T4CSSNP1` at 0, ABI u32 one at 8, header bytes u32
4,096 at 12, container bytes u64 at 16, object count u32 nine at 24, index-entry
bytes u32 64 at 28, attempt digest at 32, execution-generation digest at 64,
activation-record digest at 96, capture-contract digest at 128, candidate-ELF
digest at 160, zero bytes 192..255, nine index rows at 256..831 and zero bytes
832..4,095. Each index row is kind u32, flags-zero u32, offset u64, slot bytes
u64, logical bytes u64 and content SHA-256 bytes 32.

| Kind | Object | Offset | Slot bytes | Logical bytes |
| ---: | --- | ---: | ---: | ---: |
| 1 | first maps | 4,096 | 1,048,576 | 1..1,048,576 |
| 2 | second maps | 1,052,672 | 1,048,576 | 1..1,048,576 |
| 3 | raw runtime receipt | 2,101,248 | 4,096 | 160 |
| 4 | control pass 1 | 2,105,344 | 4,096 | 4,096 |
| 5 | evidence pass 1 | 2,109,440 | 4,096 | 4,096 |
| 6 | Plan pass 1 | 2,113,536 | 528,384 | 528,384 |
| 7 | control pass 2 | 2,641,920 | 4,096 | 4,096 |
| 8 | evidence pass 2 | 2,646,016 | 4,096 | 4,096 |
| 9 | Plan pass 2 | 2,650,112 | 528,384 | 528,384 |

Every unused slot byte is zero and covered by the full-container SHA-256.
Worker fd 197 is prezeroed, filled, read back and sealed with exactly
WRITE/GROW/SHRINK/SEAL. `snapshot_object_manifest_sha256` is SHA-256 over all
3,178,496 bytes. Worker fd 198 contains 1..65,536 RFC 8785 bytes of S, is sealed
with the same four seals and is read back before the worker exits.

The worker recomputes the three physical extent SHA-256 values, parses the
SEALED lifecycle control, terminal ManifestV5, FreezePlanReceipt, full logical
525,376-byte PlanV5 and all zero tails, and matches the runtime receipt. The
live map snapshot proves the current virtual mappings, bytes and permissions;
it does not alone prove absence of every possible physical alias. The
`NO_WRITABLE_ALIAS` claim therefore also requires the same-commit RTM, closed
mapping/mprotect/mremap call-site proof, seccomp closure and proof that no extra
thread or process-creation path survived. A receipt flag cannot replace this
composite proof.

On capture success, and only after the capture worker exits zero and its result
memfds plus `ControlSealSnapshotReceiptV1` are fully sealed and replayed, the
controller rechecks WSTOPPED and uses `pidfd_send_signal(SIGCONT)`. It then
requires one matching WCONTINUED observation. The exact syscall uses
`pidfd_send_signal(pidfd, SIGCONT, NULL, 0)`; caller-supplied siginfo and
`SI_QUEUE` are forbidden. Resume does not authenticate the sender by itself:
before any identity mutation, the child executes zero-timeout raw
`rt_sigtimedwait` for blocked SIGCONT and requires `SI_USER`, the launch-bound
controller real PID/UID and unchanged controller identity. It then revokes
`PR_SET_PTRACER`, rechecks terminal identity, revokes retained Kernel identity,
closes fd 199 and exits with the expected code. A premature/external continue,
clean exit without the stop, second stop, or death after write but before the
authenticated stop rejects the run.
Controller-triggered stop, ptrace/core-dump capture, a futex/eventfd handshake
and child-copied page bytes are forbidden alternatives because they race exit,
expand the privacy boundary or remain self-report.

After clean exit, the controller atomically materializes these local restricted
objects under a new current-UID mode-0700 directory: receipt bytes, both map
snapshots, all six pass-specific extents, launch/exit receipts, the sealed
snapshot receipt and the final capture record. Each mode-0600 file is created
descriptor-relatively with no-follow and
exclusive identity, fsynced, renamed with no-replace semantics and followed by
directory fsync and full readback. No raw address or page byte enters a public
projection.

The pre-CONT worker result is `ControlSealSnapshotReceiptV1`, canonical JSON
under
`docs/contracts/release/control-seal-snapshot-receipt.v1.schema.json`, with
`additionalProperties:false`. Its exact top-level keys are:

```text
schema,status,attempt_binding_sha256,execution_generation_id,
controller_launch_receipt_sha256,
candidate_executable_sha256,head_commit,dirty,
controller_executable_binding_sha256,
capture_worker_executable_binding_sha256,capture_worker_identity_sha256,
capture_worker_start_sha256,
capture_profile_sha256,calibration_sha256,
rtm_manifest_sha256,rtm_link_evidence_sha256,
object_contract_registry_schema_sha256,child_identity_sha256,
sink_identity_sha256,stop_observation_sha256,
control_seal_receipt_sha256,evidence_stop_syscall_offset_u64,
stop_signal,waitid_code,pdeathsig,parent_race_rechecked,
worker_ptracer_authorized,task_count,
controller_memfd_access,child_memfd_access,capture_worker_kind,
capture_worker_count,
capture_deadline_ns_u64,stop_observed_monotonic_ns_u64,
capture_started_monotonic_ns_u64,capture_finished_monotonic_ns_u64,
first_maps_snapshot_sha256,second_maps_snapshot_sha256,mappings,
process_vm_readv_passes,process_vm_readv_successful_read_count,
process_vm_readv_syscall_attempt_count,process_vm_readv_bytes_u64,
control_page_pass1_sha256,control_page_pass2_sha256,
evidence_page_pass1_sha256,evidence_page_pass2_sha256,
plan_page_pass1_sha256,plan_page_pass2_sha256,
plan_logical_sha256,plan_entry_count,plan_serialized_bytes,
plan_tail_zero,no_writable_alias_composite_sha256,
snapshot_object_manifest_sha256,promotion_eligible
```

`schema` is `tetra.v1.control-seal-snapshot-receipt.v1`; `status` is
`snapshotted`, never `pass`; `dirty` and `promotion_eligible` are false.
Fixed values are signal 19, `CLD_STOPPED`, pdeathsig 9,
`worker_ptracer_authorized=true`, task count one, O_RDONLY/O_RDWR
controller/child access, `capture_worker_kind=PROCESS`, worker count one,
deadline 30,000,000,000 ns, two process-read passes, 22 successful reads,
22 syscall attempts, 1,073,152 bytes and
`plan_tail_zero=true`. `plan_entry_count` is 2..4,104 and
`plan_serialized_bytes` is exactly `64 + plan_entry_count * 128`, hence
320..525,376; it is never the 528,384-byte physical extent.
`plan_logical_sha256` covers all 525,376 logical bytes, including zero unused
rows, while each physical pass hash covers 528,384 bytes including the
3,008-byte zero page tail. Each pass-pair digest is equal and matches the
corresponding physical digest in `MemrtControlSealReceiptV1`.
`mappings` has exactly CONTROL, EVIDENCE and PLAN rows in that order, with the
closed fields defined by the schema. SHA-256 fields are lowercase 64-hex;
monotonic values use the shared semantic-u64 decimal-string type and are
nondecreasing; closed causal state transitions provide ordering. The snapshot
object manifest covers both maps, all six extents and the raw runtime receipt,
but excludes itself and the snapshot receipt.

After authenticated CONT and clean exit, the controller creates
`ControlSealCaptureReceiptV1` under
`docs/contracts/release/control-seal-capture-receipt.v1.schema.json`. Its exact
top-level keys are:

```text
schema,status,attempt_binding_sha256,execution_generation_id,
controller_launch_receipt_sha256,control_seal_snapshot_receipt_sha256,
candidate_exit_receipt_sha256,raw_object_manifest_sha256,
capture_worker_exit_observation_sha256,capture_worker_exit_code,
capture_worker_exit_signal,capture_worker_process_dead,
timerfd_deadline_enforced,timerfd_expirations,
continued_monotonic_ns_u64,exited_monotonic_ns_u64,
sigcont_sender_identity_sha256,sigcont_observation_sha256,sigcont_sent,
exit_code,exit_signal,process_tree_dead,promotion_eligible
```

`schema` is `tetra.v1.control-seal-capture-receipt.v1`; status is `captured`;
worker exit code/signal and timerfd expirations are zero; worker dead and
timerfd enforcement are true; `sigcont_sent` and `process_tree_dead` are true;
candidate exit code/signal are zero; and
`promotion_eligible` is false. It binds snapshot S rather than repeating S
fields. Here `raw_object_manifest_sha256` is the immutable worker-produced
snapshot-container manifest already committed by S; it is not the later
raw-root capture receipt Y and therefore creates no self-reference.

The three X observation hashes use exact binary preimages. Integers are little
endian and SHA-256 fields are raw 32-byte values:

```text
sigcont_sender =
  "tetra.control-seal.sigcont-sender.v1\0" || attempt || execution_generation ||
  controller_pid_u32 || controller_real_uid_u32 || controller_starttime_u64 ||
  controller_creator_tid_u32 || controller_executable || launch_receipt ||
  candidate_pidfd_identity

worker_exit =
  "tetra.control-seal.worker-exit.v1\0" || attempt || worker_pid_u32 ||
  worker_starttime_u64 || worker_pidfd_identity || CLD_EXITED_u32 ||
  exit_code_zero_u32 || exit_signal_zero_u32 || process_dead_one_u32 ||
  observed_monotonic_ns_u64

sigcont_observation =
  "tetra.control-seal.sigcont-observation.v1\0" || attempt || stop_observation ||
  pre_cont_stopped_state || sigcont_sender || send_monotonic_ns_u64 ||
  syscall_return_zero_i32 || WCONTINUED_observation || candidate_exit_receipt
```

The first stop observation uses
`waitid(P_PIDFD,...,WSTOPPED|WNOWAIT)`. Immediately before CONT, the controller
repeats `WSTOPPED|WNOHANG|WNOWAIT`, verifies `/proc/<pid>/status` group state
`T`, and proves no WCONTINUED/WEXITED event. It then consumes that exact same
stop once with `waitid(P_PIDFD,...,WSTOPPED|WNOHANG)` and requires the identical
pidfd/start/status observation before sending CONT. A missing, changed, zero or
second stop observation rejects. The authenticated blocked-SIGCONT child branch
closes the final state-check-to-send race.

The exact producer argv is:

```text
tools/cmd/capture-terminal-seal
--contract-fd=3
--candidate-fd=4
--raw-root-fd=5
--capture-report-fd=6
```

The four descriptors are respectively a mode-0400 canonical
`ControlSealCaptureContractV1`, a mode-0555 candidate ELF opened O_RDONLY and
executed from that same identity with `execveat(AT_EMPTY_PATH)`, a new mode-0700
directory and a new O_RDWR mode-0600 sealable report memfd. The independent
consumer argv is:

```text
tools/cmd/validate-terminal-seal
--contract-fd=3
--raw-root-fd=4
--producer-report-fd=5
--report-fd=6
```

Its report obeys
`docs/contracts/release/control-seal-domain-verdict.v1.schema.json` and binds the
capture receipt, raw root, same-commit RTM, closed-callsite/seccomp proof and
PASS/FAIL failure code. A path-valued CLI fallback is forbidden.

Let L be the launch receipt, M the raw 160-byte runtime receipt, S the sealed
snapshot receipt, E the candidate-exit receipt, X the final capture receipt, Y
`RawEvidenceCaptureReceiptV1` and V the independent domain verdict. X consumes
L/S/E. Y consumes the exact ordered digest list `[M,S,X]` and the frozen raw
root; Y is excluded from its own `declared_output_receipts` and raw root. V
consumes Y plus the RTM/callsite/seccomp inputs. The public envelope consumes
Y/V only after redaction. No edge points upstream. The public envelope binds
the raw-evidence-capture receipt Y and domain-verdict V digests; it does not
directly bind S, X, E, maps, addresses or page bytes.
The independent domain validator consumes the frozen raw objects and recomputes
every field; only its later evidence envelope can authorize a claim.

The evidence environment must calibrate pidfd, `waitid(P_PIDFD)`,
`pidfd_send_signal`, `/proc`, exact-worker `process_vm_readv`, Yama policy,
seccomp and monotonic-clock behavior. Missing privilege or capability rejects
promotion without changing ordinary runtime behavior. Evidence-required capture
is a Kernel-combined launch profile; Memory STANDALONE uses DISABLED. A
self-contained combined application remains eligible when launched through the
REQUIRED controller. The dependency direction is acyclic: the sealed lifecycle
extents produce M; the pre-CONT worker produces S; clean candidate continuation
produces E; X consumes L/S/E; Y consumes `[M,S,X]` plus the frozen raw root; V
consumes Y and independent proof inputs. No ancestor embeds a descendant.

### 5.2 Normative trace-receipted delegated-procfs capture

The current evidence profile is protocol ABI 3,
`TRACE_RECEIPT_DELEGATED_PROCFS_PREAD64_V1`. It is defined by
`ADR-CONTROL-SEAL-EVIDENCE-V1` and the following exact schemas under
`docs/contracts/release/`:

| Symbol | Schema file | Required role |
| --- | --- | --- |
| C3 | `control-seal-capture-contract.v3.schema.json` | closed contract |
| L2 | `control-seal-evidence-launch-receipt.v2.schema.json` | launch/adoption |
| S3 | `control-seal-snapshot-receipt.v3.schema.json` | stopped snapshot |
| X3 | `control-seal-capture-receipt.v3.schema.json` | closed capture |
| Y2 | `control-seal-raw-evidence-receipt.v2.schema.json` | sealed raw root |
| V3 | `control-seal-domain-verdict.v3.schema.json` | independent verdict |

C2/L1/S2/X2/Y1/V2 and earlier evidence is historical, nonpromotable and not
translatable. The selected lifecycle is exactly:

```text
PROTECTED_EXEC
TRACE_RECEIPTS_VERIFIED
RUNTIME_TERMINAL_CAPTURE_READY
BOOTSTRAP_CAPABILITY_ENVELOPE_FROZEN
BOOTSTRAP_CAPABILITIES_PREPARED
BOOTSTRAP_CAPABILITIES_COMMITTED
CANDIDATE_RECEIPT_SINK_ADOPTED
CANDIDATE_RECEIPT_SEALED
PROC_VIEWS_OPENED
PROC_FDS_DELEGATED
WORKER_PROC_ADOPTION_ACKED
CANDIDATE_STOPPED
WORKER_ACTIVATED_AFTER_WSTOPPED
SNAPSHOT_CAPTURED
PROC_FDS_CLOSED
OLD_MM_REVOCATION_REPLAYED
RAW_EVIDENCE_SEALED
DOMAIN_VERDICT_EMITTED
```

Candidate and worker first receive only immutable image closure and bootstrap.
Each 64-byte generic trace HELLO must obtain its own externally produced
512-byte two-sample ABI-1 receipt before capability release. L2 binds that
receipt, the trace bundle, controller/worker/candidate identities, kernel-owned
dumpable zero, tracer PID zero, task count one, proc binding, transfer and ACK,
the exact worker seccomp profile and every monotonic lifecycle boundary. L2
status is `TRACE_VERIFIED_PROC_FDS_ADOPTED`; it is never a promotion verdict.

Trace admission transfers no sensitive authority. After terminal SEALED page
rehash the candidate emits exact zero-rights 512-byte `CaptureReadyV1` over its
fd3. Controller revalidates kernel credentials, pidfd/start, trace state,
terminal digests and the frozen memrt deadline, then creates and atomically
commits the 2,048-byte nine-row capability envelope. Candidate proves private
fd199 `EBADF`, adopts and seals/readbacks the receipt before it delegates
exactly seven post-Ready descriptions in order:
proc directory, `mem`, maps-A, maps-B, stat, status-A and status-B. The worker
adopts them at fds 200..206. Fd 201 is candidate-self-opened, read-only and has
kernel FMODE bit 30; a one-byte `pwrite64` must fail `EBADF` without mutation.
There is no ptracer, Yama or cross-process memory-syscall authority.

L2 binds the exact v2 seccomp bundle and selected C5_R2 candidate, C6_W2 worker
and C7_R2 controller programs. It replays disjoint 8/9/10 message tuple roots,
the KILL-only unused leaves and all 22 worker fd201 pread post-RIPs. A
20-object receipt, union control filter or generic Broker message source is
stale evidence and cannot be restamped.

The direct fd196→fd199 transfer packet has exactly one ordered `SCM_RIGHTS` set
and one kernel-validated sender credential; `SO_PEERCRED` cannot prove sender
origin. Candidate then closes source fds 200..206, proves all seven `EBADF` and
sends exact `CandidateProcSourceCloseV1` before credentialled ACKv2. Worker
binds transfer, source closure, table and filter through `ProcExchangeRootV1`
and returns `CaptureFdAdoptionAckV2`. Candidate closes fd196 after ACKv2 and
retains receipt fd199 through authenticated CONT. Worker requires peer EOF,
closes fd199 and sends `WorkerProcReadyV1`; controller requires that record and
WSTOPPED before it sends exact no-rights 512-byte `CaptureWorkerStartV3` on
worker fd3. Worker closes fd3 before the first `pread64`.

S3 independently binds trace receipt, proc binding, 512-byte transfer,
128-byte adoption ACK, the fixed fd table, read callsite, bit-30/read-only
proof, both maps/status observations, stat, bit-33 old-mm revocation probe and
terminal descriptor-close proof. Capture is exactly two eleven-call
`pread64` passes through fd 201: 22 successes, 22 attempts, no retry and
1,073,152 bytes. `EINTR`, short/zero read, count drift, fd drift, retry,
revocation failure or remaining live proc capability rejects the attempt.

The worker retains both maps and all six control/evidence/Plan extent images,
fills and seals the exact 3,178,496-byte snapshot container, closes fds
200..206 and proves both candidate-source and worker-target closure. S3 status
is `SNAPSHOT_CAPTURED_AND_PROC_FDS_CLOSED`; promotion remains false. X3 is
emitted only after independent container/receipt replay, authenticated CONT,
clean candidate exit, worker death, zero timer expirations, fd closure and
old-mm replay. Its status is
`CAPTURE_CLOSED_NONPROMOTABLE_PENDING_VERDICT`; promotion remains false.

Y2 seals the ABI-2 raw bundle. It has a 4,096-byte header, the
3,178,496-byte container, five 65,536-byte receipt slots, fourteen objects and
total size 3,510,272 bytes. Slots are TRACE at 3,182,592, L at 3,248,128, S at
3,313,664, E at 3,379,200 and X at 3,444,736. Y2 status is
`RAW_EVIDENCE_SEALED_PENDING_SEPARATE_VERDICT`, with
`domain_verdict_emitted=false` and `promotion_eligible=false`.

V3 is emitted by the separately built verifier after Y2. It independently
replays C3, TRACE, L2, M, S3, E, X3, Y2, RTM/callsite/seccomp and every raw
object. Technical success requires `verdict=PASS`, `failure_code=NONE` and
`technical_promotion_eligible=true`. V3 always requires
`external_publication_authorized=false`; only later A7-RC or A7-FINAL can
authorize an external publication transaction.

The exact producer argv is:

```text
tetra-control-seal-capture-v3
--contract-fd
3
--trace-receipt-fd
4
--output-fd
5
```

The exact independent validator argv is:

```text
tetra-control-seal-verify-v3
--raw-evidence-fd
3
--verdict-fd
4
```

Both commands reject path arguments, surplus descriptors, old schemas,
producer verdicts and translated/restamped reports. The evidence chain is
acyclic: `C3 -> TRACE -> L2 -> M -> S3 -> E -> X3 -> Y2 -> V3`. Any semantic,
schema, source, producer, verifier, runtime, trace-hook, fd-order, read-profile
or close/revocation change invalidates that node and every descendant.

## 6. Invalidation closure

Every envelope derives its invalidation key from a schema-declared set-equal list
of all inputs and external inputs. Source commit/tree/status change creates a new
candidate and recollects the complete release root. Required fields are decisions,
producer, validator, schema, contract, ABI, runtime, provider, toolchain,
Action/image, target, threshold, calibration, corpus, golden, asset, font, host
profile and every external locator/digest. An undeclared, missing or extra input
fails; a producer cannot decide that a changed input is immaterial.

When a value changes:

1. preserve the former root;
2. emit a supersession record naming the exact changed field;
3. mark the direct producer stale;
4. traverse reverse evidence edges and mark every consumer stale;
5. rerun a child only inside the identical immutable source/input closure and
   only when task-DAG prerequisites remain satisfied;
6. seal a new root under a new invalidation key.

Report reuse after an invalidating change is `EVIDENCE_STALE_REUSE`. A same-name
file, matching prose, green old run or matching source SHA without matching
producer/schema/runtime inputs cannot stop invalidation.

Publication intent, A7 schema/event, authorization subject, destination order,
A7 classifier, caller/callee permission map, credential or execution profile,
Go build/archive/OCI producer, installer root, TUF/signing configuration, CA
bundle, ORAS tool, receipt/sidecar/public-projection schema or TD-013-P contract
drift is an invalidating input. A receipt chain from the former value remains
historical and cannot certify a new value.

For terminal lifecycle evidence, any change to the ELF/link layout, RTM,
Memory/Kernel/Actor ABI, PlanV5 or receipt schema, sealed-page producer,
controller/validator binary, seccomp policy, trace bundle, delegated-procfs
capability, FMODE/old-mm kernel bits, fd order, read/close profile or raw-object
schema invalidates the direct capture and every transitive release consumer. A
same-sized receipt or matching terminal hash cannot preserve evidence across
such a change.

## 7. Mandatory CI check contract

Eight stable checks are required on every candidate source SHA:

1. `fast`;
2. `compiler-language`;
3. `tools-cli-docs`;
4. `runtime-race`;
5. `memory-kernel-surface`;
6. `actor-platform-linux-x64`;
7. `target-matrix`;
8. `release-quality`.

Each producing job emits a checked `check-result.json`, raw logs and declared
artifacts for the exact repository/ref/SHA. A collector verifies all eight roots
and only then seals `CI_INPUT`. A display name, branch protection label or
successful GitHub conclusion alone is not evidence.

Automatic `pull_request` and protected-branch `push` triggers are restored.
Manual dispatch may add a run but cannot replace required automatic checks.
Write permissions, OIDC and publication operations are absent from these jobs.

## 8. Subsystem evidence sets

Kernel and Memory evidence includes ABI/object matrix, topology, physical
identity/TLS, provider binding, clone/start rollback, reactor conservation,
blocking-I/O bounds, Surface parity, Actor integration, cache governor and exact
shutdown.

Compiler evidence separates logical language digest, target physical ABI,
release descriptor, Memory provider and Actor/task provider. `await` requires a
native suspend/resume transcript; synchronous lowering cannot promote it.

Surface evidence binds every W02 through W12 raw child, exact A11 environment,
calibration, headed traces, GPU lifecycle, pixels, accessibility and soak data.

Actor evidence contains fourteen substantive reports. Then
`artifact-hashes.json` hashes exactly those fourteen and never itself.
`final-readiness.json` consumes the hash manifest. The outer release root binds
all sixteen objects, avoiding a self-hash cycle.

Tooling, target, stdlib, security, performance, package, SBOM, provenance and
review evidence follow the same envelope and invalidation protocol.

The signed publication grant is the canonical
`PublicationAuthorizationV1` in-toto Statement. Its fixed subjects are, in
order, `release-root.json`, `publication-intent.json`, the exact annotated Git
tag object and the sealed OCI manifest. Its predicate contains exactly
`github_release`, `ghcr_oci`, `homebrew_tap` and `sigstore_bundle` authorization
rows, each bound to an execution-profile hash. Signing the release root alone,
signing a receipt or inferring a grant from a generated report is invalid.
`PublicSignedReceiptV1` only locates and proves that signed authorization; it
contains no archive receipts. `PublicReceiptArchiveBindingV1` separately binds
the receipt digest to two immutable object versions and readbacks.

The exact RC receipt chain is authorization, public receipt, dual archive
readback and external sidecar,
private-to-public visibility/hardening, annotated tag/ref, private draft
prerelease/assets, semantic RC OCI copy, OCI digest signature, one immutable
prerelease publication with `make_latest=false`, supplemental attestation
readback and anonymous remote verification. RC never mutates the tap.

The exact final chain is authorization, public receipt, dual archive readback
and external sidecar,
public-state/hardening verification, annotated final tag/ref, private draft
release/assets, only the semantic `v1.0.0` OCI copy, OCI digest signature, one
immutable final publication with `make_latest=true`, supplemental attestation
readback, exact-parent `force:false` tap fast-forward and anonymous remote
verification. The tap fast-forward is the last mutation. Neither chain creates OCI
`latest`, `v1` or `v1.0` aliases, deletes partial state or performs cleanup.

Canonical archives and OCI layouts are produced by the Go-only
`tools/cmd/build-release-archives` and `tools/cmd/build-oci-layout` tools. Shell
archive generation, Docker, BuildKit and buildx are not promotable canonical
producers. Go is pinned to 1.26.5; ORAS is pinned to 1.3.3 and SHA-256
`9ce999f8d2de03fc03968b29d743077a58783e545e5eaa53917ca177352d0e59`.
The CA subject is
`packaging/ca/mozilla-cacert-2026-05-14.pem` at SHA-256
`86a1f3366afac7c6f8ae9f3c779ac221129328c43f0ab2b8817eb2f362a5025c`.
Trust uses the sequential Sigstore root 10-through-15 chain, trusted-root
SHA-256
`6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66`
and signing-config SHA-256
`0f5f38554e29e770d4d5d6f0e1b51fcbf84f61dc6934530a09b7a901eaad5bee`.
Every deterministic freshness refresh recollects all dependent evidence.

V1-145 is the only producer allowed to set
`publication_outcome=publication_complete`. It emits both the anonymous
`RemoteVerificationReceiptV1` and allowlisted `ReleasePublicProjectionV1`.
`GO`, GHCR push, a publisher job success and a complete mutation aggregate are
not equivalent outcomes. V1-146 consumes the frozen graph with network disabled
and may emit only `CONSISTENT` or `INCONSISTENT`; it cannot emit `PASS` or mutate
the graph.

## 9. Retention and archive policy A6

Staging lives at:

```text
.workflow/release-evidence/v1_0/staging/<source-sha>/<run-id>/
```

It is transport and work state, not the durable authority.

Before CI retention can expire, each sealed bundle is archived byte-for-byte as
a content-addressed `tar.zst`. The uncompressed stream is sorted POSIX USTAR
with commit `SOURCE_DATE_EPOCH`, uid/gid zero, empty owner names, normalized
modes and no PAX/sparse/link/special entries. It is compressed by zstd 1.5.7
from the TD-010 source digest using exactly one thread, level 19, frame checksum,
content size and no dictionary. Both compressed and uncompressed canonical
manifest digests are receipt fields; any different encoder or flag set is a new
contract version. Local diagnostic runs may use:

```text
$HOME/.local/share/tetra-language/release-evidence/
v1_0/<candidate-key>/<bundle-sha>.tar.zst
```

That path is `archive_class:diagnostic-local` and is never promotable. Promotion
uses `TETRA-ARCHIVE-S3-V1`: two AWS S3 buckets in distinct regions and security
accounts, with Versioning and Object Lock compliance mode enabled. The exact
bucket ARNs/regions are protected external profile inputs, not implementation
choices. Object keys are
`v1/<candidate-key>/<bundle-sha256>/<bundle-sha256>.tar.zst`; conditional create
requires absence of the key and version, and the returned version ID is bound.
The evidence workload identity can only put/get/head that prefix and set the
required retention; it has no list, overwrite, delete, lifecycle, replication,
governance-bypass or publication permission. It is
`aws-evidence-archive-v1`. Post-GO signed-receipt objects use the distinct
`aws-publication-archive-v1` roles, buckets/prefixes and execution profile. A
role, token, bucket prefix or audience from one class cannot substitute for the
other.

Before collection, the archive job proves distinct accounts/regions, Versioning,
Object Lock compliance mode, two direct uploads, independent readback and a
retain-until date no earlier than seven years after sealing. Cross-Region
Replication is supplemental and never substitutes for the second direct upload.
The publisher gets exact version IDs read-only from the primary. Hosted artifacts
remain transport. Missing, same-account/region, mutable, local-only or under-quota
storage is `EVIDENCE_ARCHIVE_UNAVAILABLE` before producer execution.

The S3 archival producer first proves compressed size is at most
4,294,967,296 bytes, then performs exactly one versioned `PutObject` per account
with explicit content length, `If-None-Match: *`, SHA-256 checksum and
compliance retention. Multipart upload, copy-as-upload, overwrite and blind PUT
retry are forbidden. An uncertain response is resolved by `HeadObject` plus a
full `GetObject`, never by another create. It verifies metadata and full bytes
independently in both accounts. The diagnostic-local
writer alone uses new-name write, fsync, atomic rename and readback. Neither
writer deletes, replaces or cleans an existing root. Failed/rehearsal bundles retain
their audit envelope and nonclaims for at least seven years. All other sealed
unpublished bundles have the same minimum. Published RC/final bundles and their
complete ancestor closure are retained indefinitely. Repository and CI workflows
never issue cleanup or delete operations; expiration, if legally required later,
requires a successor decision and external human/legal action.

`ArchiveReceiptV1` binds both bucket ARNs, regions, accounts, keys, version IDs,
ETags, checksums, compliance retain-until values, compressed-object digest,
uncompressed canonical-manifest digest, byte counts and independent readback
verdicts. The two receipts are set-equal except for storage identity/version
fields. Archive extraction uses the same path/link/sparse/special-file
prohibitions and bundle caps as collection.

Primary-source basis: AWS documents that Object Lock requires Versioning and that
compliance mode prevents overwrite/deletion during retention:
`https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html`.
Cross-region copies are documented at
`https://docs.aws.amazon.com/AmazonS3/latest/userguide/replication.html`.

`reports/release/` is ignored in the current repository and cannot be a tracked
canonical archive. A later source-controlled compact index is historical
provenance for its own commit, not evidence certifying that commit.

## 10. Resource and failure behavior

Every parser checks declared counts and byte lengths before allocating and never
uses generic JSON defaults. Frozen upper bounds are: envelope JSON one MiB; JSON
depth 32; 1,024 keys; 16,384 total JSON values; 64 KiB per string; 1,024 claim IDs
and 1,024 nonclaims; 256 dependency roots; 4,096 input plus output objects; 4,096
argv elements of at most 4,096 bytes each; 512 environment entries; path length
1,024 bytes; identifier length 128 bytes; 8,192 files per bundle; four GiB per
raw object; 64 GiB total uncompressed bundle bytes; 4,294,967,296 compressed
archive bytes; eight MiB archive manifest; and 64 MiB each for stdout and stderr
per process. A task may declare a lower bound but never a higher v1 value. A
bundle whose deterministic compressed form exceeds the single-PUT cap is
non-promotable even when every raw-object bound passes.

Each gate also declares wall timeout, CPU, memory, at most 256 processes and at
most 4,096 open file descriptors. Timeout
terminates the isolated process tree, freezes bounded partial logs and emits one
failure envelope. It does not mark a product regression as an environment pass.

Canonical failure families include:

- `EVIDENCE_SOURCE_DIRTY`;
- `EVIDENCE_SOURCE_MISMATCH`;
- `EVIDENCE_SCHEMA_REJECTED`;
- `EVIDENCE_PRODUCER_DRIFT`;
- `EVIDENCE_VALIDATOR_DRIFT`;
- `EVIDENCE_UNDECLARED_OUTPUT`;
- `EVIDENCE_DEPENDENCY_CYCLE`;
- `EVIDENCE_STALE_REUSE`;
- `EVIDENCE_ARCHIVE_MISMATCH`;
- `EVIDENCE_ARCHIVE_UNAVAILABLE`;
- `EVIDENCE_ARCHIVE_SINGLE_PUT_LIMIT`;
- `EVIDENCE_ARCHIVE_MULTIPART_FORBIDDEN`;
- `EVIDENCE_CREDENTIAL_PROFILE_MISMATCH`;
- `EVIDENCE_PUBLICATION_VERIFIER_MISMATCH`;
- `EVIDENCE_OUTPUT_LIMIT`;
- `EVIDENCE_PROCESS_LIMIT`;
- `EVIDENCE_CONTROL_SEAL_SINK_MISMATCH`;
- `EVIDENCE_CONTROL_SEAL_STOP_MISSING`;
- `EVIDENCE_CONTROL_SEAL_CAPTURE_MISMATCH`;
- `EVIDENCE_CONTROL_SEAL_CAPABILITY_UNAVAILABLE`;
- `EVIDENCE_TIMEOUT`.

Failure closes only evidence descendants. Independent task-DAG lanes continue.
Rollback is a new attempt from unchanged predecessors; no historical bytes are
removed or edited.

## 11. Required negative tests

Tests cover:

- 7/12/39-hex SHA, uppercase SHA and correct SHA with dirty tree;
- untracked/deleted/submodule status and tree/status race;
- copied, restamped or producer-authored pass report;
- missing or duplicate claim, input, output and dependency IDs;
- unrecognized field, duplicate JSON key, noncanonical encoding and symlink/path
  escape;
- producer, validator, schema, ABI, runtime, provider, threshold, corpus,
  environment and tool drift;
- circular report references and Actor self-hash;
- missing raw sample, wrong percentile/recomputed metric and mixed profile;
- timestamp outside execution, reused run ID and clock reversal;
- archive mutation, overwrite, unavailable durable locator, multipart upload,
  blind PUT retry, object over 4,294,967,296 bytes and HEAD-only readback;
- signature-bearing fixture/test-vector ancestry presented as public proof;
- signing `release-root.json` instead of `PublicationAuthorizationV1`, missing
  OCI subject or substituted execution profile;
- a GO record with wrong reviewer/environment/workflow or stale time window;
- cancellation/timeout/conflict classified as `GO` or `NO_GO` instead of
  `UNDECIDED`;
- `NO_GO` or `UNDECIDED` followed by publication OIDC, signing, visibility or
  destination mutation;
- caller/callee permission elevation or cross-domain credential reuse;
- public receipt with embedded WORM receipts or sidecar self-reference;
- Docker/buildx canonical output and OCI `latest`, `v1` or `v1.0` alias;
- wrong ORAS, CA, TUF root, trusted-root or signing-configuration digest;
- RC tap mutation, tap-before-final-release, moved-parent tap update,
  GHCR-as-first-public claim or destination-order swap;
- V1-145 verdict from any other producer, V1-146 verdict upgrade or protected
  field in `ReleasePublicProjectionV1`;
- dirty-worktree, report-reuse or post-seal publish promotion.
- REQUIRED/DISABLED sink substitution, missing pre-READY authentication,
  `dup2` fd reuse, ingress leaked across exec and uncharged lifecycle FD;
- writable sink mapping, `O_APPEND`, wrong type/uid/gid/mode/link count/size,
  partial receipt write/read, missing or extra memfd seal and child death after
  write but before seal or stop;
- controller death, external/wrong/second stop, extra thread, pid reuse,
  start/executable/attempt drift, clean exit without stop and continuation
  before capture;
- ELF/address overflow, map substitution or drift, overlapping/writable extent,
  short/faulted process read, extent/logical/tail hash mismatch, capture timeout
  and raw ASLR/page bytes in a public projection.

## 12. Compatibility and migration

Promotable v2 evidence begins at a causally produced, independently validated
`tetra.release.evidence-envelope.v1`; publication compatibility then starts at
canonical `FINAL_UNSIGNED` and ends only at a V1-145 passing
`RemoteVerificationReceiptV1` plus its valid `ReleasePublicProjectionV1`. A
`GO`, successful job, mutation-complete or partial chain is retained evidence,
never a compatibility adapter or success.

Current `gate.sh`, `run-gate` v1, current release-state schema, copied generated
reports and prose signoffs remain readable diagnostics with
`promotable:false`. They cannot be wrapped into a v2 pass.

Migration order is: add schemas and failing fixtures; make full SHA and clean
state mandatory; implement v2 gate contracts; implement independent validation
and sealing; wire subsystem producers; implement durable archive; restore eight
automatic CI checks; split proof from publish; then recollect everything.

No compatibility adapter may synthesize a missing raw input or upgrade a
historical status to a current claim.

## 13. Review evidence and change control

Independent reviewers:

- `/root/p11_ci_evidence`;
- `/root/p10_performance_ram`;
- `/root/p12_supply_chain`;
- subsystem reviewers P03 through P09.

The immutable Merkle-DAG design was selected over a mutable aggregate, copied
reports and a remote-only attestation database. Supply-chain review corrected
the stage order: public signing is after A7 for the private repository. The
correction is incorporated here and in `security_supply_chain_v1.md`.
TD-013-P then froze disjoint GO/NO_GO/UNDECIDED schemas, four byte subjects,
four typed authorization subjects, permission/credential/execution profiles,
acyclic archive sidecar, time windows, Go-only archive/OCI producers, exact pins
and RC/final order.

Final source digests and structured reviewer findings are stored in
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/final-report.md`. Any contract,
schema, producer, validator, permission/credential/execution profile, stage,
invalidation, retention, A7 classifier, terminal-verifier ownership,
public-projection field or publish-order change requires a versioned decision,
negative-test change and full transitive evidence recollection. Historical
review text is not amendment authority.

The TD-013-P child-contract bytes are themselves a compatibility input. A
change to those bytes leaves existing receipt chains historical until a
successor decision and complete dependent recollection reconcile the change.

Residual risk: v2 gate tooling, durable archive and future evidence campaigns
are not yet implemented or executed. Their exact producers, schemas, inputs,
consumers and failure behavior are frozen by this document and the roadmap, so
future-run absence does not reopen the architecture.
