# Native toolchain capsule V49

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V49`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v48.md`

Parent SHA-256: `d90ad37cae995aeb1e82b4006d6ef52f9e3c213519b3bc2fa249ce8e6918d938`

## Reproduced counterexample

The single Product V157 `HOST_I` capture used Native V48. It accepted the two
exact listed Wayland protocols 1.49 archive redirects. The second redirect had
an eight-pair query with the exact AWS SigV4 response-override key set. Native
V48 did not define this query profile for the exact protocols object path, so
it rejected the redirect fail closed.

The capture attempt ID is
`915c006534ba121ae9bb70c2f80741ddae8326cd96415b7a7a4c851ee77e3e33`.
The capability receipt is consumed. No V157 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v48/failed-attempts/HOST_I-V157-915c0065-failure.json`
with SHA-256
`4e6bf5ba377a975adfb3cbe52c3a9bed615871c22295bf701c04079cadd74d6f`.

## Diagnosis

Recipe V34 already binds the exact source host, destination host, status,
source path, destination path, and two-redirect count. The sealed V157 failure
also proves that the destination has no user information or fragment. Its
query has eight pairs, eight unique keys, and the exact frozen AWS SigV4
response-override key-set SHA-256. Native V48 classified it as `OTHER` because
only the older Wayland archive and signature object paths had exact query
profiles.

The failure does not expose raw ephemeral query values. It does not authorize
an allowlist of those values. V49 instead validates their bounded structure,
AWS SigV4 fields, archive filename, and content type.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v48/diagnostics/wayland-protocols-signed-query-v158.v1.json`
with SHA-256
`fb68436a80ff2cb8553d14014eb96586d05eab9e50f836881bebcfc50e6ae4dc`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V49 creates recipe V35 from recipe V34 and command registry V34 from registry
V33. The source rows, redirect rows, payload identities, and executable
topology stay unchanged. Only the active V49 redirect validator accepts an
eight-key AWS SigV4 response-override query for the exact
`SL-WAYLAND-PROTOCOLS-1_49` project 2891 upload and exact object-storage path.

The profile requires exactly one non-empty value for each of these keys:
`X-Amz-Algorithm`, `X-Amz-Credential`, `X-Amz-Date`, `X-Amz-Expires`,
`X-Amz-Signature`, `X-Amz-SignedHeaders`,
`response-content-disposition`, and `response-content-type`. It requires
`AWS4-HMAC-SHA256`, signed header `host`, a bounded valid timestamp and expiry,
a lowercase 64-hex signature, and a well-formed S3 credential scope. The
content disposition must be an attachment for
`wayland-protocols-1.49.tar.xz`, or an attachment without a filename. The
content type must be `application/octet-stream` or `application/x-xz` with no
parameters.

V49 rejects duplicate, absent, empty, extra, malformed, injected, or
wrong-filename fields. It rejects another source ID, request path, destination
path, host, status, query profile, user information, or fragment. Historical
V48 remains fail closed for this profile. The 150612-byte archive still must
match its frozen SHA-256 and pass detached OpenPGP verification. The signature
row stays unchanged.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v35.json
recipe_file_sha256=f656104260c47375b51c5f846681f8d39bb362d1b38d42e1f7a5d9908f3742b9
recipe_id=3323fa577a0eb87a8ef4b5a7b6bce6694c7868d2095eacae2d4721719b42a430
registry_path=docs/release/v1_0/native-command-source-registry.v34.json
registry_file_sha256=85a3fb67d1fc603294e13d9b76ec08d2a4cf4048403c6836475045e270cee2cc
registry_id=18525b77cfc32e7655468b48e13662876e53d3f72eb9e69c02b6f677a7e5ca1c
capture_command_row_id=382e86ea22ae46d2e3cbf2e08a629ed186b02415de5dce4922be9a75f1f56b29
verifier_command_row_id=c643e85455ff20de29e710e1c173f5f0096e68aac910121da8e43a35ac965f31
destination_set_sha256=58a40b48b770c46751d7c95705bf5f74ed93cb39931b4a5dd86df43a11ca5812
intel_output=reports/v1_0/provenance/native-toolchain-v49/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v49/source-amd
```

## Invalidation and recovery

V49 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All forty consumed `HOST_I` receipt attempts remain forbidden. A separate
Product V158 authority must issue one fresh non-fixture `HOST_I` receipt bound
to the V49 recipe, registry, destination set, isolation proofs, and
single-DNS-resolution rule. It permits one capture only.

V49 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
