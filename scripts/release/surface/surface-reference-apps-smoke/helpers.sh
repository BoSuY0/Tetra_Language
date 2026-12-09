#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/surface/surface-reference-apps-smoke/helpers.sh
# Helper functions and static suite config for surface-reference-apps-smoke.sh.

json_string() {
	local value="$1"
	value="${value//\\/\\\\}"
	value="${value//\"/\\\"}"
	value="${value//$'\n'/\\n}"
	value="${value//$'\r'/\\r}"
	value="${value//$'\t'/\\t}"
	printf '"%s"' "$value"
}

sha256_file() {
	sha256sum "$1" | awk '{print "sha256:" $1}'
}

sha256_text() {
	printf "%s" "$1" | sha256sum | awk '{print "sha256:" $1}'
}

write_rgba_artifact() {
	local path="$1"
	local width="$2"
	local height="$3"
	local stride="$4"
	local seed="$5"
	mkdir -p "$(dirname "$path")"
	awk -v width="$width" -v height="$height" -v stride="$stride" -v seed="$seed" '
    BEGIN {
      base = (length(seed) % 191) + 16
      for (y = 0; y < height; y++) {
        for (x = 0; x < width; x++) {
          printf "%c%c%c%c", base, (x + base) % 255, (y + base) % 255, 255
        }
        for (pad = width * 4; pad < stride; pad++) {
          printf "%c", 0
        }
      }
    }
  ' >"$path"
}

write_drift_golden() {
	local current="$1"
	local golden="$2"
	mkdir -p "$(dirname "$golden")"
	python3 - "$current" "$golden" <<'PY'
import sys

src, dst = sys.argv[1], sys.argv[2]
data = bytearray(open(src, "rb").read())
if not data:
    raise SystemExit(f"empty frame artifact: {src}")
data[0] ^= 1
open(dst, "wb").write(data)
PY
}

join_json_entries() {
	local IFS=,
	printf "%s" "$*"
}

scan_source_regex() {
	local pattern="$1"
	local source="$2"
	if command -v rg >/dev/null 2>&1; then
		rg -n "$pattern" "$source"
	else
		grep -En "$pattern" "$source"
	fi
}

check_reference_source() {
	local shape="$1"
	local source="$2"
	local scan_path="$3"
	local forbidden_runtime_pattern
	local widget_primitive_pattern
	forbidden_runtime_pattern='React|Electron|Chromium|DOM|CSS|JavaScript'
	forbidden_runtime_pattern+='|platform_widget|native_widget|platform widget|native widget'
	forbidden_runtime_pattern+='|lib\.core\.component'
	widget_primitive_pattern='lib\.core\.widgets|Button|Card|TextField|TextBox'
	widget_primitive_pattern+='|Sidebar|Modal'
	if scan_source_regex "$forbidden_runtime_pattern" "$source" > "$scan_path"; then
		echo "error: reference app imports or mentions a forbidden runtime: $source" >&2
		cat "$scan_path" >&2
		exit 1
	fi
	if [[ "$shape" == "migration" ]]; then
		if ! scan_source_regex 'import lib\.core\.widgets as widgets' "$source" >> "$scan_path"; then
			printf '%s%s\n' \
				"error: migration reference app must include lib.core.widgets " \
				"compatibility evidence: $source" >&2
			exit 1
		fi
	elif scan_source_regex "$widget_primitive_pattern" "$source" >> "$scan_path"; then
		printf '%s%s\n' \
			"error: non-migration reference app uses widget/component " \
			"primitive vocabulary: $source" >&2
		cat "$scan_path" >&2
		exit 1
	fi
	: >> "$scan_path"
}

required_targets=("headless" "linux-x64-real-window" "wasm32-web-browser-canvas")
shapes=(
	"command-palette"
	"settings"
	"dashboard"
	"editor-shell"
	"file-manager"
	"dialog-notification"
	"localized-form"
	"accessibility-form"
	"multi-window-notes"
	"migration"
)

