# Tetra v1 Native Toolchain Capsule V14

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V14`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v13.md`

Parent SHA-256: `676909ea5d30684d787addbd1839f304f1fbd81a3abd8c70bc4a1c4c66d811f9`

Design record:
`docs/plans/2026-07-23-native-toolchain-v14-transport-constructibility-design.md`.

## Scope

V14 is a bounded source-transport constructibility successor. Every selected
V3-V13 source archive byte count and SHA-256, version, commit, tree, build
topology, ABI, product task, external capability boundary and nonclaim remains
selected unless this record states an exact mechanical successor.

## Reproduced counterexamples

The exact Linux source endpoint rejects a TLS-1.3-only handshake and accepts
TLS 1.2. The exact 991-byte signature signs the 1,609,891,840-byte
uncompressed tar, not the 154,507,736-byte XZ transport. The V13 3,113-byte
keys.openpg.org projection omits every user ID and self-certification, so it
cannot satisfy V13 key validation.

The exact QEMU signature creation time is Unix `1782519246`; the selected
QEMU key certification expires at Unix `1778512387`. Consequently the
official signature cannot satisfy the unconditional V13 key-lifetime rule.

CMake, Meson, libffi, PCRE2 and LLVM use GitHub release assets whose redirect
scheme, host and path are stable but whose authorization query expires. The
V13 producer rejects those official redirects before checking their frozen
body digests.

## Exact Linux successor

Only `cdn.kernel.org` may negotiate TLS 1.2. WebPKI, ECDHE and an AEAD cipher
remain mandatory; TLS 1.0/1.1, static RSA, CBC and a downgrade on any other
host reject. The observed connection identity records the negotiated version
and leaf SPKI exactly as before.

The Linux authentication mode is
`OPENPGP_DETACHED_XZ_TAR_KERNEL_V1`. The producer verifies the exact XZ
archive digest, bounds decompression to exactly 1,609,891,840 bytes, and
verifies the detached signature over those decompressed bytes. A trailing,
short, concatenated or differently decoded stream rejects.

The V13 Linux key object is replaced only by:

```text
object_id=AUTH-LINUX-WKD-KEY
kind=KEY
origin=https://kernel.org
path=/.well-known/openpgpkey/hu/e3n9xnm94c5apezqnj1pmrfuaoyfm8cf
bytes=3576
sha256=61b758f0d4a386fc83565b92cfd6c05879573df0e96d44b71a5a3e19e1a8581a
fingerprint=647F28654894E3BD457199BE38DBBDC86092693E
```

## Exact QEMU successor

Only source `SL-QEMU-11_0_2`, exact archive SHA-256
`3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5`,
exact signature SHA-256
`90930d077385f63676da944f9e849767eca75a25657425d7bdae968af7aaf811`
and fingerprint `CEACC9E15534EBABB82D3FA03353C9CEF108B584` use mode
`OPENPGP_DETACHED_EXACT_POST_EXPIRY_V1`. The producer still requires the
exact V13 key object, valid self-certification, signing usage, no unknown
critical subpacket, no revocation and a cryptographically valid signature.
It skips only the reproduced primary-key expiry predicate for that one
signature creation time. No subkey or other row inherits the exception.

## Exact GitHub release redirect policy

An ephemeral query is permitted only after an HTTP 302 from the frozen
GitHub source URL to one of these exact destinations:

| Source | Destination path |
| --- | --- |
| `SL-CMAKE-4_3_4` | `/github-production-release-asset/537699/24e5649f-3e31-4ebf-acd5-0fc89cedfe78` |
| `SL-MESON-1_11_2` | `/github-production-release-asset/19784232/d340b87f-f1d7-4b71-a583-97d14241a1dd` |
| `SL-LIBFFI-3_7_1` | `/github-production-release-asset/321154/ba67c7b1-b3a0-43a0-95e6-5df5e8a8a4cf` |
| `SL-PCRE2-10_47` | `/github-production-release-asset/398251321/87c8a789-7142-45f7-bc0d-54789f44820f` |
| `SL-LLVM-22_1_8` | `/github-production-release-asset/75821432/b02c4600-de28-4c0d-b8b9-1f470bd76abe` |

The destination scheme is HTTPS and host is exactly
`release-assets.githubusercontent.com`. Query bytes are transport-only and
never enter a source ID. A query on any other redirect, different path/host,
additional redirect, terminal query mutation after connection, wrong size or
wrong body digest rejects.

## Derived release-index rows

`PYPI_SELECTED_ROW_V1` and `GITHUB_RELEASE_ASSET_ROW_V1` authentication
objects bind canonical derived rows. Their `origin` and `path` identify the
WebPKI API response; `bytes` and `sha256` identify the selected RFC-8785 row,
not the mutable whole response. The producer retains the whole response only
as transport evidence, selects exactly one matching row, emits the closed
canonical row, and admits it only at the frozen size and digest. No generic
download path may treat the derived-row digest as a response-body digest.

## Phase-P and static-corpus mapping

For each printed alias `P3-A-I-1` through `P3-B-A-2`, serialized `cell_id` is:

```text
SHA256(
  UTF8("tetra.release.phase-p-cell-id.v1") || OCTET(0) ||
  U64BE(length(UTF8(alias))) || UTF8(alias)
)
```

`row_id` remains the ordinary `MatrixRowV3` identity. The schema is not
changed or restamped.

The G0 Rust repair corpus may embed the exact independently derived expected
`RustExtractedTreeManifestV1` for the frozen terminal archive. Every nested
object remains identity-valid and the nonclaim set includes
`STATIC_EXPECTATION_NOT_SOURCE_CAPTURE`. This object is not a site receipt,
cannot transition a source row to `V1_000A_AUTHENTICATED`, and must be
recomputed from each future captured site archive before G1/G2 acceptance.

## Mechanical successors and nonclaims

The active Native decision ID, command-registry identity, decision-bearing
row 2 and row 14 implementations, static acquisition plan/recipe and Product
Orchestration generation advance to V14. V13 and every predecessor remain
byte-identical historical authority.

This decision supplies no source capture, candidate or final source lock,
site lease, capability receipt, G0 executable binding, host qualification,
build, review, accepted binding or promotion evidence.
