# Actor/Task Memory identity successor V2

Status: approved scope, unselected implementation candidate.

This successor defines thirteen content identities and six Memory child
bindings. It preserves every predecessor source block, selected contract row,
descriptor and guard. It grants no runtime or native-origin authority.

The boundary analysis and exact scope inventory are recorded in
`.cache/memory-loop-native-fixture-astra.e4GDSjXS/ACTOR-TASK-MEMORY-AUTHORITY-BOUNDARY.md`,
SHA-256 `6c80f7f579f6276267cc609d6d157ee6157a4d414bd281ac2da8a65d09f48595`.
That receipt requests approval; it does not grant it. Authority comes from the
subsequent explicit user approvals in this task, bound to that scope inventory.
The separate approved shadow-reclaim successor is outside this implementation.
No reclaim policy, producer, P68 rule or runtime selection changes here.

## Problem and proof boundary

The current contracts have distinct identities at several stages. An authored
architecture block can contain a legacy alias. V63 projects that block through
its fixed digest map. V103 changes the Memory CallABI and projects the dependent
blocks again. The current Actor entry row is already V103. Some current parent
preimages still contain the earlier entry digest. A raw terminal descriptor
can also retain an authored identity or a documented alias while a current
TOBJ row contains the projected identity.

Changing an expected hash cannot prove those relations. This implementation
retains the exact authored bytes, replays each closed projection, verifies the
complete current parent, and derives a distinct successor. The result proves
only a content transformation. It does not prove that an initializer ran or
that its object, mapping, root, generations or terminal receipt are authentic.

All three candidate types retain private inputs and replay them on `VerifyV2`.
Returned leaves, bindings and rows are copies. Their scope is always
`identity-only-unselected-native-origin-unproved`. There is no activation
method, native-proof flag, provider selector or V1 serialization adapter.

## Closed identity catalog

`compiler/internal/runtimeabi/actor_task_memory_identity_successor_v2.go`
defines `ActorTaskMemoryIdentityCatalogV2`. Its input is exactly thirteen
`ActorTaskMemoryIdentitySourceV2` records in the following order. The suffix
changes from `.v1` to `.v2`; the table gives the complete predecessor schema.

| ID | Predecessor schema | Source document under `docs/architecture/` |
|---|---|---|
| 1 | `tetra.actor.runtime.base-physical-abi.v1` | `actor_runtime_v1.md` |
| 2 | `tetra.actor.wire.physical-abi.v1` | `actor_wire_v1.md` |
| 3 | `tetra.actor.structured-scope.physical-abi.v1` | `actor_structured_scope_v1.md` |
| 4 | `tetra.supervisor.factory-registry.v1` | `supervisor_factory_registry_v1.md` |
| 5 | `tetra.actor.relations-supervision.physical-abi.v1` | `actor_relations_supervision_v1.md` |
| 6 | `tetra.actor.distribution.physical-abi.v1` | `actor_distribution_v1.md` |
| 7 | `tetra.actor-task.program-registry.linux-x64.v1` | `actor_task_program_registry_v1.md` |
| 8 | `tetra.actor.terminal-group.core-local.v1` | `actor_runtime_integrated_v1.md` |
| 9 | `tetra.actor.terminal-group.structured-scope.v1` | `actor_runtime_integrated_v1.md` |
| 10 | `tetra.actor.terminal-group.relations-registry.v1` | `actor_runtime_integrated_v1.md` |
| 11 | `tetra.actor.terminal-group.kernel-scope-deadline.v1` | `actor_runtime_integrated_v1.md` |
| 12 | `tetra.actor.terminal-group.supervision-factory.v1` | `actor_runtime_integrated_v1.md` |
| 13 | `tetra.actor.runtime.integrated.v1` | `actor_runtime_integrated_v1.md` |

The order is topological. It is part of the contract. The builder rejects
unknown, duplicate, missing, extra and reordered leaves. It does not sort or
normalize input. The compiled source specification records each authority
entry ID, authored SHA-256, V63 SHA-256, current-parent SHA-256, byte count,
digest-token count, and ordered token offsets.

### Exact bytes and projection provenance

An authored preimage starts immediately after its `text` fence and ends with
the LF immediately before the closing fence. The fence and authority comment
are excluded. The terminal LF is required. CR, NUL, changed non-token bytes,
extra whitespace and changed token positions are invalid. No normalization is
permitted. The full authored hash and byte count authenticate these rules.

The implementation stores a closed set of thirty-two token rules. A changed
token must occur at its exact listed offset with the exact occurrence count.
Each rule retains the authored token, V63 result, current-parent result and,
for a legacy alias, its canonical authored identity. A caller cannot supply a
hash map or substitute a projection edge.

The V63 rule source is
`scripts/release/v1_0/product_orchestration_v63.py`, SHA-256
`5f5262dc5d10a20429c7625838821178afbfc7969e63119284aa53b9ce1480f6`.
Its static `SEED_REPLACEMENTS`, `CASCADE_DIGESTS` and `LEGACY_ALIASES`
define the predecessor projection. The V103 rule source is
`docs/architecture/memory_callabi_raw_bounds_successor_v1.md`, SHA-256
`e9a5bd4f5757641e5d0d61cc2930f62a3438fa885586c57afde215207463421e`.
It adds the CallABI replacement and gives the resulting fixed-point parents.
These files are provenance, not programs invoked by the candidate API.

The builder reconstructs the complete V63 and current-parent preimages from
the authored bytes. It checks both complete hashes before deriving V2. It
then performs only these successor transformations:

