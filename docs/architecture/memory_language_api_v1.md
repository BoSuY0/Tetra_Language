# Tetra Memory Language API v1

Status: `DECIDED`

Canonical digest status: `PENDING_SHARED_DIGEST_CASCADE`

Decision ID: `TD-003`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This document freezes the source ownership API, raw Memory boundary and hidden
Memory call binding consumed by the Tetra v1 compiler and Linux-x64 runtime.
It consumes scalar decision TD-003-S and the provider/binding decision TD-004.
It also consumes the private worker-TLS successor
`TD-003B-MEMRT-WORKER-TLS-CONTROL-V1`. That successor changes no source
declaration, language-visible value layout or hidden CallABI slot, but it
invalidates the lifecycle/provider generation consumed below.

## 1. Problem, observed state and provenance

`drop(expr)` already reaches parsing, semantics, PLIR and lowering. `deinit` is
unsupported. Two island specifications still advertise `free(island)`. The
current unsafe `core.alloc_bytes(i32) -> ptr` returns a bare pointer and cannot
carry a linear owner, complete domain identity or allocator authority.

The current provider returns a 24-byte allocation record and currently has no
authority parameter. The selected successor changes the semantics digest of
all twelve v2-extension symbols because each acquires the same hidden lifecycle
fence before root, TLS, object or output access. The telemetry wire is an
additional non-symbol contract. It preserves the ordered six-symbol v1 prefix,
twelve-symbol v2 extension and eighteen-symbol full-provider cardinality. The
successor emits complete 16-byte bindings and 40-byte allocation records;
domain create/move/close authenticate complete pairs and lossless typed owner
identities; the compiler never appends authority bytes after a runtime return.

Decision source is branch `main`, commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. Dirty worktree content was an
audit input, not release evidence. Source digests:

- `compiler/internal/semantics/semantics_core.go`:
  `0591cf443b16ab12dc72d23e7073b53b4f6c8e445046bd6cce26f03fc75a55fc`;
- `compiler/internal/lower/lower_expressions.go`:
  `80ac443ff9300a8c2709d0f1b633a276146696170d9ba1e6ff1a36126c1f371a`;
- `compiler/internal/plir/plir_memory.go`:
  `379e422772c2937081d306f6804e033a8624744d57b486e83fa3d6d8efdd8ee5`;
- `compiler/internal/runtimeabi/memory_runtime_v2.go`:
  `4d2633308b2c9e5b6e3b2019f7a5951750e7eb74a48b309a9b1a3286a63e9006`;
- `docs/spec/islands.md`:
  `e7f790f2e764cd37cdea389ea8600b2259fc56a5fee399ba1f006dc862716f67`;
- `docs/spec/memory/islands.md`:
  `054e81de9fde89173e391901f4b2c760cc038127025cdd4b74efcb659b21b870`;
- `docs/spec/runtime/ownership_v1.md`:
  `d3dcee6ba92e28a490bc52449fac1dbfb2fae5d7316526169a5a884002ed4cfe`.

The scalar source and physical digests are respectively
`c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e`
and
`8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521`.
The predecessor Memory v2 full-provider digest is
`c1841aee2c1ab03cfb9e1af55e57f3bef112595e056a305bac62dcad8edfd698`.
It is retained only to identify stale inputs and is nonpromotable after the
worker-TLS successor; the replacement digest is produced by the shared
topological cascade and must not be guessed or patched independently.

