# Tetra seccomp policy compiler v2

Status: `DECIDED`.

Decision ID: `ADR-SECCOMP-COMPILER-V2`.

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This document freezes the complete Linux x86-64 seccomp compiler, policy ABI,
object ABI, runtime materializer and independent evidence contract used by
Tetra v1. It is a self-contained successor, not a delta. It preserves every
accepted v1 compiler guarantee and adds three least-authority control-seal
process variants. It specifies planned implementation and does not claim that
the compiler, objects, kernel probes or release evidence already exist.

## 1. Frozen outcome

One deterministic compiler produces exactly 32 relocatable classic-BPF
objects:

- C variants 1 through 7, each with B0, C1, W2 and R2; and
- Host variant 0 with H0, H1, H2 and H3.

Variants 1 through 4 and Host preserve the accepted v1 semantics. Variant 5 is
the terminal candidate, variant 6 is the capture worker and variant 7 is the
control controller. Their selected leaves are exactly:

```text
C5_R2_CONTROL_CANDIDATE_V1
C6_W2_CONTROL_WORKER_V1
C7_R2_CONTROL_CONTROLLER_V1
```

The unused C5 W2, C6 R2 and C7 W2 leaves are one-terminal KILL-only programs.
They contain no ALLOW authority and cannot be substituted for a selected leaf.
There is no combined control profile and no generic sendmsg/recvmsg range.

`V1-041P` implements this v2 design directly and publishes the compiler and
32-object symbolic receipt. `V1-041S` authenticates and consumes that receipt;
it is not a second compiler. `V1-042S` supplies the final control-seal ELF and
role manifests, resolves the complete C5/C6/C7 lineages, and installs and
consumes only the three selected leaves above.

## 2. Problem and observed state

The accepted predecessor fixed same-number fallthrough, exact post-syscall RIP,
unsigned 64-bit lowering, deterministic cBPF layout, immediate-only relocation
and independent semantic replay. Its policy inventory nevertheless contains
only Host plus C variants 1 through 4, for 20 objects.

The terminal control-seal contract requires three disjoint process filters.
Its protocol has eight candidate, nine worker and ten controller message
operations, plus role-specific non-message syscalls. Reusing Broker sources
`R_SENDMSG` or `R_RECVMSG`, or stacking one union leaf, would grant unused
network and ancillary-message authority. A logical message row alone also
cannot prove the pointed `msghdr`, iovec or cmsg bytes.

The source baseline for this decision is branch `main`, commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. The repository has a protected
user-owned dirty overlay. None of those user-owned paths is an input to this
decision and none is modified by this document.

The historical file `docs/architecture/seccomp_policy_compiler_v1.md` remains
unchanged provenance. Its 20-object projection is rejected for current
implementation and has no adapter or promotable evidence status.

## 3. Hard constraints

1. Architecture mismatch, x32, an absent rule, a predicate failure after group
   exhaustion and every undeclared syscall return
   `SECCOMP_RET_KILL_PROCESS`.
2. The Host clone-plan ABI has 63 rows, but only active rows 1..8 are policy
   members. Only those eight exact H3 tuples may return
   `SECCOMP_RET_ERRNO|EPERM`; rows 9..63 and mutations kill. EPERM is never a
   default.
3. A predicate mismatch advances to the next row for the same syscall number.
4. Every allowed row binds architecture, syscall number, exact saved x86-64
   return RIP immediately after one verified two-byte `0f 05` SYSCALL and all
   six unsigned 64-bit argument registers.
5. B0 to C1 to W2 or R2 and H0 to H1 to H2 to H3 are monotonic reductions.
6. Runtime materialization changes comparison immediates only. Code, jumps,
   terminals, membership, cardinality and length are immutable.
7. One package owns normalization, semantic IR, cBPF lowering and object
   serialization for Native, Broker, Host and control-seal roles.
8. A separately authored Python standard-library-only decoder/interpreter is
   the final byte authority. It shares no parser or generated table with Go.
9. Inputs, object bytes, instruction paths, runtime scratch and evidence
   corpora are bounded.
10. Variant 5, 6 and 7 callsite IDs, source IDs and tuple rows are pairwise
    disjoint even when their syscall numbers or argument values are equal.
11. No `R_SENDMSG`, `R_RECVMSG`, IP range, number-only rule, dynamic widening,
    optional row, fallback or unfiltered mode is valid for C5, C6 or C7.
12. No libseccomp bytes, eBPF, LSM, listener, USER_NOTIF, TRACE or LOG result is
    a production authority.

## 4. Affected contracts and ownership

`V1-041P` creates these `New` outputs:

```text
docs/contracts/release/seccomp-policy-template.v3.schema.json
docs/contracts/release/seccomp-resolved-policy.v3.schema.json
docs/contracts/release/control-seal-seccomp-callsite-manifest.v1.schema.json
docs/contracts/release/control-seal-seccomp-final.v1.schema.json
tools/internal/seccompc/
tools/cmd/compile-seccomp-policy/
scripts/release/v1_0/verify-seccomp-program-v2.py
tools/scriptstest/release_v10/seccomp_policy_compiler_v2_test.go
reports/v1_0/security/seccomp-compiler-contract.v2.json
```

The callsite-manifest schema has the closed root members `schema`, `abi`,
`target`, `compiler_projection_sha256` and `roles`. `roles` is an array in the
fixed order candidate, worker, controller. A role has exactly `role`,
`variant`, `selected_program`, `elf_owner`, `callsites`, `sources`,
`message_tuple_count`, `non_message_plan` and `forbidden_alias_operations`.
Callsites contain symbolic wrapper identity and exact syscall offset; they do
not contain a guessed load address. The corresponding resolved policy binds
the final ELF digest, load bias and absolute post-RIP.

