# scripts/dev

Local developer workflow entrypoints live here.

Prefer names that describe the workflow: `format.sh`, `bootstrap.sh`, `reseed.sh`.

Run `bash scripts/dev/bootstrap.sh` on Linux x86-64 to rebuild and install both
`./tetra` and `./t` from the verified Tetra seed. To leave the launchers alone,
use `--self-host -o NEW_FILE`. To verify a bootstrap without installing and
then run the self-check tests, use `--self-host-check`. See the
[compiler guide](../../tetra-compiler/README.md) for prerequisites and recovery.

`verify` starts the test core, which is written in Tetra. It runs exactly the tests that you name,
on a private copy of the checkout: `bash scripts/dev/verify run --affected`. Its
[guide](../../tools/native_verify/README.md) describes the commands and the test table.

Use `bash scripts/dev/format.sh --check PATH...` to check Tetra formatting.
Omit `--check` to write the selected files.

Run `bash scripts/dev/reseed.sh` after a change in `lib/` or in a file that the compiler embeds. It
updates the library indexes and the pins. The native seed stays as long as it builds the sources.
After a new seed and before a release run `bash scripts/dev/bootstrap.sh --second-seed`. The
[compiler guide](../../tetra-compiler/README.md#seed) explains why.
