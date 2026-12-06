# Native standard library tests

These tests build the Tetra programs in `examples/stdlib` with the public
compiler API. The Linux x86-64 runtime tests cover file tools, file descriptors,
clock and data helpers, and TLS over loopback with ephemeral certificates.
The TLS tests require the system OpenSSL development library and a C linker.
The cross-target tests inspect macOS and Windows object files without running them.
