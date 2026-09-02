# Native toolchain capsule V38

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V38`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v37.md`

Parent SHA-256: `ffd188047ef71fe0ce5bc1ce66a132be826552dbb277bcffcd8d91f5508de104`

## Reproduced counterexample

The single Product V145 `HOST_I` capture used Native V37. Preflight passed on
`x86_64` and `GenuineIntel`. The capture reached `SL-WAYLAND-1_25`, followed
the first authorized status-302 redirect, and received a second status-302
redirect where recipe V23 permits one redirect. Native V37 emitted the exact
sanitized source and destination before it failed closed with
`SOURCE_SIGNATURE_INVALID`. It wrote no CAS object and left the HTTP response
set empty. The capture attempt ID is
`ed7ba2d165e2a603ced675f3cc1a33fc41e0fc262dbcf97ecafe67021e755898`.
The capability receipt is consumed. No V145 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v37/failed-attempts/HOST_I-V145-ed7ba2d1-failure.json`
with SHA-256
`72f1872f5c7d6a572de00ea3f128a7be9c9e553d9065e4a09aaeba90fe58f910`.

## Root cause

Recipe V23 allows only the first Wayland redirect. The V145 capture proves
that the exact GitLab upload URL then returns status 302 to an exact object
storage path. The captured source and destination had no query and no user
information. The V37 diagnostic is sufficient to justify one additional exact
redirect tuple. It does not justify a broad host, path, or redirect rule.

The repair diagnostic is
`reports/v1_0/provenance/native-toolchain-v37/diagnostics/wayland-second-exact-redirect-v146.v1.json`
with SHA-256
`160c9e66858e0df5f42272f75414567495a4609d9a936cc9e4a087d7365ffbcf`.
It is repair diagnosis only. It performs no new network read and is not capture,
qualification, or promotion evidence.

## Selected repair

V38 creates recipe V24 from recipe V23 and command registry V23 from registry
V22. It changes only `SL-WAYLAND-1_25`:

- `redirect_count` changes from 1 to 2.
- Redirect ordinal 1 requires status 302.
- The source host is `gitlab.freedesktop.org`.
- The destination host is `fsn1.your-objectstorage.com`.
- The destination path is
  `/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz`.
- The terminal host and path become that exact destination.

The source URL, bytes, digest, authentication objects, authentication mode,
derivation rules, and executable topology stay unchanged. The producer keeps
its fail-closed sanitized redirect diagnostic. Only command-registry rows 2
and 14 move from recipe role V23 to V24.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v24.json
recipe_file_sha256=892e410ae7981357801d771351f85a135915de3d6401e2dfcd47a82192fb73a8
recipe_id=54597967857b7c36f517bdd03d5d84466c4e3807ad3840edef9f8a2047bfa608
registry_path=docs/release/v1_0/native-command-source-registry.v23.json
registry_file_sha256=627847ed171603f50ecab4a1f10e2ac2b9ed8b4dd5fc18716c516601ded1225c
registry_id=43b1282129d3ba157dd4fe076e658275327d550403a2969a62b03795dc7f4bcb
capture_command_row_id=8421d3cb9cc3b90d8427e270a3791127f543e2d259fc012d9e88f4ad419a0ce5
verifier_command_row_id=825fb01059f070c6486b849d1e07ff1f0192728caa2953983aa44a2f87ed0fa3
destination_set_sha256=da1a88fb866013e00a3999550ff4cdb9549ab36b7b15de0ff60f7d8544a14e36
intel_output=reports/v1_0/provenance/native-toolchain-v38/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v38/source-amd
capture_producer_sha256=b755b9a41136a5fbb8a8e58cebd3cec704d1326ea6942968d9dec3412ee0d6d6
```

## Invalidation and recovery

V38 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All twenty-eight consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V146 authority must issue a fresh `HOST_I` receipt that binds
the V38 recipe, registry, destination set, network policy,
credential-absence proof, repository-absence proof, and single-DNS-resolution
rule. This task does not authorize that capture.

V38 does not supply a site receipt, successful source capture, pair
verification, source lock, compiler build, host qualification, equality,
release, publication, credential, signature, or legal evidence. AMD remains
blocked until Intel succeeds. No external publication is authorized.
