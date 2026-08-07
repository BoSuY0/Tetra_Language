# Broker launch and manager adoption v1

Status: `DECIDED`.

Decision IDs: `ADR-BROKER-READINESS-V1` and
`ADR-BROKER-SUPERVISION-V1`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Implementation state: `PLANNED_NOT_IMPLEMENTED`.

This contract owns protected Broker bootstrap, post-trace descriptor adoption,
internal readiness, systemd manager adoption and OFD-lock handoff. It does not
claim that the future image or runtime evidence exists.

## 1. Problem and observed state

The historical design passed 88 sensitive descriptors before exec, relied on
userspace dumpability, used a datagram barrier with insufficient peer identity,
and allowed manager confirmation to omit the second pidfd-bearing call. It
could expose topology before kernel trace admission and release the registry
lock before a failed manager handoff was fully rolled back.

The current repository contains planning contracts only. P123 and P124 source
replay rejected the predecessor bytes. The sole current seccomp authority is
`seccomp_policy_compiler_v2.md`. Broker uses its preserved C1..C4 role
semantics; the new C5..C7 control-seal sources are disjoint and grant Broker no
additional syscall or message authority.

## 2. Hard constraints

1. Protected exec receives immutable image closure and bootstrap only.
2. Kernel trace receipt precedes every sensitive descriptor.
3. Adoption stages every right outside its final target range; no in-place
   collision algorithm exists.
4. No listener accepts or parses untrusted application input before manager
   commit.
5. systemd identity uses `MAINPIDFD=1` plus a bracketed private-D-Bus proof.
6. The opening and closing bracket calls each carry their own broker pidfd.
7. The launcher holds its OFD lock until either successful transfer or complete
   kill, reap and rollback.
8. All messages, retries, descriptors, deadlines and lifecycle transitions are
   exact and bounded.

## 3. Affected contracts and task ownership

- `V1-041T`: Linux trace-isolation patch and receipt;
- `V1-041P`: common 32-object seccomp v2 compiler;
- `V1-069C`: raw Broker bootstrap, stack/TLS, adoption and policy substrate;
- `V1-073R`: final Actor distribution semantics;
- `V1-074`: product Broker readiness, manager adoption and supervision;
- `V1-084H`: hardware and adversarial product evidence.

`V1-074` is the implementation owner of the two normative authorities below.
`V1-069C` is their required substrate producer, not a substitute for final
Actor/Trust-aware readiness.

## 4. Alternatives and decision matrix

| Supervision design | Score / 1000 | Result |
| --- | ---: | --- |
| datagram peer credentials plus barrier | 494 | rejected |
| numeric MAINPID plus PIDFDID plus D-Bus | 760 | rejected |
| MAINPIDFD plus two-pidfd D-Bus bracket | 933 | selected |
| patched private systemd protocol | 837 | rejected |

The selected design is not the cheapest. It preserves systemd's upstream
adoption path while independently proving main PID, invocation, cgroup, unit
policy and manager identity.

## 5. Initial process image

Broker birth uses exactly:

```text
CLONE_PIDFD | CLONE_INTO_CGROUP | CLONE_UNTRACED
= 0x0000000200801000
```

The exec descriptor table is exactly:

| FD | Object |
| ---: | --- |
| 3 | authenticated `AF_UNIX SOCK_SEQPACKET` bootstrap channel |
| 5 | sealed immutable Broker executable |
| 6 | sealed immutable image/trace-policy manifest |

No other descriptor survives exec. Fds 5 and 6 are the immutable image closure.
Raw entry sends the exact 64-byte `TetraTraceHelloV1` from
`linux_trace_isolation_v1.md`, once and without ancillary data, then blocks.
Broker role is two; its authenticated launch-attempt field binds nonce, pidfd
owner and image generation. A role-specific alternative HELLO is forbidden.

The external pidfd owner performs the trace contract's two samples. The second
sample begins at least 100,000,000 ns after the first ends; the complete
campaign ends within 1,000,000,000 ns and has no retry. It sends one validated
512-byte trace receipt with no FDs.

## 6. Post-trace 85-FD adoption

The final Broker table is 0..87. Fds 3, 5 and 6 already exist, so the one
post-trace message carries exactly 85 rights for all other targets.

