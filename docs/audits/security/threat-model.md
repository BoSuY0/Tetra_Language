# Tetra v1 Threat Model

Status: V1-101 implementation model bound to `TD-008-SP1`.

This document describes the selected v1 security architecture. It does not
claim that every runtime path already implements that architecture.

## Executive summary

Tetra v1 crosses three high-risk boundaries: authenticated descriptor transfer
over local Unix sockets, privacy-labelled data entering capability-gated sinks,
and remote Actor traffic entering a node through mutual TLS. The highest-risk
abuse paths are descriptor leakage or authority substitution, privacy-label
laundering, token replay, and remote-node identity or revocation bypass. The
selected controls are fixed-size destructive `recvmsg`, affine descriptor
ownership, digest-bound privacy registries, linearizable one-shot tokens, and
TLS 1.3 mTLS with signed membership and revocation.

## Scope and assumptions

In scope:

- `cli/internal/actornet` as the current Actor network prototype;
- `compiler/tests/safety` and the compiler privacy checks they exercise;
- local IPC, Surface data transfer, privacy provenance, token consumption,
  Actor transport, installer/release trust separation, and evidence redaction
  defined by `docs/architecture/security_privacy_v1.md`;
- the V1-101 contracts under `docs/contracts/security`.

Out of scope:

- kernel, root or ptrace compromise;
- microarchitectural side channels and traffic analysis;
- external credential custody, legal authorization, penetration testing, and
  release signoff;
- a formal noninterference proof or proof of vulnerability absence.

Material assumptions:

- production local IPC is Linux x86-64 `AF_UNIX SOCK_SEQPACKET`; packet bytes
  never select staging or ancillary capacity;
- remote Actor deployment may cross an untrusted network, so peer identity
  requires TLS 1.3 mTLS, exact SPIFFE SAN, membership, and revocation;
- the current loopback TCP Actor broker is a prototype and cannot enter a v1
  production image;
- compiler-generated privacy summaries are developer-controlled artifacts, but
  source programs and runtime ingress values are attacker-controlled;
- raw evidence remains mode-0600 inside a fresh mode-0700 directory and reaches
  public artifacts only through a separate redaction projection.

Open questions that can change risk ranking:

- the concrete production exposure and tenant model of the future Node Agent;
- the operational response time for cluster and privacy-root compromise;
- the sandbox and native-decoder isolation profile used by release candidates.

These deployment questions do not change the frozen fail-closed ABI or registry
requirements.

## System model

### Primary components

- Compiler: checks effects and privacy flow, emits digest-bound summaries and
  purpose/sink references.
- Execution Kernel: owns local IPC state, the one reactor, descriptor queues,
  and `PrivacyPolicyDomainV1` entry execution.
- Surface Host: separate local process that receives authenticated control,
  text, accessibility, IME, and sealed frame data.
- Launcher: creates short-lived tickets and performs pre-READY authority or
  credential adoption.
- Node Agent: terminates Actor mTLS, validates membership/revocation, and
  applies remote privacy envelopes before allocation.
- Evidence controller and validator: preserve private raw evidence and emit a
  separately validated redacted projection.
- Installer verifier: uses a root independently pinned from candidate release
  content.

### Data flows and trust boundaries

- Tetra source → Compiler: source and manifests cross a parser/semantic
  boundary; effects, opaque capability types, privacy clauses, and digest-bound
  summaries validate before code generation.
- Compiler artifacts → Runtime: privacy descriptors, purpose/sink identities,
  and provenance cross through `.t4i`, `.tobj`, and runtime objects; registry
  mismatch fails before value or sink access.
- Surface Host or Launcher → Execution Kernel: packets, credentials, and typed
  descriptors cross `AF_UNIX SOCK_SEQPACKET`; fixed profiles, one destructive
  receive, `SCM_CREDENTIALS`, peer binding, MAC, epoch, sequence, and credits
  validate in order.
- Runtime → Surface Host: sealed frame memfd plus a hash-bound descriptor cross
  through one `sendmsg`; the Host revalidates seals, size, content, and privacy
  digest before read-only mapping and presentation.
- Gesture or deployment policy → Sink: opaque token ID crosses an in-process
  policy boundary; subject, class, purpose, sink, process, epochs, registry
  digests, authorization, expiry, and audit credit validate before one CAS.
