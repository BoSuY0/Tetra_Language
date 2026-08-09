# Tetra v1 Product Orchestration V30 V1-000B command ABI repair

V30 preserves immutable V29 and the acquire-validated bootstrap trust boundary. V29 passed two named Go files from different directories to one `go test` invocation, which the Go runner rejects before compiling the owned code. V30 replaces only that command with the two canonical package paths, recomputes every dependent authority digest, and invalidates the exact descendant closure from `V1-000B#implementation`. V1-000A and V1-000H implementation receipts remain valid; no product evidence is reused.