`BrokerPostTraceFdAdoptionV1` is exactly 512 little-endian bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETBRKFDADOPTV1\0` |
| 16 | 4 | header bytes, 512 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | flags, 31 |
| 28 | 4 | rights count, 85 |
| 32 | 4 | final target count, 88 |
| 36 | 4 | retained target count, 3 |
| 40 | 4 | bootstrap fd, 3 |
| 44 | 4 | stage minimum, 256 |
| 48 | 4 | stage maximum, 340 |
| 52 | 4 | Broker `RLIMIT_NOFILE`, 4096 |
| 56 | 4 | first final target, 0 |
| 60 | 4 | last final target, 87 |
| 64 | 32 | launch-attempt digest |
| 96 | 32 | exec-generation digest |
| 128 | 32 | trace-receipt digest |
| 160 | 32 | initial fd-set digest |
| 192 | 32 | normalized target-table digest |
| 224 | 32 | final target-table digest |
| 256 | 32 | Broker image digest |
| 288 | 32 | trace-policy digest |
| 320 | 32 | topology digest |
| 352 | 32 | launcher-identity digest |
| 384 | 32 | ascending target-order digest |
| 416 | 32 | self SHA-256, zero while hashing |
| 448 | 16 | rights bitmap: 0..87 except 3, 5 and 6 |
| 464 | 16 | retained bitmap: exactly 3, 5 and 6 |
| 480 | 4 | packet bytes, 512 |
| 484 | 4 | control bytes, 392 |
| 488 | 4 | credential `cmsg_len`, 28 |
| 492 | 4 | rights `cmsg_len`, 356 |
| 496 | 4 | required `msg_flags`, zero |
| 500 | 4 | stage count, 85 |
| 504 | 8 | zero |

Flags are `POST_TRACE`, `SPARSE_TARGETS`, `STAGE_ALL`, `SINGLE_SHOT` and
`NO_INPLACE`.

The control area is one credentials cmsg (`CMSG_SPACE=32`) followed by one
85-i32 rights cmsg (`CMSG_SPACE=360`), total 392 bytes.

### 6.1 Receiver algorithm

1. Call `recvmsg(MSG_CMSG_CLOEXEC)` exactly once.
2. Require exact length, peer credentials, cmsg order/count and zero msg flags.
3. Authenticate receipt and every digest before classifying rights.
4. Duplicate every source, in ascending target order, to 256..340 with
   `F_DUPFD_CLOEXEC`.
5. Close all received sources.
6. Map every staged description to its target with `dup3`.
7. Close all stage descriptions.
8. Preserve and revalidate 3, 5 and 6.
9. Sweep the exact table and reject every descriptor outside 0..87.
10. Validate object type, mode, seals, owner and generation.
11. Install the post-adoption seccomp intersection before normal runtime CALL.

Any wrong count, reorder, duplicate description, extra cmsg, high ambient fd
or identity drift kills and reaps the attempt. Adoption is never retried under
the same generation. Fd7's final topology snapshot embeds the trace-receipt
digest.

## 7. Internal readiness

The Broker lifecycle is:

```text
EXEC_RAW
-> TRACE_HELLO_SENT
-> TRACE_RECEIPT_VALID
-> FD_ADOPTED
-> BOOTSTRAP_FILTERED
-> WORKERS_READY
-> ROLE_FILTERS_FINAL
-> LISTENERS_BOUND_NOT_ACCEPTING
-> INTERNAL_READY
-> MAINPIDFD_NOTIFIED
-> MANAGER_CONFIRMED
-> MANAGER_COMMIT
-> PDEATHSIG_CLEARED
-> DETACHED_ACCEPTING
```

`BrokerInternalReadyV1` is one 256-byte fd3 message without ancillary data:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETBRKINTREADY1\0` |
| 16 | 4 | record bytes, 256 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | readiness mask, 255 |
| 28 | 4 | lifecycle state, `INTERNAL_READY` |
| 32 | 32 | launch-attempt digest |
| 64 | 32 | trace-receipt digest |
| 96 | 32 | FD-adoption digest |
| 128 | 32 | topology plus final-filter digest |
| 160 | 32 | bound-listener-set digest |
| 192 | 32 | Broker image digest |
| 224 | 32 | self SHA-256, zero while hashing |

The launcher proceeds only after full validation and a zero-revents broker
pidfd poll.

## 8. systemd notify transaction

The exact unit policy is:

```ini
Type=notify
NotifyAccess=main
ExitType=main
KillMode=mixed
Restart=always
```

The launcher is still the main process. It sends exactly 45 bytes, without a
trailing newline after the status value:

```text
MAINPIDFD=1\nREADY=1\nSTATUS=Tetra broker ready
```

The message has exactly one `SCM_RIGHTS` Broker pidfd. `BARRIER=1`,
`NotifyAccess=all` and numeric `MAINPID` adoption are forbidden.

## 9. Private systemd D-Bus proof

