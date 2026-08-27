# Tetra v1 Native Toolchain Capsule V22

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V22`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v21.md`

Parent SHA-256: `beb8a988d075b5309373e8b36544fb2ccbf349a185369761857c5de3096b74c1`

## Reproduced counterexample

The first V123 HOST_I source-capture attempt used the V21 producer and reached
the network once. The bminor GitHub mirror rejected the pinned glibc commit
with `upload-pack: not our ref 1c9988e52540c844928c6d93ff45305adc2c24a0`.
Capture failed with `SOURCE_SIGNATURE_INVALID` before it received a response
body or wrote a CAS object. The capture attempt ID is
`3cc995ffc9f90e0473b2d1c492a0d90dd3c9c1fe8e33a52d9da8b19d56287d42`.
The capability receipt is consumed. No retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v21/failed-attempts/HOST_I-V123-3cc995ff-failure.json`
with SHA-256
`576a756ad48b3d52b99dc644348dfb8a53423188952bb94d9b12a3cf85841ae7`.

## Receipt-free repair diagnosis

The diagnostic record is
`reports/v1_0/provenance/native-toolchain-v21/diagnostics/glibc-smart-http-mirror-v124.v1.json`
with SHA-256
`17fa99e32d2a4a254ea80794c7523914a201e317b61fac162cc0a97ec12e96d0`.
It is marked `REPAIR_DIAGNOSIS_ONLY`. It is not capability, qualification, or
promotion evidence.

The diagnosis showed these results:

- Sourceware returned HTTP 429 in the preserved V122 capture.
- The bminor GitHub mirror lacks the pinned glibc 2.43 tag and commit.
- repo.or.cz exposes the tag but did not serve the pinned commit.
- the ogital-net GitHub mirror exposes the commit but not the tag.
- the Launchpad mirror exposes the tag and commit but remains an unselected
  fallback.
- `https://gitlab.com/x86-glibc/glibc.git` served the exact pinned tag object,
  tag target, commit, and tree from one smart-HTTP repository.

## Frozen glibc identity

V22 preserves the exact V21 source identity:

```text
tag_ref=refs/tags/glibc-2.43
tag_object=5d3654a1b7dccb7959df975ab26868612dbcd24e
tag_target=f762ccf84f122d1354f103a151cba8bde797d521
commit=1c9988e52540c844928c6d93ff45305adc2c24a0
tree=0fa358553eb3ed41bbebeea5ea153b53b63b75d3
archive_sha256=59cbf8ee4222ab5e0f87fe1cc27852cd881e05ac22c535c9c566bca899aa6870
archive_bytes=284293120
```

V22 does not infer any identity from the selected transport.

## Selected repair

V22 preserves every V21 and failed-attempt byte. It creates recipe V8 from
recipe V7 and command registry V7 from registry V6. It changes only the glibc
smart-HTTP transport locator and the matching authentication-object locator:

```text
old=https://github.com/bminor/glibc.git
new=https://gitlab.com/x86-glibc/glibc.git
```

The GitLab repository is transport only. The producer must fetch the exact
pinned tag object and commit, verify the exact tag target, tree, and commit
time, create the deterministic normalized archive, and match the frozen
archive byte count and SHA-256. Any missing object, redirect, different VCS
identity, different archive, HTTP failure, or extra request path fails closed.

Only command-registry rows 2 and 14 move from the recipe V7 schema role to the
recipe V8 schema role. All other source rows, derivation rules, command rows,
executable topology, expected source bytes, network policy, trust roots, and
capture isolation rules remain unchanged.

The repair is fail-closed:

- the producer accepts recipe V8 only under the V22 decision, registry V7,
  capture row, plan generation, and executable topology identities;
- the pair verifier accepts V8 only under the V22 verifier row and executable
  topology identities;
- the glibc capture still requires the pinned tag object, tag target, commit,
  tree, commit time, normalized archive SHA-256, and archive byte count;
- no redirect, retry, proxy, credential, repository mount, ambient trust root,
  alternate ref, split transport, or inferred VCS value is added.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v8.json
recipe_file_sha256=4630caae734efa1349550f973807cac4d9ebbde08624cada8c42f3375075e0dc
recipe_id=d2771200550f3d1011f737fe7fe568d7c89244884fd03d3f339a6adf4b2ba33f
registry_path=docs/release/v1_0/native-command-source-registry.v7.json
registry_file_sha256=0e46c96058c8b89a5a7fa7271315c0479dfe7ea81ae9da2ec1ce1c5a42018b00
registry_id=c51d1738a1ff8c47c09b1dadc380e48a3f73aece242799b8e6563060f42498a9
capture_command_row_id=957112cbb380597bee0203f6b258c2d2732c6862a6a305a22ed8a46e4b9d3950
verifier_command_row_id=13ed5125b850a5c7ada816ec50b11769f556299891f81dc5bd712ae3ccce8860
destination_set_sha256=dec5d658f402883fd9339fe702168f6c126a0451d36f45cea82480015181c8e5
intel_output=reports/v1_0/provenance/native-toolchain-v22/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v22/source-amd
```

## Invalidation and recovery

V22 invalidates V1-000A evidence and every descendant that depends on the
source lock. It does not invalidate unrelated implementation or preserved
predecessor authority.

All six consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V22 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. HOST_A requires its
own independent receipt and attempt.

V22 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
