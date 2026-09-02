# Native toolchain capsule V48

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V48`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v47.md`

Parent SHA-256: `22eda4b42d2ead376cf0d5400c41599913f494ccef9bdbb0d6bf77f70c86bb81`

## Reproduced counterexample

The single Product V156 `HOST_I` capture used Native V47. It accepted the
first exact Wayland protocols 1.49 archive redirect from the frozen release
URL to the exact project 2891 upload path. The upload path then returned one
second exact `302` redirect to the exact `fsn1.your-objectstorage.com` object
path. Native V47 listed one redirect and rejected the second redirect fail
closed.

The capture attempt ID is
`9e0c57eeefaeb0ec34bd9e2673deb30edcf532603931aad6bf479ac8a8fe3daf`.
The capability receipt is consumed. No V156 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v47/failed-attempts/HOST_I-V156-9e0c57ee-failure.json`
with SHA-256
`7b894864090df7319d8562e25eabb81b3ec497ee13641bb00f9a9680d0168bdf`.

## Diagnosis

Recipe V33 has one redirect for `SL-WAYLAND-PROTOCOLS-1_49`. The sealed V156
failure proves one exact second redirect. Its source host, destination host,
status, source path, and destination path are present. The destination has no
user information, query, or fragment. The signature row was not involved.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v47/diagnostics/wayland-protocols-second-release-redirect-v157.v1.json`
with SHA-256
`a11cb3c67e27e4b6cf6f4ca3fd587d2113098f353a4bfed44176f064adbd616c`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V48 creates recipe V34 from recipe V33 and command registry V33 from registry
V32. It adds the exact observed second `302` redirect only to the
`SL-WAYLAND-PROTOCOLS-1_49` archive row. The terminal host becomes
`fsn1.your-objectstorage.com`. The terminal path becomes the exact observed
object-storage path.

V48 changes no other source row, expected byte count, expected digest,
authentication object, authentication mode, derivation rule, executable
topology, or payload validation. The 150612-byte archive still must match its
frozen SHA-256 and pass detached OpenPGP verification. The signature row stays
unchanged.

The active V48 and historical V47 and V46 decisions retain the exact
`application/pgp-signature` rule for the exact Wayland signature tuple.
Historical V45 and all earlier decisions retain their older rule. Other
redirects, paths, hosts, statuses, queries, fragments, and user information
remain fail closed.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v34.json
recipe_file_sha256=b64e05e6a4f473bca770f4a31df32ae0466b35467224e2206e863467f0a0299b
recipe_id=4f8080f1fb103258debc15c1322d9d8579075725fc0bbcd5c457ba379ee9fa29
registry_path=docs/release/v1_0/native-command-source-registry.v33.json
registry_file_sha256=b8c51aff4e255841460c429da5d49837baf7cacf63bbaa305b720891e387061c
registry_id=a8951a6ef06a6deb0ff67e984b19211e38f6a62f7bbb045c11a60525bb6b8abe
capture_command_row_id=2537f14fd5673f9c087ff8204e8dec97d52dd3fabb1c764f2babca19b5fb490d
verifier_command_row_id=512d682029656065f3c7cab7ee7081355ea8afe372752d308e3cfa853cdd9994
destination_set_sha256=cc05e335e38430cb412ce21833e6b704420d2f4e304ce93123da3f1f009b2108
intel_output=reports/v1_0/provenance/native-toolchain-v48/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v48/source-amd
```

## Invalidation and recovery

V48 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All thirty-nine consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V157 authority must issue one fresh non-fixture `HOST_I`
receipt bound to the V48 recipe, registry, destination set, isolation proofs,
and single-DNS-resolution rule. It permits one capture only.

V48 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