The launcher connects once to `${XDG_RUNTIME_DIR}/systemd/private` and verifies
`SO_PEERCRED`, `SO_PEERPIDFD`, canonical `MANAGERPID` and
`MANAGERPIDFDID`. Pathname identity is not sufficient.

Exact SASL is:

1. NUL;
2. `AUTH EXTERNAL <lowercase-hex-of-decimal-uid-ascii>\r\n`;
3. exact `OK <32-hex-guid>\r\n`;
4. `NEGOTIATE_UNIX_FD\r\n`;
5. exact `AGREE_UNIX_FD\r\n`;
6. `BEGIN\r\n`.

This is a direct server connection; `org.freedesktop.DBus.Hello` is forbidden.

### 9.1 One exact confirmation round

For one-indexed round `r`:

1. serial `32*(r-1)+1`: `GetUnitByPIDFD(h=0)` with one Broker pidfd;
2. serials `+2..+31`: thirty individual `Properties.Get`, no FDs;
3. serial `32*r`: closing `GetUnitByPIDFD(h=0)` with one Broker pidfd.

Each round therefore has exactly two outgoing FD-bearing messages and two
SCM_RIGHTS FDs. Both `(o,s,ay)` replies are byte-equivalent. Incoming ancillary
data is always forbidden.

The exact property vector is:

| # | Interface | Property and signature |
| ---: | --- | --- |
| 1 | Service | `MainPID:u` |
| 2 | Service | `Type:s` |
| 3 | Service | `NotifyAccess:s` |
| 4 | Service | `ExitType:s` |
| 5 | Service | `ExecStart:a(sasbttttuii)` |
| 6 | Service | `KillMode:s` |
| 7 | Service | `UMask:u` |
| 8 | Service | `NoNewPrivileges:b` |
| 9 | Service | `LimitNOFILE:t` |
| 10 | Service | `LimitNOFILESoft:t` |
| 11 | Service | `LimitSTACK:t` |
| 12 | Service | `LimitSTACKSoft:t` |
| 13 | Service | `LimitCORE:t` |
| 14 | Service | `LimitCORESoft:t` |
| 15 | Service | `LimitMEMLOCK:t` |
| 16 | Service | `LimitMEMLOCKSoft:t` |
| 17 | Service | `LimitAS:t` |
| 18 | Service | `LimitASSoft:t` |
| 19 | Service | `TasksMax:t` |
| 20 | Service | `TimeoutStartUSec:t` |
| 21 | Service | `TimeoutStopUSec:t` |
| 22 | Service | `Restart:s` |
| 23 | Service | `RestartUSec:t` |
| 24 | Service | `ControlGroup:s` |
| 25 | Service | `ControlGroupId:t` |
| 26 | Unit | `StartLimitIntervalUSec:t` |
| 27 | Unit | `StartLimitBurst:u` |
| 28 | Unit | `InvocationID:ay` |
| 29 | Unit | `ActiveState:s` |
| 30 | Unit | `SubState:s` |

Expected constants are notify/main/main/mixed, `UMask=63`,
`NoNewPrivileges=true`, limits 4096/8 MiB/0/64 KiB/1 GiB hard and soft,
`TasksMax=64`, timeouts 30,000,000/35,000,000 microseconds,
`Restart=always`, `RestartUSec=1,000,000`, start limit 30,000,000/3 and
active/running. PID, cgroup, invocation and full structured `ExecStart` equal
the launch receipt and exact unit bytes.

Round offsets are 0, 10, 50, 100, 250, 500, 1000 and 2500 ms under one
five-second absolute deadline. Only a fully parsed but incomplete activation
state retries. Identity, policy, signature, unit, invocation, cgroup, EOF or
ancillary mismatch is terminal. Reconnect is forbidden.

## 10. Manager adoption receipt

