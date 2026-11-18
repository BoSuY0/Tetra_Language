# Line-Length Exact-Fixture Authority Successor V3

This document succeeds `v1-line-length-exact-fixtures.v2.json` and its schema.
The registry predecessor SHA-256 is
`8dd3112521486f741570a34e12c7a4bc7dc49122779525024b82b6150efd173c`.
The schema predecessor SHA-256 is
`a3cfcd8200d186f78177b60f15282f30f3dd849915436e6d18ed1d380e9798b6`.
The V1 predecessor remains bound by its existing digest.

The V3 registry binds the current bytes of `cli/cmd/tetra/tetra_suite_test.go`.
Its 11 authorized lines, reasons, consumers, line digests, and visible lengths
do not change. Their whole-file digest changes because later tests changed.

The validator accepts V1 and V2 only as exact historical predecessors. It uses
the V3 registry as the active 95-row authority. A mutation of the registry, its
schema, the bound source file, or an authorized line fails closed.
