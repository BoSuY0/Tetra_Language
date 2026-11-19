# Pinned ownership audit execution facts

`tools/internal/verify/auditfacts` is an inactive Linux amd64 observer for
the single pinned `ownership production audit` command in the full
test-all profile. No runner, replay entrypoint, required status or
provider calls it. It does not observe the existing `go run` fallback,
stabilization, or replay, and does not run any other part of test-all.

The caller supplies attempt context, a checkout, an independently
pinned validator file outside the candidate and output roots, and its
own private scratch directory. The observer uses the existing fixed
argv, environment (`LANG=C`, `TZ=UTC`), toolchain and build checks. It
also requires a static Linux amd64 ELF, a matching local Git commit/tree
and tracked regular audit document, and byte equality with that blob.
It doesn't read a command or executable from a report. Its fixed
`/usr/bin/git` reads discard ambient Git settings, disable global and
system configuration, and use no credentials or remote transports.

The observer launches from the exact sealed executable bytes with the
original argv. The fixed document path in the private working directory
resolves to a read-only inherited handle for a separate sealed snapshot.
The observer requires a single open/access/read-only-close sequence on
that inode and the unchanged staged path. Creating a file or advising
the child of a path is not input evidence. Both kernel seals and the
read observation are required; there is no mutable-file fallback.

The only result is the write-once `audit-execution-facts.json`
(`tetra.verify.audit-execution-facts.v1`) under a private attempt claim.
It contains the associated attempt context, actual launch argv/env and
executable digest, observed terminal exit, UTC wall-clock samples, and
monotonic elapsed nanoseconds. The start sample is taken immediately
before a successful process start; the terminal sample is taken after
the observer waits for the child. Neither is a kernel scheduler time.
Elapsed time comes from the monotonic samples, not from subtracting
their serialized wall-clock timestamps or reading file metadata.

`observed_input` records the fixed logical name, actual Git blob, and
artifact name, length and SHA-256 only after the exact read and a
complete semantic terminal (exit 0 or 1) are observed. The retained
binary, document and bounded combined diagnostic are non-executable,
read-only local copies; their bytes are checked against the receipt.
The in-use handles are kernel-sealed, but local copies are not
independently immutable against their owner. Missing prerequisites,
changed inputs, missing clocks, uncertain execution and abandoned
claims cannot produce a qualified terminal. A bound exit 1 remains
visible if the diagnostic is missing; that does not recreate missing
diagnostic bytes or permit replay from them.

## Before using these facts as a protected witness

Linux inotify identifies the inode, not the reader PID. A future
authorized observer must keep its launch process, handles, private
paths, clock and evidence store inaccessible to candidate jobs and
other readers, and independently pin the validator and observer
executables. This local helper does not stop a process with its own
user's privileges from replacing a path or generating an access
event. It neither observes all runtime inputs nor certifies the
entire checkout/environment during execution.

The caller must independently verify the plan, contract, authorized
input revisions, observer build, observation window and provider
run/job/attempt. The local plan digest is an association, not an
approval. A protected adapter must verify the named artifact bytes,
derive actual unit revisions independently, and compose with the
attestation and job-to-bytes custody checks described in
[the provider boundary](test_all_provider_witness.md). Repository/run/
job identity, the trusted observer revision, signature, custody,
authorization and a protected outcome are deliberately absent here.
