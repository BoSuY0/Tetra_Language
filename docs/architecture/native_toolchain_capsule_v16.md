# Tetra v1 Native Toolchain Capsule V16

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V16`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v15.md`

Parent SHA-256: `d337e55832006791beb3004dae3166dcb40b52ebc4c296da7c16d5586f513fee`

## Reproduced counterexample

The immutable V14 `native-bootstrap-recipe.v3.json` has zero command rows,
zero test rows, and the `NO_COMPILER_BUILD` nonclaim. Command row 1 therefore
cannot derive the nonempty `NativeBootstrapRecipeV2` required by the frozen
build controller. Adding concrete future compiler digests would fabricate
bytes that do not exist before G0 and the two-site capture.

V15 authorizes a successor that separates immutable topology from runtime
bindings. It does not define the successor JSON layouts or publish an
instance. V16 closes only that missing static interface.

## Alternatives

1. Mutate recipe V3 or insert guessed `ArtifactBindingV1` values. Rejected:
   it destroys immutable provenance and fabricates future compiler bytes.
2. Treat `build-native-bootstrap-capsule` as a universal compiler-stage
   executable. Rejected: the controller is not a seed compiler or build
   system, and recursive self-execution would substitute a wrapper for the
   frozen toolchain.
3. Publish a versioned typed topology whose executable and input references
   admit only G0 command sources, source-lock members, and prior command
   outputs. Selected: it is acyclic, binds current source digests and command
   row identities, and leaves concrete descriptor bindings to the sealed
   build attempt where those bytes first exist.

## Exact successor surface

V16 adds these closed Draft 2020-12 identities:

```text
native-recipe-executable-reference.v1
native-recipe-object-reference.v1
native-recipe-output-reference.v1
native-recipe-command-row.v3
native-recipe-test-row.v3
native-bootstrap-recipe.v4
native-command-source-registry.v3
```

`NativeRecipeExecutableReferenceV1` has exactly:

```text
kind command_source_row_id source_id producer_row_id output_name
expected_sha256 reference_id
```

Its closed arms are `G0_COMMAND_SOURCE`, `SOURCE_LOCK_MEMBER`, and
`PRIOR_COMMAND_OUTPUT`. Exactly one arm owns the nonnull selector fields.

`NativeRecipeObjectReferenceV1` has exactly:

```text
ordinal object_kind kind source_id producer_row_id output_name
expected_sha256 reference_id
```

Its closed arms are `SOURCE_LOCK_MEMBER` and `PRIOR_COMMAND_OUTPUT`.

`NativeRecipeOutputReferenceV1` has exactly:

```text
ordinal name object_kind relative_path reference_id
```

Every path is relative, normalized, nonempty, and descriptor-confined.

`NativeRecipeCommandRowV3` has exactly:

```text
ordinal phase stage lane command_source_row_id executable dependency_count
dependencies input_count inputs output_count outputs failure_class row_id
```

Commands sort by ordinal. Dependencies and prior-output references name only
earlier rows. Outputs are nonempty and unique within a row. `lane` is nonnull
only for phase `LANE`.

`NativeRecipeTestRowV3` has exactly:

```text
ordinal test_id owner command_row_id input_count inputs expected_exit
expected_output_count expected_outputs failure_class row_id
```

Each of the five rows binds exactly one lane command and requires exit zero
plus its declared lane output.

## Frozen topology

The recipe contains exactly 33 commands:

- 3 Phase-C seed/convergence commands;
- 10 native commands, ending in `INSTALL_DECLARED_OUTPUTS`;
- 9 Rust commands from `MRUSTC_0_12_0` through `RUST_1_97_1`;
- 6 Go commands from `GO_1_4_MAINTAINED` through `GO_1_26_5`;
- 5 lane commands for the frozen product lanes.

It contains exactly five lane tests. Every compiler source reference binds the
current acquisition-plan SHA-256. Every G0 reference binds one current V16
command-source row ID. No future output digest appears in the static object.

The immutable V3 recipe remains byte-identical. V16 generation is 2 and uses
identity domain `tetra.release.native-bootstrap-recipe.v4`.

## Runtime boundary and failure behavior

This topology is not a runtime binding or build receipt. Before a command may
execute, the V15 materializer must:

1. validate the complete V4 topology against the accepted source lock and
   current command registry;
2. resolve each G0 source to its opened, rehashed executable binding;
3. resolve each source member from the accepted descriptor-rooted CAS and
   rehash it;
4. resolve a prior output only after its producer completed, the new output
   was read back, and its binding was sealed;
5. construct the concrete V2 argv, environment, fd-map, read, write, and
   resource row; and
6. invoke only by `execveat(AT_EMPTY_PATH)`.

Missing G0 bindings, source CAS, source lock, prior output, descriptor
identity, concrete command transport, or external host capability fails
closed before execution. It cannot select an ambient compiler, PATH entry,
shell, host package, guessed digest, wrapper, or placeholder.

## Compatibility and nonclaims

The V15 publication family and every V14/V15 source, patch, matrix, lane,
task, capability, and evidence boundary remain selected. Registry V3 changes
the recipe schema role only for row 2 source capture and row 14 independent
capture verification, the two consumers implemented against V4 here. Build
row 1 and capsule-validation row 11 retain their concrete V2 recipe role until
the external source/CAS/G0 bindings permit materialization. Registry V2 is
immutable predecessor provenance.

This successor supplies no source capture, source lock, source CAS, G0
executable binding, concrete runtime binding, compiler build, host
qualification, byte equality, product qualification, review, publication,
RC/final release, credential, signature, or legal evidence.
