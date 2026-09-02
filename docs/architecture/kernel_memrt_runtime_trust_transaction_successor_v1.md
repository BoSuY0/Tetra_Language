# Kernel-to-memrt runtime-trust transaction successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v65.json`
- SHA-256: `9305465ed7f83ad43771d9471233aa71a57839a7034d9bd9bc6689bc8d655005`

## Observed contradiction

V65 makes `V1-042` implement and pin the trusted memrt provider and
Kernel-combined coordinator bytes. Its implementation output includes
`compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go` through the
owned recursive `compiler` tree. The active runtime-object-trust contract
requires every producer change to regenerate that embedded Go file and
`docs/contracts/runtime/runtime-object-trust-manifest.v1.json` atomically.

V65 does not give `V1-042` a writable path, declared-output claim, producer
edge, proof claim, or evidence contract for the inventory. A narrow generation
of only the embedded Go file therefore leaves the inventory stale. The
independent validator rejects the resulting pair with
`RTM2003 inventory header or cardinality mismatch`. Running the official
generator would instead write a path that V65 assigns only to the earlier
`V1-032R` transaction. Neither action can satisfy V65.

## Atomic successor transaction

V66 keeps `V1-032R` as the immutable baseline producer. It gives only the
downstream `V1-042` implementation transaction authority to replace the same
inventory after its trusted-unit source changes:

1. The exact inventory path is a generated, existing, read-write file.
2. Its baseline producer is `V1-032R`.
3. Its active producer and output owner are `V1-042`.
4. Its producer closure is exactly `V1-032R`, then `V1-042`.
5. Its availability and consumption phase is implementation.
6. Its digest rule is SHA-256 of exact bytes.
7. `V1-042.implementation_producer.0` owns its only command-output edge.
8. The task graph, task-I/O, local-output catalog, proof cases, proof contract,
   evidence contract, and output-content registry carry the same ownership.

The implementation must run the contract generator with both official outputs
in one invocation:

```bash
go run -buildvcs=false ./tools/cmd/generate-runtime-object-trust-manifest \
  --target linux-x64 \
  --out-go compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go \
  --inventory docs/contracts/runtime/runtime-object-trust-manifest.v1.json
```

It must then rerun the generator and prove byte equality for both outputs.
Generating only one output, copying stale inventory fields, editing either
output by hand, using an overlay as the committed result, or binding the
inventory to the evidence producer fails closed.

## Invalidation and continuation

The source phase remains `V1-042#implementation`. V66 invalidates exactly its
transitive phase descendants. It preserves bootstrap trust and all completed
implementation outside that closure, including the immutable `V1-032R`
baseline receipt. The next canonical phase remains
`V1-042#implementation`.
