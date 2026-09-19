# Tetra Actor Distribution v1

Status: `DECIDED`

Decision ID: `TD-005-D`

Decision parent: `TD-005`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This record freezes the Linux-x64 v1 architecture for cluster membership,
immutable Actor routes, typed remote spawn, authenticated remote monitoring,
peer sessions, reconnect, ordered delivery, deduplication, broker operation and
deployment drain. It is implementation authority for V1-069C through V1-074.
It is not evidence that those components already exist.

## 1. Provenance and source digests

The decision was produced on branch `main` at repository commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. The worktree was dirty. Existing
user-owned modifications and six deleted `dumps/*` paths were read-only inputs
and are not release evidence.

Exact repository-code input bytes at adjudication were:

- `compiler/internal/actorsrt/actorsrt_core.go`:
  `09e155e55a1e3b1a0f1ac2f533538f7e1191138194faaf756addbb083338bf40`;
- `compiler/actorwire/frame.go`:
  `1b543c2610ca83fcc3911ae44517b52b2d7ac166ea12f9672c7d851c0bf1123e`;
- `cli/internal/actornet/broker.go`:
  `038d41d6f93afa9a3452865996bfdcc5bcb33efafa8a53100ae9db92ab8edeec`;
- `cli/internal/actornet/broker_test.go`:
  `7b8c4258cfe8abebc7ff609da3776e4799d72062366501f7974561fbbda1f6c9`;
- `cli/internal/actornet/runtime_integration_test.go`:
  `317d00dc149068eb44b7e8005122d196d34dd91adf316bd7465dff7b406cb23e`;
- `tools/validators/actordist/report.go`:
  `e587c9b28e52c53980f0f86d1f5f6568f3156d952e16cfb8065cdd66fe791d74`;
- `docs/contracts/actors/actor-capability-manifest.v1.json`:
  `9c2061da8904ac8082b225274a15f8a9818be40f22e437034875f61943264e77`.

Parent architecture is bound by causal contract leaves rather than mutable
parent-file hashes:

- Execution Kernel combined physical contract:
  `4dd6dbdbb541c4b03dc9564b06e65d8ef080c8510350637fbd56cac39b5643fc`;
- Execution Kernel combined security projection:
  `3f6adcab43b30c2f226e681a6b2f6791a756f2e6699a3941bc2f14b0c580c685`;
- Actor runtime-base physical ABI digest:
  `b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c`;
- Actor language API source-API digest:
  `0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9`;
- Actor language API physical ABI digest:
  `a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211`;
- Actor relations/supervision physical ABI digest:
  `f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee`;
- Actor Wire physical ABI digest:
  `445b80b3222433a66280f3a30b8530d9c6209d9dd1e685acd69b891e92c20dd9`;
- TD-008-SP1 privacy authority projection SHA-256:
  `0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d`;
- TD-008-TB Actor credential-runtime projection SHA-256:
  `b426a7582f2aebbfe0c98fcdd937e452e962fbe4e86bd4f2eafa67d3b52d25c4`;
- TD-008-TB credential-profile digest:
  `cc8288f2d8f025a73208a0d9a36645a05b789e80c684606baf740c77655d24b0`.

The broker substrate additionally consumes:

```text
schema=tetra.security.actor-distribution-binding.v3
consumer=actor_distribution_v1
broker_worker_stack_geometry_decision=P92-BROKER-WORKER-STACK-GEOMETRY-V1
broker_worker_stack_geometry_digest=53cfcc6d7238e053923b233aede5351c92c3dcdbce175232d42d754382c46ad9
broker_arena_allocator_digest=d85098285b8c82e90079eafda1d94cf1a66fa9e6463ebe7310a27cb81b84d3be
seccomp_compiler_projection_sha256=a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f
kernel_memrt_combined_projection_sha256=f22d25fba1d46036dc63bcabcc5fad5363b40a9283065da310f86ecac7df5c72
security_privacy_projection_sha256=0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d
actor_credential_runtime_projection_sha256=b426a7582f2aebbfe0c98fcdd937e452e962fbe4e86bd4f2eafa67d3b52d25c4
credential_profile_sha256=cc8288f2d8f025a73208a0d9a36645a05b789e80c684606baf740c77655d24b0
architecture_graph=docs/contracts/release/v1-security-authority-graph.v1.json
claim_scope=ARCHITECTURE_ONLY
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=9c9a71e2692f3922305c45f14c37a6c452ae38494add3e5432eea04c6d73a34b
payload_sha256=ba84281cd47c450f4d1aa01b95025f6404c8ad20b3da3b82698cb32d39f21b46
-->

The values above are final architecture projections, not roadmap topology,
workflow review state or mutable replacement tokens. Runtime and release
evidence must bind this exact projection generation separately; no P100-style
text substitution is a compatibility or promotion mechanism.

Actor Broker consumes the preserved Broker members of the 32-object v2
bundle. C5 candidate, C6 capture-worker and C7 controller tuples are disjoint
control-seal authorities and never become Actor network or signer authority.

The canonical preimage deliberately binds Actor base, Wire, relations, Kernel,
both trust decision source hashes, the credential profile and all other causal
leaves; any byte change invalidates distribution evidence. D24 and kind 32 are
independent sibling leaves and neither consumes the other. Optional D24 is
bound as its exact kind-24 row and requirement bit 12 in the final capability
union; the 192-byte P59 program note binds that union beside explicit kind 32.
There is no child-to-parent file-hash cycle because neither TD-008-SP1 nor
TD-008-TB embeds the current whole-file hash of this decision.

Repository observations are:

- the current `compiler/actorwire/frame.go` is a 60-byte little-endian,
  16-bit-identity diagnostic protocol;
- the current `cli/internal/actornet/broker.go` is a plaintext loopback TCP
  router, creates a goroutine per accepted connection and trusts HELLO identity;
- its reports and validators explicitly retain nonclaims for membership,
  reconnect and production broker operation;
- TD-005-W instead freezes a 256-byte network-order frame, complete node and
  Actor generations, commit-before-ACK and closed numeric status/detail enums;
- TD-008-SP1 freezes TLS 1.3 mTLS, signed authority, membership and revocation
  snapshots plus authenticated local Node Agent IPC;
- TD-002 freezes the sole runtime reactor, generation-tagged fd authority and
  bounded descriptors for the application runtime.

Independent architecture inputs came from agent packets
`/root/p06_actor_runtime`, `/root/p03_execution_kernel`,
`/root/p09_security_privacy`, `/root/p10_performance_ram` and
`/root/p11_ci_evidence`. The bounded authoring and cross-contract adjudication
packet is `/root/cross_contract_finalizer_audit`. These identifiers denote
technical agent evidence, not human signatures.

The production-broker substrate successor additionally consumes the P75
independent adjudication at SHA-256
`18c2ff11cd9328b29c163423d8ec9de5fc1a4c14bb942c6991fa6268e55c54e0`
and the primary-source correction record at SHA-256
`3dda1c293e2b6aa096c3c51ea056b95f46e801e8a221c8e14834ac35e0647c6e`.
They replace only the former Go execution substrate, not any P09-P13 semantic
or A10 limit.

## 2. Problem and affected contracts

Current observed state at the frozen baseline is a legacy broker in
`cli/internal/actornet/broker.go` and the diagnostic 60-byte frame codec in
`compiler/actorwire/frame.go`. The repository has no implemented immutable
route table, authenticated remote-spawn lease, remote-monitor bridge,
generation-bound receipt cache or drain/rollback state machine that satisfies
the v1 contracts below; those paths are `New` implementation work.

V1-071, V1-072 and V1-074 require an implementer to build membership,
reconnect, ordered delivery and a production broker. The parent documents state
limits and security rules but do not select the route publication transaction,
connection roles, event tie-break, stream records, dedup eviction, receipt
cache, broker drain or deployment rollback. Leaving those choices inside the
implementation tasks would permit stale route reuse, two live peer sessions of
one role, ACK before owner commit, lost receipts, duplicate mailbox acceptance
or unbounded broker work.

Affected modules and contracts are:

- `runtime/actorbroker` production Rust Node Agent, membership, delivery and
  broker;
- `cli/internal/actornet` non-shipped Go oracle, control launcher and shared
  golden-corpus consumer only;
- `compiler/internal/actorsrt` route resolution and remote-send completion;
- `compiler/actorwire` generated v1 codec;
- TD-002 Kernel reactor and fd-capability contracts;
- TD-005 Actor ownership, mailbox, system-lane and resource contracts;
- TD-005-L source API and `RemoteCopySafeV1` registry;
- TD-005-RS relation handles, remote monitor halves and system-event credit;
- TD-005-W Actor Wire physical ABI;
- TD-008-SP1 local IPC, mTLS, authority, membership and revocation;
- generated membership, delivery, broker and release-evidence schemas.

## 3. Hard constraints

1. Signed authority is the sole source of cluster membership and endpoints.
   Heartbeats can remove local availability but cannot add, replace or revive
   an identity absent from signed authority.
2. An Actor route index is immutable for the process lifetime. It is never
   rebound to another node ID, node epoch, cluster or capability digest.
3. Peer identity is established by TLS, URI SAN, authority, membership,
   revocation and HELLO equality before Actor payload allocation.
4. The application runtime owns Actor mailboxes, provisional remote-spawn state,
   relation records and source ownership. The Node Agent/Broker owns network
   sessions, encoded retry copies and remote receipt/proxy state. Neither owner
   can substitute for the other.
5. ACK follows receiver mailbox owner commit. NACK proves no receiver owner
   commit. Local `delivery_indeterminate` is never serialized.
6. Per-stream accepted messages are committed in sequence order. Retry retains
   message ID, stream epoch, sequence and payload digest.
7. Every node, route, session, stream, delivery row, dedup row, queue, timer,
   buffer and worker has a checked finite cap before mutation.
8. Node Agent control is authenticated local IPC. No remote frame, HTTP
   endpoint, environment variable or plaintext socket can invoke control.
9. Cluster UUID, node epoch, stream epoch, message counter, commit sequence,
   table generation and authority versions never wrap or reset within their
   stated identity lifetime.
10. Exactly-once execution, global order, consensus membership, cross-region
    orchestration and transparent mixed-version translation are not v1 claims.
11. Remote spawn is Actor-context-only and is always supervised by the complete
    source Actor incarnation and source node epoch. Detached remote spawn is not
    a v1 operation.
12. Remote monitor creation reserves both its local terminal-event credit and
    its destination terminal-delivery proxy before either half becomes ACTIVE.

## 4. Alternatives and weighted decision matrix

Weights follow project adjudication order: correctness 25, security 20,
complete v1 semantics 15, single ownership 10, boundedness 10, ABI and
migration 7, machine proof 6, performance 4, maintainability 2 and cost 1.

| Alternative | Correct | Secure | v1 | Owner | Bound | ABI | Proof | Perf | Maint | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Per-node authenticated agent | 25 | 20 | 15 | 10 | 10 | 7 | 6 | 3 | 2 | 0 | **98** |
| Trusted central relay | 16 | 10 | 12 | 7 | 9 | 5 | 3 | 4 | 1 | 1 | 68 |
| Embedded application mesh | 18 | 15 | 12 | 3 | 7 | 6 | 4 | 4 | 1 | 0 | 70 |
| Gossip membership | 13 | 9 | 13 | 5 | 5 | 4 | 2 | 3 | 1 | 0 | 55 |

The first alternative is selected. A production `actor-net` instance is the
per-node Node Agent/Broker. It authenticates local applications over TD-008-SP1
IPC and connects directly to peer Node Agents over mTLS. It never rewrites an
origin identity. The central relay design would make relay authentication
substitute for the source identity in TD-005-W. Embedding the mesh in every
application creates duplicate membership, TLS and reconnect owners. Gossip
cannot make signed snapshot order, partitions and conflict resolution
machine-deterministic within the v1 scope.

Remote lifecycle alternatives were adjudicated separately because a single
request/response design can execute an unnameable child after ACK loss. The
same weights are used:

| Alternative | Correct | Secure | v1 | Owner | Bound | ABI | Proof | Perf | Maint | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| PREPARE/CLAIM plus renewable lease | 25 | 20 | 15 | 10 | 10 | 7 | 6 | 3 | 2 | 0 | **98** |
| At-most-once request plus ambiguity ticket | 18 | 18 | 12 | 6 | 8 | 7 | 4 | 4 | 2 | 1 | 80 |
| At-least-once request plus post-execution dedup | 10 | 14 | 10 | 4 | 7 | 6 | 2 | 4 | 1 | 1 | 59 |
| Central spawn/monitor coordinator | 21 | 12 | 13 | 5 | 9 | 5 | 4 | 2 | 1 | 0 | 72 |

PREPARE/CLAIM is selected. PREPARE may allocate and decode only into a sealed,
non-runnable Actor incarnation. CLAIM is the sole remote ownership commit. The
at-most-once alternative leaves a committed but unnamed Actor after receipt
loss. At-least-once permits duplicate Actor entry execution. A coordinator adds
a third lifecycle owner and availability dependency without improving the
receiver commit proof.

## 5. Selected design, exact invariants, topology and authority

One production Node Agent/Broker process exists per
`{cluster_id,node_id,node_epoch}`. It owns one immutable
`ActorDistributionProfileV1`, one distribution root, one signed membership
view, one route registry, local sessions and direct peer sessions. Exactly one
authenticated local session has role RUNTIME_OWNER and owns every Actor slot
for that node epoch. Up to 255 LOCAL_STATUS sessions are read-only and accept
only redacted STATUS. They cannot carry Actor, authority, route or control
traffic. This prevents two processes from presenting the same
`{node_epoch,actor_slot,actor_generation}`. A second RUNTIME_OWNER rejects.
Local applications never open peer TCP sockets. Remote peers never access a
local application socket.

RUNTIME_OWNER admission binds the launcher ticket, peer credentials,
executable digest, node epoch, Actor runtime ABI, Kernel combined digest,
distribution profile and generated registry. Its loss after READY closes
admission and peer sessions, marks the node epoch terminal and enters
FAILED_POST_READY. The same epoch cannot bind another owner; restart uses the
section 13 newer-epoch deployment transaction.

Before binding either listener, the process receives one exact sealed
TD-008-TB `NodeTLSCredentialBundleV1`, verifies its bootstrap, authority,
membership, chain, SAN, node/epoch and seed/leaf bindings, then installs only
`OpaqueLockedEd25519SignerV1`. Mandatory custody is `mlock`, `MADV_DONTDUMP`,
`MADV_WIPEONFORK`, `RLIMIT_CORE=0` and verification of kernel-owned dumpable
zero in the accepted trace receipt; the process never changes dumpability.
Failure is FAILED_PRE_READY. The sender retains its sole original through
operation-6 OK,
closes it once, then confirms that close with operation 7; only that validation
release-publishes credential validity. Root/CA, membership, revocation and
privacy private keys are forbidden. The leaf key is never logged, serialized or
exposed by a generic API. V1 rotation drains this process and starts a fresh
strictly newer node epoch; there is no hot dual-key operation in the
seven-operation launcher protocol. Initial construction is the serialized
operation-2/operation-6/operation-7 sequence frozen by TD-008-TB; credential
validity is an independent readiness prerequisite.

For each authorized remote node, there are exactly two peer sessions:

- CONTROL carries HELLO, HELLO_ACK, HEARTBEAT, NODE_DOWN, CLOSE and
  REVOCATION_NOTICE plus lease and remote-monitor control;
- DATA carries HELLO, HELLO_ACK, MESSAGE, ACK, NACK, remote-spawn data and
  CLOSE.

No frame other than HELLO, HELLO_ACK or CLOSE is legal on both roles.
Role is bound by the signed destination endpoint, deterministic initiator rule
and TLS exporter binding; it is not inferred from an Actor frame flag.

For an unordered pair of authenticated tuples `(node_id,node_epoch)`:

- the lexicographically smaller tuple initiates CONTROL to the larger tuple's
  signed control endpoint;
- the lexicographically larger tuple initiates DATA to the smaller tuple's
  signed data endpoint.

An equal tuple is identity duplication and rejects. A connection received on
the wrong endpoint or initiated by the wrong tuple closes before HELLO_ACK.
There is no simultaneous-dial election and no second active session of one
role.

TD-008-SP1 `ClusterAuthorityManifestV1`, `MembershipSnapshotV1` and
`RevocationSnapshotV1` remain normative. TD-008-TB supplies the non-TOFU
`ClusterTrustBootstrapV1`, distinct offline authority/TLS roots, root-owned
rollback floor and `NodeTLSCredentialBundleV1`. Root bootstrap and TLS leaf
credentials load before root READY; every authority view and TLS handshake
binds the same nonzero bootstrap JCS digest. This decision adds the
endpoint-only `ActorRouteSnapshotV1`. Its RFC 8785 object has exactly the keys:

```text
schema
cluster_uuid
version
membership_version
membership_sha256
authority_epoch
key_id
valid_from
valid_until
routes
```

`schema` is `tetra.actor.route-snapshot.v1`. The document is at most one MiB,
valid for at most 24 hours and has at most 1,024 rows. Rows are sorted by
numeric `node_id` and contain exactly `node_id`, `node_epoch`,
`address_hex`, `control_port`, `data_port`, `leaf_spki_sha256` and
`capability_digest`. `address_hex` is exactly 32 lowercase hexadecimal
characters encoding one 16-byte network address; IPv4 uses the RFC 4291
IPv4-mapped prefix. Ports are distinct values in 1..65535. DNS names,
zone IDs and alternate textual addresses are forbidden.

Each route row must equal the same node ID, epoch, leaf SPKI and capability
digest in the named membership snapshot. Its detached Ed25519 signature uses
the membership key named by `key_id` over:

```text
"tetra.actor.route-snapshot.v1\0" || SHA256(JCS(route_snapshot))
```

Route version is strictly increasing and nonwrapping. Equal version is legal
only for byte-identical JCS and signature. The snapshot authority epoch and
membership digest must match the same atomic bundle. A route snapshot does not
authorize a member by itself.

## 6. Atomic authority-bundle installation

The authenticated launcher-control channel installs one sealed
`ActorAuthorityBundleV1` memfd. It contains the authority manifest, membership,
route and revocation JCS plus each detached 64-byte signature. The request uses
one TD-008-SP1 `HAS_FD` packet; secret or private-key bytes are forbidden. This
fd is a transient signed-document carrier, not a Kernel or broker OS-authority
capability. Initial installation occurs after launcher authentication but before
AUTHORITY_VALID, listener admission or root READY. A higher bundle may install
in READY only when the TD-008-TB bootstrap and authority-manifest bytes are
identical, its local row preserves node ID, node epoch and leaf SPKI, and its
membership version is at least the installed credential's issuance floor. A
change to the authority manifest, TLS intermediate/root, local row, leaf SPKI or
credential floor closes admission and requires drain, process replacement and a
new node epoch; operation 2 cannot hot-authorize that change.

Each of the eight launcher sessions owns one 256-byte packet staging slot, one
52-byte aligned ancillary buffer and one reserved receive-fd credit. Receive is
one destructive `recvmsg(MSG_DONTWAIT|MSG_CMSG_CLOEXEC)` with SO_PASSCRED;
`MSG_PEEK`, input `MSG_TRUNC`, `FIONREAD`, allocation by peer length and retry
after consumption are forbidden. The exact operation 2 packet must have
`HAS_FD`, one `SCM_CREDENTIALS` and one `SCM_RIGHTS`. Missing/extra rights,
`MSG_TRUNC`, `MSG_CTRUNC`, malformed cmsg, credential mismatch, replay or
credit exhaustion closes every installed fd through one affine guard and then
closes the session.

The launcher sends operation 2 with exactly one
`sendmsg(MSG_DONTWAIT|MSG_NOSIGNAL)`. A negative result proves no transfer, so
it closes its original and fails the request. An exact full-packet result moves
the queued copy to the receiver, after which the launcher closes its original
once without retry on EINTR. A positive short result is ownership-uncertain: it
closes the session, closes its original once and never resends that generation.
The receiver's one destructive receive installs the affine guard before body
parsing and closes the received fd exactly once, without EINTR retry, before
authority publication. Operation 6 deliberately uses the stricter TD-008-TB
two-phase close confirmation because that fd contains a private seed.

The broker verifies, in order:

1. authenticated launcher-control peer and unused request generation;
2. regular memfd, exact size, offset zero and
   `F_SEAL_WRITE|F_SEAL_GROW|F_SEAL_SHRINK|F_SEAL_SEAL`;
3. bundle header, offsets, zero padding and complete file digest;
4. offline authority signature and strictly increasing authority chain;
5. membership, route and revocation signatures, validity and closed schemas;
6. cluster equality, version links and route-to-member equality;
7. no duplicate node ID, at most 1,024 ACTIVE or DRAINING rows and exactly one
   local node row matching the configured ID and epoch;
8. all resource reservations for a complete staging view.

The receive guard remains the sole fd owner through step 8. The verifier reads
only bounded immutable bytes, builds the inactive fixed view and closes the
memfd before the membership-view release store. No fd, mapping or view pointer
survives publication. A failure closes the guard exactly once, releases all
staging credits and leaves the last-good view byte-identical.

`bundle_generation` starts at one for a Node Agent process and must be the
exact next nonwrapping value. A failed install does not consume it. A successful
byte-identical no-op consumes it but changes no authority version. Zero, skip,
replay or wrap rejects before staging.

The owner builds the entire view in the inactive slot of a two-slot fixed
authority-view arena. New route entries are INSTALLING and invisible. A failure
through step 8 clears only staging state and leaves last-good byte-identical.
No non-owner can dereference an authority-view pointer. The verifier returns an
immutable bounded command; the owner copies verified rows into staging.

One release store of `membership_view_ptr` is the authority-install
linearization point. Every reactor or codec job contains copied identity,
endpoint, version and digest bytes plus `view_sequence`; it never contains a
view pointer. The owner rejects or revalidates a stale result against current
authority before effect. After the swap, the old slot can become staging only
after the owner has stopped using it. This owner-only rule removes view RCU,
reader refcounts and address-reuse ABA.

View sequence starts at one, increments exactly once per successful root swap
and never wraps. Exhaustion closes admission before publication and requires a
new Node Agent process/node epoch.

After publication, the owner finishes only pre-reserved nonfailing
route/session transitions; an internal failure then is fatal corruption rather
than partial rollback.

A lower version, equal-version mutation, bad signature or cross-bundle mismatch
does not replace last-good. It closes new admission and makes readiness false.
Existing sessions may continue only while every last-good authority document
is still valid and the peer remains unrevoked. Expiry closes all peer sessions
and fails pending deliveries by their ambiguity state. A later valid higher
bundle can restore readiness. Revocation or node-epoch replacement closes the
matching sessions immediately and cannot be undone by heartbeat.

## 7. Membership, heartbeat and event order

Membership status is signed ACTIVE or DRAINING. Local liveness is CONNECTING,
ACTIVE, SUSPECT, DOWN or REVOKED and cannot grant signed status.

When CONTROL reaches ACTIVE, `last_heartbeat_ns` is its HELLO_ACK publication
time. The peer sends one heartbeat every two seconds. The per-node-epoch
counter starts at one, increments exactly once when a heartbeat is
release-enqueued, and never wraps. A receiver accepts exactly
`last_counter + 1`; a replay, skip, zero or wrap closes CONTROL. The payload
node epoch, membership version and revocation version must equal the active
authenticated view.

Before processing an ingress or retry event sampled at monotonic time `t`, the
single distribution owner applies all deadlines `<= t`. Equal-time event
priority is:

1. authority/revocation publication or a verified newer revocation notice;
2. membership or route replacement;
3. ten-second DOWN deadline;
4. drain, delivery, reorder-gap and tombstone deadline;
5. session EOF or TLS failure;
6. authenticated heartbeat, NODE_DOWN, ACK, NACK, MESSAGE or raw notice;
7. connect and retry timer;
8. dedup physical-reclaim continuation.

Within one priority, the nonwrapping command sequence is the tie-break. Wall
clock validates signed documents only; it never orders runtime events.

No valid heartbeat for six seconds changes ACTIVE to SUSPECT. CONTROL loss
changes ACTIVE to SUSPECT immediately but retains the original ten-second
deadline. While SUSPECT, no new stream opens; existing deliveries may finish
or retry. A valid next heartbeat before the ten-second deadline returns an
ACTIVE member to ACTIVE. At or after that deadline, DOWN wins before the
heartbeat is examined.

DOWN closes both sessions, fails every stream deterministically, increments a
nonwrapping outage generation and emits exactly one generation-tagged
NODE_DOWN system event to each existing watch. If the same signed node epoch
remains ACTIVE, a later reconnect round may move DOWN to CONNECTING and ACTIVE;
the route index remains unchanged. A new node epoch allocates a new immutable
route and leaves the old route REVOKED. DRAINING rejects new streams, allows
already admitted delivery for at most 30 seconds, then becomes DOWN. A missing
member, revoked member or immutable-field change at the same node epoch becomes
REVOKED immediately.

NODE_DOWN is a self-liveness assertion, not membership authority. Its header
and `ActorHeartbeatV1` node epoch must identify the authenticated sender, and
its heartbeat counter must be the exact next value. A valid NODE_DOWN moves
that tuple immediately to DOWN, closes both roles, increments the outage
generation and emits the same one-per-watch local event as timer-driven DOWN.
It cannot name another node or revoke an epoch. A later reconnect still needs
the unchanged signed ACTIVE row and the normal cooldown.

This decision supplies the exact `RevocationNoticeV1` schema referenced but not
physically defined by TD-005-W; TD-008-SP1 remains key authority.
`RevocationNoticeV1` is a signed stale-authority barrier, not a snapshot. Its
wire payload is `jcs_bytes:u32be || signature_bytes:u16be=64 ||
reserved_zero:u16 || jcs || signature[64]`, with no padding and at most 65,536
bytes. JCS is at most 65,464 bytes and has exactly `schema`, `cluster_uuid`,
`authority_epoch`, `revocation_version`, `revocation_sha256`, `key_id`,
`valid_from` and `valid_until`. Schema is
`tetra.actor.revocation-notice.v1`; validity is at most 24 hours and bounded by
the named authority. The named revocation key signs:

```text
"tetra.actor.revocation-notice.v1\0" || SHA256(JCS(notice))
```

An equal version is a no-op only when its digest equals last-good revocation
JCS. A lower version closes the sending CONTROL role as replay. An equal
version with another digest is signed equivocation and exits 70. A valid
higher version release-closes new admission, clears readiness, closes all peer
sessions and requests an authenticated launcher bundle; it does not mutate the
last-good authority view. Only section 6 bundle installation can restore
readiness. Invalid notices close the sending CONTROL role before any other
effect.

## 8. Immutable Actor routes

Route index zero means local. Remote indices are 1..131071. Broker and
application route namespaces are distinct. In each namespace, the first
accepted signed observation of `{cluster_id,node_id,node_epoch}` reserves the
next never-used index. Allocation is monotonically increasing; an index is
never returned to a free list. Exhaustion returns `RESOURCE_EXHAUSTED` before
route publication.

`ActorRouteEntryV1` stores immutable identity and a mutable state plus the
generation-tagged current node-slot handle in the broker process. Its index is
broker-local and never enters local IPC or ActorRef. A same-epoch reconnect
changes only state and node-slot handle. It cannot change node ID, epoch,
cluster, route identity or capability digest.

Each application runtime separately owns `ApplicationRouteMirrorEntryV1`.
ActorRef route index names only that process-local mirror and is never
serialized. Before remote send, the application completion owner acquire-loads
mirror control, checks complete Actor generation and identity, and passes the
full cluster/node/Actor identity to authenticated local IPC. The broker resolves
that full identity in its own table; it never trusts an application route
index. DOWN returns a typed route failure. REVOKED or a stale generation
rejects before encode or allocation.

The broker emits `RouteStateEventV1` with full identity only to RUNTIME_OWNER.
It never carries either route index. That session gets the exact next
nonwrapping process-global broker-session generation and an event sequence
starting at one with exact LocalIPCHeader increments. The event body carries
the route's process-global state sequence. The application completion owner
maps identity to its own mirror and fans one NODE_DOWN to each TD-005-RS watch
and ACTIVE remote monitor owner half for that exact node epoch. A zero-token
RESERVING monitor resolution closes as `revoked_indeterminate` without a system
event. The broker never reads or writes a relation record. An event gap or local
broker-session loss moves every remote mirror in that application to DOWN. If
the bounded event queue cannot admit an event, the broker closes RUNTIME_OWNER,
producing the same fail-closed node-epoch transition.
TD-008-SP1 closes a channel on an IPC sequence gap, so the terminal
RUNTIME_OWNER-loss rule also applies after all mirrors become DOWN.

A route event mutates a mirror only when its state sequence is strictly greater
than the stored value and all immutable identity bytes match. A non-increasing
sequence or identity mismatch on an otherwise valid next IPC packet closes
RUNTIME_OWNER as broker/runtime protocol corruption before mirror mutation.

The route lookup index has 262,144 `u32` buckets. Its key is:

```text
SHA256("tetra.actor.route-key.v1\0" || cluster_digest_16 ||
       node_id_u32be || node_epoch_u64be)
