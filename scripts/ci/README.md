# scripts/ci

CI-facing entrypoints live here.

Pushes and pull requests run the Linux bootstrap, the native smoke suite, all source tests in
examples, lib and packages, a copied CLI outside the checkout, and the quick group of the
[test core](../../tools/native_verify/README.md). The nightly workflow runs its source, quick,
core, native-ci and x86 groups. The other jobs are manual. The compiler, the tests and the checks of
this repository are Tetra programs. The jobs need no other language toolchain, except Python for
the desktop runners in `native_smoke.py` and the programs that `native-test-tools.sh` installs.

- `preflight-fast.sh` checks source rules, formatting and the clean working tree in seconds. Run
  it before a complete suite.
- `standalone-cli.sh ./tetra` compiles and runs the standalone programs with a copied compiler.
- `check-new-file-names.sh` applies the file name rule of CI to staged files.
- `native_smoke.py` builds the smoke programs for macOS or Windows, or runs them there.
- `json-toon-assurance.sh --profile pr|nightly|release --out-dir DIR` runs the strict JSON and
  TOON v3.3 suites and writes a report for the present commit.

The [native gate](../../testdata/selfhost/NATIVE_CI.md) runs the native-ci and source groups with a
bundled compiler alone, without a shell or Git.
