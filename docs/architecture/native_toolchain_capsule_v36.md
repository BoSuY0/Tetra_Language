# Native toolchain capsule V36

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V36`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v35.md`

Parent SHA-256: `20fe68863e405b23c62b2fe1c5ccbf6f934f9ec5c643984157f940a18404e471`

## Reproduced counterexample

The single Product V143 `HOST_I` capture used Native V35. Preflight passed on
`x86_64` and `GenuineIntel`. The capture reached `SL-WAYLAND-1_25` and received
an HTTP redirect where recipe V21 permits zero redirects. It failed closed with
`SOURCE_SIGNATURE_INVALID` and message
`unlisted redirect for SL-WAYLAND-1_25`. It wrote no CAS object and left the
HTTP response set empty. The capture attempt ID is
`1a5317f32575eebcf0a448014f615baa7b8ed06163202e97805a4d9ab8a1f416`.
The capability receipt is consumed. No V143 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v35/failed-attempts/HOST_I-V143-1a5317f3-failure.json`
with SHA-256
`1050294bbcabe63b06bcf5854a3b236c46107f11a0a41b84acdb3446bd87b2af`.

## Root cause

Recipe V21 and the architecture authority state that the Wayland archive does
not redirect. The V143 capture proves that the live endpoint now redirects.
The V35 producer reads and resolves the `Location` header, but it returns a
generic unlisted-redirect error before it binds the HTTP status, source URL, or
sanitized destination URL to the failure diagnostic. The consumed attempt
therefore cannot support an exact redirect tuple repair. A guessed destination
would weaken the fail-closed transport contract.

The read-free diagnostic is
`reports/v1_0/provenance/native-toolchain-v35/diagnostics/wayland-unlisted-redirect-v144.v1.json`
with SHA-256
`174026617ac01505e077063fb5a73eb4a6dc341f09f782247a9103def899353a`.
It is repair diagnosis only. It performs no network read and is not capture,
qualification, or promotion evidence.

## Selected repair

V36 creates recipe V22 from recipe V21 and command registry V21 from registry
V20. It changes no source row, locator, redirect, terminal identity, byte
count, digest, authentication object, authentication mode, derivation rule,
or executable topology.

For an unlisted redirect, the producer now emits the source ID, object ID,
redirect ordinal, expected redirect count, HTTP status, sanitized source
scheme/host/path, and sanitized destination scheme/host/path. It omits query
and user information. An absent or invalid `Location` is rendered as
`<absent>`. Redirect acceptance remains unchanged and fail closed.

Only command-registry rows 2 and 14 move from the recipe V21 schema role to the
recipe V22 schema role. The new identities prevent a V35 producer or consumed
V143 receipt from being accepted as V36 evidence.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v22.json
recipe_file_sha256=0cc9de3588f77e680b839ec3cd9ec79626030da8bce0ea3e67294e86b543a7b6
recipe_id=ab87f47c551ae3112bcbdc49f0e202806ae2d66b9509a17c83cacd620c929935
registry_path=docs/release/v1_0/native-command-source-registry.v21.json
registry_file_sha256=155d2d217b0e5dd97bcb2a9b7d54d723e4d0e62266430a325642e0b5bffed0a8
registry_id=06496f8ba11f85b75c4a52286483689a8a8483dc4e672d5b61367cb083198bd3
capture_command_row_id=921d5d08c680687141a8cf49ed5feb13d369b5c868fb88191ab370eeb79e9a92
verifier_command_row_id=6abe9911bd008bee82ac452d1db4b81f4128810e98ef5d71a26dc097e1d60d20
destination_set_sha256=333cbe4a713c8d2dff1d2e6e0399bab9c7487afe1a80786a6ea2453ffe26c011
intel_output=reports/v1_0/provenance/native-toolchain-v36/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v36/source-amd
```

## Invalidation and recovery

V36 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All twenty-six consumed `HOST_I` receipt attempts remain forbidden. A separate
Product V144 authority must issue a fresh `HOST_I` receipt that binds the V36
recipe, registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. If that capture
fails on the Wayland redirect, its diagnostic must supply the exact tuple
before a locator or redirect successor is selected.

V36 does not supply a site receipt, successful source capture, pair
verification, source lock, compiler build, host qualification, equality,
release, publication, credential, signature, or legal evidence. AMD remains
blocked until Intel succeeds. No external publication is authorized.
