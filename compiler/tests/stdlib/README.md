# Native standard library tests

These tests build the Tetra programs in `examples/cli/stdlib` with the public
compiler API. The Linux x86-64 runtime tests cover file tools, file descriptors,
clock and data helpers, environment access, IPv6 resolution, the JSON codec,
SHA digests, HMAC, HKDF, authenticated encryption, Unix sockets, and TCP, UDP, and TLS.
The TLS tests require the system OpenSSL development library and a C linker.
The cross-target tests inspect macOS and Windows object files without running them.

`TestNativeHTTPSJSON` builds the optimized Tetra HTTP client and server. It checks
JSON requests over HTTPS, including chunked bodies and connection reuse. The test
also uses Go's HTTP client to check the Tetra server's `100-continue` exchange.

`TestNativeTechEmpowerEndpoints` checks both routes of the native launcher, pipelined
HTTP responses, concurrent idle connections, rejected settings and shutdown.
