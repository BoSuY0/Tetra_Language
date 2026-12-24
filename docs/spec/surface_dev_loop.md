# Surface Dev Loop

> Some scripts that this document names left the repository with the reference compiler.
> See the [list and the present checks](policy/reference_names.md).

Status: experimental Block-system developer evidence for
`ui.surface-block-system`.

`tetra.surface.dev-workflow.v1` is the current P24 fast development loop
contract for Surface templates and rebuild evidence. It is intentionally
JSON-first and deterministic: the supported production-evidence path is
`tetra surface dev` with explicit token, recipe, and source change files. This
is fast rebuild evidence with no hot reload claim.

## CLI Contract

```sh
tetra new surface-app --template dashboard <dir>
tetra check <dir>
tetra surface dev \
  --source examples/apps/surface/morph_flagship/surface_morph_rendered_studio_shell.tetra \
  --target linux-x64 \
  --out-dir <report-dir>/dev-artifacts \
  --report <report-dir>/surface-dev-workflow.json \
  --change-file token:packages/tetra-surface/lib/core/morph/morph.tetra \
  --change-file recipe:packages/tetra-surface/lib/core/morph/morph.tetra \
  --change-file source:examples/apps/surface/morph_flagship/surface_morph_rendered_studio_shell.tetra
tetra surface package <dir> -o <report-dir>/surface-desk.tdx
```

The reusable gate is:

```sh
bash scripts/release/surface/dev-loop-gate.sh \
  --report-dir reports/surface-prod/P24-dev-loop-gate
```

The deterministic rebuild smoke is one command with explicit change inputs:

1. Run `tetra surface dev` with a stable source file and an output artifact
   directory.
2. Pass `--change-file token:<path>`, `--change-file recipe:<path>`, and
   `--change-file source:<path>` so the report proves all three rebuild
   categories.
3. Validate the generated `tetra.surface.dev-workflow.v1` report with
   `validate-surface-dev-workflow`.

The validator rejects hot reload promotion and requires a passing
`surface-dev-workflow-v1` report with initial, warm-cache, token-change,
recipe-change, and source-change steps.

## Template Set

The required P24 template names are:

- `command-palette`
- `settings`
- `dashboard`
- `editor-shell`
- `studio-shell`
- `multi-window-notes`
- `web-canvas`

`tetra new surface-app` defaults to `command-palette`. Each scaffold writes
`surface-template.json` with model `surface-project-template-v1`, the template
name, canonical targets, and expected developer commands.

## Report Requirements

A valid `surface-dev-workflow-v1` report includes:

- `steps[]` entries for `initial`, `warm-cache`, `token-change`,
  `recipe-change`, and `source-change`.
- Non-empty compiled module evidence for each changed rebuild step.
- `source_diagnostics[]` entries for token, recipe, and source paths.
- Negative guards for hot reload, Electron dev-server substitution,
  React Fast Refresh, and DOM hot reload.
- `pass: true` only when the full fast rebuild evidence set is present.

## Nonclaims

This slice is not an Electron dev server, not React Fast Refresh, not CSS HMR,
not DOM hot reload, not browser devtools parity, and not state preservation
across incompatible schemas. It also does not promote Block to production
support or replace P26 packaging/signing requirements.
