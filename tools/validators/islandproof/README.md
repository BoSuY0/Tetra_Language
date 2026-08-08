# tools/validators/islandproof

Validator package for independent IslandKernel proof evidence.

This boundary owns the `tetra.island.proof.v1` report contract used by
`tools/cmd/validate-island-proof`. It checks linux-x64 proof artifacts against
memory-report facts, sanitizer evidence, typed proof identity, artifact hashes,
and conservative nonclaim discipline. Reports are validation evidence only; the
compiler-owned memory fact graph remains the source of truth.
