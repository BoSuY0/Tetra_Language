# Actor send_typed process-root owned-payload successor V2

Status: approved narrow scope, local implementation and verification only.

Decision authority: the user's `send_typed` decision of 2026-10-10.
Selection: explicit `--memory-runtime-v2` on linux-x64.

## Predecessors and boundary

This successor narrows the local mailbox and terminal-drain rules in
`actor_runtime_integrated_v1.md`. It also narrows the authenticated Memory
domain, allocator-authority and owner-release binding in
`execution_kernel_memrt_binding_v1.md`. Their frozen bytes, physical layouts,
terminal inventories, guards and default-lane behavior remain unchanged.

The current main-tree Actor runtime executes Tetra actor bodies in the
process-root Memory domain. The L8a gate still refuses `alloc` and `mem` in
worker bodies. This successor does not lift that gate. It does not authorize
cross-domain transfer through `__tetra_memory_domain_move_v2`.

## Ownership rules

1. At `core.send_typed`, an owned payload is a terminal consume. The sender's
   binding is retired on every result, including a failed send. A subsequent
   read or send through that binding must refuse at check time.
2. If the send succeeds, the mailbox owns the payload. The mailbox must retain
   its exact release authority until receive or teardown. Payload storage is
   not released while a queued message can still expose it.
3. If the send fails, the process-root domain releases the payload exactly once
   before the send returns. Failure does not restore the sender's binding.
4. A successful `recv_typed` creates an owned receiver binding. It transfers
   the payload's release authority without releasing its storage. The receiver
   follows the existing checked release lifecycle. No sender alias remains.
5. At mailbox or actor teardown, the process-root domain releases every owned
   payload that was not received. Release precedes node recycling and Memory
   root teardown. Recycled nodes retain no payload release authority.
6. An incompatible receive must release the undelivered owned payload and fail
   closed. It must not manufacture an enum value containing a synthetic owner.

## Admission and representation

Admission requires a supported checked release descriptor and exact owned
source claims. Borrowed views, non-root domains, unsupported owned fields,
recursive nested collections and the unsupported function-type release ABI
remain refused. Collection fields retain their separate checker refusal.

The predecessor message and Actor offsets remain unchanged. Private per-message
release metadata may reside in a sidecar. It must describe the same payload,
retain process-root authority, and distinguish receive from discard. A default
lane message does not acquire this successor's release authority.

## Canonical successor preimage

These exact bytes use LF and include the final LF.

```text
schema=tetra.actor.send-typed.process-root-owned.v2
target=linux-x64
selection=explicit_memory_runtime_v2_only_default_lane_unchanged
predecessor=actor_runtime_integrated_v1_local_mailbox_and_terminal_drain
predecessor=execution_kernel_memrt_binding_v1_authenticated_domain_authority_and_owner_release
domain=process_root_only_current_main_tree_L8a_gate_unchanged
sender=owned_payload_terminal_consume_at_send_success_or_failure
receiver=recv_typed_success_owned_birth_exact_payload_no_sender_alias
mailbox=successful_send_owns_payload_until_receive_or_teardown
failure=failed_send_releases_payload_once_before_return_no_live_sender_binding
teardown=undelivered_payload_release_once_before_node_recycle_and_Memory_root_teardown
receive=transfer_ownership_without_release_remove_mailbox_release_authority
mismatch=release_undelivered_owned_payload_fail_closed_no_synthetic_owner
layout=predecessor_message_and_actor_offsets_unchanged_private_release_sidecar_per_message
admission=checked_supported_owned_release_descriptor_and_exact_source_claims
refusal=borrowed_payload_nonroot_domain_unsupported_owned_field_nested_collection_or_function_release_ABI
cross_domain=memory_domain_move_v2_out_of_scope
scope=no_typed_worker_gate_lift_no_default_flip_no_new_public_ABI
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=bc173a76a09a88e843ed6dac6a0e8d574885e33d70aeb0507cac37ca3fd7ca32
payload_sha256=8d1f578d03e00c6cfffff8ae1effe829c7bd056e36c4e7be9b1358524d466273
-->

## Registration and proof limits

The authority-block registry's generation-3 schema fixes 26 documents and 100
live entries. Registration of this new document needs a chained generation,
its exact schema and validator pins, and the dependent authority restamp.
This document does not change those predecessor pins or claim registration.
Its pending registry row is recorded in the implementation session receipt.

The decision grants this local compiler/runtime scope. The content digest alone
does not prove native release, runtime trust, worker admission, publication,
production activation or full Memory completion.
