#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/surface/release-gate/reporting.sh
# Reporting helpers for scripts/release/surface/release-gate.sh.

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

write_surface_target_host_status_reports() {
	local macos_target_host_status_path="$1"
	local windows_target_host_status_path="$2"
	local host_os="$3"
	local host_arch="$4"

	cat >"$macos_target_host_status_path" <<JSON
{
  "schema": "tetra.surface.target-host-status.v1",
  "target": "macos-x64",
  "status": "unsupported",
  "tier": "UNSUPPORTED",
  "release_scope": "surface-v1-linux-web",
  "source": "scripts/release/surface/release-gate.sh",
  "host_os": $(json_string "$host_os"),
  "host_arch": $(json_string "$host_arch"),
  "reason": "macOS target-host Surface v1 evidence is missing; build-only evidence is excluded",
  "production_claim": false,
  "experimental": false,
  "target_host_evidence": false,
  "build_only_evidence": false,
  "build_only_promotion": false,
  "linux_substitute": false,
  "ci_artifact_required": true,
  "required_evidence": {
    "real_window": false,
    "native_input": false,
    "clipboard": false,
    "dpi_scaling": false,
    "accessibility_snapshot": false,
    "app_shell": false
  },
  "unsupported_claims": [
    "macos-real-window-surface",
    "macos-production-surface-nonclaim",
    "macos-target-host-runtime",
    "build-only-macos-surface-runtime",
    "linux-substitute-macos-surface-runtime"
  ],
  "negative_guards": {
    "no_linux_substitute": true,
    "no_build_only_promotion": true,
    "no_production_claim": true,
    "no_docs_only_evidence": true,
    "no_copied_report": true,
    "ci_artifact_required": true
  }
}
JSON

	cat >"$windows_target_host_status_path" <<JSON
{
  "schema": "tetra.surface.target-host-status.v1",
  "target": "windows-x64",
  "status": "unsupported",
  "tier": "UNSUPPORTED",
  "release_scope": "surface-v1-linux-web",
  "source": "scripts/release/surface/release-gate.sh",
  "host_os": $(json_string "$host_os"),
  "host_arch": $(json_string "$host_arch"),
  "reason": "Windows target-host Surface v1 evidence is missing; build-only evidence is excluded",
  "production_claim": false,
  "experimental": false,
  "target_host_evidence": false,
  "build_only_evidence": false,
  "build_only_promotion": false,
  "linux_substitute": false,
  "ci_artifact_required": true,
  "required_evidence": {
    "real_window": false,
    "native_input": false,
    "clipboard": false,
    "dpi_scaling": false,
    "accessibility_snapshot": false,
    "app_shell": false
  },
  "unsupported_claims": [
    "windows-real-window-surface",
    "windows-production-surface-nonclaim",
    "windows-target-host-runtime",
    "build-only-windows-surface-runtime",
    "linux-substitute-windows-surface-runtime"
  ],
  "negative_guards": {
    "no_linux_substitute": true,
    "no_build_only_promotion": true,
    "no_production_claim": true,
    "no_docs_only_evidence": true,
    "no_copied_report": true,
    "ci_artifact_required": true
  }
}
JSON
}
