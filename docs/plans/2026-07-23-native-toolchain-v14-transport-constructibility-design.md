# Native Toolchain V14 transport-constructibility design

## Context

Materializing all 47 literal V13 source rows exposed four independent byte-level
counterexamples. They are not product semantics choices:

1. `cdn.kernel.org` rejects TLS 1.3 while the row-2 transport permits only TLS
   1.3.
2. The exact Linux signature signs the 1,609,891,840-byte uncompressed tar,
   not the selected XZ transport bytes, and the V13 keys.openpg.org object has
   no user ID or self-certification.
3. The exact QEMU 11.0.2 signature was created after the selected release
   key's frozen expiry time, so the unconditional key-lifetime predicate
   rejects the official release.
4. Five frozen GitHub release URLs redirect to exact stable asset paths with
   ephemeral query credentials, while the producer rejects every redirect
   query. PyPI and GitHub selected-row digests similarly identify canonical
   derived rows, not the complete mutable API response bytes.

The Phase-P authority also prints eight symbolic cell aliases while its schema
requires a 64-hex `cell_id`. V14 defines the missing deterministic mapping;
the schema remains unchanged. The G0 Rust repair corpus may embed an
independently derived expected source-tree manifest, but it remains a static
expectation and never a G1 capture receipt.

## Selected design

Create one narrow Native V14 successor. Preserve every source archive digest,
version, commit, tree, build step, ABI, task and external boundary.

- Permit TLS 1.2 only for `cdn.kernel.org`, with WebPKI, ECDHE and AEAD still
  mandatory. Every other host remains TLS-1.3-only.
- Replace only the Linux key object with the exact kernel.org WKD object and
  verify the signature over a bounded XZ decompression of the exact archive.
- Admit one QEMU-only historical lifetime exception after exact key,
  fingerprint, self-certification, signature creation time and archive digest
  checks. No other expiry exception exists.
- Permit ephemeral queries only on five exact
  `release-assets.githubusercontent.com` destination paths. Scheme, host and
  path remain frozen, and the terminal body still has exact size and SHA-256.
- Derive PyPI and GitHub release index rows from the WebPKI response in memory,
  canonicalize the closed row ABI, and admit only the frozen row size/digest.
- Derive `cell_id` from the printed alias using a framed domain-separated
  preimage, retaining the aliases as authority prose rather than adding an
  unversioned schema field.
- Allow the G0 corpus to embed the exact independently replayed expected tree
  with explicit `STATIC_EXPECTATION` nonclaims. It cannot be relabeled as a
  source capture or receipt.

## Rejected alternatives

- Changing source versions or origins: violates the selected source closure.
- Accepting arbitrary TLS 1.2, redirect queries or expired keys: widens trust
  beyond the reproduced counterexamples.
- Storing expiring GitHub query bytes in source identity: produces an
  immediately stale acquisition plan.
- Fabricating a source-tree receipt: violates the G0/G1 boundary.
- Editing V13 in place: destroys immutable counterexample provenance.

## Verification

V14 must prove the exact Linux transport/key/signature path, the exact QEMU
exception, all five redirect paths, canonical selected-row derivation, all
eight cell IDs, 47 literal rows, three derivation rules and static nonclaims.
V13 bytes remain immutable.
