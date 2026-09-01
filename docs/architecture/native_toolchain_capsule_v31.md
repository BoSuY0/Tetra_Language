# Tetra v1 Native Toolchain Capsule V31

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V31`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v30.md`

Parent SHA-256: `b66556e981eed9108d82f808224c94b0e02822f1f97a2f60f4c8cb73aec73106`

## Reproduced counterexample

The single V132 HOST_I source-capture attempt used the V30 producer. Preflight
passed on `x86_64` and `GenuineIntel`. Capture reached source
`SL-ISL-0_27` and object `SL-ISL-0_27`. The expected redirect count was zero.
The pinned terminal `https://libisl.sourceforge.io/isl-0.27.tar.xz` returned
HTTP 403 at redirect ordinal zero. The producer rejected the response with
`SOURCE_SIGNATURE_INVALID`. It wrote no CAS object and finalized no network
response row. The capture attempt ID is
`7bc06bf1c6ba64140c046ddfd31db72d111a3631e3c9f058968142f2f5b36e3b`.
The capability receipt is consumed. No V132 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v30/failed-attempts/HOST_I-V132-7bc06bf1-failure.json`
with SHA-256
`bdaae8b79e5058c58df1bd2e59387a2d8a2e1934299261629d12237339cc840f`.

## Root cause

The V30 producer did not set `User-Agent`. Go therefore sent its default
`Go-http-client/1.1` value. A controlled direct HTTP/1.1 replay against the
exact pinned ISL URL returned HTTP 403 with that value. The same request with
`Tetra-Native-Source-Capture/1.0` returned HTTP 200, 2,056,436 bytes, and the
exact pinned SHA-256
`6d8babb59e7b672e8cb7870e874f3f7b813b6e00e6af3f8b04f7579965643d5c`.
This isolates the failure to SourceForge Cloudflare rejection of Go's default
user agent. It does not require a locator, redirect, size, hash, signature,
authentication, or terminal-acceptance change.

The diagnostic is
`reports/v1_0/provenance/native-toolchain-v30/diagnostics/http-user-agent-v133.v1.json`
with SHA-256
`bc1a8faa3b9797531838efbc2becee03de1cfa3db3229838f424a84ae634b555`.
It is repair diagnosis only. It is not qualification or promotion evidence.

## Selected repair

V31 creates recipe V17 from recipe V16 and command registry V16 from registry
V15. It changes no source row, locator, redirect, authentication object,
authentication mode, derivation rule, executable topology row, lane row, or
test row. Recipe and registry identities advance so that a fresh receipt must
bind the explicit-header producer generation.

Every producer HTTPS GET now sets this exact header:

```text
User-Agent: Tetra-Native-Source-Capture/1.0
```

One helper applies it to literal source acquisition, selected authentication
row acquisition, and derived HTTP acquisition. The helper also retains
`Accept-Encoding: identity`. The request URL, DNS, redirect, response status,
size, digest, authentication, and fail-closed terminal policies do not change.

Only command-registry rows 2 and 14 move from the recipe V16 schema role to
the recipe V17 schema role. All exact V30 OpenPGP and terminal-diagnostic
policies remain unchanged.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v17.json
recipe_file_sha256=e6c94c07b421bca1663b49342f2e4dede52e785938b06889637346a72550f1fd
recipe_id=babcdaeadd0482f4d425130226930af79a0b7aa86fc4cdc2881a059c9b3ea3eb
registry_path=docs/release/v1_0/native-command-source-registry.v16.json
registry_file_sha256=6cec65689be24ab84f3cda6a0462f69c472692cdbbb6574a9bfd0da52697f284
registry_id=cd06506de68b8f6a3b2aa1208d5979db2726b6a4721ae8c465f6547bca696052
capture_command_row_id=b02d85e65bc7966d74025ba3d686b2febd56b01aae05df0bbbd5e8574c027cbd
verifier_command_row_id=d4d4e91a9840b8690f3e89fc813c185286ffc6e05102045f58ffa1be86186808
destination_set_sha256=0fbf84bcce26b4a665fbf5038f6808be64b93c15fca73fc2b8e3047e1bb8b073
intel_output=reports/v1_0/provenance/native-toolchain-v31/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v31/source-amd
```

## Invalidation and recovery

V31 invalidates V1-000A evidence and every descendant that depends on the
source lock. It preserves unrelated implementation and predecessor authority.

All fifteen consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh HOST_I receipt that binds the V31 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. A V31 failure must
remain fail-closed and consumes that receipt.

V31 does not supply a site receipt, successful source capture, pair
verification, source lock, compiler build, host qualification, equality,
release, publication, credential, signature, or legal evidence. No external
publication is authorized.
