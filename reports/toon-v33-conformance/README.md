# TOON v3.3.0 Conformance Evidence

This report supersedes the codec-conformance claims in the historical
`reports/toon-expanded-surfaces/P00`–`P09` series without rewriting those
artifacts. Product-surface history remains historical evidence; this directory
records the pinned v3.3 codec, strict JSON, migration, and integration gates.

The machine-readable working-tree candidate report is validated with:

```sh
go run ./tools/cmd/validate-toon-v33-conformance --report reports/toon-v33-conformance/report.json
```

Go evidence uses persistent repository-local `GOCACHE` and `GOTMPDIR`; caches
are cleaned after the final evidence run. The report records the current HEAD
and explicitly calls out that commit binding must be refreshed after the
working tree is committed. The validator accepts a final
`toon-v3.3.0-conformant` claim only when the implementation tree is clean and
its HEAD and passing gate set match the report; the evidence directory itself
may be generated or refreshed for that HEAD.
