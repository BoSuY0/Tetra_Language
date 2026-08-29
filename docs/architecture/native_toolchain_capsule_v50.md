# Native toolchain capsule V50

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V50`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v49.md`

Parent SHA-256: `9429af362dd7367c8d02ccacf09b28ff59a44ae6a7355de7684a2addc5f0c035`

## Reproduced counterexample

The single Product V158 `HOST_I` capture used Native V49. It passed the exact
Wayland protocols archive redirect and signed-query authority. It then reached
the frozen 566-byte detached signature object. The exact release signature URL
returned one exact `302` redirect to the exact project 2891 upload path. Native
V49 listed no redirect for this signature object and rejected it fail closed.

The capture attempt ID is
`ac01d5d4906d244a3f0f712f84cf3f673215e9ab885f18ecf63483906eaa7c3d`.
The capability receipt is consumed. No V158 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v49/failed-attempts/HOST_I-V158-ac01d5d4-failure.json`
with SHA-256
`2156c60d844078e34c76d472e5a3f043c30efe0a761591097e239c139c798f95`.

## Diagnosis

Recipe V35 binds the exact protocols signature origin, release path, size,
digest, signer fingerprint, and OpenPGP profile. The sealed V158 failure proves
one exact first redirect for that object. Its source host, destination host,
status, source path, and destination path are present. The destination has no
user information, query, or fragment.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v49/diagnostics/wayland-protocols-signature-first-redirect-v159.v1.json`
with SHA-256
`b47342458a079ad572426bfdbf464343a5e087ca99728280ce7f18b4c5e78613`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V50 creates recipe V36 from recipe V35 and command registry V35 from registry
V34. Every source row, archive redirect row, payload identity, and executable
topology stays unchanged. Only the active V50 download authority adds the
observed first `302` redirect for `SIG-WAYLAND-PROTOCOLS-1_49`. It requires the
exact release signature URL and the exact project 2891 upload destination.

V50 does not infer or accept a second protocols signature redirect. It rejects
another source ID, object ID, kind, origin, path, size, digest, host, status,
destination path, query, user information, or fragment. Historical V49 remains
fail closed for this redirect. The signature still must contain exactly 566
bytes, match its frozen SHA-256, bind the frozen signer fingerprint, and verify
the frozen 150612-byte protocols archive under the unchanged OpenPGP profile.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v36.json
recipe_file_sha256=a9e4081ecb3dad302eb0f9e8e793ce9cf0319bde9236776007240a695d04d460
recipe_id=4bdbdfd32be6adcb09595aed290ccdff633ddd445a97c3959c0e8ed90897924c
registry_path=docs/release/v1_0/native-command-source-registry.v35.json
registry_file_sha256=c413e9d234beb8fc54f832efe651bc71ab3ddcac924b6060d3dccd647780da29
registry_id=4225390969769a5d54131918bd624557decdad62dcf73142e132b1453a74f621
capture_command_row_id=79c04a69f7983f0c4ce899c5801b072bab3266b0eea5220190c619198c6fa8e0
verifier_command_row_id=45b8e00b813ced15f4baf912f774e172ce4783aabd0d23e99117ea83f1480760
destination_set_sha256=975927469d7c28333a30b60da59906a8148254cf6e1c82fc9f7c6a352595eb8f
intel_output=reports/v1_0/provenance/native-toolchain-v50/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v50/source-amd
```

## Invalidation and recovery

V50 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All forty-one consumed `HOST_I` receipt attempts remain forbidden. A separate
Product V159 authority must issue one fresh non-fixture `HOST_I` receipt bound
to the V50 recipe, registry, destination set, isolation proofs, and
single-DNS-resolution rule. It permits one capture only.

V50 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
