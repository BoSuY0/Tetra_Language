# Line-Length Exact-Fixture Authority Successor V2

This document succeeds
`docs/contracts/release/v1-line-length-exact-fixtures.v1.json`.
It also succeeds
`docs/contracts/release/v1-line-length-exact-fixtures.v1.schema.json`.
The predecessor stays immutable and remains bound by its exact SHA-256 digest.
The registry predecessor digest is
`52dd77804d657b7331c6da3cb6734ae6d6d40b70f8f0dc4bbaf1f261e73b8eee`.
The schema predecessor digest is
`d8a9287876e05bca0501cc821350bcd96d5379aafd0326ef5e29593ed46acf17`.

The V2 registry binds the current bytes of `compiler/driver/compiler_suite_test.go`.
Its authorized line, reason, consumer, line digest, and visible length do not
change. The whole-file digest changes because a later test adds memory-runtime
policy coverage after the authorized line.

The validator accepts the V1 registry only as an exact historical predecessor.
It uses the V2 registry as the active 95-row authority. A mutation of either
registry, its schema, the bound source file, or the authorized line fails closed.