The TLS successor was adjudicated in
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/
P180-memory-kernel-tls-successor.md`. P183's pre-publication current-byte
review forced the lifecycle erratum integrated by that decision. Its exact
canonical leaf is 2,117 UTF-8 bytes, SHA-256
`a5e770fe832bae823de370ddf80f734ca52576a4a79ba7589c22e674f9b9db55`.
It consumes P174's repaired successor digest
`b0a468a26f8d9a8d2c2a996de7a980e32e37ff35a85d0954529d31837e6b79ca`
and independent P176/P177/P178 reviews recorded in P180. These values are
architecture provenance, not native implementation or release evidence.

Independent reviewers: `/root/p04_memory_tls_abi`,
`/root/p05_compiler_semantics` and `/root/scalar_memory_rebuttal`. Compiler,
Actor, security and evidence cross-review findings are recorded by the roadmap
workflow. Agent review is not a human signature.

The private TLS successor additionally records `/root/p174_memory_kernel`,
`/root/p176_surface_toolchain`, `/root/p177_topology_oracle` and
`/root/p178_actor_concurrency_oracle` as independent internal reviewers. Their
P180 result is technical review evidence, not a human approval.

## 2. Hard constraints

1. Every allocation has one source owner and one exact runtime token.
2. Domain handle and allocator authority are inseparable at every allocation
   or drop call; TLS is never an authority source.
3. A function normalized to `uses mem` receives one hidden 16-byte binding.
4. Provider, compiler and caller never share construction of one result.
5. Validation and all bounded-resource admission finish before mutation.
6. Drop glue is `nothrow`, `noalloc` and `noblock`.
7. Stale bindings, tokens and provider objects fail closed before metadata
   access.
8. Source `Int` follows TD-003-S and is never target-native.
9. Parent/destination domain operations authenticate both qwords; child close
   authenticates the exact owner kind, handle and full u64 generation.
10. Owner identity is stored in the domain row itself. A lossy packed ID or a
    second mutable owner registry is forbidden.

Affected contracts are prelude, parser, semantics, ownership flow, T4/TOBJ,
PLIR, release descriptors, call ABI, lowering, linker/LTO/cache, memrt provider,
Actor/Task entry trampolines, stdlib, formatter, LSP and release evidence.

## 3. Alternatives and weighted decision matrix

Weights are safety/correctness 30, v1 semantics 20, single ownership 15,
bounded proof 15, ABI/migration 10, performance 5 and cost 5.

| Alternative | Safe | v1 | Owner | Proof | ABI | Perf | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Hidden pair; provider writes complete records | 30 | 20 | 15 | 15 | 9 | 5 | 3 | **97** |
| Explicit source domain and throwing allocator constructor | 22 | 17 | 10 | 11 | 8 | 4 | 4 | 76 |
| Compiler appends authority to provider out24 | 10 | 16 | 4 | 6 | 5 | 5 | 4 | 50 |
| Resolve missing authority from worker TLS/default domain | 4 | 12 | 2 | 3 | 7 | 5 | 5 | 38 |
| Preserve bare-pointer allocation/free | 3 | 7 | 5 | 2 | 9 | 5 | 5 | 36 |

The first alternative is selected. The exact rejected designs and reasons are
in section 13.

## 4. Safe ownership and destruction

The only safe explicit destruction form is:

```tetra
drop(value)
```

`drop` is a statement and has no value. It consumes a semantically owned or
runtime-owned value before cleanup. Borrowed, external, already consumed,
partially initialized and offset values are rejected unless a frozen ownership
rule explicitly permits the state.

Cleanup traverses initialized leaves in reverse construction order. Every leaf
is cleaned at most once on normal return, throw, early exit, cancellation,
Actor termination and Task terminalization. Whole-value consume marks every
owned leaf consumed. A partially initialized aggregate cannot escape through
return, throw, global storage, Actor send or Task spawn.

Generated drop glue is `nothrow`, `noalloc` and `noblock`. A type whose cleanup
cannot satisfy those effects is rejected during compilation; there is no
runtime fallback or second ownership mechanism.

## 5. Frozen raw source API

Raw ownership is available only in `unsafe` code with `cap.mem`. The
compiler-owned prelude declarations are:

```tetra
pub record raw.Layout:
    bytes: Int
    alignment: Int

pub opaque affine raw.Allocator
pub opaque move_only raw.Allocation

pub enum raw.AllocateError:
    case invalid_layout
    case resource_exhausted
    case os_error(Int)

pub enum raw.FreeError:
    case capability_denied

pub enum raw.FreeResult:
    case freed
    case rejected(raw.Allocation, raw.FreeError)

pub unsafe func core.memrt_allocator(
    mem: cap.mem
) -> raw.Allocator uses mem

pub unsafe func core.allocate_raw(
    layout: raw.Layout,
    allocator: borrow raw.Allocator,
    mem: cap.mem
) -> raw.Allocation throws raw.AllocateError uses mem

pub unsafe func core.borrow_raw(
    allocation: borrow raw.Allocation
) -> ptr

