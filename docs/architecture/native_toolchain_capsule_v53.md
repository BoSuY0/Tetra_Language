# Native toolchain capsule V53

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V53`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v52.md`

Parent SHA-256: `258c0f4f53ad0efe0fdab8f63cb943d603795653e4dd63b2d87de87083e3d3a0`

## Reproduced counterexample

The single Product V161 `HOST_I` capture used Native V52. It passed the exact
Wayland protocols archive authority and both exact protocols detached-signature
redirect tuples. Native V52 then rejected the query on the second signature
redirect. Its diagnostic proved all four bounded components:

- the exact eight-key set;
- valid base AWS SigV4 fields;
- attachment disposition with `wayland-protocols-1.49.tar.xz.sig`;
- `application/pgp-signature` content type.

The capture attempt ID is
`3addaced542440d11340b4aeb2c9d39b9ac82468c2fdead0d9dc1e3ca261c29f`.
The capability receipt is consumed. No V161 retry is permitted.

The failed attempt record is
`reports/v1_0/provenance/native-toolchain-v52/failed-attempts/HOST_I-V161-3addaced-failure.json`
with SHA-256
`95b85da1d66adf6a19dc4d61d15034cf527f032f0e6f5a9fc6b822c632b3a6de`.

## Diagnosis

Native V52 had no protocols signature response-override profile. It therefore
classified the query as `OTHER` even though every sanitized component matched
the strict response-override boundary already used for frozen Wayland objects.
The diagnostic recorded no credential, date, expiry, signature, or other raw
query value.

The read-free diagnosis is
`reports/v1_0/provenance/native-toolchain-v52/diagnostics/wayland-protocols-signature-response-overrides-v162.v1.json`
with SHA-256
`2ae3746c9ef41f327bc58aec4ff558ed6d5a9bc80dca33914771e51b5f95ad15`.
It is repair evidence only. It is not capture, qualification, or promotion
evidence.

## Selected repair

V53 creates recipe V39 from recipe V38 and command registry V38 from registry
V37. It changes no source row, locator, redirect tuple, expected byte count,
expected digest, authentication object, authentication mode, derivation rule,
or executable topology.

V53 adds one active-only query profile named
`AWS_SIGV4_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_V1`. The profile is
valid only for `SL-WAYLAND-PROTOCOLS-1_49`, the exact project 2891 signature
upload source path, the exact signature object-storage destination path, status
`302`, the exact eight-key set, valid base SigV4 fields, attachment disposition
with the frozen protocols signature filename, and
`application/pgp-signature` without parameters.

Native V52 remains historical and fail closed for this query. Extra, missing,
duplicate, malformed, or empty keys fail. A changed algorithm, credential
shape, date, expiry, signature shape, signed headers, filename, disposition,
content type, host, path, status, user information, or fragment fails. The
566-byte signature still must match its frozen SHA-256, bind the frozen signer
fingerprint, and pass OpenPGP verification.

## Active identities

```text
recipe_path=docs/release/v1_0/native-bootstrap-recipe.v39.json
recipe_file_sha256=699897d04d200f838e00b5244ec455c5c3e142dfdb23bdad560aed20977f5a82
recipe_id=d97b80f4046955101cc466ea1f86b1a3f6b190a869c9fd5e5a9a64a1626113f2
registry_path=docs/release/v1_0/native-command-source-registry.v38.json
registry_file_sha256=f87b32c39920a1494ba1ad10cfe16d4bedfe3f3c05612a3c24ebc7dcb88cd4cc
registry_id=81a0b789eff0bfc520331dbd068cd10bcc6c42549d9748826a8b2b1248496724
capture_command_row_id=e03b5f5a659ef528151c18d1777a4ed4a2a51dd8e0ebacc8993db45a057ba5b1
verifier_command_row_id=0e5cba6f59b9d9681e607bdc721950f8a5e7759e553e94bfbbe927e47ec34fa2
destination_set_sha256=707611930b833f2866dd2306043f2dc8550d755544944ea1b4ad47f95117ac74
intel_output=reports/v1_0/provenance/native-toolchain-v53/source-intel
amd_output=reports/v1_0/provenance/native-toolchain-v53/source-amd
```

## Invalidation and recovery

V53 invalidates V1-000A evidence and every source-lock descendant. It preserves
unrelated implementation and immutable predecessor authority.

All forty-four consumed `HOST_I` receipt attempts remain forbidden. A
separate Product V162 authority must issue one fresh non-fixture `HOST_I`
receipt bound to the V53 recipe, registry, destination set, isolation proofs,
and single-DNS-resolution rule. It permits one capture only.

V53 does not supply a receipt, successful capture, pair verification, source
lock, compiler build, host qualification, equality, release, publication,
credential, signature, or legal evidence. AMD remains blocked until Intel
succeeds. No external publication is authorized.
