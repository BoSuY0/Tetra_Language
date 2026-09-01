# Native toolchain capsule V37

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V37`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v36.md`

Parent SHA-256: `ecf05458998bcd20d928fee94608d8d30c3681ec66bea8c2f8cdbffb0b7efa3f`

## Reproduced counterexample

The single Product V144 `HOST_I` capture used Native V36. Preflight passed on
`x86_64` and `GenuineIntel`. The capture reached `SL-WAYLAND-1_25` and received
status 302 where recipe V22 permits zero redirects. Native V36 emitted the exact
sanitized source and destination before it failed closed with
`SOURCE_SIGNATURE_INVALID`. It wrote no CAS object and left the HTTP response
set empty. The capture attempt ID is
`15aa01477a6b5e1f623de6368a0b1278e8814821ff13f4b89d8044cb4561a715`.
The capability receipt is consumed. No V144 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v36/failed-attempts/HOST_I-V144-15aa0147-failure.json`
with SHA-256
`b255bd751d36b120ec68a4db5a63d85af6ec0c20e82def48b5278c1fa2723549`.

## Root cause

Recipe V22 says that the Wayland archive does not redirect. The V144 capture
proves that the exact archive URL now returns status 302 to an exact GitLab
upload path on the same host. The captured source and destination had no query
and no user information. The V36 diagnostic is sufficient to justify one exact
redirect tuple. It does not justify a broad host, path, or redirect rule.

The repair diagnostic is
`reports/v1_0/provenance/native-toolchain-v36/diagnostics/wayland-exact-redirect-v145.v1.json`
with SHA-256
`bec66fda73424680459b87242c97ffade248179fa98e5d9eab2e14501e7446e9`.
It is repair diagnosis only. It performs no new network read and is not capture,
qualification, or promotion evidence.

## Selected repair

V37 creates recipe V23 from recipe V22 and command registry V22 from registry
V21. It changes only `SL-WAYLAND-1_25`:

- `redirect_count` changes from 0 to 1.
- Redirect ordinal 0 requires status 302.
- The source host stays `gitlab.freedesktop.org`.
- The destination host is `gitlab.freedesktop.org`.
- The destination path is
  `/-/project/121/uploads/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz`.
- The terminal host and path become that exact destination.

The source URL, bytes, digest, authentication objects, authentication mode,
derivation rules, and executable topology stay unchanged. The producer keeps
its fail-closed sanitized redirect diagnostic. Only command-registry rows 2
and 14 move from recipe role V22 to V23.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v23.json
recipe_file_sha256=7073ea83c45c1e0104bf7bba341008baad655d6535c1afc44befb29aba9bf406
recipe_id=d18f00d9f77b231445e6e4ede2b9d9c9e9a3f587f01a2c83e5e253ddd3d7cd58
registry_path=docs/release/v1_0/native-command-source-registry.v22.json
registry_file_sha256=2b189b3a2b19892b62f03838df21e74a02e93f9ef73aaefd65d5a8ee55ad3b3a
registry_id=39e8c340b0a68835a62bd4075c8353cd05fc8b776e89e3c2abebeca18819da58
capture_command_row_id=215b4afbe2f85293e78dc2e1e283a039b356c5931f6148280a26bcbb882ea936
verifier_command_row_id=92d590f101f538b10dca324ab1dedeb676ced0dc9d8aff0c6915e0908c2565ee
destination_set_sha256=95b9d943861f4510d64cff66b1f7e1f418a15861f46569679d9faef008e2a207
intel_output=reports/v1_0/provenance/native-toolchain-v37/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v37/source-amd
```

## Invalidation and recovery

V37 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All twenty-seven consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V145 authority must issue a fresh `HOST_I` receipt that binds
the V37 recipe, registry, destination set, network policy,
credential-absence proof, repository-absence proof, and single-DNS-resolution
rule. This task does not authorize that capture.

V37 does not supply a site receipt, successful source capture, pair
verification, source lock, compiler build, host qualification, equality,
release, publication, credential, signature, or legal evidence. AMD remains
blocked until Intel succeeds. No external publication is authorized.