- Remote Actor node → Node Agent: Actor frames and privacy envelope cross TLS
  1.3 mTLS; chain, SAN, membership, revocation, frame digest, registry version,
  and local purpose intersection validate before mailbox allocation.
- Raw capture → Public evidence: address-bearing raw data crosses a private
  filesystem boundary into a separate redaction projection; same-attempt
  receipts, clean exit, independent domain verdict, and field allowlists apply.
- Candidate archive → Installer: metadata crosses a signature boundary; the
  candidate may reference but cannot replace the independently pinned installer
  policy.

#### Diagram

```mermaid
flowchart LR
  U["Untrusted source"] --> C["Compiler"]
  C --> R["Execution Kernel"]
  H["Surface Host"] --> R
  L["Launcher"] --> R
  R --> H
  P["Privacy policy"] --> R
  N["Remote Actor node"] --> A["Node Agent"]
  A --> R
  R --> E["Private evidence"]
  E --> V["Independent validator"]
  V --> O["Redacted projection"]
  D["Release candidate"] --> I["Installer verifier"]
```

## Assets and security objectives

| Asset | Why it matters | Security objective (C/I/A) |
| --- | --- | --- |
| Local IPC authority | A leaked or substituted descriptor can cross process authority boundaries. | C/I/A |
| Privacy descriptors and registries | Incorrect class, purpose, or provenance permits unauthorized data flow. | C/I |
| Consent tokens and audit state | Replay or rebinding can declassify data without valid authorization. | C/I/A |
| Actor node identity and revocation | A forged or stale identity can inject remote Actor state or messages. | C/I/A |
| Surface frames and text | Frames, clipboard, IME, and accessibility may carry sensitive user data. | C/I/A |
| Raw release evidence | Raw pages, addresses, TIDs, and logs can expose secrets or falsify promotion. | C/I |
| Installer trust root | Candidate-controlled trust would permit arbitrary installation artifacts. | I |

## Attacker model

### Capabilities

- Submit Tetra source and values reaching parser, semantic, privacy, and Actor
  serialization paths.
- Operate a same-UID local process that can race or send malformed Unix-domain
  packets when it reaches a socket endpoint.
- Send malformed Actor frames, certificates, HELLO identities, membership or
  revocation material over a reachable Node Agent connection.
- Replay stale packets, tokens, epochs, snapshots, evidence, and candidate
  metadata.
- Exhaust bounded connection, queue, descriptor, token, provenance, and audit
  capacities.

### Non-capabilities

- Cannot modify the trusted compiler/runtime executable, accepted registry
  bytes, offline roots, or locked process memory without a separate compromise.
- Cannot replace the kernel, obtain root/ptrace authority, or read another
  process solely because it can send a protocol packet.
- Cannot mint legal authorization, external credentials, a human review, or
  release evidence from this implementation model.

## Entry points and attack surfaces

| Surface | How reached | Trust boundary | Notes | Evidence |
| --- | --- | --- | --- | --- |
| Actor broker prototype | TCP connection and `FrameHello` | Remote/local peer → broker | Current HELLO trusts `SourceNodeID`; production use is forbidden. | `cli/internal/actornet/broker.go:58`, `cli/internal/actornet/broker.go:178` |
| Surface protocol decoder | Local stream request/response | Surface Host → runtime | Current decoder allocates from `payloadLen` before a v1 fixed cap. | `tools/internal/surfacehost/protocol.go:90`, `tools/internal/surfacehost/protocol.go:137` |
| Compiler consent lowering | `core.consent_token()` and secret operations | Source → generated runtime behavior | Current lowering emits a sentinel; V1 requires broker consume. | `compiler/internal/lower/lower_expressions.go:3355` |
| Safety checker | Source privacy/effect clauses | Source → compiler semantics | Existing tests cover explicit and implicit sink restrictions. | `compiler/tests/safety/effects/effects_test.go` |
| Local IPC receiver | Unix seqpacket record and ancillary data | Local peer → Kernel | V1 fixes receive flags, capacities, ordering, and close-once ownership. | `docs/contracts/security/local-ipc-physical-abi.v1.json` |
| Privacy token broker | Gesture or signed policy issuance and sink consume | Authorization → sink | Opaque, move-only, one-shot, process- and policy-bound. | `docs/contracts/security/privacy-token-abi.v1.json` |
| Actor mTLS receiver | TLS connection and Actor frame | Remote node → Node Agent | Exact SAN, membership, revocation, ALPN, and privacy envelope. | `docs/contracts/security/actor-transport-security.v1.json` |
| Evidence projection | Private run directory | Raw capture → public report | Redaction is a separate downstream projection. | `docs/architecture/security_privacy_v1.md:143` |

