# Remote actor reference interpreter

The P74 causal manifest binds the Python reference interpreter to this path and its exact
bytes. The dual-conformance command runs it independently of the Go interpreter.
Neither interpreter is part of the installed compiler.

Run the local release gate from the repository root with `bash scripts/release/gate.sh`.
Use a full Git checkout. The gate reads the archived roadmap contracts and the retired
Surface presenter from their pinned revisions for regression checks.
