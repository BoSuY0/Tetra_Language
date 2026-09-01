# Native toolchain capsule V44

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V44`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v43.md`

Parent SHA-256: `f42cfc0cb8ed927fe3b46842b3062d0d2b5c6ce90070c05de4373732bb62d9ee`

## Reproduced counterexample

The single Product V152 `HOST_I` capture used Native V43. It accepted the two
frozen detached-signature redirect tuples. It then rejected redirect ordinal 1
for `SIG-WAYLAND-1_25` with `SOURCE_SIGNATURE_INVALID` because the exact
object-storage destination carried an eight-key query classified as `OTHER`.
The query key-set SHA-256 was
`b2719c5e7363895b48a1905348bb64ce60e93e87fc3eb4ec01299cacabd6fcf9`.
This is the same key set as the strict archive AWS SigV4 response-override
profile. Query values were not recorded.

The capture attempt ID is
`c1ef04b75c14106114f4a810df822d27f2e779ae6ca868953a4a39dae7328b3e`.
The capability receipt is consumed. No V152 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v43/failed-attempts/HOST_I-V152-c1ef04b7-failure.json`
with SHA-256
`cfc7ac4ed523f694e20c1ae7152e4d2ccf2d22405571af969141621e7376e109`.

## Diagnosis

The exact source, destination, status, redirect count, query pair count, query
key count, and query key set matched the frozen signature tuple and the known
eight-key response-override shape. The active strict response-override helper
accepted only the archive filename `wayland-1.25.0.tar.xz`. The detached
signature uses `wayland-1.25.0.tar.xz.sig`. This is the narrow successor
hypothesis. Other query values remain unknown until a separately authorized
capture evaluates them.

The diagnosis is
`reports/v1_0/provenance/native-toolchain-v43/diagnostics/wayland-signature-response-overrides-v153.v1.json`
with SHA-256
`4218691c98d17ef0102343f7682828366a60584a29b8323955649b073ae3d924`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V44 creates recipe V30 from recipe V29 and command registry V29 from registry
V28. It changes no source row, locator, redirect tuple, expected byte count,
expected digest, authentication object, authentication mode, derivation rule,
or executable topology.

The producer adds one signature-specific response-override profile. It applies
only to source `SL-WAYLAND-1_25`, the exact GitLab signature upload path, the
exact object-storage signature path, status 302, and the exact expected hosts
and destination path. It requires the existing strict eight-key AWS SigV4
field set. It also requires `attachment` with no parameter or the exact
signature filename and exact `application/octet-stream` content type. Duplicate,
missing, extra, malformed, injected, archive-filename, other-filename, source,
path, host, status, user-information, and fragment mutations fail closed.

The archive response-override profile remains unchanged. The 566-byte
signature still must match its frozen SHA-256 and pass OpenPGP verification.
Native V43 remains historical with its exact two-redirect behavior.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v30.json
recipe_file_sha256=e7387afe909bc7672ad4f4c25554d03100e9608f7c343518eda2957caaa56e55
recipe_id=03f258b3c211ea60e421f79cb63ec02415425df097c137189d7f6b5e72e6fe6b
registry_path=docs/release/v1_0/native-command-source-registry.v29.json
registry_file_sha256=c7f29cf77e463fc747cd86f131c24591630be406bafc3caa6426ce033355871c
registry_id=0849067bc9b6b9dfabe0e8befe4eea3a88b48bda3e01247dc9a5cc50154710b8
capture_command_row_id=85b7affc7fd1b32d9a6106c121fd3700ca8ad128178fb9a1fd88fc33646e2081
verifier_command_row_id=fa4c6ec4ed51669a0a81f5be724b4133a472272cc7a18aaed02d8b59b95e8dfa
destination_set_sha256=0527d555cb3323f979218229985f9e9dd19f00fa88921bcdd71c1e60f1877bfb
intel_output=reports/v1_0/provenance/native-toolchain-v44/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v44/source-amd
```

## Invalidation and recovery

V44 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All thirty-five consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V153 authority must issue one fresh non-fixture `HOST_I`
receipt bound to the V44 recipe, registry, destination set, isolation proofs,
and single-DNS-resolution rule. It permits one capture only.

V44 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
