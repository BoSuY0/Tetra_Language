# Native Toolchain V9 fd-only capture closure design

## Counterexample

Command row 2 receives only recipe fd 3, CA bundle fd 4, keyring fd 5, and
three new outputs. The active `NativeBootstrapRecipeV2.source_rows` are
untyped strings, so no source URL, expected digest, authentication objects, or
redirect policy is available to the process. The success receipt nevertheless
requires the complete recipe and command registry, although neither the
registry nor a generation is available through any input field. The active
schemas also encode `cas_root` and `extraction_manifest` as strings while the
frozen type prose requires object bindings, and the declared
`http-response-set.v1` output schema is absent.

Therefore no fd-only implementation can construct one schema-valid success
receipt from the registered inputs.

## Alternatives

1. Resolve recipe strings through an ambient repository. Rejected: row 2 has
   no repository authority and the mount mirror explicitly forbids it.
2. Emit only a failure receipt until external capture exists. Rejected: that
   would be a stub, not the registered producer.
3. Make the recipe the complete capture authority and close the two output
   schemas. Selected: it preserves argv/fds and gives every output a causal
   input.

## Selected closure

The active V2 recipe embeds a nonzero generation, the complete static command
registry, and complete ordered `NativeBootstrapSourceRowV2` values. Row 2
validates all nested identities before opening a socket. It writes bodies into
the fd6 CAS, publishes a canonical `SourceCASV1` manifest there, emits a
`HttpResponseSetV1` on fd8, and only then publishes the capture receipt on fd7.

`CaptureSourceRowV1.extraction_manifest` is null at capture time because row 2
does not extract. The later row 4 producer owns extraction. `cas_root` is the
complete ObjectBindingV1 for the canonical CAS manifest. A failed attempt may
leave no new body, manifest, response set, or success receipt.

The raw CA bundle and OpenPGP keyring remain non-JSON sealed byte artifacts;
their exact bytes and digests are recipe authentication objects. The new JSON
schemas are only `source-cas.v1` and `http-response-set.v1`.
