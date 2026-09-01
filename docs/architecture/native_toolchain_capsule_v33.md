# Tetra v1 Native Toolchain Capsule V33

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V33`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v32.md`

Parent SHA-256: `7ee3c018aaadbb5eb5801374b72218b832c39769e95840d2b5a991e16ff1040b`

## Reproduced counterexample

The V136, V137, and V138 HOST_I attempts used separate capability receipts.
Each receipt is consumed. Each capture failed before TLS with the same exact
TCP connect timeout to `209.51.188.20:443` for the GCC 16.1.0 source at
`ftp.gnu.org`. Each HTTP response set and CAS remained empty. No attempt can
be reused or retried.

The V138 failed-attempt record is
`reports/v1_0/provenance/native-toolchain-v32/failed-attempts/HOST_I-V138-69c6ed4c-failure.json`
with SHA-256
`677c766c1daa26246d7856b467fa51a315f603697a3091fdf391f489b6769010`.

## Independent diagnosis

A bounded report-only check found a working IPv4 default route, DNS for
`ftp.gnu.org`, local gateway reachability, and ICMP reachability to its sole
IPv4 answer. No proxy, VPN route, or usable global IPv6 route was present.
An HTTPS probe pinned to the recipe endpoint timed out during TCP connect
after 10.002 seconds. It did not complete TLS or HTTP.

The producer sorts IPv4 before IPv6 and dials only the first answer once.
Because the authority has one IPv4 address and this host has no usable IPv6
route, the current authority has no safe address fallback. The exact remote
or intermediate actor that drops TCP remains unknown. The supported failure
layer is the endpoint-specific or upstream TCP/443 path or policy, not a
recipe identity, signature, digest, or payload-size check.

A fresh authority that only retries V32 is not justified. Three consecutive
no-behavior-change attempts already failed at the same layer.

The GNU mirror list names `https://sunsite.icm.edu.pl/pub/gnu/` as a GNU
mirror. A bounded TLS 1.3 HEAD probe to the exact GCC 16.1.0 mirror path
returned HTTP 200 without a redirect. A sequential GMP mirror probe also
returned HTTP 200. The diagnosis is
`reports/v1_0/provenance/native-toolchain-v32/diagnostics/gnu-mirror-recovery-v139.v1.json`
with SHA-256
`778fabe84e92dde13187ab4bbb2dd8eb7dd887ba6702c2c1bca19dff5fe1f471`.
It is repair diagnosis only. It is not qualification or promotion evidence.

## Selected repair

V33 creates recipe V19 from recipe V18 and command registry V18 from
registry V17. It moves exactly five GNU literal rows and all authentication
objects attached to those rows from `https://ftp.gnu.org/gnu/` to
`https://sunsite.icm.edu.pl/pub/gnu/`:

- `SL-GCC-16_1`
- `SL-BINUTILS-2_46_1`
- `SL-GMP-6_3`
- `SL-MPFR-4_2_2`
- `SL-MPC-1_3_1`

Expected byte counts, SHA-256 digests, authentication modes, signatures,
signer fingerprints, derivation rules, executable topology rows, lane rows,
test rows, HTTP headers, TLS policy, and terminal acceptance rules do not
change. All non-GNU source rows remain byte-for-byte equal to V32.

Only command-registry rows 2 and 14 move from recipe V18 to recipe V19.
The producer and pair verifier select V19 as active and retain V18 through V4
as historical replay authorities.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v19.json
recipe_file_sha256=ca9fa224e37f24352b6228ee3f04f050a4ea2e98bbea636ea0a82beb9874ef6f
recipe_id=6a08c489183bfbf73754a80d5f5cb415078611aaf9ae6281dac9a4835b543930
registry_path=docs/release/v1_0/native-command-source-registry.v18.json
registry_file_sha256=c6615daa3a42f21958fb398cedb05254234aa947581ff8e6d6f2d1e3a38c77f0
registry_id=014d58aabb617ae62ffe375c642702352e7f489ee442786a067942934c13db60
capture_command_row_id=e6878995da3950409586e6ef1101555379fb3870eb597af9a34642534cf7783c
verifier_command_row_id=0c472cb687118af08403c76289269d286ed5d74f2cc5519d5eeb4914997e6902
destination_set_sha256=8df992410d371b455fca1601260c010fd7cb9d267ae082a82cd77570eb393417
intel_output=reports/v1_0/provenance/native-toolchain-v33/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v33/source-amd
```

## Invalidation and recovery

V33 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All twenty-one consumed HOST_I receipt attempts remain forbidden. A separate
V139 authority generation must issue one fresh HOST_I receipt that binds the
V33 recipe, registry, destination set, network policy, credential-absence
proof, repository-absence proof, and single-DNS-resolution rule. Exactly one
V139 Intel capture is permitted. Any failure remains fail-closed and consumes
that receipt. AMD work must not start until Intel succeeds.

V33 does not supply a site receipt, successful source capture, pair
verification, source lock, compiler build, host qualification, equality,
release, publication, credential, signature, or legal evidence. No external
publication is authorized.