pub unsafe func core.free_raw(
    allocation: consume raw.Allocation,
    mem: cap.mem
) -> raw.FreeResult uses mem
```

`core.memrt_allocator` is a compiler intrinsic. It copies the current hidden
`MemoryDomainBindingV1` into a local opaque `raw.Allocator`; it performs no
runtime call, cannot throw and cannot select a domain. `raw.Allocator` is
affine, local-only, non-comparable, non-serializable and not `SendableV1`. It
cannot be stored in a global, Actor state, Task payload, closure, coroutine,
async capture, FFI value or external object. Dropping it only zeroizes its 16
bytes and never closes or revokes a domain.

`raw.Layout.bytes` and `.alignment` must be positive `Int`. Alignment is a
power of two at most 16. Lowering checks and widens both numeric values before
the provider call; overflow or invalid layout throws `invalid_layout` before
mutation. Budget and bounded-cap failures map to `resource_exhausted`. A stable
positive OS detail representable as `Int` maps to `os_error(detail)`.

`core.allocate_raw` passes the exact borrowed allocator pair and a zeroed
40-byte result to the provider. The provider validates the ACTIVE pair before
metadata access, remains the sole writer, zeroes every returned usable byte
including cache/span reuse, and only then fills all five qwords on success.
On failure all 40 bytes remain zero and no source owner exists.

`raw.Allocation` is move-only but remains local to the creating process and
Memory domain. It is non-comparable, non-serializable and not `SendableV1`;
the same global/Actor/Task/closure/coroutine/async/FFI/external storage bans as
`raw.Allocator` apply. Only `raw.FreeResult.rejected` may return the identical
owner to the same call frame. Region and Island protocols are the sole typed
cross-owner transfer paths; raw allocation has no such API.

`core.borrow_raw` projects the exact base pointer under a lexical borrow. The
pointer cannot escape, outlive the allocation, be converted back to ownership
or be used to adopt a foreign/interior pointer.

The scalar access intrinsics `core.load_i32`, `core.store_i32`, `core.load_u8`
and `core.store_u8` borrow their pointer argument for the access. They do not
retain that pointer or return ownership. Access still requires `unsafe`,
`cap.mem`, a live allocation and authenticated bounds. A borrowing signature
does not waive native access validation.

`core.free_raw` consumes the allocation at entry. A capability rejection before
the provider call returns the identical still-live allocation. Once provider
drop begins, no recoverable path exists. A moved/zero record, stale binding,
wrong domain/authority, bad token, metadata disagreement, double free or a
failure after `LIVE -> DROPPING` is the stable fatal memrt path; it is never an
authorization oracle.

Ordinary `drop(raw.Allocation)` and implicit CFG-exit cleanup are trusted
no-capability glue. They consume the record, call four-argument `drop_begin`,
scrub the complete authenticated `usable_bytes`, then call `drop_finish` and
zero the local record. The glue is no-throw, no-allocation and nonblocking.
`free_raw` adds only the pre-begin `cap.mem` rejection/owner-return branch and,
once accepted, delegates to the byte-identical drop sequence. Any fault after
begin is terminal exit 70; no path leaks a live owner or requires user-written
`free_raw` on every CFG edge.

The canonical source-API preimage is UTF-8, LF-terminated, has no CR and
contains exactly this block plus its final LF:

```text
schema=tetra.memory.language.source-api.v1
scalar_source_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
statement|drop|consume_before_cleanup|returns_void
drop_glue|nothrow|noalloc|noblock|reverse_initialized_leaf_order|at_most_once
drop_glue|raw_Allocation=drop_begin_four_args_then_scrub_full_usable_then_drop_finish_four_args
drop_glue|implicit_CFG_exit_is_trusted_no_cap_cleanup|zero_local_record_after_finish
record|raw.Layout|bytes:Int|alignment:Int
opaque|raw.Allocator|affine|local_only|noncompare|nonserialize|not_SendableV1
opaque|raw.Allocation|move_only|single_owner|local_process|local_domain
opaque|raw.Allocation|noncompare|nonserialize|not_SendableV1
enum|raw.AllocateError|invalid_layout|resource_exhausted|os_error(detail_Int)
enum|raw.FreeError|capability_denied
enum|raw.FreeResult|freed|rejected(raw.Allocation,raw.FreeError)
func|core.memrt_allocator|mem:cap.mem|raw.Allocator|uses_mem|nothrow|no_runtime_call
func|core.allocate_raw|raw.Layout|borrow_raw.Allocator|mem:cap.mem|raw.Allocation
func|core.allocate_raw|throws_raw.AllocateError|uses_mem
func|core.borrow_raw|borrow_raw.Allocation|ptr|lexical_borrow_only|no_runtime_call
func|core.free_raw|consume_raw.Allocation|mem:cap.mem|raw.FreeResult|uses_mem
layout_rule|bytes_positive_Int|alignment_positive_power_of_two_1_to_16
allocator_rule|exact_hidden_binding_copy|cannot_select_domain|drop_zeroizes_only
allocator_storage_forbidden|global|Actor|Task|closure|coroutine|async|FFI|external
allocation_storage_forbidden|global|Actor_or_Task_payload_or_state|closure|coroutine|async|FFI|external
allocate_rule|provider_is_sole_writer_of_zeroed_out40
allocate_rule|provider_zeroes_full_usable_bytes_before_owner_publication
free_rule|capability_reject_pre_provider_returns_exact_live_owner
free_rule|rejected_owner_returns_only_to_same_call_frame|cannot_escape_or_transfer
free_rule|accepted_delegates_to_exact_raw_Allocation_drop_glue
free_rule|provider_begin_is_commit|post_begin_failure=fatal_exit_group_70
adoption_rule|foreign_or_interior_pointer_to_owner=forbidden
transfer_rule|Region_or_Island_typed_protocol_only|raw_Allocation_has_no_cross_owner_transfer
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=fdb9b839b6449de15b53353833d98da54138217a7230a8e3b89e5b7002c6321d
payload_sha256=adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b3634
-->