`BrokerManagerAdoptionReceiptV1` is exactly 512 little-endian bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETBRKMGRADOPTV1` |
| 16 | 4 | header bytes, 512 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | flags, 1023 |
| 28 | 4 | queries per round, 32 |
| 32 | 32 | attempt digest |
| 64 | 32 | systemd source digest |
| 96 | 32 | manager-identity digest |
| 128 | 32 | Broker-identity digest |
| 160 | 32 | notify-transcript digest |
| 192 | 32 | D-Bus-transcript digest |
| 224 | 32 | unit-bytes digest |
| 256 | 32 | expected-policy-vector digest |
| 288 | 32 | topology digest |
| 320 | 32 | self SHA-256, zero while hashing |
| 352 | 4 | manager PID |
| 356 | 4 | Broker PID |
| 360 | 8 | manager pidfd inode |
| 368 | 8 | Broker pidfd inode |
| 376 | 8 | control-group ID |
| 384 | 16 | invocation ID |
| 400 | 8 | notify monotonic timestamp |
| 408 | 8 | confirmation monotonic timestamp |
| 416 | 8 | absolute deadline timestamp |
| 424 | 8 | timeout-start microseconds |
| 432 | 8 | timeout-stop microseconds |
| 440 | 4 | manager UID |
| 444 | 4 | manager GID |
| 448 | 4 | confirmed MainPID |
| 452 | 4 | round count, 1..8 |
| 456 | 4 | notify bytes, 45 |
| 460 | 4 | final Broker pidfd poll revents, zero |
| 464 | 4 | terminal/property match mask, `0x7f` |
| 468 | 4 | property count, 30 |
| 472 | 4 | opening identity match, 1 |
| 476 | 4 | closing identity match, 1 |
| 480 | 4 | canonical property-vector match, 1 |
| 484 | 4 | final serial, `32 * round_count` |
| 488 | 4 | outgoing FD-bearing messages, `2 * round_count` |
| 492 | 4 | outgoing SCM_RIGHTS count, `2 * round_count` |
| 496 | 4 | incoming FD count, zero |
| 500 | 4 | direct D-Bus connection count, one |
| 504 | 8 | zero |

Flags bind MAINPIDFD notification, NotifyAccess main, direct private D-Bus,
peercred, peerpidfd, manager-pidfd identity, EXTERNAL auth, Unix-FD negotiation,
two-pidfd bracket and the exact property vector.

## 11. Commit and OFD-lock handoff

`BrokerManagerCommitV1` is exactly 128 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETBRKMGRCOMMIT1` |
| 16 | 4 | record bytes, 128 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | result PASS, 1 |
| 28 | 4 | flags, 15 |
| 32 | 32 | FD-adoption digest |
| 64 | 32 | trace-receipt digest |
| 96 | 32 | manager-adoption receipt digest |

Only after validating commit may Broker clear `PDEATHSIG`, enable accept and
enter `DETACHED_ACCEPTING`.

The launcher retains its registry-lock description through manager proof.
Success transfers sole survival authority to Broker fd79, closes the launcher
copy and exits zero. Failure after READY pidfd-kills and reaps Broker, proves
fd79 gone, rolls registry/path state back while retaining the lock, then closes
and exits nonzero. `Restart=always` cannot overlap a successful generation.

## 12. Failure, rollback and resource limits

- initial descriptors: exactly 3;
- post-trace rights: exactly 85;
- stage range: 256..340;
- final Broker fd range: 0..87;
- `RLIMIT_NOFILE`: 4096;
- one HELLO, receipt, adoption, internal-ready, notify, manager receipt and
  manager commit per attempt;
- confirmation rounds: at most 8, calls per round 32;
- one five-second manager-proof deadline;
- zero reconnect or same-generation adoption retry.

Any mismatch kills and reaps the attempt. No partial descriptor table,
last-known-good manager result, numeric-PID fallback or historical report is
promotable.

## 13. Negative tests

Tests reject an extra initial descriptor, capability before trace receipt,
malformed HELLO/receipt, 84 or 86 rights, cmsg reorder/extra/truncation,
in-place collision, stage escape, duplicate description, ambient high fd,
topology drift, replay, NotifyAccess all, barrier, either bracket call without
its own FD, property call with FD, incoming FD, manager/path substitution,
private-bus `Hello`, property/type/order/value mutation, opening/closing drift,
connection EOF, early OFD release and restart overlap.

## 14. Provenance, compatibility and change control

The primary manager source is systemd tag `v259.7`, tag object
`5e158c621e0bcbf06755d9ff421bda097e1a3a69`, commit
`a8b15d5d21271c63deea160c15b958c23a267022`.

Selected file SHA-256 values:

- `service.c`:
  `b264dad4e06417a3e8664efa48ec021003a749c5fd32675ea0326d34b2946b55`;
- `dbus.c`:
  `1468af598a90090768ab6cc21157d75247ce536c5a32b4a8a169d94d41533f6d`;
- `dbus-manager.c`:
  `8f071904a385c5d97eadc57bbd36a13a6bac29f4207d564503cd874a84655eb2`;
- `sd-bus.c`:
  `0147037ff2850e58bd0118111b71672d4aa7cb0b5991869286dc7e89911d5c09`.

D-Bus 1.16.2 archive SHA-256 is
`0ba2a1a4b16afe7bceb2c07e9ce99a8c2c3508e5dec290dbb643384bd6beb7e2`.