The final-receipt schema has the closed root members:

```text
schema
abi
compiler_projection_sha256
compiler_receipt_sha256
policy_template_sha256
callsite_manifest_sha256
final_elf_set_sha256
candidate_resolved_policy_sha256
worker_resolved_policy_sha256
controller_resolved_policy_sha256
selected_programs
installed_program_sha256
independent_oracle_sha256
kernel_receipt_sha256
negative_campaign_sha256
status
```

`selected_programs` is the exact three-entry ordered array C5_R2, C6_W2,
C7_R2. `installed_program_sha256` has the same role order. `status` is PASS
only after independent byte replay, real pinned-kernel installation and the
closed negative campaign all pass against the same final ELF set. Extra keys,
missing roles, path aliases, a copied digest or a symbolic-only result reject.

`V1-042S` creates these exact `New` versioned inputs:

```text
docs/contracts/release/control-seal-seccomp-callsite-manifest.v1.json
docs/contracts/release/control-seal-seccomp-policy-template.v3.json
```

It creates these exact generated evidence outputs:

```text
reports/v1_0/security/seccomp-objects-v2/
reports/v1_0/kernel/control-seal-seccomp-candidate-resolved-policy.v3.json
reports/v1_0/kernel/control-seal-seccomp-worker-resolved-policy.v3.json
reports/v1_0/kernel/control-seal-seccomp-controller-resolved-policy.v3.json
reports/v1_0/kernel/control-seal-seccomp-final.v1.json
```

The object directory contains exactly 32 regular files and no symlink or
extra entry. C files are `C<variant>_<stage>.tscbpf2` for variants 1 through 7
and stages B0, C1, W2, R2. Host files are `H0.tscbpf2` through `H3.tscbpf2`.
Filename order is bytewise ASCII and matches the program order in section 7.4.

The final control-seal policy inputs include the exact C5/C6/C7 wrapper
symbols, final ELF identities, terminal-page bases, fixed descriptor rows,
PlanV5 bases and result-buffer bases. `V1-042S` cannot change compiler
semantics, object topology, schema membership or the 32-object inventory.

The only production command shapes are:

```text
go run ./tools/cmd/compile-seccomp-policy compile \
  --template docs/contracts/release/control-seal-seccomp-policy-template.v3.json \
  --object-dir reports/v1_0/security/seccomp-objects-v2 \
  --receipt reports/v1_0/security/seccomp-compiler-contract.v2.json
go run ./tools/cmd/compile-seccomp-policy resolve \
  --template docs/contracts/release/control-seal-seccomp-policy-template.v3.json \
  --callsite-manifest \
    docs/contracts/release/control-seal-seccomp-callsite-manifest.v1.json \
  --object-dir reports/v1_0/security/seccomp-objects-v2 \
  --output-dir reports/v1_0/kernel
python3 scripts/release/v1_0/verify-seccomp-program-v2.py \
  --compiler-receipt reports/v1_0/security/seccomp-compiler-contract.v2.json \
  --candidate \
    reports/v1_0/kernel/control-seal-seccomp-candidate-resolved-policy.v3.json \
  --worker \
    reports/v1_0/kernel/control-seal-seccomp-worker-resolved-policy.v3.json \
  --controller \
    reports/v1_0/kernel/control-seal-seccomp-controller-resolved-policy.v3.json \
  --output reports/v1_0/kernel/control-seal-seccomp-final.v1.json
```

The `compile` subcommand creates a temporary sibling directory, fsyncs every
file and the directory, then atomically renames it into place. Pre-existing,
partial, symlinked or nonempty output rejects. `resolve` writes three
independent files; no multi-role resolved policy is legal. The verifier opens
all inputs with `O_NOFOLLOW`, hashes bytes before parsing, uses one immutable
snapshot, and atomically writes the final receipt only after every gate passes.

`V1-041S`, Native Kernel, Actor Broker and Surface Host are consumers. They
may resolve and install objects but may not encode a second cBPF program.
`V1-041S` consumes the compiler receipt. `V1-042S` consumes the three resolved
policies and final receipt. The C3 launch receipt consumes only the SHA-256 of
that exact final receipt after reopening and rehashing its bytes.

## 5. Alternatives and weighted adjudication

Scores are zero through ten. Weights follow the delegated project order.

| Criterion | Weight | union leaf | per-role hand BPF | verified v2 compiler |
| --- | ---: | ---: | ---: | ---: |
| memory safety and correctness | 24 | 5 | 7 | 10 |
| security and fail-closed behavior | 18 | 4 | 8 | 10 |
| complete v1 semantics | 15 | 6 | 7 | 10 |
| single ownership | 9 | 7 | 3 | 10 |
| bounded resources | 8 | 6 | 9 | 10 |
| ABI and migration safety | 7 | 5 | 5 | 9 |
| machine-checkable verification | 7 | 5 | 5 | 10 |
| performance | 5 | 9 | 10 | 9 |
| maintainability | 4 | 7 | 3 | 9 |
| implementation cost | 3 | 9 | 7 | 5 |
| weighted total | 100 | 558 | 682 | **962** |

Selected: the verified symbolic compiler with distinct variants 5, 6 and 7.
It is selected for least authority and byte-replayable correctness, not for
minimum implementation effort.

## 6. Authority pipeline

Authority flows only in this order:

1. canonical `SeccompPolicyTemplateV3` JCS bytes;
2. normalized `SeccompSemanticIRV2`;
3. relocatable `SeccompProgramObjectV2` bytes;
4. final-ELF `ResolvedSeccompPolicyV3` JCS bytes;
5. exact final `sock_filter` bytes;
6. independent decoded-semantic receipt;
7. pinned-kernel install/tree receipt.

