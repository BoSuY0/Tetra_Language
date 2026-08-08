# Repository Health Validator

`validate/repo-health` builds the aggregate repository-health report from the
shared `tools/internal/repohealth` scanner, classifier, and metric helpers.

Current strict report generation:

```sh
go run -buildvcs=false ./tools/cmd/validate/repo-health \
  --roots . \
  --strict \
  --format text \
  --json-output reports/repo-health/current.json \
  --markdown-output reports/repo-health/current.md \
  --test-counts-output reports/repo-health/test-counts.json
```

Changed-content no-regression checks:

```sh
go run -buildvcs=false ./tools/cmd/validate/repo-health \
  --roots . \
  --strict \
  --changed-from HEAD^
```

`--changed-from` rejects new maintained files above their class hard ceiling,
existing maintained files whose size watermark grows above the hard ceiling,
new oversized Go functions/tests, existing Go functions/tests whose span
watermark grows above the hard ceiling, and changed directories whose
maintained-file count increases above the directory limit.

The current changed-content checks intentionally ratchet existing debt instead
of requiring all legacy files and functions to be below the final ceiling in
one step.