Canonical source-API SHA-256:
`adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b3634`.

## 6. Layouts and Linux-x64 physical API

`MemoryDomainBindingV1` and `raw.Allocator` have identical bytes:

| Offset | Field | Rule |
| ---: | --- | --- |
| 0 | `domain_handle:u64` | complete nonzero domain identity |
| 8 | `allocator_authority:u64` | complete nonzero authority identity |

The all-zero pair is empty only. A mixed-zero pair is invalid. Domain and
authority slots, generations, issuer epoch and lifecycle are validated
independently. A process, Actor, Task or Surface owner publishes the pair only
after both components are ACTIVE. Domain close revokes authority only after
all allocations, child bindings and users reach zero.

`MemoryRawAllocationV1` is 40 bytes aligned to eight:

| Offset | Field | Rule |
| ---: | --- | --- |
| 0 | `payload_ptr:u64` | exact base, nonzero while live |
| 8 | `allocation_token:u64` | epoch high32, generation low32 |
| 16 | `usable_bytes:u64` | nonzero and at least requested bytes |
| 24 | `domain_handle:u64` | exact allocation domain |
| 32 | `allocator_authority:u64` | exact allocation authority |

All-zero is the moved/empty value. Neither token half wraps; exhaustion retires
the underlying identity. Source cannot access, compare, fabricate, tuple-cast
or serialize these fields.

`raw.Layout` is 16 bytes aligned to eight: widened bytes `u64` at 0,
alignment `u32` at 8 and reserved-zero `u32` at 12. `raw.FreeResult` is 48
bytes aligned to eight: tag `u32` at 0, error `u32` at 4 and allocation at 8.
`freed` is all zero; `rejected` has tag one, error one and the unchanged live
allocation. Other tuples are stale/corrupt ABI.

The provider `allocate` call receives
`(requested,alignment,domain,allocator_authority,out40)` and is the only writer
of `out40`. `drop_begin` and `drop_finish` each receive
`(ptr,token,expected_domain,expected_authority)`. No compiler-generated suffix
or TLS lookup is permitted.

The physical preimage follows the same exact LF rule:

```text
schema=tetra.memory.language.physical-abi.v1
target=linux-x64-sysv
endian=little
scope=Memory_value_layouts_only
source_api_sha256=adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b3634
scalar_physical_sha256=8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521
domain_binding_sha256=6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df
dependency_boundary|provider_kind7_owner_topology_kind9_directory_kind12_not_embedded
compatibility|pre_release_draft_digest_rejected|no_adapter|clean_TOBJv8_cache_LTO_rebuild
raw.Allocator|size=16|align=8|bytes_equal_MemoryDomainBindingV1
raw.Layout|size=16|align=8
raw.Layout|0|requested_bytes|u64
raw.Layout|8|alignment|u32
raw.Layout|12|reserved_zero|u32
MemoryRawAllocationV1|size=40|align=8
MemoryRawAllocationV1|0|payload_ptr|u64
MemoryRawAllocationV1|8|allocation_token|u64
MemoryRawAllocationV1|16|usable_bytes|u64
MemoryRawAllocationV1|24|domain_handle|u64
MemoryRawAllocationV1|32|allocator_authority|u64
MemoryRawAllocationV1|empty=all_zero|live=all_five_fields_validated
raw.FreeResult|size=48|align=8
raw.FreeResult|0|tag|u32|FREED=0,REJECTED=1
raw.FreeResult|4|error|u32|NONE=0,CAPABILITY_DENIED=1
raw.FreeResult|8|allocation|MemoryRawAllocationV1
DomainMoveEntryV2|size=32|align=8
DomainMoveEntryV2|0|payload_ptr|u64
DomainMoveEntryV2|8|allocation_token|u64
DomainMoveEntryV2|16|source_domain|u64
DomainMoveEntryV2|24|source_authority|u64
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=976647e0018aa05b3277340805e0229ac367b24784b667ab14fa258fe68d5fd7
payload_sha256=ff8383db607e7469528706d73eff60f491ed13ad5f8a55cae3f9cdbb10ecb867
-->

Canonical physical-ABI SHA-256:
`ff8383db607e7469528706d73eff60f491ed13ad5f8a55cae3f9cdbb10ecb867`.

This kind-5 physical contract is intentionally limited to language-visible
value layouts. Provider symbol/call contracts, hidden CallABI, domain-owner and
typed-directory topology are separate kinds 7, 6, 9 and 12. Aggregating any of
them here would either duplicate authority or create a cycle when an
Actor/Task owner projection consumes this value ABI and the owner resolver in
turn authenticates the composite layout.

## 7. Hidden Memory CallABI v3

Every function whose normalized effect set contains `uses mem` receives the
16-byte `MemoryDomainBindingV1` as two hidden logical slots. Functions without
that effect receive neither slot. The Linux-x64 physical order is:

```text
[sret pointer when required]
[hidden domain_handle]
[hidden allocator_authority]
[declared source value slots]
[declared owner-token slots]
```

Both hidden values are consumed by the logical ABI digest, `.t4i`, T4, TOBJ,
PLIR, cache/LTO keys and target physical call ABI. A direct call, function
pointer, closure, generic instantiation, trait/protocol dispatch and generated
Actor/Task/Surface trampoline must agree exactly. A v2 object or an object that
records only a domain is stale and is rejected before code selection.

Main receives the process binding returned by `__tetra_memory_init_v2`. Actor
and Task entry trampolines load the authenticated pair from their ActorSlot.
Surface runtime control uses Runtime owner handle two; render and text
coordinators load the exact RENDER or TEXT pair from the authoritative Surface
owner row. A `core.surface_*` intrinsic authenticates its borrowed
Surface/window, resolves that row on the UI coordinator and never forwards the
Main/Actor/Task caller pair to a Surface-owned allocation. Kernel Surface lanes
make no memrt call. A resumed or migrated Actor/Task reacquires and validates
its pair before entering user code. Reactor and blocking-file threads execute
no Tetra and receive no pair.

`WorkerLocal.default_domain`, `%fs:24`, a closure frame, user stack data and a
user-supplied integer are never substitutes for either hidden value. An
exported/FFI `uses mem` function is rejected in v1; no ambient adapter exists.

Canonical hidden-call preimage:

```text
schema=tetra.call-abi.linux-x64.v3
target=linux-x64-sysv
endian=little
memory_binding|size=16|align=8|domain_handle_u64_then_allocator_authority_u64
injection_rule|normalized_uses_mem=true_add_exactly_two_hidden_slots
injection_rule|normalized_uses_mem=false_add_zero_memory_slots
logical_order|sret_if_any;memory_domain;allocator_authority;source_values;owner_tokens
physical_order|classify_logical_order_then_assign_sysv_registers_and_stack
digest_consumers|logical_abi|t4i|T4|TOBJ|PLIR|cache|LTO|physical_abi
indirect_rule|fnptr_closure_generic_protocol_dispatch_require_exact_v3_digest
entry_binding|main=process_init_out16
entry_binding|Actor_or_Task=authenticated_ActorSlot_domain_authority_pair
entry_binding|Surface_runtime_control=RuntimeDomainOwnerSlot_handle2_pair
entry_binding|Surface_render_coordinator=authoritative_SurfaceDomainOwnerSlot_render_pair
entry_binding|Surface_text_coordinator=authoritative_same_row_text_pair
entry_binding|Surface_lane=forbidden_no_memrt_call
surface_intrinsic|caller_pair_is_execution_context_only|resolve_borrowed_Surface_row_and_exact_pair
surface_intrinsic|caller_or_runtime_or_render_pair_substitution_for_text_and_caller_or_runtime_or_text_pair_substitution_for_render=ABI_MISMATCH_before_allocation
entry_binding|reactor_or_blocking_thread=forbidden_no_Tetra_execution
resume_rule|reacquire_and_validate_pair_after_migration_before_user_code
forbidden_source|WorkerLocal_default_domain|fs24|user_frame|closure|user_integer
ffi_rule|export_or_import_uses_mem=compile_error_in_v1
stale_rule|v2_or_domain_only_object=reject_before_code_selection
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=150a19de7317180a266b3f0c41871b489e024172763e4c6474a3d9e7b1f71ee2
payload_sha256=b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e
-->

