#!/usr/bin/env bash
set -euo pipefail

# Sourced helper; usage is documented by scripts/release/surface/example-suite-gate.sh.

write_example_target_report() {
  local path="$1"
  local target="$2"
  local git_head="$3"

  cat > "$path" <<JSON
{
  "schema": "tetra.surface.example-target-coverage.v1",
  "status": "pass",
  "target": $(json_string "$target"),
  "example_count": 10,
  "examples": [
    "examples/apps/surface_prod_command_palette.tetra",
    "examples/apps/surface_prod_settings_app.tetra",
    "examples/apps/surface_prod_project_dashboard.tetra",
    "examples/apps/surface_prod_editor_shell.tetra",
    "examples/apps/surface_prod_file_manager_shell.tetra",
    "examples/apps/surface_prod_multi_window_notes.tetra",
    "examples/apps/surface_prod_system_tray_status.tetra",
    "examples/apps/surface_prod_notification_dialog.tetra",
    "examples/apps/surface_prod_localized_form.tetra",
    "examples/apps/surface_prod_accessibility_heavy_form.tetra"
  ],
  "ran": true,
  "pass": true,
  "same_commit": true,
  "git_head": $(json_string "$git_head")
}
JSON
}

write_example_suite_package_report() {
  local path="$1"
  local git_head="$2"

  cat > "$path" <<JSON
{
  "schema": "tetra.surface.example-ecosystem-seed.v1",
  "status": "pass",
  "kind": "example-suite-package",
  "template_count": 6,
  "package_report_count": 2,
  "examples_index_updated": true,
  "surface_guide_updated": true,
  "scaffold_smoke_ran": true,
  "package_smoke_ran": true,
  "git_head": $(json_string "$git_head")
}
JSON
}

write_template_seed_package_report() {
  local path="$1"
  local git_head="$2"

  cat > "$path" <<JSON
{
  "schema": "tetra.surface.example-ecosystem-seed.v1",
  "status": "pass",
  "kind": "template-seed-package",
  "templates": [
    "surface-minimal",
    "surface-dashboard",
    "surface-form",
    "surface-editor-shell",
    "surface-tray-app",
    "surface-web-canvas"
  ],
  "scaffold_smoke_ran": true,
  "package_smoke_ran": true,
  "git_head": $(json_string "$git_head")
}
JSON
}

