# Tetra v1 Native Toolchain Capsule V23

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V23`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v22.md`

Parent SHA-256: `2b7c30d8a01a4c38aa999e0be891af9fb3cd7c666d60b72c4bd6e8a16eb2b991`

## Reproduced counterexample

The first V124 HOST_I source-capture attempt used the V22 producer and reached
the network once. The GitLab glibc smart-HTTP service returned protocol bytes,
but the producer failed while the Go Git client closed a response body with
`Git smart-HTTP response body not fully consumed`. Capture failed with
`SOURCE_SIGNATURE_INVALID` before it wrote a CAS object or finalized a network
response row. The capture attempt ID is
`d238272ba19f1f783eecc692b96098fce9110672e2d7fe149726fe3074c5e536`.
The capability receipt is consumed. No retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v22/failed-attempts/HOST_I-V124-d238272b-failure.json`
with SHA-256
`3c90a14b0366194afbc6dde0c91acd16548d1a5ce13c359a0e5a2dc4cbb9b416`.

## Root cause

The response observer finalized a row only when its `Read` method saw
`io.EOF`. The Go Git smart-HTTP decoder can stop at the protocol boundary and
close the body without making a final read that returns `io.EOF`. The observer
therefore rejected a normal decoder close as an incomplete response. This was
a producer lifecycle defect. It was not evidence of a different glibc tag,
commit, tree, archive, repository, or transport destination.

## Selected repair

V23 preserves every V22 and failed-attempt byte. It creates recipe V9 from
recipe V8 and command registry V8 from registry V7. It preserves every source
row, derivation rule, transport locator, expected source byte count, expected
digest, trust root, network rule, and executable topology.

Before it closes a smart-HTTP body, the producer now drains the unread suffix
through the same hashing observer. The drain remains bounded by the existing
64 GiB aggregate byte limit. The observer finalizes only after it sees the real
response EOF. A read error, a response larger than the bound, or an absent EOF
still fails closed. The producer still disables redirects, proxies,
credentials, connection reuse, HTTP/2, and alternate request paths.

Only command-registry rows 2 and 14 move from the recipe V8 schema role to the
recipe V9 schema role. The new decision and identities prevent a V22 producer
or consumed V124 receipt from being accepted as V23 evidence.

The repair is fail-closed:

- the producer accepts recipe V9 only under the V23 decision, registry V8,
  capture row, plan generation, and executable topology identities;
- the pair verifier accepts V9 only under the V23 verifier row and executable
  topology identities;
- the glibc capture still requires the pinned tag object, tag target, commit,
  tree, commit time, normalized archive SHA-256, and archive byte count;
- no redirect, retry, proxy, credential, repository mount, ambient trust root,
  alternate ref, split transport, or inferred VCS value is added.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v9.json
recipe_file_sha256=4327622f55c707e5e97ad848e7c864c1bb72a61ce8138aca0bd3ec3ce40304b5
recipe_id=dfbe9029adac48d1a9ffba6869d2306b667a6ec23ca8fcb0d18bca2433a8b326
registry_path=docs/release/v1_0/native-command-source-registry.v8.json
registry_file_sha256=441dd2ee369d41e975c7da84b0255f077f48ee3f715caa714f804417b476d808
registry_id=104b48dc9813648fbef20d27f228bd5e97f317bc1882e4974f0021d0dac167ab
capture_command_row_id=9b0ded5a8b177fbd3b086f5c0384b75be922175cca19080379ad361bcf59fc75
verifier_command_row_id=2b219d39b443bc292bbf72241a7da045dcae9c1239ff469d1507d4902c660210
destination_set_sha256=182dcdd6f378e5fa030e07f361d5a9f0ad5a38bf05b807a9768375718128f8e8
intel_output=reports/v1_0/provenance/native-toolchain-v23/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v23/source-amd
```

## Invalidation and recovery

V23 invalidates V1-000A evidence and every descendant that depends on the
source lock. It does not invalidate unrelated implementation or preserved
predecessor authority.

All seven consumed HOST_I receipt attempts remain forbidden. A separate
authority must issue a fresh current HOST_I receipt that binds the V23 recipe,
registry, destination set, network policy, credential-absence proof,
repository-absence proof, and single-DNS-resolution rule. HOST_A requires its
own independent receipt and attempt.

V23 does not supply either site receipt, source capture, pair verification,
source lock, compiler build, host qualification, equality, release,
publication, credential, signature, or legal evidence. No external
publication is authorized.
