# Native toolchain capsule V47

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V47`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v46.md`

Parent SHA-256: `05961d2002ac19cc879ae4fb100cc2474bdb0d37d2840a0493548adb3b4e3f2e`

## Reproduced counterexample

The single Product V155 `HOST_I` capture used Native V46. It passed the exact
Wayland detached-signature response content-type repair. It then reached the
Wayland protocols 1.49 archive release URL. Recipe V32 listed no redirect for
that source. The server returned one exact `302` redirect from the frozen
release URL to the same GitLab host and exact project 2891 upload path. Native
V46 rejected the unlisted redirect fail closed.

The capture attempt ID is
`31c3bafef31d9f2d33dcc79a36f455bd9ed9ab4417df7b475f45788a01caf5ef`.
The capability receipt is consumed. No V155 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v46/failed-attempts/HOST_I-V155-31c3bafe-failure.json`
with SHA-256
`2a9fd22c5c5d5eb77e30dd1a18279e0b58ee46d78d2574abfd06f036e8d89c28`.

## Diagnosis

Recipe V32 has `redirect_count=0` for `SL-WAYLAND-PROTOCOLS-1_49`. The sealed
V155 failure proves one exact redirect. Its source host, destination host,
status, source path, and destination path are present. The destination has no
user information, query, or fragment. No signature redirect was observed or
inferred.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v46/diagnostics/wayland-protocols-release-redirect-v156.v1.json`
with SHA-256
`44aff589d30e5066a65b391114132f0557f30e1474acb013e63a3552711eed8b`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V47 creates recipe V33 from recipe V32 and command registry V32 from registry
V31. It adds one exact listed `302` redirect only to the
`SL-WAYLAND-PROTOCOLS-1_49` archive row. The terminal host remains
`gitlab.freedesktop.org`. The terminal path becomes the exact observed project
2891 upload path.

V47 changes no other source row, expected byte count, expected digest,
authentication object, authentication mode, derivation rule, executable
topology, or payload validation. The 150612-byte archive still must match its
frozen SHA-256 and pass detached OpenPGP verification. The signature row stays
unchanged because no signature redirect was observed.

The active V47 and historical V46 decisions retain the exact
`application/pgp-signature` rule for the exact Wayland signature tuple.
Historical V45 and all earlier decisions retain their older rule. Other
redirects, paths, hosts, statuses, queries, fragments, and user information
remain fail closed.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v33.json
recipe_file_sha256=0e6c6a173d87e18c3bf3f0ec16516bbeaa2da406a2030682b57464436480aa57
recipe_id=a083ae4d75c9dccdba1b598891f547f61fa4164a61e8f3faae32e4d64947a575
registry_path=docs/release/v1_0/native-command-source-registry.v32.json
registry_file_sha256=a94f0ded7a71cfc00423ae2d868f8aba5ecd69dbecdbe1de3a3c8e0ea932c1f5
registry_id=1bace7214a1fabe189a6f91563014cfbd639e3714e7e80a3200ce5415918aac2
capture_command_row_id=d436c57f99a9de51a45c92149f5a7e74328bb1efdbe77be45105f40939f75fd9
verifier_command_row_id=96b0705d36a016f0a5d1a1114fa71a65d620ef0b09fcbfd39048fa54aba2ff6f
destination_set_sha256=a5938c3af7d6534ed5680ad75b83548815e34dbcf2097cc6fc1d769f97a04322
intel_output=reports/v1_0/provenance/native-toolchain-v47/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v47/source-amd
```

## Invalidation and recovery

V47 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All thirty-eight consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V156 authority must issue one fresh non-fixture `HOST_I`
receipt bound to the V47 recipe, registry, destination set, isolation proofs,
and single-DNS-resolution rule. It permits one capture only.

V47 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
