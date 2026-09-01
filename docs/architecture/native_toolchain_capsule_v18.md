# Tetra v1 Native Toolchain Capsule V18

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V18`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v17.md`

Parent SHA-256: `47efc5f506adfac45c022e075e5240a86014beb4d4d16c8062e869fbfa68db9e`

## Reproduced counterexample

The first post-descriptor-repair HOST_I source-capture attempt used the V119
authority and failed once with `SOURCE_SIGNATURE_INVALID: unlisted redirect`.
The failure receipt has capture attempt ID
`ed42baee6dca3d916dff6d8d43598bd75aff2cbf5ba79e4e28af6463cbbda78a`.
The capability receipt is consumed. No retry is permitted.

The V16 executable recipe requested the Debian `InRelease` archive path but
listed no redirect for that authentication object. It also used the
uncompressed `Packages` and `Sources` path names with the byte counts and
SHA-256 values of the `.xz` objects. Finally, the producer expected two
synthetic `INRELEASE` objects, while the immutable recipe contains one
`SIGNED_INDEX`, one `SOURCE_INDEX`, and one `KEYRING` object.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v16/failed-attempts/HOST_I-V119-ed42baee-failure.json`
with SHA-256
`06c4d949ef30ab7f73b748f416ba881af005469715a9581cec11e55afb010b95`.

## Selected repair

V18 preserves every V16 and V119 byte. It publishes recipe V5 and command
registry V4 as successors. Recipe V5:

- uses the three exact `.xz` Debian index paths;
- binds one HTTP 302 transition for each Debian source row;
- binds the `InRelease` HTTP 302 transition in the authenticated Debian
  derivation rule;
- binds the exact terminal host and path for all four transitions;
- retains the frozen size, SHA-256, OpenPGP threshold, keyring, and two signer
  fingerprints;
- retains direct HTTPS, no proxy, one DNS resolution per connection, no
  credential, no repository mount, and no retry.

The exact terminal paths are:

```text
/file/736a99b8b096598d48c438eb356bd074fecfbf23/InRelease
/file/3056ef668e719209f9a93014dd52c4a2e45fc400/743228b0bd99db92c91c5c133952cea0ff0c93a2b5b47a058973f3cab40d6481
/file/efe5b90ec48b9c017922c5aa4996807d0f044064/9e0b5aabb2465b3d2e7a7fe27f9913846277833f7a2826e7767acccff5b588c5
/file/b5d2189a5f7dd344fab97d8e372bbb852c7644b9/92d11a035571df011f06f28c61cb9825130ef1d92abb2f2e0525e8674dc44af8
```

The direct diagnostic observation is retained at
`reports/v1_0/provenance/native-toolchain-v18/diagnostics/debian-snapshot-redirects.v1.json`
with SHA-256
`2c884c6cc3cba579dea56efaf200ce43d8a03d15b66cac5edd5505db2dc7cc2a`.
It is repair input only. It is not qualification, capture, host, or product
evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v5.json
recipe_file_sha256=b657b7341baec5d0549e6b2379dc02d3bbbb6248882c2e91c9f8d4d981abcecf
recipe_id=f3ec2ce10a21d1e80e1ded9ca3c312f7788a2ff44a436f0d63d43ff90896c35c
registry_path=docs/release/v1_0/native-command-source-registry.v4.json
registry_file_sha256=f85c9dfb92eb2234133228d8b1f8136e855fe373b71d6adeb7baa266467cdce6
registry_id=8e64b15157270b3efcafbd865fdd8107252a581f76c29d1eb3c9a1107a53a669
capture_command_row_id=f36f33bdc971a9d0fe4db57339c4e8d6c9477095402f700d23fa31d8c9147dfb
verifier_command_row_id=a264857c44644fc91477a4f786724154e6d499bbce0b52bef8537bb18fa8f5a2
destination_set_sha256=80d2154ebca24b6ccd5e0515c6d258bc13d34b59c0c6386e81e5cd33ad6427db
intel_output=reports/v1_0/provenance/native-toolchain-v18/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v18/source-amd
```

The destination-set digest is SHA-256 over canonical JSON in domain
`tetra.native-source-acquisition-preimage.v2`. The preimage contains the V18
decision ID, recipe ID, ordered literal rows, and ordered derivation rules.

## Invalidation and recovery

V18 invalidates V1-000A evidence and every descendant that depends on the
source lock. It does not invalidate unrelated implementation.

The consumed V118 and V119 HOST_I receipts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V18 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. HOST_A requires its
own independent receipt and attempt.

V18 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
