# Native toolchain capsule V51

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V51`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v50.md`

Parent SHA-256: `c3053ec8853480f4781da475175db8f5b2d9a2f1ffefa312c0efba7e0bbf42d6`

## Reproduced counterexample

The single Product V159 `HOST_I` capture used Native V50. It passed the exact
Wayland protocols archive authority and the exact first protocols signature
redirect. The exact project 2891 signature upload then returned one exact
second `302` redirect to the exact object-storage path. Native V50 listed only
the first signature redirect and rejected the second redirect fail closed.

The capture attempt ID is
`d3216df68eb15aa2886c5be05bbf39b3b0068486ee4537c549ba77d3bd2bcd1f`.
The capability receipt is consumed. No V159 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v50/failed-attempts/HOST_I-V159-d3216df6-failure.json`
with SHA-256
`071b7c4719f099ab337881bc47bff0492ea2b9d5efb01b23766f6f10571acf23`.

## Diagnosis

Recipe V36 binds the exact protocols signature origin, release path, size,
digest, signer fingerprint, and OpenPGP profile. Native V50 binds the first
signature redirect. The sealed V159 failure proves one exact second redirect
for that object. Its source host, destination host, status, source path, and
destination path are present. The destination has no user information, query,
or fragment.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v50/diagnostics/wayland-protocols-signature-second-redirect-v160.v1.json`
with SHA-256
`27e7872519e03a003af03b5cb2591a8709d4643f91eafa5085ef2697a77ce438`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V51 creates recipe V37 from recipe V36 and command registry V36 from registry
V35. Every source row, archive redirect row, payload identity, and executable
topology stays unchanged. Only the active V51 download authority adds the
observed second `302` redirect for `SIG-WAYLAND-PROTOCOLS-1_49`. It requires
the exact project 2891 signature upload source and exact object-storage
destination.

V51 preserves the exact first signature redirect. It does not infer or accept
a third protocols signature redirect. It rejects another source ID, object
ID, kind, origin, path, size, digest, host, status, destination path, query,
user information, or fragment. Historical V50 keeps only the exact first
redirect. The signature still must contain exactly 566 bytes, match its frozen
SHA-256, bind the frozen signer fingerprint, and verify the frozen 150612-byte
protocols archive under the unchanged OpenPGP profile.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v37.json
recipe_file_sha256=f9c7dfa11b41c6f46a159d59b49f993b115abf6ea38486f56af789821d32747c
recipe_id=6fce5334445624d2170245e1c128ba65fd17aa957e34de51689d8df0ad6f11a8
registry_path=docs/release/v1_0/native-command-source-registry.v36.json
registry_file_sha256=6065344f7f98c62cd3533f97c080f0233a019c45b056e87c094ffa9a31232e80
registry_id=fb10b6e7a15673dfd874f4c254ecd47ef028a46b1335bc3eaeb8288141155c23
capture_command_row_id=cf323a0f1319bfb24c96b23e09fb2cbee58b5ab7ebf153ce8ff6bc3c64828dbe
verifier_command_row_id=0553b69c65d9c3189d385697c444d91a980c9b90d79bc5b870aeb6ed2d62ff6d
destination_set_sha256=a12462450bbb593fbd5d93933e94dd6ffad54ad5660c8b8d1c3d7d2fe55ceebe
intel_output=reports/v1_0/provenance/native-toolchain-v51/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v51/source-amd
```

## Invalidation and recovery

V51 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All forty-two consumed `HOST_I` receipt attempts remain forbidden. A separate
Product V160 authority must issue one fresh non-fixture `HOST_I` receipt bound
to the V51 recipe, registry, destination set, isolation proofs, and
single-DNS-resolution rule. It permits one capture only.

V51 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
