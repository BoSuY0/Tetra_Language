#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/surface/morph-rendered-beauty-gate/helpers.sh

format_command() {
	local formatted=""
	local quoted=""
	local arg
	for arg in "$@"; do
		printf -v quoted "%q" "$arg"
		if [[ -z "$formatted" ]]; then
			formatted="$quoted"
		else
			formatted+=" $quoted"
		fi
	done
	printf "%s" "$formatted"
}

json_string() {
	local value="$1"
	value="${value//\\/\\\\}"
	value="${value//\"/\\\"}"
	value="${value//$'\n'/\\n}"
	value="${value//$'\r'/\\r}"
	value="${value//$'\t'/\\t}"
	printf '"%s"' "$value"
}

json_array() {
	local first=true
	local value
	printf '['
	for value in "$@"; do
		if [[ "$first" == true ]]; then
			first=false
		else
			printf ', '
		fi
		json_string "$value"
	done
	printf ']'
}

renderer_owned_stable_proof() {
	local report="$1"
	python3 - "$report" <<'PY'
import json
import sys

with open(sys.argv[1], "r", encoding="utf-8") as handle:
    report = json.load(handle)
proof = report.get("renderer_stable_proof", {})
ok = (
    proof.get("pixel_owner") == "surface-renderer"
    and proof.get("renderer_owned") is True
    and proof.get("bridge_owned_pixels") is False
    and proof.get("derived_from_render_command_stream") is True
    and proof.get("stable_promotion_eligible") is True
)
print("true" if ok else "false")
PY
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

prepare_morph_rendered_beauty_gate_summary_state() {
	headless_renderer_owned="$(renderer_owned_stable_proof "$mrb_report")"
	linux_renderer_owned="$(renderer_owned_stable_proof "$linux_mrb_report")"
	wasm_renderer_owned="$(renderer_owned_stable_proof "$wasm_mrb_report")"
	renderer_owned_targets=()
	bridge_owned_targets=()
	missing_renderer_owned_targets=()
	if [[ "$headless_renderer_owned" == true ]]; then
		renderer_owned_targets+=("headless")
	else
		bridge_owned_targets+=("headless")
		missing_renderer_owned_targets+=("headless")
	fi
	if [[ "$linux_renderer_owned" == true ]]; then
		renderer_owned_targets+=("linux-x64-real-window")
	else
		bridge_owned_targets+=("linux-x64-real-window")
		missing_renderer_owned_targets+=("linux-x64-real-window")
	fi
	if [[ "$wasm_renderer_owned" == true ]]; then
		renderer_owned_targets+=("wasm32-web-browser-canvas")
	else
		bridge_owned_targets+=("wasm32-web-browser-canvas")
		missing_renderer_owned_targets+=("wasm32-web-browser-canvas")
	fi
	stable_promotion_blockers=()
	if [[ "${#missing_renderer_owned_targets[@]}" -gt 0 ]]; then
		missing_renderer_owned_text="$(
			IFS=', '
			printf '%s' "${missing_renderer_owned_targets[*]}"
		)"
		stable_promotion_blockers+=("renderer-owned proof missing: ${missing_renderer_owned_text}")
	fi
	if [[ "$git_dirty" == true ]]; then
		stable_promotion_blockers+=("dirty worktree audit required")
	fi
	if [[ "$product_claim" != true ]]; then
		stable_promotion_blockers+=("product_claim=false")
	fi
	if [[ "$final_signoff" != true ]]; then
		stable_promotion_blockers+=("final_signoff=false")
	fi
	renderer_owned_stable_targets_json="$(json_array "${renderer_owned_targets[@]}")"
	bridge_owned_stable_targets_json="$(json_array "${bridge_owned_targets[@]}")"
	stable_promotion_blockers_json="$(json_array "${stable_promotion_blockers[@]}")"
	renderer_owned_stable_coverage="all_supported_targets_renderer_owned_stable_proof"
	if [[ "${#missing_renderer_owned_targets[@]}" -gt 0 ]]; then
		renderer_owned_stable_coverage="partial_renderer_owned_stable_proof"
	fi
	gate_status="validated"
	if [[ "${#stable_promotion_blockers[@]}" -gt 0 ]]; then
		gate_status="validated_with_target_blockers"
	fi
}

