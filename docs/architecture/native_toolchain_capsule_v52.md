# Native toolchain capsule V52

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V52`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v51.md`

Parent SHA-256: `e98ff67d182010403303b886741f1f1104e845386639069df93a7c96db963e73`

## Reproduced counterexample

The single Product V160 `HOST_I` capture used Native V51. It passed the exact
Wayland protocols archive authority and both exact protocols detached-signature
redirects. The second signature redirect had the frozen source, destination,
status, pair count, key count, and key-set SHA-256. Its destination query was
present. Native V51 classified the query as `OTHER` and rejected it fail closed.

The capture attempt ID is
`acb8ac37eef3286a583faecd18fff54ef83c0c1e03a8cacc9f892971e7180f4f`.
The capability receipt is consumed. No V160 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v51/failed-attempts/HOST_I-V160-acb8ac37-failure.json`
with SHA-256
`56fc1348854427dc94b3d39ace165387d0131ff228ff5846e6231fbc9236696d`.

## Diagnosis

Native V51 binds both exact protocols signature redirects. It does not accept a
query on the second redirect. The failure records the exact eight-pair,
eight-key query shape and known strict key-set SHA-256. It does not record query
values or the sanitized value-component profiles. Query values were not recorded.
Therefore, an acceptance change would guess at the response content disposition
or content type.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v51/diagnostics/wayland-protocols-signature-response-profile-v161.v1.json`
with SHA-256
`5edbfe04b74b2b32e7d6d7d9dd6073c65df1cf40a50f38e79056eaf8bb24fe9f`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V52 creates recipe V38 from recipe V37 and command registry V37 from registry
V36. It changes no source row, locator, redirect tuple, expected byte count,
expected digest, authentication object, authentication mode, derivation rule,
executable topology, or redirect acceptance.

For only the exact `SL-WAYLAND-PROTOCOLS-1_49` detached-signature second
redirect, a listed-redirect mismatch now emits four sanitized component
profiles:

- exact eight-key set: Boolean;
- base AWS SigV4 fields: `VALID`, `INVALID`, or `MALFORMED`;
- response content disposition: a bounded enum;
- response content type: a bounded enum.

The diagnostic never emits raw query values. It does not emit the credential,
date, expiry, signature, unknown filename, or unknown content type. It can name
only frozen public Wayland and Wayland protocols filenames. Control characters,
malformed values, other filenames, other parameters, and other media types map
to fixed labels.

Native V51 acceptance remains unchanged and historical. The 566-byte protocols
signature still must match its frozen SHA-256 and pass OpenPGP verification.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v38.json
recipe_file_sha256=ae80def04caf92e61b508ff71b21d585fcd6921bbdf2891f29b4f9156548d0c8
recipe_id=f709816d572b07eeb8134c192940e7fd3311c73b2af47202d3196d4e3f0699f9
registry_path=docs/release/v1_0/native-command-source-registry.v37.json
registry_file_sha256=7981cfb0e809a0c107c2309bdb76623c5e94414436b380216e36a13f2e3f813a
registry_id=2a887ac4b945b604a7259efcad62ace7db3536bf6af6cf0257a4e3fba954ced5
capture_command_row_id=15ce887087496c92449681d428fbe7c758f09db6ce5cd24f3ba705894af7a14e
verifier_command_row_id=d6d4e8e5b7e42e4324da1dbd0e1eae8d971bcbac3a0a7e93d2ff5eea48fb05f5
destination_set_sha256=c2fa0eee9c047551c5430338d396ed4af590537730a567201acf8f2bc430f210
intel_output=reports/v1_0/provenance/native-toolchain-v52/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v52/source-amd
```

## Invalidation and recovery

V52 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All forty-three consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V161 authority must issue one fresh non-fixture `HOST_I`
receipt bound to the V52 recipe, registry, destination set, isolation proofs,
and single-DNS-resolution rule. It permits one capture only.

V52 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