A prose PASS, object count without byte replay, copied digest, historical
report or generated template is not an authority layer.

## 7. Canonical policy template v3

The root members are exactly, in RFC 8785 order:

```text
schema
abi
target
linux_uapi_sha256
encoder
default_action
variants
callsites
sources
rules
programs
```

Frozen values are:

```text
schema=tetra.seccomp.policy-template.v3
abi=3
target=linux-x64
encoder=tetra.seccomp.symbolic-cbpf.v2
default_action=KILL_PROCESS
variants=[0,1,2,3,4,5,6,7]
```

JCS bytes are UTF-8 without BOM or trailing LF. Duplicate or extra keys,
floats, nulls and non-ASCII identifiers reject. Identifiers match
`[A-Z][A-Z0-9_]{0,63}`. SHA-256 text is 64 lowercase hexadecimal digits.
Unsigned 32- and 64-bit values use exact 8- and 16-digit lowercase hexadecimal
strings without `0x`.

### 7.1 Callsites

Each callsite has exactly:

```text
id
role
symbol
section
syscall_nr
syscall_offset
expected_opcode
post_ip_delta
```

`expected_opcode=0f05` and `post_ip_delta=2`. The final ELF contains one hidden
`STT_FUNC` for the exact symbol, one syscall at the declared offset, no
relocation over the instruction or post label, and exactly:

```text
post_ip = load_bias + st_value + syscall_offset + 2
```

A range, PLT entry, symbol prefix, veneer or syscall-instruction address
rejects. A callsite belongs to one role. Cross-role callsite reuse rejects.

### 7.2 Sources and scalar expressions

Each source has exactly `id`, `producer`, `fields`, `role` and
`cardinality_by_variant`. The cardinality array has eight entries for variants
zero through seven. Runtime cardinality must equal the selected entry.

Fields have exactly `id` and `width`, with width 32 or 64. A scalar expression
is exactly:

```text
LITERAL(value)
SOURCE(source_id,row_ordinal,field_ordinal)
```

Each SOURCE becomes one fixed immediate relocation. Source, row and field
ordinals are compile-time checked. There is no maximum-cardinality or absent
row interpretation.

### 7.3 Rules and correlated tuples

A rule has exactly:

```text
id
role
syscall_nr
callsite_id
tuples
relations
```

A tuple has one ID, exact variant membership and exactly six argument domains.
Rows are OR; the six domains in one row are AND. Domain kinds are closed:

```text
EXACT(value)
UNSIGNED_RANGE(lo,hi)
UNSIGNED_SET(values)
```

Sets have one through 64 strictly increasing members. Wildcards and implicit
Cartesian products are forbidden. The sole relation is
`PTR_PLUS_LEN_WITHIN(ptr_arg,len_arg,base,length)`. It is a wrapper-CFG and RTM
proof obligation, not a cBPF pointer-dereference claim.

### 7.4 Programs and terminal actions

`programs` has exactly 32 rows in this order:

```text
C1_B0 C1_C1 C1_W2 C1_R2
C2_B0 C2_C1 C2_W2 C2_R2
C3_B0 C3_C1 C3_W2 C3_R2
C4_B0 C4_C1 C4_W2 C4_R2
C5_B0 C5_C1 C5_W2 C5_R2
C6_B0 C6_C1 C6_W2 C6_R2
C7_B0 C7_C1 C7_W2 C7_R2
H0 H1 H2 H3
```

Normal members have action ALLOW. `DENY_EPERM` is legal only for H3's exact
eight active clone members. The 55 `RESERVED_DISABLED` rows are absent from
H0/H1/H2/H3 membership. A program row also has `profile`, one of:

```text
NORMAL_TWO_TERMINAL
HOST_H3_THREE_TERMINAL
UNUSED_KILL_ONLY
```

Only C5_W2, C6_R2 and C7_W2 use `UNUSED_KILL_ONLY`; each has an empty member
array, zero test nodes and one KILL terminal. Every other non-H3 program has
ALLOW and KILL terminals. H3 adds ERRNO-EPERM.

For each C variant, C1 is a strict subset of B0, and each selected W2/R2 is a
subset of C1. C children remove rows only; they cannot mutate an existing
predicate. Host authority ranks KILL=0, EPERM=1, ALLOW=2 and is monotonically
nonincreasing H0 through H3.

## 8. Frozen C5, C6 and C7 topology

Each role has one 4,096-byte RW/NX private terminal page allocated before its
selected leaf is installed:

```text
record bytes      0..2047
ancillary bytes   2048..2303
iovec bytes       2304..2319
msghdr bytes      2320..2375
ucred mirror      2376..2387
required zero     2388..4095
```

The resolved source `ROLE_TERMINAL_PAGE_BASE` supplies the page base. Each
message tuple uses exact arg1 `base+2320`; args 3, 4 and 5 are zero. `sendmsg`
is syscall 46 with flags zero. `recvmsg` is syscall 47. Rights-bearing receive
rows and the C3-mandated CaptureReady receive use exact
`MSG_CMSG_CLOEXEC=0x40000000`; every other receive uses zero. No row permits
`MSG_PEEK`, `MSG_TRUNC` or another flag.

The kernel cannot inspect the pointed headers. The same-generation wrapper CFG
and RTM evidence must prove exact msghdr/iovec/cmsg capacity, one contiguous
SCM_RIGHTS array where declared, zero padding, message length and absence of a
sender-constructed SCM_CREDENTIALS. Receiver evidence requires exactly one
kernel-validated ucred when the C3 contract declares credentials. SO_PEERCRED
does not prove message origin.

