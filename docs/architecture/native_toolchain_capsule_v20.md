# Tetra v1 Native Toolchain Capsule V20

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V20`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v19.md`

Parent SHA-256: `47cbcc1856a5006782e0e6890136be466b39c107ccc7193e2d2a64bffe9b9427`

## Reproduced counterexample

The first V121 HOST_I source-capture attempt used the V19 producer and reached
the network once. It failed with
`SOURCE_SIGNATURE_INVALID: WebPKI VCS identity missing: peeled_commit`. The
capture attempt ID is
`54976a0f2d2672fa99467f667759116cdf43925ef00100fa987509f715bfbbdf`.
The capability receipt is consumed. No retry is permitted.

The V18 live-bootstrap source row selects commit
`9a268c4c39cae952b268bc86da342be2175f03d4` in `vcs_ref`, but its
`peeled_commit` and `tree` fields are empty. The WebPKI plus VCS authentication
profile correctly rejects that incomplete identity before it can authenticate
the source. The response-set and CAS outputs remained empty.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v18/failed-attempts/HOST_I-V121-54976a0f-failure.json`
with SHA-256
`57a3a567d243c8aa79544e7754d401783ce35b7a54da2655b734be9a6f109221`.

## Frozen VCS authority

The original native-toolchain authority already binds the live-bootstrap
commit and tree in
`docs/architecture/native_toolchain_capsule_v2.md`, whose SHA-256 is
`bd485101c9673a6229ece2d5ab0fedacdd0d49406639996b65b5b5f6248c1321`:

```text
commit=9a268c4c39cae952b268bc86da342be2175f03d4
tree=a1cdd49e41776ce150b790fe18f93c7611a142ae
```

V20 uses these existing exact values. It does not infer a new ref, commit, or
tree from the network.

## Selected repair

V20 preserves every V18, V19, and failed-attempt byte. It creates recipe V6
from recipe V5 and command registry V5 from registry V4. The live-bootstrap
row sets `peeled_commit` to the exact selected commit and sets `tree` to the
exact frozen tree. The row, acquisition plan, registry, and recipe identities
are rebound in their successor domains. The producer accepts this tag-free VCS
form only when the authentication mode is
`WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS`, the ref equals the peeled commit, and the
peeled commit and tree are complete 40-digit hexadecimal identities.

Only command-registry rows 2 and 14 move from the recipe V5 schema role to the
recipe V6 schema role. All other command rows and executable topology remain
unchanged. The source URLs, expected sizes, expected SHA-256 values, redirect
rules, network policy, trust roots, and capture isolation rules remain
unchanged.

The repair is fail-closed:

- the producer accepts recipe V6 only under the V20 decision, registry V5,
  capture row, plan generation, and executable topology identities;
- the pair verifier accepts V6 only under the V20 verifier row and executable
  topology identities;
- the WebPKI VCS profile still requires the repository, ref, peeled commit,
  and tree;
- no retry, proxy, credential, repository mount, ambient trust root, or
  inferred VCS value is added.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v6.json
recipe_file_sha256=a1c3f1dd8b267e020e884dc0ac5c763fba4160252cdc72461e1751c93c508c83
recipe_id=706dbb7013dc21e01ef36f801b244c79f650661416a53853ab0b0023a5c8b0ca
registry_path=docs/release/v1_0/native-command-source-registry.v5.json
registry_file_sha256=d717d6ac33b9d70b6e0b6e088bd08f4e39f0900a2eda5d85ee9d04cf84cb5bc3
registry_id=89a7f7776d18c08a77c80237eb97d6150a107f5af2a7213f54eda590998c8208
capture_command_row_id=8cbda0f07447fac7b32ef2349c0eb0ddbe88667540a60836feca8740b8bec759
verifier_command_row_id=f34d9170bf7956b53a3d47821aae7b54deaca66ecf7bfb3cf8f96b0ce07aa72c
destination_set_sha256=c284137bd62b9fbe8ccbb64beb29905309d20fde0dbea0a032f0410c3d8e161e
intel_output=reports/v1_0/provenance/native-toolchain-v20/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v20/source-amd
```

## Invalidation and recovery

V20 invalidates V1-000A evidence and every descendant that depends on the
source lock. It does not invalidate unrelated implementation or any preserved
predecessor authority.

The consumed HOST_I receipt attempts remain forbidden:

- `HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e`;
- `HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809`;
- `HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f`;
- `HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb`.

A separate authority must issue a fresh current HOST_I receipt that binds the
V20 recipe, registry, destination set, network policy, credential-absence
proof, repository-absence proof, and single-DNS-resolution rule. HOST_A
requires its own independent receipt and attempt.

V20 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
