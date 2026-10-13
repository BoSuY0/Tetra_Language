# Actor and Task entry logical privacy successor v1

Status: proposed contract. User approval is pending. This contract defines an
unselected checked-source identity route. It grants no runtime or native-origin
authority.

## Problem and scope

The privacy rule requires every applicable TOBJ function Symbol contract digest
to bind the complete FunctionContract V4 privacy summary. The inherited P68
logical rule instead requires FunctionContract V2, which omits privacy. SymbolV8
has one ContractDigest. Keeping a V4 companion while placing V2 in that field
cannot satisfy the privacy rule.

This successor applies only to a distinct fixed Actor and Task checked-source
candidate route. For that route, it replaces the FunctionContract V2 projection
rule in `actor_task_program_dispatch_v1.md`, section Logical identity and
specialized entry leaves, lines 315 through 320. It also replaces that inherited
logical-schema rule when composing the Memory-query dispatch successor in
`actor_task_program_dispatch_v2.md`. All other predecessor requirements remain
in force.

The new route uses the complete existing FunctionContract V4. The privacy rule
in `../spec/runtime/effects_capabilities_privacy_v1.md`, lines 126 through 129,
remains unchanged. There is no privacy exception or supplemental Symbol field.

## Exact logical contract

The compiler must derive the contract from the actual checked, monomorphized
named source function. It must use the unchanged `ProjectFunctionContractV1`
and `ValidateFunctionContractV1` implementations in
`compiler/internal/semantics/model/function_contract.go`. Schema must equal
`tetra.semantic.function-contract.v4`. A supplied FuncSig, checked annotation,
digest, object, source-origin list or cached function alone cannot prove source
origin.

The complete current V4 digest preimage remains the existing deterministic Go
JSON payload, in this top-level field order:

```text
Schema, Name, Generic, GenericArity, Public, Params, Result, Throws,
Async, Effects, Policy, TouchesMutableGlobals, ActorTask, Privacy,
ReleaseLifecycleUnsupported, InoutSliceOwnerSummary
```

The existing nested fields, release descriptors, ownership normalization,
declaration order, canonical ordering, optional-member rules and nil or empty
normalization remain exact. The derived Digest is excluded from the preimage.
No V2 object is relabelled, and no V4 field is removed or added by this successor.
The logical digest is the raw 32-byte SHA-256 from that complete V4 projection.
The compiler removes the exact `sha256:` prefix only when converting the
validated digest string to raw bytes.

The actual canonical name, generic substitutions, source signature, ActorTask
summary, privacy summary, effects, policy, release descriptors and independent
Memory CallABI V3 decision must remain bound in the checked-source product.
The specialized program leaf executes those exact source semantics. The
existing prohibition on a leaf-to-ordinary-user-body CALL remains in force.

If current source lowering cannot preserve any required semantic field or
ownership behavior, the new route must refuse. Missing or mismatched privacy,
an unbound generic, capture, unavailable async lowering or an unverified typed
layout cannot fall back to a weaker contract.

## Existing Symbol and registry joins

For each specialized leaf emitted by the new route, one identical raw V4 digest
must occupy all of these existing bindings:

1. SymbolV8 ContractDigest, with HasContractDigest true.
2. P61 row entry_logical_abi_digest, bytes 64 through 95.
3. The exact operation 1 or 14 call-shape source_signature_digest, bytes 32
   through 63.
4. The logical-digest suffix of the existing kind-specific P68 leaf symbol name.
5. The logical-digest member of the retained P61 entry-symbol preimage.

P61 section 8 equality and its entry-symbol digest domain remain unchanged.
The actual Symbol CallABIDigest remains the exact kind-specific P68 physical
leaf ABI. It is not a privacy field. Parameter and return slots, alignment,
first row-reference instruction, end marker, sentinel, bounds, complete Code
ownership and direct-edge requirements remain unchanged.

TOBJ v8 receives no new field, flag, record, section or format version. P61
retains its 128-byte header, 448-byte row, magic, versions, namespaces, ordering,
limits and digest domains. The 256-byte call-shape row is unchanged. Concrete
names, digest-bearing rows and dependent content hashes can change for a new
source product because its logical preimage now includes the complete V4.

The approved thirteen-leaf ActorTaskMemoryIdentityCatalogV2 transforms remain
exact. This successor does not edit their authored blocks, schema transforms,
dependency tokens, leaf 7 preimage or comparison-only TOBJ rows. A distinct
catalog-derived P61 candidate producer must still derive its authority from
the complete verified catalog. This contract does not permit restamping a V1
profile or selecting that candidate registry at runtime.

