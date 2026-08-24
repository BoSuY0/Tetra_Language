# Native executable publication successor

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v103.json` with exact SHA-256
`563f31da8a741bef9370b0a9a8aada4421f517c45f57a454499b9d56c3f045b5`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v104.json`.

## Reproduced defect

The Linux executable writer opened the final executable path for writing. Linux
rejects execution while any process has that inode open for writing. It also
rejects a direct rewrite while the prior executable image still runs. The
V1-013 Unicode runtime gate reproduced this as `ETXTBSY` (`text file busy`).

The combined package gate also used Go's default 10-minute package timeout.
The compiler semantics package completed close to that limit when isolated.
Concurrent package load pushed the same gate past the limit.

After atomic publication, the exhaustive runtime gate still observed a
transient Linux `ETXTBSY` while all packages ran concurrently. Five isolated
exhaustive repetitions passed. A deterministic regression reproduced the
kernel start race by holding the executable open for writing for 25
milliseconds.

## Successor rule

Each ELF executable is fully written to a task-unique file in the destination
directory. The compiler sets executable mode, synchronizes, closes the file,
and then renames the closed file to the final path. The final executable inode
is never open for writing. A running predecessor image cannot block successor
publication, and readers cannot observe a partial successor image.

The Linux test process helper retries only `ETXTBSY` from process start. It
creates a new command for each attempt and stops after 100 retries at
2-millisecond intervals. It does not retry program exits or any other start
error. Thus, a persistent writer still fails the gate.

The combined package gate retains uncached execution and gives a package 20
minutes. This is a test budget, not a retry. Test failure still fails the gate.

V104 invalidates the exact closure rooted at `V1-013#implementation`. Prior
immutable authority and evidence remain replay input only. Current evidence
must be regenerated under V104.

## Source and review binding

- `compiler/internal/format/elf/elf.go`:
  `d6d29d0400d07bbb29ec0a919b4f7c663fb0b21d0d8206d01d7738f396e473d3`
- `compiler/internal/format/elf/elf_dynamic.go`:
  `9dfd7da095c3f9fad04114a8e9c4fb46a405a1e444bbdfe414785cefe00038f5`
- `compiler/internal/format/elf/elf_test.go`:
  `2e3ec93b92460789693af7cf7fc1fdc5be061766a1e96804c758169d80cb256e`
- `compiler/internal/testkit/run_binary_linux.go`:
  `0380750e4bba55d48bc5b331628ff657594318010575c99e4ba300bfac06545e`
- `compiler/internal/testkit/run_binary_linux_test.go`:
  `03ad0625c3bac40294234186f229e96115a2f994e6b3e6098ad19e38cfe85089`
- `scripts/ci/test-all.sh`:
  `29f211fe09ba16b1f04911955174c9dc53d301448bababc0b4f21d9cfc029794`
- `tools/scriptstest/test_all/test_all_release_gates_test.go`:
  `e51bea0f054176821d76800be404ff8f6984a7a8dda8970ea9325615d36c3df0`

The executable publication regression starts a real Linux executable from the
target path and requires a successor ELF write to replace it while it remains
running. The Linux start regression requires bounded recovery from a transient
writer and rejects indefinite recovery. The gate regression requires the exact
uncached combined-package command and its 20-minute package timeout.

## Publication boundary

This decision authorizes local generation and verification only. It does not
authorize external publication.
