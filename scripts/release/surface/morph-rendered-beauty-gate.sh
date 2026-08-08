#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="reports/surface/morph-rendered-beauty-gate"
product_claim=false
final_signoff=false
original_args=("$@")

usage() {
	cat <<'USAGE'
Usage: bash scripts/release/surface/morph-rendered-beauty-gate.sh [--report-dir DIR] [--product-claim --final-signoff]

Runs the integrated Tetra Surface Morph rendered beauty evidence gate.
It proves the Morph flagship through the real Morph -> Block scene -> render
commands -> RGBA frame artifact -> separate pixel golden -> MRB report path,
then validates dev-loop, inspector, templates, reference apps, docs/claims, and
artifact hashes before product-slice consumption.
Product claim/final signoff are explicit promotion-mode flags and require a
clean checkout plus renderer-owned stable proof for every supported target.
USAGE
}

while [[ $# -gt 0 ]]; do
	case "$1" in
	--report-dir)
		if [[ $# -lt 2 ]]; then
			echo "error: --report-dir requires a value" >&2
			usage >&2
			exit 2
		fi
		report_dir="$2"
		shift 2
		;;
	--product-claim)
		product_claim=true
		shift
		;;
	--final-signoff)
		final_signoff=true
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		echo "error: unknown argument: $1" >&2
		usage >&2
		exit 2
		;;
	esac
done

cd "$repo_root"
source "$script_dir/report-dir-guard.sh"
source "$script_dir/morph-rendered-beauty-gate/helpers.sh"
if [[ -z "${GOTELEMETRY:-}" ]]; then
	export GOTELEMETRY=off
fi
if [[ -z "${GOCACHE:-}" ]]; then
	export GOCACHE="$repo_root/.cache/go-build-surface-morph-beauty-gate"
fi
if [[ -z "${GOTMPDIR:-}" ]]; then
	export GOTMPDIR="$repo_root/.cache/go-tmp-surface-morph-beauty-gate"
fi
mkdir -p "$GOCACHE" "$GOTMPDIR"

report_dir_arg="${report_dir%/}"
report_dir="$(
  surface_release_require_fresh_report_dir \
    "$report_dir_arg" \
    "$repo_root" \
    "surface_morph_rendered_beauty_gate:"
)"
report_dir_rel="$(realpath --relative-to="$repo_root" "$report_dir")"

source_path="examples/surface/morph_flagship/surface_morph_rendered_studio_shell.tetra"
runtime_report="$report_dir/runtime.json"
visual_report="$report_dir/visual.json"
mrb_report="$report_dir/morph-rendered-beauty.json"
morph_to_pixels_report="$report_dir/morph-to-pixels.json"
golden_dir="$report_dir/goldens/headless"
linux_runtime_report="$report_dir/runtime-linux-x64-real-window.json"
linux_visual_report="$report_dir/visual-linux-x64-real-window.json"
linux_mrb_report="$report_dir/morph-rendered-beauty-linux-x64-real-window.json"
linux_morph_to_pixels_report="$report_dir/morph-to-pixels-linux-x64-real-window.json"
linux_golden_dir="$report_dir/goldens/linux-x64-real-window"
wasm_runtime_report="$report_dir/runtime-wasm32-web-browser-canvas.json"
wasm_visual_report="$report_dir/visual-wasm32-web-browser-canvas.json"
wasm_mrb_report="$report_dir/morph-rendered-beauty-wasm32-web-browser-canvas.json"
wasm_morph_to_pixels_report="$report_dir/morph-to-pixels-wasm32-web-browser-canvas.json"
wasm_golden_dir="$report_dir/goldens/wasm32-web-browser-canvas"
dev_dir="$report_dir/dev-workflow"
inspector_dir="$report_dir/inspector"
template_dir="$report_dir/templates"
reference_dir="$report_dir_rel/reference-apps"
docs_claims_dir="$report_dir/docs-claims"
summary_path="$report_dir/morph-rendered-beauty-gate-summary.json"

git_head="$(git rev-parse HEAD 2>/dev/null || echo unknown)"
git_dirty=false
if ! git diff --quiet 2>/dev/null || \
  ! git diff --cached --quiet 2>/dev/null || \
  [[ -n "$(git ls-files --others --exclude-standard 2>/dev/null)" ]]; then
	git_dirty=true
fi
if [[ "$final_signoff" == true && "$product_claim" != true ]]; then
	echo "error: --final-signoff requires --product-claim" >&2
	exit 1
fi
if [[ "$product_claim" == true && "$final_signoff" != true ]]; then
	echo "error: --product-claim requires --final-signoff" >&2
	exit 1
