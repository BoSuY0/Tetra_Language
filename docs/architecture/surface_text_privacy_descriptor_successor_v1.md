# Surface Text privacy descriptor successor v1

Status: `APPROVED`; decided 2026-10-15.
Implementation authority: none. This proposal permits no source, generated,
trust, or runtime-object change until the user approves it in a later turn.

## 1. Predecessors and scope

The primary frozen predecessor is `docs/architecture/surface_text_editing_v1.md`: section 5.3,
lines 466-495; section 6.8, lines 1987-1997; section 6.9, lines 2067-2290;
section 15, lines 3383-3424; sections 17, 20, and 21; and canonical rows 2488
and 2678. These clauses define the owner row and TEXT pair, hidden checked
handle and joins, copied provider ABI, privacy rules, shutdown, negative tests,
evidence, and canonical Surface Text Memory identity.

Frozen predecessors in `docs/architecture/` include `security_privacy_v1.md` sections 7, 8, 11, 13;
`surface_execution_and_evidence_v1.md` section 6.1 and its shutdown rule;
`memory_language_api_v1.md` section 7; the Successor rule in
`memory_callabi_raw_bounds_successor_v1.md`; and `ARCHITECTURE_FREEZE.md` sections 3 and 4.

This proposal fills one missing physical authority path. Existing text semantics, limits, source
layouts, public types, entry registers, budgets, Host boundaries, and failures stay unchanged.

## 2. Checked descriptor construction

For each privacy-bearing Surface or Surface Text callsite, the compiler must
form one checked effective privacy value. Its only inputs are the incoming
checked privacy context, the canonical `FunctionPrivacySummaryV1` values for
the participating actual arguments and implicit control flow, the verified
intrinsic certificate, and the frozen purpose and sink registries.

The join uses maximum class, bitwise-OR of valid flags, purpose intersection,
and the canonical provenance union. `open` includes initial text and the
accessibility name. A mutation includes the editor and its input. `copy_utf8`
also includes the destination. Trusted IME, accessibility, and clipboard
ingress includes its authenticated runtime descriptor. Missing indirect-call
information remains Credential with an empty purpose set.

The compiler emits an immutable `SurfacePrivacyTemplateV1` for each distinct
effective value. Its preimage is:

```text
"tetra.surface-text.privacy-template.v1\0" ||
class:u8 || flags:u8 || zero:u16 || purpose_mask_wire[32] ||
provenance_kind:u16be || provenance_depth:u16be ||
source_location_digest[32] || operation_id:u32be || parent_count:u16be || zero:u16 ||
sorted_unique_parent_digests[parent_count][32] ||
checked_join_digest[32] || sink_policy_digest[32]
```

`template_digest` is SHA-256 of that preimage. The checked join digest binds
the enclosing function-contract digest, privacy-summary digest, actual-value
roles, callsite identity, and intrinsic-certificate digest. Templates are
deduplicated by their complete bytes and sorted by template digest. Their
zero-based position is the registry ordinal. More than 14 templates fails with
`TETRA2705` before object emission. A dynamic join without an assigned template
returns privacy denial; no first-use insertion is permitted.

At process bootstrap, the compiler-owned Surface Runtime root creates the full
descriptors. It obtains one nonzero 16-byte process-local subject ID from the
authenticated raw entropy service. It uses that ID for every row in this root
generation. Entropy failure or a zero ID fails bootstrap as
`PRIVACY_ENTROPY`; no Surface or window is published.

For each template, the root computes the provenance digest with the exact
`tetra.privacy.provenance.v1\0` preimage and SOURCE, TRANSFORM, balanced JOIN,
or TRUSTED_REDACTION rules in `security_privacy_v1.md` section 8. It then
encodes the exact 128-byte little-endian `PrivacyDescriptorV1` from section 7.

The descriptor digest is exactly SHA-256 of
`"tetra.privacy.descriptor.v1\0" || descriptor_bytes[0:128]`. Reserved bytes
are zero and included. A source value, public Surface integer, summary digest,
annotation, zero digest, or caller-chosen subject ID cannot replace it.