Compatibility is exact-source and exact-ABI. A source, unit, notify, SASL,
D-Bus vector, receipt, descriptor topology, lock or lifecycle change requires
a versioned successor and invalidates Broker, hardware, package, RC and final
evidence. Historical P93/P120 reports have no adapter.

## 15. Normative authorities

<!-- BEGIN BROKER_READINESS_V1 -->
```text
schema=tetra.security.broker-readiness.v1
decision=ADR-BROKER-READINESS-V1
implementation_owner=V1-074
owner_output_ordinal=1
substrate_owner=V1-069C
parent.ACTOR_DISTRIBUTION.projection_sha256=c5f245562357cd2a31d9f2f1376c7ef455275cacf904b720fbfcaa21bdf26784
parent.BROKER_ALLOCATOR.projection_sha256=d85098285b8c82e90079eafda1d94cf1a66fa9e6463ebe7310a27cb81b84d3be
parent.LINUX_CONTROL_FLOW.projection_sha256=9a542e6e9f4304f60d82a6a94994aeb5d4795acbacfa2d4fcdcd7a0e35776dd0
parent.SECCOMP_COMPILER.projection_sha256=a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f
parent.SECURITY_PRIVACY.projection_sha256=0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d
parent.STACK_GEOMETRY.projection_sha256=166778d5fb1c9806005294d793737cd98108723ec0b4d7ff6c1be5e5deac75f6
parent.ACTOR_CREDENTIAL_RUNTIME.projection_sha256=b426a7582f2aebbfe0c98fcdd937e452e962fbe4e86bd4f2eafa67d3b52d25c4
initial_fds=3,5,6
birth_flags=0x0000000200801000
trace_hello=TetraTraceHelloV1_EXACT64
trace_receipt=TetraTraceIsolationReceiptV1_EXACT512
capability_release=AFTER_EXTERNAL_TWO_SAMPLE_RECEIPT_ONLY
post_trace_rights=85
post_trace_targets=0..87_EXCEPT_3_5_6
post_trace_stage=256..340
post_trace_record=BrokerPostTraceFdAdoptionV1_EXACT512
internal_ready=BrokerInternalReadyV1_EXACT256
ready_mask=255
listeners=BOUND_NOT_ACCEPTING_BEFORE_MANAGER_COMMIT
seccomp=COMMON_VERIFIED_OBJECTS_DEFAULT_KILL
accept=AFTER_MANAGER_COMMIT_ONLY
fallback=FORBIDDEN
```
<!-- END BROKER_READINESS_V1 -->

<!-- BEGIN BROKER_SUPERVISION_V1 -->
```text
schema=tetra.security.broker-supervision.v1
decision=ADR-BROKER-SUPERVISION-V1
implementation_owner=V1-074
owner_output_ordinal=2
parent.BROKER_READINESS.projection_sha256=c55a30ed4a9d72f80c0380a6e8d89c4d446e04e67b0ef3603932cef7a4b86455
parent.TRACE_ISOLATION_BUNDLE.projection_sha256=ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c
systemd=v259.7
unit=TYPE_NOTIFY_NOTIFYACCESS_MAIN_EXITTYPE_MAIN_KILLMODE_MIXED_RESTART_ALWAYS
notify=EXACT45_MAINPIDFD_READY_STATUS_ONE_BROKER_PIDFD
barrier=FORBIDDEN
manager_transport=SYSTEMD_PRIVATE_DIRECT_DBUS
manager_auth=PEERCRED_PEERPIDFD_EXTERNAL_UNIX_FD
round=OPEN_GETUNIT_PIDFD_PLUS_30_PROPERTIES_PLUS_CLOSE_GETUNIT_PIDFD
outgoing_pidfds_per_round=2
incoming_fds=0
round_offsets_ms=0,10,50,100,250,500,1000,2500
deadline_ms=5000
adoption_receipt=BrokerManagerAdoptionReceiptV1_EXACT512
manager_commit=BrokerManagerCommitV1_EXACT128
pdeathsig_clear=AFTER_MANAGER_COMMIT_ONLY
ofd_release=AFTER_SUCCESS_OR_COMPLETE_KILL_REAP_ROLLBACK
fallback=FORBIDDEN
```
<!-- END BROKER_SUPERVISION_V1 -->

Extraction is exact inner UTF-8/LF bytes with one final LF. Independent review
IDs are `/root/p120_broker_surface_cross_rebuttal` and
`/root/p124_broker_surface_adjudication`; they are AI reviewers, not human
approvals or signatures.
