# Tetra v1 Native Toolchain Capsule V19

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V19`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v18.md`

Parent SHA-256: `5e87a16b995711c950bb8371ce2679c941f7e02e3cfc7187bef23786cb601af8`

## Reproduced counterexample

The first V120 HOST_I source-capture attempt used the corrected V18 recipe and
reached the network once. It failed with
`SOURCE_ARTIFACT_DIGEST_MISMATCH: source archive stage identity mismatch`.
The capture attempt ID is
`4d43d1dec1bb1522c6b53a1cd29538325b974b6a22fd2098454a043fedaf13f8`.
The capability receipt is consumed. No retry is permitted.

The V18 Debian source row authenticates its source archive through a
`SOURCE_INDEX` authentication object. That object has the same expected
SHA-256 as the source archive. The producer downloaded and authenticated the
correct bytes, but recorded their staging role as `SOURCE_INDEX`. Digest
deduplication then correctly skipped a second download. The final source-stage
check required the role `SOURCE_ARCHIVE` and rejected the already verified
bytes. The response-set and CAS outputs remained empty because the child
failed before it could publish them.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v18/failed-attempts/HOST_I-V120-4d43d1de-failure.json`
with SHA-256
`c42ba0bdb1e4e7e17c55213688f7eea3cdff3314f4676a69c17f18d064daab31`.

## Selected repair

V19 preserves every V18 and V120 authority byte. It does not change recipe V5,
command registry V4, the destination set, any URL, any expected size or
digest, or any network rule.

The producer now normalizes an authentication-object stage to
`SOURCE_ARCHIVE` only when its verified digest equals the enclosing source
row's exact `expected_sha256`. An authentication object with any other digest
retains its recipe-defined role. Authentication still uses the immutable
recipe object's declared kind. Thus one verified object can satisfy both the
authentication dependency and source-archive staging obligations without a
second request or weaker validation.

The repair is fail-closed:

- digest equality is exact and occurs after successful download verification;
- unrelated authentication objects keep their original role;
- the final source-stage check still requires `SOURCE_ARCHIVE`, exact size,
  and exact SHA-256;
- no retry, inferred URL, proxy, credential, repository mount, or ambient
  trust root is added.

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

## Invalidation and recovery

V19 invalidates V1-000A evidence and every descendant that depends on the
source lock. It does not invalidate the V18 recipe, registry, destination set,
or unrelated implementation.

The consumed V118, V119, and V120 HOST_I receipts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V19 producer
authority, unchanged V18 recipe and registry identities, destination set,
network policy, credential-absence proof, repository-absence proof, and
single-DNS-resolution rule. HOST_A requires its own independent receipt and
attempt.

V19 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
