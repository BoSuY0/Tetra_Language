# Tetra v1 Native Toolchain Capsule V21

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V21`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v20.md`

Parent SHA-256: `d03e45ac0137e733d6e51acc074dae98bb91c442cf32ed1708beecf3e4b6f605`

## Reproduced counterexample

The first V122 HOST_I source-capture attempt used the V20 producer and reached
the network once. The glibc smart-HTTP discovery request to
`https://sourceware.org/git/glibc.git/info/refs?service=git-upload-pack`
returned HTTP 429. Capture failed with `SOURCE_SIGNATURE_INVALID` before it
received a response body or wrote a CAS object. The capture attempt ID is
`1779bb042f1237924532cb67f16a163229d6f4d60f4a18fadbba6ff69ea45ac9`.
The capability receipt is consumed. No retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v20/failed-attempts/HOST_I-V122-1779bb04-failure.json`
with SHA-256
`e52c875a841d3d206e5654ff956e9ce707d66073cd512442f3f7a0a8ec877b78`.

## Frozen glibc identity

V20 already binds the glibc release identity independently of the transport
host:

```text
tag_ref=refs/tags/glibc-2.43
tag_object=5d3654a1b7dccb7959df975ab26868612dbcd24e
commit=1c9988e52540c844928c6d93ff45305adc2c24a0
tree=0fa358553eb3ed41bbebeea5ea153b53b63b75d3
archive_sha256=59cbf8ee4222ab5e0f87fe1cc27852cd881e05ac22c535c9c566bca899aa6870
archive_bytes=284293120
```

V21 preserves these exact values. It does not infer a tag, commit, tree, or
archive digest from the selected transport.

## Selected repair

V21 preserves every V20 and failed-attempt byte. It creates recipe V7 from
recipe V6 and command registry V6 from registry V5. It changes only the glibc
smart-HTTP transport locator and the matching authentication-object locator:

```text
old=https://sourceware.org/git/glibc.git
new=https://github.com/bminor/glibc.git
```

The GitHub repository is a transport mirror. It is not accepted by hostname
alone. The producer must fetch the exact pinned tag object and commit, verify
the exact tree and commit time, create the deterministic normalized archive,
and match the frozen archive byte count and SHA-256. Any missing object,
redirect, different VCS identity, different archive, HTTP failure, or extra
request path fails closed.

Only command-registry rows 2 and 14 move from the recipe V6 schema role to the
recipe V7 schema role. All other source rows, derivation rules, command rows,
executable topology, expected source bytes, network policy, trust roots, and
capture isolation rules remain unchanged.

The repair is fail-closed:

- the producer accepts recipe V7 only under the V21 decision, registry V6,
  capture row, plan generation, and executable topology identities;
- the pair verifier accepts V7 only under the V21 verifier row and executable
  topology identities;
- the glibc capture still requires the pinned tag, commit, tree, commit time,
  normalized archive SHA-256, and archive byte count;
- no redirect, retry, proxy, credential, repository mount, ambient trust root,
  alternate ref, or inferred VCS value is added.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v7.json
recipe_file_sha256=8b640f0b02cfa070bc310f319fc69607b5e3b9160d317e44a4143890a7ebdc70
recipe_id=9fbf2cf5f48909ffc105a85ed80c8350c97c2b68181635a83c7ff7f52e288f23
registry_path=docs/release/v1_0/native-command-source-registry.v6.json
registry_file_sha256=90136c63941e3477c8c5eab678a6d185bd3813392e76dfd6004b6af532cad772
registry_id=56f93c6d239b9d13799a5e44cd6d716dd3b586a65153e72be501db247b72f8ca
capture_command_row_id=0338dd6d268f67421ce619c48484fc2a893da29041249ea99a90d830c63dfe84
verifier_command_row_id=e60fdd8e73c1d81bd9fd4064721fc3988bbd8d92f1599d383048812283003b7e
destination_set_sha256=b8594d76effbe30096c53146ccf6153750fb30d3f1c44da367516004d6ba5b7d
intel_output=reports/v1_0/provenance/native-toolchain-v21/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v21/source-amd
```

## Invalidation and recovery

V21 invalidates V1-000A evidence and every descendant that depends on the
source lock. It does not invalidate unrelated implementation or preserved
predecessor authority.

All five consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V21 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. HOST_A requires its
own independent receipt and attempt.

V21 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