```

The initial bucket is `u32be(digest[0:4]) & 0x0003ffff`; linear probing selects
the first zero bucket. A bucket contains a route index, never a pointer.
Entries are never deleted, so lookup cannot observe an address-reuse tombstone.

The broker and each application allocate distinct
`RouteLookupIndexV1[262144]u32` arrays, each exactly 1,048,576 bytes and aligned
to 64. Both use the key and probing rule above; zero is empty. The broker array
contains broker-local indices, while the application array contains only that
runtime's mirror indices. The application completion owner is the sole writer
of its array. RouteStateEvent resolution, remote ActorRef import and pre-send
lookup use this exact application array. An existing key with another route
identity is revoked, never rebound. The 262,145th probe or a nonzero bucket
outside 1..131071 is fatal corruption before mirror access.

An application miss never invents identity metadata. RUNTIME_OWNER sends
ROUTE_RESOLVE with cluster digest, node ID and node epoch from the full imported
wire identity. The broker resolves only against current signed authority and
returns `RouteResolveV1`. The application recomputes route identity from the
returned leaf SPKI and capability digest, then reserves its next mirror index
and publishes both table and lookup bucket. Error, DOWN or REVOKED responses do
not allocate a mirror. A later event for an unrecognized identity is ignored after
authentication; a later resolve returns current state.

`cluster_digest_16` is the first 16 bytes of SHA-256 over
`"tetra.cluster-id.v1\n" || canonical_uuid_ascii || "\n"`, exactly as in
TD-005-W. Route identity is:

```text
SHA256("tetra.actor.route-identity.v1\0" || cluster_digest_16 ||
       node_id_u32be || node_epoch_u64be || leaf_spki_digest_32 ||
       capability_digest_32)
```

The root and authority-bundle `profile_digest` fields equal the raw 32-byte
SHA-256 of the section 15 canonical preimage. They are not a source-file hash.

## 8A. Opaque node identities and node watches

`NodeIdentity` is an opaque, process-local, generation-bound capability. Its
Linux-x64 representation is 24 bytes aligned to eight:

| Offset | Field |
| ---: | --- |
| 0 | `route_index:u32` in the application mirror namespace |
| 4 | `node_id:u32` |
| 8 | `route_generation:u32` |
| 12 | `reserved_zero:u32` |
| 16 | `node_epoch:u64` |

The compiler-owned source declarations are closed algebraic results:

```tetra
pub opaque struct NodeIdentity
pub opaque struct NodeWatchRef
pub opaque struct AnyNodeWatchRef

pub enum NodeLookupResult:
    case found(NodeIdentity)
    case invalid_node_id
    case not_member
    case unavailable(NodeDownReason)
    case revoked
    case resource_exhausted
    case shutdown
    case runtime_error

pub enum NodeWatchStatus:
    case watching(NodeWatchRef)
    case already_down(NodeWatchRef)
    case resource_exhausted
    case invalid
    case stale
    case shutdown

pub enum NodeUnwatchStatus:
    case removed
    case terminal_won
    case suppressed
    case invalid
    case stale
    case shutdown

pub enum CheckedNodeWatchRef:
    case matched
    case not_equal

pub enum NodeDownReason:
    case heartbeat_timeout
    case control_loss
    case self_node_down
    case signed_drain
    case membership_removed
    case revocation
    case protocol
    case broker_session_loss

pub func actor_node_lookup(node_id: u32) -> NodeLookupResult
pub func actor_watch_node(node: NodeIdentity) -> NodeWatchStatus
pub func actor_unwatch_node(watch: consume NodeWatchRef, flush: Bool)
    -> NodeUnwatchStatus
pub func any_node_watch_ref_checked(
    value: AnyNodeWatchRef,
    witness: borrow NodeWatchRef
) -> CheckedNodeWatchRef
```

The first three lifecycle functions require the current Actor entry context and
are cooperative safepoints. The checked identity comparison is nonblocking and
requires only its valid borrowed witness. Node ID zero is invalid; every
nonzero `u32` is representable and is resolved only through signed authority.
Lookup reads
the current signed application mirror, or uses ROUTE_RESOLVE, and captures the
complete mirror control generation. It never selects an arbitrary older epoch.
`NodeIdentity` is Sendable only inside its process; it is not serializable,
`RemoteCopySafeV1`, integer-castable or user-constructible.

Every use acquire-validates the mirror generation, node ID, node epoch and
state. A stale identity never retargets to a later node epoch. DOWN yields
`unavailable` with the exact stored nonzero reason, REVOKED yields `revoked`,
and missing signed membership yields `not_member` before watch, monitor, spawn
or network reservation.

`NodeDownReason` values are HEARTBEAT_TIMEOUT=1, CONTROL_LOSS=2,
SELF_NODE_DOWN=3, SIGNED_DRAIN=4, MEMBERSHIP_REMOVED=5, REVOCATION=6,
PROTOCOL=7 and BROKER_SESSION_LOSS=8. They equal the nonzero route-event reason
values. The following upstream leaf is the sole physical authority shared by
local relation storage and the Distribution route implementation. It includes
no socket, trust-root, membership, credential or full-distribution digest.

```text
schema=tetra.actor.node-identity.physical-abi.v1
target=linux-x64
endian=little
decision=TD-005-DN
NodeIdentityV1|size=24|align=8|process_local_opaque
node_identity|0|route_index|u32_application_mirror_namespace
node_identity|4|node_id|u32_nonzero
node_identity|8|route_generation|u32_nonzero_nonwrapping
node_identity|12|reserved_zero|u32
node_identity|16|node_epoch|u64_nonzero
node_down_reason|HEARTBEAT_TIMEOUT=1|CONTROL_LOSS=2|SELF_NODE_DOWN=3|SIGNED_DRAIN=4
node_down_reason|MEMBERSHIP_REMOVED=5|REVOCATION=6|PROTOCOL=7|BROKER_SESSION_LOSS=8
validation|acquire_exact_route_generation_node_id_node_epoch_and_state_before_each_use
identity|typed_borrow_equality_only|integer_cast_or_user_construction=forbidden
serialization|forbidden|Sendable_process_local_only|RemoteCopySafeV1=false
reuse|stale_identity_never_retargets|route_generation_or_epoch_change_reject
dependency_boundary|no_route_table_wire_trust_credential_membership_or_distribution_digest
compatibility|pre_release_draft_layout_rejected|no_adapter|clean_TOBJv8_cache_LTO_rebuild
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=67be9a82597fddc67a7c43babe2df43504074ec2313778e9b475a1d1550767c8
payload_sha256=3352ffcd92e14966fe65a7c7f7a20942fe6e478c0f37b409e44849d8c3901f56
-->

The TD-005-DN canonical SHA-256 is
`3352ffcd92e14966fe65a7c7f7a20942fe6e478c0f37b409e44849d8c3901f56`.

TD-005-RS owns the `NodeWatchRef` relation handle, precredited event and flush
race. TD-005-D owns authenticated identity acquisition and consumes TD-005-DN
for the exact reason mapping. `already_down` returns a valid watch whose one
NODE_DOWN is already reserved or queued; `suppressed` means the exact queued
event cannot become source-visible.

The exact RS event case is
`SystemEvent.node_down(AnyNodeWatchRef, NodeIdentity, NodeDownReason)`. Its
erased identity does not create a second unwatch authority; the event handle
bits are only for equality with a borrowed, still-owned affine witness. The
checked function never returns or constructs a typed authority.

`NodeWatchRef` is affine and non-Copy. Unwatch consumes it on every result. If
the terminal event and close completed first, its generation is no longer
authoritative and unwatch returns `stale`; there is no separate absent arm. A
wrong kind or malformed representation is `invalid`. Event delivery does not
create a second source authority.

Lookup and watch activation are serialized by the application completion
owner. A lookup may return LIVE and the next ordered route event may win before
watch publication. In that race, watch creation uses the owner-only terminal
path, reserves and queues exactly one event with the event's reason, and returns
`already_down`; it does not contradict the earlier generation validation.

## 8B. Typed remote spawn and owner lease

The source API is compiler-owned and has no raw node, string-entry or optional
owner fields:

```tetra
pub opaque struct RemoteActorEntry<S, M>
pub opaque struct RemoteSpawnResolution<S, M>

pub enum RemoteSpawnFailure:
    case actor_limit
    case state_too_large
    case invalid_entry
    case schema_mismatch
    case resource_exhausted
    case target_unavailable
    case revoked
    case shutdown
    case runtime_error

pub enum RemoteSpawnResult<S, M>:
    case spawned(ActorRef<M>)
    case failed(RemoteSpawnFailure, S)
    case pending(RemoteSpawnResolution<S, M>)
    case revoked_indeterminate

pub func actor_spawn_remote<S, M>(
    node: NodeIdentity,
    entry: RemoteActorEntry<S, M>,
    state: consume S
) -> RemoteSpawnResult<S, M>

pub func actor_spawn_remote_resolve<S, M>(
    resolution: consume RemoteSpawnResolution<S, M>,
    deadline: Instant
) -> RemoteSpawnResult<S, M>
```

Both calls require the matching current Actor entry context and park only its
continuation. A Task, foreign thread or ordinary function is rejected at
compile time. `RemoteActorEntry<S,M>` is produced only from a named,
zero-capture Actor entry present in the collision-free remote-entry registry.
One RFC 8785 row binds entry ID, logical entry, state schema, state serializer,
message schema, runtime configuration, capability, P74 executable closure and
unchanged P61 program-registry digest. Dynamic names, integer entries and
closures cannot form it. The versioned production contract is
`docs/contracts/actors/generated-remote-actor-entry-registry.v1.json`; each
project emits a separate canonical instance with at most 4,096 collision-free
IDs in `0x1000..0x1fff`. Compiler, linker, runtime, broker and release validator
consume the instance digest. The outer instance digest is computed after its
rows and never enters a row, so no self-hash exists.
Its Linux-x64 opaque value is eight bytes aligned to eight: `entry_id:u32` at
zero and `reserved_zero:u32` at four. It is a distinct type namespace from
`ActorEntry` even when an ID names the same compiler row.

State must carry the generated `RemoteSpawnSafeV1` flag. This flag implies
`RemoteCopySafeV1`, a deterministic no-compression serializer, a complete
release descriptor, `max_encoded_bytes <= 65,136` and
`max_decoded_owned_bytes <= 65,136`. It rejects capabilities, islands, external
handles, pointers, custom expansion, recursive graphs and any descriptor whose
declared maximum is absent. The receiver reserves the row's exact decoded
maximum before decode; actual decoded ownership may not exceed it. There is no
decompression or implementation-selected expansion factor.

The remote-entry row contract digest is:

```text
SHA256("tetra.actor.remote-entry.v1\0" || entry_id_u32be ||
       entry_logical_digest_32 || state_schema_digest_32 ||
       state_serializer_digest_32 || message_schema_digest_32 ||
       runtime_config_digest_32 || capability_digest_32 ||
       executable_digest_32 || actor_task_program_registry_digest_32)
```

`executable_digest` is exactly the P74 semantic-closure root from
`remote_entry_executable_closure_v1.md`. The P61 digest is logical program
identity; the request still carries the separately computed outer remote-entry
registry digest at offset 96. P68 local byte integrity is neither row field.

A spawn ID is exactly 16 network-order bytes:
`source_node_epoch:u64be || spawn_counter:u64be`. The distribution owner
fetch-adds a counter starting at one only after every local credit is reserved.
Zero or attempted increment from `0xffffffffffffffff` closes spawn admission for
that node epoch before mutation; neither half is truncated, randomized or
reused.

TD-005-W assigns `ActorWireHeaderV1` bytes 248..255 to
`source_creation_epoch:u64` instead of reserved-zero bytes. It is the exact
nonzero `ActorRelationsRootV1.creation_epoch` for every Actor-originated MESSAGE,
SPAWN_PREPARE, SPAWN_CLAIM, SPAWN_QUERY, SPAWN_REVOKE, MONITOR_CREATE,
MONITOR_CANCEL and MONITOR_QUERY. It is zero for node-only frames and every
frame whose header Actor fields are zero. Remote-monitor responses use zero
header Actor fields and carry both identities in their receipt. This value is
authenticated, compared with the matching payload field where present and never
inferred from Actor generation.

After destination PREPARED allocates the future Actor incarnation, its lease
token is:

```text
SHA256("tetra.actor.remote-spawn-lease.v1\0" || cluster_digest_16 ||
       spawn_id_16 || source_node_id_u32be || source_node_epoch_u64be ||
       source_actor_slot_u32be || source_actor_generation_u64be ||
       source_creation_epoch_u64be || target_node_id_u32be ||
       target_node_epoch_u64be || target_actor_slot_u32be ||
       target_actor_generation_u64be || target_creation_epoch_u64be ||
       entry_contract_digest_32 || encoded_state_digest_32)
```

It is zero before PREPARED and nonzero in PREPARED, CLAIM, ACTIVE and every
terminal receipt for that incarnation. A SHA-256 zero result is fatal and is
not replaced.

Spawn is a receiver PREPARE/CLAIM transaction:

1. The source revalidates `NodeIdentity` and the registry row, reserves one
   combined supervisor/root-page slot, then pending subset, peer, quarantined
   state and encoded-byte credits while holding relation admission. If this is
   the first lease, it initializes an OPEN root and page and CAS-publishes the
   generation handle in `ActorRelationsRootV1.remote_lease_root`. It fills and
   inserts the supervisor handle and count before spawn ID allocation, source
   quarantine, encode or first DATA handoff. Actor cleanup therefore always
   waits for the creator or finds every pending and ACTIVE lease.
2. SPAWN_PREPARE carries the fixed request header and encoded state on DATA.
   The receiver broker reserves its receipt row and ingress bytes before local
   IPC. RUNTIME_OWNER reserves ActorSlot, stack, mailbox, state and Kernel
   ticket, decodes into unpublished storage and attaches the sealed destination
   lease supervisor.
3. RUNTIME_OWNER leaves the ActorSlot in TD-005 `READY(unpublished)` with its
   DORMANT Kernel ticket and queue credit reserved, then release-publishes the
   destination `RemoteLeaseSupervisorV1` as PREPARED. PREPARED is a supervisor
   state, not an ActorSlot lifecycle value; public lookup cannot name the slot
   and no scheduler can run it. Only then may the receiver send SPAWN_PREPARED
   with the future full ActorRef, creation epoch and lease token.
4. The source validates that receipt and sends SPAWN_CLAIM with the same ID,
   entry contract, state digest and token. Receiver CLAIM performs the existing
   TD-005 sequence from `READY(unpublished)` through SCHEDULED+QUEUED, registry
   publication, ticket PUBLISHED and reserved-cell publication. ACK is created
   only after that nonzero Actor publication commit sequence exists.
5. Source ACK validation releases the quarantined original and encoded copy
   exactly once, activates owner-lease renewal and returns `spawned`.

Every receiver operation is idempotent by the exact spawn ID and all bound
digests. Same ID with any different field closes DATA as substitution. Replayed
PREPARE returns the cached PREPARED, ACK or NACK. Replayed CLAIM returns the
cached ACK or definite NACK. QUERY returns only one retained state for that ID.
It never allocates or runs a second Actor.

The PREPARED lease is 30 seconds from receiver admission and is not renewable.
If CLAIM has not committed at its exact deadline, deadline priority wins, the
DORMANT ticket and queue credit are revoked, decoded state is released, the
ActorSlot is never published, and a retained NOT_COMMITTED NACK proves that
`failed(..., S)` may return the byte-identical source owner. Once CLAIM crosses
receiver publication, no result may return `S`, even if ACK is lost or the
Actor terminates immediately.

Before the first DATA handoff, a local validation, registry, route, encode or
credit failure proves no receiver state and returns `failed(..., S)` directly.
After that handoff, only an authenticated retained NACK proving no CLAIM commit
may return `S`. Its receiver tombstone must already make every later CLAIM for
that spawn ID impossible. If a CLAIM could have reached receiver publication,
route loss, timeout, local cancellation, a transient NACK or missing ACK cannot
return `S`.

The source retains physical state in inaccessible quarantine while a result is
`pending`; source code has no alias or destructor access to it. Before CLAIM
handoff it is logically source-owned. After CLAIM handoff its logical outcome is
indeterminate until authenticated ACK or retained NOT_COMMITTED NACK. ACK drops
the quarantine. Definite noncommit returns it. The ticket has a fixed absolute
120-second horizon from first DATA handoff. At that horizon, an explicit resolve
stops renewal, durably queues REVOKE, releases quarantine exactly once and
returns `revoked_indeterminate`. Dropping the ticket performs the same exact
nonthrowing cleanup but produces no source value or result. Neither path returns
the state or asserts that the remote entry did not run.

An ACTIVE child is supervised, not detached. Its destination supervisor binds
the complete source ActorRef, source creation epoch, source node epoch,
complete child ActorRef and child creation epoch. The source lease root sends
renewal every two seconds. A receiver lease expires exactly ten seconds after
the last valid renewal; deadline wins at equality. Source Actor cleanup first
closes lease-root admission, stops renewal, queues REVOKE for every child and
waits for generation-matching local detach before Actor CLOSED. Loss of source
RUNTIME_OWNER or source node CONTROL makes the same lease fail. The destination
terminalizes the child with NODE_DOWN or CANCELED before detaching the sealed
supervisor. Deliberate detach, daemon spawn and lease transfer are forbidden.

Remote spawn does not create an implicit user monitor. LEASE_TERMINAL is an
internal authenticated receipt that stops source renewal and retires the lease;
it is never a `SystemEvent`. A caller that requires terminal notification calls
`actor_monitor_remote` on the returned ActorRef. If the child terminated before
that call, the monitor owner-only path returns `target_exited` and queues the
exact DOWN. Sending to the stale ActorRef returns the existing typed
`target_exited` result; neither path invents a replacement incarnation.

Receiver PREPARED, ACTIVE, ABORTED and terminal receipts remain in the exact
spawn record until 120 seconds after abort or child terminalization. An ACTIVE
record remains for the child lifetime. This retention is not shorter than the
source resolution horizon; an in-horizon authenticated QUERY cannot observe an
expired proof. REVOKE before CLAIM aborts PREPARED and returns NOT_COMMITTED.
REVOKE after CLAIM terminalizes the child and cannot restore source ownership.

## 8C. Authenticated remote monitoring

Remote monitoring reuses TD-005-RS `MonitorRef<M>`, relation control and system
credit; it does not create a second source handle namespace. Local
`actor_monitor` remains route-zero-only. The explicit remote API is:

```tetra
pub opaque struct RemoteMonitorResolution<M>
pub opaque struct RemoteDemonitorResolution

pub enum RemoteMonitorFailure:
    case resource_exhausted
    case invalid
    case stale
    case revoked
    case shutdown
    case runtime_error

pub enum RemoteMonitorStatus<M>:
    case monitoring(MonitorRef<M>)
    case target_exited(MonitorRef<M>)
    case not_created(RemoteMonitorFailure)
    case pending(RemoteMonitorResolution<M>)
    case revoked_indeterminate

pub enum RemoteDemonitorStatus:
    case removed
    case terminal_won
    case suppressed
    case pending(RemoteDemonitorResolution)
    case invalid
    case stale
    case shutdown

pub func actor_monitor_remote<M>(target: ActorRef<M>)
    -> RemoteMonitorStatus<M>
pub func actor_monitor_remote_resolve<M>(
    resolution: consume RemoteMonitorResolution<M>,
    deadline: Instant
) -> RemoteMonitorStatus<M>
pub func actor_demonitor_remote<M>(
    monitor: consume MonitorRef<M>,
    flush: Bool
) -> RemoteDemonitorStatus
pub func actor_demonitor_remote_resolve(
    resolution: consume RemoteDemonitorResolution,
    deadline: Instant
) -> RemoteDemonitorStatus
```

These intrinsics require the current Actor entry and park cooperatively. A
remote monitor ID is exactly
`source_node_epoch:u64be || remote_monitor_counter:u64be`. The counter starts at
one, never wraps and is allocated only after source count, event credit, owner
index, record and local outbound-proxy byte credit are reserved. The destination
independently reserves its own proxy row after authenticated CREATE arrival and
before subject attachment; no cross-node reservation is assumed.

Creation is exactly one MONITOR_CREATE request and one MONITOR_ACK response on
ordered CONTROL, followed only by QUERY when that response is lost. There is no
monitor PREPARE, COMMIT, ABORT or REVOKE frame. Cancellation is the separate
MONITOR_CANCEL/MONITOR_CANCEL_ACK transaction and never substitutes for CREATE.

The source `MonitorRecordV1` REMOTE_OWNER half contains local owner, remote
subject, owner creation epoch, one reserved local system-event credit and owner
index; it has no subject index. While RESERVING, its token and subject creation
epoch are zero. A matching MONITOR_ACK fills both, and only then may the
source release-publish ACTIVE with a nonzero token. The destination
REMOTE_SUBJECT half contains remote owner, local subject, authenticated owner
creation epoch, local subject creation epoch, subject index and the same
token; it has no owner index or local event credit. The destination broker must
first reserve a generation-bound `RemoteMonitorProxyV1`. That row is the
persistent terminal-delivery obligation. Only then may RUNTIME_OWNER attach the
subject half and release-publish ACTIVE. Thus target cleanup cannot pass its
creator wait without either a subject half or a definite create failure.

After destination attachment, the token is:

