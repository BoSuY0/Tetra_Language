# Tetra source dependency checks (Linux x64)

Run these comparisons from the root of a trusted, quiet checkout. Use
the bundled compiler and an existing private output directory.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_boundaries/main.t4 -o "$work/check"
PATH='' "$work/check" controls
PATH='' "$compiler" build -I tetra-compiler -I . \
  tools/native_boundaries/clients.t4 -o "$work/client"
PATH='' "$work/client"
PATH='' "$work/check" core --inventory >"$work/core.tsv" 2>"$work/core.err"
PATH='' "$work/check" compiler --inventory >"$work/graph.tsv" 2>"$work/graph.err"
```

Check each exit status. A violation exits 1. Never treat an unchanged
number of violations as a pass. The
[required check](../cmd/dep-lint/main.go) remains in place.

- `core` checks module ownership and imports under `lib/core`. It applies
  the exact names and families from the Surface bundle policy, including
  underscore suffixes on `lib.core.surface` and dot-separated descendants
  of the four families. An alias does not change the dependency.
- `compiler` measures the effect of applying the existing Go boundaries
  to the Tetra implementation. It checks all paths from frontend to codegen
  and from sema to link. Files declaring the same module contribute to one
  adjacency list. For each offending module it reports one shortest path,
  breaking ties by file and declaration order. Cycles terminate.
- `controls` checks the Surface import refusal and cyclic, transitive path
  from the two [reference tests](../cmd/dep-lint/main_test.go). It also
  checks legal near matches, named imports, transitive public re-exports,
  shortest paths and both rules.
- The separate client checks a shared cursor across output APIs, JSON
  escaping and nesting state, and exact x64 and i386 stack operand bytes.

The inventory is ordered by relative path. Each row contains the path,
SHA-256 of original bytes, module and zero or more imports, separated by
tabs. Reject an empty root and incomplete reads. Both modes select `.t4`
and `.tetra`, omit hidden directories, vendor and testdata, and exclude
the non-module manifest `tetra-compiler/Capsule.t4`. Use ordinary files
and directories without links. Limits: 4,096 files, 8,191 module names,
65,535 edges, the compiler lexer limits and files smaller than 16 MiB.

This tool reads tokens, not a full syntax tree. Run syntax checks separately.
The dependency graph records declarations, not resolved imports, generated
dependencies or dynamic effects. The Go source layout, generated-file and
entry point checks still need their own coverage. No new exclusions or
baseline allowances are authorized by a comparison.
