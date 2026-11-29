# SWO-93: private wasm32-web Memory CallABI — proposal 0

**Non-normative. Not implemented, approved, or eligible for release.** SWO-60 found no Web Memory
binding issuer or physical adapter in frozen `4400c33a45eafd29275450533b23bda0db74fcc5` (tree
`04980a7065af518ee1fa1a8cda8b26266ce8949b`). This proposal chooses an implementation boundary, not
an existing provider. Keep the current refusal until the Memory and Web/compiler owners
independently accept the provider, layout, and evidence boundary below. This does not depend on
SWO-91.

## Choose an in-image Memory issuer, not a compiler-minted pair

- Compiler-owned Web entry alone: It controls the call path but owns no Memory domain. Two
  constants, a heap cursor, or a private pair with no issuer-owned Memory records would only prove
  that values passed through a call. Reject.
- Private Web Memory provider linked into the checked image, called by a compiler-owned entry:
  Preferred conditional design. Memory authority must approve a target provider that actually
  establishes and owns an instance-local domain and allocator authority, with live records and a
  revocation rule. The reviewed provider implementation is pinned at build time and linked as
  private code into the same Wasm instance. The shim acquires from it; it never mints. No extra JS
  provisioning or Wasm feature is needed for the call transport. There is no such provider in the
  frozen source.
- Separately provisioned runtime provider: The Web build refuses external runtime objects and link
  objects; its named Surface bundle allowance and loader imports provide no Memory issuer. A
  host-supplied import/global, JS closure, side module or externally injected value would introduce
  a new authority crossing. Keep it out of this slice. A reviewed build-time input could only be
  considered under the in-image rules above.

The provider gap is concrete: there must be a Memory-authorized Web definition of the domain and
backing/allocator it governs, their owner and generations, and the code that atomically establishes,
validates and revokes that relationship. It must bind to this instance's own provider state, not to
an arbitrary exported linear-memory span. No app allocation is in scope, but invented descriptor
rows, dummy allocator handles and provider mocks cannot stand in for an actual domain and allocator
authority. If Memory owners cannot pin a real provider and resource without new host or
private-backing authority, there is no plan to enable this slice. Nothing here delegates Memory
issuance to the compiler or browser.

## One physical layout

The only source call is to a private, nonthrowing, direct `f(Int) -> Int uses mem`, once, in a
single synchronous entry. The source body uses total scalar operations only. There are no other
Memory calls or allocation operations, owner tokens, raw bounds/pointers, privacy, sret, inout/error
lanes, FFI/host calls, table or indirect dispatch, re-entry, callbacks, async, actors/tasks, or
Surface. No source signature or Memory effect rule changes.

- Public `tetra_main`. Exact parameters: None.
  Exact result: Result 0: source exit `Int`, `i32` (32 bits).
- Private `f`. Exact parameters: Slot 0: `domain_handle`, `i64` (opaque u64 bits); slot 1:
  `allocator_authority`, `i64` (opaque u64 bits); slot 2: source `Int`, `i32`.
  Exact result: Result 0: source `Int`, `i32`.

There is no linear-memory ABI struct, pointer-width truncation, padding, or split i32
representation. Only source slot 2 is visible to the source body. The public export points to the
shim; JS still calls it with zero arguments and gets an i32 on success. There is no new public
export, import, or table route for the shim's authority or for the private callee. Unrelated legacy
import declarations, if present, must be unreachable from this entry and its provider; they cannot
serve as a trap or cleanup path.

For the single row of each kind, bits 63–2 identify that provider row's nonzero 62-bit generation;
bits 1–0 are `01` for the domain and `10` for the allocator. The provider derives each ID from the
current live row; generation zero, incorrect tags and overflow reject. Both row generations and the
typed relationship are checked separately under the current entry. The first generations may have
the same ordinal, but the lanes cannot have equal bits or be exchanged; these ordinals need not be
globally unique.

Let `L` be the existing `DeriveLogicalCallABIDigestV3` output from the checked function contract,
with normalized Memory required and privacy absent; do not redefine it or substitute the native
physical/umbrella digest for it. Let `P` be the SHA-256 identity of the separately approved Web
issuer contract covering the scope and lifecycle below. The proposed Web physical digest is SHA-256
of these exact ASCII lines in order, LF separated with a final LF; substitute lowercase 64-digit hex
for `<L>` and `<P>`, neither zero. There are no literal spaces or other fields.

```text
tetra.call-abi.physical-digest.wasm32-web.private-scalar.proposal.v0
target=wasm32-web
logical=<L>
provider=<P>
entry=none->i32
callee=i64,i64,i32->i32
params=domain_handle,allocator_authority,source_int
handle_encoding=generation62,domain01,allocator10
source_local_base=2
transport=private_direct_once
```

The digest identifies the target layout and provider contract, not a live capability. A separate
build seal pins the exact approved provider implementation bytes to `P`, and relates caller, callee
and final binary to checked source and this physical identity. Missing, stale, or mismatched inputs,
logical/physical substitution, or an old/native/legacy target identity fail before selecting
reusable code, with no provider fallback. Hashing a Web generation manifest does not approve its
issuer.

## Where authority lives

- **Birth.** The engine gives each instance separate private Wasm globals and activations. Put the
  provider's domain row, allocator row, entry state and generations in unexported, unshared provider
  globals; do not use app/JS memory or imported globals. The approved provider installs the live
  domain and its linked allocator record for the current entry and checks that both current
  generations are nonzero. The compiler reserves the exact code and global indices (not source-name
  exemptions); source lowering cannot read/write those globals or spill, serialize, return, or
  capture either lane. The exported memory and mutable heap cursor remain outside the authority
  path.