Canonical hidden-call-ABI SHA-256:
`b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e`.

## 8. Provider terminology and authority lifecycle

Canonical names are `MemoryRuntimeV1Prefix` for the ordered six v1 backend
symbols, `MemoryRuntimeV2Extension` for the ordered twelve v2 runtime symbols
and `MemoryRuntimeV2Full` for their ordered eighteen-symbol union. “12-symbol
full provider” is forbidden: twelve names only the extension.

The exact symbol contracts and canonical full-provider envelope are frozen in
`execution_kernel_memrt_binding_v1.md`. The predecessor full digest
`c1841aee2c1ab03cfb9e1af55e57f3bef112595e056a305bac62dcad8edfd698`
is stale after the TLS-control leaf enters the lifecycle preimage. Its
successor is intentionally unspecified until the shared digest cascade runs.
Partial, duplicate, reordered, mixed-version or stale providers reject before
link/startup. The maintenance companion is separate and never symbol 19.

### 8.1 Private worker-TLS boundary

Every combined-runtime CPU worker has one memrt-owned 512-byte, 512-aligned
slot in an 8 MiB arena of 16,384 never-reused slots. Offset 56 is one packed
`atomic_u64`: state bits 0..1 (`EMPTY=0`, `PREPARED=1`, `ACTIVE=2`,
`DETACHED=3`), reserved-zero bits 2..31 and generation bits 32..63. Generation
is exactly slot ordinal plus one in 1..16,384. All transitions compare the
complete expected word, use acquire-release success and acquire failure, and
the complete word is acquire-validated before any noncontrol TLS field.

memrt alone constructs, transitions and retires that word. Kernel holds only
an opaque authenticated TLS base and cannot decode, copy, mirror or write it.
The source language, raw API, hidden CallABI, Actor/Task bindings and Surface
owner pairs expose neither the base nor `MemrtTLSGenerationV1`. Final active
detach first restores captured FS and then CASes only the absolute
`[retained_memrt_tls_base+56]`; restored `%fs:56` is unrelated host TLS and
must not be read as Memory state. A successful DETACHED publication revokes
every read and write to the entire old slot immediately; the absolute retained
base is discarded and root teardown unmaps without slot dereference.

Surface lanes make no memrt call. The distinct Surface Host receives only its
manifested glibc loader/TLS rows. `SurfaceDrmBrokerV1` remains a Rust `no_std`,
static-PIE, single-reactor process with no glibc/libc, TLS relocation, thread
runtime or memrt mapping. Reactor, blocking-file workers and logical
Actor-network-broker work likewise never consume this control or generation.
A Surface coordinator that performs
Memory work does so only as READY Kernel CPU-worker code with the exact hidden
domain/authority pair; that does not authorize access to offset 56.

Slot-capacity exhaustion on attempt 16,385 fails before any slot mutation.
After internal authentication, a pointer/range/alignment/ordinal/generation,
reserved-bit, state or complete-word CAS mismatch emits the fixed
allocation-free diagnostic and exits 70. There is no retry with a substituted
generation, slot reuse, second TLS identity or older-provider fallback.

The leaf changes the lifecycle digest, all twelve v2-extension symbol digests
and the ordered eighteen-symbol full-provider digest transitively. It adds no
provider symbol: `MemoryRuntimeV1Prefix` remains six, the
`MemoryRuntimeV2Extension` remains twelve and `MemoryRuntimeV2Full` remains
their ordered 6+12=18 union.