## Top abuse paths

1. A local peer attaches 253 rights → a receiver sizes ancillary storage from
   the packet → descriptors install before validation → descriptor-table
   exhaustion or authority confusion. Fixed profiles, kernel truncation, and
   `ReceivedFdGuardV1` close every installed right.
2. A peer labels operation 7 as operation 6 → a transient credential fd enters
   the authority registry → post-READY privilege expansion. Exact operation
   policy and guarded adoption reject the substitution.
3. An indirect call lacks a privacy summary → sensitive data appears Public →
   a generic sink accepts it. Missing summaries become Credential with empty
   purposes and `UNKNOWN_DISPATCH`.
4. Two callers race one consent token → both invoke a sink. The exact
   ISSUED-to-CONSUMED CAS is the single linearization point; audit capacity is
   reserved first.
5. Revocation races token consume → stale policy permits a sink. The consumer
   acquire-loads policy epoch before and after CAS and never restores a token.
6. A TLS peer presents a valid chain with another node's SAN or stale
   membership → HELLO self-asserts authority. Exact SAN, SPKI, membership,
   epoch, and revocation must agree before application data.
7. A remote frame shifts or omits its 80-byte privacy envelope → decoded value
   bypasses purpose intersection. Whole-composite digest and envelope validate
   before mailbox or decoded-value allocation.
8. Raw pages or addresses enter a public evidence envelope → sensitive runtime
   state leaks and invalid promotion appears trustworthy. Separate projection
   and independent validation reject raw fields.

## Threat model table

| Threat ID | Threat source | Prerequisites | Threat action | Impact | Impacted assets | Existing controls (evidence) | Gaps | Recommended mitigations | Detection ideas | Likelihood | Impact severity | Priority |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| TM-001 | Same-UID local peer | Reachable Unix socket | Send malformed credentials or 0/1/2/3/253 rights to leak or install authority. | FD exhaustion or privilege confusion | Local IPC authority | Fixed ancillary profiles and affine guard (`local-ipc-physical-abi.v1.json`) | Runtime migration is incomplete. | Implement one destructive receive and keep the leak matrix in CI. | Count open FDs and emit redacted `IPC_FD_INVALID`. | high | high | critical |
| TM-002 | Local Surface peer | Authenticated session or stolen ticket | Replay or substitute a sealed frame descriptor. | Stale or unauthorized pixels presented | Surface data, privacy labels | MAC, epoch, sequence, content/privacy digests, seals (`security_privacy_v1.md:351`) | Current legacy decoder remains incompatible. | Remove legacy production path; validate before allocation or mapping. | Audit replay and seal failures by coarse code. | medium | high | high |
| TM-003 | Malicious source or dynamic ingress | Missing/stale summary or unmodelled implicit flow | Launder sensitive data to weaker class or broader purposes. | Confidentiality violation | Privacy labels, Surface/Actor data | Checker tests and closed provenance schema | Formal noninterference is not claimed. | Bind summaries in every object and add callback/async/global/Actor-state vectors. | Registry-drift and unknown-dispatch counters. | medium | high | high |
| TM-004 | Local code with a token ID | Token race, stale epoch, or binding substitution | Consume twice or rebind token to another sink/subject/process. | Unauthorized declassification | Consent tokens, protected data | One-shot CAS and policy-epoch recheck (`privacy-token-abi.v1.json`) | Broker runtime is not yet integrated. | Keep token opaque, non-Sendable, and audit-before-consume. | Count consumed/revoked/expired failures without token bytes. | medium | high | high |
| TM-005 | Remote Actor peer | Reachable Node Agent | Substitute CA, SAN, membership, epoch, SPKI, or revocation state. | Remote impersonation and message injection | Actor identity and runtime state | TLS 1.3 mTLS and signed snapshots (`actor-transport-security.v1.json`) | Current broker is plaintext loopback TCP. | Block production packaging until the mTLS path replaces it. | Alert on rollback, expiry, wrong SAN, and one `NODE_DOWN` per epoch. | medium | high | high |
| TM-006 | Authenticated remote Actor peer | Valid transport identity | Omit or mutate privacy envelope or exceed decoded limits. | Privacy bypass or bounded DoS | Privacy labels, Actor state | Composite digest, 80-byte envelope, purpose intersection | Authenticated peers can still consume bounded capacity. | Reserve declared maxima only after policy validation; enforce per-peer quotas. | Track coarse schema/limit failures per authenticated node. | medium | high | high |
| TM-007 | Capture or publishing process | Access to private raw run | Publish raw addresses/pages or reuse stale evidence. | Secret exposure or false promotion | Raw and public evidence | Separate redaction and independent domain verdict (`security_privacy_v1.md:143`) | Root/kernel compromise remains out of scope. | Maintain strict allowlist projection and same-attempt parent validation. | Scan public artifacts for raw-address and secret patterns. | low | high | medium |
| TM-008 | Candidate archive or credentialed workflow | Installer/publication access | Substitute trust root or reuse one credential domain in another. | Supply-chain compromise | Installer root, release evidence | Non-substitutable roots and credential profiles (`security_privacy_v1.md:125`) | External custody is not local evidence. | Keep roots externally pinned and one credential profile per process. | Record denied cross-domain key IDs and permission escalation attempts. | low | high | medium |

