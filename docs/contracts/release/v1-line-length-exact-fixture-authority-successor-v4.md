# Line-Length Exact-Fixture Authority Successor V4

This successor retains all 95 authorized lines from V3. Their line numbers,
digests, lengths, reasons and verification consumers do not change.
It updates only the whole-file bindings for these changed test files:

- `cli/cmd/tetra/tetra_suite_test.go`
- `compiler/internal/lower/lower_suite_test.go`

The V4 schema also corrects its schema-binding path to name the V4 schema.
The V3 schema required the V2 path despite the V3 registry binding the V3 path.

V1, V2 and V3 remain exact historical predecessors. The V3 registry SHA-256 is
`28c70f2ab147497096265523926af754e3c59a9a6ecfea7c7db90744a2960fac`.
Its schema SHA-256 is
`16a2783b8b8d8438a2c8a617349ef471b0346e6d6b99f3d0c981bd7d7c7ef595`.

The validator uses V4 as the current authority. It still rejects a changed
registry, schema, bound source file or authorized line. No new line is exempt.