- **Acquisition.** A fresh zero-argument shim first irreversibly claims the one entry, then
  privately acquires the two typed IDs from that provider. It moves the pair directly through the VM
  operand stack into the callee's compiler-reserved local slots 0 and 1, followed by the scalar into
  slot 2. No lane enters a source-addressable frame, stack slot in linear memory, or closure; no
  constant, default Root/TLS/legacy state, native initializer, JS, or arbitrary source integer can
  satisfy acquisition. The final binary must prove the unique direct edge and the exact producers of
  both lanes, not just their types.
- **Use.** Before executing source code, the callee prologue checks the live, unused entry and
  compares both nonzero IDs against the provider's current typed rows and their generations and
  owner/domain relationship. It consumes the entry's single validation right before the source
  block. Model IDs as provider-local row/generation names, not ambient bearer tokens. A valid
  context includes the actual instance and current shim activation, enforced by the sealed call
  graph and engine isolation as well as the private row check. A different instance cannot invoke
  this private edge, import/export these IDs, or write the rows. Numeric IDs alone can repeat across
  instances; equality of two i64s does **not** authenticate detached bits. Reject any mechanism that
  would let such bits reach the callee. If an independent reviewer requires runtime detection of
  numerically equal injected foreign IDs after relaxing that isolation, this two-lane design cannot
  meet it; do not weaken the boundary.
- **End and failure.** Only fresh entry may make the transition
  `fresh → claimed/unused → claimed/consumed → dead`. Normal return revokes both live rows and
  clears their handles before publishing the scalar result to JS. Wrong, missing, swapped, or stale
  rows trap before the source block or allocator effects. A second/reentrant public invocation traps
  before acquisition and cannot replace or revive a binding. An unexpected Wasm trap or termination
  can skip normal cleanup: the first claim has already closed the sole entry, unwinding destroys the
  authoritative activation, and no export/host path can reach residual rows. Nothing can revive
  them; discard the failed instance. This is effective revocation, not a claim that a trap securely
  erases bytes or runs allocator cleanup. No cross-instance/resume/transfer recovery path exists.

## Refusal and a paired proof, after review

Current lowerer, WASM policy, Surface routes and publication code remain unchanged. Any later
implementation must validate source eligibility and approved provider selection before lowering, and
revalidate identities, lane dataflow and the authority-closed graph against final Wasm before
writing **anything**. Invalid builds leave a clean destination empty and preserve any previous
generation byte-for-byte: app, loader, text-support Wasm, Surface page, generation manifest, UI
artifacts and explain outputs. UI/explain writes precede the manifest-backed publisher today; its
rollback alone cannot enforce this. An executable accepted on disk and a later runtime rejection are
distinct observations.

Use one total scalar source specimen (entry passes 35; `f` adds 7 to its argument) and its single
sealed output. No echo or test-issued identity replaces the approved provider.

- **Accept once.** Independently decode the emitted Wasm: `[] → [i32]` export, private
  `[i64,i64,i32] → [i32]` type, ordered acquisition-to-call stack flow, reserved locals, exact
  live-row check dominating source, normal revocation and no escaping/table/host edge. In the same
  protected attempt run those exact app/loader bytes in real Chromium. A separately reviewed
  read-only browser observation must witness the actual issuer-success, callee-authenticated and
  revocation blocks (bound to decoded PCs and one instance); report that trace and result 42, no raw
  lane data. If no trusted observer can distinguish those blocks, the result is unproven even if the
  scalar is correct.
- **Reject the paired retry/substitution.** On the same browser instance/output invoke
  `tetra_main()` again; witness the closed-entry rejection with no new issuance, accepted callee or
  source execution. As the matching build-side tamper, substitute only the order of the two
  same-typed hidden operands at the compiler verification boundary: typing still passes, provenance
  must not. It must fail before publication, both for an empty output path and against the previous
  good output hashes. No tampered executable is needed. Cross-instance transport is excluded by the
  decoded graph, not claimed from the retry or from comparing numeric tickets.

Before even proposing enablement, independently review the target Memory issuer and its real
backing, the exact type/identity and binary reachability proof, the protected browser observation
path, and all rejection-before-write boundaries. Preserve today's diagnostic
`target "wasm32-web" has no physical adapter for hidden Memory or owner-token CallABI v3` and its
minimal `uses mem` and real counter, text-input and Studio refusals; the 13 blocked source-bound Web
wrappers remain blocked. No inference from scalar Chromium, Node, WASI, `memory.grow`, native SWO-91
or a manifest hash. No owner-transfer, public ABI, Surface or SWO-48 acceptance credit.

**Frozen source anchors:** `docs/spec/memory/memory_core_v2.md:5–118`;
`docs/architecture/memory_callabi_raw_bounds_successor_v1.md:25–78`; V171 authority manifest and
task graph V1-032/V1-042; `compiler/internal/callabi/linux_x64_v3.go:22–55,136–158`;
`compiler/internal/lower/lower_owner_token_abi.go:66–117,129–179`;
`compiler/compiler_build_runtime.go:2630–2683,2709–2799,2929–2976`;
`compiler/internal/backend/wasm32_web/codegen.go:330–380,473–516,1170–1190,1232–1240`.
