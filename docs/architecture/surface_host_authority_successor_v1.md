# Surface Host authority successor v1

Status: `ACTIVE_NORMATIVE_SUCCESSOR`.

Decision ID: `ADR-SURFACE-HOST-AUTHORITY-SUCCESSOR-V1`.

Owner: `V1-100`.

This successor preserves the immutable Product Orchestration V109 bytes. It
repairs two contradictions that prevent truthful continuation of the current
roadmap.

First, the historical V109 validator recursively re-renders older generations
from the current checkout. A later implementation commit can therefore make an
immutable predecessor fail even when every V109 content row and source row is
unchanged. V110 validates the exact V109 manifest, content rows, source rows and
generation digest. It does not re-run a historical renderer against mutable
implementation sources.

Second, V1-075 cites `TD-010C-SURFACE-NATIVE-TOPOLOGY-V1` but still describes
the superseded fd3 control, fd4 launch-ticket and fd5 ELF topology. The current
authority in `surface_host_capability_bootstrap_v1.md` has no launch ticket. It
requires the initial image closure, exact closed environment, post-trace
`HostCapabilityAdoptionV1`, Host-owned peer connections and the final
`HostBootstrapReceiptV1`. V1-050 owns that substrate and must own the final
launcher implementation. V1-075 consumes it.

The V109 V1-075 integration command also passes a positional report argument.
The bound smoke script accepts only `--report-dir DIR`. V110 repairs the command
without changing the script or its publication boundary.

V1-050 implementation is the only next repository-local phase. Prior product
implementation outside the V1-050 descendant closure remains reusable. Prior
product evidence does not. This successor authorizes no push, deployment,
release, or other external publication.

## Normative projection

<!-- BEGIN SURFACE_HOST_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.surface-host-authority-successor.v1
decision=ADR-SURFACE-HOST-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v109.json
predecessor_sha256=91efe579a5736587a596b0fed5da2eb7c067dbbb28af5f11197b8f3929c6f3cd
predecessor_source_commit=24385f3bc54c7c45a9716f7c0f99c0e662780698
root_phase=V1-050#implementation
affected_tasks=V1-050,V1-075
topology_authority=TD-010C-SURFACE-NATIVE-TOPOLOGY-V1
repair_row_count=6
repair_row_serialization=owner<TAB>field<TAB>before<TAB>after<LF>
repair_row_set_sha256=da392f3cd678f2f36b80060431f6a6b083c8ca2ae45dd97cc28c3413928cb80e
predecessor_replay=IMMUTABLE_CONTENT_ROWS_ONLY
launcher_output_owner=V1-050
bridge_topology=HOST_CAPABILITY_ADOPTION_V1
integration_argv=--report-dir:${TETRA_REPORT}
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
external_publication_authorized=false
```
<!-- END SURFACE_HOST_AUTHORITY_SUCCESSOR_V1 -->

## Exact repair rows

<!-- BEGIN SURFACE_HOST_AUTHORITY_REPAIR_ROWS_V1 -->
```text
AUTHORITY	predecessor_replay	recursive_current_root	immutable_v109_content_rows
V1-050	output:compiler/internal/buildruntime/execkernel/surface_host_launcher.go	absent	V1-050
V1-075	input:docs/architecture/surface_host_capability_bootstrap_v1.md	absent	read
V1-075	input:compiler/internal/buildruntime/execkernel/surface_host_launcher.go	producer:V1-041	producer:V1-050
V1-075	command:integration	positional_report	--report-dir
V1-075	detail:native_topology	fd3_fd4_ticket_fd5_elf	TD-010C_capability_adoption
```
<!-- END SURFACE_HOST_AUTHORITY_REPAIR_ROWS_V1 -->

## Change control

Any change to the root phase, launcher ownership, topology authority,
integration command, replay policy, predecessor digest or repair rows requires
a versioned successor. It invalidates the affected Surface implementation and
all transitive Surface, hardware, package, RC and final evidence.
