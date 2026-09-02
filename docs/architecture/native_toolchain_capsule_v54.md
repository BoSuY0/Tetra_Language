# Native toolchain capsule V54

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V54`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v53.md`

Parent SHA-256: `52424b97bd35e24c754d9f15421563608c1028c14cb4a2bed75a686f38749433`

## Reproduced counterexample

The single Product V162 `HOST_I` capture used Native V53. It passed the prior
Wayland protocols signature query boundary and continued until a source body
had a different byte count from its frozen recipe entry. The process failed
closed with `SOURCE_ARTIFACT_SIZE_MISMATCH`. It created an empty response set
and an empty CAS.

The diagnostic did not include the public source ID, object ID, expected byte
count, or received byte count. It did not include a URL, query, or payload.
The capture attempt ID is
`907e23ce530b3e77f351b6fa0e0695f02707dbaeb94d97ddc913e96b136c9d19`.
The capability receipt is consumed. No V162 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v53/failed-attempts/HOST_I-V162-907e23ce-failure.json`
with SHA-256
`8ec1cd35a6300966e628b4292d92022d2dfa2ffde8f5b5db8ea407fbf5453dba`.

## Diagnosis

Native V53 returned only `source artifact size mismatch` from `stageReader`.
The call already had the public recipe source ID, object ID, expected byte
count, and received byte count. The generic error discarded these bounded
facts. Therefore, the sealed failure cannot identify the stale authority row
without another diagnostic capture.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v53/diagnostics/source-artifact-size-mismatch-v163.v1.json`
with SHA-256
`b5d8380a99b9a63df559db0da88184a13f99ad099b9a91b20e38844fc3f1b294`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V54 creates recipe V40 from recipe V39 and command registry V39 from registry
V38. It changes no source row, locator, redirect tuple, expected byte count,
expected digest, authentication object, authentication mode, derivation rule,
query acceptance, payload validation, or executable topology.

V54 changes only the `stageReader` size-mismatch diagnostic. It adds the public
recipe source ID, public object ID, expected byte count, and received byte
count. It does not add the URL, query, response headers, credential, payload,
or payload fragment. Digest mismatches and every other negative stay fail
closed. Native V53 remains immutable and historical.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v40.json
recipe_file_sha256=bfeaf10377eee0c4d56b46aa9852c658ed3e90c1ce9f452b0ab7f121df75f5a4
recipe_id=73407b8d6a850d891c48d47b0add7ff6125ce6668d503ba2fcdadc01a4a08b50
registry_path=docs/release/v1_0/native-command-source-registry.v39.json
registry_file_sha256=66ca454a8c189533167d4d83a2e73e7a3b8e7026d7a5ac19d3d1c69d329c5865
registry_id=d8fc4102de4a981e0ba0d851e03408e50a0bf6511234c8e3af1d6d33a59d4ffc
capture_command_row_id=5888c247aedf09536c30a0a1f3d7f3a2808cf3fcaa92c081f504144ae5f422c9
verifier_command_row_id=da302ad791c15e6186a019596ac64c4a833867aaaeaf50d0665ca28088eeb7be
destination_set_sha256=5bdb0a09d4711f05213510610a2968fe2c69313fec9a37f99b2e109011b9adfe
intel_output=reports/v1_0/provenance/native-toolchain-v54/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v54/source-amd
```

## Invalidation and recovery

V54 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All forty-five consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V163 authority must issue one fresh non-fixture `HOST_I`
receipt bound to the V54 recipe, registry, destination set, isolation proofs,
and single-DNS-resolution rule. It permits one capture only.

V54 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