fi
if [[ "$product_claim" == true && "$git_dirty" == true ]]; then
	echo "error: --product-claim requires a clean checkout; current git_dirty=true" >&2
	exit 1
fi
version="$(go list -m 2>/dev/null || echo tetra_language)"
host_os="$(go env GOOS 2>/dev/null || uname -s)"
host_arch="$(go env GOARCH 2>/dev/null || uname -m)"
generated_at_utc="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
formatted_args="$(format_command "${original_args[@]}")"
command_line="bash scripts/release/surface/morph-rendered-beauty-gate.sh"
if [[ -n "$formatted_args" ]]; then
	command_line+=" $formatted_args"
fi

mkdir -p "$golden_dir" "$linux_golden_dir" "$wasm_golden_dir" "$docs_claims_dir"
mrb_signoff_args=()
if [[ "$product_claim" == true ]]; then
	mrb_signoff_args+=("--morph-rendered-beauty-product-claim")
fi
if [[ "$final_signoff" == true ]]; then
	mrb_signoff_args+=("--morph-rendered-beauty-final-signoff")
fi

go run ./tools/cmd/validate-surface-morph-rendered-beauty \
	--contract docs/spec/surface/morph/surface_morph_rendered_beauty_contract.json
go run ./tools/cmd/validate-surface-block-contract \
	--contract docs/spec/surface/surface_block_contract.json

go run ./tools/cmd/surface-runtime-smoke \
	--mode headless-morph \
	--source "$source_path" \
	--report "$runtime_report"
go run ./tools/cmd/validate-surface-morph-report \
	--report "$runtime_report" \
	--same-commit "$git_head"
go run ./tools/cmd/validate-surface-block-contract --report "$runtime_report"

artifact_dir="$report_dir/surface-headless-morph-artifacts"
write_drift_golden \
  "$artifact_dir/surface-morph-rendered-beauty-frame-order-1-initial.rgba" \
  "$golden_dir/order-1-initial.rgba"
write_drift_golden \
  "$artifact_dir/surface-morph-rendered-beauty-frame-order-2-focused.rgba" \
  "$golden_dir/order-2-focused.rgba"
write_drift_golden \
  "$artifact_dir/surface-morph-rendered-beauty-frame-order-3-motion.rgba" \
  "$golden_dir/order-3-motion.rgba"

go run ./tools/cmd/surface-visual-diff \
	--runtime-report "$runtime_report" \
	--required-target headless \
	--golden-artifact "$source_path,headless,1,$golden_dir/order-1-initial.rgba" \
	--golden-artifact "$source_path,headless,2,$golden_dir/order-2-focused.rgba" \
	--golden-artifact "$source_path,headless,3,$golden_dir/order-3-motion.rgba" \
	--out "$visual_report"
go run ./tools/cmd/validate-surface-visual-report --report "$visual_report"

go run ./tools/cmd/surface-runtime-smoke \
	--mode headless-morph \
	--source "$source_path" \
	--report "$runtime_report" \
	--visual-report "$visual_report" \
	--morph-rendered-beauty-report "$mrb_report" \
	"${mrb_signoff_args[@]}"
go run ./tools/cmd/validate-surface-morph-rendered-beauty \
	--report "$mrb_report" \
	--morph-to-pixels-chain-out "$morph_to_pixels_report"

go run ./tools/cmd/surface-runtime-smoke \
	--mode linux-x64-real-window-morph \
	--source "$source_path" \
	--report "$linux_runtime_report"
go run ./tools/cmd/validate-surface-morph-report \
	--report "$linux_runtime_report" \
	--same-commit "$git_head"
go run ./tools/cmd/validate-surface-block-contract --report "$linux_runtime_report"

linux_artifact_dir="$report_dir/surface-linux-x64-real-window-morph-artifacts"
write_drift_golden \
  "$linux_artifact_dir/surface-morph-real-window-frame-order-1.rgba" \
  "$linux_golden_dir/order-1-initial.rgba"
write_drift_golden \
  "$linux_artifact_dir/surface-morph-real-window-frame-order-5.rgba" \
  "$linux_golden_dir/order-5-active.rgba"

go run ./tools/cmd/surface-visual-diff \
	--runtime-report "$linux_runtime_report" \
	--required-target linux-x64-real-window \
	--golden-artifact "$source_path,linux-x64-real-window,1,$linux_golden_dir/order-1-initial.rgba" \
	--golden-artifact "$source_path,linux-x64-real-window,5,$linux_golden_dir/order-5-active.rgba" \
	--out "$linux_visual_report"