### 8.1 Candidate source `C5_TERMINAL_MSG_TUPLES`

The source has exactly eight rows and variant cardinalities
`[0,0,0,0,0,8,0,0]`:

| ID | operation | fd | flags | protocol message |
| --- | --- | ---: | ---: | --- |
| C5M00 | sendmsg | 3 | 0 | CaptureReadyV1 |
| C5M01 | recvmsg | 3 | 0 | CaptureReadyAcceptedV1 |
| C5M02 | recvmsg | 3 | 0x40000000 | BootstrapPrepareCandidateV1 |
| C5M03 | sendmsg | 3 | 0 | BootstrapPrepareAckV1 |
| C5M04 | recvmsg | 3 | 0 | BootstrapCommitV1 |
| C5M05 | sendmsg | 196 | 0 | CaptureFdTransferV1, seven rights |
| C5M06 | sendmsg | 196 | 0 | CandidateProcSourceCloseV1 |
| C5M07 | recvmsg | 196 | 0 | CaptureFdAdoptionAckV2 |

Every row has a unique `tetra_c5_<id>_v1` wrapper and exact post-RIP. C5_R2
contains these rows plus the following exact non-message sources:

```text
C5_ADOPTION_TUPLES count=9
  fcntl(199,F_GETFD,0)=EBADF; dup3(198,199,O_CLOEXEC); close(198);
  fcntl(198,F_GETFD,0)=EBADF; close(3); fcntl(3,F_GETFD,0)=EBADF;
  dup3(197,200,O_CLOEXEC); close(197); fcntl(197,F_GETFD,0)=EBADF
C5_RECEIPT_TUPLES count=7
  pwrite64(199,receipt,160,0); fcntl(199,F_ADD_SEALS,15);
  fcntl(199,F_GET_SEALS,0); pread64(199,readback,160,0);
  fstat(199,stat); fcntl(199,F_GETFD,0); fcntl(199,F_GETFL,0)
C5_PROC_OPEN_TUPLES count=33
  six fcntl(F_GETFD)=EBADF prechecks for 201..206;
  six openat2 rows from dirfd 200 for mem,maps,maps,stat,status,status,
  returning exact lowest free fds 201..206; then fstat,F_GETFD,F_GETFL for
  each fd 200..206
C5_CLOSE_PROOF_TUPLES count=16
  close plus fcntl(F_GETFD)=EBADF for each fd 200..206 and fd 196
C5_SELF_STOP_TUPLES count=3
  getpid(); gettid(); tgkill(exact_pid,exact_tid,SIGSTOP)
C5_POST_CONT_TUPLES count=5
  prctl(PR_GET_DUMPABLE); arch_prctl(ARCH_SHSTK_STATUS,status_ptr);
  close(199); fcntl(199,F_GETFD,0)=EBADF; exit_group(0)
```

Each semicolon-delimited operation above is one unique callsite and one
correlated tuple. The six `openat2` rows use exact path and `open_how` pointers,
size 24, exact flags from C3 and zero unused registers. Static RTM evidence
proves their pointed bytes and the deterministic lowest-free-fd precondition.

After the seventh proc descriptor exists, the policy permits no dup, dup2,
dup3, `fcntl(F_DUPFD*)`, pidfd_getfd, io_uring fd registration, reopen, second
SCM_RIGHTS send or other alias-creation callsite. C5M05 is the sole proc-rights
transfer. The earlier two adoption dup3 rows are distinct callsites and cannot
be reached after the proc-open phase under the wrapper CFG proof.

### 8.2 Worker source `C6_TERMINAL_MSG_TUPLES`

The source has exactly nine rows and cardinalities
`[0,0,0,0,0,0,9,0]`:

| ID | operation | fd | flags | protocol message |
| --- | --- | ---: | ---: | --- |
| C6M00 | recvmsg | 3 | 0x40000000 | BootstrapPrepareWorkerV1 |
| C6M01 | sendmsg | 3 | 0 | BootstrapPrepareAckV1 |
| C6M02 | recvmsg | 3 | 0 | BootstrapCommitV1 |
| C6M03 | recvmsg | 199 | 0x40000000 | CaptureFdTransferV1 |
| C6M04 | recvmsg | 199 | 0 | CandidateProcSourceCloseV1 |
| C6M05 | sendmsg | 199 | 0 | CaptureFdAdoptionAckV2 |
| C6M06 | recvmsg | 199 | 0 | DirectChannelPeerClose EOF |
| C6M07 | sendmsg | 3 | 0 | WorkerProcReadyV1 |
| C6M08 | recvmsg | 3 | 0 | CaptureWorkerStartV3 |

Every row has a unique `tetra_c6_<id>_v1` wrapper. C6_W2 also contains only
these non-message source families:

```text
C6_BOOTSTRAP_FD_AUDIT_TUPLES count=24
  precheck F_GETFD=EBADF for 192,193,194,197,198,199; then
  fstat,F_GETFD,F_GETFL for those six adopted descriptors
C6_PROC_ADOPTION_AUDIT_TUPLES count=28
  precheck F_GETFD=EBADF for 200..206; then fstat,F_GETFD,F_GETFL for 200..206
C6_RECEIPT_READ_TUPLES count=2
  pwrite64(192,probe,1,0)=EBADF; pread64(192,receipt,160,0)=160
C6_PROC_METADATA_READ_TUPLES count=5
  one bounded read each from maps-A 202, maps-B 203, stat 204,
  status-A 205 and status-B 206 into disjoint preallocated buffers
C6_PROC_MEM_PREAD_TUPLES count=22
  two ordered passes of eleven unique pread64 wrappers described below
C6_RESULT_WRITE_SEAL_TUPLES count=10
  one bounded pwrite64 to fd197 and one to fd198; F_ADD_SEALS(15),
  F_GET_SEALS, fstat and full pread64 readback for each result
C6_CLOSE_EXIT_TUPLES count=29
  close plus F_GETFD=EBADF for fd3 and fd199 before the first proc read;
  close plus F_GETFD=EBADF for 192,193,194,197,198,200..206 after capture;
  exit_group(0)
```

