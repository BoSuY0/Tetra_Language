# Native Toolchain Capsule V9 — fd-only source capture closure

## Authority

- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V9`.
- Parent: `docs/architecture/native_toolchain_capsule_v8.md`.
- Parent SHA-256: `054e066cae1bb905b8e4794936517921952b16f13a6db2869d0a98993a96b2a5`.
- Record kind: bounded source-capture constructibility successor.

This record overrides only row 2 capture inputs, success objects, publication
order, and their active schemas. V8 vendor closure and all other retained
V3-through-V8 semantics remain normative.

## Constructibility counterexample

The registered row 2 has no repository or source-lock fd. Its recipe schema
contains only arbitrary source-row strings and carries neither generation nor
command registry, but the success receipt requires the complete recipe,
generation, registry, source rows, CAS authority, and response observations.
The active receipt/source-row schemas reduce two required ObjectBinding values
to strings, while `http-response-set.v1` is declared but absent. No current
input tuple can produce one closed success object.

## Active capture recipe

The active `NativeBootstrapRecipeV2` keeps its URI and identity domain and now
requires, in addition to its retained fields:

- `generation`: a nonzero U53;
- `command_registry`: the complete current
  `NativeCommandSourceRegistryV1`;
- `source_rows`: ordered complete `NativeBootstrapSourceRowV2` objects, not
  path strings.

`source_rows` have unique source IDs, exact ordinal order, valid nested IDs,
and a cardinality equal to the capture receipt. The embedded registry must use
decision `TD-010F-A8-PRODUCT-CAPSULE-V9`; its fourteen command row IDs and row
5 V8 closure semantics remain unchanged.

## Capture outputs

`CaptureSourceRowV1.extraction_manifest` is exactly null in row 2 success
receipts. Row 2 captures and authenticates bytes but does not extract them.
The complete extraction manifest is first produced by row 4 and cannot be
backfilled into an immutable capture receipt.

`SourceCASV1` has exactly:

```text
schema site object_count objects ordered_objects_sha256 limits nonclaims cas_id
```

Objects are complete `ObjectBindingV1` rows sorted by raw object ID. Every body
is installed at `sha256/<first-two>/<sha256>` beneath fd 6 using no-replace,
fsync, reread, and rehash. The canonical CAS manifest is
`source-cas.v1.json`; the receipt's `cas_root` is its complete ObjectBindingV1.

`HttpResponseSetV1` has exactly:

```text
schema site row_count rows ordered_rows_sha256 limits nonclaims response_set_id
```

Rows are complete `TransportObservationRowV1` values in attempt order. Fd 8
is published before fd 7. The capture receipt embeds byte-equal rows and binds
the complete response-set identity.

Each `CaptureSourceRowV1` contains the complete source-lock row, the captured
source ObjectBinding, `authentication_result=PASS`,
`extraction_manifest=null`, and the retained verification level.

## Network and authentication

Row 2 retains argv and fd roles exactly. Fd 4 is the sole TLS root pool and fd
5 the sole OpenPGP keyring. The environment contains no proxy, credential,
repository, package database, HOME content, or ambient trust store. HTTPS is
TLS 1.3 only; DNS answers must be global-unicast; selected and peer addresses
must match; redirect count/path/host must equal the source row; body size and
SHA-256 are hard limits.

All authentication objects named by a source row are captured or read from
the sealed inputs, checked by exact bytes/digest, and cryptographically
verified according to `authentication_mode`. Expected metadata is not
authentication evidence. Any unavailable external source leaves the product
evidence phase `WAITING_EXTERNAL_CAPABILITY`; it does not weaken G0 source
constructibility.

## Publication and failure

Success order is: validate recipe/registry and sealed trust inputs; capture and
authenticate every object into an unnamed temporary file; install all CAS
objects; fsync and publish the CAS manifest; publish fd8 response set; publish
fd7 receipt last. Every output is new. Failure before the final step emits one
failure receipt only when fd7 is still empty and never emits a PASS object.

V9 invalidates the active Native authority pointer, the four amended/new
schema bytes, the outer command registry DecisionId, decision-bearing producer
bytes, Product Orchestration authority, and downstream generated roots. V8 and
its exact row4/13/5 evidence remain immutable predecessor provenance. No
network capture, host-pair, G0 binding, product acceptance, publication,
release, signing, or legal evidence is inferred by this architecture record.