write_morph_rendered_beauty_gate_summary() {
	cat >"$summary_path" <<JSON
{
  "schema": "tetra.surface.morph-rendered-beauty.gate.v1",
  "status": $(json_string "$gate_status"),
  "release_scope": "surface-v1-linux-web",
  "surface_scope": "surface-morph-rendered-beauty-linux-web",
  "producer": "scripts/release/surface/morph-rendered-beauty-gate.sh",
  "git_head": $(json_string "$git_head"),
  "git_commit": $(json_string "$git_head"),
  "git_dirty": $git_dirty,
  "version": $(json_string "$version"),
  "host_os": $(json_string "$host_os"),
  "host_arch": $(json_string "$host_arch"),
  "generated_at_utc": $(json_string "$generated_at_utc"),
  "command_line": $(json_string "$command_line"),
  "source": $(json_string "$source_path"),
  "contract": "docs/spec/surface/morph/surface_morph_rendered_beauty_contract.json",
  "block_contract": "docs/spec/surface/surface_block_contract.json",
  "runtime_report": "runtime.json",
  "visual_report": "visual.json",
  "morph_rendered_beauty_report": "morph-rendered-beauty.json",
  "morph_to_pixels_report": "morph-to-pixels.json",
  "linux_runtime_report": "runtime-linux-x64-real-window.json",
  "linux_visual_report": "visual-linux-x64-real-window.json",
  "linux_morph_rendered_beauty_report": "morph-rendered-beauty-linux-x64-real-window.json",
  "linux_morph_to_pixels_report": "morph-to-pixels-linux-x64-real-window.json",
  "wasm_runtime_report": "runtime-wasm32-web-browser-canvas.json",
  "wasm_visual_report": "visual-wasm32-web-browser-canvas.json",
  "wasm_morph_rendered_beauty_report": "morph-rendered-beauty-wasm32-web-browser-canvas.json",
  "wasm_morph_to_pixels_report": "morph-to-pixels-wasm32-web-browser-canvas.json",
  "dev_workflow_report": "dev-workflow/surface-dev-workflow.json",
  "inspector_report": "inspector/surface-inspector.json",
  "template_smoke_report": "templates/surface-template-smoke.json",
  "reference_apps_report": "reference-apps/surface-reference-apps.json",
  "docs_claims_gate_log": "docs-claims/surface-docs-claims-gate.log",
  "target_matrix": [
    {
      "target": "headless",
      "status": "validated",
      "runtime_report": "runtime.json",
      "visual_report": "visual.json",
      "morph_rendered_beauty_report": "morph-rendered-beauty.json",
      "renderer_owned_stable_proof": $headless_renderer_owned,
      "product_claim": $product_claim
    },
    {
      "target": "linux-x64-real-window",
      "status": "validated",
      "runtime_report": "runtime-linux-x64-real-window.json",
      "visual_report": "visual-linux-x64-real-window.json",
      "morph_rendered_beauty_report": "morph-rendered-beauty-linux-x64-real-window.json",
      "renderer_owned_stable_proof": $linux_renderer_owned,
      "product_claim": $product_claim
    },
    {
      "target": "wasm32-web-browser-canvas",
      "status": "validated",
      "runtime_report": "runtime-wasm32-web-browser-canvas.json",
      "visual_report": "visual-wasm32-web-browser-canvas.json",
      "morph_rendered_beauty_report": "morph-rendered-beauty-wasm32-web-browser-canvas.json",
      "renderer_owned_stable_proof": $wasm_renderer_owned,
      "product_claim": $product_claim
    }
  ],
  "target_blockers": [],
  "stable_promotion_blockers": $stable_promotion_blockers_json,
  "renderer_owned_stable_targets": $renderer_owned_stable_targets_json,
  "bridge_owned_stable_targets": $bridge_owned_stable_targets_json,
  "coverage": {
    "morph_contract": "validated",
    "block_contract": "validated",
    "morph_flagship_runtime": "validated",
    "morph_linux_real_window_runtime": "validated",
    "morph_wasm_browser_canvas_runtime": "validated",
    "renderer_owned_stable_proof": $(json_string "$renderer_owned_stable_coverage"),
    "block_scene_snapshot": "validated",
    "render_command_stream": "validated",
    "frame_artifacts": "validated",
    "pixel_golden": "validated",
    "dev_workflow": "validated",
    "inspector": "validated",
    "templates": "validated",
    "reference_apps": "validated",
    "docs_claims": "validated",
    "artifact_hashes": "validated"
  },
  "negative_guards": {
    "no_react_runtime": true,
    "no_electron_runtime": true,
    "no_dom_ui": true,
    "no_css_runtime": true,
    "no_native_widgets": true,
    "self_golden_rejected": true,
    "metadata_only_rejected": true,
    "precomputed_product_frame_rejected": true,
    "target_blockers_do_not_create_product_claim": true
  },
  "product_claim": $product_claim,
  "final_signoff": $final_signoff,
  "pass": true
}
JSON
}

validate_morph_rendered_beauty_gate_required_reports() {
	local required_reports=(
		"runtime.json"
		"visual.json"
		"morph-rendered-beauty.json"
		"morph-to-pixels.json"
		"runtime-linux-x64-real-window.json"
		"visual-linux-x64-real-window.json"
		"morph-rendered-beauty-linux-x64-real-window.json"
		"morph-to-pixels-linux-x64-real-window.json"
		"runtime-wasm32-web-browser-canvas.json"
		"visual-wasm32-web-browser-canvas.json"
		"morph-rendered-beauty-wasm32-web-browser-canvas.json"
		"morph-to-pixels-wasm32-web-browser-canvas.json"
		"dev-workflow/surface-dev-workflow.json"
		"inspector/surface-inspector.json"
		"templates/surface-template-smoke.json"
		"reference-apps/surface-reference-apps.json"
		"docs-claims/surface-docs-claims-gate.log"
		"morph-rendered-beauty-gate-summary.json"
	)
	local report
	for report in "${required_reports[@]}"; do
		if [[ ! -s "$report_dir/$report" ]]; then
			printf 'error: required Surface Morph rendered beauty report missing: %s\n' \
				"$report_dir/$report" >&2
			exit 1
		fi
	done
}
