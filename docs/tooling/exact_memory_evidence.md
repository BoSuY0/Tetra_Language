# Local evidence for standalone historical-exact Memory

Add `--retain-exact-memory-evidence` to an existing standalone `go-shard`
invocation with `--exact-memory-slots`. Use a separate `--out` directory for
each attempt. This is not the sealed cold light option on `verify full`.
Without the flag, the standalone runner does not collect this evidence.

`results.json` links the private `exact-memory-evidence-*/manifest.json`
by its output-relative path, byte length, and SHA-256. The manifest names
the local attempt, start time, report root, and live checkout. It
references the original `shards/*.jsonl` files in place, with lengths and
digests, after checking that each still matches its stream at close. No
stream is copied, redirected, or reconstructed. Keep the referenced
shards with the report.

The manifest records the actual submitted package discovery, Memory build,
binary listing, and exact shard commands and their working directories.
It records a digest of each submitted environment, plus the submitted
Memory tier, slots, and pin when present. Admission start/end, process
status and accounted scope swap appear only when available. The manifest
hashes the JSON bytes read by the planner and identifies a fresh Go test
binary only if it still matches its preparation file. The scratch binary
is still removed. Evidence packaging is inside the existing total-run
timer, after execution, and does not change the test verdict. If the
manifest cannot be written, the sharder warns and leaves out the link.

Case records use 1-based raw stream line numbers for the unique named Go
terminal and eligible observer logs. A historical-exact observation
requires the addressed two-million-round marker and the exact smaps log
with its reported sample count. Light and short cannot substitute.
Missing, ambiguous, skipped and unmeasured records don't become passes.
A unique named Go run with explicit failure output and a matching terminal
in its bound stream can report a local failure even if unrelated data
is missing. Neither the shard process exit nor package and parent
terminals can supply a missing leaf result.

The manifest's protected status is always `INCOMPLETE`. The smaps log is
the Go observer's report, not the original native smaps file or a separate
native terminal. Submitted argv and environment are not an attestation of
the resolved Go toolchain, native subject, effective kernel affinity, or
executed source and dependency closure. The standalone runner has no
sealed revision, independently approved plan/attempt pins, or trusted
observer and provider custody. A shared case roster or older receipt
cannot supply those facts.
