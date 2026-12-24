# Using RAM Contracts

RAM contracts are opt-in compiler reports for memory allocation and copy evidence. They are useful
when a release gate, library boundary, or application profile wants an explicit RAM budget.

## Build Flags

- `--emit-ram-contract-report` writes the RAM contract artifact bundle beside the output.
- `--fail-if-heap` fails the build when the report contains heap blockers.
- `--fail-if-copy` fails the build when the report contains copy blockers.
- `--fail-if-unbounded` fails the build when the report contains unbounded rows.
- `--memory-budget <bytes>` fails the build when reported RAM budget bytes exceed the budget.
- `--ram-contract <path>` supplies a RAM contract policy file for the build.

Enforcement failures use `TETRA4100`.

## Validation

The Linux-x64 release gate's machine-readable contract lives at
`scripts/release/post_v0_4/contracts/ram-contract-linux-x64.json`.

## Nonclaims

RAM contracts are evidence and enforcement controls, not a global optimizer promise: no zero heap
for all programs claim, no zero-copy for all programs claim, no all-target RAM parity claim, and no
performance claim.