The fd197 write is exactly 3,178,496 bytes. The fd198 write length is the
already bounded canonical snapshot-receipt length in `[1,65536]`; every other
argument is exact. Both buffers are preallocated before C6_W2 and are proved by
RTM plus wrapper CFG. There is no allocation or mapping syscall after C6_W2.

The 22 proc-mem rows are exact and nonretrying. Each pass reads fd201 into a
disjoint pass buffer in this order:

```text
control page:  offset control_base, length 4096
evidence page: offset evidence_base, length 4096
PlanV5 chunk0..7: offset plan_base + i*65536, length 65536
PlanV5 chunk8: offset plan_base + 524288, length 4096
```

That is eleven reads and 536,576 bytes per pass, 22 calls and 1,073,152 bytes
total. Every call has a unique post-RIP, exact fd, offset, length, destination
slot and zero args 4 and 5. Short, zero, fault, extra call or retry terminates
the cohort. C6 has no path open, network, signal, process creation, ptrace,
process-memory syscall or descriptor-alias creation authority.

### 8.3 Controller source `C7_TERMINAL_MSG_TUPLES`

The source has exactly ten rows and cardinalities
`[0,0,0,0,0,0,0,10]`:

| ID | operation | peer fd | flags | protocol row |
| --- | --- | ---: | ---: | --- |
| C7M00 | recvmsg | candidate fd3 | 0x40000000 | RECV_CAPTURE_READY |
| C7M01 | sendmsg | candidate fd3 | 0 | SEND_READY_ACCEPTED |
| C7M02 | sendmsg | candidate fd3 | 0 | SEND_PREPARE_3_RIGHTS |
| C7M03 | recvmsg | candidate fd3 | 0 | RECV_PREPARE_ACK |
| C7M04 | sendmsg | worker fd3 | 0 | SEND_PREPARE_6_RIGHTS |
| C7M05 | recvmsg | worker fd3 | 0 | RECV_PREPARE_ACK |
| C7M06 | sendmsg | candidate fd3 | 0 | SEND_COMMIT |
| C7M07 | sendmsg | worker fd3 | 0 | SEND_COMMIT |
| C7M08 | recvmsg | worker fd3 | 0 | RECV_WORKER_PROC_READY |
| C7M09 | sendmsg | worker fd3 | 0 | SEND_CAPTURE_WORKER_START |

The peer descriptors are exact resolved controller fds, never fd ranges. Each
row has a unique `tetra_c7_<id>_v1` wrapper. C7_R2 contains only the following
additional source families:

```text
C7_CHILD_LAUNCH_TUPLES
  exact two bootstrap socketpair calls; SO_PASSCRED set and reread on all four
  endpoints; two clone3 calls with fixed args and pidfd slots; two child-side
  dup3-to-fd3 calls; two execveat calls over authenticated image fds; exact
  parent close rows for child endpoints
C7_TRACE_DEADLINE_TUPLES
  fixed pidfd/start identity reads; timerfd_create(CLOCK_MONOTONIC,CLOEXEC);
  exact timerfd_settime and one deadline read
C7_POST_READY_OBJECT_TUPLES
  exactly three memfd_create calls, one direct SOCK_SEQPACKET|CLOEXEC pair,
  SO_PASSCRED set and reread on both endpoints, one bound candidate-procdir
  openat2 and three distinct-OFD read-monitor openat2 calls; exact fstat,
  F_GETFD and F_GETFL rows for all nine envelope objects
C7_STOP_CONT_REAP_TUPLES
  waitid(P_PIDFD,candidate,WSTOPPED|WNOWAIT), zero-deadline recheck,
  consuming WSTOPPED wait, pidfd_send_signal(SIGCONT), WCONTINUED observation,
  child exit/reap, and failure-only exact SIGKILL plus reap rows
C7_RESULT_VERIFY_CLOSE_TUPLES
  bounded readback of sealed result monitors, exact close and EBADF proof for
  every controller-owned descriptor, then exit_group(0)
```

Every family expands to a statically enumerated row per named operation and
descriptor. Pointer arguments bind preallocated controller pages. The C7 child
entry allowances are exact post-RIPs in the authenticated C5 and C6 raw-entry
images and end when their own B0/C1/selected leaf is installed. They are not
generic IP or syscall ranges and are unreachable from the controller image.

C7 permits no process_vm_readv/writev, ptrace, pidfd_getfd, io_uring, network
socket, SCM_RIGHTS row beyond C7M02/C7M04, path open beyond the four exact
post-Ready openat2 rows, or dynamic filter change after the selected leaf.

## 9. Resolved policy v3

`ResolvedSeccompPolicyV3` has exactly:

```text
schema
abi
target
template_sha256
variant
role
elf_set_sha256
callsites
sources
programs
```

The schema is `tetra.seccomp.resolved-policy.v3`, ABI is three and target is
`linux-x64`. A resolved callsite records exact ELF digest, load bias, saved
return RIP and the preceding `0f 05` opcode. `seccomp_data.instruction_pointer`
is matched to that saved RIP for the pinned Linux x86-64 entry path. `int 0x80`,
SYSENTER, x32, a range, the opcode address itself, and a symbol-start proxy are
invalid. A resolved source records exact ordinal fields. A program records
kind, profile, semantic-IR digest and object digest.

