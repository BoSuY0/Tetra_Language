# AMD host validation bundle

This directory contains exactly 11 source, test, fixture, and operator files.
It captures AMD CPUID and XCR0 evidence on an x86-64 host and writes one
private JSON report. It does not enable compiler code generation, select a
dispatch target, execute generated code, or modify the host.

## Requirements

- Linux, macOS, or Windows on an x86-64 AMD processor.
- Go from the Tetra development environment.
- A writable Tetra checkout.

The live capture accepts only the exact CPUID vendor `AuthenticAMD`. The
generic Go architecture name `amd64` is not treated as proof of an AMD CPU.

## Run on the AMD host

From this directory:

```bash
bash run.sh --out "$PWD/../../../.cache/amd-host-report.json"
```

The report is written with mode `0600`. The command refuses a symbolic-link
output and atomically replaces only a regular output file. Keep the report
private because it contains the CPU brand string and raw CPUID registers. The
generated report is outside this 11-file bundle.

## Verify before live capture

```bash
bash run.sh --test
```

The tests use the bundled synthetic Zen 4 fixture. They do not require an AMD
host.

## Report contract

Schema: `tetra.amd_host_validation.v1`.

The report records:

- raw AMD vendor bytes, family, model, stepping, and brand;
- CPUID leaves 1, 7, and `0x80000001`;
- XCR0 state needed by AVX, AVX2, and AVX-512F;
- one derived test tier: baseline, SSE4.1, AVX2, or AVX-512F;
- SHA-256 of the exact canonical snapshot.

The derived tier is test evidence only. It is not compiler authority.
