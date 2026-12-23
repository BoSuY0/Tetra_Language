# scripts/dev

Local developer workflow entrypoints live here.

Prefer names that describe the workflow: `format.sh`, `bootstrap.sh`,
`dump-project.sh`, and `fuzz-nightly.sh`.

Run `bash scripts/dev/bootstrap.sh` on Linux x86-64 to rebuild and install both
`./tetra` and `./t` from the verified Tetra seed. To leave the launchers alone,
use `--self-host -o NEW_FILE`. To verify a bootstrap without installing and
then run the self-check tests, use `--self-host-check`. None of these paths needs Go. See the
[compiler guide](../../tetra-compiler/README.md) for prerequisites and recovery.

`verify` starts the test core, which is written in Tetra. It runs exactly the tests that you name,
on a private copy of the checkout: `bash scripts/dev/verify run --affected`. Its
[guide](../../tools/native_verify/README.md) describes the commands and the test table.

Use `bash scripts/dev/format.sh --check PATH...` to check Tetra formatting.
Omit `--check` to write the selected files. Only `--go-reference` runs gofmt
on the repository's Go sources.

`fuzz-nightly.sh` is the canonical bounded fuzz/property/stress workflow. There
is no root-level compatibility wrapper.

`dump-project.sh` is the canonical project snapshot workflow around
`tools/internal/repocmd/dump-project`. There is no root-level compatibility wrapper.
Use `--all --no-summary --clean-output-dir --split-max-bytes 5242880` when you
need the old whole-project, cleaned, chunked dump behavior.