One resolved policy contains four same-process objects. Variant 0 contains
H0..H3. Variants 1..7 contain B0/C1/W2/R2. Mixing Host and C objects, roles,
ELF sets or variants rejects. The build bundle alone aggregates all 32.

`V1-042S` must resolve all four objects for variants 5, 6 and 7 so the lineage
is replayable, but only C5_R2, C6_W2 and C7_R2 are legal final-role selections.
Any attempt to install an unused kill-only leaf is fatal before workload.

## 10. Canonical semantic construction

The compiler performs, in order:

1. test `AUDIT_ARCH_X86_64`;
2. reject unsigned syscall number `>=0x40000000`;
3. build the syscall-number tree with lower median `floor((n-1)/2)`;
4. build an exact saved-return-RIP tree within each number;
5. sort rules by full ASCII rule ID;
6. sort tuple rows by canonical encoded bytes;
7. evaluate arguments zero through five;
8. continue to the next same-number row after mismatch;
9. return KILL only after group exhaustion;
10. return the member action only after complete tuple success.

Normalization removes equal-child nodes and hash-conses exact node tuples.
Parents precede children. Ready-node ties use full subtree SHA-256 then the full
node tuple. Unequal tuples with equal digest are fatal.

## 11. Unsigned 64-bit lowering

Little-endian word offsets are:

```text
nr=0 arch=4 ip.low=8 ip.high=12
arg[i].low=16+8*i arg[i].high=20+8*i
```

Equality compares high then low. Unsigned comparisons use complete
lexicographic high/low tests. Ranges perform both complete endpoints. Sets use
a balanced lexicographic search. A high half from one member can never combine
with a low half from another.

Mandatory vectors are 0, 1, `0xffffffff`, `0x100000000`,
`0x7fffffffffffffff`, `0x8000000000000000`, `0xfffffffffffffffe` and
`0xffffffffffffffff`.

## 12. Canonical cBPF layout

Allowed opcodes are exactly:

```text
LD_ABS_W=0x20 JEQ_K=0x15 JGT_K=0x25 JGE_K=0x35 JA=0x05 RET_K=0x06
```

X, scratch memory, arithmetic, backward flow and every other opcode reject.
Each semantic node is four instructions: load, conditional comparison, forward
JA true and forward JA false. Targets are later node starts or terminals.

Normal objects end in ALLOW then KILL. H3 adds ERRNO-EPERM. An unused leaf is
exactly one `RET_K KILL_PROCESS` and no test node. Therefore:

```text
instruction_count = 4*T + terminal_count
terminal_count = 1 for C5_W2,C6_R2,C7_W2
terminal_count = 3 for H3
terminal_count = 2 otherwise
```

Every node and declared terminal is reachable. Fallthrough, an undeclared
terminal, mismatch to EPERM and unreachable ALLOW reject.

## 13. Two-pass compiler and object ABI

Pass one validates canonical JSON, cross-references, exact cardinalities,
role disjointness, tuple semantics, stage subsets and bounds, then emits
`SeccompSemanticIRV2`. Pass two assigns blocks, calculates jumps, emits cBPF
with comparison placeholders, emits the relocation table and reparses its own
output before success.

`SeccompProgramObjectV2` is little-endian with a 256-byte header:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `TSCBPF2\0` |
| 8 | 2 | ABI 2 |
| 10 | 1 | kind B0=0,C1=1,W2=2,R2=3,H0=4,H1=5,H2=6,H3=7 |
| 11 | 1 | variant 0..7 |
| 12 | 4 | header bytes 256 |
| 16 | 4 | total bytes |
| 20 | 4 | instruction count |
| 24 | 4 | test-node count |
| 28 | 4 | relocation count |
| 32 | 4 | instruction offset 256 |
| 36 | 4 | relocation offset |
| 40 | 4 | stage instruction cap |
| 44 | 4 | terminal count 1, 2 or 3 |
| 48 | 32 | schema SHA-256 |
| 80 | 32 | policy-template SHA-256 |
| 112 | 32 | Linux UAPI SHA-256 |
| 144 | 32 | semantic-IR SHA-256 |
| 176 | 32 | placeholder instruction SHA-256 |
| 208 | 32 | relocation-table SHA-256 |
| 240 | 16 | required zero |

Instructions use `u16 code,u8 jt,u8 jf,u32 k`. A relocation row is 32 bytes:

```text
u32 instruction_index
u16 source_ordinal
u16 row_ordinal
u16 field_ordinal
u8 part: LO=0,HI=1,FULL32=2
u8 width=4
u32 expected_placeholder
u8 required_zero[16]
```

The placeholder is `0xd3adb33f XOR instruction_index`. Relocations may target
only comparison immediates and are unique. Jumps, RET values, code, length and
topology are never relocatable.

## 14. Runtime materializer and lifecycle

The call-free raw entry selects one four-object variant, validates headers and
digests, copies instructions to fixed slots, resolves exact sources, applies
each relocation once, independently checks final bytes, hashes slot tails,
makes program pages read-only and installs B0 or H0 before its first CALL.

Startup is single-threaded. C processes install B0, then C1, then the selected
W2 or R2. Host installs H0, H1, H2 and TSYNC-H3. Each install has one exact
callsite and program pointer. A release acknowledgement contains role, TID,
variant, stage, program digest and nonwrapping generation; the coordinator
acquire-validates it before READY.

No thread retains mutation authority after page protection. A source,
acknowledgement or program generation wrap is fatal before publication.

