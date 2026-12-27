# Names of the reference compiler

Until 2026-12-24 this repository also held the first compiler and its release tools, written in
Go. The last revision with them is `5c8c34e18`. Nothing in the present repository builds, runs or
tests with Go.

Some specifications still use names from that revision, because the rules they describe did not
change:

- `validate-NAME`, `gen-NAME` and other bare tool names were commands that checked or wrote a
  report. The fields and refusals that a specification lists stay the contract of the report.
- Bare package names such as `httprt`, `runtimeabi`, `memoryfacts` and `actorsrt` were parts of
  the reference compiler. The present implementation is in `tetra-compiler/`, `runtime/` and `lib/`.
- Scripts below `scripts/release/v*`, `scripts/release/surface` and
  `scripts/release/full_platform` were gates that drove these commands. The same holds for
  scripts below `scripts/release/post_v0_4` that are no longer there, and for
  `scripts/ci/test.sh`, `scripts/ci/test-all.sh` and `scripts/dev/fuzz-nightly.sh`.

Such a name is history, not a command to run. The present checks are:

```sh
bash scripts/dev/verify run --affected     # the tests that reach the current changes
bash scripts/dev/verify run documentation  # documents against sources, targets and features
bash scripts/dev/verify full               # the complete suite
bash scripts/release/gate.sh               # the release gate
```

See [the test core](../../../tools/native_verify/README.md) and
[the release checks](../../../scripts/release/README.md).

## Removed documents

On 2026-12-25 the old audits, plans, contracts and release records left `docs`. The last revision
with them is `456663311`. A frozen record, such as an architecture decision or a contract in
JSON, can still name one of them as its source. Read it with `git show 456663311:PATH`.

On 2026-12-26 the documents without a reader followed: Surface evidence records, memory successors
and old release records. Read them with `git show 77ab7c017:PATH`.

Later that day the documents went that only recorded tests compared: contracts and architecture
of the reference compiler, the bootstrap recipes, the design of an actor broker in Rust and
`.workflow`. Read them with `git show 4dbe72d1e:PATH`.
