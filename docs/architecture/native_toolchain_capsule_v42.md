# Native toolchain capsule V42

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V42`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v41.md`

Parent SHA-256: `1e2fddae0d7e21bf59a960a607c2c95168ed71e4eddab7b17a910c20e7529dae`

## Reproduced counterexample

The single Product V150 `HOST_I` capture used Native V41. It passed the
Wayland archive redirects, then rejected redirect ordinal 0 for the detached
signature object `SIG-WAYLAND-1_25` with `SOURCE_SIGNATURE_INVALID`. The
frozen signature endpoint returned status 302 and this sanitized destination:

```text
https://gitlab.freedesktop.org/-/project/121/uploads/3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig
```

V41 supplied no redirect row or terminal identity for this authentication
object. The capture attempt ID is
`32b941c21e3bb2e2233b5debfffb7a5c79895a7e753d16838dc244cf51c2e6d9`.
The capability receipt is consumed. No V150 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v41/failed-attempts/HOST_I-V150-32b941c2-failure.json`
with SHA-256
`df091aabbbd47504377d11cbe55b6eb72cffe20609979dbc19fbe9e385263b2e`.

## Diagnosis

The recipe already freezes the signature origin, path, size, SHA-256, signer,
and OpenPGP verification mode. The producer used an empty redirect list for
this object. Thus, it rejected the first 302 before it read the signature.
No new network read was needed for the diagnosis.

The diagnosis is
`reports/v1_0/provenance/native-toolchain-v41/diagnostics/wayland-signature-redirect-v151.v1.json`
with SHA-256
`fefdee175b2822749aa9578c02774972ed5168ddf7abb23ec80e67b51a468577`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V42 creates recipe V28 from recipe V27 and command registry V27 from registry
V26. It changes no source row, locator, archive redirect tuple, expected byte
count, expected digest, authentication object, authentication mode, derivation
rule, or executable topology.

The producer adds one redirect binding. It applies only to the active V42
decision, source `SL-WAYLAND-1_25`, object `SIG-WAYLAND-1_25`, and the exact
frozen signature origin, path, kind, size, and SHA-256. It permits one exact
302 from the frozen signature URL to the exact GitLab upload path. The generic
redirect validator rejects a query, user information, a fragment, another
status, host, path, object, source, or redirect count. The terminal response
must use the exact GitLab host and path. The 566-byte signature still must
match its frozen SHA-256 and pass the existing OpenPGP verification.

Only command-registry rows 2 and 14 move from recipe V27 to recipe V28. The
new identities prevent a V41 producer or consumed V150 receipt from being
accepted as V42 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v28.json
recipe_file_sha256=d2a88cb3004bb7678b5a579ffa4c90f5a1c2324cad1e0e1f4e8f6209dd4a1421
recipe_id=c8e69265b6141ea192aad197b177bd49392b7a3f8219f0d9c1d50fe3b33df8f9
registry_path=docs/release/v1_0/native-command-source-registry.v27.json
registry_file_sha256=8cc66632dda0c99990df7148d2eb1f79a8d3cdf2ed20f5394621c6f4e7a57eb4
registry_id=b1842136c57ad3c9d05124a16b27219a751504097c3b213ac3a769c7e5dcc33e
capture_command_row_id=c719f24f17b9a8eef2d04e9be1e57ed829a3b7500cfd731299d9bb4ce031edea
verifier_command_row_id=914a7b392658a400ad1a49e435b9fecdf61582f6a608bf2aa0118d282a48eb67
destination_set_sha256=cd9f7ec268d5c95cf275025da69c16256f4e64e8222e2a5af89bad8d6313c749
intel_output=reports/v1_0/provenance/native-toolchain-v42/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v42/source-amd
```

## Invalidation and recovery

V42 invalidates V1-000A evidence and every source-lock descendant. It
preserves unrelated implementation and immutable predecessor authority.

All thirty-three consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V151 authority must issue one fresh non-fixture `HOST_I`
receipt bound to the V42 recipe, registry, destination set, isolation proofs,
and single-DNS-resolution rule. It permits one capture only.

V42 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
