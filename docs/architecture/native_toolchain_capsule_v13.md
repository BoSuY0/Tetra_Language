# Tetra v1 Native Toolchain Capsule V13

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V13`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v12.md`

Parent SHA-256: `0d3030298f17c5fbe34eb962c53394cc749d8b0f650ae8b78b0cbbd3ff85c7d5`

Design record:
`docs/plans/2026-07-22-native-toolchain-v13-openpgp-authority-design.md`.

## Scope

V13 is a bounded authentication-constructibility successor.  Every V3-V12
source identity, digest, derivation rule, transport rule, fd number, build
topology, product task ID, external capability boundary and nonclaim remains
selected unless this record states an exact mechanical successor.

## Counterexample

V10 requires a non-Debian detached signature to verify under both its exact
source-row key object and row 2 fd 5.  The registered fd 5 is the exact Debian
archive keyring: 55,918 bytes, SHA-256
`506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017`.
It contains neither the selected Freedesktop signer
`34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48` nor any other non-Debian
authority.

The exact 437,244-byte libdrm 2.4.134 archive and exact 566-byte detached
signature verify under the selected Freedesktop key and deterministically fail
under fd 5 because that public key is absent.  No complete V12 recipe can
satisfy both checks.

## Exact authority separation

`OPENPGP_THRESHOLD_2_SIGNED_INDEX_V1` uses fd 5 as its sole keyring.  Each
Debian root row carries the exact `InRelease` authentication object twice,
once for each required signer, plus its source-index object.  No synthetic
key-object locator is added.  The producer verifies both distinct signatures,
the signed index path/size/SHA-256 tuple and the exact fd 5 byte identity.

Every other mode containing `OPENPGP` or `SIGNED_CHANNEL_MANIFEST` uses only
the exact source-row `KEY` or `KEYRING` object.  It must verify the selected
signature fingerprint, self-certification or subkey binding, signing usage,
creation time, key lifetime, unknown critical subpackets and revocation state.
The Debian keyring is never consulted for these rows.  Missing, duplicated or
extra key material rejects.

## Exact pinned key objects

The retained GNU object is:

```text
object_id=AUTH-GNU-KEYRING
kind=KEYRING
origin=https://ftp.gnu.org
path=/gnu/gnu-keyring.gpg
bytes=3675217
sha256=5de4e5fc372d8c32fd6cf154f4250c4d882d1cd4f765fe4f1bc2602bc8bf1510
```

The retained Rust object is:

```text
object_id=AUTH-RUST-RELEASE-KEY
kind=KEY
origin=https://static.rust-lang.org
path=/rust-key.gpg.ascii
bytes=5326
sha256=e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b
```

The previously unnamed Linux, QEMU, Mesa and Freedesktop objects use
`origin=https://keys.openpgp.org` and exact path
`/vks/v1/by-fingerprint/<FINGERPRINT>`:

| Object ID | Fingerprint | Bytes | SHA-256 |
| --- | --- | ---: | --- |
| `AUTH-LINUX-KEY` | `647F28654894E3BD457199BE38DBBDC86092693E` | 3113 | `abd27810314816128f5a246f111bed8b016e0dc32be35beebd307afe49c746d2` |
| `AUTH-QEMU-KEY` | `CEACC9E15534EBABB82D3FA03353C9CEF108B584` | 2317 | `0ce28d0b02f2e36286be047e1c76558421c8b6324f729462a753cf6cb20fe368` |
| `AUTH-MESA-KEY` | `57551DE15B968F6341C248F68D8E31AFC32428A6` | 1057 | `dc7248ab0846553112af0b21221bab3ac88b5baf1287f7ede8c36aac5e1fabb0` |
| `AUTH-FREEDESKTOP-KEY` | `34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48` | 20862 | `c4b5a174b7630982839d63ab10ae64fa10acc3956fdb4dcbcc0fa704c7e9e9dd` |

The HTTPS target supplies only exact transport bytes.  The frozen fingerprint,
key lifecycle validation and valid detached signature establish authority.

## Mechanical successors and nonclaims

The active Native decision ID, command-registry identity, decision-bearing
row 2 and row 14 implementations, static acquisition plan/recipe and Product
Orchestration generation advance to V13.  V12 and every predecessor remain
byte-identical historical authority.

This decision supplies no source capture, candidate or final source lock,
capture PASS, site lease, capability receipt, G0 executable binding, host
qualification, build, review, accepted binding or promotion evidence.
