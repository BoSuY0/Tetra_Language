# Tetra v1 Security Review

Status: V1-101 design and contract review for the frozen TD-008-SP1 security
and privacy architecture.

The findings below record the V1-101 baseline. They do not represent a release
signoff, penetration test, or certification.

## Phase 5 regression evidence

The Linux x64 runtime addresses the four reported failure modes:

- `SEC-001`: the broker rejects plaintext and untrusted clients. TLS 1.3
  authenticates the client, binds its node ID to the certificate, and applies
  the configured revocation list. See `TestBrokerRequiresMutualTLS` and
  `TestBrokerBindsRegistrationToCertificate`.
- `SEC-002`: both Surface readers reject excess payload length before
  allocation. See `TestProtocolRejectsPayloadLengthAboveLimit`.
- `SEC-003`: the compiled privacy gate uses Linux randomness and consumes a
  scoped grant at most once. See `TestLinuxX64PrivacyRuntimeConsumesBrokerGrantOnce`.
- `SEC-004`: the Linux actor and Surface adapters use Unix sequence packets
  with peer credential checks. See `TestSurfaceHostSocketRequiresPacketRecordsAndMatchingPeer`
  and `TestBrokerLauncherSeqpacketRequiresKernelCredentials`.

These checks cover the runtime paths above. They do not certify the full TD-008-SP1
deployment, key management, local IPC profile inventory, or audit storage.

## Executive summary

TD-008-SP1 defines the direct v1 path: bounded authenticated Unix
`SOCK_SEQPACKET` for local IPC, compile-time information-flow checks plus a
one-shot runtime privacy broker, and TLS 1.3 mutual authentication for actor
transport. V1-101 materializes that path as strict machine-readable contracts
and an independent validator.

At V1-101 the runtime remained incompatible with that path in three important
places. The actor broker is an unauthenticated loopback TCP prototype, the
surface protocol allocates peer-declared payload lengths before applying a
profile cap, and `core.consent_token` lowers to a constant sentinel rather than
an affine broker-issued authorization record. These are implementation
blockers, not accepted v1 fallbacks.

## Critical findings

### SEC-001 — Actor identity is self-asserted on plaintext TCP

- Severity: Critical if the prototype is exposed or treated as production
  actor transport.
- Owner: Node Agent actor-transport implementation.
- Location: `cli/internal/actornet/broker.go:58-75`,
  `cli/internal/actornet/broker.go:162-203`.
- Evidence: `NewBroker` listens with `net.Listen("tcp", ...)`; `handleConn`
  registers the node identifier supplied by the first `FrameHello`. There is
  no TLS peer certificate, cluster membership proof, revocation check, or
  transcript-bound identity in this path.
- Impact: a process able to reach the listener can claim another node
  identifier, receive traffic intended for it, inject frames, or force
  disconnects. Loopback binding narrows reachability but does not authenticate
  local processes.
- Required remediation: replace this production path with the exact
  `tetra-actor-v1` TLS 1.3 mTLS profile, authority manifest, membership
  certificate, revocation snapshot, node-ID binding, epoch, sequence, and
  readiness rules defined by TD-008-SP1. The prototype must remain explicitly
  non-production until those controls and their negative tests are integrated.

## High-priority findings

### SEC-002 — Surface payload allocation is controlled by peer length

- Severity: High.
- Owner: Execution Kernel reactor and Surface Host protocol.
- Location: `tools/internal/surfacehost/protocol.go:90-113`,
  `tools/internal/surfacehost/protocol.go:137-161`.
- Evidence: both readers decode `payloadLen` and pass it directly to
  `make([]byte, payloadLen)` before an operation-specific packet profile is
  selected or a fixed receive buffer is used.
- Impact: a malformed or compromised peer can cause excessive allocation or
  process termination before semantic validation.
- Required remediation: receive one complete record into the fixed
  socket-selected staging buffer, reject `MSG_TRUNC`/`MSG_CTRUNC`, validate the
  fixed header, then enforce the frozen operation-to-profile and payload caps.
  Packet bytes must never select staging or ancillary capacity.

### SEC-003 — Consent tokens are constant sentinels

- Severity: High.
- Owner: compiler lowering and `PrivacyPolicyDomainV1`.
- Location: `compiler/internal/lower/lower_expressions.go:3355-3368`.
- Evidence: `core.consent_token` emits `consentTokenRuntimeSentinel` without
  obtaining a token from a privacy broker or binding it to data, purpose,
  sink, actor, policy epoch, expiry, limits, or nonce.
