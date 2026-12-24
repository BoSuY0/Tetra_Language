# Linux native targets and the installed compiler

- `linux-native-targets-smoke.sh` runs the ABI, atomic, fuzz, runner and brutal suites of
  linux-x64, linux-x86 and linux-x32 with `./tetra` and checks every report. A host that cannot
  run 32-bit or x32 programs must give the exact diagnostic instead.
- `native-compiler.sh` is a part that the script above sources. It builds the compiler from this
  checkout unless `TETRA_CMD` names one.

The script needs a new report directory, so old reports cannot count as new evidence.
