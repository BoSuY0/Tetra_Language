# Tetra v1 Native Toolchain Capsule V34

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V34`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v33.md`

Parent SHA-256: `d5c60a7346953008f0442317ec482aaa8bef7b9a1100f6c5db19f39de4745fa5`

## Reproduced counterexample

The V140 HOST_I authority issued and independently verified one fresh,
non-fixture, single-attempt receipt for the V33 recipe. The authorized capture
ran once. The receipt is consumed and cannot be reused.

The capture failed before TLS or HTTP while it connected to
`193.219.28.2:443` for the GCC 16.1.0 source at
`https://sunsite.icm.edu.pl/pub/gnu/gcc/gcc-16.1.0/gcc-16.1.0.tar.xz`.
The direct exit status was 1. The HTTP response set and CAS remained empty. No
retry ran.

The failed-attempt record is
`reports/v1_0/provenance/native-toolchain-v33/failed-attempts/HOST_I-V140-799d828f-failure.json`
with SHA-256
`9d66ae2dca6677f3ba8dff8ea9dba86ed9651c044e8a55615a3ddf93abf1903f`.
The preserved external evidence manifest has SHA-256
`7271c722bbd72ead43690cf22cc808176be9d8438cb6f1695dce52bf481da593`.

## Independent diagnosis

The observed failure is a TCP connect timeout. It is not a TLS, HTTP,
signature, digest, payload-size, or recipe-identity rejection. The V139
attempt had reached the later Rust source through the same GNU mirror. The
V140 attempt could not establish the first GNU TCP connection. This change in
reachability supports an endpoint-specific or upstream TCP/443 path failure.
The exact actor that dropped the traffic remains unknown.

No local network probe or second capture ran after the V140 receipt was
consumed. Report-only web research found `https://mirror.kumi.systems/gnu/` on
the GNU mirror list and found a directory entry for GCC 16.1.0. This research
does not qualify the mirror and does not promote release evidence.

The diagnostic is
`reports/v1_0/provenance/native-toolchain-v33/diagnostics/gnu-secondary-mirror-recovery-v141.v1.json`
with SHA-256
`738a91751171ce0d5308bc958389806b146e05cf42d5a51d2cdb40b4af10f102`.

## Selected repair

V34 creates recipe V20 from recipe V19 and command registry V19 from
registry V18. It moves exactly five GNU literal rows and all authentication
objects attached to those rows from
`https://sunsite.icm.edu.pl/pub/gnu/` to
`https://mirror.kumi.systems/gnu/`:

- `SL-GCC-16_1`
- `SL-BINUTILS-2_46_1`
- `SL-GMP-6_3`
- `SL-MPFR-4_2_2`
- `SL-MPC-1_3_1`

Expected byte counts, SHA-256 digests, authentication modes, signatures,
signer fingerprints, derivation rules, executable topology rows, lane rows,
test rows, HTTP headers, TLS policy, and terminal acceptance rules do not
change. All non-GNU source rows remain byte-for-byte equal to V33.

Only command-registry rows 2 and 14 move from recipe V19 to recipe V20. The
producer and pair verifier select V20 as active and retain V19 through V4 as
historical replay authorities.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v20.json
recipe_file_sha256=933955411c6a964fbdf1318c897e4a857a0cbe8ef29751c41b638f823d944f7e
recipe_id=ec165e21038ec1ec5d7a92fd94fd496da98697e6b8c7b5825ca3e7a49c1e7155
registry_path=docs/release/v1_0/native-command-source-registry.v19.json
registry_file_sha256=1469c6c3595f9b9a8510a10b2178f430c48944c2c0b8917f930930e8811152b8
registry_id=ae84bb00d562303c45d5f41dabe52837f89aedf8eb7a994c3c46ce8b673ace61
capture_command_row_id=b4fac2adfb49eb86c3c1abb8c3a3fe9bef555e99032d78b595f1703db85f2af4
verifier_command_row_id=0662ac3755379029d0a115097365ce10b80ccd1ab892491d3f6721bd08427f19
destination_set_sha256=cb78c1c8d4ab5fc3e8fcbe1494e8b964ff58e1b28e96712fa5665fc790a66253
intel_output=reports/v1_0/provenance/native-toolchain-v34/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v34/source-amd
```

## Invalidation and recovery

V34 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All twenty-two predecessor HOST_I receipts and the V140 receipt are consumed.
A separate successor authority must issue one fresh HOST_I receipt that binds
the V34 recipe, registry, destination set, network policy,
credential-absence proof, repository-absence proof, and
single-DNS-resolution rule. Only one future Intel capture can use that fresh
receipt. Any failure must remain fail-closed. AMD work must not start until
Intel succeeds.

V34 does not supply a site receipt, successful source capture, pair
verification, source lock, compiler build, host qualification, equality,
release, publication, credential, signature, or legal evidence. No external
publication is authorized.
