# TOON v3.3.0 Conformance Evidence

This report supersedes the codec-conformance claims in the historical
`reports/toon-expanded-surfaces/P00`–`P09` series without rewriting those
artifacts. Product-surface history remains historical evidence; this directory
records the pinned v3.3 codec, strict JSON, migration, and integration gates.

The machine-readable final report is validated with:

```sh
go run ./tools/cmd/validate-toon-v33-conformance --report reports/toon-v33-conformance/report.json
```

That tracked report is immutable historical evidence for its implementation
commit. Current pull-request, nightly, and release runs generate ephemeral
`toon-v3.3.0-assurance` reports with `--write-live`; live validation requires
`repo_head` to equal the exact checkout or tag SHA and verifies every required
log checksum.

Go evidence uses persistent repository-local `GOCACHE` and `GOTMPDIR`; caches
are cleaned after the final evidence run. The report binds the implementation
commit and every required passing gate. The validator accepts the final
`toon-v3.3.0-conformant` claim only when later commits are evidence-only and no
implementation changes remain uncommitted.
