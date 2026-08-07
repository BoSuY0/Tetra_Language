# Native Toolchain V12 live-bootstrap mirror design

## Problem

The V11 live-bootstrap rule is not constructible for the selected immutable
commit `9a268c4c39cae952b268bc86da342be2175f03d4`.  Before the selected GCC
10.5.0 cut, the manifest reaches 437 source directives.  They reduce to 283
unique digest rows, but 245 digest groups contain only `http://` locators and
19 Git archive directives use `_` instead of an HTTP snapshot.  Consequently
`LEFTMOST_HTTPS_V1` cannot emit the complete closure required by V11.

## Selected repair

Keep every selected commit, tree, manifest path, cut, filename and SHA-256.
Replace only the impossible locator policy with the exact content-mirror
authority `https://live-bootstrap.stikonas.eu` and
`EXACT_HTTPS_CONTENT_MIRROR_V1`.

The derivation parser accepts the upstream closed `f` and `g` grammars,
derives the canonical filename, deduplicates by SHA-256 in first-reach order,
and rejects conflicting filenames.  Every derived acquisition URL is exactly
`mirror_origin + "/" + filename`; the authenticated repository supplies the
digest and the mirror supplies untrusted transport bytes.  Capture still
requires TLS 1.3, the frozen WebPKI roots, the exact digest and the existing
single-attempt transport boundary.  No HTTP acquisition or mirror trust claim
is introduced.

At design preflight all 283 exact mirror paths returned HTTP 200 over TLS 1.3
without redirects.  This is reachability evidence only, not capture,
authentication, G0 or promotion evidence.

## Rejected alternatives

- allowing HTTP would weaken the frozen transport boundary;
- silently upgrading arbitrary upstream URLs would create undeclared
  identities and still would not solve `_` Git snapshots;
- executing ambient Git would violate the fd-only capture boundary;
- pre-materializing the 283 derived rows would violate the authenticated
  derivation contract;
- changing the selected live-bootstrap commit would reopen source semantics.

