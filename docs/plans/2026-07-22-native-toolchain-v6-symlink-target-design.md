# Native Toolchain V6 in-root symlink-target design

The exact Rust 1.97.1 archive has 148 relative symlinks. Of those, 134 use one
or more `..` components, zero are absolute, zero resolve outside the stripped
root, and every resolved target exists (94 directories and 54 regular files).
The maximum raw target is 38 bytes.

V3's prose requires a relative in-root target, but the active
`rust-tree-entry-row.v1` schema reuses a path regex that forbids every `../`
segment. Consequently no exact V5 manifest can be schema-valid.

Alternatives considered:

1. rewrite targets to root-relative spellings, which changes symlink behavior;
2. permit arbitrary relative targets in schema without semantic resolution,
   which admits root escape;
3. preserve raw relative targets and require lexical parent-relative
   resolution to an existing non-symlink member inside the stripped root.

Alternative 3 is selected. V6 keeps `RUST_1_97_1_SOURCE_V2`, counts, collision
allowlist, root row, command row 4 and every transport unchanged. It changes
only the symlink-target schema/semantic validation and mechanical authority
bindings. Absolute, empty, NUL, escaping, missing and symlink-chain targets
reject before materialization.