The P68 common and ten role CallABI preimages, permit, provider and leaf
directory formats, locator and balanced dispatch grammar remain unchanged.
The new logical policy must not be inserted into an existing physical role
preimage. This successor changes the source logical-contract join only.

## Fixed source policy and replay

The fixed new route must retain the following exact LF-terminated policy block
with its complete source product. Policy identity is SHA-256 of the exact
UTF-8 bytes between the text fences, including the terminal LF. This policy is
private checked-source evidence. It is not a TOBJ or P61 wire record, runtime
permit or origin certificate.

```text
schema=tetra.actor-task.entry-logical-privacy-join.v1
scope=fixed_unselected_checked_named_source_Actor_Task_candidate
logical_schema=tetra.semantic.function-contract.v4
projector=unchanged_ProjectFunctionContractV1_on_actual_checked_monomorphized_named_source
validator=unchanged_ValidateFunctionContractV1_with_complete_privacy_ActorTask_release_and_signature
digest=existing_complete_V4_canonical_Go_JSON_without_derived_Digest
raw32=remove_exact_sha256_prefix_only_after_validation
join=actual_Symbol_ContractDigest_P61_logical_call_shape_source_digest_leaf_name_and_entry_symbol_preimage
physical=unchanged_exact_kind_specific_P68_CallABIDigest
source_body=actual_specialized_named_source_IR_no_leaf_to_ordinary_user_body_CALL
replay=actual_source_dependencies_options_check_plan_lower_emit_and_complete_product_comparison
old_routes=unchanged_no_schema_switch_relabel_restamp_or_fallback
wire=unchanged_TOBJv8_P61_and_call_shape_geometry_domains_and_versions
catalog=unchanged_verified_thirteen_leaf_ActorTaskMemoryIdentityCatalogV2
authority=identity_only_unselected_native_origin_unproved
selection=disabled
```

The route must retain the complete V4 contract, its exact digest bytes, this
policy, the actual typed layouts and plans, canonical P61 inputs and bytes,
actual specialized IR and complete emitted objects. Its replay must reparse
and check the genuine source and dependencies, rebuild the real allocation
and release plan, lower and emit the same fixed route, then compare the complete
product. Detached metadata or matching hashes do not replace that replay.

There is no caller-selected schema, phase boolean, arbitrary emitter callback,
digest oracle or supplied final ID. The source route must reject detached,
old-route, mixed-policy and changed products. A content helper remains a content
helper; it cannot issue checked-source or native-origin authority.

## Preservation and limits

All existing source routes, V1 builders and parsers, CurrentAuthorityV1,
FunctionContract V4 implementation and default outputs remain exact. Existing
V2 canonical bytes and documents remain immutable. The new route does not
reinterpret an old product or grant it new authority because its digest is
nonzero or its wire shape matches.

The prospective Layer 5 V2 projector pair is not needed by this successor
route. Historical V2 preimages remain evidence for predecessor preservation,
not an alternative new-route identity. The separate catalog-derived P61
producer and full checker, plan, lowering, emitter and source-replay work are
still required. Their file reservations and implementation authority are
separate from this contract decision.

No runtime consumer, provider selection, cache/default classifier, P68 permit,
linker admission, entry stub, READY transition, scheduler or queue, current_actor,
Memory issuance, allocation or release, protected Runtime loan, deadline ACK,
terminal witness, freeze, reclaim or native execution is authorized here.
The pending Kernel activation-descriptor successor remains a separate decision.

## Required validation before later use

Tests for the separately authorized source implementation must start from
actual parsed named source and exercise the complete check, plan, lower and
emit route. They must prove the identical V4 digest at every join above and
retain the full privacy and release evidence. A privacy, ActorTask, effect,
ownership, type or descriptor mutation must change the complete source product
or refuse. Supplied metadata and matched expected digests are insufficient.

Tests must reject V2 relabelling, a V4 companion with a V2 Symbol digest,
cross-policy reuse, a caller schema switch, missing privacy, wrong leaf name,
wrong call-shape or P61 logical digest and incomplete body replay. They must
also compare complete unchanged predecessor outputs under identical pinned
dependencies and verify the unchanged thirteen catalog transforms and physical
ABI preimages.

Passing these checks proves the source content join only. Native role, origin,
placement, ownership, lifetime and dispatch admission still need their existing
independent proofs before any runtime selection.