1. Change the first-line schema suffix from `.v1` to `.v2`.
2. Replace the closed earlier entry token with the current kind-31 identity,
   `6fd4c6b2483d0f02353291bdf6b1b8a7795224cafac97590a417fbebcc6416b4`.
3. Replace an exact current-parent dependency on an earlier catalog leaf with
   that leaf's derived V2 digest.

All other bytes remain equal to the checked current parent. Each successor
digest is SHA-256 of its derived preimage. No successor digest is copied from
an old candidate receipt. The catalog records all four preimages and every
ordered transform. Its content digest is SHA-256 of the catalog schema, NUL,
and the deterministic Go JSON encoding of the ordered leaf array. This digest
is an internal content identity, not a release manifest or native permit.

The current entry constant and current Integrated parent constant are checked
against this closed lineage. A different parent requires a new reviewed
version. It cannot be accepted by updating a caller-supplied expected hash.

## Six child descriptor bindings

`compiler/internal/runtimeabi/memory_actor_child_binding_successor_v2.go`
defines `MemoryActorChildBindingCatalogV2`. It consumes a verified identity
catalog and two ordered parent-only authored witnesses:

1. `tetra.actor.shadow-context-sidecar.v1`, from
   `actor_task_composite_layout_v1.md`.
2. `tetra.exec.contract.v1`, from `execution_kernel_v1.md`.

These two witnesses do not become additional successor leaves. The sidecar
identity remains unchanged. The Kernel witness proves the authored-to-current
Kernel projection and retains that current semantic identity. Its physical
layout dependency is explicit. This certificate does not authenticate an
executed Kernel initializer or the native implementation of that dependency.

Each binding retains the exact `MemoryActorChildDescriptorV1` tuple and the
verified source leaf. It joins that source to the exact terminal group, layout
field and inventory line at every identity stage. The closed tuples are:

| Child kind | Terminal rank | Entry | Extent in bytes | Source | V2 terminal leaf |
|---|---:|---:|---:|---|---:|
| 1 Sidecar | 1 | 2 | 262144 | Parent-only sidecar | 8 |
| 2 Structured | 2 | 1 | 46153728 | Leaf 3 | 9 |
| 3 Relations | 3 | 1 | 67108864 | Leaf 5 | 10 |
| 4 SystemEvent | 3 | 2 | 16777216 | Leaf 5 | 10 |
| 5 KernelScope | 5 | 1 | 2113536 | Parent-only Kernel | 11 |
| 6 Deadline | 5 | 2 | 548864 | Parent-only Kernel | 11 |

The six extents total 132964352 bytes. No mapping is allocated by this API.

The structured descriptor's raw layout token is
`bbe8a09823bb2b0d4588099fd72329bf375210347451774498629809eeace462`.
It is the V63 legacy alias of the authored source digest
`3a887690bf41c20123d46afec8f1dfdf10dc9885705dbbe63a28d6233d077c7d`.
Both identities remain visible. They are not declared byte-equal. All other
raw child descriptor tokens are direct authored-source identities.

For each child, the certificate retains the exact required source lines and
the terminal group's actual inventory, source-census and terminal-state lines.
It also retains these native proof obligations as explicitly unproved:

- Exact constructor Code/Data origin and the retained-main incoming call.
- The live Memory row, domain, authority, kind, rank, entry, extent and full
  mapping/owner generations.
- Full source-layout initialization, including reserved bytes, required
  nonzero generations and authenticated root links.
- Source-record and initializer-completion authentication before marking the
  child initialized.
- Atomic six-child exposure, with the required reverse-abort and debit rules.
- Actual frozen inventories, source censuses, terminal states, exactly-once
  unmap receipts and exact charge release.
- Current-source provider, object, final mapping and P68 evidence.

The checked source-to-terminal content relation does not prove any of those
events. In particular, this catalog does not remove the existing descriptor
guards in native producers. A later versioned producer must consume and
verify the complete binding while retaining all native checks.

## Detached TOBJ comparison

`compiler/internal/format/tobj/actor_task_memory_identity_candidate_v2.go`
defines `ActorTaskMemoryIdentityCandidateV2`. It requires a valid full current
Linux-x64 Actor requirement profile and a verified identity catalog. The full
parent is validated by `ValidateObjectRequirementProfileV1`. Kind 31 must be
present exactly once with the current entry bytes.

The candidate retains both digests for each row. Only these present rows have
a different successor digest:

| TOBJ kind | Catalog leaf |
|---|---:|
| 24 ActorDistribution | 6 |
| 25 SupervisorFactory | 4 |
| 26 ActorStructuredScope | 3 |
| 32 ActorRuntimeIntegrated | 13 |

Kind 24 is not added when the valid parent does not require distribution.
Kind 31 and every unaffected row remain byte-identical to the parent.
The comparison rows have a distinct type. The candidate never returns a V1
profile containing successor values and cannot be serialized as a TOBJ object.

## Validation and activation boundary

Focused tests must use real current authored blocks and an independent
projection oracle. They must reject changed source bytes, token positions,
cardinality, aliases, current parents, schemas, leaf order, child tuples,
terminal edges and TOBJ profiles. They must also verify copied accessors and
unchanged predecessor descriptors and object-table bytes.

This slice does not run tests during source authoring. Test execution needs
the separate source-freeze and runner grant. Passing content tests will not
establish native execution, runtime generation, provider selection, P68
completion, physical reclaim or full Memory completion.
