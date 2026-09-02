# Native toolchain capsule V35

Decision `TD-010F-A8-PRODUCT-CAPSULE-V35` is the fail-closed successor to Native
V34. It is based on the preserved Product V142 Intel failure at
`reports/v1_0/provenance/native-toolchain-v34/failed-attempts/HOST_I-V142-797ac7d7-failure.json`
and the read-free diagnosis at
`reports/v1_0/provenance/native-toolchain-v34/diagnostics/go-download-redirect-v143.v1.json`.

Native V35 uses `native-bootstrap-recipe.v21.json` and
`native-command-source-registry.v20.json`. It preserves the V34 executable
topology, derivation rules, source content identities, authentication objects,
and command set. It changes only the five later Go source rows:

- `SL-GO-1_17_13`
- `SL-GO-1_20_14`
- `SL-GO-1_22_12`
- `SL-GO-1_24_6`
- `SL-GO-1_26_5`

For each row, the initial URL stays `https://go.dev/dl/<basename>`. The only
permitted redirect is HTTP 302 from `go.dev` to
`https://dl.google.com/go/<identical basename>`. The terminal identity is the
same `dl.google.com` host and `/go/<basename>` path. Generic redirects remain
forbidden.

This authority does not qualify Intel or AMD. It does not authorize a network
read. The V142 capability receipt is consumed. Product V143 must consume the
V142 attempt and require a separate future fresh receipt before one successor
Intel capture.
