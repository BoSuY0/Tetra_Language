# Surface release-gate command authority successor v1

Status: `ACTIVE_NORMATIVE_SUCCESSOR`.

Decision ID: `ADR-SURFACE-RELEASE-GATE-COMMAND-SUCCESSOR-V1`.

Owner: `V1-100`.

Product Orchestration V110 makes V1-050 the next repository-local phase, but
its integration command passes `--no-promote` to
`scripts/release/surface/release-gate.sh`. The bound script accepts only
`--report-dir DIR`. It rejects `--no-promote` as an unknown argument before it
runs any validation.

The gate writes only local reports. It does not publish, deploy, push, or
promote external state. V111 therefore removes the unsupported argument. It
does not change the script, its local report boundary, or the user's external
publication restriction.

V1-050 implementation remains the only next repository-local phase. Product
implementation outside its descendant closure remains reusable. Product
evidence remains invalidated.

## Normative projection

<!-- BEGIN SURFACE_RELEASE_GATE_COMMAND_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.surface-release-gate-command-authority-successor.v1
decision=ADR-SURFACE-RELEASE-GATE-COMMAND-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v110.json
predecessor_sha256=bdd9efb6a0adcd7cf3c96bc2958f5c6cd9229de06baac437effd363bd5c925b0
predecessor_source_commit=aad8470ef96b39484218ca3aec663eb4fa3eebb4
root_phase=V1-050#implementation
affected_task=V1-050
affected_command=V1-050.integration.0
repair_row_count=1
repair_row_serialization=owner<TAB>field<TAB>before<TAB>after<LF>
repair_row_set_sha256=156b61fd427bc8c0d1a09b92d3c72b343ff0406bab23bf62b004191e2ae06d04
integration_argv=bash:scripts/release/surface/release-gate.sh:--report-dir:${TETRA_REPORT}
external_publication_authorized=false
```
<!-- END SURFACE_RELEASE_GATE_COMMAND_AUTHORITY_SUCCESSOR_V1 -->

## Exact repair row

<!-- BEGIN SURFACE_RELEASE_GATE_COMMAND_AUTHORITY_REPAIR_ROWS_V1 -->
```text
V1-050	command:integration	--report-dir:${TETRA_REPORT}:--no-promote	--report-dir:${TETRA_REPORT}
```
<!-- END SURFACE_RELEASE_GATE_COMMAND_AUTHORITY_REPAIR_ROWS_V1 -->

## Change control

Any change to this command, script interface, root phase, predecessor digest or
publication boundary requires a versioned successor and invalidates transitive
Surface evidence.