The 65,536-entry authority arena issues an authority eagerly before publishing
its same-ordinal domain OPEN. Authority generation, domain generation and
issuer epoch are independent nonwrapping namespaces. Reuse increments both
relevant generations and a would-wrap slot retires before publication.
`__tetra_memory_init_v2` and `domain_open_v2` return exact 16-byte bindings;
failure writes exact all-zero 16 bytes.

`domain_open_v2` receives parent domain, parent authority, domain kind, owner
kind, owner handle, complete owner generation, budget and `out16` in that
order. `domain_move_v2` receives both destination qwords. `domain_close_v2`
receives both domain qwords plus the exact owner kind/handle/generation. The
closed identity mapping and 128-byte domain row are the
`tetra.memory.domain-owner-layout.v1` block in TD-004. Any old five/six/one-slot
domain call is a stale provider-object pair, not an adapter opportunity.

## 9. Ownership, lifecycle and concurrency

Allocation publication is:

1. validate layout, capability, ACTIVE domain/authority pair and all limits;
2. reserve all live-count, byte, cache and remote-route credits;
3. prezero `out40`;
4. allocate and initialize metadata privately;
5. write all five result fields;
6. release-publish status success and transfer one source owner.

Failure before step 6 rolls back every credit, leaves `out40` all zero and
publishes no owner. Drop validates page-map, token, domain and authority before
metadata, acquires any nonblocking remote publisher lease, then atomically
changes `LIVE -> DROPPING`. Finish is exactly once and changes to FREE or
REMOTE_PENDING. No safe point or recoverable error exists between begin and
finish.

Closing a domain first closes issuance/admission, drains pending work and
waits for zero live allocations and children. It then performs ACTIVE ->
REVOKING -> REVOKED for the authority and closes the domain. A stale pair can
never bind a reused slot.

## 10. Descriptor and object boundary

`ReleaseDescriptorV1` names ownership class, layout, cleanup, reverse-order
children, enum/optional/drop-bit guards and `EarlyReleaseSafe`.
`ReleaseBindingV1` binds a value to descriptor, drop state and allocation plan.

Source API, scalar semantics, release descriptor, logical function ABI, hidden
Memory CallABI, target physical ABI and provider contract have separate digest
fields. Equality in one namespace never substitutes for another. Old objects,
interfaces, caches and overrides lacking every required digest fail with a
stable stale-artifact diagnostic and require rebuild.

## 11. Failure behavior and resource limits

Recoverable allocation outcomes are exactly `invalid_layout`,
`resource_exhausted` and `os_error(detail)`. Invalid layout is detected before
the provider. Resource exhaustion includes frozen budget/capacity admission
without metadata publication. OS error detail is stable and does not expose
addresses or allocator internals.

Stale/mixed binding, mixed-zero pair, wrong provider/digest, invalid token,
metadata disagreement, post-begin failure and counter corruption are fatal:
one frozen `MEMRT2xxx` line is written to fd2 with raw no-allocation I/O, then
`exit_group(70)`. No fallback allocator, default domain, blocking queue,
unbounded retry or ownership reconstruction is allowed.

Every requested size, alignment, result offset, live count, byte charge,
generation and queue credit uses checked arithmetic and its architecture-frozen
cap. Failure occurs before the first externally visible mutation.

## 12. Compatibility, migration and verification

1. Preserve implemented `drop` behavior and add parser/formatter/LSP
   round-trip and all-CFG-exit coverage.
2. Replace island `free` specifications/examples with `drop`; legacy
   `free(island)` receives a stable migration diagnostic and is not an alias.
3. Add the frozen raw types/intrinsics through semantics, ownership flow, T4,
   PLIR, lowering, runtime ABI, formatter, LSP and generated API docs.
4. Remove safe public `core.alloc_bytes`; internal allocation helpers cannot
   enter the public manifest.
5. Implement CallABI v3 and reject v2/domain-only objects before lowering or
   link.
6. Implement provider out16/out40, full domain/authority parameters, lossless
   owner identity and the 128-byte domain row as one intentional contract
   revision; no adapter may combine old provider and new objects.
