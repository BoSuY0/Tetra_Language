# Tetra v1 roadmap filesystem-kind successor v1

Decision ID: `ADR-V1-ROADMAP-FILESYSTEM-KIND-SUCCESSOR-V1`

Status: `ACTIVE_NORMATIVE_SUCCESSOR`

Owner: `V1-100`

Predecessor: `docs/contracts/release/v1-authority-manifest.v100.json`

Predecessor SHA-256:
`4386ac3d38691e8efe145b71578322753c57392a9af8405315f51decfcf19e83`

## Reproduced counterexample

The V100 task-I/O authority declares 21 repository directories as exact files.
It also declares the linked-worktree `.git` control file as a recursive
directory. The product controller enforces these declarations. A V1-069A
mutation therefore stops before the candidate stage with `declared file output
is not a regular file` when it selects `compiler/actorwire`.

An exhaustive check of every V100 task path that exists in this checkout finds
exactly 22 mismatched task rows, 13 unique locators and 19 affected tasks. The
canonical repair-row projection has SHA-256
`8f9ebadfddf83b8a7d40d4eb57e4a572b4436b5a0564a0655166b14077364e63`.

## Selected repair

V101 changes only `kind`, `scope` and `digest_rule` in the 22 rows below. A
directory uses `directory`, `recursive` and `canonical-tree-sha256`. The
linked-worktree `.git` control file uses `file`, `exact` and
`sha256-exact-bytes`.

The following rows change from the file tuple to the directory tuple:

- V1-002: `tools/internal/repocmd/validate-manifest`
- V1-030: `tools/internal/repocmd/validate-manifest`
- V1-031: `runtime/selfhost`
- V1-031: `compiler/tests/frontend`
- V1-031: `tools/internal/repocmd/validate-flow-only`
- V1-043: `tools/validators/surface`
- V1-050: `tools/validators/surface`
- V1-051: `tools/validators/surface`
- V1-052: `tools/validators/surface`
- V1-060: `tools/internal/repocmd/validate-actor-capabilities`
- V1-063A: `compiler/cmd/actor-system-layout-report`
- V1-066A: `compiler/cmd/actor-system-layout-report`
- V1-067: `tools/internal/repocmd/validate-actor-system-messages`
- V1-069A: `compiler/actorwire`
- V1-073A: `tools/internal/repocmd/validate-manifest`
- V1-076C: `tools/validators/surface`
- V1-078: `tools/validators/surface`
- V1-086: `tools/internal/repocmd/validate-artifact-hashes`
- V1-091: `compiler/tests/frontend`
- V1-094: `tools/internal/repocmd/gen-docs`
- V1-094: `tools/internal/repocmd/validate-api-docs`

The V1-010 `.git` row changes from the directory tuple to the file tuple.

V101 adds one exact negative contract for each repaired row. It does not change
a locator, access mode, producer, output owner, availability phase, consumption
phase, focused command, runtime behavior or external gate.

## Invalidation and scheduling

The repair changes task inputs. V101 therefore invalidates the union of the
transitive phase closures rooted at the implementation phase of each of the 19
affected tasks. The union contains 258 phases. Its first phase in canonical
order is `V1-002#implementation`. Bootstrap trust and product implementation
outside the union remain reusable. Prior product evidence is not reusable.

The successor supplies no product implementation, evidence, external
capability, publication, release, credential, signature or legal evidence.

## Normative projection

<!-- BEGIN V1_ROADMAP_FILESYSTEM_KIND_SUCCESSOR_V1 -->
```text
schema=tetra.v1.roadmap-filesystem-kind-successor.v1
decision=ADR-V1-ROADMAP-FILESYSTEM-KIND-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v100.json
predecessor_sha256=4386ac3d38691e8efe145b71578322753c57392a9af8405315f51decfcf19e83
predecessor_source_commit=f3e32f2908857e15568992849b2904f058339a2a
repaired_row_count=22
repaired_row_set_sha256=8f9ebadfddf83b8a7d40d4eb57e4a572b4436b5a0564a0655166b14077364e63
repaired_locator_count=13
affected_task_count=19
invalidation_root_count=19
invalidated_phase_count=258
next_ready_phase=V1-002#implementation
directory_tuple=directory/recursive/canonical-tree-sha256
file_tuple=file/exact/sha256-exact-bytes
directory_repair_count=21
file_repair_count=1
changed_fields=kind,scope,digest_rule
locator_change=NONE
access_change=NONE
producer_change=NONE
output_owner_change=NONE
availability_phase_change=NONE
consumption_phase_change=NONE
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
```
<!-- END V1_ROADMAP_FILESYSTEM_KIND_SUCCESSOR_V1 -->
