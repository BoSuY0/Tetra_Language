#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/surface/surface-package-smoke/helpers.sh
# Helper functions and report writer for surface-package-smoke.sh.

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

file_size() {
	wc -c <"$1" | tr -d ' '
}

verify_sha() {
	local path="$1"
	local expected="$2"
	local got
	got="$(sha256_file "$path")"
	if [[ "$got" != "$expected" ]]; then
		echo "surface_package_smoke: sha256 mismatch for $path: got $got want $expected" >&2
		exit 1
	fi
}

validate_surface_package_report_dir() {
	report_dir_arg="${report_dir%/}"
	report_dir="$report_dir_arg"
	if [[ -z "$report_dir" ]]; then
		surface_release_guard_reject "surface_package_smoke:" "--report-dir requires a value"
	fi
	if [[ "$report_dir" = /* || "$report_dir" == "." ||
		"$report_dir" == "./" || "$report_dir" == -* ]]; then
		surface_release_guard_reject_unsafe "surface_package_smoke:" "$report_dir"
	fi
	IFS='/' read -r -a report_parts <<<"$report_dir"
	local current="$repo_root"
	local part
	for part in "${report_parts[@]}"; do
		if [[ -z "$part" || "$part" == "." ]]; then
			continue
		fi
		if [[ "$part" == ".." ]]; then
			surface_release_guard_reject_unsafe "surface_package_smoke:" "$report_dir"
		fi
		current="$current/$part"
		if [[ -L "$current" ]]; then
			surface_release_guard_reject_symlink "surface_package_smoke:" "$report_dir"
		fi
	done
	report_dir_abs="$repo_root/$report_dir"
	if [[ -e "$report_dir_abs" && ! -d "$report_dir_abs" ]]; then
		surface_release_guard_reject \
		  "surface_package_smoke:" \
		  "refusing to use non-directory report path: $report_dir"
	fi
	mkdir -p "$report_dir_abs"
	report_dir="$(realpath --relative-to="$repo_root" "$report_dir_abs")"
}

validate_surface_package_inputs() {
	if [[ ! "$reference_app" =~ ^[a-z0-9][a-z0-9-]*$ ]]; then
		surface_release_guard_reject "surface_package_smoke:" "--app-id must be a lowercase slug"
	fi
	if [[ "$source_path" = /* || "$source_path" == *".."* || "$source_path" != *.tetra ]]; then
		surface_release_guard_reject_unsafe "surface_package_smoke:" "$source_path"
	fi
	if [[ ! -f "$source_path" ]]; then
		surface_release_guard_reject "surface_package_smoke:" "source does not exist: $source_path"
	fi
	if [[ ! "$expected_exit_code" =~ ^[0-9]+$ ]]; then
		surface_release_guard_reject "surface_package_smoke:" "--expected-exit-code must be numeric"
	fi
	if [[ "$expected_exit_code" -ne 0 ]]; then
		surface_release_guard_reject \
		  "surface_package_smoke:" \
		  "--expected-exit-code must be 0 for Surface package evidence"
	fi
}

write_surface_package_report() {
	cat >"$report_path" <<JSON
{
  "schema": "tetra.surface.package.v1",
  "model": "surface-package-v1",
  "release_scope": "surface-v1-linux-web",
  "producer": "scripts/release/surface/surface-package-smoke.sh",
  "source": $(json_string "$source_path"),
  "reference_app": $(json_string "$reference_app"),
  "package_format": "surface-app-package-v1",
  "format_version": 1,
  "artifact_root": $(json_string "$work_dir"),
  "packages": [
    {
      "target": "linux-x64",
      "kind": "linux-x64-tar.gz",
      "path": $(json_string "$linux_package"),
      "manifest_path": $(json_string "$linux_manifest"),
      "sha256": $(json_string "$linux_package_sha"),
      "asset_manifest_sha256": $(json_string "$asset_manifest_sha"),
      "source_sha256": $(json_string "$source_sha"),
      "build_sha256": $(json_string "$linux_build_sha"),
      "contains_executable": true,
      "contains_web_bundle": false,
      "local_only_assets": true,
      "pass": true
    },
    {
      "target": "wasm32-web",
      "kind": "wasm32-web-tar.gz",
      "path": $(json_string "$web_package"),
      "manifest_path": $(json_string "$web_manifest"),
      "sha256": $(json_string "$web_package_sha"),
      "asset_manifest_sha256": $(json_string "$asset_manifest_sha"),
      "source_sha256": $(json_string "$source_sha"),
      "build_sha256": $(json_string "$wasm_build_sha"),
      "contains_executable": false,
      "contains_web_bundle": true,
      "local_only_assets": true,
      "pass": true
    }
  ],
  "assets": [
    {
      "path": $(json_string "$icon_asset"),
      "kind": "icon",
      "sha256": $(json_string "$icon_sha"),
      "size_bytes": $icon_size,
      "local_only": true,
      "network_fetch_allowed": false,
      "pass": true
    },
    {
      "path": $(json_string "$theme_asset"),
      "kind": "theme",
      "sha256": $(json_string "$theme_sha"),
      "size_bytes": $theme_size,
      "local_only": true,
      "network_fetch_allowed": false,
      "pass": true
    }
  ],
  "install_smokes": [
    {
      "target": "linux-x64",
      "package_path": $(json_string "$linux_package"),
      "install_dir": $(json_string "$install_dir"),
      "installed_binary": $(json_string "$installed_binary"),
      "command": $(json_string "$installed_binary"),
      "exit_code": $install_exit_code,
      "expected_exit_code": $expected_exit_code,
      "artifact_hash_verified": true,
      "package_manifest_verified": true,
      "app_run": true,
      "pass": true
    }
  ],
  "web_bundles": [
    {
      "target": "wasm32-web",
      "package_path": $(json_string "$web_package"),
      "web_entry": $(json_string "$web_root/index.html"),
      "wasm_artifact": $(json_string "$web_root/$app_binary_name.wasm"),
      "loader_artifact": $(json_string "$web_root/$app_binary_name.mjs"),
      "browser_canvas_host": $(json_string "$web_canvas_host"),
      "command": $(json_string "tetra build --target wasm32-web -o $wasm_binary $source_path"),
      "artifact_hash_verified": true,
      "package_manifest_verified": true,
      "pass": true
    }
  ],
  "update_strategy": {
    "strategy": "hash-pinned-channel-manifest-v1",
    "manifest_format": "tetra.surface.update-channel.v1",
    "channel_manifest": $(json_string "$channel_manifest"),
    "current_version": "p23.0.0",
    "latest_version": "p23.0.0",
    "latest_package_path": $(json_string "$linux_package"),
    "latest_package_sha256": $(json_string "$linux_package_sha"),
    "package_hash_pinned": true,
    "rollback_manifest": $(json_string "$rollback_manifest"),
    "signature_required_for_stable_promotion": true,
    "auto_update_runtime_claim": false,
    "network_update_claim": false,
    "pass": true
  },
  "signing": {
    "status": "nonclaim",
    "signed": false,
    "notarized": false,
    "production_claim": false,
    "evidence": "",
    "blocked_reason": "platform signing keys and CI signing evidence are not present in this release"
  },
  "notarization": {
    "status": "nonclaim",
    "signed": false,
    "notarized": false,
    "production_claim": false,
    "evidence": "",
    "blocked_reason": "macOS notarization evidence is unavailable because macOS Surface target host is unsupported"
  },
  "negative_guards": {
    "no_react_runtime": true,
    "no_electron_runtime": true,
    "no_dom_app_ui_tree": true,
    "no_css_runtime": true,
    "no_user_js_app_logic": true,
    "no_remote_asset_fetch": true,
    "no_unsigned_signing_claim": true,
    "no_notarization_without_platform_evidence": true,
    "no_auto_update_without_runtime_evidence": true,
    "no_docs_only_package_claim": true,
    "install_run_required": true,
    "web_bundle_required": true,
    "artifact_hashes_required": true
  },
  "pass": true
}
JSON
}