- Impact: the value cannot establish informed consent, one-shot consumption,
  revocation, replay resistance, or an auditable authorization decision.
- Required remediation: lower consent acquisition and sink use to the frozen
  256-byte affine token ABI and broker state machine. Reject unknown, expired,
  revoked, consumed, wrong-binding, wrong-epoch, over-limit, and unauditable
  operations with the TD-008-SP1 failure codes.

### SEC-004 — Local IPC consumers do not yet share the frozen physical ABI

- Severity: High.
- Owner: Execution Kernel local-IPC implementation.
- Location: current surface and actor prototype paths named above.
- Evidence: the branch contains stream-oriented framing and independently
  sized payload allocation; it does not yet expose the common packet profiles,
  ancillary profiles, launcher tickets, transcript MAC, exact sequence state,
  or affine received-FD guard specified by TD-008-SP1.
- Impact: individual consumers can diverge on framing, credentials, descriptor
  ownership, truncation, replay, and resource accounting.
- Required remediation: integrate
  `docs/contracts/security/local-ipc-physical-abi.v1.json` as the single
  physical ABI authority for launcher, surface, privacy, and local actor
  transports. The receiver must use exactly one destructive
  `recvmsg(MSG_DONTWAIT|MSG_CMSG_CLOEXEC)`, immediately own every delivered
  right, and return the process FD count to baseline on all outcomes.

## Verified controls

The following controls are verified at the V1-101 contract/validator boundary,
not claimed as complete runtime integration:

- The local IPC contract fixes six packet profiles, five ancillary profiles,
  16 IPC operations, explicit resource limits, and failure codes
  `0x5101..0x510e`.
- The privacy contracts fix purpose IDs `0..23`, sink IDs `1..24`, provenance
  schema limits, the 256-byte token layout, one-shot/revocation semantics, and
  failure codes `0x5201..0x520f`.
- The actor transport contract fixes TLS 1.3 mTLS, ALPN `tetra-actor-v1`,
  authority/membership/revocation separation, readiness closure, and failure
  codes `0x5301..0x5309`.
- The validator strict-decodes every contract, checks exact TD-008-SP1 values
  and semantic digests, and rejects unknown JSON fields.
- Linux `SCM_RIGHTS` probes exercise 0, 1, 2, 3, and 253 rights against each
  receive ancillary profile and require the process FD count to return to its
  pre-receive baseline.
- Receive-outcome probes exercise `EAGAIN`, `MSG_TRUNC`, and EOF. Deterministic
  negatives cover operation 6/7 substitution, replay, wrong peer, token
  double-consume, revocation, implicit flow, and resource cap plus one.
- Source scanning rejects packet-selected receive primitives forbidden by
  TD-008-SP1 in the declared V1-101 migration surfaces.

## Validation boundary

V1-101 proves that the frozen security/privacy model has complete, mutually
linked contracts and executable negative probes. It does not prove that every
runtime consumer has migrated to those contracts. Runtime replacement,
cross-component integration, hostile syscall campaigns, and external evidence
remain owned by their downstream roadmap tasks.

The validator report is local diagnostic output until the release evidence
phase creates and independently verifies the canonical
`reports/v1_0/quality/security-model.json`. A local `passed` field, file
presence, or named reviewer string is not release approval.

## Residual risks at V1-101

- SEC-001 through SEC-004 remain open until the production runtime paths are
  replaced and exercised end to end.
- Local credential checks depend on launcher ticket lifecycle, PID start-time
  binding, filesystem ownership/mode, and fresh process state being implemented
  exactly as specified.
- Descriptor safety still requires every real consumer to install ownership
  immediately after `recvmsg`; contract probes cannot prove ownership in code
  that has not yet been migrated.
- Privacy audit durability and fail-closed behavior require the production
  privacy broker and append-only audit storage; V1-101 only fixes their ABI and
  rejection rules.
- Actor security still depends on protected offline/root keys, distinct online
  membership and revocation keys, monotonic snapshots, trustworthy time, and
  prompt session closure when readiness expires.
- Deployment ownership for key rotation, incident response, and audit
  retention is not established by this repository-local design review.
- No claim is made for Windows, macOS, WASI, or browser parity; the frozen
  physical local IPC ABI is Linux x86-64.

## V1-101 review conclusion

The V1-101 model directly represents TD-008-SP1 and rejects the known unsafe
substitutions at its contract boundary. The current runtime is not yet
security/privacy-v1 complete because SEC-001 through SEC-004 require downstream
implementation and end-to-end evidence.
