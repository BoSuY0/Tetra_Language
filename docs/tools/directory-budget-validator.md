# Directory Budget Validator

`validate/directory-budget` enforces the repository leaf-directory file budget
for maintained source, scripts, and docs.

Current rollout usage blocks growth above the configured limit while old
cohesive exceptions are reviewed:

```sh
go run -buildvcs=false ./tools/cmd/validate/directory-budget \
  --roots compiler,cli,tools,lib,examples,docs \
  --limit 6 \
  --baseline tools/cmd/validate/directory-budget/baseline.json
```

Final strict usage, after every directory is below the limit or explicitly
split by responsibility:

```sh
go run -buildvcs=false ./tools/cmd/validate/directory-budget \
  --roots compiler,cli,tools,lib,examples,docs \
  --limit 6 \
  --strict
```

Regenerate the current baseline:

```sh
go run -buildvcs=false ./tools/cmd/validate/directory-budget \
  --roots compiler,cli,tools,lib,examples,docs \
  --limit 6 \
  --write-baseline tools/cmd/validate/directory-budget/baseline.json
```

Each allowance is an explicit exception record. Do not add an allowance just to
avoid splitting unrelated responsibilities. Use one only when the directory is
a cohesive package or responsibility group and splitting it would make ownership
less clear.

```json
{
  "count": 7,
  "owner": "compiler/evidence",
  "reason": "declarative contract cases remain clearer together",
  "added": "2026-06-20",
  "review_after": "2026-09-20",
  "exit_condition": "split when generated fixtures move to their own package"
}
```

Required fields are `count`, `owner`, `reason`, `added`, `exit_condition`, and
one of `review_after` or `expires`. Dates use `YYYY-MM-DD`; expired
`review_after` or `expires` values fail validation.

Legacy numeric allowances can still be read during the transition so old
baselines do not break abruptly. New or refreshed baselines must use structured
metadata so reviewers can see ownership, rationale, review timing, and the
desired exit path.
