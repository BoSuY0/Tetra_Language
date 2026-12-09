# V1-024 Island CLI regression ownership successor

Status: `ACTIVE AUTHORITY REPAIR`

Owner: `V1-100`

Source phase: `V1-024#implementation`

V60 makes legacy `free(island)` a migration diagnostic and removes every
superseded physical Island lowering. The full repository smoke check then
reaches stale CLI regression fixtures in `cli/internal/cmd/tetra_suite_test.go`.
Those fixtures still use `free` to test later ownership failures, so the new
migration diagnostic correctly stops them first. V60 does not grant V1-024
write authority for that file.

V61 preserves every immutable V60 byte and completed predecessor. It adds only
the exact CLI regression file to the V1-024 implementation output set. It does
not grant authority for CLI production code or the recursive CLI tree. The
successor recomputes the task input mutations, output proof claims, evidence
dispatch, local output catalog, selector identities, proof digests, generation
closure, and active manifest. It invalidates V1-024 implementation and its
exact transitive descendants.

The repaired fixtures must use `drop` when they test ownership after release.
A separate fixture must keep proving that `free(island)` returns the migration
diagnostic. This successor adds no legacy alias and no physical fallback.