## Criticality calibration

- Critical: a reachable path can install unintended OS authority, execute code,
  or impersonate a node before authentication. Examples: SCM_RIGHTS escape,
  production exposure of the self-asserted plaintext broker.
- High: a realistic peer can disclose Secret/Credential data, bypass one-shot
  declassification, or inject authenticated Actor state. Examples: missing
  implicit-flow propagation, token double-consume, revocation rollback.
- Medium: strong preconditions remain but integrity or confidentiality impact
  is substantial. Examples: private evidence exposure requiring run-directory
  access, candidate root substitution blocked by external pinning.
- Low: low-sensitivity disclosure or noisy bounded denial of service with no
  authority gain. Examples: authenticated peer reaches a per-session queue cap,
  redacted diagnostic code enumeration.

## Focus paths for security review

| Path | Why it matters | Related Threat IDs |
| --- | --- | --- |
| `cli/internal/actornet/broker.go` | Current plaintext, self-asserted Actor identity must not reach production. | TM-005, TM-006 |
| `compiler/actorwire/frame.go` | Defines remote frame parsing and digest boundary. | TM-005, TM-006 |
| `tools/internal/surfacehost/protocol.go` | Current payload allocation occurs before the v1 cap. | TM-001, TM-002 |
| `tools/internal/surfacehost/listener.go` | Owns local pathname and peer boundary. | TM-001, TM-002 |
| `compiler/internal/semantics/semantics_checker.go` | Propagates explicit and implicit privacy restrictions. | TM-003, TM-004 |
| `compiler/internal/lower/lower_expressions.go` | Current consent sentinel is an incompatible production path. | TM-004 |
| `compiler/tests/safety` | Holds source-level privacy and implicit-flow negatives. | TM-003 |
| `docs/contracts/security/local-ipc-physical-abi.v1.json` | Freezes receive, ancillary, guard, and operation semantics. | TM-001, TM-002 |
| `docs/contracts/security/privacy-token-abi.v1.json` | Freezes one-shot consume and revocation order. | TM-004 |
| `docs/contracts/security/actor-transport-security.v1.json` | Freezes mTLS, identity, membership, revocation, and remote privacy. | TM-005, TM-006 |
| `tools/cmd/validate-security-privacy-v1` | Executes contract, rights-leak, truncation, replay, and token negatives. | TM-001–TM-008 |
| `tools/cmd/capture-task-evidence` | Produces the later evidence envelope and must preserve role separation. | TM-007 |

## Quality check

- All discovered source, local IPC, token, Actor, evidence, and installer entry
  points are represented.
- Every trust boundary appears in at least one threat.
- Runtime behavior is separated from CI, evidence, and release tooling.
- Deployment uncertainties are explicit and do not weaken the frozen ABI.
- Evidence, legal approval, penetration testing, and vulnerability absence
  remain nonclaims.
