# Native toolchain capsule V43

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V43`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v42.md`

Parent SHA-256: `af792fb6711b77b8051604a529f64192f22bacde16d8ef5fd7923366693c9bb8`

## Reproduced counterexample

The single Product V151 `HOST_I` capture used Native V42. It accepted the
first detached-signature redirect, then rejected redirect ordinal 1 for
`SIG-WAYLAND-1_25` with `SOURCE_SIGNATURE_INVALID`. The exact first GitLab
upload path returned status 302 and this sanitized destination:

```text
https://fsn1.your-objectstorage.com/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig
```

V42 supplied one redirect row and treated the GitLab upload path as terminal.
The capture attempt ID is
`ed51a74f01d2c59df920900a7b5d7191dee7f741b411bcaf4ae962ea80e9db6d`.
The capability receipt is consumed. No V151 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v42/failed-attempts/HOST_I-V151-ed51a74f-failure.json`
with SHA-256
`f19b93ac70f2d0bfffb96adb642b5e202fd7167ba0b6b64e395c125f317d15f2`.

## Diagnosis

The recipe already freezes the signature origin, path, size, SHA-256, signer,
and OpenPGP verification mode. The producer stopped after the first exact
redirect. Thus, it rejected the second 302 before it read the signature. No
new network read was needed for this diagnosis.

The diagnosis is
`reports/v1_0/provenance/native-toolchain-v42/diagnostics/wayland-signature-second-redirect-v152.v1.json`
with SHA-256
`0e1aab626122eb59786d148cafdbdc95456f498ebd2d8fab8612ac0c7867dd09`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V43 creates recipe V29 from recipe V28 and command registry V28 from registry
V27. It changes no source row, locator, archive redirect tuple, expected byte
count, expected digest, authentication object, authentication mode, derivation
rule, or executable topology.

The producer adds one second redirect binding. It applies only to the active
V43 decision, source `SL-WAYLAND-1_25`, object `SIG-WAYLAND-1_25`, and the
exact frozen signature origin, path, kind, size, and SHA-256. It permits the
exact first 302 to the GitLab upload path and one exact second 302 to the
observed object-storage path. The generic redirect validator rejects a query,
user information, a fragment, another status, host, path, object, source, or
redirect count. The terminal response must use the exact object-storage host
and path. The 566-byte signature still must match its frozen SHA-256 and pass
the existing OpenPGP verification.

Native V42 remains historical and retains its exact one-redirect behavior.
Only command-registry rows 2 and 14 move from recipe V28 to recipe V29. The
new identities prevent a V42 producer or consumed V151 receipt from being
accepted as V43 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v29.json
recipe_file_sha256=e8764a31c525344f113a95ad375dcff319fadc0828e5f2479b5eb5023f635651
recipe_id=a69aae2e25d3c60e7b3b3eab13fade4b835aa4c604a4c5138c2843c479b59b31
registry_path=docs/release/v1_0/native-command-source-registry.v28.json
registry_file_sha256=107fc6323420b7ce07ba53aa8099d1f9e7f406124b32e2d913d4bc7b3cbd70c4
registry_id=bb77dd1d9ea4f8d65df877fd53489febf82150e2f3281682c4e0fd96342eb7ea
capture_command_row_id=eae6576b0229d904f36bedfa6071894933cd98b33367effc8f9eba8110a995c1
verifier_command_row_id=5c91d99b69a3ba8a8c0d4d898c4f244ab4c4657bb7a482453a254762901ee9cb
destination_set_sha256=990f6cb9ffffa2625f77a68dab3e82110e02ba1e85c77e94cd92ce3687fee029
intel_output=reports/v1_0/provenance/native-toolchain-v43/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v43/source-amd
```

## Invalidation and recovery

V43 invalidates V1-000A evidence and every source-lock descendant. It
preserves unrelated implementation and immutable predecessor authority.

All thirty-four consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V152 authority must issue one fresh non-fixture `HOST_I`
receipt bound to the V43 recipe, registry, destination set, isolation proofs,
and single-DNS-resolution rule. It permits one capture only.

V43 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