## 15. Resource limits

```text
template JCS bytes                 <= 524288
resolved JCS bytes                 <= 2097152
callsites                          <= 256
rules                              <= 512
sources                            <= 256
tuple rows total                   <= 2048
set values per domain              <= 64
set values total                   <= 8192
variants                           = 8
program objects                    = 32
objects per resolved policy        = 4
relocations per object             <= test-node count
object bytes                       <= 65536
```

Instruction caps remain:

```text
B0=3072 C1=2048 W2=1024 R2=1536 H0=4096 H1=4096 H2=4096 H3=4096
```

The exact object-size gate is
`256 + 8*instruction_count + 32*relocation_count <= 65536`. The stacked path
gate is:

```text
max(len(B0)+len(C1)+max(len(W2),len(R2))+8,
    len(H0)+len(H1)+len(H2)+len(H3)+12) <= 32768
```

The pinned kernel predecessor penalty is included. Raw materialization uses
one 65,536-byte object slot, fixed source arrays and one 2,097,152-byte report
buffer. It has no heap, queue or cache.

## 16. Failure and rollback

A schema, role, source, normalization, DAG, bound or golden mismatch emits no
object. Runtime source, relocation, digest, page or program mismatch calls
`exit_group(70)` before a listener, sensitive capability, READY or first CALL.
Kernel install rejection, positive TSYNC TID or unexpected errno is equally
fatal and nonpromotable.

A partially materialized slot is zeroized before termination and never reused.
The launcher kills and reaps the cohort and starts only a fresh generation.
There is no reduced policy, union leaf, old v1 object, dynamic install,
libseccomp, broad-IP, number-only or unfiltered fallback.

## 17. Independent verification

The Python oracle independently validates opcodes, four-instruction nodes,
jumps, forward reachability, terminal order/count, object arithmetic, caps and
slot tails. It reparses policy and final ELF, reconstructs semantics and
requires equal semantic roots.

Differential evidence includes every boundary and adjacent value, all
mandatory 64-bit vectors, an exhaustive 65,536-row projected model and
1,048,576 deterministic seccomp_data records per program. The seed is:

```text
SHA256("tetra.seccomp.diff.v2\0" || resolved_policy_sha256)
```

Every allowed tuple is evaluated, then mutated one field, RIP half, number and
architecture at a time. The kernel suite installs all 32 programs, exercises
each selected lineage, proves all three unused leaves KILL-only, proves exact
H3 EPERM behavior and rejects length/path overflow.

The C5/C6/C7 suite additionally proves:

- exact 8/9/10 message inventories and pairwise-disjoint callsite/source IDs;
- no generic Broker message source in variants 5..7;
- exact 22 unique worker pread post-RIPs, offsets, lengths and total bytes;
- no candidate alias-creation path after proc-open;
- no worker path, network, process, signal or extra transfer path; and
- no controller target-memory read/write path.

## 18. Evidence ABI

Global program order is C1 through C7, four stages each, then H0..H3. The root
is:

```text
SHA256(
  "tetra.seccomp.program-bundle.v2\0" ||
  schema_sha256 || policy_template_sha256 ||
  compiler_executable_sha256 || oracle_executable_sha256 ||
  linux_uapi_sha256 || u32be(32) ||
  for each ordered program:
    kind_u8 || variant_u8 || profile_u8 || terminal_count_u8 ||
    instruction_count_be32 || semantic_ir_sha256 ||
    relocation_table_sha256 || final_program_sha256
)
```

`tetra.seccomp.compiler-contract.v2` records clean/dirty HEAD identity,
decision/schema/UAPI, compiler and oracle source/executable digests,
template/resolved/IR/object digests, exact inventory, C5/C6/C7 source roots,
per-program counts, structural/semantic/differential/mutation/kernel roots,
subset proof, role-disjointness proof, slot-tail proof, verdict and residual
nonclaims.

Any policy, schema, compiler, oracle, ELF, callsite, UAPI, source, object,
program, kernel, validator or corpus change invalidates the receipt and every
runtime, package, benchmark, RC and final descendant.

## 19. Mandatory negative tests

The suite mutates every opcode, byte, jt, jf, target, immediate, relocation,
reserved byte, tuple boundary, set order, source cardinality and membership.
It rejects backward/off-end/middle jumps, unreachable ALLOW, split high/low set
members, early same-number KILL, stage widening and final-ELF substitution.

It also rejects:

- 31 or 33 objects, variant omission or order drift;
- C5/C6/C7 callsite or source ID reuse;
- C5 W2, C6 R2 or C7 W2 with any ALLOW terminal;
- a generic `R_SENDMSG`, `R_RECVMSG` or combined terminal source;
- msghdr pointer, terminal-page base, fd, flag, RIP or zero-arg mutation;
- sender SCM_CREDENTIALS, missing kernel ucred or SO_PEERCRED substitution;
- a 21st or 23rd worker pread, retry, short read or wrong chunk boundary;
- dup, F_DUPFD, pidfd_getfd, io_uring registration, reopen or extra rights
  transfer after candidate proc-open;
- worker path open, network, signal, process creation or target mutation;
- controller target-memory read/write or a third child launch;
- H3 clone ALLOW, non-H3 EPERM, pre-H3 row 9, active bitmap drift, or an
  unmanifested clone returning EPERM; and
- historical v1 object/report reuse after any causal input change.

## 20. Compatibility, migration and change control

Compatibility is Linux x86-64, the pinned Linux UAPI, policy template v3,
resolved policy v3 and object ABI 2. Variants 0..4 preserve predecessor
semantics but rebuild into ABI 2; no v1 object is relabeled. The 20-object
bundle is historical, not a subset receipt for promotion.

