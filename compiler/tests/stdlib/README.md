# Native standard library tests

These tests build the Tetra programs in `examples/stdlib` with the public
compiler API. The Linux x86-64 runtime tests cover file tools, file descriptors,
clock and data helpers, environment access, IPv6 resolution, the JSON codec,
SHA-256 and SHA-512 digests, HMAC, HKDF, Unix sockets, and TCP, UDP, and TLS over loopback.
The TLS tests require the system OpenSSL development library and a C linker.
The cross-target tests inspect macOS and Windows object files without running them.

The native PostgreSQL test starts a disposable local cluster with TLS 1.3 and
SCRAM-SHA-256. This part of the test requires `initdb`, `postgres`, and `pg_ctl`
on `PATH` and an unprivileged user. A TLS test peer also checks rejection of
weak SCRAM iterations and a forged server verifier. A separate test checks that
the client never sends the startup packet when the peer declines TLS.

`TestNativeHTTPSJSONPostgres` builds the optimized Tetra HTTP client and server.
It checks JSON requests over HTTPS, including chunked bodies and connection
reuse, against an isolated PostgreSQL instance when available. The independent
wire peer runs even without PostgreSQL. It validates TLS, both SCRAM proofs,
parameter binding, and the session reset after each query. The test also uses
Go's HTTP client to check the Tetra server's `100-continue` exchange.

`TestNativePostgresPool` verifies session reuse, rollback and reset, stale
leases, and replacement of discarded sessions against local PostgreSQL.
`TestNativeTechEmpowerEndpoints` requires `psql` as well. It checks all six
routes through the native launcher, including committed updates, safe sorted
Fortunes, and pipelined HTTP responses. It also checks concurrent idle
connections, shutdown, and certificate validation.