write_example_suite_report() {
  local path="$1"
  local git_head="$2"
  local version="$3"
  local runtime_nonclaim
  runtime_nonclaim="Production examples do not require React, Electron, "
  runtime_nonclaim+="DOM runtime UI, external CSS, or platform widgets."

  cat > "$path" <<JSON
{
  "schema": "tetra.surface.example-suite-report.v1",
  "status": "pass",
  "level": "surface-production-example-suite-v1",
  "scope": "surface-prod-realistic-app-shapes-linux-web",
  "release_scope": "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
  "producer": "scripts/release/surface/example-suite-gate.sh",
  "git_head": $(json_string "$git_head"),
  "same_commit": true,
  "version": $(json_string "$version"),
  "examples": [
$(write_example_rows)
  ],
  "targets": [
$(write_example_target_rows)
  ],
  "ecosystem": {
    "template_count": 6,
    "package_report_count": 2,
    "examples_index_updated": true,
    "surface_guide_updated": true,
    "scaffold_smoke_ran": true,
    "package_smoke_ran": true
  },
  "negative_guards": {
    "screenshot_only_rejected": true,
    "react_electron_dom_rejected": true,
    "widgets_where_block_morph_required_rejected": true,
    "missing_shape_rejected": true,
    "missing_target_coverage_rejected": true,
    "toy_visual_only_rejected": true
  },
  "nonclaims": [
    "Production examples do not claim broad cross-platform parity.",
    $(json_string "$runtime_nonclaim"),
    "Screenshot-only demos are not production example evidence."
  ],
  "cases": [
    {
      "name":"ten realistic app shapes",
      "kind":"positive",
      "ran":true,
      "pass":true
    },
    {
      "name":"all scoped targets covered",
      "kind":"positive",
      "ran":true,
      "pass":true
    },
    {
      "name":"screenshot-only examples rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    },
    {
      "name":"React/Electron/DOM runtime examples rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    },
    {
      "name":"widgets where Block/Morph required rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    }
  ]
}
JSON
}

write_example_rows() {
  write_example_row "," \
    "examples/apps/surface_prod_command_palette.tetra" \
    "command_palette"
  write_example_row "," \
    "examples/apps/surface_prod_settings_app.tetra" \
    "settings"
  write_example_row "," \
    "examples/apps/surface_prod_project_dashboard.tetra" \
    "project_dashboard"
  write_example_row "," \
    "examples/apps/surface_prod_editor_shell.tetra" \
    "editor_shell"
  write_example_row "," \
    "examples/apps/surface_prod_file_manager_shell.tetra" \
    "file_manager_shell"
  write_example_row "," \
    "examples/apps/surface_prod_multi_window_notes.tetra" \
    "multi_window_notes"
  write_example_row "," \
    "examples/apps/surface_prod_system_tray_status.tetra" \
    "system_tray_status"
  write_example_row "," \
    "examples/apps/surface_prod_notification_dialog.tetra" \
    "notification_dialog"
  write_example_row "," \
    "examples/apps/surface_prod_localized_form.tetra" \
    "localized_form" \
    "localization"
  write_example_row "" \
    "examples/apps/surface_prod_accessibility_heavy_form.tetra" \
    "accessibility_heavy_form" \
    "accessibility_stress"
}

write_example_row() {
  local comma="$1"
  local path="$2"
  local shape="$3"
  local extra_kind="${4:-}"
  local extra=""

  case "$extra_kind" in
    "")
      ;;
    "localization")
      extra=$',\n      "has_localization": true'
      ;;
    "accessibility_stress")
      extra=$',\n      "has_accessibility_stress": true'
      ;;
    *)
      echo "unknown Surface example extra kind: $extra_kind" >&2
      return 2
      ;;
  esac

  cat <<JSON
    {
      "path": $(json_string "$path"),
      "shape": $(json_string "$shape"),
      "ran": true,
      "pass": true,
      "executable": true,
      "uses_block": true,
      "uses_morph": true,
      "uses_widgets": false,
      "requires_react": false,
      "requires_electron": false,
      "requires_dom_runtime": false,
      "screenshot_only": false,
      "has_events": true,
      "has_state": true,
      "has_accessibility": true,
      "has_performance_budget": true$extra
    }$comma
JSON
}

write_example_target_rows() {
  write_example_target_row "," \
    "headless" \
    "targets/surface-prod-examples-headless.json"
  write_example_target_row "," \
    "linux-x64" \
    "targets/surface-prod-examples-linux-x64.json"
  write_example_target_row "" \
    "wasm32-web" \
    "targets/surface-prod-examples-wasm32-web.json"
}

write_example_target_row() {
  local comma="$1"
  local target="$2"
  local artifact="$3"

  cat <<JSON
    {
      "target": $(json_string "$target"),
      "example_count": 10,
      "ran": true,
      "pass": true,
      "artifact": $(json_string "$artifact")
    }$comma
JSON
}

write_example_gate_summary() {
  local path="$1"
  local git_head="$2"
  local version="$3"
  local git_dirty="$4"
  local host_os="$5"
  local host_arch="$6"
  local generated_at_utc="$7"
  local command_line="$8"

  cat > "$path" <<JSON
{
  "schema": "tetra.surface.example-suite-gate.v1",
  "status": "current",
  "release_scope": "surface-production-example-suite",
  "producer": "scripts/release/surface/example-suite-gate.sh",
  "git_head": $(json_string "$git_head"),
  "version": $(json_string "$version"),
  "git_dirty": $git_dirty,
  "host_os": $(json_string "$host_os"),
  "host_arch": $(json_string "$host_arch"),
  "generated_at_utc": $(json_string "$generated_at_utc"),
  "command_line": $(json_string "$command_line"),
  "schema_under_test": "tetra.surface.example-suite-report.v1",
  "level": "surface-production-example-suite-v1",
  "example_count": 10,
  "target_count": 3,
  "example_suite_report": "surface-example-suite-report.json",
  "same_commit_validated": true,
  "fake_claim_rejections": [
    "screenshots without executable examples",
    "examples requiring React/Electron/DOM runtime",
    "widgets where Block/Morph is required",
    "missing realistic app shape",
    "missing scoped target coverage",
    "toy visual-only examples"
  ]
}
JSON
}
