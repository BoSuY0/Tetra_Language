# Native Toolchain V10 source-row absence union design

## Counterexample

The frozen SourceLockRowV2 contract makes `selected_row_size` and
`selected_row_sha256` nullable. It uses empty strings for absent index and VCS
identity fields, and AuthenticationObjectV1 uses an empty signer fingerprint
when its authentication mode has no signer. The active schemas instead require
non-null selected-row scalars and non-empty index, VCS, Git and signer values.

Rows without an index, VCS projection, or signer therefore cannot be embedded
in a schema-valid V9 recipe. This blocks every full row 2 success object.

## Selected repair

Preserve every field, identity domain, argv/fd role and non-empty arm. Amend
only the absence unions already fixed by Native Toolchain V3 prose:

- selected-row size/digest are both null or both non-null;
- index origin/path are both empty or both non-empty;
- VCS repository/ref are both empty or both non-empty;
- tag/commit/tree are all empty or all exact Git SHA-1 values;
- signer fingerprint may be empty only for a signer-free authentication mode.

During row 2 TDD, the exact V3 Python and PEP 740 bytes proved a second bounded
gap: V3 required pinned Fulcio/Rekor/CT verification but did not name the
trusted-root object or serialize the exact publisher policy. Generic bundle
search admitted a self-consistent signature without transparency proof, while
rejecting upstream JSON solely for non-JCS serialization would reject the
exact frozen official bytes. V10 therefore also freezes one exact Sigstore
trusted-root target, exact Python and PEP 740 publisher strings, conjunctive
Rekor/Fulcio CT verification, and the raw-external-JSON/JCS-preimage boundary.

V10 advances the active decision and generated authority roots without
changing the fourteen command row identities. V9 remains immutable.