```text
SHA256("tetra.actor.remote-monitor-token.v1\0" || cluster_digest_16 ||
       monitor_id_16 || owner_node_id_u32be || owner_node_epoch_u64be ||
       owner_actor_slot_u32be || owner_actor_generation_u64be ||
       owner_creation_epoch_u64be || subject_node_id_u32be ||
       subject_node_epoch_u64be || subject_actor_slot_u32be ||
       subject_actor_generation_u64be || subject_creation_epoch_u64be)
```

MONITOR_ACK carries every bound field and the token. The source validates it,
fills its REMOTE_OWNER half and release-publishes ACTIVE before returning
`monitoring`. If the target was already terminal, the destination returns a
token plus immutable terminal reason without a subject index; the source
fills the token and subject creation epoch before terminal publication,
immediately publishes its reserved DOWN and returns `target_exited`. The handle
remains valid for TD-005-RS demonitor/flush until that event closes it.

If target cleanup wins after subject attachment, it CAS-claims only the
REMOTE_SUBJECT half and hands an immutable token, complete identities and reason
to the proxy. The proxy release-publishes DOWN_PENDING before local reply. It
sends exactly one MONITOR_DOWN and retains the terminal receipt for 120 seconds.
MONITOR_ACK precedes MONITOR_DOWN on CONTROL and authenticated local IPC. The
source never applies DOWN to a RESERVING record before its matching ACK; a gap
closes RUNTIME_OWNER, terminalizes each ACTIVE remote owner half with
BROKER_SESSION_LOSS and resolves a zero-token RESERVING half as
`revoked_indeterminate` without DOWN.

For an ACTIVE remote monitor, route/node loss publishes RS
`SystemEvent.down` for the exact remote subject with `ExitReason` kind
NODE_DOWN=5 and code equal to NodeDownReason 1..8. A MONITOR_DOWN caused by the
subject itself carries the receiver's authenticated closed terminal reason.
Neither event is a NodeWatch event, and neither changes the ActorRef route.

Create, cancel and query are idempotent by monitor ID, token and both complete
Actor identities. Field mismatch closes CONTROL. A duplicate create returns the
same ACK, terminal receipt or definite failure. QUERY returns ACTIVE, TERMINAL,
CANCELED, EXPIRED or ABSENT from the retained proxy. A query observed during
RESERVING is held in that bounded proxy until one stable state exists; only the
source caller deadline creates `pending`. ABSENT proves no ACTIVE half only
while the 120-second source horizon and destination tombstone overlap. No query
manufactures a monitor or event.

Before CREATE reservation, the source revalidates the target ActorRef's
application route index, immutable mirror generation, node ID, node epoch and
complete Actor generation. A DOWN, REVOKED or later node epoch fails without a
record. Because route indices never rebind and MONITOR_CREATE carries the full
authenticated epoch, a stale ActorRef cannot retarget to a replacement node.

`actor_demonitor_remote` consumes the source handle. TD-005-RS owns the local
ACTIVE-versus-terminal CAS and exact `flush` suppression. A local cancel winner
stops renewal and sends MONITOR_CANCEL with its token. Receiver cancel removes
the exact subject index and proxy, then returns MONITOR_CANCEL_ACK. Terminal
already won returns TERMINAL_WON. A lost ACK returns a resolution ticket; it
does not restore the MonitorRef. At the 120-second resolution horizon, the
source has no visible relation or queued DOWN, returns `removed`, and the
receiver lease has already expired. Before that horizon, a caller deadline
returns `pending` with the same logical ticket.

The source renews each ACTIVE or unresolved remote monitor every two seconds in
the same lease batches as remote spawn. The destination expires it at ten
seconds, with deadline winning equality, removes the subject half and sends no
DOWN to the dead watcher. Owner Actor cleanup performs the same local cancel,
stop-renew and durable control enqueue. Source CONTROL or node loss terminalizes
all ACTIVE source REMOTE_OWNER halves with NODE_DOWN, closes each RESERVING
resolution indeterminately without an event and expires all destination
REMOTE_SUBJECT halves. A later epoch cannot reuse a monitor ID or token.

If MONITOR_ACK is lost, source does not know the token and therefore cannot
renew. The destination expires that unclaimed half at the same ten-second
deadline and retains EXPIRED for 120 seconds. A later source QUERY with zero
token and exact ID/identities maps EXPIRED to `revoked_indeterminate`, not
`not_created`. Only an authenticated ABSENT or explicit pre-attach failure maps
to `not_created`; neither claims that an attached half never briefly existed.

TD-005-W is the sole authority for Actor Wire bytes, frame IDs, roles, flags,
payload layouts, identity equality and status shapes. The table and rules below
are its exact lifecycle-facing projection; they cannot extend or override W.
Any mismatch invalidates this D decision before implementation. The consumed
Actor Wire registry is closed and role-bound:

| ID | Frame | Role |
| ---: | --- | --- |
| 10 | `SPAWN_PREPARE` | DATA |
| 11 | `SPAWN_PREPARED` | DATA |
| 12 | `SPAWN_CLAIM` | DATA |
| 13 | `SPAWN_ACK` | DATA |
| 14 | `SPAWN_NACK` | DATA |
| 15 | `SPAWN_QUERY` | DATA |
| 16 | `SPAWN_REVOKE` | CONTROL |
| 17 | `LEASE_RENEW` | CONTROL |
| 18 | `LEASE_TERMINAL` | CONTROL |
| 19 | `MONITOR_CREATE` | CONTROL |
| 20 | `MONITOR_ACK` | CONTROL |
| 21 | `MONITOR_CANCEL` | CONTROL |
| 22 | `MONITOR_CANCEL_ACK` | CONTROL |
| 23 | `MONITOR_DOWN` | CONTROL |
| 24 | `MONITOR_QUERY` | CONTROL |
| 25 | `MONITOR_STATUS` | CONTROL |

All use Actor Wire SYSTEM; response frames also use RESPONSE. No listed frame is
legal on the other role. Actor Wire IDs 1..9 retain their existing meanings.
CONTROL processes heartbeat/down/revocation before lease and monitor work, and
one monitor turn cannot consume a heartbeat reservation.

The per-frame Actor Wire rules are exhaustive:

- SPAWN_PREPARE payload is `RemoteSpawnRequestHeaderV1 || state`, 320..65,536
  bytes. First attempt flags are SYSTEM|HAS_TTL=9; retries 2..10 use
  SYSTEM|RETRY|HAS_TTL=11. TTL is 30,000, source Actor and creation epoch are
  nonzero, destination Actor is zero, message ID equals spawn ID, and stream,
  sequence, correlation and outer status/detail are zero.
- SPAWN_PREPARED, SPAWN_ACK and SPAWN_NACK carry exactly
  `RemoteSpawnReceiptV1[192]`, flags SYSTEM|RESPONSE=5, message ID equal to spawn
  ID, zero Actor/creation/stream/sequence/correlation/TTL/attempt and zero outer
  status/detail. Their payload status and nonzero rules are section 14 authority.
- SPAWN_CLAIM, SPAWN_QUERY and SPAWN_REVOKE carry exactly
  `RemoteSpawnControlV1[128]`, flags SYSTEM=1, nonzero source Actor and creation
  epoch, zero destination Actor, message ID equal spawn ID and every other
  delivery field zero.
- LEASE_RENEW carries `RemoteLeaseRenewBatchV1[96..65,504]`, flags SYSTEM=1
  and zero Actor, creation, stream, sequence, message, correlation, TTL, attempt
  and outer status/detail. LEASE_TERMINAL similarly carries exactly
  `RemoteLeaseStatusV1[96]` with flags SYSTEM|RESPONSE=5.
- MONITOR_CREATE, MONITOR_CANCEL and MONITOR_QUERY carry exactly
  `RemoteMonitorCommandV1[160]`, flags SYSTEM=1, complete nonzero owner and
  subject Actors, owner creation epoch and message ID equal monitor ID. All
  delivery and outer status/detail fields are zero.
- MONITOR_ACK, MONITOR_CANCEL_ACK, MONITOR_DOWN and MONITOR_STATUS carry exactly
  `RemoteMonitorReceiptV1[192]`, flags SYSTEM|RESPONSE=5, message ID equal to
  monitor ID and zero header Actor/creation fields. All delivery and outer
  status/detail fields are zero.

Each schema prefix names that exact payload schema. Actor Wire payload digest
covers the exact bytes, and the negotiated generated schema registry contains
one full matching digest. No system frame accepts a Sendable user row, a
different payload type, an unspecified nonzero field or another flag value.

## 8D. Affine resolution ownership and drop glue

`RemoteSpawnResolution`, `RemoteMonitorResolution` and
`RemoteDemonitorResolution` are affine, non-Copy, non-Sendable and
non-serializable. Their common Linux-x64 representation is
`RemoteResolutionHandleV1`, 16 bytes aligned to eight:

| Offset | Field |
| ---: | --- |
| 0 | `object_handle:u64` |
| 8 | `kind:u32` |
| 12 | `reserved_zero:u32` |

Kinds are SPAWN=1, MONITOR_CREATE=2 and MONITOR_CANCEL=3. `object_handle` is
the nonzero generation-tagged handle of the kind-selected supervisor, relation
or local control obligation; a handle is never interpreted before kind,
generation and owning Actor creation epoch validate. The generic source types
also carry their compiler-known descriptors; a physical handle cannot transmute
`S`, `M` or one resolution kind.

Resolve consumes its input before the runtime call. If the caller deadline wins
before the absolute horizon, the runtime returns the same logical record in one
new affine `pending` value and invalidates the consumed representation. Every
terminal result closes the record and returns no handle. A second resolve, copy,
use after consume, wrong-kind drop or forged generation is rejected by the
compiler when statically visible and fail-stops as ABI corruption if produced by
unsafe/native code.

Compiler drop glue calls:

```text
__tetra_actor_remote_resolution_drop_v1(
  object_handle:u64, kind:u32, reserved_zero:u32
) -> i32 RawCallStatusV1
```

for every normal scope exit, early return, throw, cancellation and language
unwind that still owns a resolution. SPAWN drop validates the supervisor,
stops renewal, durably enqueues generation-bound REVOKE, releases encoded credit
and drops quarantined `S` exactly once; it never returns `S`. MONITOR_CREATE drop
stops renewal, enqueues exact CANCEL and closes its still-invisible local
record/credit after the control obligation is durable. MONITOR_CANCEL drop keeps
the broker obligation/tombstone alive, releases only the local resolution and
lets the exact ten-second receiver lease prove bounded cleanup.

Drop glue cannot unwind or allocate. A raw non-OK result invokes
`exit_group(70)` after the local node epoch is made terminal. Foreign unwinding
across a Tetra frame is forbidden. Immediate process kill cannot execute drop;
RUNTIME_OWNER loss closes CONTROL and the destination lease expires fail-closed.
Panic/unwind tests must prove one glue call, one quarantine release and one
generation-bound cancel/revoke obligation.

## 9. Peer-session and reconnect lifecycle

`PeerSessionV1` lifecycle is:

```text
FREE -> RESERVED -> CONNECTING -> TLS_HANDSHAKE -> HELLO -> ACTIVE
ACTIVE -> DRAINING -> CLOSING -> CLOSED -> FREE(next generation)
CONNECTING|TLS_HANDSHAKE|HELLO -> CLOSED -> FREE(next generation)
any nonterminal state -> REVOKED -> FREE(next generation) or RETIRED
```

Only the distribution owner mutates session control. The reactor owns socket
readiness and raw I/O but returns immutable events. TLS/codec workers own only
one pre-reserved job until result publication. HELLO admission verifies the
exact TLS 1.3 profile, SAN, signed member, route, role, peer epoch, all protocol
digests and the exporter binding before ACTIVE.

The session binding is:

```text
SHA256("tetra.actor.peer-session.v1\0" ||
       TLS-Exporter("EXPORTER-Tetra-Actor-v1", 32) ||
       role_u16be || initiator_u16be ||
       smaller_node_id_u32be || smaller_node_epoch_u64be ||
       larger_node_id_u32be || larger_node_epoch_u64be ||
       membership_jcs_sha256 || route_jcs_sha256 ||
       actor_wire_physical_abi_sha256)
```

A second connection of an occupied role is rejected. Replacement is admitted
only after the old fd is detached, all reactor directions are empty and the
old session is CLOSED or REVOKED. A socket number, TLS object pointer or
arrival order is never a tie-break.

One reconnect round has at most ten attempts and 30 seconds elapsed. A connect
or TLS handshake leg has a five-second absolute deadline. After round
exhaustion the route remains DOWN for a 30-second cooldown. If the signed row
is still ACTIVE and admission is open, one later round may start; no queued
attempt or timer survives the round. DRAINING and REVOKED never start a round.
Reconnect round starts at one, increments once per started round and never
wraps; exhaustion retires the broker-local route. Outage-generation wrap does
the same before state publication.

For reconnect attempt `a` in 2..10:

```text
cap_ns(a) = min(5_000_000_000, 100_000_000 << (a - 2))
jitter_ns = first_u64be(HMAC-SHA256(retry_key,
    "tetra.actor.reconnect-jitter.v1\0" ||
    route_index_u32be || outage_generation_u64be || role_u16be ||
    round_u32be || attempt_u32be)) mod (cap_ns(a) + 1)
```

`retry_key` is a process-private CSPRNG value created before network admission.
The promotable profile never reads it from environment or evidence. A
nonpromoting deterministic test profile may inject a fixed key and carries a
different profile digest.

## 10. Delivery-stream semantics

A stream key is direction plus the complete local and remote Actor identities
and immutable route identity. The source allocates a nonzero nonwrapping
`stream_epoch` from the node-epoch-local counter. Sequence begins at one and
increments once per admitted MESSAGE. The message ID remains the TD-005-W
`source_node_epoch:u64 || message_counter:u64`. Counter exhaustion closes the
local node epoch before another send.

The sender retains the original `RemoteCopySafeV1` value provisionally in its
parked Actor continuation. `DeliveryRecordV1` owns only an independently
encoded copy. Before network handoff, cancellation, shutdown, validation or
resource failure releases that copy and returns the unchanged original with a
definite local status.

The ambiguity boundary is the full-control CAS
`QUEUED -> HANDED_OFF` by the DATA write owner, after complete frame and
session validation and before the first socket write. From that point:

- a valid ACK commits the source and returns `sent`;
- a valid NACK returns its definite status and the original source;
- ACK loss, cancellation, shutdown, route DOWN or the 30-second absolute
  deadline returns `delivery_indeterminate` and the original source;
- no retry occurs after the source call returns.

The same record, message ID, sequence, stream epoch and payload digest are used
for every attempt. Attempt one is immediate. At most ten attempts occur before
the original absolute 30-second deadline. An attempt never moves the ambiguity
boundary backward.

The receiver authenticates frame, route, node and Actor generations, TTL,
schema, the TD-005-W privacy composite, whole-composite payload digest, stream
and all credits before `RECEIVED_PENDING`. MESSAGE bytes 0..79 are the exact
privacy envelope and bytes 80..N are the encoded value selected by the header
schema prefix. It validates the envelope and local purpose intersection before
mailbox/decode reservation and does not decode an out-of-order payload into
Actor-owned storage. Only the next sequence enters COMMITTING. ACK is constructed only
after mailbox owner commit yields a nonzero process-global receiver commit
sequence.

RUNTIME_OWNER local IPC uses the TD-008-SP1 header and ApplicationPrefix. Its
closed `op_id` values are OUTBOUND_MESSAGE=1, INBOUND_MESSAGE=2,
ROUTE_STATE=3, LOCAL_STATUS=4, ROUTE_RESOLVE=5, OUTBOUND_SPAWN=6,
INBOUND_SPAWN=7, SPAWN_CONTROL=8, OUTBOUND_MONITOR=9, INBOUND_MONITOR=10,
MONITOR_CONTROL=11, LEASE_RENEW=12 and LEASE_TERMINAL=13.
OUTBOUND_MESSAGE and INBOUND_MESSAGE request bodies are the exact four-byte
stream prefix plus TD-005-W header/payload, at most 65,796 bytes. Their
ApplicationPrefix `object_handle` is respectively the runtime completion cookie
or broker delivery-record generation handle. A response must echo request ID,
operation and object handle.

OUTBOUND_SPAWN carries SPAWN_PREPARE, SPAWN_CLAIM or SPAWN_QUERY from runtime
to broker. INBOUND_SPAWN carries those requests or SPAWN_REVOKE from broker to
runtime. SPAWN_CONTROL carries only SPAWN_PREPARED, SPAWN_ACK, SPAWN_NACK or a
generation-matching local cleanup result. Their object handle is respectively a
`RemoteLeaseSupervisorV1` or `RemoteSpawnRecordV1` handle.

OUTBOUND_MONITOR carries MONITOR_CREATE, MONITOR_CANCEL or MONITOR_QUERY from
the owner runtime. INBOUND_MONITOR carries those operations or MONITOR_DOWN to
the subject/owner runtime. MONITOR_CONTROL carries only the corresponding ACK
or STATUS. Its object handle is a generation-matching MonitorRecord or
`RemoteMonitorProxyV1` handle. LEASE_RENEW carries only a complete validated
`RemoteLeaseRenewBatchV1`; LEASE_TERMINAL carries one
`RemoteLeaseStatusV1`. No body is interpreted before the local role, direction,
operation, body size and handle kind all validate.

An INBOUND_MESSAGE response is exactly `DeliveryReceiptV1[64]`. RUNTIME_OWNER
commits the mailbox before producing an ACK receipt. The broker validates the
session generation, request, object handle, message ID, stream epoch, sequence,
status/detail pair and commit sequence, commits its dedup row, then sends the
network ACK. A definite pre-commit response follows the same order for NACK.
Runtime-owner loss before a valid response never synthesizes NACK or ACK; the
remote sender can reach only its existing indeterminate deadline.

An OUTBOUND_MESSAGE definite response carries `DeliveryReceiptV1[64]`.
Pre-handoff local failure or local `delivery_indeterminate=8` uses a zero-byte
body and the local status in ApplicationPrefix; value 8 never enters an Actor
Wire record. ROUTE_STATE is a server event with body `RouteStateEventV1[128]`
and zero object handle. ROUTE_RESOLVE uses `RouteResolveV1[192]` and zero object
handle. LOCAL_STATUS uses the exact control request/response bodies and is the
sole operation legal for LOCAL_STATUS sessions. Any body, role, direction or
handle mismatch closes the local session before Actor owner mutation.

## 11. Reorder, deduplication, retry and reclamation

Each stream has a 64-sequence receive window. `sequence_base` is the next
unresolved sequence and `reorder_bitmap` bit `n` represents
`sequence_base + n`. Delivery rows form a singly linked per-stream list, so a
lookup scans at most 64 records. A frame above `base + 63` receives a definite
`RESOURCE_EXHAUSTED/RESOURCE_CREDIT` NACK and fails the stream. The same
sequence with a different message ID or payload digest is protocol corruption
and closes DATA.

When the base record exists, the owner processes records strictly in ascending
sequence. Successful mailbox commit creates a COMMITTED_ACK dedup row. A
definite pre-commit failure creates a DEFINITE_NACK row. Either resolution
advances the base; only successful acceptance is included in FIFO delivery.
If a gap remains for five seconds, the stream fails, every uncommitted buffered
row receives or caches a definite `STALE/TARGET_LIFECYCLE` outcome, and no
mailbox mutation occurs for those rows.

Each stream owns one red-black tree rooted at `dedup_head_index` and keyed by
the unique sequence. Lookup also validates exact stream handle, stream epoch,
message ID and payload digest. A committed duplicate returns the cached ACK and
is not enqueued. A duplicate definite failure returns the cached NACK. A
sequence with another message ID or payload digest closes the stream.

The tree has at most 4,096 rows, height at most 24 and at most 25 comparisons
per lookup. Insert/delete use at most two/three rotations. The owner uses one
fixed `[32]u32` ancestor scratch and no recursion. `DedupEntryV1.links` packs
`left_index_plus_one` in bits 0..19, `right_index_plus_one` in 20..39,
`expiry_next_index_plus_one` in 40..59, RED in bit 60 and zero in 61..63.
Index 524,288 is representable; zero means no link. Every followed row must
match the current stream handle and generation before another link is read.
Tree rewrites preserve expiry bits; wheel rewrites preserve tree/color bits;
bits 61..63 are checked before either mutation.

The exact tree algorithm is CLRS red-black with zero link as a black null and
an always-black nonzero root. Unsigned sequence is the sole comparison key.
Equality performs identity/digest validation and returns the cached result or
protocol error; it never inserts a second row.

Insertion creates a red leaf. With parent on the left, it applies in order:
red uncle recolor and repeat at grandparent; black uncle plus inner child left
rotation at parent; then parent-black/grandparent-red and right rotation at
grandparent. Parent-on-right uses the exact mirror. Root becomes black last.
Deletion chooses the minimum of the right subtree as successor when both
children exist. A removed black node applies the standard sibling cases in
order: red sibling rotation; black sibling with two black children recolor and
ascend; black sibling with red near/black far child rotate sibling; then copy
parent color to sibling, blacken parent/far child and rotate parent. The right
case is the exact mirror. Root becomes black last.

A left rotation writes `x.right = y.left`, then `y.left = x`, then the saved
parent link or local root to `y`; a right rotation mirrors those three writes.
All recolors occur at the case position listed above. A fixed 32-entry ancestor
array supplies parent links; recursion and a parent field are forbidden. The
owner mutates a local root variable and publishes `dedup_head_index` only after
fixup, then publishes count. Insertion publishes the wheel head/count last.
Maintenance pops wheel head/count first, performs tree deletion, publishes
tree root/count, clears the row and only then publishes it to the free list.

All credit, bucket-epoch, row and ancestor bounds are proved before the first
link write. After that write no recoverable failure exists; an impossible link,
color, depth or rotation bound exits 70 without rollback or free. Golden
structures are empty; `[1]`; inserts `[1,2,3]`, `[3,2,1]` and `[1,3,2]`, each
ending black root 2 with red children 1 and 3; plus insert 1..4096, delete odd
ascending, then even descending. Producer and independent validator emit and
compare every packed-link/root/color transition for those vectors.

Dedup rows are logically live exactly until `expires_ns`, 120 seconds after
resolution. Before any lookup, the owner sets `logical_expiry_cutoff_ns=t` in
O(1). A row with `expires_ns <= t` has no cached-receipt authority even while
physically linked. A matching old frame receives definite
STALE/TARGET_LIFECYCLE and is not reinserted. This defines the dedup-window
boundary without scanning a bucket.

Physical expiry uses `DedupWheelV1`, 121 one-second buckets. A row's checked
bucket epoch is `ceil(expires_ns / 1_000_000_000)` and its bucket index is epoch
modulo 121. One nonempty bucket contains only one exact epoch. Insertion pushes
the row at the bucket head. A different nonzero epoch in the target bucket
returns RESOURCE_EXHAUSTED before row allocation and queues maintenance; epochs
are never mixed.

A maintenance continuation is priority 8 and pre-reserves one unique queue
cell. One turn scans exactly 121 bucket headers, chooses the smallest nonzero
epoch not greater than `floor(t / 1_000_000_000)`, and unlinks at most 1,024
head rows. Each row is removed from its stream red-black tree before free-list
publication. A maximum 524,288-row bucket therefore takes exactly 512
continuation turns. If more expired rows remain, the owner release-requeues the
same unique continuation after yielding; priority 1..7 work always wins first.

Expired physical rows remain charged to per-stream/global counts until their
bucket-head maintenance turn reclaims them. Ordinary lookup never unlinks or
reuses a row. If the free list or target epoch bucket is unavailable, new
delivery fails before decode instead of draining extra rows synchronously. This
preserves heartbeat/session liveness under a maximum bucket while guaranteeing
progress during idle time.

Outbound retry attempt `a` in 2..10 uses:

```text
cap_ns(a) = min(5_000_000_000, 100_000_000 << (a - 2))
jitter_ns = first_u64be(HMAC-SHA256(retry_key,
    "tetra.actor.delivery-jitter.v1\0" ||
    message_id_16 || stream_epoch_u64be || sequence_u64be ||
    attempt_u32be)) mod (cap_ns(a) + 1)
```

The retry deadline is the lesser of `now + jitter_ns` and the original
30-second deadline. A 301-bucket, 100-millisecond wheel holds at most the
4,096 live delivery rows; an exact nanosecond deadline is rechecked on dequeue.

A stream enters TOMBSTONE only after delivery, retry and reorder counts are
zero. It remains 120 seconds after its last receipt/dedup reference. It returns
to FREE only after all dedup rows are removed. Reopening the same Actor pair
uses a new stream epoch. Epoch exhaustion retires the key. An old frame cannot
resurrect a reclaimed stream.

## 12. ACK/NACK numeric ABI

TD-005-W `WireStatusV1` and `WireDetailV1` are consumed without renumbering:

| Status | Value | Only legal detail |
| --- | ---: | --- |
| `OK` | 0 | 0, ACK only |
| `MAILBOX_FULL` | 1 | `MAILBOX_COUNT=1` or `MAILBOX_BYTES=2` |
| `MESSAGE_TOO_LARGE` | 2 | `DECODE_LIMIT=3` |
| `TARGET_EXITED` | 3 | `TARGET_LIFECYCLE=5` |
| `INVALID` | 4 | `SCHEMA=4` |
| `STALE` | 5 | `TARGET_LIFECYCLE=5` |
| `PROTOCOL_MISMATCH` | 6 | `SCHEMA=4` |
| `RESOURCE_EXHAUSTED` | 7 | `RESOURCE_CREDIT=6` |
| `RUNTIME_ERROR` | 9 | `INTERNAL=9` |
| `CANCELED` | 10 | `CANCEL=7` |
| `SHUTDOWN` | 11 | `SHUTDOWN=8` |