7. Consume the exact pure TLS-control outputs
   `compiler/internal/runtimeabi/memrt_worker_tls_control_v1.go`, its adjacent
   test and
   `docs/contracts/memory/memrt-worker-tls-control.v1.json`. The JSON is the
   closed 3,988-byte RFC 8785 JCS+LF instance with SHA-256
   `9d09b59eaee9d92cfb97257d1feb1837e53c4913576116111623515fb2da317f`;
   its `decision_id` and the Go header name only
   `TD-003B-MEMRT-WORKER-TLS-CONTROL-V1`. Make lifecycle generation consume
   the exact leaf/projection before rebuilding all twelve v2-extension symbol
   contracts and the ordered eighteen-symbol full provider.
8. Bump and propagate every affected lifecycle, source, scalar, descriptor,
   call, physical and provider digest; rebuild all dependent objects, caches,
   LTO products and evidence. Do not alias the predecessor provider generation.

Required negatives include zero/negative size, invalid alignment, every
checked-width boundary, all-zero/mixed binding, stale/revoked authority,
wrong domain generation, offset/foreign pointer adoption, token-half mismatch,
wrong usable bytes, double free, use after consume, borrow escape, allocator
global/Actor/Task/closure/FFI capture, implicit TLS/domain substitution,
compiler-written out40 suffix, provider partial write, CallABI v2 indirect call,
FFI `uses mem`, stale descriptor/provider/object and every fault boundary before
and after drop commit.

TLS negatives additionally include every illegal control-state edge,
state-only CAS, unconditional exchange, relaxed/partial write, nonzero reserved
bit, generation zero/decrement/wrap/reuse, mutation on allocation 16,385,
Kernel decoding, Surface/Host/broker/reactor/blocking consumption, restored
`%fs:56` detach and any slot access after DETACHED.

Positive evidence includes formatter/LSP, semantic and ownership tests,
cross-module T4/TOBJ/PLIR preservation, raw allocate/borrow/free, Actor/Task
migration, provider symbol/digest matrices, fault injection, zero-heap programs
that omit memrt and clean-candidate link/run tests.

TLS evidence additionally requires exact 2,117-byte leaf replay, independent
Go/JSON golden equality, compile-time slot/alignment/offset assertions,
complete legal/illegal transition exploration, capacity-minus/exact/plus
tests, controlled model P=1/2/4/64, native P=1/P=2 on every promotion runner
and native P=64 only under the qualified V1-042 producer/environment contract
in `execution_kernel_memrt_binding_v1.md`. Symbol/mode/address-scoped proof
must show FS restore precedes the absolute final-detach CAS and that no slot
access follows DETACHED. Structural presence, silently lowered P or a global
opcode scan is insufficient.

Every report records source commit/tree state, all canonical digests, producer
and validator digests, command, target, environment/toolchain identity and
artifact digest. A grammar, typing, layout, ordering, TLS leaf/state/generation,
provider, runtime, producer or validator change invalidates the row and every
aggregate consumer. A historical report cannot be copied or restamped after
invalidation.

## 13. Rejected alternatives, residual risks and change control

- Explicit source domain selection and a throwing allocator constructor are
  rejected because they expose runtime provenance and let source code choose a
  binding that must follow execution ownership.
- A compiler-appended domain/authority suffix is rejected because two writers
  create a torn result and unverifiable failure edge.
- TLS/default-domain recovery is rejected because migration can substitute a
  worker identity for Actor and Task allocation provenance.
- Bare-pointer allocation/free and metadata adoption are rejected because
  provenance cannot be proved before unsafe metadata access.
- A second provider symbol or nineteenth full-provider row is rejected because
  exact out16/out40 results fit the existing init/domain-open/allocate symbols
  without changing the ordered 6+12 set.
- A generation-packed owner handle and a second owner registry are rejected:
  the former cannot represent full Actor/Task generations, while the latter
  creates another mutable authority and lifecycle race.

Residual risks are implementation breadth across compiler and native runtime,
plus all-target raw parity. Arbitrary external-pointer safety, user destructors,
tracing GC and reference counting are not v1 claims. These are fixed scope
boundaries, not choices delegated to an implementation agent.

Any source declaration, effect rule, layout, ordering, symbol signature,
semantics string, digest, TLS control byte/transition/order, lifecycle, error
map or resource cap change requires a successor decision with source digests,
explicit compatibility/migration, negative tests and two independent
same-commit reviews. Historical evidence, generated templates, implementation
convenience and publication gates are never approvals and cannot amend this
contract.