declare -A sources
sources["command-palette"]="examples/apps/surface/reference_core/surface_reference_command_palette.tetra"
sources["settings"]="examples/apps/surface/reference_core/surface_reference_settings.tetra"
sources["dashboard"]="examples/apps/surface/reference_core/surface_reference_dashboard.tetra"
sources["editor-shell"]="examples/apps/surface/reference_core/surface_reference_editor_shell.tetra"
sources["file-manager"]="examples/apps/surface/reference_core/surface_reference_file_manager.tetra"
sources["dialog-notification"]="examples/apps/surface/reference_core/surface_reference_dialog_notification.tetra"
sources["localized-form"]="examples/apps/surface/reference_forms/surface_reference_localized_form.tetra"
sources["accessibility-form"]="examples/apps/surface/reference_forms/surface_reference_accessibility_form.tetra"
sources["multi-window-notes"]="examples/apps/surface/reference_forms/surface_reference_multi_window_notes.tetra"
sources["migration"]="examples/apps/surface/reference_forms/surface_reference_migration.tetra"

declare -A recipe_json
recipe_json["command-palette"]='"region.panel","field.text","command.item","control.action"'
recipe_json["settings"]='"form.field","field.text","tab.item","control.action"'
recipe_json["dashboard"]='"region.panel","metric.tile","list.row","toast.notification"'
recipe_json["editor-shell"]='"nav.item","tab.item","command.item","region.panel"'
recipe_json["file-manager"]='"list.row","nav.item","field.text","control.action"'
recipe_json["dialog-notification"]='"dialog.panel","toast.notification","control.action","region.panel"'
recipe_json["localized-form"]='"form.field","field.text","control.action","tab.item"'
recipe_json["accessibility-form"]='"form.field","field.text","control.action","list.row"'
recipe_json["multi-window-notes"]='"region.panel","list.row","field.text","control.action"'
recipe_json["migration"]='"form.field","field.text","control.action","list.row"'

declare -A beauty_json
beauty_json["command-palette"]='"command-palette","focus-state"'
beauty_json["settings"]='"settings","disabled-state"'
beauty_json["dashboard"]='"dashboard"'
beauty_json["editor-shell"]='"editor-shell"'
beauty_json["file-manager"]='"focus-state"'
beauty_json["dialog-notification"]='"elevated-panel"'
beauty_json["localized-form"]='"focus-state"'
beauty_json["accessibility-form"]='"focus-state","disabled-state"'
beauty_json["multi-window-notes"]='"focus-state"'
beauty_json["migration"]=''

write_surface_reference_visual_report() {
	local golden_hash="$1"
	cat >"$visual_report" <<JSON
{
  "schema": "tetra.surface.visual-regression.v1",
  "status": "pass",
  "git_head": $(json_string "$git_head"),
  "golden_set": "surface-reference-apps-v1",
  "golden_hash": $(json_string "$golden_hash"),
  "required_targets": ["headless","linux-x64-real-window","wasm32-web-browser-canvas"],
  "required_sources": [$(join_json_entries "${required_sources_entries[@]}")],
  "apps": [$(join_json_entries "${visual_app_entries[@]}")],
  "negative_guards": {
    "screenshot_only_rejected": true,
    "stale_golden_rejected": true,
    "major_drift_rejected": true,
    "missing_block_graph_rejected": true,
    "missing_layout_rejected": true,
    "missing_accessibility_rejected": true,
    "missing_performance_rejected": true,
    "self_golden_rejected": true,
    "metadata_checksum_rejected": true,
    "fixture_frame_only_rejected": true,
    "missing_png_or_rgba_artifact_rejected": true
  }
}
JSON
}

write_surface_reference_suite_report() {
	cat >"$report_path" <<JSON
{
  "schema": "tetra.surface.reference-app-suite.v1",
  "model": "surface-reference-app-suite-v1",
  "release_scope": "surface-v1-linux-web",
  "producer": "scripts/release/surface/surface-reference-apps-smoke.sh",
  "app_count": ${#shapes[@]},
  "required_targets": ["headless","linux-x64-real-window","wasm32-web-browser-canvas"],
  "apps": [$(join_json_entries "${app_entries[@]}")],
  "visual_evidence": {
    "path": $(json_string "$visual_report"),
    "schema": "tetra.surface.visual-regression.v1",
    "app_count": ${#shapes[@]},
    "pass": true
  },
  "negative_guards": {
    "screenshot_only_rejected": true,
    "missing_interaction_rejected": true,
    "missing_accessibility_rejected": true,
    "missing_performance_rejected": true,
    "core_widget_usage_rejected": true,
    "migration_widgets_compatibility_only": true,
    "no_react_runtime": true,
    "no_electron_runtime": true,
    "no_dom_app_ui_tree": true,
    "no_css_runtime": true,
    "no_user_js_app_logic": true
  },
  "pass": true
}
JSON
}