## 3. Registry, handles, and Surface binding

The immutable registry is owned by Runtime owner handle 2 inside
`SurfaceRuntimeRootV1`. Its registry handle is exactly one. Its generation is
the root generation. It contains 1 through 14 assigned entries in template
order; later owner ordinals remain unassigned and cannot resolve.

For ordinal `o`, the hidden handle is `(registry_generation:u32 << 32) |
(o + 1):u32`. The root rejects a generation above `0xffffffff`. Every
descriptor and digest is nonzero and unique. Equal descriptors are deduplicated
before publication.

Bootstrap validates the template-table trust digest, obtains entropy,
materializes every descriptor and per-process callsite-manifest row, opens all
14 owner rows and 28 RENDER/TEXT pairs, and then release-publishes the registry
and root ACTIVE. Failure retires the attempt and performs the predecessor's
TEXT-before-RENDER rollback. ACTIVE registry bytes never change.

Every `SurfaceDomainOwnerSlotV1` stores registry handle one and the root
generation. Its owner handle remains `ordinal + 1`. The current native
companion assignment `registry_handle = ordinal + 1` is wrong and has no
compatibility meaning. An approved implementation must replace it with one;
old companion objects then fail trust and ABI validation.

The private Surface/window table binds each authenticated live Surface handle
and handle generation to one descriptor handle, ordinal, registry generation,
and descriptor digest before publication. The binding comes only from the
hidden context of the compiler-owned Surface creation path. It is immutable
until window teardown. Multiple live Surfaces can share one ordinal. A reused
handle generation cannot inherit an old binding.

`text.open` requires the Surface binding, hidden context, registry entry, and
owner row to agree exactly. Zero, literal, stale, cross-window, unbound, or
remapped Surface handles fail before allocation. No public `Surface` field or
source ABI changes.

## 4. Physical IR and CallABI v3

`PrivacyCallContextV1` is eight immutable u64 slots: descriptor handle,
registry handle one, registry generation, ordinal in the low u32 with a zero
high u32, then the four little-endian qwords of the descriptor digest.

Physical IR and PLIR record whether a function requires this context, its base
local, the context-contract digest, and the selected callsite-template
ordinal. A `privacy` function receives all eight slots. A non-privacy function
receives none. The verifier rejects partial contexts and value substitution.

The Linux-x64 CallABI v3 order becomes: sret if any; Memory pair if any;
raw-bounds pairs if any; privacy context if required; source values; owner
tokens.

The privacy extension has its own contract digest. That digest and the
requires-privacy bit enter logical and physical CallABI digests, `.t4i`, T4,
TOBJ, PLIR, cache, LTO, and indirect-call identity. Calls without privacy keep
their existing CallABI bytes and digests. Privacy exports and FFI imports are
refused; there is no ambient adapter.

Direct, indirect, closure, generic, Actor, Task, async-resume, and generated
Surface paths must forward the exact context or select an authenticated joined
context from the per-process callsite manifest. A context cannot be read by
source, stored in user memory, serialized, compared, captured, or retained
across its authenticated frame lifetime.

The Surface Text wrapper resolves and compares all context fields, then copies
only its descriptor digest into `TextSourceCallV1`. The existing provider ABI
stays four arguments in RDI, RSI, RDX, and RCX with its byte count in EAX.
The provider repeats registry and row resolution before each Memory operation.

## 5. Private resolver ABI

The sole symbol is `__tetra_surface_text_privacy_resolve_v1`. It is
compiler-owned, statically linked, absent from source and Host symbol tables,
and has no Host, libc, dynamic-loader, foreign-TLS, or callback edge.

Its Linux-x64 SysV inputs are: RDI = pointer to 32 descriptor-digest bytes;
ESI = 32; RDX = Surface handle for OPEN and zero otherwise; ECX = resolve kind;
R8 = pointer to zeroed, 64-aligned 128-byte output; R9D = 128. EAX returns status.