Numeric status 8 is local `delivery_indeterminate` and is forbidden on the
wire. ACK has nonzero `receiver_commit_sequence` and zero detail digest. NACK
has zero commit sequence, one nonzero legal status/detail pair and the
nonzero first 16 bytes of SHA-256 over
`"tetra.actor.wire-detail.v1\0" || status_u32be || detail_u32be`. A zero hash
prefix is fatal encoder failure and is never replaced by another value. A
broker may synthesize NACK only while it proves the record never crossed
HANDED_OFF toward the receiver. After handoff, a missing receipt can produce
only local indeterminate at deadline.

## 13. Broker control, health, drain and deployment rollback

Production control uses TD-008-SP1 launcher-control IPC and the exact
`BrokerControlRequestV1` body. The closed operations are:

TD-008-TB normatively supersedes the TD-008-SP1 sentence that allowed a
launcher-control right only for `INSTALL_AUTHORITY_BUNDLE`. The complete v1
receive allowlist is operation 2 for a public authority bundle and operation 6
for the secret-bearing credential bundle; every other operation forbids rights.

| Value | Operation | Required input |
| ---: | --- | --- |
| 1 | `STATUS` | no fd, zero object/binding fields |
| 2 | `INSTALL_AUTHORITY_BUNDLE` | one sealed bundle memfd |
| 3 | `BEGIN_DRAIN` | candidate artifact digest and 30-second deadline |
| 4 | `DRAIN_STATUS` | no fd |
| 5 | `SHUTDOWN_DRAINED` | root must already be DRAINED |
| 6 | `INSTALL_TLS_CREDENTIAL_ADOPT` | one sealed credential memfd |
| 7 | `CONFIRM_TLS_CREDENTIAL_SENDER_CLOSED` | operation-6 binding, no fd |

Each authenticated launcher connection starts `request_generation` at one and
accepts only exact increments; zero, skip, replay and wrap close it. STATUS and
DRAIN_STATUS use zero `expected_root_generation`; every mutation uses the
zero-extended current root generation and fails STALE before mutation when it
differs. Request flags and fields not named for the operation are zero.
INSTALL_AUTHORITY_BUNDLE uses `operation_timeout_ns=5_000_000_000`, nonzero
authority bytes/digest and a zero operation binding; its enclosing
`TetraIPCHeaderV1` sets `HAS_FD`. BEGIN_DRAIN uses
`operation_timeout_ns=30_000_000_000`, a nonzero candidate artifact digest in
the operation binding and zero object fields. Operations 6 and 7 use
`operation_timeout_ns=5_000_000_000`, identical nonzero credential bytes,
public-bundle digest and handoff nonce, plus the same nonzero root generation
and `ApplicationPrefixV1.absolute_monotonic_deadline_ns`; only operation 6's
enclosing header sets `HAS_FD`. Every `BrokerControlRequestV1.flags` value is
zero in v1. The absolute deadline is selected before operation 6 and operation
7 cannot extend it. The other operations use zero timeout.

Operations 6 and 7 are construction-owner-only, legal only as request
generations two and three immediately after successful initial operation 2 on
the same authenticated session. No interleaving, retry or root-generation
change is legal. Operation 6 returns OK with credential validity clear after
the child closes its received fd. Operation 7 returns OK only after the launcher
has closed its sole original and the child release-publishes credential validity.

`BrokerControlStatusV1` is closed: OK=0, INVALID=1, UNAUTHENTICATED=2,
STALE=3, RESOURCE_EXHAUSTED=4, NOT_READY=5, BUSY=6, FAILED=7, DEADLINE=8 and
SHUTDOWN=9. A response echoes request generation. Its root generation is the
zero-extended high 32 bits of root control. OK has a zero detail digest; a
failure detail is the first 16 bytes of SHA-256 over
`"tetra.actor.broker-control-detail.v1\0" || status_u32be`.

Readiness bits are AUTHORITY_VALID=1, LOCAL_MEMBER_ACTIVE=2, CONTROL_BOUND=4,
DATA_BOUND=8, ADMISSION_OPEN=16, AUDIT_HEALTHY=32, RUNTIME_OWNER_BOUND=64 and
TLS_CREDENTIAL_VALID=128. Unrecognized bits are zero. Ready is true exactly when
lifecycle is READY and all eight bits are set, for an exact ready mask of 255.

There is no remote control frame, unauthenticated HTTP endpoint or
environment-triggered operation. Liveness means the control owner has
completed a loop within two seconds and no fatal invariant has failed.
LOCAL_STATUS may send only the exact STATUS request and receives the same
redacted response; any other operation closes that session before dispatch.
Readiness means authority documents are valid, the local signed member is
ACTIVE, the TD-008-TB credential is ACTIVE, both listeners are bound to signed
endpoints, admission is open and the audit writer and RUNTIME_OWNER are healthy.
Peer outages alone do not make the local broker unready.

The production broker is the separate non-migrating Rust static PIE frozen by
`P75-LINUX-X64-CET-PROFILE-V1`. Its main pthread is the only nonblocking epoll
reactor and sole table/lifecycle writer. Before listener bind it creates exactly
`C=max(1,min(4,affinity_count,quota_count))` fixed glibc pthread crypto workers,
where affinity and cgroup quota come from one validated frozen snapshot. Each
worker has an exact 2,097,152-byte clone-visible normal stack and matched Linux
shadow stack. There is no dedicated authority, audit, per-connection, async,
Tokio, fiber or transient thread. Redacted audit is sent through one bounded
nonblocking authenticated descriptor; backpressure clears `AUDIT_HEALTHY` and
closes new admission without blocking lifecycle progress or dropping a record.

The authenticated control ring has 1,024 cells and the TLS/crypto work and
result rings have 256 each. A crypto admission reserves a result cell before
publishing work. The reactor transfers exclusive
`{session_slot,session_generation,tls_substate_generation}` ownership to one
worker; it cannot touch that TLS substate or reuse the slot until one validated
result returns. The 257th crypto operation receives bounded backpressure and no
hidden allocation. Control receives one service quantum after at most eight
data/crypto completions.

The Go implementation is `GO_ORACLE_ONLY`: it replays the same language-neutral
wire/state corpus and verifies launch bytes but is excluded from release broker
symbols and cannot bind a production listener, parse production peer TLS, own
private key material or produce broker PASS evidence. The legacy `net.Listener`
plus per-connection goroutine implementation remains diagnostic only.

The Node Agent is a distinct helper process and never links memrt or enters a
Tetra WorkerBinding. Its logical reactor is not a second reactor in the
application process. The application uses only its TD-002 Kernel reactor for
the authenticated local IPC descriptor. Both processes remain inside the
release evidence cgroup and are measured separately.

BEGIN_DRAIN linearizes by release-closing local-app, stream, peer-accept and
dial admission. CONTROL heartbeats and receipt processing remain live.
Pre-handoff sends complete with SHUTDOWN and retain source ownership.
Post-handoff sends may receive ACK/NACK until their existing deadline; at the
30-second drain deadline all unresolved records become indeterminate. Inbound
records already COMMITTING wait for the exact runtime receipt or owner loss.
RECEIVED_PENDING rows not yet sent to RUNTIME_OWNER receive definite SHUTDOWN
without mailbox commit. Sessions send CLOSE, detach, and close only after
outbound receipt queues are empty. A graceful local drain sends exactly one
NODE_DOWN on each active CONTROL role before CLOSE. DRAINED requires zero
sessions, streams, delivery rows, descriptors, queued buffers and local
sessions plus a flushed redacted audit sequence. No force-free path exists.

Broker lifecycle is:

```text
UNINITIALIZED -> PREFLIGHT -> STARTING -> READY -> DRAINING -> DRAINED
DRAINED -> SHUTDOWN
PREFLIGHT|STARTING -> FAILED_PRE_READY
READY|DRAINING -> FAILED_POST_READY
```

A candidate first runs PREFLIGHT without listeners, peer sessions, private-key
use or authority publication. If preflight fails, the prior process is not
drained. A process restart always uses a new nonzero node epoch and a strictly
newer signed membership/route bundle. A rollback after authority cutover also
uses a newer node epoch and newer signed bundle; it never rolls back a
snapshot, reuses a node epoch, revives the prior TLS session or silently starts
the plaintext artifact. Actual signing and publication of that bundle remain
external credentialed actions.

## 14. Exact physical layouts

All in-process layouts below are Linux-x64 little-endian and aligned as stated.
Pointer fields are zero or process-local and are never serialized. Every
reserved byte is zero. Every handle is
`generation:u32 << 32 | slot_plus_one:u32`. Zero halves reject.

`ActorDistributionRootV1` is 256 bytes, aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `struct_bytes:u32 = 256` |
| 8 | `control:atomic_u64` |
| 16 | `cluster_id[16]` |
| 32 | `local_node_id:u32` |
| 36 | `reserved_zero0:u32` |
| 40 | `local_node_epoch:u64` |
| 48 | `authority_epoch:atomic_u64` |
| 56 | `membership_version:atomic_u64` |
| 64 | `route_version:atomic_u64` |
| 72 | `revocation_version:atomic_u64` |
| 80 | `membership_view_ptr:atomic_u64` |
| 88 | `route_table_ptr:u64` |
| 96 | `node_table_ptr:u64` |
| 104 | `session_table_ptr:u64` |
| 112 | `stream_table_ptr:u64` |
| 120 | `delivery_table_ptr:u64` |
| 128 | `dedup_table_ptr:u64` |
| 136 | `timer_wheel_ptr:u64` |
| 144 | `command_queue_ptr:u64` |
| 152 | `result_queue_ptr:u64` |
| 160 | `network_committed:atomic_u64` |
| 168 | `dedup_committed:atomic_u64` |
| 176 | `commit_sequence:atomic_u64` |
| 184 | `message_counter:atomic_u64` |
| 192 | `stream_epoch_counter:atomic_u64` |
| 200 | `outage_counter:atomic_u64` |
| 208 | `profile_digest[32]` |
| 240 | `spawn_counter:atomic_u64` |
| 248 | `remote_monitor_counter:atomic_u64` |

Root states are UNINITIALIZED=0, PREFLIGHT=1, STARTING=2, READY=3,
DRAINING=4, DRAINED=5, FAILED_PRE_READY=6, FAILED_POST_READY=7 and
SHUTDOWN=8.

`AuthorityViewHeaderV1` is 256 bytes, aligned to 64, with two fixed slots:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `view_sequence:u64` |
| 16 | `node_count:u32` |
| 20 | `route_count:u32` |
| 24 | `revocation_count:u32` |
| 28 | `reserved_zero0:u32` |
| 32 | `authority_epoch:u64` |
| 40 | `membership_version:u64` |
| 48 | `route_version:u64` |
| 56 | `revocation_version:u64` |
| 64 | `authority_digest[32]` |
| 96 | `membership_digest[32]` |
| 128 | `route_digest[32]` |
| 160 | `revocation_digest[32]` |
| 192 | `profile_digest[32]` |
| 224 | `reserved_zero1[32]` |

View states are FREE=0, STAGING=1, ACTIVE=2 and RETIRED=3. Only the owner
dereferences a slot or changes control.

`MembershipNodeSlotV1` is 320 bytes, aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `node_id:u32` |
| 12 | `route_index:u32` |
| 16 | `node_epoch:u64` |
| 24 | `membership_version:u64` |
| 32 | `authority_epoch:u64` |
| 40 | `route_version:u64` |
| 48 | `heartbeat_counter:atomic_u64` |
| 56 | `last_heartbeat_ns:atomic_u64` |
| 64 | `suspect_deadline_ns:u64` |
| 72 | `down_deadline_ns:u64` |
| 80 | `control_session_handle:atomic_u64` |
| 88 | `data_session_handle:atomic_u64` |
| 96 | `outage_generation:u64` |
| 104 | `last_state_sequence:u64` |
| 112 | `membership_digest[32]` |
| 144 | `route_digest[32]` |
| 176 | `leaf_spki_digest[32]` |
| 208 | `capability_digest[32]` |
| 240 | `address[16]` |
| 256 | `control_port:u16` |
| 258 | `data_port:u16` |
| 260 | `membership_status:u16` |
| 262 | `flags:u16` |
| 264 | `reserved_zero0[8]` |
| 272 | `timer_handle:u64` |
| 280 | `reserved_zero[40]` |

Node states are FREE=0, INSTALLING=1, CONNECTING=2, ACTIVE=3, DRAINING=4,
SUSPECT=5, DOWN=6, REVOKED=7 and RETIRED=8. Signed membership values are
ACTIVE=1 and DRAINING=2. Flags are SELF=1 and READINESS_BLOCKED=2.

`ActorRouteEntryV1` is 128 bytes, aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `route_index:u32` |
| 12 | `node_id:u32` |
| 16 | `node_epoch:u64` |
| 24 | `node_slot_handle:atomic_u64` |
| 32 | `membership_version:u64` |
| 40 | `authority_epoch:u64` |
| 48 | `cluster_digest[16]` |
| 64 | `route_identity_digest[32]` |
| 96 | `capability_digest[32]` |

Route states are FREE=0, INSTALLING=1, LIVE=2, DRAINING=3, DOWN=4,
REVOKED=5 and RETIRED=6. A visible route never returns to FREE.

`RouteLookupIndexV1` is exactly 262,144 consecutive little-endian `u32`
buckets, 1,048,576 bytes total, aligned to 64. There is one broker instance and
one distinct instance per application runtime. No instance is shared across a
process boundary.

`ApplicationRouteMirrorEntryV1` is 128 bytes, aligned to 64, and exists only
in an application runtime:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `route_index:u32` |
| 12 | `node_id:u32` |
| 16 | `node_epoch:u64` |
| 24 | `state_sequence:u64` |
| 32 | `membership_version:u64` |
| 40 | `broker_session_generation:u64` |
| 48 | `cluster_digest[16]` |
| 64 | `route_identity_digest[32]` |
| 96 | `capability_digest[32]` |

Mirror states are FREE=0, INSTALLING=1, LIVE=2, DRAINING=3, DOWN=4,
REVOKED=5 and RETIRED=6. Capacity is 131,071 remote entries per application;
index zero remains local. The application completion owner is its sole writer.

`RouteStateEventV1` is 128 bytes, aligned to eight and network-byte-order
inside one authenticated TD-008-SP1 local IPC payload:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `bytes:u16 = 128` |
| 4 | `event_kind:u32` |
| 8 | `state_sequence:u64` |
| 16 | `node_id:u32` |
| 20 | `reason:u32` |
| 24 | `node_epoch:u64` |
| 32 | `outage_generation:u64` |
| 40 | `membership_version:u64` |
| 48 | `cluster_digest[16]` |
| 64 | `route_identity_digest[32]` |
| 96 | `capability_digest[32]` |

Event kinds are ACTIVE=1, DRAINING=2, DOWN=3 and REVOKED=4. Reasons are
NONE=0, HEARTBEAT_TIMEOUT=1, CONTROL_LOSS=2, SELF_NODE_DOWN=3,
SIGNED_DRAIN=4, MEMBERSHIP_REMOVED=5, REVOCATION=6, PROTOCOL=7 and
BROKER_SESSION_LOSS=8. NONE is legal only for ACTIVE.

`RouteResolveV1` is 192 bytes, aligned to eight and network-byte-order:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `bytes:u16 = 192` |
| 4 | `status:u32` from `BrokerControlStatusV1` |
| 8 | `node_id:u32` |
| 12 | `reserved_zero0:u32` |
| 16 | `node_epoch:u64` |
| 24 | `membership_version:u64` |
| 32 | `cluster_digest[16]` |
| 48 | `route_identity_digest[32]` |
| 80 | `leaf_spki_digest[32]` |
| 112 | `capability_digest[32]` |
| 144 | `state:u32` using mirror-state values |
| 148 | `reason:u32` using route-event reasons |
| 152 | `state_sequence:u64` |
| 160 | `reserved_zero1[32]` |

A request sets status, membership version, digests, state, reason, sequence and
reserved fields to zero. A successful response echoes the nonzero request
identity and fills every other nonreserved field. An error response echoes only
cluster/node identity and sets all later fields zero.

`RemoteSpawnRequestHeaderV1` is 320 bytes, aligned to one and network-order.
It is followed by the exact 80-byte `RemotePrivacyEnvelopeV1` and then exactly
`state_bytes` encoded bytes inside the Actor Wire payload:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `header_bytes:u16 = 320` |
| 4 | `total_bytes:u32 = 400 + state_bytes` |
| 8 | `spawn_id[16]` |
| 24 | `source_actor_slot:u32` |
| 28 | `entry_id:u32` |
| 32 | `source_actor_generation:u64` |
| 40 | `source_node_epoch:u64` |
| 48 | `target_node_epoch:u64` |
| 56 | `state_bytes:u32` in 0..65,136 |
| 60 | `flags:u32 = 0` |
| 64 | `entry_contract_digest[32]` |
| 96 | `remote_entry_registry_digest[32]` |
| 128 | `state_schema_digest[32]` |
| 160 | `message_schema_digest[32]` |
| 192 | `runtime_config_digest[32]` |
| 224 | `capability_digest[32]` |
| 256 | `executable_digest[32]` |
| 288 | `encoded_state_digest[32]` |

Every digest is nonzero. The envelope starts at byte 320 and encoded state at
byte 400. `encoded_state_digest` is SHA-256 of only the encoded state; the Actor
Wire payload digest covers header, envelope and state in that order. A
zero-byte state is legal only when its generated descriptor has zero decoded
ownership. All duplicated outer-header node, Actor, ID, schema and epoch fields
must equal.

`RemoteSpawnReceiptV1` is 192 bytes, aligned to one and network-order:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `bytes:u16 = 192` |
| 4 | `status:u32` |
| 8 | `spawn_id[16]` |
| 24 | `receiver_state_sequence:u64` |
| 32 | `target_node_id:u32` |
| 36 | `target_actor_slot:u32` |
| 40 | `target_node_epoch:u64` |
| 48 | `target_actor_generation:u64` |
| 56 | `target_creation_epoch:u64` |
| 64 | `lease_token[32]` |
| 96 | `entry_contract_digest[32]` |
| 128 | `encoded_state_digest[32]` |
| 160 | `detail_digest[16]` |
| 176 | `reserved_zero[16]` |

Spawn statuses are SPAWNED=0, PREPARED=1, NOT_COMMITTED=2, ACTOR_LIMIT=3,
STATE_TOO_LARGE=4, INVALID_ENTRY=5, SCHEMA_MISMATCH=6,
RESOURCE_EXHAUSTED=7, TARGET_UNAVAILABLE=8, REVOKED=9, SHUTDOWN=10 and
RUNTIME_ERROR=11. PREPARED and SPAWNED require nonzero target Actor, root,
token and sequence fields plus zero detail. A NACK uses status 2..11, zero
target Actor/root/token and a nonzero detail digest. The detail digest is the
first 16 bytes of SHA-256 over
`"tetra.actor.remote-spawn-detail.v1\0" || status_u32be`; a zero prefix is
fatal encoder failure.

`RemoteSpawnControlV1` is 128 bytes, aligned to one and network-order:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `bytes:u16 = 128` |
| 4 | `operation:u32` |
| 8 | `spawn_id[16]` |
| 24 | `source_node_epoch:u64` |
| 32 | `target_node_epoch:u64` |
| 40 | `source_actor_slot:u32` |
| 44 | `reserved_zero:u32` |
| 48 | `source_actor_generation:u64` |
| 56 | `source_creation_epoch:u64` |
| 64 | `lease_token[32]` |
| 96 | `entry_contract_digest[32]` |

Operations are CLAIM=1, QUERY=2 and REVOKE=3. CLAIM requires a nonzero token.
QUERY may use zero token only before a PREPARED receipt. REVOKE may use zero
token only for the exact authenticated source identity and unresolved ID. All
other digests and identities are nonzero and exact.

`RemoteLeaseRenewBatchV1` is a 32-byte header followed by 1..1,023 exact
64-byte rows, network-order:

| Offset | Header field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `header_bytes:u16 = 32` |
| 4 | `total_bytes:u32 = 32 + 64 * row_count` |
| 8 | `batch_sequence:u64` |
| 16 | `source_node_epoch:u64` |
| 24 | `row_count:u32` |
| 28 | `reserved_zero:u32` |

Each row is:

| Offset | Row field |
| ---: | --- |
| 0 | `lease_kind:u16`, SPAWN=1 or MONITOR=2 |
| 2 | `reserved_zero:u16` |
| 4 | `owner_actor_slot:u32` |
| 8 | `owner_actor_generation:u64` |
| 16 | `owner_creation_epoch:u64` |
| 24 | `lease_sequence:u64` |
| 32 | `lease_token[32]` |

The receiver validates the whole batch, uniqueness and all tokens before
updating any deadline. Batch sequence starts at one per CONTROL session and is
exactly increasing. Per-lease sequence starts at one and must be strictly
greater, allowing a post-reconnect skip after uncertain socket handoff; replay
does not extend a deadline. Counter wrap terminalizes that lease before send.

`RemoteLeaseStatusV1` is 96 bytes, aligned to one and network-order:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `bytes:u16 = 96` |
| 4 | `lease_kind:u32`, SPAWN=1 or MONITOR=2 |
| 8 | `status:u32` |
| 12 | `reason_kind:u32` |
| 16 | `reason_code:i32` |
| 20 | `reserved_zero0:u32` |
| 24 | `lease_token[32]` |
| 56 | `object_id[16]` |
| 72 | `state_sequence:u64` |
| 80 | `reserved_zero1[16]` |

Statuses are ACTIVE=0, TERMINAL=1, EXPIRED=2, REVOKED=3 and NOT_ACTIVE=4.
LEASE_TERMINAL admits only 1..4. NOT_ACTIVE is legal only while the matching
120-second tombstone proves the token was never ACTIVE; otherwise absence is a
protocol error, not a synthesized result. TERMINAL carries one exact legal
TD-005-RS ExitReason; EXPIRED, REVOKED and NOT_ACTIVE require zero reason fields.

`RemoteMonitorCommandV1` is 160 bytes, aligned to one and network-order:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `bytes:u16 = 160` |
| 4 | `operation:u32` |
| 8 | `monitor_id[16]` |
| 24 | `owner_node_id:u32` |
| 28 | `subject_node_id:u32` |
| 32 | `owner_node_epoch:u64` |
| 40 | `subject_node_epoch:u64` |
| 48 | `owner_actor_slot:u32` |
| 52 | `subject_actor_slot:u32` |
| 56 | `owner_actor_generation:u64` |
| 64 | `subject_actor_generation:u64` |
| 72 | `owner_creation_epoch:u64` |
| 80 | `remote_monitor_token[32]` |
| 112 | `command_sequence:u64` |
| 120 | `reserved_zero[40]` |

Operations are CREATE=1, CANCEL=2 and QUERY=3. CREATE has zero token and command
sequence one. CANCEL and QUERY may use zero token only for the exact
authenticated owner identity and unresolved ID; otherwise they require the
exact nonzero token. Both use a strictly greater nonwrapping command sequence.
Outer header identities and monitor ID equal these fields.

`RemoteMonitorReceiptV1` is 192 bytes, aligned to one and network-order:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `bytes:u16 = 192` |
| 4 | `status:u32` |
| 8 | `monitor_id[16]` |
| 24 | `owner_node_id:u32` |
| 28 | `subject_node_id:u32` |
| 32 | `owner_node_epoch:u64` |
| 40 | `subject_node_epoch:u64` |
| 48 | `owner_actor_slot:u32` |
| 52 | `subject_actor_slot:u32` |
| 56 | `owner_actor_generation:u64` |
| 64 | `subject_actor_generation:u64` |
| 72 | `owner_creation_epoch:u64` |
| 80 | `subject_creation_epoch:u64` |
| 88 | `remote_monitor_token[32]` |
| 120 | `terminal_reason_kind:u32` |
| 124 | `terminal_reason_code:i32` |
| 128 | `state_sequence:u64` |
| 136 | `detail_digest[16]` |
| 152 | `reserved_zero[40]` |

Monitor statuses are ACTIVE=0, TERMINAL=1, CANCELED=2, ABSENT=3, EXPIRED=4,
RESOURCE_EXHAUSTED=5, INVALID=6, STALE=7, REVOKED=8, SHUTDOWN=9 and
RUNTIME_ERROR=10. ACTIVE has both creation epochs, token and sequence nonzero
and zero reason/detail. TERMINAL has the same identity/token plus a legal
nonzero reason. CANCELED and EXPIRED require both epochs/token and zero reason.
ABSENT and statuses 5..10 require zero subject creation epoch/token and zero
reason. Status 5..10 uses the first 16 bytes of SHA-256 over
`"tetra.actor.remote-monitor-detail.v1\0" || status_u32be`; other statuses use
zero detail. Every unspecified field combination rejects.