go run ./tools/cmd/validate-surface-visual-report --report "$linux_visual_report"

go run ./tools/cmd/surface-runtime-smoke \
	--mode linux-x64-real-window-morph \
	--source "$source_path" \
	--report "$linux_runtime_report" \
	--visual-report "$linux_visual_report" \
	--morph-rendered-beauty-report "$linux_mrb_report" \
	"${mrb_signoff_args[@]}"
go run ./tools/cmd/validate-surface-morph-rendered-beauty \
	--report "$linux_mrb_report" \
	--morph-to-pixels-chain-out "$linux_morph_to_pixels_report"

go run ./tools/cmd/surface-runtime-smoke \
	--mode wasm32-web-browser-canvas-morph \
	--source "$source_path" \
	--report "$wasm_runtime_report"
go run ./tools/cmd/validate-surface-morph-report \
	--report "$wasm_runtime_report" \
	--same-commit "$git_head"
go run ./tools/cmd/validate-surface-block-contract --report "$wasm_runtime_report"

wasm_artifact_dir="$report_dir/surface-wasm32-web-browser-canvas-morph-artifacts"
write_drift_golden \
  "$wasm_artifact_dir/surface-browser-canvas-frame-order-1.rgba" \
  "$wasm_golden_dir/order-1-initial.rgba"
write_drift_golden \
  "$wasm_artifact_dir/surface-browser-canvas-frame-order-5.rgba" \
  "$wasm_golden_dir/order-5-focused.rgba"

wasm_golden_order_1="$source_path,wasm32-web-browser-canvas,1,"
wasm_golden_order_1+="$wasm_golden_dir/order-1-initial.rgba"
wasm_golden_order_5="$source_path,wasm32-web-browser-canvas,5,"
wasm_golden_order_5+="$wasm_golden_dir/order-5-focused.rgba"

go run ./tools/cmd/surface-visual-diff \
	--runtime-report "$wasm_runtime_report" \
	--required-target wasm32-web-browser-canvas \
	--golden-artifact "$wasm_golden_order_1" \
	--golden-artifact "$wasm_golden_order_5" \
	--out "$wasm_visual_report"
go run ./tools/cmd/validate-surface-visual-report --report "$wasm_visual_report"

go run ./tools/cmd/surface-runtime-smoke \
	--mode wasm32-web-browser-canvas-morph \
	--source "$source_path" \
	--report "$wasm_runtime_report" \
	--visual-report "$wasm_visual_report" \
	--morph-rendered-beauty-report "$wasm_mrb_report" \
	"${mrb_signoff_args[@]}"
go run ./tools/cmd/validate-surface-morph-rendered-beauty \
	--report "$wasm_mrb_report" \
	--morph-to-pixels-chain-out "$wasm_morph_to_pixels_report"

bash scripts/release/surface/surface-dev-workflow-smoke.sh --report-dir "$dev_dir"
go run ./tools/cmd/validate-surface-dev-workflow --report "$dev_dir/surface-dev-workflow.json"

bash scripts/release/surface/surface-inspector-smoke.sh --report-dir "$inspector_dir"
go run ./tools/cmd/validate-surface-inspector --report "$inspector_dir/surface-inspector.json"

bash scripts/release/surface/surface-template-smoke.sh --report-dir "$template_dir"
go run ./tools/cmd/validate-surface-template-smoke --report "$template_dir/surface-template-smoke.json"

bash scripts/release/surface/surface-reference-apps-smoke.sh --report-dir "$reference_dir"
go run ./tools/cmd/validate-surface-reference-apps --report "$reference_dir/surface-reference-apps.json"

docs_claims_log="$docs_claims_dir/surface-docs-claims-gate.log"
bash scripts/release/surface/surface-docs-claims-gate.sh \
	--report-dir "$report_dir" \
	>"$docs_claims_log"
printf "surface docs claims gate validated for %s\n" "$report_dir" >>"$docs_claims_log"

prepare_morph_rendered_beauty_gate_summary_state
write_morph_rendered_beauty_gate_summary
validate_morph_rendered_beauty_gate_required_reports

go run ./tools/cmd/validate-artifact-hashes \
	--write \
	--root "$report_dir" \
	--out "$report_dir/artifact-hashes.json"
go run ./tools/cmd/validate-artifact-hashes --manifest "$report_dir/artifact-hashes.json"

echo "Surface Morph rendered beauty gate reports: $report_dir"
echo "Surface Morph rendered beauty report: $mrb_report"
echo "Surface Morph rendered beauty gate summary: $summary_path"
echo "Surface Morph rendered beauty gate artifact hashes: $report_dir/artifact-hashes.json"