A schema key, semantic rule, role inventory, object byte, opcode, terminal,
layout, cap, source, materializer, evidence root or UAPI change requires a
versioned successor, all 32 objects rebuilt, fresh independent replay and full
descendant invalidation.

## 21. Rejected alternatives and residual nonclaims

Rejected designs are a union control leaf, reused Broker message ranges,
hand-authored role filters, runtime DAG compilation, libseccomp byte authority,
IP ranges, ambient wildcards and software-owner-only checks.

Classic BPF cannot dereference pointers or prove lifecycle state. Exact wrapper
CFG, immutable pages, RTM, ownership and protocol receipts remain mandatory.
Kernel compromise and a malicious evidence host remain platform risks. This
architecture decision does not claim implementation, kernel execution,
publication, human approval or legal signature.

## 22. Provenance and review evidence

Primary source semantics are bound to the pinned Linux 6.18.38 UAPI and
seccomp implementation. The design was cross-checked against Linux
`seccomp(2)`, classic-BPF documentation and the current C3 terminal channel
contract. Internal reviewers `/root/p137_digest_consumer_audit` and
`/root/p139_seccomp_v2_author` are AI agent identifiers, not human signatures.

The exact source digests recorded at packet integration time are:

- `docs/contracts/release/control-seal-capture-contract.v3.schema.json`:
  `77c0fd4ad2d8eb6076f8028e31a50cc1b6667790b5ba0e426060860ed0a245ab`;
- `docs/architecture/linux_x64_control_flow_security_profile_v1.md`:
  `fb77881709ff669ec05a8e375fae431017b7b8db2d8d305eb7af3ad2a6424836`;
- `docs/architecture/seccomp_policy_compiler_v1.md`:
  `7870e2f330034c63dd4a69fb3b31cbaf0d93cca453277234cbb8cdb56a7e316a`.

## 23. Normative projection

<!-- BEGIN SECCOMP_POLICY_COMPILER_V2 -->
```text
schema=tetra.security.seccomp-policy-compiler.v2
decision=ADR-SECCOMP-COMPILER-V2
status=DECIDED
target=linux-x64
implementation_owner=V1-041P
policy_schema=tetra.seccomp.policy-template.v3
resolved_schema=tetra.seccomp.resolved-policy.v3
template_encoding=RFC8785_JCS_NO_TRAILING_LF
variants=0,1,2,3,4,5,6,7
program_order=C1_TO_C7_B0_C1_W2_R2_THEN_H0_H1_H2_H3
program_objects=32
resolved_programs=4_ONE_PROCESS_VARIANT_ONLY
candidate_terminal_program=C5_R2_CONTROL_CANDIDATE_V1
worker_terminal_program=C6_W2_CONTROL_WORKER_V1
controller_terminal_program=C7_R2_CONTROL_CONTROLLER_V1
unused_terminal_leaves=C5_W2,C6_R2,C7_W2_KILL_ONLY_NO_ALLOW
default_action=KILL_PROCESS
predicate_mismatch=NEXT_ROW_SAME_SYSCALL
group_exhaustion=KILL_PROCESS
terminal_actions=ALLOW,KILL_PROCESS,H3_EXACT_ERRNO_EPERM
host_clone_rows=63_ABI_ROWS_8_ACTIVE_55_RESERVED_DISABLED
errno_eperm_scope=H3_EXACT_8_ACTIVE_CLONE_TUPLES_ONLY
raw_or_unmanifested_clone=KILL_PROCESS
callsite=EXACT_SAVED_RIP_AFTER_0F05_ROLE_DISJOINT
argument_domains=EXACT,UNSIGNED_RANGE,UNSIGNED_SET
tuple_arity=6
terminal_page=4096_PREALLOCATED_RW_NX_FIXED_LAYOUT
candidate_message_source=C5_TERMINAL_MSG_TUPLES_EXACT_8
worker_message_source=C6_TERMINAL_MSG_TUPLES_EXACT_9
controller_message_source=C7_TERMINAL_MSG_TUPLES_EXACT_10
generic_R_SENDMSG_R_RECVMSG=FORBIDDEN_FOR_VARIANTS_5_6_7
worker_proc_mem=22_UNIQUE_PREAD64_TWO_PASSES_1073152_BYTES_NO_RETRY
post_proc_open_alias_creation=FORBIDDEN_EXCEPT_C5M05_SINGLE_TRANSFER
compiler=TWO_PASS_SYMBOLIC_CBPF_V2
runtime_materializer=CALL_FREE_IMMEDIATE_ONLY
independent_oracle=PYTHON_STDLIB_ONLY
object_abi=SeccompProgramObjectV2
object_header_bytes=256
relocation_row_bytes=32
terminal_count=1_KILL_ONLY_OR_2_NORMAL_OR_3_H3
instruction_caps=B0_3072,C1_2048,W2_1024,R2_1536,H0_H1_H2_H3_4096
object_byte_cap=65536
object_size=256+8*instruction_count+32*relocation_count
total_path_cap=32768
runtime_fallback=FORBIDDEN
historical_20_object_bundle=REJECTED_NO_ADAPTER
evidence=STRUCTURAL_SEMANTIC_DIFFERENTIAL_KERNEL_ROLE_DISJOINTNESS
change_control=VERSIONED_SUCCESSOR_AND_FULL_DESCENDANT_INVALIDATION
```
<!-- END SECCOMP_POLICY_COMPILER_V2 -->

The projection is exact UTF-8 with LF endings, one final LF, no BOM, CR,
indentation or hidden separator. Its byte count and SHA-256 are recorded in the
security authority graph and independently replayed by its validator.
