# Native Toolchain V13 OpenPGP authority design

## Problem

Native V10 requires every non-Debian OpenPGP source signature to verify both
under its exact source-row key object and under row 2 fd 5.  The registered fd
5 role is `debian-keyring.v1`, and its exact selected bytes are the Debian
archive keyring (55,918 bytes, SHA-256
`506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017`).
That keyring contains the two Debian release authorities but none of the
selected GNU, Linux, QEMU, Rust, Mesa, libdrm or Wayland release authorities.

The counterexample uses the exact libdrm 2.4.134 source and signature.  The
signature verifies under the selected Freedesktop key
`34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48` and fails with `No public key`
under the exact Debian archive keyring.  Therefore no complete V12 recipe can
pass the retained double-keyring rule.

## Considered repairs

1. Replace fd 5 with a generated aggregate upstream keyring.  This would add a
   new pre-capture producer, change the registered input role and create a new
   mutable aggregation boundary before `V1-000A`.
2. Keep fd 5 as the exact Debian threshold authority and use each exact pinned
   source-row key object as the sole key material for non-Debian OpenPGP
   verification.  This preserves the fd ABI and keeps signer authority local
   to the source row.
3. Resolve signing keys from an ambient keyserver during verification.  This
   would introduce an undeclared network read and moving key bytes.

## Selected repair

Select approach 2.  Debian `InRelease` remains a two-signature threshold check
under the exact fd 5 keyring.  Every other OpenPGP row must carry one exact
pinned key object and verifies its detached signature only under that object.
The selected fingerprint remains an independent equality check; TLS transport
or a keyserver response never becomes signing authority.

V13 closes the previously unnamed key-object locators with exact HTTPS content
targets.  GNU and Rust retain their V3 official key objects.  Linux, QEMU,
Mesa and Freedesktop use exact fingerprint-addressed keys.openpgp.org targets:

| Authority | Bytes | SHA-256 |
| --- | ---: | --- |
| `647F28654894E3BD457199BE38DBBDC86092693E` | 3113 | `abd27810314816128f5a246f111bed8b016e0dc32be35beebd307afe49c746d2` |
| `CEACC9E15534EBABB82D3FA03353C9CEF108B584` | 2317 | `0ce28d0b02f2e36286be047e1c76558421c8b6324f729462a753cf6cb20fe368` |
| `57551DE15B968F6341C248F68D8E31AFC32428A6` | 1057 | `dc7248ab0846553112af0b21221bab3ac88b5baf1287f7ede8c36aac5e1fabb0` |
| `34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48` | 20862 | `c4b5a174b7630982839d63ab10ae64fa10acc3956fdb4dcbcc0fa704c7e9e9dd` |

Each path is `/vks/v1/by-fingerprint/<FINGERPRINT>` at
`https://keys.openpgp.org`.  Exact bytes, complete self-certification/subkey
validation, signer fingerprint, signature creation time, key lifetime and
revocation rules remain conjunctive.  Missing or changed bytes reject.

## Invalidation and nonclaims

The active Native decision, command registry identity, decision-bearing row 2
and row 14 implementations, static acquisition plan/recipe and Product
Orchestration generation advance to V13.  Source identities, archive digests,
three derivation rules, fd numbers, task IDs and external evidence boundaries
do not change.

This design supplies no source capture, final source lock, capability receipt,
site lease, G0 executable binding, host qualification, build, review or
promotion evidence.
