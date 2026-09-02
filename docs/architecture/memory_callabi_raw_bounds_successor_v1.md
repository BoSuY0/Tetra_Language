# Memory CallABI raw-bounds successor

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v102.json` with exact SHA-256
`9486fd65599a9f04f4873535f9e042894a91db852e18885595bb4ec08e710b9a`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v103.json`.

Predecessor hidden-call-ABI SHA-256:
`b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e`.

## Reproduced defect

The predecessor Memory CallABI transports the authenticated Memory domain pair
but not the allocation bounds of a borrowed raw pointer. A callee can receive a
valid interior pointer without the exact allocation base and usable-byte bound.
This prevents exact width and offset checks after direct, aggregate, optional,
enum, generic or Actor dispatch transport.

## Successor rule

Each borrowed raw-pointer leaf has one hidden immutable pair:
`allocation_base:u64` followed by `usable_bytes:u64`. Its identity is the source
parameter index plus the pointer's flattened value slot. The canonical set is
ordered by parameter index and then value slot. The complete bounds prefix is
after the Memory domain pair and before source values. Struct field offsets,
array element strides, optional payload slot zero and enum payload slots after
the tag define the exact flattened leaf set.

The caller must transport the authenticated allocation base and usable bytes
for the exact pointer value. The callee must bind that pair to the same leaf.
Process-root, sibling-leaf, parameter-only and ambient-TLS substitution are
ABI mismatches. Bounds without a Memory domain binding are invalid.

Canonical successor preimage:

```text
schema=tetra.call-abi.linux-x64.v3
target=linux-x64-sysv
endian=little
memory_binding|size=16|align=8|domain_handle_u64_then_allocator_authority_u64
injection_rule|normalized_uses_mem=true_add_exactly_two_hidden_slots
injection_rule|normalized_uses_mem=false_add_zero_memory_slots
raw_bounds_rule|each_borrowed_raw_pointer_leaf_add_exactly_two_hidden_slots_base_then_usable
raw_bounds_identity|source_parameter_index_plus_flattened_value_slot
raw_bounds_flattening|struct_offsets;array_element_stride;optional_payload_at_zero;enum_payload_after_tag
raw_bounds_order|canonical_parameter_then_value_slot_order_after_memory_binding_before_source_values
raw_bounds_authentication|exact_allocation_base_and_usable_bytes_no_process_root_or_sibling_leaf_substitution
logical_order|sret_if_any;memory_domain;allocator_authority;raw_bounds_pairs;source_values;owner_tokens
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
stale_rule|v2_or_domain_only_or_missing_raw_bounds_object=reject_before_code_selection
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=9b72c3f363b9159795c087cd6d3bd6eb6d2ae6381b2b50ec98d42df2272ed5db
payload_sha256=a3528d2dd68563f9976dc4e3c297a1fda5a92e360363bf220c5e1ba337877064
-->

Canonical successor hidden-call-ABI SHA-256:
`a3528d2dd68563f9976dc4e3c297a1fda5a92e360363bf220c5e1ba337877064`.

## Fixed-point digest projection

The successor adds the predecessor-to-successor Memory CallABI replacement to
the V63 projection rules. It reads the 90 immutable architecture blocks and
recomputes the fixed point. No predecessor source block is text-restamped.

- Memory CallABI:
  - predecessor: `b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e`
  - successor: `a3528d2dd68563f9976dc4e3c297a1fda5a92e360363bf220c5e1ba337877064`
- Actor entry ABI:
  - predecessor: `e54f5bbbe295b85a038be1785324a869b55d45b3141c6ceae9d675e85034c95e`
  - successor: `6fd4c6b2483d0f02353291bdf6b1b8a7795224cafac97590a417fbebcc6416b4`
- Actor static ABI:
  - predecessor: `458e514ff8340f8ff6ee42bb9b9468bf5d1cbc0ee803e46a4806289f240eef9d`
  - successor: `4c6b108bfd75f2af1dae6e0d5b59e3fd9e3e28e2bd2787f835629cf3cf81b9ad`
- Actor program registry:
  - predecessor: `8665d29a0a7028d6b7ac996c17a1ebc78724620019ff191e557515d57592d71e`
  - successor: `1db519935bca8b813f7d0ae3968eda8013bccdbb5f08628806f4320eea114bfc`
- Actor distribution:
  - predecessor: `5d8e286ed8f554087e17df0961d736543e05126dda8d370e480b876bb00c7e0f`
  - successor: `3a7ea397d275e438246d26bcae7a5708971213bf97334b80c478ccc8a53b921b`
- Actor relations:
  - predecessor: `2f6799bd477f351a531f97122f9869141313a87db690dd0ed9e73e201cf7aee4`
  - successor: `d08d4b6dd5703688d5cbab63c721aa956e4170962c97146d2365d6d0aa227a8c`
- Actor base:
  - predecessor: `a41a813644264ad00487c940b8d0cb986c4db6a6cf188de3eefba12745668404`
  - successor: `6d239efbef9d415891093bd568ff370e085fad59c5600d73d0f002cb3e0ca50f`
- Actor structured scope:
  - predecessor: `09bf882f9b35f6001fa138e33b21ab9754c8fd8f11ce827e20e6d47ade253736`
  - successor: `202fe4dbeafe1daa895b06502d60461673892ed1df6229a06533e330dbd5eb89`
- Actor wire:
  - predecessor: `2884fb9ef341881805f908f955fb5c7107dc6b38d1e9b50ce061591fb65cf9a9`
  - successor: `dca325ef41add01cc916a662b6ae50f7ceca1cc97993ac8d0b01466c2a6d9ff8`
- Supervisor factory:
  - predecessor: `b09a3bf59ada83c5637203ffdf2ce57c7a6a7e95720850d156d4269d7541e136`
  - successor: `9dccbce10806628db20111380ab7e425e67cdfa80c9df67c9b357195cbafbe06`
- Actor integrated:
  - predecessor: `a49a971e815989f9881f573f6c41d3535bef8ce230cf0a50ce207c51d034ee06`
  - successor: `38ea284a797e1d724fdf0979aeef7248d69eee5df0d8c2b1a7c5de5a88b93510`
- Terminal core:
  - predecessor: `a2e08ad10360a80e0e8a70a32f5d3a02e32ec577036fd17a13e0d002bc7a80fd`
  - successor: `b485da1ebfb162613f8667a4ddb3662783291a5a51c97918f1b3557517d0633b`
- Terminal structured:
  - predecessor: `799907b9c19a18d5d442f9bbe2702afe2372d55dfe9c98f6a71185a92818cf31`
  - successor: `eba69d5caaf6f081e8f59a818847be64f2988f8143366b9456666faec7e724b0`
- Terminal relations:
  - predecessor: `2b3b4e11ee3b719c7a039099bdc1018d6a2e29d4ac20e7811aa632d3b48eb852`
  - successor: `699cafaf2e6b6fa3333e303a04c9f8445b1c962783aae49c458481359012dc6e`
- Terminal scope:
  - predecessor: `0932b646eb3446b2d0ed257ff6177a000b4ebccb75337f6b1cfd0fea4ae7c8a3`
  - successor: `bb8ead4c9036c121a9231eb5565199833694f4def74503682fde760d48d88fcb`
- Terminal supervision:
  - predecessor: `55e6b472fdee3235568d09e4cc49a81e44d65a26fa574a03e0131fcb614d6aa0`
  - successor: `35d765e5a211f2403f5d5faa228d50046abfb907b90dac0834e908720519c184`

## Source and review binding

The successor binds the following implementation bytes. V103 also binds the
complete changed-source and generated-output set in its source rows.

- `compiler/internal/callabi/linux_x64_v3.go`:
  `7cfd45cd7d0b4ff195d16ff5bf70417970853620a7f174d4f2bf47ea0e796b30`
- `compiler/internal/physicalabi/linux_x64.go`:
  `b3e5e294ebe63fed19a4fe3c7c6083497a48ec4ad37ac2356e8ffd5b92251a82`
- `compiler/internal/lower/lower_callables.go`:
  `cca31261bbb57f7640427efb105292c37e29dfd39ffbdd1fa57d9016245c2601`
- `compiler/internal/lower/lower_core.go`:
  `f0399b64b7269e05186a562fdcf6d2743f0a9d96d6d6cea3688945409b90aa74`
- `compiler/internal/lower/lower_expressions.go`:
  `c50e0a4e1156c2dd3425320a97d4583e3df0990a587b1269b9d3b9614560678d`
- `compiler/internal/lower/lower_owner_token_abi.go`:
  `eae1cdaefe7b599dccc392897b92c5066e7b1a331c0b07340017509bc99c6059`
- `compiler/internal/buildruntime/actors/actor_dispatch.go`:
  `71b8750b910fb679353d7aa971f0927639d191ed3337db32eddf19d20f945707`

The two same-commit reviews are independent:

1. The contract review replays the exact preimage, the immutable-block
   fixed point, TOBJ rows, generated Actor contracts and runtime trust output.
2. The transport review checks direct and nested aggregate leaves, caller and
   callee slots, tampered leaf identities, mismatched bounds and Actor dispatch.

The review sources are bound as follows:

- `compiler/internal/callabi/callabi_v3_test.go`:
  `bc9daf8b32006a2a069b4c5e7730ef0e560e546ea62014bf2820d2eb63996e19`
- `compiler/internal/physicalabi/linux_x64_test.go`:
  `c56f324727d4eae0165de174739b2dcf5b6de9fa6f941f0029d9ac98c53ed657`
- `compiler/internal/lower/callabi_v3_test.go`:
  `397c1ee5e0e82a2e743a2ae62dbf3505ded65bf4e86a4d5410f09a9ea9aa300f`

## Compatibility, invalidation and publication

There is no compatibility adapter. Every predecessor Memory CallABI object,
interface, cache, LTO product, Actor registry and runtime trust declaration is
stale and requires a clean rebuild. V103 invalidates the exact closure rooted
at `V1-013#implementation`, preserves prior immutable receipts as replay input
only and does not restamp evidence. Any missing leaf, duplicate leaf, reordered
pair, parameter-only identity, wrong aggregate slot or mixed predecessor digest
must reject before code selection or execute a negative test that proves the
required runtime mismatch.

This decision authorizes local generation and verification only. It does not
authorize external publication.