`RemoteSpawnRecordV1` is 256 bytes, aligned to 64 and broker-owned:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `spawn_id[16]` |
| 24 | `direction:u16` |
| 26 | `flags:u16` |
| 28 | `status:u32` |
| 32 | `source_node_epoch:u64` |
| 40 | `target_node_epoch:u64` |
| 48 | `source_actor_slot:u32` |
| 52 | `target_actor_slot:u32` |
| 56 | `source_actor_generation:u64` |
| 64 | `target_actor_generation:u64` |
| 72 | `source_creation_epoch:u64` |
| 80 | `target_creation_epoch:u64` |
| 88 | `deadline_ns:u64` |
| 96 | `lease_deadline_ns:u64` |
| 104 | `next_retry_ns:u64` |
| 112 | `payload_lease_handle:u64` |
| 120 | `runtime_object_handle:u64` |
| 128 | `lease_token[32]` |
| 160 | `entry_contract_digest[32]` |
| 192 | `encoded_state_digest[32]` |
| 224 | `attempt:u32` |
| 228 | `encoded_bytes:u32` |
| 232 | `state_sequence:u64` |
| 240 | `reserved_zero[16]` |

Directions are SOURCE=1 and DESTINATION=2. States are FREE=0, RESERVING=1,
PREPARE_QUEUED=2, PREPARED=3, CLAIM_QUEUED=4, ACTIVE=5, ABORTING=6,
TERMINAL=7, TOMBSTONE=8 and RETIRED=9.

`RemoteLeaseRootHandleV1` uses
`generation:u32 << 32 | slot_plus_one:u32`, with 4,096 root slots. It is stored
in TD-005-RS `ActorRelationsRootV1.remote_lease_root`; zero means none.
`RemoteLeaseRootV1` is 128 bytes aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `owner_ref:ActorRefV1` |
| 24 | `owner_creation_epoch:u64` |
| 32 | `lease_count:atomic_u32` |
| 36 | `cleanup_cursor:u32` |
| 40 | `handles_page_ptr:u64` |
| 48 | `wait_epoch:atomic_u64` |
| 56 | `admission_sequence:u64` |
| 64 | `reserved_zero[64]` |

Root states are FREE=0, OPEN=1, CLOSING=2, CLOSED=3 and RETIRED=4. Its fixed
`RemoteLeaseHandlePageV1` is 256 bytes aligned to 64 and contains 32 atomic u64
generation handles. Source creation and destination attachment require OPEN.
Cleanup closes admission, walks indices 0..31 and waits only for matching local
detach, never for a remote ACK. A pending source spawn occupies one of these
same 32 handles and one of the same 4,096 supervisors; there is no unaccounted
pending arena or post-ACK handle migration.

`RemoteLeaseSupervisorV1` is 256 bytes, aligned to 64 and runtime-owned:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `kind:u32` |
| 12 | `root_index_slot:u32` |
| 16 | `spawn_id[16]` |
| 32 | `lease_token[32]` |
| 64 | `source_ref:ActorRefV1` |
| 80 | `child_ref:ActorRefV1` |
| 96 | `source_creation_epoch:u64` |
| 104 | `child_creation_epoch:u64` |
| 112 | `prepared_deadline_ns:u64` |
| 120 | `lease_deadline_ns:u64` |
| 128 | `lease_sequence:u64` |
| 136 | `broker_object_handle:u64` |
| 144 | `entry_contract_digest[32]` |
| 176 | `encoded_state_digest[32]` |
| 208 | `terminal_reason_kind:u32` |
| 212 | `terminal_reason_code:i32` |
| 216 | `flags:u32` |
| 220 | `reserved_zero0:u32` |
| 224 | `state_sequence:u64` |
| 232 | `reserved_zero1[24]` |

Kinds are SOURCE_CHILD=1 and DESTINATION_CHILD=2. States are FREE=0,
RESERVING=1, PREPARED=2, ACTIVE=3, CLOSING=4, TERMINAL=5, TOMBSTONE=6 and
RETIRED=7. The destination kind is attached before PREPARED and is the only
owner allowed to publish its ActorSlot from TD-005 `READY(unpublished)`. It
holds the already reserved DORMANT ticket and queue credit until CLAIM commits
or PREPARED rollback revokes both. `REMOTE_PREPARED` is not an ActorSlot state.

`RemoteMonitorProxyV1` is 256 bytes, aligned to 64 and broker-owned:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `monitor_id[16]` |
| 24 | `remote_monitor_token[32]` |
| 56 | `owner_node_id:u32` |
| 60 | `owner_actor_slot:u32` |
| 64 | `owner_node_epoch:u64` |
| 72 | `owner_actor_generation:u64` |
| 80 | `subject_node_id:u32` |
| 84 | `subject_actor_slot:u32` |
| 88 | `subject_node_epoch:u64` |
| 96 | `subject_actor_generation:u64` |
| 104 | `owner_creation_epoch:u64` |
| 112 | `subject_creation_epoch:u64` |
| 120 | `runtime_record_handle:u64` |
| 128 | `lease_deadline_ns:u64` |
| 136 | `tombstone_deadline_ns:u64` |
| 144 | `state_sequence:u64` |
| 152 | `command_sequence:u64` |
| 160 | `terminal_reason_kind:u32` |
| 164 | `terminal_reason_code:i32` |
| 168 | `queue_handle:u64` |
| 176 | `source_session_handle:u64` |
| 184 | `direction:u16` |
| 186 | `flags:u16` |
| 188 | `status:u32` |
| 192 | `reserved_zero[64]` |

Directions are OWNER=1 and SUBJECT=2. States are FREE=0, RESERVING=1,
ACTIVE=2, CANCELING=3, DOWN_PENDING=4, TERMINAL=5, TOMBSTONE=6 and RETIRED=7.
A SUBJECT proxy row is the pre-reserved MONITOR_DOWN obligation; it is not a
pointer to the application MonitorRecord.

`PeerSessionV1` is 256 bytes, aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `route_index:u32` |
| 12 | `peer_node_id:u32` |
| 16 | `peer_node_epoch:u64` |
| 24 | `local_node_epoch:u64` |
| 32 | `fd_handle:u64` |
| 40 | `role:u16` |
| 42 | `initiator:u16` |
| 44 | `reserved_zero0:u32` |
| 48 | `membership_version:u64` |
| 56 | `revocation_version:u64` |
| 64 | `session_binding_digest[32]` |
| 96 | `peer_leaf_spki_digest[32]` |
| 128 | `read_descriptor_handle:atomic_u64` |
| 136 | `write_descriptor_handle:atomic_u64` |
| 144 | `queued_frames:atomic_u32` |
| 148 | `reconnect_round:u32` |
| 152 | `queued_bytes:atomic_u64` |
| 160 | `connect_started_ns:u64` |
| 168 | `active_since_ns:u64` |
| 176 | `last_rx_ns:u64` |
| 184 | `last_tx_ns:u64` |
| 192 | `reconnect_deadline_ns:u64` |
| 200 | `drain_deadline_ns:u64` |
| 208 | `tls_exporter_digest[32]` |
| 240 | `reserved_zero[16]` |

Roles are CONTROL=1 and DATA=2. Initiators are SMALLER=1 and LARGER=2.
Session states are FREE=0, RESERVED=1, CONNECTING=2, TLS_HANDSHAKE=3,
HELLO=4, ACTIVE=5, DRAINING=6, CLOSING=7, CLOSED=8, REVOKED=9 and
RETIRED=10.

`DeliveryStreamV1` is 128 bytes, aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `stream_epoch:u64` |
| 16 | `route_index:u32` |
| 20 | `owner_actor_slot:u32` |
| 24 | `owner_actor_generation:u64` |
| 32 | `peer_actor_slot:u32` |
| 36 | `direction:u16` |
| 38 | `reserved_zero0:u16` |
| 40 | `peer_actor_generation:u64` |
| 48 | `sequence_next:atomic_u64` |
| 56 | `sequence_base:atomic_u64` |
| 64 | `receipt_sequence:atomic_u64` |
| 72 | `last_activity_ns:atomic_u64` |
| 80 | `gap_deadline_ns:u64` |
| 88 | `tombstone_deadline_ns:u64` |
| 96 | `delivery_head_index:u32` |
| 100 | `delivery_count:u32` |
| 104 | `dedup_head_index:u32` |
| 108 | `dedup_count:u32` |
| 112 | `reorder_bitmap:u64` |
| 120 | `timer_handle:u64` |

Directions are OUTBOUND=1 and INBOUND=2. Stream states are FREE=0,
OPENING=1, OPEN=2, DRAINING=3, FAILED=4, TOMBSTONE=5 and RETIRED=6.

`DeliveryRecordV1` is 256 bytes, aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `stream_handle:u64` |
| 16 | `message_id[16]` |
| 32 | `sequence:u64` |
| 40 | `stream_epoch:u64` |
| 48 | `route_index:u32` |
| 52 | `direction:u16` |
| 54 | `flags:u16` |
| 56 | `attempt:u32` |
| 60 | `status:u32` |
| 64 | `detail:u32` |
| 68 | `payload_bytes:u32` |
| 72 | `allocation_bytes:u64` |
| 80 | `first_handoff_ns:u64` |
| 88 | `deadline_ns:u64` |
| 96 | `next_retry_ns:u64` |
| 104 | `receiver_commit_sequence:u64` |
| 112 | `payload_lease_handle:u64` |
| 120 | `owner_completion_cookie:u64` |
| 128 | `payload_digest[32]` |
| 160 | `schema_digest[32]` |
| 192 | `trace_id[16]` |
| 208 | `next_stream_index:u32` |
| 212 | `next_timer_index:u32` |
| 216 | `retry_round:u32` |
| 220 | `reserved_zero0:u32` |
| 224 | `result_detail_digest[16]` |
| 240 | `reserved_zero1[16]` |

Delivery flags are AMBIGUOUS=1, SYSTEM=2, RESPONSE=4 and HAS_TTL=8.
Record states are FREE=0, PREPARING=1, QUEUED=2, HANDED_OFF=3,
WAIT_ACK=4, RETRY_WAIT=5, RECEIVED_PENDING=6, COMMITTING=7, ACK_READY=8,
NACK_READY=9, COMPLETING=10, COMPLETED=11, CANCELED=12 and RETIRED=13.

`DedupEntryV1` is 128 bytes, aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `stream_handle:u64` |
| 16 | `message_id[16]` |
| 32 | `stream_epoch:u64` |
| 40 | `sequence:u64` |
| 48 | `receiver_commit_sequence:u64` |
| 56 | `expires_ns:u64` |
| 64 | `payload_digest[32]` |
| 96 | `status:u32` |
| 100 | `detail:u32` |
| 104 | `detail_digest[16]` |
| 120 | `links:u64` packed as specified in section 11 |

Dedup states are FREE=0, RESERVED=1, COMMITTED_ACK=2, DEFINITE_NACK=3,
EXPIRED=4 and RETIRED=5.

`DedupWheelV1` is 2,048 bytes, aligned to 64 and owner-only:

| Offset | Field |
| ---: | --- |
| 0 | `logical_expiry_cutoff_ns:u64` |
| 8 | `maintenance_sequence:u64` |
| 16 | `continuation_queued:u32` |
| 20 | `bucket_count:u32 = 121` |
| 24 | `reclaim_quantum:u32 = 1024` |
| 28 | `reserved_zero0:u32` |
| 32 | `reclaimed_total:u64` |
| 40 | `scanned_total:u64` |
| 48 | `reserved_zero1[16]` |
| 64 | `buckets[121]DedupWheelBucketV1` |
| 2000 | `reserved_zero2[48]` |

`DedupWheelBucketV1` is 16 bytes: `expiry_epoch_second:u64` at zero,
`head_index_plus_one:u32` at eight and `count:u32` at 12. A zero epoch requires
zero head and count. Maintenance and aggregate counters never wrap; exhaustion
is fatal before mutation.

`BrokerControlRequestV1` and `BrokerControlResponseV1` are each 128 bytes,
aligned to eight and encoded in network byte order after the TD-008-SP1
application prefix.

Request offsets are:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `bytes:u16 = 128` |
| 4 | `operation:u32` |
| 8 | `request_generation:u64` |
| 16 | `expected_root_generation:u64` |
| 24 | `operation_timeout_ns:u64` |
| 32 | `object_bytes:u64` |
| 40 | `object_digest[32]` |
| 72 | `operation_binding[32]` |
| 104 | `flags:u32` |
| 108 | `reserved_zero[20]` |

The last three nonheader fields form a closed tagged union selected by
`operation`. Operation 2 uses the authority-bundle byte count and complete-file
SHA-256 in `object_*`, with a zero binding. Operation 3 zeros `object_*` and
puts the candidate-artifact SHA-256 in `operation_binding`. Operation 6 uses the
credential-bundle byte count, TD-008-TB `public_bundle_digest` and handoff nonce.
Operation 7 repeats all three operation-6 values without an fd. Operations 1, 4
and 5 zero all three fields. A full secret-bearing credential digest is never a
control field or evidence value.

Response offsets are:

| Offset | Field |
| ---: | --- |
| 0 | `version:u16 = 1` |
| 2 | `bytes:u16 = 128` |
| 4 | `status:u32` |
| 8 | `request_generation:u64` |
| 16 | `root_generation:u64` |
| 24 | `lifecycle:u32` |
| 28 | `readiness_bits:u32` |
| 32 | `membership_version:u64` |
| 40 | `route_version:u64` |
| 48 | `revocation_version:u64` |
| 56 | `active_nodes:u32` |
| 60 | `active_sessions:u32` |
| 64 | `active_streams:u32` |
| 68 | `delivery_records:u32` |
| 72 | `network_committed:u64` |
| 80 | `dedup_committed:u64` |
| 88 | `evidence_sequence:u64` |
| 96 | `detail_digest[16]` |
| 112 | `reserved_zero[16]` |

`ActorAuthorityBundleHeaderV1` is 256 bytes, aligned to eight and encoded in
network byte order:

| Offset | Field |
| ---: | --- |
| 0 | `magic[8] = "T4AUTH01"` |
| 8 | `version:u16 = 1` |
| 10 | `header_bytes:u16 = 256` |
| 12 | `flags:u32 = 0` |
| 16 | `total_bytes:u64` |
| 24 | `authority_offset:u32`, `authority_bytes:u32` |
| 32 | `membership_offset:u32`, `membership_bytes:u32` |
| 40 | `route_offset:u32`, `route_bytes:u32` |
| 48 | `revocation_offset:u32`, `revocation_bytes:u32` |
| 56 | `authority_jcs_sha256[32]` |
| 88 | `membership_jcs_sha256[32]` |
| 120 | `route_jcs_sha256[32]` |
| 152 | `revocation_jcs_sha256[32]` |
| 184 | `profile_digest[32]` |
| 216 | `bundle_generation:u64` |
| 224 | `cluster_trust_bootstrap_sha256[32]` |

Each section is `jcs_bytes:u32be || signature_bytes:u16be=64 ||
reserved_zero:u16 || jcs || signature[64] || zero_pad_to_8`. Offsets are
increasing, eight-aligned and nonoverlapping; trailing bytes reject. Total file
size is at most 3,211,808 bytes.

For every mutable table record, `control` is
`generation:u32 << 32 | state:u16 << 16 | reserved_zero:u16` and every
transition CASes the complete 64 bits. Generation zero rejects; exhaustion
selects RETIRED. Non-owner writes to a control or non-atomic payload field are
fatal corruption.

## 15. Canonical physical-contract preimage

The following UTF-8 bytes, including the final LF and no CR, are the sole
canonical preimage for the distribution physical contract:

```text
schema=tetra.actor.distribution.physical-abi.v1
target=linux-x64
endian=little
wire_endian=network
actor_runtime_base_sha256=b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c
actor_language_source_api=0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
actor_language_physical_abi=a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211
actor_relations_physical_abi=f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee
actor_wire_physical_abi=445b80b3222433a66280f3a30b8530d9c6209d9dd1e685acd69b891e92c20dd9
kernel_combined_contract=4dd6dbdbb541c4b03dc9564b06e65d8ef080c8510350637fbd56cac39b5643fc
security_privacy_projection=0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d
actor_credential_runtime_projection=b426a7582f2aebbfe0c98fcdd937e452e962fbe4e86bd4f2eafa67d3b52d25c4
credential_profile=cc8288f2d8f025a73208a0d9a36645a05b789e80c684606baf740c77655d24b0
broker_stack_authority=53cfcc6d7238e053923b233aede5351c92c3dcdbce175232d42d754382c46ad9
broker_allocator_policy=9c91802e60da43e87592cd7af56c38d6f313a4fafbda29e78b5c6c82d8629636
broker_seccomp_policy=71535aa77bed4fafeff3198ca8e7de27e9b930e84efe02c9e59b65d6ea5a90d2
dependency_boundary|D24_consumes=Actor_base,Wire,relations,Kernel,Security
dependency_boundary|D24_and_kind32_siblings=no_edge_either_direction
dependency_boundary|D24_only=kind24_final_union_row|authority=P59_note_sole_final_join
handle=generation_u32_high32|slot_plus_one_u32_low32|zero_half_invalid
control=generation_u32_high32|state_u16_bits16_31|reserved_zero_u16|full_u64_CAS
root|ActorDistributionRootV1|size=256|align=64
root|0|abi_version|u32=1
root|4|struct_bytes|u32=256
root|8|control|atomic_u64
root|16|cluster_id|u8[16]
root|32|local_node_id|u32
root|36|reserved_zero0|u32
root|40|local_node_epoch|u64
root|48|authority_epoch|atomic_u64
root|56|membership_version|atomic_u64
root|64|route_version|atomic_u64
root|72|revocation_version|atomic_u64
root|80|membership_view_ptr|atomic_u64
root|88|route_table_ptr|u64
root|96|node_table_ptr|u64
root|104|session_table_ptr|u64
root|112|stream_table_ptr|u64
root|120|delivery_table_ptr|u64
root|128|dedup_table_ptr|u64
root|136|timer_wheel_ptr|u64
root|144|command_queue_ptr|u64
root|152|result_queue_ptr|u64
root|160|network_committed|atomic_u64
root|168|dedup_committed|atomic_u64
root|176|commit_sequence|atomic_u64
root|184|message_counter|atomic_u64
root|192|stream_epoch_counter|atomic_u64
root|200|outage_counter|atomic_u64
root|208|profile_digest|u8[32]
root|240|spawn_counter|atomic_u64
root|248|remote_monitor_counter|atomic_u64
root_state|UNINITIALIZED=0|PREFLIGHT=1|STARTING=2|READY=3|DRAINING=4
root_state|DRAINED=5|FAILED_PRE_READY=6|FAILED_POST_READY=7|SHUTDOWN=8
authority_view|AuthorityViewHeaderV1|size=256|align=64|slots=2|owner_only
authority_view|0|control|atomic_u64
authority_view|8|view_sequence|u64
authority_view|16|node_count|u32
authority_view|20|route_count|u32
authority_view|24|revocation_count|u32
authority_view|28|reserved_zero0|u32
authority_view|32|authority_epoch|u64
authority_view|40|membership_version|u64
authority_view|48|route_version|u64
authority_view|56|revocation_version|u64
authority_view|64|authority_digest|u8[32]
authority_view|96|membership_digest|u8[32]
authority_view|128|route_digest|u8[32]
authority_view|160|revocation_digest|u8[32]
authority_view|192|profile_digest|u8[32]
authority_view|224|reserved_zero1|u8[32]
authority_view_state|FREE=0|STAGING=1|ACTIVE=2|RETIRED=3
authority_view_job|copies_all_fields_and_view_sequence|no_view_pointer
authority_view_result|owner_rejects_or_revalidates_stale_sequence
authority_view_sequence|start=1|exact_plus_one_per_swap|wrap_close_admission
node|MembershipNodeSlotV1|size=320|align=64|capacity=1024
node|0|control|atomic_u64
node|8|node_id|u32
node|12|route_index|u32
node|16|node_epoch|u64
node|24|membership_version|u64
node|32|authority_epoch|u64
node|40|route_version|u64
node|48|heartbeat_counter|atomic_u64
node|56|last_heartbeat_ns|atomic_u64
node|64|suspect_deadline_ns|u64
node|72|down_deadline_ns|u64
node|80|control_session_handle|atomic_u64
node|88|data_session_handle|atomic_u64
node|96|outage_generation|u64
node|104|last_state_sequence|u64
node|112|membership_digest|u8[32]
node|144|route_digest|u8[32]
node|176|leaf_spki_digest|u8[32]
node|208|capability_digest|u8[32]
node|240|address|u8[16]
node|256|control_port|u16
node|258|data_port|u16
node|260|membership_status|u16
node|262|flags|u16
node|264|reserved_zero0|u8[8]
node|272|timer_handle|u64
node|280|reserved_zero|u8[40]
node_state|FREE=0|INSTALLING=1|CONNECTING=2|ACTIVE=3|DRAINING=4
node_state|SUSPECT=5|DOWN=6|REVOKED=7|RETIRED=8
membership_status|ACTIVE=1|DRAINING=2
node_flags|SELF=1|READINESS_BLOCKED=2
route|ActorRouteEntryV1|size=128|align=64|capacity=131071|index_zero_local
route|0|control|atomic_u64
route|8|route_index|u32
route|12|node_id|u32
route|16|node_epoch|u64
route|24|node_slot_handle|atomic_u64
route|32|membership_version|u64
route|40|authority_epoch|u64
route|48|cluster_digest|u8[16]
route|64|route_identity_digest|u8[32]
route|96|capability_digest|u8[32]
route_states|FREE=0|INSTALLING=1|LIVE=2|DRAINING=3|DOWN=4|REVOKED=5|RETIRED=6
route_rule|visible_never_FREE|index_never_reused|same_epoch_reconnect_identity_immutable
route_index|buckets=262144|bucket=u32_route_index|linear_probe|never_delete
route_index|RouteLookupIndexV1|size=1048576|align=64|endian=little
route_index_namespace|one_broker|one_distinct_per_application|never_cross_process
route_key|domain=tetra.actor.route-key.v1_NUL|cluster16|nodeid_u32be|epoch_u64be
route_bucket|u32be_sha256_bytes_0_3_bitand_0x0003ffff
cluster_digest|first16_sha256_tetra.cluster-id.v1_LF_uuid_ascii_LF
route_identity|sha256_domain_tetra.actor.route-identity.v1_NUL
route_identity|cluster16|nodeid_u32be|epoch_u64be|leaf_spki_digest32
route_identity|capability_digest32
profile_digest|sha256_exact_distribution_canonical_preimage
app_route|ApplicationRouteMirrorEntryV1|size=128|align=64|capacity=131071
app_route|0|control|atomic_u64
app_route|8|route_index|u32
app_route|12|node_id|u32
app_route|16|node_epoch|u64
app_route|24|state_sequence|u64
app_route|32|membership_version|u64
app_route|40|broker_session_generation|u64
app_route|48|cluster_digest|u8[16]
app_route|64|route_identity_digest|u8[32]
app_route|96|capability_digest|u8[32]
app_route_state|FREE=0|INSTALLING=1|LIVE=2|DRAINING=3
app_route_state|DOWN=4|REVOKED=5|RETIRED=6
node_identity|NodeIdentity|size=24|align=8|process_local_opaque
node_identity|0|route_index|u32_application_namespace
node_identity|4|node_id|u32_nonzero
node_identity|8|route_generation|u32_nonzero
node_identity|12|reserved_zero|u32
node_identity|16|node_epoch|u64_nonzero
node_identity_rule|acquire_validate_route_generation_node_id_epoch_state_each_use
node_identity_rule|never_serialized_never_retargets_not_RemoteCopySafeV1
node_lookup_arg|u32|zero_invalid|0x7fffffff_0x80000000_0xffffffff_representable
node_lookup_result|FOUND_identity|INVALID_NODE_ID|NOT_MEMBER
node_lookup_result|UNAVAILABLE_NodeDownReason|REVOKED|RESOURCE_EXHAUSTED
node_lookup_result|SHUTDOWN|RUNTIME_ERROR
node_watch_status|WATCHING_ref|ALREADY_DOWN_ref|RESOURCE_EXHAUSTED
node_watch_status|INVALID|STALE|SHUTDOWN
node_unwatch_status|REMOVED|TERMINAL_WON|SUPPRESSED
node_unwatch_status|INVALID|STALE|SHUTDOWN|input_consumed_all_arms
node_watch_ref|size=8|RelationHandleV1_NODE_WATCH|affine_nonCopy
any_node_watch_ref|size=8|same_bits|non_authoritative_identity_only
checked_node_watch_ref|borrow_equal_typed_witness|MATCHED_or_NOT_EQUAL
node_down_event|AnyNodeWatchRef_NodeIdentity_NodeDownReason
route_event|RouteStateEventV1|size=128|align=8|endian=network
route_event|0|version|u16=1
route_event|2|bytes|u16=128
route_event|4|event_kind|u32
route_event|8|state_sequence|u64
route_event|16|node_id|u32
route_event|20|reason|u32
route_event|24|node_epoch|u64
route_event|32|outage_generation|u64
route_event|40|membership_version|u64
route_event|48|cluster_digest|u8[16]
route_event|64|route_identity_digest|u8[32]
route_event|96|capability_digest|u8[32]
route_event_kind|ACTIVE=1|DRAINING=2|DOWN=3|REVOKED=4
route_event_reason|NONE=0|HEARTBEAT_TIMEOUT=1|CONTROL_LOSS=2|SELF_NODE_DOWN=3
route_event_reason|SIGNED_DRAIN=4|MEMBERSHIP_REMOVED=5|REVOCATION=6
route_event_reason|PROTOCOL=7|BROKER_SESSION_LOSS=8
route_event_rule|no_route_index|LocalIPCHeader_exact_sequence|gap_all_mirrors_DOWN
route_event_rule|state_sequence_strictly_greater|immutable_identity_exact
route_resolve|RouteResolveV1|size=192|align=8|endian=network
route_resolve|0|version|u16=1
route_resolve|2|bytes|u16=192
route_resolve|4|status|u32_BrokerControlStatusV1
route_resolve|8|node_id|u32
route_resolve|12|reserved_zero0|u32
route_resolve|16|node_epoch|u64
route_resolve|24|membership_version|u64
route_resolve|32|cluster_digest|u8[16]
route_resolve|48|route_identity_digest|u8[32]
route_resolve|80|leaf_spki_digest|u8[32]
route_resolve|112|capability_digest|u8[32]
route_resolve|144|state|u32_app_route_state
route_resolve|148|reason|u32_route_event_reason
route_resolve|152|state_sequence|u64
route_resolve|160|reserved_zero1|u8[32]
route_resolve_rule|request_identity_only|success_all_fields|error_echo_identity_only
spawn_request|RemoteSpawnRequestHeaderV1|size=320|align=1|endian=network
spawn_request|0|version|u16=1
spawn_request|2|header_bytes|u16=320
spawn_request|4|total_bytes|u32=400_plus_state_bytes
spawn_request|8|spawn_id|u8[16]
spawn_request|24|source_actor_slot|u32
spawn_request|28|entry_id|u32
spawn_request|32|source_actor_generation|u64
spawn_request|40|source_node_epoch|u64
spawn_request|48|target_node_epoch|u64
spawn_request|56|state_bytes|u32=0..65136
spawn_request|60|flags|u32=0
spawn_request|64|entry_contract_digest|u8[32]
spawn_request|96|remote_entry_registry_digest|u8[32]
spawn_request|128|state_schema_digest|u8[32]
spawn_request|160|message_schema_digest|u8[32]
spawn_request|192|runtime_config_digest|u8[32]
spawn_request|224|capability_digest|u8[32]
spawn_request|256|executable_digest|u8[32]
spawn_request|288|encoded_state_digest|u8[32]
remote_privacy_composite|MESSAGE=envelope80_then_encoded_value_1..65456
remote_privacy_composite|MESSAGE_schema_prefix_selects_encoded_value
remote_privacy_composite|SPAWN_PREPARE=header320_then_envelope80_then_state_0..65136
remote_privacy_composite|outer_payload_digest_covers_complete_ordered_composite
remote_privacy_composite|envelope_validate_and_policy_intersect_before_decode_or_owner_state
spawn_request_rule|all_digests_nonzero|outer_identity_exact|no_compression
spawn_receipt|RemoteSpawnReceiptV1|size=192|align=1|endian=network
spawn_receipt|0|version|u16=1
spawn_receipt|2|bytes|u16=192
spawn_receipt|4|status|u32
spawn_receipt|8|spawn_id|u8[16]
spawn_receipt|24|receiver_state_sequence|u64
spawn_receipt|32|target_node_id|u32
spawn_receipt|36|target_actor_slot|u32
spawn_receipt|40|target_node_epoch|u64
spawn_receipt|48|target_actor_generation|u64
spawn_receipt|56|target_creation_epoch|u64
spawn_receipt|64|lease_token|u8[32]
spawn_receipt|96|entry_contract_digest|u8[32]
spawn_receipt|128|encoded_state_digest|u8[32]
spawn_receipt|160|detail_digest|u8[16]
spawn_receipt|176|reserved_zero|u8[16]
spawn_status|SPAWNED=0|PREPARED=1|NOT_COMMITTED=2|ACTOR_LIMIT=3
spawn_status|STATE_TOO_LARGE=4|INVALID_ENTRY=5|SCHEMA_MISMATCH=6
spawn_status|RESOURCE_EXHAUSTED=7|TARGET_UNAVAILABLE=8|REVOKED=9
spawn_status|SHUTDOWN=10|RUNTIME_ERROR=11
spawn_receipt_rule|PREPARED_SPAWNED_target_creation_epoch_token_nonzero_detail_zero
spawn_receipt_rule|NACK_status_2_11_target_creation_epoch_token_zero_detail_nonzero
spawn_control|RemoteSpawnControlV1|size=128|align=1|endian=network
spawn_control|0|version|u16=1
spawn_control|2|bytes|u16=128
spawn_control|4|operation|u32
spawn_control|8|spawn_id|u8[16]
spawn_control|24|source_node_epoch|u64
spawn_control|32|target_node_epoch|u64
spawn_control|40|source_actor_slot|u32
spawn_control|44|reserved_zero|u32
spawn_control|48|source_actor_generation|u64
spawn_control|56|source_creation_epoch|u64
spawn_control|64|lease_token|u8[32]
spawn_control|96|entry_contract_digest|u8[32]
spawn_control_operation|CLAIM=1|QUERY=2|REVOKE=3
spawn_id|source_node_epoch_u64be_then_spawn_counter_u64be|start_counter=1
spawn_id|zero_or_counter_wrap=close_spawn_admission_before_mutation
remote_entry_contract|sha256_domain_tetra.actor.remote-entry.v1_NUL
remote_entry_contract|entry_id_u32be_then_entry_logical_digest_once
remote_entry_contract|state_schema_then_state_serializer_then_message_schema
remote_entry_contract|runtime_config_then_capability_then_executable
remote_entry_contract|actor_task_program_registry_digest_once|no_self_hash_no_duplicate_fields
remote_entry_registry_contract|generated-remote-actor-entry-registry.v1.json
remote_entry_registry|per_project_RFC8785_instance|outer_digest_after_rows_not_in_row
remote_entry_registry|entry_ids=0x1000..0x1fff|max_rows=4096|RFC8785
remote_entry_executable|P74_semantic_closure_root_raw32
remote_actor_entry|size=8|align=8|entry_id_u32_at0|reserved_zero_u32_at4
remote_actor_entry|distinct_opaque_namespace_from_ActorEntry
spawn_lease_token|sha256_domain_tetra.actor.remote-spawn-lease.v1_NUL
spawn_lease_token|cluster_spawn_source_full_ref_creation_target_full_ref_creation
spawn_lease_token|entry_contract_encoded_state_digest|zero_result_fatal
remote_spawn_safe|implies_RemoteCopySafeV1|no_compression_no_expansion
remote_spawn_safe|max_encoded=65136|max_decoded_owned=65136
lease_batch|RemoteLeaseRenewBatchV1|header=32|row=64|endian=network
lease_batch|0|version|u16=1
lease_batch|2|header_bytes|u16=32
lease_batch|4|total_bytes|u32=32_plus_64_times_row_count
lease_batch|8|batch_sequence|u64
lease_batch|16|source_node_epoch|u64
lease_batch|24|row_count|u32=1..1023
lease_batch|28|reserved_zero|u32
lease_row|0|lease_kind|u16_SPAWN1_MONITOR2
lease_row|2|reserved_zero|u16
lease_row|4|owner_actor_slot|u32
lease_row|8|owner_actor_generation|u64
lease_row|16|owner_creation_epoch|u64
lease_row|24|lease_sequence|u64
lease_row|32|lease_token|u8[32]
lease_batch_rule|whole_batch_validate_unique_before_deadline_mutation
lease_batch_rule|batch_exact_increment|lease_strict_increase|replay_no_extend
lease_status|RemoteLeaseStatusV1|size=96|align=1|endian=network
lease_status|0|version|u16=1
lease_status|2|bytes|u16=96
lease_status|4|lease_kind|u32_SPAWN1_MONITOR2
lease_status|8|status|u32
lease_status|12|reason_kind|u32
lease_status|16|reason_code|i32
lease_status|20|reserved_zero0|u32
lease_status|24|lease_token|u8[32]
lease_status|56|object_id|u8[16]
lease_status|72|state_sequence|u64
lease_status|80|reserved_zero1|u8[16]
lease_status_enum|ACTIVE=0|TERMINAL=1|EXPIRED=2|REVOKED=3|NOT_ACTIVE=4
lease_status_rule|wire_admits_1..4|token_object_sequence_nonzero
lease_status_rule|TERMINAL_reason_exact_RS_ExitReason|other_reason_fields_zero
lease_status_rule|NOT_ACTIVE_only_retained_never_ACTIVE_tombstone
monitor_command|RemoteMonitorCommandV1|size=160|align=1|endian=network
monitor_command|0|version|u16=1
monitor_command|2|bytes|u16=160
monitor_command|4|operation|u32
monitor_command|8|monitor_id|u8[16]
monitor_command|24|owner_node_id|u32
monitor_command|28|subject_node_id|u32
monitor_command|32|owner_node_epoch|u64
monitor_command|40|subject_node_epoch|u64
monitor_command|48|owner_actor_slot|u32
monitor_command|52|subject_actor_slot|u32
monitor_command|56|owner_actor_generation|u64
monitor_command|64|subject_actor_generation|u64
monitor_command|72|owner_creation_epoch|u64
monitor_command|80|remote_monitor_token|u8[32]
monitor_command|112|command_sequence|u64
monitor_command|120|reserved_zero|u8[40]
monitor_operation|CREATE=1|CANCEL=2|QUERY=3
monitor_command_rule|CREATE_token_zero_sequence1
monitor_command_rule|CANCEL_QUERY_zero_token_only_exact_unresolved_identity
monitor_command_rule|otherwise_token_nonzero|sequence_strict_increase
monitor_receipt|RemoteMonitorReceiptV1|size=192|align=1|endian=network
monitor_receipt|0|version|u16=1
monitor_receipt|2|bytes|u16=192
monitor_receipt|4|status|u32
monitor_receipt|8|monitor_id|u8[16]
monitor_receipt|24|owner_node_id|u32
monitor_receipt|28|subject_node_id|u32
monitor_receipt|32|owner_node_epoch|u64
monitor_receipt|40|subject_node_epoch|u64
monitor_receipt|48|owner_actor_slot|u32
monitor_receipt|52|subject_actor_slot|u32
monitor_receipt|56|owner_actor_generation|u64
monitor_receipt|64|subject_actor_generation|u64
monitor_receipt|72|owner_creation_epoch|u64
monitor_receipt|80|subject_creation_epoch|u64
monitor_receipt|88|remote_monitor_token|u8[32]
monitor_receipt|120|terminal_reason_kind|u32
monitor_receipt|124|terminal_reason_code|i32
monitor_receipt|128|state_sequence|u64
monitor_receipt|136|detail_digest|u8[16]
monitor_receipt|152|reserved_zero|u8[40]
monitor_status|ACTIVE=0|TERMINAL=1|CANCELED=2|ABSENT=3|EXPIRED=4
monitor_status|RESOURCE_EXHAUSTED=5|INVALID=6|STALE=7|REVOKED=8
monitor_status|SHUTDOWN=9|RUNTIME_ERROR=10
monitor_receipt_rule|ACTIVE_TERMINAL_CANCELED_EXPIRED_epochs_token_nonzero
monitor_receipt_rule|ABSENT_failure_subject_creation_token_zero
monitor_token|sha256_domain_tetra.actor.remote-monitor-token.v1_NUL
monitor_token|cluster_monitor_id_owner_full_ref_creation_subject_full_ref_creation
monitor_owner_half|RESERVING_token_zero_subject_creation_zero
monitor_owner_half|ACTIVE_or_terminal_token_and_subject_creation_nonzero
monitor_subject_half|token_nonzero_subject_index_proxy_pre_reserved
local_session_generation|process_global_u64|start=1|exact_plus_one|wrap_reject
local_session_role|RUNTIME_OWNER=1|LOCAL_STATUS=2
local_session_cap|RUNTIME_OWNER=1|LOCAL_STATUS=255|total=256
local_status_rule|STATUS_only|all_other_operations_close_before_dispatch
runtime_owner_loss|node_epoch_terminal|FAILED_POST_READY|no_same_epoch_rebind
local_op|OUTBOUND_MESSAGE=1|INBOUND_MESSAGE=2|ROUTE_STATE=3|LOCAL_STATUS=4
local_op|ROUTE_RESOLVE=5|OUTBOUND_SPAWN=6|INBOUND_SPAWN=7|SPAWN_CONTROL=8
local_op|OUTBOUND_MONITOR=9|INBOUND_MONITOR=10|MONITOR_CONTROL=11
local_op|LEASE_RENEW=12|LEASE_TERMINAL=13
local_op_role|RUNTIME_OWNER=all_except_LOCAL_STATUS
local_op_role|LOCAL_STATUS=LOCAL_STATUS_only
local_message_body|stream_prefix4_plus_ActorWireHeader256_plus_payload_0_65536
local_message_body|max_bytes=65796
local_object|OUTBOUND=runtime_completion_cookie|INBOUND=broker_delivery_handle
local_inbound_receipt|mailbox_commit_then_runtime_ACK_then_broker_dedup_then_wire_ACK
local_owner_loss|no_synthetic_ACK_or_NACK|remote_existing_deadline_indeterminate
local_outbound_indeterminate|ApplicationPrefix_status_8|body_bytes_0|never_wire
resolution_handle|RemoteResolutionHandleV1|size=16|align=8|affine_nonCopy
resolution_handle|0|object_handle|u64_generation_tagged_nonzero
resolution_handle|8|kind|u32
resolution_handle|12|reserved_zero|u32
resolution_kind|SPAWN=1|MONITOR_CREATE=2|MONITOR_CANCEL=3
resolution_rule|resolve_consumes|pending_returns_same_logical_record_new_owner
resolution_rule|terminal_no_handle|drop_once|wrong_kind_generation_failstop
resolution_rule|explicit_horizon_returns_revoked_indeterminate_no_state
resolution_drop|nonthrowing_nonallocating|produces_no_source_value_or_result
resolution_drop|spawn_stop_renew_enqueue_REVOKE_release_encoded_drop_S_once
resolution_drop|monitor_create_stop_renew_enqueue_CANCEL_close_invisible_local
resolution_drop|monitor_cancel_keep_broker_obligation_release_local_resolution
spawn_record|RemoteSpawnRecordV1|size=256|align=64|capacity=4096
spawn_record|0|control|atomic_u64
spawn_record|8|spawn_id|u8[16]
spawn_record|24|direction|u16
spawn_record|26|flags|u16
spawn_record|28|status|u32
spawn_record|32|source_node_epoch|u64
spawn_record|40|target_node_epoch|u64
spawn_record|48|source_actor_slot|u32
spawn_record|52|target_actor_slot|u32
spawn_record|56|source_actor_generation|u64
spawn_record|64|target_actor_generation|u64
spawn_record|72|source_creation_epoch|u64
spawn_record|80|target_creation_epoch|u64
spawn_record|88|deadline_ns|u64
spawn_record|96|lease_deadline_ns|u64
spawn_record|104|next_retry_ns|u64
spawn_record|112|payload_lease_handle|u64
spawn_record|120|runtime_object_handle|u64
spawn_record|128|lease_token|u8[32]
spawn_record|160|entry_contract_digest|u8[32]
spawn_record|192|encoded_state_digest|u8[32]
spawn_record|224|attempt|u32
spawn_record|228|encoded_bytes|u32
spawn_record|232|state_sequence|u64
spawn_record|240|reserved_zero|u8[16]
spawn_record_direction|SOURCE=1|DESTINATION=2
spawn_record_state|FREE=0|RESERVING=1|PREPARE_QUEUED=2|PREPARED=3
spawn_record_state|CLAIM_QUEUED=4|ACTIVE=5|ABORTING=6|TERMINAL=7
spawn_record_state|TOMBSTONE=8|RETIRED=9
lease_root_handle|generation_u32_high32|slot_plus_one_u32_low32|capacity=4096
lease_root|RemoteLeaseRootV1|size=128|align=64|capacity=4096
lease_root|0|control|atomic_u64
lease_root|8|owner_ref|ActorRefV1
lease_root|24|owner_creation_epoch|u64
lease_root|32|lease_count|atomic_u32
lease_root|36|cleanup_cursor|u32
lease_root|40|handles_page_ptr|u64
lease_root|48|wait_epoch|atomic_u64
lease_root|56|admission_sequence|u64
lease_root|64|reserved_zero|u8[64]
lease_root_state|FREE=0|OPEN=1|CLOSING=2|CLOSED=3|RETIRED=4
lease_page|RemoteLeaseHandlePageV1|size=256|align=64|atomic_u64_handles=32
lease_supervisor|RemoteLeaseSupervisorV1|size=256|align=64|capacity=4096
lease_supervisor|0|control|atomic_u64
lease_supervisor|8|kind|u32
lease_supervisor|12|root_index_slot|u32
lease_supervisor|16|spawn_id|u8[16]
lease_supervisor|32|lease_token|u8[32]
lease_supervisor|64|source_ref|ActorRefV1
lease_supervisor|80|child_ref|ActorRefV1
lease_supervisor|96|source_creation_epoch|u64
lease_supervisor|104|child_creation_epoch|u64
lease_supervisor|112|prepared_deadline_ns|u64
lease_supervisor|120|lease_deadline_ns|u64
lease_supervisor|128|lease_sequence|u64
lease_supervisor|136|broker_object_handle|u64
lease_supervisor|144|entry_contract_digest|u8[32]
lease_supervisor|176|encoded_state_digest|u8[32]
lease_supervisor|208|terminal_reason_kind|u32
lease_supervisor|212|terminal_reason_code|i32
lease_supervisor|216|flags|u32
lease_supervisor|220|reserved_zero0|u32
lease_supervisor|224|state_sequence|u64
lease_supervisor|232|reserved_zero1|u8[24]
lease_supervisor_kind|SOURCE_CHILD=1|DESTINATION_CHILD=2
lease_supervisor_state|FREE=0|RESERVING=1|PREPARED=2|ACTIVE=3
lease_supervisor_state|CLOSING=4|TERMINAL=5|TOMBSTONE=6|RETIRED=7
lease_supervisor_rule|pending_and_active_share_same_4096_arena_and_root_page
lease_supervisor_rule|root_CAS_publish_then_handle_insert_before_id_quarantine_DATA
lease_supervisor_rule|creation_holds_relation_admission|cleanup_waits_or_finds_handle
lease_supervisor_rule|PREPARED_is_supervisor_state_not_ActorSlot_lifecycle
lease_supervisor_rule|destination_holds_DORMANT_ticket_and_queue_credit
monitor_proxy|RemoteMonitorProxyV1|size=256|align=64|capacity=32768
monitor_proxy|0|control|atomic_u64
monitor_proxy|8|monitor_id|u8[16]
monitor_proxy|24|remote_monitor_token|u8[32]
monitor_proxy|56|owner_node_id|u32
monitor_proxy|60|owner_actor_slot|u32
monitor_proxy|64|owner_node_epoch|u64
monitor_proxy|72|owner_actor_generation|u64
monitor_proxy|80|subject_node_id|u32
monitor_proxy|84|subject_actor_slot|u32
monitor_proxy|88|subject_node_epoch|u64
monitor_proxy|96|subject_actor_generation|u64
monitor_proxy|104|owner_creation_epoch|u64
monitor_proxy|112|subject_creation_epoch|u64
monitor_proxy|120|runtime_record_handle|u64
monitor_proxy|128|lease_deadline_ns|u64
monitor_proxy|136|tombstone_deadline_ns|u64
monitor_proxy|144|state_sequence|u64
monitor_proxy|152|command_sequence|u64
monitor_proxy|160|terminal_reason_kind|u32
monitor_proxy|164|terminal_reason_code|i32
monitor_proxy|168|queue_handle|u64
monitor_proxy|176|source_session_handle|u64
monitor_proxy|184|direction|u16
monitor_proxy|186|flags|u16
monitor_proxy|188|status|u32
monitor_proxy|192|reserved_zero|u8[64]
monitor_proxy_direction|OWNER=1|SUBJECT=2
monitor_proxy_state|FREE=0|RESERVING=1|ACTIVE=2|CANCELING=3
monitor_proxy_state|DOWN_PENDING=4|TERMINAL=5|TOMBSTONE=6|RETIRED=7
session|PeerSessionV1|size=256|align=64|capacity=2048|two_per_remote_node
session|0|control|atomic_u64
session|8|route_index|u32
session|12|peer_node_id|u32
session|16|peer_node_epoch|u64
session|24|local_node_epoch|u64
session|32|fd_handle|u64
session|40|role|u16
session|42|initiator|u16
session|44|reserved_zero0|u32
session|48|membership_version|u64
session|56|revocation_version|u64
session|64|session_binding_digest|u8[32]
session|96|peer_leaf_spki_digest|u8[32]
session|128|read_descriptor_handle|atomic_u64
session|136|write_descriptor_handle|atomic_u64
session|144|queued_frames|atomic_u32
session|148|reconnect_round|u32
session|152|queued_bytes|atomic_u64
session|160|connect_started_ns|u64
session|168|active_since_ns|u64
session|176|last_rx_ns|u64
session|184|last_tx_ns|u64
session|192|reconnect_deadline_ns|u64
session|200|drain_deadline_ns|u64
session|208|tls_exporter_digest|u8[32]
session|240|reserved_zero|u8[16]
session_role|CONTROL=1|DATA=2
session_initiator|SMALLER=1|LARGER=2
session_state|FREE=0|RESERVED=1|CONNECTING=2|TLS_HANDSHAKE=3|HELLO=4|ACTIVE=5
session_state|DRAINING=6|CLOSING=7|CLOSED=8|REVOKED=9|RETIRED=10
session_role_rule|CONTROL=smaller_tuple_to_larger_control
session_role_rule|DATA=larger_tuple_to_smaller_data
session_frames|CONTROL=HELLO_HELLO_ACK_HEARTBEAT_NODE_DOWN_CLOSE
session_frames|CONTROL=REVOCATION_NOTICE_SPAWN_REVOKE_LEASE_RENEW_LEASE_TERMINAL
session_frames|CONTROL=MONITOR_CREATE_MONITOR_ACK_MONITOR_CANCEL
session_frames|CONTROL=MONITOR_CANCEL_ACK_MONITOR_DOWN_MONITOR_QUERY_MONITOR_STATUS
session_frames|DATA=HELLO_HELLO_ACK_MESSAGE_ACK_NACK_CLOSE
session_frames|DATA=SPAWN_PREPARE_SPAWN_PREPARED_SPAWN_CLAIM
session_frames|DATA=SPAWN_ACK_SPAWN_NACK_SPAWN_QUERY
wire_authority|TD005W_digest_above_is_sole_network_layout_and_registry_authority
wire_projection_rule|any_D_W_mismatch_invalidates_D_before_implementation
frame_type_extension|SPAWN_PREPARE=10|SPAWN_PREPARED=11|SPAWN_CLAIM=12
frame_type_extension|SPAWN_ACK=13|SPAWN_NACK=14|SPAWN_QUERY=15
frame_type_extension|SPAWN_REVOKE=16|LEASE_RENEW=17|LEASE_TERMINAL=18
frame_type_extension|MONITOR_CREATE=19|MONITOR_ACK=20|MONITOR_CANCEL=21
frame_type_extension|MONITOR_CANCEL_ACK=22|MONITOR_DOWN=23
frame_type_extension|MONITOR_QUERY=24|MONITOR_STATUS=25
actor_wire_header|248|source_creation_epoch|u64_network_order
actor_wire_header_rule|actor_origin_equals_source_ActorRelationsRoot_creation_epoch
actor_wire_header_rule|node_or_zero_source_actor_requires_creation_epoch_zero
spawn_frame_rule|PREPARE_payload=320..65536|flags_first9_retry11|ttl30000
spawn_frame_rule|PREPARE_source_actor_creation_nonzero|dest_actor_zero|id_exact
spawn_frame_rule|PREPARED_ACK_NACK_payload192|flags5|header_actor_creation_zero
spawn_frame_rule|CLAIM_QUERY_REVOKE_payload128|flags1|source_actor_creation_nonzero
lease_frame_rule|RENEW_payload96..65504_flags1|TERMINAL_payload96_flags5
lease_frame_rule|header_actor_creation_delivery_identity_zero
monitor_frame_rule|CREATE_CANCEL_QUERY_payload160_flags1|actors_nonzero
monitor_frame_rule|owner_creation_nonzero|message_id_exact_monitor_id
monitor_frame_rule|ACK_CANCEL_ACK_DOWN_STATUS_payload192_flags5
monitor_frame_rule|response_header_actor_creation_zero|message_id_exact_monitor_id
system_frame_rule|stream_sequence_correlation_outer_status_detail_zero
stream|DeliveryStreamV1|size=128|align=64|capacity=65536
stream|0|control|atomic_u64
stream|8|stream_epoch|u64
stream|16|route_index|u32
stream|20|owner_actor_slot|u32
stream|24|owner_actor_generation|u64
stream|32|peer_actor_slot|u32
stream|36|direction|u16
stream|38|reserved_zero0|u16
stream|40|peer_actor_generation|u64
stream|48|sequence_next|atomic_u64
stream|56|sequence_base|atomic_u64
stream|64|receipt_sequence|atomic_u64
stream|72|last_activity_ns|atomic_u64
stream|80|gap_deadline_ns|u64
stream|88|tombstone_deadline_ns|u64
stream|96|delivery_head_index|u32
stream|100|delivery_count|u32
stream|104|dedup_head_index|u32
stream|108|dedup_count|u32
stream|112|reorder_bitmap|u64
stream|120|timer_handle|u64
stream_direction|OUTBOUND=1|INBOUND=2
stream_states|FREE=0|OPENING=1|OPEN=2|DRAINING=3|FAILED=4|TOMBSTONE=5|RETIRED=6
delivery|DeliveryRecordV1|size=256|align=64|capacity=4096
delivery|0|control|atomic_u64
delivery|8|stream_handle|u64
delivery|16|message_id|u8[16]
delivery|32|sequence|u64
delivery|40|stream_epoch|u64
delivery|48|route_index|u32
delivery|52|direction|u16
delivery|54|flags|u16
delivery|56|attempt|u32
delivery|60|status|u32
delivery|64|detail|u32
delivery|68|payload_bytes|u32
delivery|72|allocation_bytes|u64
delivery|80|first_handoff_ns|u64
delivery|88|deadline_ns|u64
delivery|96|next_retry_ns|u64
delivery|104|receiver_commit_sequence|u64
delivery|112|payload_lease_handle|u64
delivery|120|owner_completion_cookie|u64
delivery|128|payload_digest|u8[32]
delivery|160|schema_digest|u8[32]
delivery|192|trace_id|u8[16]
delivery|208|next_stream_index|u32
delivery|212|next_timer_index|u32
delivery|216|retry_round|u32
delivery|220|reserved_zero0|u32
delivery|224|result_detail_digest|u8[16]
delivery|240|reserved_zero1|u8[16]
delivery_flags|AMBIGUOUS=1|SYSTEM=2|RESPONSE=4|HAS_TTL=8
delivery_state|FREE=0|PREPARING=1|QUEUED=2|HANDED_OFF=3|WAIT_ACK=4
delivery_state|RETRY_WAIT=5|RECEIVED_PENDING=6|COMMITTING=7|ACK_READY=8
delivery_state|NACK_READY=9|COMPLETING=10|COMPLETED=11|CANCELED=12|RETIRED=13
delivery_ambiguity|QUEUED_to_HANDED_OFF_full_control_CAS_before_first_socket_write|never_reverse
delivery_result|ACK=sent_no_returned_owner
delivery_result|NACK=definite_original_owner
delivery_result|post_handoff_loss_cancel_shutdown_deadline=indeterminate_original_owner
dedup|DedupEntryV1|size=128|align=64|capacity=524288|bytes=67108864
dedup|0|control|atomic_u64
dedup|8|stream_handle|u64
dedup|16|message_id|u8[16]
dedup|32|stream_epoch|u64
dedup|40|sequence|u64
dedup|48|receiver_commit_sequence|u64
dedup|56|expires_ns|u64
dedup|64|payload_digest|u8[32]
dedup|96|status|u32
dedup|100|detail|u32
dedup|104|detail_digest|u8[16]
dedup|120|links|u64
dedup_states|FREE=0|RESERVED=1|COMMITTED_ACK=2|DEFINITE_NACK=3|EXPIRED=4|RETIRED=5
dedup_rule|ttl_ns=120000000000|per_stream=4096|global=524288
dedup_rule|logical_expired_iff_expires_ns_le_owner_now|cached_receipt_invalid
dedup_rule|expired_match=STALE_TARGET_LIFECYCLE|physical_row_stays_charged
dedup_rule|ordinary_lookup_never_unlinks_or_reuses
dedup_tree|red_black_key_sequence|height_max=24|comparisons_max=25
dedup_tree|insert_rotations_max=2|delete_rotations_max=3|ancestor_scratch_u32=32
dedup_tree|null=zero_black|root=nonzero_black|duplicate=no_insert_validate_identity
dedup_insert|CLRS|red_uncle_recolor_then_inner_rotate_then_outer_rotate|mirror_right
dedup_delete|CLRS|successor=min_right|red_sibling_then_both_black_then_near_then_far
dedup_delete|mirror_right|root_black_last
dedup_rotate_left|x.right=y.left|y.left=x|parent_or_local_root=y
dedup_rotate_right|x.left=y.right|y.right=x|parent_or_local_root=y
dedup_publish|local_root_fixup_then_stream_root_then_count_then_wheel_insert
dedup_reclaim_order|wheel_pop_then_tree_delete_root_count_then_clear_then_free
dedup_failure|all_bounds_before_first_link_write|postwrite_impossible_exit_70_no_rollback
dedup_golden|empty|insert_1|insert_1_2_3|insert_3_2_1|insert_1_3_2
dedup_golden|insert_1_through_4096|delete_odds_ascending|delete_evens_descending
dedup_links|left_plus1=bits0_19|right_plus1=bits20_39
dedup_links|expiry_next_plus1=bits40_59|RED=bit60|reserved_zero=bits61_63
dedup_links|tree_write_preserves_expiry|wheel_write_preserves_tree_color
dedup_wheel|DedupWheelV1|size=2048|align=64|owner_only
dedup_wheel|0|logical_expiry_cutoff_ns|u64
dedup_wheel|8|maintenance_sequence|u64
dedup_wheel|16|continuation_queued|u32
dedup_wheel|20|bucket_count|u32=121
dedup_wheel|24|reclaim_quantum|u32=1024
dedup_wheel|28|reserved_zero0|u32
dedup_wheel|32|reclaimed_total|u64
dedup_wheel|40|scanned_total|u64
dedup_wheel|48|reserved_zero1|u8[16]
dedup_wheel|64|buckets|DedupWheelBucketV1[121]
dedup_wheel|2000|reserved_zero2|u8[48]
dedup_bucket|DedupWheelBucketV1|size=16|align=8
dedup_bucket|0|expiry_epoch_second|u64
dedup_bucket|8|head_index_plus_one|u32
dedup_bucket|12|count|u32
dedup_wheel_rule|epoch=expires_div_1e9_plus_one_iff_remainder_nonzero
dedup_wheel_rule|bucket=epoch_mod_121|one_epoch_per_nonempty_bucket|head_push
dedup_reclaim|scan_headers=121|choose_smallest_due_epoch|rows_per_turn=1024
dedup_reclaim|max_bucket_rows=524288|max_bucket_turns=512|priority=8
dedup_reclaim|one_pre_reserved_continuation|yield_then_release_requeue
control_request|BrokerControlRequestV1|size=128|align=8|endian=network
control_request|0|version|u16=1
control_request|2|bytes|u16=128
control_request|4|operation|u32
control_request|8|request_generation|u64
control_request|16|expected_root_generation|u64
control_request|24|operation_timeout_ns|u64
control_request|32|object_bytes|u64
control_request|40|object_digest|u8[32]
control_request|72|operation_binding|u8[32]
control_request|104|flags|u32=0
control_request|108|reserved_zero|u8[20]
control_operation|STATUS=1|INSTALL_AUTHORITY_BUNDLE=2|BEGIN_DRAIN=3
control_operation|DRAIN_STATUS=4|SHUTDOWN_DRAINED=5|INSTALL_TLS_CREDENTIAL_ADOPT=6
control_operation|CONFIRM_TLS_CREDENTIAL_SENDER_CLOSED=7
control_object|op2=authority_bytes_complete_sha256_binding_zero
control_object|op3=object_zero_binding_candidate_artifact_sha256
control_object|op6=credential_bytes_public_bundle_digest_binding_handoff_nonce
control_object|op7=repeat_op6_object_and_binding_no_fd|op1_op4_op5=all_zero
control_envelope|op2_op6=TetraIPCHeader_HAS_FD|ancillary_profile=2
control_envelope|op1_op3_op4_op5_op7=no_fd|ancillary_profile=1
control_response|BrokerControlResponseV1|size=128|align=8|endian=network
control_response|0|version|u16=1
control_response|2|bytes|u16=128
control_response|4|status|u32
control_response|8|request_generation|u64
control_response|16|root_generation|u64
control_response|24|lifecycle|u32
control_response|28|readiness_bits|u32
control_response|32|membership_version|u64
control_response|40|route_version|u64
control_response|48|revocation_version|u64
control_response|56|active_nodes|u32
control_response|60|active_sessions|u32
control_response|64|active_streams|u32
control_response|68|delivery_records|u32
control_response|72|network_committed|u64
control_response|80|dedup_committed|u64
control_response|88|evidence_sequence|u64
control_response|96|detail_digest|u8[16]
control_response|112|reserved_zero|u8[16]
authority_bundle|ActorAuthorityBundleHeaderV1|size=256|align=8|endian=network
authority_bundle_limit|max_total_bytes=3211808
authority_bundle|0|magic|u8[8]=5434415554483031
authority_bundle|8|version|u16=1
authority_bundle|10|header_bytes|u16=256
authority_bundle|12|flags|u32=0
authority_bundle|16|total_bytes|u64
authority_bundle|24|authority_offset|u32
authority_bundle|28|authority_bytes|u32
authority_bundle|32|membership_offset|u32
authority_bundle|36|membership_bytes|u32
authority_bundle|40|route_offset|u32
authority_bundle|44|route_bytes|u32
authority_bundle|48|revocation_offset|u32
authority_bundle|52|revocation_bytes|u32
authority_bundle|56|authority_jcs_sha256|u8[32]
authority_bundle|88|membership_jcs_sha256|u8[32]
authority_bundle|120|route_jcs_sha256|u8[32]
authority_bundle|152|revocation_jcs_sha256|u8[32]
authority_bundle|184|profile_digest|u8[32]
authority_bundle|216|bundle_generation|u64
authority_bundle|224|cluster_trust_bootstrap_sha256|u8[32]
authority_bundle_bootstrap_rule|digest=nonzero_equals_active_TD008TB_cluster_bootstrap
authority_bundle_bootstrap_rule|authority_manifest=epoch_and_digest_match
authority_bundle_bootstrap_rule|mismatch=reject_before_staging
bundle_generation|start=1|exact_plus_one|failed_install_not_consumed|wrap_reject
authority_section|jcs_bytes_u32be|signature_bytes_u16be_64|reserved_zero_u16
authority_section|jcs|signature_u8_64|zero_pad_to_8
revocation_notice|schema=tetra.actor.revocation-notice.v1|max_payload_bytes=65536
revocation_notice|jcs_bytes_u32be|signature_bytes_u16be_64|reserved_zero_u16
revocation_notice|jcs_max_bytes=65464|jcs|signature_u8_64|no_padding
revocation_notice_keys|schema,cluster_uuid,authority_epoch,revocation_version
revocation_notice_keys|revocation_sha256,key_id,valid_from,valid_until
revocation_notice_signature|Ed25519_revocation_key
revocation_notice_signature|domain_tetra.actor.revocation-notice.v1_NUL_then_SHA256_JCS
route_snapshot|schema=tetra.actor.route-snapshot.v1|max_bytes=1048576|max_rows=1024
route_snapshot|max_validity_seconds=86400
route_snapshot_keys|schema,cluster_uuid,version,membership_version,membership_sha256
route_snapshot_keys|authority_epoch,key_id,valid_from,valid_until,routes
route_row_keys|node_id,node_epoch,address_hex,control_port,data_port
route_row_keys|leaf_spki_sha256,capability_digest
route_address|lowercase_hex_32|ipv4_RFC4291_mapped|no_DNS_no_zone
route_signature|Ed25519_membership_key|domain_tetra.actor.route-snapshot.v1_NUL_then_SHA256_JCS
authority_install|validate_all_reserve_all_build_inactive
authority_install|commit=RELEASE_membership_view_ptr
authority_install|failure_precommit=no_visible_mutation|failure_postcommit=fatal
heartbeat|period_ns=2000000000|suspect_ns=6000000000|down_ns=10000000000
heartbeat|counter=exact_plus_one_nonwrapping
node_down|self_identity_only|counter_exact_next|immediate_DOWN|not_membership_authority
revocation_notice_rule|higher=close_admission_readiness_and_peers_request_bundle
revocation_notice_rule|equal_same_digest=noop|lower=close_CONTROL
revocation_notice_rule|equal_other_digest=signed_equivocation_exit_70
event_priority|authority_revocation=1|membership_route=2|down=3|deadline=4
event_priority|session_failure=5|authenticated_ingress=6|retry=7
event_priority|dedup_physical_reclaim=8
event_priority|tie=command_sequence
reconnect|attempts=10|round_elapsed_ns=30000000000|cooldown_ns=30000000000
reconnect|connect_leg_ns=5000000000|base_ns=100000000|factor=2
reconnect|cap_ns=5000000000|jitter=full_HMAC
reconnect_round|start=1|exact_plus_one_per_round|wrap_route_RETIRED
remote_spawn_result|SPAWNED_ActorRef|FAILED_failure_returned_state
remote_spawn_result|PENDING_same_linear_ticket|REVOKED_INDETERMINATE_no_state
remote_monitor_status|MONITORING_ref|TARGET_EXITED_ref|NOT_CREATED_failure
remote_monitor_status|PENDING_same_linear_ticket|REVOKED_INDETERMINATE
remote_demonitor_status|REMOVED|TERMINAL_WON|SUPPRESSED|PENDING_ticket
remote_demonitor_status|INVALID|STALE|SHUTDOWN|input_consumed_all_arms
spawn_protocol|PREPARE_nonrunnable_then_CLAIM_publication_then_ACK
spawn_protocol|ACK_only_after_actor_root_lease_and_commit_sequence
spawn_protocol|same_id_all_digests_exact|replay_cached|never_second_actor
spawn_protocol|prepared_ActorSlot=TD005_READY_unpublished
spawn_protocol|CLAIM=TD005_READY_to_SCHEDULED_registry_ticket_cell_publication
spawn_protocol|PREPARED_rollback_revokes_DORMANT_ticket_and_queue_credit
spawn_ownership|pre_DATA_local_proof_or_authenticated_no_CLAIM_returns_state
spawn_ownership|post_CLAIM_never_returns_state|horizon_revoked_indeterminate
spawn_ownership|state_return_requires_terminal_tombstone_rejecting_every_later_CLAIM
spawn_ownership|possible_CLAIM_without_terminal_noncommit_proof_returns_no_state
spawn_timers|prepared_ns=30000000000|resolution_ns=120000000000
lease_timers|renew_period_ns=2000000000|expiry_ns=10000000000
lease_timers|deadline_wins_at_equality|tombstone_ns=120000000000
lease_owner|source_full_ActorRef_creation_epoch_node_epoch
lease_owner|owner_cleanup_stop_renew_then_durable_REVOKE_then_local_detach
lease_owner|destination_child_terminal_before_supervisor_detach|no_detach_api
monitor_protocol|source_precredit|destination_proxy_before_subject_ACTIVE
monitor_protocol|ACK_before_DOWN|create_cancel_query_idempotent_exact_token
monitor_protocol|wire_create_is_MONITOR_CREATE_then_MONITOR_ACK_no_prepare_commit
monitor_protocol|node_loss_ACTIVE_owner_DOWN
monitor_protocol|zero_token_RESERVING_revoked_indeterminate_no_DOWN
monitor_protocol|node_loss_expires_subject_halves
monitor_source|MonitorRef_affine|demonitor_consume|flush_exact_local_DOWN
delivery_limits|ttl_ns=30000000000|attempts=10|inflight_per_stream=64
delivery_limits|reorder_window=64|gap_ns=5000000000
stream_limits|per_actor=64|per_route=1024|global=65536|entry_bytes=128|table_bytes=8388608
queue_limits|per_connection_frames=256|per_connection_bytes=8388608
queue_limits|runtime_owner_event_frames=256|runtime_owner_event_bytes=8388608
queue_limits|global_delivery_rows=4096|global_network_bytes=268435456
broker_limits|active_nodes=1024|peer_sessions=2048|local_sessions=256
broker_image|rust_static_PIE|glibc_2.43_pinned|SHSTK1_IBT0|Go_oracle_only
broker_threads|reactor=1|crypto_workers=C=max1_min4_affinity_quota|no_other_threads
broker_stacks|main_normal_shadow_each=8388608|worker_normal_shadow_each=2097152
broker_rings|control=1024|crypto_work=256|crypto_result=256|paired_result_credit
broker_allocator|arena=268435456|post_READY_address_space_growth=false
broker_seccomp|bootstrap_inherited|common_no_thread_TSYNC|role_children_then_READY
spawn_limits|combined_supervisors=4096|per_owner=32|per_peer=1024
spawn_limits|pending_subset=256|pending_per_owner=8|pending_per_peer=64
spawn_bytes|quarantine=16777216|provisional_decoded=16777216
spawn_bytes|outbound_encoded=16777216|inbound_encoded=16777216
spawn_bytes|per_request_encoded=65136|per_request_decoded_owned=65136
spawn_metadata|records=4096|record_bytes=256|total=1048576
lease_metadata|roots=4096x128|pages=4096x256|supervisors=4096x256
lease_metadata|application_total_bytes=2621440
monitor_limits|proxies=32768|per_owner=128|per_subject=512|per_peer=8192
monitor_metadata|record_bytes=256|broker_total_bytes=8388608
renewal_limits|lease_nodes=64|rows=36864|rows_per_frame=1023|frames=99
renewal_limits|bytes_per_tick=2362464|tick_ns=2000000000|mixed_kinds_same_peer
renewal_proof|sum_ceil_ni_1023_le_k_plus_floor_36864_minus_k_div1023_le99
broker_memory|managed_bytes=412090368|rss_bytes=536870912
BrokerControlStatusV1|OK=0|INVALID=1|UNAUTHENTICATED=2|STALE=3
BrokerControlStatusV1|RESOURCE_EXHAUSTED=4|NOT_READY=5|BUSY=6|FAILED=7
BrokerControlStatusV1|DEADLINE=8|SHUTDOWN=9
readiness|AUTHORITY_VALID=1|LOCAL_MEMBER_ACTIVE=2|CONTROL_BOUND=4
readiness|DATA_BOUND=8|ADMISSION_OPEN=16|AUDIT_HEALTHY=32
readiness|RUNTIME_OWNER_BOUND=64|TLS_CREDENTIAL_VALID=128|ready_mask=255
control_generation|start=1|exact_plus_one|zero_skip_replay_wrap_close
control_request_rule|mutations_require_exact_root_generation
control_request_rule|STATUS_DRAIN_STATUS_expected_root_generation_zero
control_request_rule|INSTALL_AUTHORITY_BUNDLE_timeout_ns=5000000000
control_request_rule|BEGIN_DRAIN_timeout_ns=30000000000
control_request_rule|op6_op7_timeout_ns=5000000000|same_absolute_deadline
control_request_rule|op6_op7=same_root_object_binding|other_timeout_zero
construction_prefix|same_authenticated_owner|gen1_op2_OK|gen2_op6_OK|gen3_op7_OK
construction_prefix|no_interleave|no_retry|no_root_change
launcher_receive|sessions=8|one_fd_credit_each|SO_PASSCRED
launcher_receive|one_recvmsg_DONTWAIT_CMSG_CLOEXEC|no_PEEK|no_input_TRUNC
launcher_receive|packet_bytes=240|staging_bytes=256|control_bytes=52
launcher_receive_fd|op2_or_op6_HAS_FD|credentials_then_exactly_one_right
launcher_receive_fd|op7_credentials_only|no_right
launcher_receive_fd|TRUNC_CTRUNC_extra_missing_malformed=close_guard_and_session
authority_fd_send|one_sendmsg|negative_not_transferred=close_fail
authority_fd_send|full=close_sender_then_receiver_guard
authority_fd_send|positive_short_uncertain=close_session_no_retry
authority_fd_lifecycle|affine_guard=through_validation_and_inactive_view_build
authority_fd_lifecycle|close_before=membership_view_release_store
authority_fd_lifecycle|never=fd_registry,socket_path,published_pointer
trust_bootstrap|TD008TB_cluster_bootstrap_digest=nonzero
trust_bootstrap|root_and_TLS_CA=distinct|root_rotation=requires_new_process
node_tls_credential|TD008TB_sealed_bundle=pre_READY|opaque_locked_signer=true
node_tls_credential|mlock|DONTDUMP|WIPEONFORK|dumpable=0|core=0
node_tls_credential|membership_issuance_floor=enforced
credential_handoff|op6_one_sendmsg|negative=no_transfer|full=wait_child_OK
credential_handoff|positive_short_uncertain=kill_reap
credential_handoff|receiver=derive_seed_public_zero_unmap_close_before_OK
credential_handoff|launcher_close_original=after_op6_OK_then_op7
credential_handoff|release_TLS_CREDENTIAL_VALID=only_after_op7|no_hot_key_swap
credential_rotation|READY_op2=same_bootstrap_authority_local_identity_epoch_spki
credential_rotation|authority_or_key_change=drain_process_replace_new_epoch
control_detail|OK=zero16|failure=first16_sha256_domain_status_u32be
WireStatusV1|OK=0|MAILBOX_FULL=1|MESSAGE_TOO_LARGE=2|TARGET_EXITED=3
WireStatusV1|INVALID=4|STALE=5|PROTOCOL_MISMATCH=6|RESOURCE_EXHAUSTED=7
WireStatusV1|RUNTIME_ERROR=9|CANCELED=10|SHUTDOWN=11|value_8=forbidden
WireDetailV1|MAILBOX_COUNT=1|MAILBOX_BYTES=2|DECODE_LIMIT=3|SCHEMA=4
WireDetailV1|TARGET_LIFECYCLE=5|RESOURCE_CREDIT=6|CANCEL=7|SHUTDOWN=8
WireDetailV1|INTERNAL=9
receipt|ACK=status_0_detail_0_commit_nonzero_detail_digest_zero
receipt|NACK=status_nonzero_detail_compatible_commit_zero_detail_digest_nonzero
receipt|wire_status_8=forbidden
receipt_detail|first16_sha256_domain_tetra.actor.wire-detail.v1_NUL_status_u32be_detail_u32be
receipt_detail|zero_prefix=fatal_encoder_failure
commit_order|authenticate_validate_reserve_decode
commit_order|mailbox_owner_commit_then_dedup_ACK
commit_order|precommit_failure_dedup_NACK|release_receipt
drain|close_all_admission|pre_handoff=SHUTDOWN
drain|post_handoff=until_existing_deadline_then_indeterminate
drain|COMMITTING=runtime_receipt_or_owner_loss_no_synthetic_receipt
drain|RECEIVED_PENDING_unsent=definite_SHUTDOWN_NACK
drain|flush_receipts|send_NODE_DOWN|close_sessions
drain|zero_stream_delivery_descriptor_buffer_local_session
drain|flush_audit|DRAINED
deployment|preflight=no_listener_no_private_key
deployment|restart=new_node_epoch_new_signed_bundle
deployment|rollback=newer_epoch_and_bundle_only
deployment|no_snapshot_rollback|no_plaintext_fallback
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=d3fc89534378485bddaab3be93f21cafd44a31e6f02215a98dca5a4c20332a24
payload_sha256=45d7d2795cf0d0be67ee86f4852180673fc91f8800e2135be5ad9d3e83cadce0
-->

Actor physical candidate SHA-256:
`45d7d2795cf0d0be67ee86f4852180673fc91f8800e2135be5ad9d3e83cadce0`.

That exact digest is the architecture authority. Future implementation and
runtime reports must bind it separately and cannot replace it with a generated
token, copied status or roadmap-topology witness.

## 16. Ownership, concurrency and memory ordering

The Rust Node Agent/Broker reactor is the sole writer of membership views,
route state, session control, stream state, dedup links, timer wheels, readiness
and resource counters. Crypto workers consume only generation-bound immutable
work cells and publish one immutable result into a pre-reserved cell. The
application runtime publishes immutable local-IPC commands and receipts. No
worker, Go oracle, launcher or audit sink mutates a broker table payload.

The application completion owner is the sole writer of its route mirror and
TD-005-RS node-watch state. Broker and application tables share no pointer,
handle, control word or route index. Local IPC carries the full authenticated
identity and a session sequence; each side resolves only in its own namespace.

The application completion owner is also the sole allocator/writer of
`RemoteLeaseRootV1` and `RemoteLeaseSupervisorV1`. The source Actor retains its
quarantined state in compiler-inaccessible storage. The broker owns only an
encoded request lease. Destination RUNTIME_OWNER owns provisional decoded state
and is the sole owner that may publish or terminalize the child ActorSlot. A
broker result can request that transition but cannot perform it.

TD-005-RS relation control is the sole local visibility linearization for
remote DOWN. The broker owns `RemoteMonitorProxyV1`, not MonitorRecord. Source
and destination runtimes own their respective record halves. MONITOR_ACK and
MONITOR_DOWN are immutable inputs; the completion owner revalidates token,
record generation, complete Actors and both creation epochs before any CAS.

Command and result queues are bounded sequence rings. A producer reserves count
and byte credit, fills one immutable cell and release-publishes its sequence.
The owner acquire-consumes before reading. It writes result bytes before
release-publishing completion; the reactor or application runtime acquire-loads
before acting. Queue generation and position never wrap; exhaustion closes
admission before alias.

The owner release-publishes a complete record control only after its
non-atomic fields are initialized. Readers acquire control, validate generation
and immutable identity, then read payload. Recycle full-control-CASes to an
exclusive terminal state, proves no references, clears payload, installs the
next generation and release-publishes FREE. A stale handle cannot read a
recycled payload.

The application runtime's Kernel reactor owns application-side IPC readiness.
Its CPU completion owner validates the Node Agent session and delivery cookie
before waking a parked Actor. The Node Agent never dereferences ActorSlot,
memrt, payload owner or mailbox pointers. The runtime never interprets a peer
TLS object or raw socket. This is the compatibility boundary between TD-002 and
the external broker process.

## 17. Resource limits

The exact closed limits are:

- active signed nodes: 1,024, including the local row;
- broker-local and per-application lifetime remote routes: 131,071 each;
- application route mirror: 128 bytes per entry and 16,777,088 bytes total;
- broker and per-application route lookup index: 1,048,576 bytes each;
- peer sessions: two per remote node, 2,048 table slots;
- authenticated local sessions: one RUNTIME_OWNER plus 255 LOCAL_STATUS;
- authenticated launcher-control sessions: eight;
- streams: 64 per Actor, 1,024 per route, 65,536 total inbound plus outbound;
- stream records: 128 bytes and exactly eight MiB total;
- delivery/reorder/retry records: 4,096, 64 per stream, 256 bytes each;
- dedup: 4,096 per stream, 524,288 total, 128 bytes each and exactly 64 MiB;
- payload: 65,536 bytes; rounded frame allocation: 66,048 bytes;
- per-peer queue: 256 frames and eight MiB;
- RUNTIME_OWNER route-event queue: 256 frames and eight MiB, under the global
  network parent;
- network/broker dynamic buffers: 256 MiB process-wide;
- remote-spawn pending plus ACTIVE supervisors: 4,096 process-wide, 32 per
  source Actor and 1,024 per peer; pending is a subset capped at 256 process-wide,
  eight per source Actor and 64 per peer;
- remote-spawn source quarantine: 16,777,216 bytes per application; receiver
  provisional decoded state: 16,777,216 bytes per application; each is a hard
  sublimit of STATE_TASK_REGION and the one-GiB process parent;
- remote-spawn outbound encoded requests: 16,777,216 broker bytes; inbound
  encoded requests: 16,777,216 broker bytes; both are hard sublimits of the
  existing 256-MiB NETWORK_BROKER parent, not additive bypasses;
- remote spawn request state: 65,136 encoded and 65,136 decoded-owned bytes;
  byte limit plus one fails before ID allocation or source quarantine;
- remote-spawn receipt/tombstone rows: 4,096 `RemoteSpawnRecordV1`, exactly
  1,048,576 fixed broker bytes;
- remote monitor proxies: 32,768 process-wide, 128 per owner Actor, 512 per
  subject Actor and 8,192 per peer, exactly 8,388,608 fixed broker bytes;
- remote lease roots: 4,096 rows plus 4,096 handle pages and 4,096 supervisors,
  exactly 2,621,440 fixed application-runtime bytes;
- lease-bearing remote nodes: 64; renewal batching mixes SPAWN and MONITOR rows
  for the same peer and emits at most 99 CONTROL frames, 36,864 rows and
  2,362,464 bytes per exact two-second tick;
- retry: ten attempts and 30 seconds; gap: five seconds; dedup/tombstone:
  120 seconds;
- control queue: 1,024 commands; authority queue: eight bundles;
- TLS/codec work and result queues: 256 each;
- redacted audit ring: 4,096 events;
- broker main/reactor pthread: exactly one;
- crypto pthreads: exactly
  `C=max(1,min(4,affinity_count,quota_count))`, frozen before READY;
- broker thread total: exactly `1+C`, with no other pthread, task or goroutine;
- control ring: 1,024; crypto work ring: 256; crypto result ring: 256;
- main normal and shadow stacks: 8,388,608 bytes each;
- each worker active normal and shadow stack: 2,097,152 bytes each, with two
  65,536-byte external guards plus exact TLS/TCB tail and page pad;
- worker transient scratch: 262,144 bytes each, carved from the existing
  268,435,456-byte network/TLS arena rather than added above it;
- post-READY address-space growth, allocator backing syscall and hidden queue:
  zero.

Before credential adoption, listener bind and READY, the reactor maps,
prefaults and charges the complete 268,435,456-byte network/TLS arena, every
table and ring, allocator metadata and all worker scratch lanes. Rust and
AWS-LC may allocate after READY only from typed pre-reserved extents carrying
owner, size class and nonwrapping generation. Ordinary exhaustion returns
bounded `RESOURCE_EXHAUSTED` before connection, delivery or route mutation.
Wrong-owner free, double free, stale generation, canary mismatch or arithmetic
overflow is process-fatal. `mmap`, `mremap`, `brk`, `memfd_create`, executable
`mprotect` and every other address-space growth path are blocked by the common
post-topology filter.

The word "executable" in the preceding historical classification does not
narrow the successor: after common seal, every `mprotect` and
`pkey_mprotect` call rejects, including read/write-only protection changes.
The allocator is exactly `TetraBrokerGlobalAllocV1`, with the 4,096-byte header,
64-byte per-page descriptors, 12 page orders and sole selected-symbol closure
defined by the allocator authority digest above. No Rust System allocator,
ptmalloc/tcache/morecore, callback, host fallback or second arena exists.

The exact worker-stack authority defines caller-owned dual-guard reservations,
224-byte descriptors, 192-byte entry receipts and hidden create/seal/join
symbols. The seccomp authority defines the generated classic-BPF templates and
bootstrap/common/worker/reactor matrices. Only the reactor's authenticated
post-join callsite may unmap one exact whole reservation tuple; every worker,
partial, generic, repeated or early unmap rejects.

At `C=4`, broker normal plus shadow stack extents are exactly 33,554,432 bytes.
They are not part of `managed_bytes=412,090,368`; the release ledger adds them
exactly once to process RSS and separately records normal guard and TLS/TCB
metadata. The combined measurement must remain within the unchanged
536,870,912-byte RSS ceiling. Omitting, hiding inside another class or double
charging these bytes rejects evidence.

For renewal, let `n_i` be combined SPAWN plus MONITOR rows for nonempty peer
`i`. Rows of both kinds may share one peer batch, but a batch never mixes peer
sessions. With `sum(n_i) <= 36,864`, `k <= 64` and 1,023 rows per frame:

```text
sum(ceil(n_i / 1023))
= k + sum(floor((n_i - 1) / 1023))
<= k + floor((36,864 - k) / 1023)
<= 99
```

The adversarial maximum uses 64 nonempty peers and distributes remaining rows
to cross 35 additional 1,023-row boundaries. Exact serialized bytes are at most
`36,864 * 64 + 99 * 32 = 2,362,464`. A fixed 99-descriptor,
2,362,464-byte renewal arena is reserved from NETWORK_BROKER before READY and
reused only after the prior tick drains. The 100th frame, 36,865th row or
2,362,465th byte rejects lease admission before mutation.

Admission reserves the global parent before the narrower class and rolls the
child back before the parent. Dedup uses its distinct 64-MiB parent. The fixed
route, node, session, stream, delivery, remote lifecycle and timer metadata is
allocated and charged before READY and never grows or relocates. The two encoded
spawn pools are carved from the existing dynamic network ceiling. Adding only
the 9,437,184 fixed broker bytes for spawn records and monitor proxies changes
the broker managed-memory ceiling from 402,653,184 to 412,090,368 bytes. The
release RSS ceiling remains 536,870,912 bytes in the calibrated Linux-x64
profile. The application remote-lease arena and two 16-MiB state sublimits are
charged to its existing one-GiB and STATE_TASK_REGION parents. A limit plus one
fails before ID, pointer, socket, ActorSlot, mailbox or source-owner mutation.

## 18. Failure behavior

- malformed, unauthenticated, stale or wrong-role input closes the narrowest
  session before Actor allocation;
- signed authority rollback or mismatch preserves last-good bytes, closes new
  admission and makes readiness false;
- expired authority or explicit revocation closes matching sessions
  immediately;
- resource exhaustion returns a typed definite failure before handoff, or a
  legal pre-commit NACK at the receiver;
- remote-spawn failure before first DATA handoff returns its source from local
  proof; after handoff only a retained authenticated no-CLAIM NACK returns it;
  failure after CLAIM resolves to spawned or revoked_indeterminate;
- remote-spawn ticket drop stops renewal, queues REVOKE and drops quarantine in
  that order; a partitioned child is terminalized at its ten-second lease
  deadline without waiting for source cleanup;
- after HANDED_OFF, absence of a valid receipt yields only
  `delivery_indeterminate` at the existing deadline;
- route DOWN closes streams, retains 120-second tombstones and emits one
  outage-generation NODE_DOWN per watch and remote monitor owner half;
- remote-monitor source loss removes destination subject halves without sending
  to the dead watcher; subject death uses its reserved proxy to retain exactly
  one MONITOR_DOWN until ACK or node loss;
- attached socket-detach failure, duplicate owner, generation mismatch,
  receipt-after-commit contradiction or resource nonconservation writes a fixed
  redacted diagnostic and exits 70 without freeing live state;
- broker shutdown timeout does not force free sessions, payload leases or
  dedup rows.

Partition behavior is local and deterministic: lack of valid heartbeat causes
SUSPECT then DOWN; neither side asserts which network component failed. A newer
signed view may authorize reconnect. No quorum, split-brain merge or partition
healing claim is made.

## 19. Migration and compatibility

Implementation order is fixed:

1. V1-069C pins Rust/glibc/AWS sources, lands custom entry/linker and exact
   source patches, proves static-PIE selected-object closure, creates the fixed
   pthread/ring/arena substrate and leaves all network admission closed.
2. V1-070 implements Rust authenticated Node Agent control and secure local IPC;
   the Go package gains only the shared nonpromoting oracle/launcher corpus.
3. V1-071 implements Rust authority publication, membership, immutable routes,
   heartbeats and reconnect from the generated physical schemas.
4. V1-072 implements Rust ordered delivery, dedup, bounded backpressure,
   receipt/owner results and shared model/golden tests.
5. V1-073 implements the exact rustls/AWS-LC mTLS profile, operation-6/7 locked
   credential adoption, signer, revocation and readiness bit 255.
6. V1-073E proves the complete semantic remote-entry executable closure before
   remote lifecycle code is promotable.
7. V1-073R implements Rust PREPARE/CLAIM remote spawn, leases, remote monitor
   halves, node-loss fanout and compiler/runtime binding using V1-073E.
8. V1-074 aggregates authenticated launch, preflight, drain, deployment,
   rollback, package and final image evidence; it creates no first broker
   substrate, TLS, membership, delivery or remote-lifecycle implementation.
9. Every downstream benchmark/package/release row consumes V1-069C and V1-074
   image-closure digests and proves the plaintext Go broker is absent.

The legacy frame, one-slot ActorRef, plaintext HELLO, loopback broker and
legacy `tetra.actors.distributed-runtime.v1` report are incompatible diagnostic
inputs. They may remain in an isolated nonpromoting test binary, but no dual
decoder, downgrade, adapter or production fallback is permitted.

Legacy `core.spawn_remote(node_id: Int, name: str)` and
`__tetra_actor_spawn_remote` are not promotable APIs. A temporary compile-time
wrapper is legal only when node and entry are static, the entry maps uniquely to
the generated `RemoteActorEntry` row, all typed validation is emitted and every
closed algebraic outcome is represented. The old `-1` ambiguity return, FNV
entry hash, dynamic name or raw node handle can appear only in diagnostic
evidence and must make the release manifest fail.

Compatibility requires exact equality of this canonical digest, TD-005-W
physical ABI, Actor runtime ABI, Kernel combined digest, generated Sendable
registry, distribution profile and authority bundle. A stale object or peer
fails before route or payload access. macOS, Windows, wasm distributed actors,
QUIC, compression, relay mode and mixed-cluster federation are outside the v1
compatibility boundary.

## 20. Required negative tests and adversarial evidence

Dependency tests reject D24 without exact Actor base, Wire, relations, Kernel
or Security leaves; either `D24 -> kind32` or `kind32 -> D24`; Wire or relations
consuming D24; a D24 digest embedded in the kind-32 preimage; and any
topological replay with a backedge or cycle. Runtime handle 4 remains separate
from kind-32 handle 3 in every test.

Tests must cover:

- membership rollback, equal-version mutation, expired authority, wrong key,
  cross-cluster bundle, duplicate node, 1,025th node and route row mismatch;
- `MSG_PEEK`, two-call sizing, 0/2/253 authority-bundle rights, missing or
  duplicate credentials, `MSG_TRUNC`, `MSG_CTRUNC`, malformed cmsg, wrong
  operation/`HAS_FD`, fd-count drift, bundle fd or mapping surviving view
  publication, negative/full/positive-short operation-2 send outcomes and ninth
  queued authority bundle;
- absent/rolled-back/torn TD-008-TB state, bootstrap/bundle digest mismatch,
  offline-root/TLS-root substitution, credential chain/SPKI/SAN/seed mismatch,
  failed locked-signer custody syscall, secret in argv/environment/log/report,
  hot leaf-key swap and old-node-epoch credential reuse;
- operation 6 before initial operation 2, op2/op6/op7 interleaving, missing or
  extra operation-6 fd, operation 7 with an fd, changed generation/root/deadline/
  bytes/public digest/nonce, sender close before child OK, sender-retained fd,
  negative/full/positive-short send outcomes, resend, readiness before op7 and
  membership below the credential issuance floor;
- route 131,072, route-index rebind, same epoch with changed SPKI/capability,
  node-slot ABA and ActorRef resolution during DOWN/reconnect;
- broker route index injected as an application index, cross-process table
  pointer, full 262,144-bucket collision chain, RouteStateEvent gap/replay and
  full local event queue;
- ROUTE_RESOLVE identity mismatch, forged route digest, error with nonzero
  metadata and mirror publication before successful response;
- forged NodeIdentity, stale mirror generation, node IDs 0, 0x7fffffff,
  0x80000000 and 0xffffffff, lookup LIVE then watch-DOWN race and unavailable
  with every exact NodeDownReason;
- second RUNTIME_OWNER, LOCAL_STATUS Actor frame, owner-session loss and
  same-node-epoch owner rebind;
- wrong role, wrong initiator, duplicate CONTROL/DATA, stale TLS exporter,
  SAN/HELLO substitution, second active role and close/reconnect overlap;
- heartbeat zero, replay, skip, wrap, version mismatch and arrival exactly at
  six- and ten-second boundaries;
- revocation versus heartbeat, snapshot versus down timer and reconnect versus
  drain at every priority boundary;
- stream 65,537, per-Actor 65, per-route 1,025, sequence wrap, stream-epoch
  wrap and stale tombstone resurrection;
- reorder offsets -1, 0, 63 and 64; five-second gap; duplicate sequence with
  changed message ID or digest;
- ACK before mailbox commit, ACK with zero commit sequence, NACK after commit,
  status 8 on wire and every illegal status/detail pair;
- RUNTIME_OWNER response with stale session/request/object handle, owner death
  before response and owner commit followed by local response loss;
- disconnect before and after HANDED_OFF, partial socket write, ACK loss,
  retry attempts 1/10/11 and deadline at 30 seconds;
- remote spawn 257th pending, ninth pending per Actor, 65th pending per peer,
  4,097th combined supervisor, 33rd combined per owner, 1,025th combined per
  peer and 65,137th encoded/decoded byte;
- remote spawn PREPARE loss, duplicate PREPARE, PREPARED loss, CLAIM loss,
  duplicate CLAIM, ACK loss, QUERY at every state and same ID with each bound
  digest changed independently;
- source Actor cleanup before root publication, after root CAS, after supervisor
  insertion, after quarantine and before/after each PREPARE/CLAIM handoff;
- PREPARED versus exact 30-second expiry, CLAIM publication versus REVOKE,
  child death before ACK, source owner death before/after CLAIM, source node
  loss, ten-second lease equality and 120-second receipt boundary;
- invented `REMOTE_PREPARED` ActorSlot lifecycle, PREPARED without READY,
  missing DORMANT ticket or queue credit, public lookup before CLAIM and
  PREPARED rollback that leaks either reservation;
- quarantine returned only for authenticated NOT_COMMITTED, never after CLAIM;
  success, definite failure, horizon and ticket-drop each release it once;
- copied/forged/wrong-kind resolution handle, double resolve, resolve after
  consume, drop after resolve, early return, throw, cancellation, language
  unwind and immediate process kill;
- forged RemoteSpawnSafe flag, missing maximum, decoded expansion, compression,
  capability/island state, wrong serializer and remote-entry row substitution;
- MESSAGE and SPAWN_PREPARE with absent, shifted, duplicated or field-mutated
  privacy envelope, value-only payload digest, wrong purpose registry, absent
  `actor.remote`, Credential class or decode/mailbox mutation before policy;
- remote monitor CREATE versus target terminal at every admission boundary,
  ACK before subject attach, DOWN before ACK, duplicate DOWN and token mismatch;
- remote monitor CANCEL versus DOWN at every control CAS, flush versus queued
  and consuming DOWN, QUERY for ACTIVE/TERMINAL/CANCELED/ABSENT, owner cleanup
  and node loss on both halves;
- 32,769th remote proxy, 129th owner, 513th subject, 8,193rd peer monitor,
  65th lease-bearing node and renewal batch rows 0/1/1,023/1,024;
- lease replay, reconnect sequence skip, duplicate token in one batch, wrong
  owner/creation epoch, deadline equality, counter wrap, 100th renewal frame,
  36,865th row and 2,362,465th renewal byte;
- duplicate committed message, duplicate definite NACK, dedup expiry boundary,
  4,097th per-stream and 524,289th global dedup row;
- sorted, reverse and adversarial red-black insertion/deletion, 26th comparison,
  third insertion rotation, fourth deletion rotation, bad color/link and stale row;
- one 524,288-row expiry bucket with exact 512 reclaim turns while two-second
  heartbeats remain ACTIVE; 1,025th row in one turn and mixed bucket epochs;
- every queue and byte cap plus one with conservation checks after rollback;
- control without launcher authentication, wrong memfd type/seals, overlapping
  bundle sections, trailing bytes and private-key material fixture;
- any production Go broker/TLS/signer symbol, Go listener, per-connection
  task/thread, worker count outside frozen `C`, extra pthread, 257th crypto
  work/result cell, result publication without a reserved credit, two workers
  owning one TLS generation, plaintext listener, remote control or environment
  fallback;
- legacy clone fallback, wrong 2,097,152-byte clone span, unmatched shadow
  stack, TSYNC after role divergence, missing role-filter acknowledgement,
  address-space growth after READY and reachable NSS/dlopen path;
- drain with pre-handoff, handed-off, inbound pending, COMMITTING, cached ACK,
  peer EOF and audit backpressure;
- failed candidate preflight, post-cutover failure, reused rollback epoch,
  lower snapshot rollback and attempted plaintext artifact restart;
- stale producer, ABI, schema, command, profile, environment or historical
  report reuse.

Race tests run at least three times. Membership/delivery/broker fuzz targets run
at least 30 minutes each. Broker stress runs 20 repetitions and a two-hour
campaign injects every listed network fault once per ten-minute epoch. The
campaign proves no duplicate mailbox commit and no table/resource leak.

## 21. Evidence gates and invalidation

V1-069C first produces `actor-broker-image-closure.json` and proves the pinned
static-PIE entry, selected-object SHSTK closure, exact pthread/clone3/shadow
topology, three-level seccomp tree, rings, allocator, source patches and dormant
NSS/dlopen containment. V1-071 produces `actor-cluster-membership.json` and
proves signed-view publication, route immutability, NodeIdentity/watch reasons,
heartbeat boundaries and exact caps. V1-072 produces `actor-delivery.json` and
proves every message,
remote-spawn and remote-monitor ambiguity point, receipt pair, ordering, dedup,
lease and owner outcome. V1-073 separately proves the TD-008-SP1 TLS and
revocation profile plus the TD-008-TB operation-6/7 handoff, close-once outcomes
and credential-validity publication. V1-073R proves the Rust remote spawn,
monitor and compiler binding after V1-073E. V1-074 produces
`actor-broker-deployment.json` and aggregates the exact V1-069C image plus
V1-070..V1-073R semantics. It proves authenticated launcher/image/fd identity,
fixed workers, memory ledger, exact 255 readiness mask, drain, preflight,
rollback and package placement. It cannot replace a missing parent with a Go
test or implement first broker behavior.

The V1-072 raw-event schema includes spawn ID, monitor ID, token digest, both
complete Actor identities and creation epochs, source/receiver control states,
claim commit sequence, lease deadline/sequence, quarantine owner state, byte
credits and terminal reason. Its independent validator reconstructs every
PREPARE/CLAIM, create/cancel/down, ticket and node-loss state machine. It rejects
an ACK before Actor publication, a monitor ACK before proxy plus subject attach,
state returned after CLAIM, a visible DOWN after successful flush, any duplicate
Actor publication/event, or a credit total outside section 17.

V1-072 includes one million saturated-tree duplicate lookups across sorted,
reverse and seeded adversarial orders. The validator rejects any lookup over 25
comparisons or insert/delete over two/three rotations and independently rebuilds
every section 11 golden packed-link transition. V1-082 then consumes the same
implementation in the TD-012 calibrated mTLS parity row, which must meet
throughput ratio 0.70 and p99 ratio 1.50 without disabling dedup.
The saturated-wheel row expires all 524,288 entries in one epoch, proves 512
quantized reclaim turns, injects each exact two-second heartbeat and rejects
SUSPECT/DOWN, a turn over 1,024 rows or maintenance priority above ingress.

Each evidence envelope records source commit and clean tree, this source and
canonical digest, all parent decision/ABI/schema digests, exact producer and
validator binaries, command argv, toolchain, environment profile, raw event
trace and artifact digest. Domain validators recompute state transitions,
resource conservation, receipt ordering and final verdict from raw events
without consuming the producer verdict.

A change to any source digest, layout, enum, authority or generated entry
schema, role, token preimage, credential profile, handoff field/state, readiness
bit, event priority, timer, cap, retry/lease function, owner boundary, failure
rule, producer, validator, command, toolchain or environment invalidates every
affected row and all transitive aggregates.
Copying, renaming or re-signing historical output does not refresh evidence.

## 22. Rejected alternatives, residual risks and change control

The trusted central relay, embedded per-application mesh and gossip membership
alternatives are `REJECTED`. An implementation may not revive them as an
optimization or fallback.

Residual nonclaims are:

- no exactly-once execution or side effects;
- no global cross-stream ordering;
- no detached remote spawn, implicit spawn monitor or transferable owner lease;
- no quorum consensus, automatic partition merge or multi-region control
  plane;
- no transparent continuation across a broker process/node epoch change;
- no protection after cluster root, local root, kernel, ptrace or native TLS
  compromise;
- no production claim until same-commit evidence passes;
- access to real offline-root/leaf-key material, privileged provisioning and
  publication actions remains an external human/credential gate; their
  technical formats, validation and custody are fully decided by TD-008-TB.

Any change requires a successor decision, new canonical digest, compatibility
and migration plan, negative fixtures, causal evidence invalidation and two
fresh independent swarm reviews. No implementation task, release template or
historical report may amend this record.

Final status: `DECIDED`.

## 23. Security-authority projection

This projection is the closed Actor distribution authority consumed by broker
readiness. It binds identity, delivery semantics and hard resource ceilings;
no implementation task may choose different defaults.

<!-- BEGIN ACTOR_DISTRIBUTION_SECURITY_V1 -->
```text
schema=tetra.security.actor-distribution.v1
decision=TD-005-D
implementation_owner=V1-073R
parent.KERNEL_MEMRT_COMBINED.projection_sha256=f22d25fba1d46036dc63bcabcc5fad5363b40a9283065da310f86ecac7df5c72
parent.SECURITY_PRIVACY.projection_sha256=0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d
parent.ACTOR_CREDENTIAL_RUNTIME.projection_sha256=b426a7582f2aebbfe0c98fcdd937e452e962fbe4e86bd4f2eafa67d3b52d25c4
topology=ONE_ROOT_OWNED_NODE_AGENT_PER_NODE
application_boundary=AUTHENTICATED_LOCAL_IPC_WITH_NO_DIRECT_PEER_SOCKET
peer_transport=TLS13_MUTUAL_AUTH_PLUS_SIGNED_MEMBERSHIP_AND_REVOCATION
actor_tls_identity=PHYSICAL_KERNEL_WORKER_BINDING_NO_CONTEXT_SUBSTITUTION
delivery=ACK_ONLY_AFTER_RECEIVER_MAILBOX_OWNER_COMMIT
delivery_ambiguity=LOCAL_DELIVERY_INDETERMINATE_NEVER_WIRE_STATUS
ordering=PER_STREAM_FIFO_NO_GLOBAL_ORDER
dedup=COMMITTED_ACK_TABLE_BOUNDED_524288_ROWS
active_nodes=1024
peer_sessions=2048
streams=65536
delivery_rows=4096
network_bytes=268435456
remote_supervisors=4096
monitor_proxies=32768
control_queue=1024
retry=TEN_ATTEMPTS_WITH_30S_ABSOLUTE_DEADLINE
partition_merge=FORBIDDEN
exactly_once_side_effects=NOT_CLAIMED
unbounded_resource=FORBIDDEN
fallback=FORBIDDEN
```
<!-- END ACTOR_DISTRIBUTION_SECURITY_V1 -->
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=5d9da026e519b906be79e8d43f9b9a922ba0415c36f2f148d58aeaf1d7974944
payload_sha256=b58202549285c0941bd73e25d7781e7e09ae8aef490e62a68dcd2c3f887b5666
-->

The exact inner UTF-8/LF bytes with one final LF form this projection.
