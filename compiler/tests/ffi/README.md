# C interop tests

These tests use the public compiler API. They emit native objects and
libraries, link C and Tetra code, and execute ABI probes on Linux x64.
The COFF and Mach-O tests also check section, symbol, and relocation data.
Runtime tests skip when their host, C compiler, or required library is absent.
