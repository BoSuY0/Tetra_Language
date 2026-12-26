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
PATH='' "$work/check" layers tools/native_boundaries/layers.entries
```

Check each exit status. A violation exits 1. The tests `core_boundaries`, `compiler_layers` and
`boundary_controls` run the three modes.

- `core` checks module ownership and imports under `lib/core`. It applies
  the exact names and families from the Surface bundle policy, including
  underscore suffixes on `lib.core.surface` and dot-separated descendants
  of the four families. An alias does not change the dependency.
- `layers RULES` checks the imports of the compiler. `layers.entries` names the layers from the
  ground up, each with its folders or modules; the longest matching name decides. A module may
  import its own layer and the ones above it in the file, but no `sealed` layer. A `knots FROM TO N`
  row allows the N known imports in the wrong direction. More of them fail, and fewer fail until the
  number is lowered. A module without a layer fails too. Files that declare the same module count
  each import once. `layers.moved.entries` waits for the move of the compiler into eight folders.
- `controls` checks both rules on small sources: near matches, named imports, public re-exports,
  modules of several files, sealed layers, new modules and changed numbers.
- The separate client checks a shared cursor across output APIs, JSON
  escaping and nesting state, and exact x64 and i386 stack operand bytes.

The inventory is ordered by relative path. Each row contains the path,
SHA-256 of original bytes, module and zero or more imports, separated by
tabs. Reject an empty root and incomplete reads. Every mode selects `.t4`
and `.tetra`, omits hidden directories, vendor and testdata, and excludes
the non-module manifest `tetra-compiler/Capsule.t4`. Use ordinary files
and directories without links. Limits: 4,096 files, 8,191 module names,
65,535 edges, the compiler lexer limits and files smaller than 16 MiB.

This tool reads tokens, not a full syntax tree. Run syntax checks separately.
The dependency graph records declarations, not resolved imports, generated
dependencies or dynamic effects. A new module or import needs no `knots` row:
put it where its imports are allowed. The numbers only go down.