Resolve kinds are OPEN 1, USE 2, and CLEANUP 3. OPEN also validates the live
Surface mapping. USE requires an ACTIVE root and row. CLEANUP admits only the
same authenticated row during ordered closing and grants no allocation.

Output offsets are: 0 version:u32=1; 4 bytes:u32=128; 8 descriptor handle; 16 registry handle;
24 registry generation; 32 ordinal:u32; 36 zero:u32; 40 owner handle; 48 owner generation;
56 root generation; 64 TEXT domain; 72 TEXT authority; 80 descriptor digest[32]; 112 zero[16].
The TEXT pair is stack-local for one allocator operation and is zeroed immediately after it.

Statuses are OK 0, INVALID_ARGUMENT 1, NOT_ACTIVE 2, STALE_IDENTITY 3,
PRIVACY_DENIED 4, ABI_MISMATCH 5, and CORRUPT 6. A non-OK return leaves the
complete output zero. NOT_ACTIVE maps to HOST_DEAD and stale identity to the
frozen stale result. A valid but unauthorized context maps to privacy denial.
Invalid size, layout, registry, or trust maps to ABI mismatch before mutation.
An authenticated owner-row, directory, or memrt contradiction is CORRUPT and
must take sealed cleanup and process exit 70; it is never a normal source result.

## 6. Shutdown and trust inputs

Shutdown first closes new Surface and Text admission. It drains Text calls,
scrubs every editor and transfer, closes mappings and ExecDomains, and keeps
the immutable registry available to CLEANUP resolution. It then closes owner
rows 13 through 0, TEXT before RENDER. After no consumer or mapping remains, it
retires and scrubs the registry, subject ID, contexts, and callsite manifest,
then closes Runtime handle 2. The typed-owner directory quiesces last.

Trust adds the template-table, descriptor-layout, context-layout, descriptor-rule,
callsite-construction, CallABI-extension, Surface-binding, resolver-ABI, provider-object, and
companion-object digests. It also binds the frozen purpose/sink registries, Surface Text
source API/ABI/TextProfile digests, exported symbols, relocations, and internal call graph.
Each per-process manifest digest is runtime-root evidence, not a build-time constant.

Trust rows must be produced only by the existing constructors and locked
regeneration. Any changed input invalidates the runtime objects and all causal
evidence. A manual restamp, extra symbol, Host or foreign import, dynamic load,
or unlisted resolver caller rejects the final image.

## 7. Acceptance

Negative tests must mutate every descriptor, template, context, registry,
binding, resolver, output, status, reserved field, generation, ordinal, handle,
and digest field. They must cover entropy failure; the fifteenth template;
unassigned rows; duplicate digests; handle-one versus ordinal-plus-one; slot
reorder, truncation, capture, export, and source fabrication; stale and reused
Surface handles; cross-window substitution; nonzero failure output; caller,
Runtime, or RENDER pair substitution; pair retention; every shutdown cut; and
Host, libc, foreign, or unexpected-symbol reachability.

Native evidence must run compiled Tetra source on the real provider for every
assigned ordinal and for same- and different-context windows. It must run the
open/edit/copy/close probe on default and explicit v2, preserve accepted
exit/stdout/stderr, and use evidence-stop handling. Release traces must show
births equal releases and nothing live at exit. Exact-smaps 1,000- and
4,000-iteration loops must be flat and remain below 1,600,000 KiB. Trust and
link scans must prove the closed symbols and absence of Host or foreign calls.

## Decision requested

Approve this proposal to allow local implementation of the checked privacy context, immutable
registry, Surface binding, resolver, provider wiring, trust construction, and tests described here.
An unlisted dynamic context stays refused. Approval would not authorize a commit, push, publication,
Host or foreign call, allocator or compiler performance work, a limit change, or any other
frozen-contract change.

**Запит на рішення:** схваліть цю пропозицію для локальної реалізації контексту
приватності, реєстру, прив'язки Surface, резолвера, довіри й тестів. Це не дозволяє
коміт, push, публікацію, Host/сторонні виклики, роботу над швидкодією чи зміну контрактів.
