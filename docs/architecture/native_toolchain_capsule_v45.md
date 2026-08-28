# Native toolchain capsule V45

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V45`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v44.md`

Parent SHA-256: `a3aaac7fc88196dfa80296cc615465c1cf35a02d4d5c118f368ea018bc84d91d`

## Reproduced counterexample

The single Product V153 `HOST_I` capture used Native V44. It reached the exact
second detached-signature redirect. The redirect had the frozen source,
destination, status, pair count, key count, and key-set SHA-256. Native V44
still classified the query as `OTHER` and rejected it fail closed.

This refutes the V44 hypothesis that the exact detached-signature filename and
exact `application/octet-stream` content type were sufficient. Query values
were not recorded. The capture cannot identify the nonmatching value
component.

The capture attempt ID is
`dbf84cce7fab24678c4ecfc8eae244ffe6ddca837a71964c10e634081ac547e0`.
The capability receipt is consumed. No V153 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v44/failed-attempts/HOST_I-V153-dbf84cce-failure.json`
with SHA-256
`5bd139a6c1054a63ee3e8b53abb7effd508f612768d95a47e21681776cff607f`.

## Diagnosis

V44 combines the exact key set, base AWS SigV4 fields, response content
disposition, and response content type into one Boolean result. The V153
diagnostic reports only `OTHER`. A second acceptance guess would weaken the
fail-closed boundary without evidence.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v44/diagnostics/wayland-signature-response-profile-v154.v1.json`
with SHA-256
`e61dd87f283198cff379b5f22b2412096312113d385aa2e7b2f8499daa8de9bd`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V45 creates recipe V31 from recipe V30 and command registry V30 from registry
V29. It changes no source row, locator, redirect tuple, expected byte count,
expected digest, authentication object, authentication mode, derivation rule,
executable topology, or redirect acceptance.

For only the exact `SL-WAYLAND-1_25` detached-signature second redirect, a
listed-redirect mismatch now emits four sanitized component profiles:

- exact eight-key set: Boolean;
- base AWS SigV4 fields: `VALID`, `INVALID`, or `MALFORMED`;
- response content disposition: a bounded enum;
- response content type: a bounded enum.

The diagnostic never emits raw query values. It does not emit the credential,
date, expiry, signature, filename other than the two frozen public filenames,
or an unknown content type. Control characters, malformed values, other
filenames, other parameters, and other media types map to fixed labels.

Native V44 acceptance remains unchanged and historical. The 566-byte
signature still must match its frozen SHA-256 and pass OpenPGP verification.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v31.json
recipe_file_sha256=5b7e5d3c0d715fad1ab1bbc0b142988c5610bd43d378a9baacd3473768c5ca82
recipe_id=6433e1c24d28c1f91b8ba95786a94d2d411ce6181d54eb1782f65bbc81cb2294
registry_path=docs/release/v1_0/native-command-source-registry.v30.json
registry_file_sha256=4b4855552766fb0ffb21a8761cfd10609eadbb2a8dee681c1d75c45c6215597d
registry_id=74120f9ef2457868d1eb76d52c6e806c933d03d258f1ccee1a5c7fd2c4a36a74
capture_command_row_id=37820800fbdc1ba5fa51a19bf8ee5f0ceba48d5dd15c3880ca24c504b53da64b
verifier_command_row_id=f778fa82d6a389b5ed736a98e9a39ddeca70e2d7c015d014dbe86224560752e7
destination_set_sha256=baf22e57b64cd1a32a773801f9d09e71c16c67e397fd2e32a8f4e44e0a88cf7e
intel_output=reports/v1_0/provenance/native-toolchain-v45/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v45/source-amd
```

## Invalidation and recovery

V45 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All thirty-six consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V154 authority must issue one fresh non-fixture `HOST_I`
receipt bound to the V45 recipe, registry, destination set, isolation proofs,
and single-DNS-resolution rule. It permits one capture only.

V45 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
