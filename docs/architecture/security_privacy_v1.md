# Tetra Security and Privacy Architecture v1

> Some documents that this record names left the repository.
> See [how to read them](../spec/policy/reference_names.md#removed-documents).

Status: `DECIDED`

Decision ID: `TD-008-SP1`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This document is the physical and semantic security contract consumed by
`TD-008`. It freezes local IPC, privacy propagation, declassification and Actor
transport behavior for v1. It is implementation authority, not evidence that
the current repository already satisfies the contract.

Problem: current local IPC, privacy and Actor transport paths do not bind
authenticated identity, bounded allocation, provenance or revocation strongly
enough for full-v1 fail-closed behavior.

Hard constraints: one owner per trust boundary; validation before allocation or
side effect; closed algorithms and registries; bounded parsing, queues and
lifetimes; typed denial; no plaintext, TOFU or credential substitution.

Affected modules and contracts: compiler privacy semantics/lowering, Surface
Host IPC, Execution Kernel descriptors, Actor wire/broker/node agent, release
evidence, installer verification and security campaign producers.

## 1. Provenance and observed state

The decision was made against branch `main`, commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`, tree
`300ee930075d23b3bb2ee1b5cfa7aeb5e2dfae9c`. The worktree was dirty. Existing
user changes and six deleted `dumps/*` paths were read-only inputs and are not
release evidence.

Direct source anchors and SHA-256 digests are:

- `docs/spec/runtime/effects_capabilities_privacy_v1.md`:
  `dbaa98d3c91a78ac682df3c61339a19004310909cd7320e126c6f820ece959de`;
- `compiler/ir/lower/lower_expressions.go`:
  `80ac443ff9300a8c2709d0f1b633a276146696170d9ba1e6ff1a36126c1f371a`;
- `compiler/sema/semantics/semantics_checker.go`:
  `f6dbc4920cdafc748cbd330e90c507e7f472c4f010b49a9e403be4674476427e`;
- `tools/internal/surfacehost/protocol.go`:
  `6145fa813d64e06ffd6abb522dc4b76759a248be31517da39338e8ce20c1a04e`;
- `tools/internal/surfacehost/listener.go`:
  `6c174edfdeb2b016748f66dc18dc75e9986993670b5a7ceff1ac7f6ba8026a1d`;
- `tools/internal/surfacehost/peercred_linux.go`:
  `e6b280a5296862005ace468f9334ede7184300320a027f94535bb9c086a953e3`;
- `compiler/actorwire/frame.go`:
  `1b543c2610ca83fcc3911ae44517b52b2d7ac166ea12f9672c7d851c0bf1123e`;
- `cli/internal/actornet/broker.go`:
  `038d41d6f93afa9a3452865996bfdcc5bcb33efafa8a53100ae9db92ab8edeec`;
- `docs/architecture/actor_wire_v1.md`:
  `64813e0010efae705f70d64d29493417ca089fdbbf085ed622226e150bbea5b3`.
- `docs/architecture/release_publication_transaction_v1.md`:
  `9f8ea215c812005d4b712957b57dfdb424f5dc412b34065ed29b2149d5bf6e82`.
- `docs/architecture/trust_bootstrap_v1.md` is the downstream TD-008-TB
  authority; its current bytes are bound by the authority manifest, not used
  as an input digest by this upstream TD-008-SP1 contract.

Ancillary receive behavior was verified against Linux commit
`3b029c035b34bbc693405ddf759f0e9b920c27f1`: `net/unix/af_unix.c` SHA-256
`f82232067634e57ad5f90edc98bf9a96fd865a74540f213af47f7be9b7467231`
and `net/core/scm.c` SHA-256
`5f8e42321b4d76f1add11840b2ac7f696738d5d1c71fa67990e37afcc91c2b2e`.
Repeated `MSG_PEEK` clones queued `SCM_RIGHTS`, so the two-call design is
rejected rather than retained as a sizing optimization.

The current compiler has boolean static taint and a sentinel consent token.
The current Surface decoder allocates from a peer-controlled length before the
v1 cap is proved. The listener can remove a pathname without binding its prior
owner. The Actor broker is plaintext and trusts a self-asserted HELLO. These
paths are incompatible migration inputs, not accepted v1 fallbacks.

Independent reviewers: `/root/p09_security_privacy`,
`/root/p06_actor_runtime`, `/root/p03_execution_kernel` and
`/root/p12_supply_chain`. These are swarm agent IDs, not human signatures.

## 2. Alternatives and weighted decision matrix

Weights are correctness 30, fail-closed security 25, full-v1 semantics 15,
machine proof 15, boundedness 10 and performance 5.

| Alternative | Correctness | Security | Semantics | Proof | Bounds | Perf | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Boolean taint, sentinel token and peer credentials only | 12 | 8 | 10 | 8 | 6 | 3 | 47 |
| Fully dynamic taint and self-contained MAC tokens | 20 | 17 | 12 | 8 | 7 | 4 | 68 |
| OS sandbox with one shared trust root | 15 | 12 | 8 | 7 | 6 | 4 | 52 |
| IFC, bounded policy and authenticated IPC | 30 | 25 | 15 | 14 | 9 | 4 | **97** |

The fourth design is selected. Static-only taint cannot protect dynamic ingress
or indirect dispatch. Fully dynamic taint adds mutable runtime semantics and
weakens deterministic bounds. Self-contained tokens make atomic consume and
revocation harder to prove. One trust root gives unrelated domains the same
blast radius.

Rejected alternatives: boolean-only taint, fully dynamic taint with
self-contained tokens and one shared OS trust root are `REJECTED` for the
correctness, revocation, boundedness and blast-radius failures above.

### 2.1 Selected design and exact invariants

The selected design is compile-time information-flow control plus one bounded
runtime policy domain, authenticated local IPC and TLS 1.3 mTLS Actor transport.
Sections 3 through 11 define the exact invariants, ABI, ownership, concurrency,
failure behavior and resource limits; no implementation may select a different
combination.

## 3. Trust boundaries and owners

The Execution Kernel owns CPU workers, the one Linux reactor, descriptor
queues and local IPC connection state. `RuntimeGlobal` owns one
`PrivacyPolicyDomainV1`; it has no thread and runs only through Kernel entries.
The external Surface Host, node agent, Actor peers, release publisher and
installer are separate trust domains.

The cluster CA, revocation key, launcher-ticket secret, privacy policy key,
GitHub OIDC identity and installer root are independent. No key substitutes
for another and no v1 path uses trust on first use.

The compiler owns privacy summaries and generated purpose/sink references. The
runtime revalidates dynamic ingress, token binding, registry digests and sink
authorization. A sink is never called after a failed validation.

### 3.1 Release and installer authority separation

Release evidence archival, post-GO publication-receipt archival, job-scoped
GHCR/attestation access, main-repository mutation, Homebrew-tap mutation and
Sigstore signing are six independent credential profiles. No profile can mint,
delegate, store or substitute another. A reusable workflow may only reduce the
caller permission ceiling, and one command process may observe exactly one
credential profile. The normative field sets, audiences and permissions are in
`release_publication_transaction_v1.md`.

The installer trust root is neither the release root nor an archive-supplied
file. Its closed `InstallerTrustRootV1` policy has SHA-256
`5a0475383d1264dca51f0a18dd22e2f91585b7ed7febf49b2c5c803c58660f9d`, is
compiled into the installer and is pinned independently by an existing trusted
client or external Cosign invocation. Candidate metadata may reference that
digest but cannot replace the policy bytes. Cluster, privacy, launcher, release,
Sigstore and installer roots remain mutually non-substitutable.

### 3.2 Terminal-seal capture boundary

The `evidence_required` terminal-seal profile in
`release_evidence_v1.md` is a dedicated high-sensitivity trust domain. Its
controller owns launch, pidfd observations, the absolute timerfd and
continue/kill authority but has no target-memory read or trace syscall. Worker
and candidate pass independent external two-sample trace admission before any
sensitive capability crosses. The controller then sends one authenticated
proc-directory description to the candidate; the candidate alone opens and
once delegates the ordered seven read-only procfs descriptions. The worker may
perform only the 22 manifested `pread64` calls through the kernel-marked mem
description. No participant may scan arbitrary memory, attach, change
dumpability, open another path or continue execution before bounded capture
closes.

Raw pages, maps, ASLR bases, TIDs, inode tuples and the binary control receipt
are current-UID mode-0600 restricted evidence under a fresh mode-0700 run
directory. They are validated before redaction, never copied to a public
projection and never promotable without the launch attempt, clean exit,
same-commit RTM/closed-callsite proof and an independent domain-verdict root.
The public projection contains only contract IDs, content digests, bounded
counts and verdicts. A raw receipt flag is not proof that no writable physical
alias existed.

The controller executable has pidfd signal authority but no publication,
archive-bypass, network, target-memory read or unrelated-process capability.
The capture worker has only the candidate-originated read-only descriptions and
has no signal, trace, write, exec, fork, network or post-adoption pathname
authority. The pinned kernel, seccomp, procfs identity and monotonic clock are
versioned evidence inputs. Missing capability fails the run; it does not enable
a wider privilege or weaker capture. Both children establish pre-exec
`PR_SET_PDEATHSIG(SIGKILL)` and race-check the launch-bound parent plus retained
creator thread, so controller death cannot leave either alive.

## 4. Local IPC physical ABI

Local IPC uses big-endian wire integers. One packet is exactly
`header[48] || payload || auth_tag[32]`. `LocalIPCHeaderV1` is:

| Offset | Field |
| ---: | --- |
| 0 | `magic[8] = "TETRAIPC"` |
| 8 | `version:u16 = 1` |
| 10 | `header_bytes:u16 = 48` |
| 12 | `channel_kind:u16` |
| 14 | `message_type:u16` |
| 16 | `flags:u32` |
| 20 | `payload_bytes:u32` |
| 24 | `connection_epoch:u64` |
| 32 | `sequence:u64` |
| 40 | `request_id:u64` |

Channel kinds are Surface 1, node agent 2 and launcher control 3. Message types
are client hello 1, server challenge 2, client finish 3, server finish 4,
request 5, response 6, event 7, cancel 8, close 9 and error 10. Flags are
`HAS_FD=1`, `RESPONSE_FINAL=2` and `ERROR_REDACTED=4`; every other bit rejects.

An application payload begins with `ApplicationPrefixV1`, exactly 32 bytes:

| Offset | Field |
| ---: | --- |
| 0 | `op_id:u32` |
| 4 | `status_code:u32` |
| 8 | `absolute_monotonic_deadline_ns:u64` |
| 16 | `object_handle:u64` |
| 24 | `body_bytes:u32` |
| 28 | `reserved_zero:u32` |

`body_bytes` equals `payload_bytes - 32`. Before a channel becomes readable its
owner reserves one fixed profile-sized staging slot, queue-count credit and
bounded byte arena. The receiver performs exactly one destructive
`recvmsg(MSG_DONTWAIT|MSG_CMSG_CLOEXEC)` into that staging slot. Input
`MSG_PEEK`, input `MSG_TRUNC`, `MSG_WAITALL`, `FIONREAD`, `SIOCINQ`, `recvmmsg`
and allocation derived from an untrusted packet length are forbidden.

The Linux-x64 ancillary layout is frozen as `cmsghdr=16`, `ucred=12`, `int=4`,
`CMSG_SPACE(ucred)=32`, `CMSG_LEN(int)=20` and `CMSG_SPACE(int)=24`. Profiles
are NONE with control zero, RECEIVE_CREDENTIALS_ONLY with control 32,
RECEIVE_CREDENTIALS_AT_MOST_ONE_FD with control 52,
RECEIVE_EXACT_ONE_FD_ONLY with control 20 and SEND_EXACT_ONE_FD with control
20. The deliberately unpadded `32+20` receive capacity permits the kernel to
install at most one right; a second right sets `MSG_CTRUNC` and is rejected.

Immediately after a nonnegative receive, any installed fd enters one affine
`ReceivedFdGuardV1` before header or MAC parsing. The owner then validates
output flags, exact complete packet length, header/enums/cap/deadline,
credentials, peer binding, MAC, epoch, sequence, request/replay state and actual
queue credits, in that order. Transfer to a typed consumer occurs only after
all checks. Every failure closes the guard exactly once and closes the channel;
`close` is never retried after `EINTR`. `MSG_TRUNC` and `MSG_CTRUNC` consume the
record and fail with `IPC_SIZE_LIMIT` or `IPC_FD_INVALID`. `EAGAIN` alone leaves
the record unconsumed; zero bytes is EOF.

Runtime-side Surface input uses CREDENTIALS_ONLY and therefore never receives
a right after Kernel READY. Actor launcher control uses
CREDENTIALS_AT_MOST_ONE_FD, but permits a right only for exact operation 2
`INSTALL_AUTHORITY_BUNDLE` or exact operation 6
`INSTALL_TLS_CREDENTIAL_ADOPT`; operation 7
`CONFIRM_TLS_CREDENTIAL_SENDER_CLOSED` requires credentials and no right. The
operation-6 right remains guarded until the TD-008-TB receiver copy-expand,
zeroization, unmap and close sequence completes; readiness remains withheld
until the matching operation-7 close confirmation. Pre-READY capability
bootstrap uses EXACT_ONE_FD_ONLY on its already peer-bound channel. An
ancillary profile cannot be selected by packet bytes.

## 5. Launcher ticket, peer binding and handshake

`LauncherTicketV1` is a sealed 192-byte little-endian memfd:

| Offset | Field |
| ---: | --- |
| 0 | `magic[8] = "T4TICK01"` |
| 8 | `version:u16 = 1` |
| 10 | `bytes:u16 = 192` |
| 12 | `channel:u16` |
| 14 | `flags:u16 = 0` |
| 16 | `ticket_id[16]` |
| 32 | `session_secret[32]` |
| 64 | `local_process_epoch[16]` |
| 80 | `expected_peer_process_epoch[16]` |
| 96 | `protocol_digest[32]` |
| 128 | `expected_peer_binding_digest[32]` |
| 160 | `issued_mono_ns:u64` |
| 168 | `expires_mono_ns:u64` |
| 176 | `reserved_zero[16]` |

Creation uses `MFD_ALLOW_SEALING|MFD_CLOEXEC`, exact length and seals
`F_SEAL_WRITE|F_SEAL_GROW|F_SEAL_SHRINK|F_SEAL_SEAL`. TTL is at most five
seconds. Secret bytes never enter argv, environment, a pathname or persistent
storage.

Surface uses only an inherited
`AF_UNIX|SOCK_SEQPACKET|SOCK_CLOEXEC|SOCK_NONBLOCK` socketpair. The node agent
uses `${XDG_RUNTIME_DIR}/tetra/v1/node-agent.sock`, with no `/tmp` fallback.
The directory chain has exact caller UID and mode 0700; the socket has mode
0600. Creation is descriptor-relative and no-follow. An existing path is not
removed unless type, UID, mode, device and inode match the instance registry.

Every packet has exactly one `SCM_CREDENTIALS`. A pathname socket additionally
checks `SO_PEERCRED`. Identity binds launcher PID registry, pidfd, `/proc`
starttime, executable SHA-256, process epoch, ticket and protocol digest.

`ClientHelloV1` is 96 bytes: client nonce at 0, protocol digest at 32, client
process epoch at 64 and launcher ticket ID at 80. Its header has message type 1,
epoch zero, sequence one, request ID zero, flags zero and payload bytes 96.
`ServerChallengeV1` is 144 bytes: echoed client nonce at 0, server nonce at 32,
protocol digest at 64, server process epoch at 96, connection epoch at 112,
ticket ID at 120 and eight reserved-zero bytes at 136. Its header has message
type 2, the chosen random nonzero epoch, sequence one, request ID zero, flags
zero and payload bytes 144.

`ClientFinishV1` and `ServerFinishV1` are each exactly 64 bytes:
`transcript_digest[32] || peer_binding_digest[32]`. Their headers use message
types 3 and 4, the chosen epoch, sequence two, request ID zero, flags zero and
payload bytes 64. Application traffic begins at sequence three independently
in each direction. A handshake message with another field combination rejects.

Canonical `peer_binding_bytes` is the following exact 216-byte concatenation:

```text
client_uid_u32be || client_gid_u32be || client_pid_u32be ||
server_uid_u32be || server_gid_u32be || server_pid_u32be ||
client_starttime_u64be || server_starttime_u64be ||
client_process_epoch_16 || server_process_epoch_16 ||
client_executable_sha256_32 || server_executable_sha256_32 ||
ticket_id_16 || protocol_digest_32 || launcher_registry_digest_32
```

The transcript and keys are:

```text
client_hello_tag = HMAC-SHA256(secret,
  "client-hello\0" || raw_client_header || client_payload ||
  expected_peer_binding_digest_from_ticket)
T = SHA256("tetra.ipc.auth.v1\0" || peer_binding_bytes ||
  raw_client_header || client_payload ||
  raw_challenge_header || challenge_payload)
challenge_tag = HMAC-SHA256(secret,
  "server-challenge\0" || raw_challenge_header || challenge_payload || T)
salt = client_nonce || server_nonce
C2S = HKDF-SHA256(secret, salt, "tetra.ipc.c2s.v1\0" || T)
S2C = HKDF-SHA256(secret, salt, "tetra.ipc.s2c.v1\0" || T)
client_finish_payload = T || SHA256(peer_binding_bytes)
client_finish_tag = HMAC-SHA256(C2S,
  "client-finish\0" || raw_client_finish_header || client_finish_payload)
server_finish_payload = T || SHA256(peer_binding_bytes)
server_finish_tag = HMAC-SHA256(S2C,
  "server-finish\0" || raw_server_finish_header || server_finish_payload)
data_tag = HMAC-SHA256(direction_key,
  "tetra.ipc.packet.v1\0" || header || payload)
```

The launcher ticket registry has exact states ISSUED, RESERVED, CONSUMED and
REVOKED. A valid client-hello tag and peer-binding digest CAS ISSUED to RESERVED
before any allocation or response. Only the matching handshake may use the
reservation. Server-finish CASes RESERVED to CONSUMED; timeout, parse/MAC error,
peer death or shutdown CASes it to REVOKED. No state transitions back and a
second client hello cannot obtain an oracle or response.

Each direction follows the exact handshake/application sequence above and
accepts only the exact next value; there is no replay window. Connection epochs
are random, nonzero and not
reused. Sequence exhaustion closes the channel. Request IDs are
`1..0x7fffffffffffffff`; server events set bit 63; zero is handshake-only.
Connection states are NEW, PEER_VERIFIED, CHALLENGE_SENT, AUTHENTICATED,
DRAINING and CLOSED. One Kernel reactor owner publishes completions with
release ordering; CPU consumers acquire them.

## 6. IPC limits and Surface frame lease

Surface application control body is at most 4,096 bytes, so its complete packet
is at most 4,208 bytes. Clipboard, text, accessibility and IME body is at most
1,048,576 bytes, so its complete packet is at most 1,048,688 bytes. The Surface
channel has one 1,052,672-byte, 257-page receive staging slot; queue storage is
a fixed 128 MiB arena charged in 4,096-byte pages plus a separate 128-message
count cap. Staging is not queue credit and cannot be loaned to another session.

`BGRA8_PREMULTIPLIED_SRGB` bytes travel only through a typed transient sealed
memfd with a 64 MiB logical cap. This is immutable data, not an OS-authority fd.
It never enters the runtime fd-capability registry and cannot become a socket,
directory, executable or source-visible descriptor. There are four windows,
two frame mappings per window, 128 MiB per window and 256 MiB Host aggregate.
The Kernel has 24 transient leases: eight frame and sixteen GPU leases. Count,
mapped-byte, reactor and fd-table credits reserve before memfd creation.

The node agent admits 256 sessions, backlog 64 and 64 pending handshakes. An
Actor record body is at most 65,796 bytes; local payload at most 65,828 bytes;
the complete packet at most 65,908 bytes. Each node connection admits 256
queued records and 8 MiB. Each admitted connection owns one 66,048-byte staging
slot and charges queued records in 512-byte blocks. Launcher control has eight
sessions, one 256-byte staging slot and one reserved receive-fd credit per
session; the authority queue holds at most eight sealed bundles.

Connect timeout is five seconds; each handshake leg is one second; complete
handshake five seconds; control five seconds; long operation 30 seconds; idle
timeout 30 seconds. Deadlines are absolute `CLOCK_MONOTONIC` nanoseconds.

`SurfaceFrameLeaseWireV1` is a 128-byte big-endian descriptor:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `bytes:u16 = 128` |
| 4 | `flags:u32 = 0` |
| 8 | `window_slot:u32` |
| 12 | `window_generation:u32` |
| 16 | `lease_id:u64` |
| 24 | `lease_generation:u64` |
| 32 | `width:u32` |
| 36 | `height:u32` |
| 40 | `stride:u32` |
| 44 | `pixel_format:u32 = 1` |
| 48 | `pixel_bytes:u64` |
| 56 | `mapping_bytes:u64` |
| 64 | `content_sha256[32]` |
| 96 | `privacy_descriptor_sha256[32]` |

`stride == checked(width*4)`, `pixel_bytes == checked(stride*height)` and
`pixel_bytes <= 67,108,864`. The Host accepts a regular memfd of exact size only
after the producer closes every writable mapping and applies
`F_SEAL_WRITE|F_SEAL_GROW|F_SEAL_SHRINK|F_SEAL_SEAL`. Host verifies the seals,
offset zero, mapping size, content digest and nonzero privacy digest before a
read-only mapping. `F_SEAL_FUTURE_WRITE` is not a substitute. Runtime authorizes
the exact `local.display` sink and policy epoch before acquiring or presenting
the lease; Host rechecks the authenticated descriptor immediately before
present. Legacy RGBA naming or implicit channel swizzle is forbidden.

The internal mapping is exact. `window_handle` stores nonzero window generation
in high32 and `window_slot+1` in low32. Wire `window_slot` is low32 minus one;
wire `window_generation` is high32. `frame_lease_handle` stores nonzero lease
control generation in high32 and `lease_slot+1` in low32; its complete value is
wire `lease_id`. Wire `lease_generation` is the separate nonzero
`frame_generation`. Wire flags are zero. Internal ownership flags, memfd,
mapping address and worker identity never serialize.

The runtime sends a frame/GPU descriptor only through Kernel HOST_IPC_WRITE
with `HAS_FD`, SEND_EXACT_ONE_FD and TRANSIENT_SEALED_DATA. Descriptor prepare
binds the session, operation, transient-lease generation, transfer object,
size, complete seals, content digest and privacy digest. Reactor claim consumes
the one-send right; it performs one `sendmsg(MSG_DONTWAIT|MSG_NOSIGNAL)` and
never retries or rearms that fd send. Exact success closes the local fd and
moves the pre-reserved remote-mapping credit to Host ownership. A negative
return proves no transfer and closes the lease. An impossible positive short is
ownership-uncertain, kills the Host and retains remote credit until pidfd reap.
ACK is accepted only after Host read-only unmap and close. Timeout, cancellation
or lost ACK after claim never resends, re-presents or recycles the lease.

An OS-authority fd is categorically different: DIRECTORY, STREAM and SEQPACKET
may enter the runtime only through authenticated pre-Kernel-READY bootstrap.
No post-READY right can install such authority. Actor authority bundles are
post-start transient signed documents in the separate broker process; their fd
is guarded, verified, copied into a fixed inactive view and closed before the
view release-publication.

Producer order is validate ranges, zero slack, hash exact pixels and authorize
the full descriptor and policy epoch for `local.display` while the sole mapping
is writable. Failure then scrubs the complete mapping, verifies zero, unmaps and
closes without a wire descriptor. Success unmaps every writable alias and
applies all four seals. A later seal or metadata failure closes the unsent fd;
it does not claim post-`F_SEAL_WRITE` scrubbing. Host independently rehashes and
reauthorizes before its read-only mapping and single present.

## 7. Privacy descriptor, lattice and registries

Privacy classes are Public 0, Internal 1, Sensitive 2, Secret 3 and Credential
4. Join is numeric maximum; allowed purposes intersect; provenance unions. An
unrecognized class or reserved purpose bit rejects.

The frozen purpose IDs are:

| ID | Purpose | ID | Purpose |
| ---: | --- | ---: | --- |
| 0 | `local.compute` | 12 | `export.user-requested` |
| 1 | `local.display` | 13 | `authentication` |
| 2 | `local.clipboard` | 14 | `cryptographic-signing` |
| 3 | `local.diagnostics.redacted` | 15 | `package.build` |
| 4 | `local.telemetry.aggregate` | 16 | `notification.user-requested` |
| 5 | `local.crash-report.redacted` | 17 | `open-url.user-requested` |
| 6 | `file.read.user-selected` | 18 | `accessibility.local` |
| 7 | `file.write.user-selected` | 19 | `ime.local` |
| 8 | `network.user-requested` | 20 | `configuration.local` |
| 9 | `database.user-requested` | 21 | `update.verification` |
| 10 | `actor.local` | 22 | `release.evidence.redacted` |
| 11 | `actor.remote` | 23 | `test.fixture` |

Bits 24..255 are reserved-zero. The purpose and closed sink registries use RFC
8785 canonical JSON. Their full digests are embedded in `.t4i`, `.tobj`,
runtime objects and evidence. A mismatch fails link or load before a value or
sink is accessed.

The sink registry has exactly these nonzero IDs. `max class` is the greatest
class accepted without a one-shot declassification token; Credential is denied
by every generic sink. Capability names are exact manifest identities.

| ID | Sink | Purpose ID | Max class | Capability |
| ---: | --- | ---: | --- | --- |
| 1 | `local.compute` | 0 | Credential | `core.compute` |
| 2 | `local.display` | 1 | Secret | `surface.present` |
| 3 | `local.clipboard.write` | 2 | Sensitive | `surface.clipboard` |
| 4 | `local.diagnostics.redacted` | 3 | Internal | `diagnostics.write` |
| 5 | `local.telemetry.aggregate` | 4 | Internal | `telemetry.aggregate` |
| 6 | `local.crash-report.redacted` | 5 | Internal | `crash-report.write` |
| 7 | `file.read.user-selected` | 6 | Secret | `filesystem.read` |
| 8 | `file.write.user-selected` | 7 | Sensitive | `filesystem.write` |
| 9 | `network.user-requested` | 8 | Sensitive | `network.send` |
| 10 | `database.user-requested` | 9 | Sensitive | `database.query` |
| 11 | `actor.local` | 10 | Secret | `actor.local-send` |
| 12 | `actor.remote` | 11 | Sensitive | `actor.remote-send` |
| 13 | `export.user-requested` | 12 | Sensitive | `export.write` |
| 14 | `authentication` | 13 | Credential | `auth.consume` |
| 15 | `cryptographic-signing` | 14 | Credential | `crypto.sign` |
| 16 | `package.build` | 15 | Internal | `package.build` |
| 17 | `notification.user-requested` | 16 | Internal | `notification.send` |
| 18 | `open-url.user-requested` | 17 | Internal | `open-url` |
| 19 | `accessibility.local` | 18 | Secret | `surface.accessibility` |
| 20 | `ime.local` | 19 | Secret | `surface.ime` |
| 21 | `configuration.local` | 20 | Sensitive | `configuration.write` |
| 22 | `update.verification` | 21 | Public | `update.verify` |
| 23 | `release.evidence.redacted` | 22 | Internal | `release.evidence` |
| 24 | `test.fixture` | 23 | Credential | `test.fixture` |

Sink 24 and issuer kind 3 are compiled only into a non-promoting test binary;
their IDs, strings and branches must be absent from every production artifact.
Authentication and signing sinks accept Credential only through their dedicated
capability provider and never serialize or return the credential value.

`PrivacyDescriptorV1` is 128 bytes, alignment 16, little-endian:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u16 = 1` |
| 2 | `class:u8` |
| 3 | `flags:u8` |
| 4 | `purpose_registry_version:u32 = 1` |
| 8 | `purpose_mask:u64[4]` |
| 40 | `subject_id[16]` |
| 56 | `provenance_digest[32]` |
| 88 | `sink_policy_digest[32]` |
| 120 | `reserved_zero[8]` |

Flags are DYNAMIC 1, IMPLICIT_FLOW 2 and DECLASSIFIED_SINK_AUDIT 4. Subject ID
is nonzero, random and process-local, not a content hash.

Privacy propagates through explicit and implicit control flow, assignment,
return, throw, fields, aggregates, slice summaries, closures, callbacks,
globals, Actor state and async results. A missing indirect-call summary becomes
Credential with an empty purpose set and `UNKNOWN_DISPATCH` provenance.
Cross-module summaries are digest-bound in interface and object metadata;
missing or stale summaries reject.

## 8. Provenance and remote privacy envelope

Provenance node kinds are SOURCE, TRANSFORM, JOIN, REMOTE_IMPORT and
TRUSTED_REDACTION. The hash domain is
`tetra.privacy.provenance.v1\0`; numeric fields are big-endian and parent
digests are sorted and unique. Fanout is at most 16; larger joins build a
deterministic balanced tree over sorted chunks.

The exact variable-length hash preimage is:

```text
"tetra.privacy.provenance.v1\0" ||
kind_u16be || class_u8 || flags_u8 || purpose_mask_32 || subject_id_16 ||
operation_id_u32be || source_location_digest_32 || parent_count_u16be ||
reserved_zero_u16be || sorted_unique_parent_digests[parent_count][32]
```

Kinds are SOURCE 1, TRANSFORM 2, JOIN 3, REMOTE_IMPORT 4 and
TRUSTED_REDACTION 5. Flags are IMPLICIT_FLOW 1 and DYNAMIC 2. SOURCE requires
zero parents; TRANSFORM and REMOTE_IMPORT exactly one; JOIN 2..16;
TRUSTED_REDACTION exactly one plus a nonzero operation ID naming a sink-policy
redaction rule. `source_location_digest` is SHA-256 of canonical
`module_digest || file_id_u32be || start_u32be || end_u32be`; runtime-only
REMOTE_IMPORT uses the sender envelope digest instead. Every inapplicable field
is zero. Two encodings for one semantic node are forbidden.

Depth is at most 64, with 65,536 nodes per module, 4,096 per function, 65,536
live runtime nodes and 8 MiB runtime storage. Overflow is a typed failure before
an observable value; truncation and silent promotion are forbidden.

Local MOVE preserves descriptor and subject. Remote copy requires
`RemoteCopySafeV1`, rejects Credential, never transfers a consent token and
uses `RemotePrivacyEnvelopeV1`, exactly 80 bytes and big-endian:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `class:u8` |
| 3 | `flags:u8` |
| 4 | `purpose_registry_version:u32` |
| 8 | `purpose_mask[32]` |
| 40 | `provenance_digest[32]` |
| 72 | `reserved_zero[8]` |

`version` and `purpose_registry_version` are exactly one. `class` is Public,
Internal, Sensitive or Secret; Credential rejects. Only DYNAMIC 1 and
IMPLICIT_FLOW 2 are legal flag bits. The purpose mask is nonzero and contains
the `actor.remote` bit. `provenance_digest` is nonzero and every reserved byte
is zero. The domain-separated envelope identity is:

```text
SHA256("tetra.actor.remote-privacy-envelope.v1\0" || exact_envelope_80_bytes)
```

The envelope is not a side channel or a separate control frame. TD-005-W
prepends it inside the authenticated payload of every remote MESSAGE and after
the fixed 320-byte request header of every SPAWN_PREPARE. Consequently a
MESSAGE contains 80 envelope bytes plus 1..65,456 encoded-value bytes, and a
SPAWN_PREPARE contains the 320-byte request header, 80 envelope bytes and
0..65,136 encoded-state bytes. The outer wire payload digest covers the whole
composite. The MESSAGE schema prefix selects the encoded value after byte 80;
the spawn state schema remains the exact digest in the request header.

The receiver validates frame identity and whole-composite digest, then the
80-byte envelope, purpose-registry version and local policy before mailbox,
Actor-state or decoded-value allocation. It creates a new process-local
subject, adds REMOTE_IMPORT provenance whose source-location digest is the
domain-separated envelope identity, intersects purposes with receiver policy
and only then reserves the declared decoded maximum and decodes. An empty
intersection, absent `actor.remote`, Credential class, unsupported flag,
nonzero reserved byte or registry drift rejects without application-visible
state.

Required negative vectors move the envelope by one byte, omit it, duplicate it,
hash only the encoded value, substitute the schema prefix with an envelope
digest, use 65,457 MESSAGE bytes or 65,137 spawn-state bytes, alter each
envelope field independently and attempt decode or mailbox admission before
policy intersection. A separate privacy control frame, a header-only digest or
an implicit process-local descriptor lookup is incompatible with v1.

## 9. Declassification token ABI and policy domain

The sentinel implementation of `core.consent_token()` is incompatible with
v1. Source syntax `consent(token)` lowers to a verified broker consume.
`ConsentTokenV1` is an opaque 16-byte, alignment-eight random token ID; all-zero
is invalid. It is move-only, non-Sendable and non-RemoteCopySafe. Global
storage, Actor state, FFI, export, serialization, fork and exec inheritance are
forbidden.

`PrivacyTokenRecordV1` is 256 bytes, alignment 64, little-endian:

| Offset | Field |
| ---: | --- |
| 0 | `token_id[16]` |
| 16 | `state:atomic_u32` |
| 20 | `issuer_kind:u16` |
| 22 | `source_class:u8` |
| 23 | `target_class:u8` |
| 24 | `purpose_id:u32` |
| 28 | `sink_id:u32` |
| 32 | `process_epoch[16]` |
| 48 | `policy_epoch:u64` |
| 56 | `issued_mono_ns:u64` |
| 64 | `expires_mono_ns:u64` |
| 72 | `subject_id[16]` |
| 88 | `provenance_digest[32]` |
| 120 | `purpose_registry_digest[32]` |
| 152 | `sink_policy_digest[32]` |
| 184 | `authorization_digest[32]` |
| 216 | `audit_sequence:u64` |
| 224 | `caller_actor_slot:u32` |
| 228 | `caller_route_index:u32` |
| 232 | `caller_actor_generation:u64` |
| 240 | `reserved_zero[16]` |

States are FREE 0, ISSUED 1, CONSUMED 2, REVOKED 3, EXPIRED 4 and RETIRED 5.
Issuer kinds are authenticated Host user gesture 1, signed deployment policy 2
and non-promoting test fixture 3.

`PrivacyPolicyDomainV1` has 64 shards of 64 slots, 4,096 live tokens, 1 MiB
fixed token storage, 4,096 audit events and 128 issuance requests. TTL is
1..300,000 milliseconds. Token CSPRNG collision retry is at most four; the
fifth collision returns `PRIVACY_ENTROPY` without a token.

Issuance requires a manifest allowlist and either an authenticated Host gesture
not older than five seconds or a separately signed deployment policy.

`DeploymentPrivacyPolicyV1` is RFC 8785 canonical JSON, at most 1 MiB and 4,096
rules. Its exact keys are `schema`, `policy_id`, `version`, `valid_from`,
`valid_until`, `process_executable_sha256`, `process_epoch`,
`purpose_registry_sha256`, `sink_registry_sha256`, `policy_root_epoch`,
`policy_root_manifest_sha256`, `privacy_bootstrap_jcs_sha256` and `rules`.
Rules are sorted by `(sink_id,purpose_id,subject_selector_sha256)` and
contain exactly those three fields plus `source_class`, `target_class`,
`required_capability` and `authorization_scope_sha256`. Duplicate selectors,
extra keys, validity over 24 hours, rollback or equal-version/different-digest
reject. Detached Ed25519 signs
`"tetra.privacy.deployment-policy.v1\0" || SHA256(JCS(policy))`.

`PrivacyPolicyRootManifestV1` is separately RFC 8785 canonical JSON with exact
keys `schema`, `bootstrap_epoch`, `bootstrap_jcs_sha256`, `root_epoch`,
`valid_from`, `valid_until`, `previous_digest` and `keys`. It is at most 64 KiB,
validity at most 366 days and contains 1..8 rows
sorted by lowercase 64-hex `key_id`; each row is `{key_id,ed25519_public_key,
not_before,not_after}`. An offline privacy root signs the domain-separated JCS
digest. Root epoch strictly increases, `previous_digest` binds rotation and an
equal epoch requires byte-identical JCS. This root is independent from Actor
cluster, release, installer and TLS roots.

The verifier key, rollback floor, dual-signature successor, root-owned paths
and two-slot publication are exactly TD-008-TB in
`docs/architecture/trust_bootstrap_v1.md`. There is no TOFU, environment/PEM
fallback or policy-manifest-supplied replacement root. Bootstrap rotation
requires privileged provisioning and a fresh process epoch in v1.

For a Host gesture, `authorization_digest` is SHA-256 of
`"tetra.privacy.host-gesture.v1\0" || connection_epoch_u64be ||
request_id_u64be || gesture_sequence_u64be || subject_id_16 ||
sink_id_u32be || purpose_id_u32be || monotonic_time_u64be`. For a deployment
policy it is SHA-256 of `"tetra.privacy.deployment-rule.v1\0" ||
policy_jcs_sha256 || rule_index_u32be || subject_id_16 || process_epoch_16`.
No other preimage or self-asserted authorization is accepted.

Atomic consume is:

1. Reserve one audit queue credit.
2. Under the shard lock validate token, subject, classes, purpose, sink,
   process/policy epochs, registry digests, authorization and expiry.
3. Acquire-load the global policy epoch.
4. CAS the exact state from ISSUED to CONSUMED with `acq_rel`; this is the
   linearization point.
5. Acquire-load policy epoch again; a change denies the sink without reuse.
6. Release-publish a redacted audit event.
7. Invoke the sink exactly once.

A sink failure never restores a token. Revocation release-increments a
nonwrapping policy epoch before CASing ISSUED to REVOKED. Expiry CASes ISSUED
to EXPIRED. Shutdown revokes all issued tokens. Audit unavailability denies
before consume.

A token cannot bypass a missing purpose, capability, OS permission, TLS,
RemoteCopySafe, serializer/schema or sink prohibition. Credential data is not
declassified into a generic sink; authentication and signing are distinct
capability-gated sinks.

## 10. Actor transport security

Actor transport is TLS 1.3 with Ed25519 certificates and exact ALPN
`tetra-actor-v1`. Plaintext, TLS 1.2 or older, 0-RTT, resumption tickets and
fallback are forbidden. Each leaf has exactly one URI SAN:

```text
spiffe://tetra/cluster/<canonical-lowercase-uuidv4>/node/<canonical-u32>
```

DNS, IP and additional URI SANs reject. HELLO identity must equal the SAN and a
signed membership snapshot. Roots/intermediates/leaves use path-length 1/0;
root lifetime is at most ten years, intermediate 30 days and non-CA dual-use
client/server leaves 24 hours with five-minute skew.

`ClusterAuthorityManifestV1` is RFC 8785 canonical JSON, at most 64 KiB, with
exact keys `schema`, `cluster_uuid`, `bootstrap_epoch`,
`bootstrap_jcs_sha256`, `authority_epoch`, `valid_from`, `valid_until`,
`previous_digest`, `tls_root_cert_sha256`, `tls_root_spki_sha256`,
`tls_intermediate_spki_sha256`,
`membership_key_id`, `membership_ed25519_public_key`, `revocation_key_id` and
`revocation_ed25519_public_key`. The offline cluster root signs
`"tetra.actor.cluster-authority.v1\0" || SHA256(JCS(manifest))`. Authority epoch
strictly increases, validity is at most 366 days and rotation binds the exact
prior digest. TLS, membership and revocation keys are distinct; equal key IDs,
bytes or epochs reject.

Cluster offline-root verification, the distinct TLS Root CA, persistent
rollback state and `NodeTLSCredentialBundleV1` are frozen by TD-008-TB. Before
readiness the Node Agent verifies the sealed credential bundle, exact chain to
the bootstrap TLS root, intermediate SPKI, leaf SPKI/SAN/membership and
seed-derived public key. It installs only `OpaqueLockedEd25519SignerV1`; private
bytes never enter argv, environment, path, log, report or a generic key API.
`mlock`, `MADV_DONTDUMP`, `MADV_WIPEONFORK` and `RLIMIT_CORE=0` are mandatory.
The accepted trace receipt must already prove kernel-owned dumpable zero; the
process never changes it. V1 leaf rotation drains and starts a fresh
strictly newer node epoch; no dual-live hot key swap exists.

`MembershipSnapshotV1` has exact JCS keys `schema`, `cluster_uuid`, `version`,
`valid_from`, `valid_until`, `authority_epoch`, `key_id` and `members`. It is at
most 1 MiB/10,000 members, valid at most 24 hours and sorted by numeric
`node_id`. A member row has exactly `node_id`, `node_epoch`, `spiffe_uri`,
`leaf_spki_sha256`, `capability_digest` and `status`; status is ACTIVE or
DRAINING. Detached signature preimage is
`"tetra.actor.membership.v1\0" || SHA256(JCS(snapshot))`.

`RevocationSnapshotV1` has the same envelope keys except `members` is replaced
by `entries`, sorted by `(node_id,node_epoch,reason)`. Each row has exactly
`node_id`, `node_epoch`, `leaf_spki_sha256`, `reason` and `revoked_at`; reason is
KEY_COMPROMISE 1, NODE_RETIRED 2 or POLICY 3. Detached signature preimage is
`"tetra.actor.revocation.v1\0" || SHA256(JCS(snapshot))`. Membership and
revocation versions are independent strictly increasing nonwrapping u64 values.
Equal version is accepted only with byte-identical JCS and signature.

Revocation uses the exact schema and detached Ed25519 signature above, at most
1 MiB and 10,000 entries, with at most 24-hour validity. An expired last-good
membership, revocation or authority manifest makes readiness false and closes
all sessions. A verified newer snapshot is release-published and acquire-read.
Recheck occurs at least every 60 seconds and at each HELLO. Revocation closes
the matching generation and emits one `NODE_DOWN` per epoch.

## 11. Stable failure codes

| Code | Name | Code | Name |
| ---: | --- | ---: | --- |
| `0x5101` | `IPC_PATH_INVALID` | `0x5201` | `PRIVACY_CLASS_DENIED` |
| `0x5102` | `IPC_PEER_CREDENTIAL` | `0x5202` | `PRIVACY_PURPOSE_DENIED` |
| `0x5103` | `IPC_PID_REUSED` | `0x5203` | `PRIVACY_PROVENANCE_UNKNOWN` |
| `0x5104` | `IPC_TICKET_UNKNOWN` | `0x5204` | `PRIVACY_TOKEN_UNKNOWN` |
| `0x5105` | `IPC_TRANSCRIPT_MISMATCH` | `0x5205` | `PRIVACY_TOKEN_EXPIRED` |
| `0x5106` | `IPC_BAD_MAC` | `0x5206` | `PRIVACY_TOKEN_REVOKED` |
| `0x5107` | `IPC_REPLAY` | `0x5207` | `PRIVACY_TOKEN_CONSUMED` |
| `0x5108` | `IPC_OUT_OF_ORDER` | `0x5208` | `PRIVACY_TOKEN_BINDING` |
| `0x5109` | `IPC_SIZE_LIMIT` | `0x5209` | `PRIVACY_POLICY_EPOCH` |
| `0x510a` | `IPC_SCHEMA_MISMATCH` | `0x520a` | `PRIVACY_TOKEN_LIMIT` |
| `0x510b` | `IPC_DEADLINE` | `0x520b` | `PRIVACY_ENTROPY` |
| `0x510c` | `IPC_RESOURCE_LIMIT` | `0x520c` | `PRIVACY_SINK_DENIED` |
| `0x510d` | `IPC_FD_INVALID` | `0x520d` | `PRIVACY_REGISTRY_MISMATCH` |
| `0x510e` | `IPC_CLOSED` | `0x520e` | `PRIVACY_PROVENANCE_LIMIT` |
| `0x5301` | `TRANSPORT_CA_INVALID` | `0x520f` | `PRIVACY_AUDIT_UNAVAILABLE` |
| `0x5302` | `TRANSPORT_SAN_INVALID` | `0x5306` | `TRANSPORT_REVOCATION_ROLLBACK` |
| `0x5303` | `TRANSPORT_NODE_IDENTITY` | `0x5307` | `TRANSPORT_REVOCATION_EXPIRED` |
| `0x5304` | `TRANSPORT_PROTOCOL_DIGEST` | `0x5308` | `TRANSPORT_SESSION_REVOKED` |
| `0x5305` | `TRANSPORT_REVOCATION_SIGNATURE` | `0x5309` | `TRANSPORT_TLS_PROFILE` |

An unauthenticated IPC failure silently closes. An authenticated peer receives
only a coarse redacted code. Exact details enter the bounded local redacted
audit and never a peer response or ordinary log.

## 12. Migration and compatibility boundary

Implementation order is: materialize registries and schemas; replace Surface
preallocation/path handling; add common authenticated IPC; implement lattice
summaries and token broker; bind Actor state/wire privacy; enforce mTLS and
revocation; then run combined security and evidence campaigns.

The legacy 48-byte Surface message, pathname unlink, peer-PID-only check,
sentinel token, boolean-only taint, 60-byte/FNV Actor frame and plaintext broker
cannot enter a production binary. A version adapter may inspect historical
diagnostic bytes offline but never translate them into an authenticated v1
connection or promotable evidence.

Any privacy propagation, IPC transcript/layout, issuer, purpose/sink registry,
Actor wire/TLS, Surface Host, evidence producer or validator change invalidates
the affected artifact and every causal descendant. Compatibility requires a
successor decision, new digests, migration proof and all negative campaigns.

Change control: replace this record only with a versioned successor that binds
new source digests, compatibility and migration rules, negative tests, evidence
invalidation and two independent swarm reviewer IDs.

## 13. Verification and negative tests

Required byte-golden tests cover every layout, endian, reserved byte, digest
and enum. IPC tests prove one destructive receive, a production scan with no
`MSG_PEEK`, exact length, truncated or extra data, ancillary substitution,
wrong UID/GID/PID/starttime/executable,
PID reuse, ticket expiry, transcript mutation, MAC failure, replay, ordering,
sequence exhaustion, deadline, credit cap and shutdown race. They separately
mutate client-hello/challenge/finish header, payload, tag, epoch and sequence;
race two clients for one ticket; retain a writable frame mapping; omit
`F_SEAL_WRITE`; substitute BGRA stride/content/privacy digest and replay a
consumed launcher ticket.

Ancillary tests send 0, 1, 2, 3 and 253 rights through every profile and prove
the process fd count returns to baseline after each rejection. They cover
missing/duplicate credentials, malformed cmsg length/alignment, `MSG_TRUNC`,
`MSG_CTRUNC`, `HAS_FD` mismatch, wrong op/subtype, unsealed memfd, queue/byte/fd
credit cap+1, EAGAIN/EOF/HUP and cancellation/shutdown on both sides of syscall
claim. Surface tests prove one send, no fd-send rearm, exact success, definite
failure, uncertain short, ACK loss and pidfd-reap-delayed cleanup.

Privacy tests cover explicit and implicit flows through containers, callbacks,
closures, globals, Actor state, async results and indirect dispatch. They cover
purpose intersection, provenance fanout/depth/space caps, registry drift,
remote Credential rejection and RemoteCopySafe substitution.

Token tests cover collision budget, wrong subject/class/purpose/sink/process or
policy epoch, expiry, double consume, consume/revoke race at each atomic step,
audit exhaustion, sink failure, shutdown revoke and attempted transfer through
Actor, FFI, fork, exec or serialization.

Transport tests cover wrong CA, path length, key algorithm, SAN count/text,
membership mismatch, ALPN, downgrade, 0-RTT/resumption, revocation signature,
rollback, equal-version mutation, expiry and one-notification generation.
They also substitute cluster authority/member/revocation key IDs, reuse a
rotated key, mutate equal-version JCS, reorder/duplicate rows and cross-sign one
domain with another domain's key. Policy tests cover root rollback/rotation,
extra/missing sink rows, policy signature/validity/process mismatch, ambiguous
provenance preimage and any production reference to test-fixture issuer/sink.

TD-008-TB tests additionally cover missing/wrong-owner/symlink bootstrap,
either torn state slot, persisted-floor rollback, state-ahead crash recovery,
root/SPKI/domain substitution, skipped epoch, missing dual signature,
credential section overlap/padding/trailing bytes, seed/leaf mismatch, failed
custody syscall, sender-retained fd, secret scans and zeroization on every
graceful/error exit. Crash-time zeroization remains a nonclaim.

Release/installer separation tests attempt caller-to-callee permission
elevation, `secrets:inherit`, simultaneous credential profiles, AWS evidence
role use on publication prefixes, main-App use on the tap, GHCR token use on
repository settings, Sigstore token reuse at AWS, candidate-supplied installer
root, same-channel checksum trust and one root substituted for another. Every
case fails before a credentialed side effect.

Terminal-seal capture tests reject REQUIRED/DISABLED substitution, descriptor
reuse, writable memfd mapping, missing or extra seals, controller death,
external or repeated stop, extra task, pid/start/executable drift, continued
execution before capture, read/map/hash drift, raw-address publication and a
clean exit without the exact stopped-process proof. A live maps snapshot is
also tested not to authorize `NO_WRITABLE_ALIAS` without the same-commit RTM,
closed syscall-callsite and seccomp/process-creation evidence.

Evidence requires distinct producer, domain validator and seal verifier. The
domain validator recomputes verdicts from read-only raw bytes without seeing
the producer verdict. A stale report after any listed invalidation rejects.

## 14. Residual risks and nonclaims

Kernel/root/ptrace compromise, microarchitectural side channels, traffic
analysis, vulnerabilities in native decoders, crash-time zeroization outside
owned locked pages and a formal noninterference proof remain nonclaims. Access
to real credential material is an external gate; its technical format,
validation and custody are decided by TD-008-TB and are not delegated to the
implementation agent.

The selected design is `DECIDED`. The other three alternatives are `REJECTED`.

## 15. Security-authority projection

This projection owns cross-subsystem privacy, credential, local-IPC and
evidence-sensitivity policy. Runtime topology and product images remain with
their consumers.

<!-- BEGIN SECURITY_PRIVACY_AUTHORITY_V1 -->
```text
schema=tetra.security.privacy-authority.v1
decision=TD-008-SP1
implementation_owner=V1-101
threat_model=FAIL_CLOSED_LOCAL_HOST_AND_NETWORK_BOUNDARIES
secrets=NO_LOG_NO_REPORT_NO_ENV_NO_ARGV
credentials=MINIMUM_ROLE_SCOPED_NONEXPORTABLE_CUSTODY
local_ipc=AUTHENTICATED_SEQPACKET_EXACT_CREDENTIALS_AND_CMSG
capability_transfer=ONE_SEND_TYPED_OWNERSHIP_NO_PEEK
surface_privacy=NO_AMBIENT_SESSION_BUS_PORTAL_PATH_OR_HIDDEN_LOG
actor_privacy=AUTHENTICATED_NODE_AND_CAPABILITY_SCOPED_REMOTE_DATA
kernel_policy=NO_SECOND_THREAD_TLS_OR_LIFECYCLE_OWNER
raw_evidence=PRIVATE_IMMUTABLE_SENSITIVITY_LABELLED
public_evidence=REDACTED_NO_ADDRESS_TID_PAGE_OR_SECRET
redaction=SEPARATE_DOWNSTREAM_PROJECTION_NOT_IN_PLACE
dirty_promotion=FORBIDDEN
historical_report_reuse=FORBIDDEN
```
<!-- END SECURITY_PRIVACY_AUTHORITY_V1 -->

The exact inner UTF-8/LF bytes with one final LF form this projection.
