#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="reports/surface/package"
source_path="examples/surface/reference_core/surface_reference_command_palette.tetra"
reference_app="command-palette"
app_title="Surface command palette"
expected_exit_code="0"

usage() {
	cat <<'USAGE'
Usage: bash scripts/release/surface/surface-package-smoke.sh [--report-dir DIR] [--source PATH] [--app-id ID] [--app-title TITLE] [--expected-exit-code N]

Builds deterministic Surface app package evidence for surface-v1-linux-web.
By default it packages the command-palette reference app. It can also package a
named Surface app source such as the Morph-rendered Tetra Studio Shell flagship
with --source examples/surface/morph_flagship/surface_morph_rendered_studio_shell.tetra
--app-id studio-shell --app-title "Tetra Studio Shell" --expected-exit-code 0.
The smoke writes linux-x64 and wasm32-web tar.gz artifacts, records local asset
hashes, unpacks and runs the linux-x64 package, writes a hash-pinned update
channel manifest, and records signing, notarization, automatic update, React,
Electron, DOM app UI, CSS runtime, remote asset, and user JavaScript app logic
nonclaims.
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
	--source)
		if [[ $# -lt 2 ]]; then
			echo "error: --source requires a value" >&2
			usage >&2
			exit 2
		fi
		source_path="$2"
		shift 2
		;;
	--app-id)
		if [[ $# -lt 2 ]]; then
			echo "error: --app-id requires a value" >&2
			usage >&2
			exit 2
		fi
		reference_app="$2"
		shift 2
		;;
	--app-title)
		if [[ $# -lt 2 ]]; then
			echo "error: --app-title requires a value" >&2
			usage >&2
			exit 2
		fi
		app_title="$2"
		shift 2
		;;
	--expected-exit-code)
		if [[ $# -lt 2 ]]; then
			echo "error: --expected-exit-code requires a value" >&2
			usage >&2
			exit 2
		fi
		expected_exit_code="$2"
		shift 2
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
# shellcheck source=scripts/release/surface/surface-package-smoke/helpers.sh
source "$script_dir/surface-package-smoke/helpers.sh"
if [[ -z "${GOCACHE:-}" ]]; then
	export GOCACHE="$repo_root/.cache/go-build-surface-package"
fi
mkdir -p "$GOCACHE"

validate_surface_package_report_dir
validate_surface_package_inputs

app_binary_name="surface-$reference_app"
linux_package_name="$app_binary_name-linux-x64"
web_package_name="$app_binary_name-wasm32-web"

report_path="$report_dir/surface-package.json"
work_dir="$report_dir/surface-package-work"
packages_dir="$report_dir/surface-packages"
install_dir="$report_dir/surface-install/linux-x64"
updates_dir="$report_dir/surface-updates"
for owned_path in "$report_path" "$work_dir" "$packages_dir" "$install_dir" "$updates_dir"; do
	if [[ -e "$owned_path" ]]; then
		echo "surface_package_smoke: refusing to reuse existing package artifact path: $owned_path" >&2
		exit 2
	fi
done
mkdir -p "$work_dir/build" "$work_dir/assets" "$packages_dir" "$install_dir" "$updates_dir"

linux_binary="$work_dir/build/$linux_package_name"
wasm_binary="$work_dir/build/$app_binary_name.wasm"
wasm_loader="${wasm_binary%.wasm}.mjs"

for forbidden_pattern in \
	'React' \
	'Electron' \
	'Chromium' \
	'DOM' \
	'CSS' \
	'JavaScript' \
	'platform_widget' \
	'native_widget' \
	'platform widget' \
	'native widget' \
	'lib\.core\.component' \
	'lib\.core\.widgets'; do
	if rg -n "$forbidden_pattern" "$source_path" >"$work_dir/source-scan.txt"; then
		echo "surface_package_smoke: forbidden package/runtime vocabulary: $source_path" >&2
		cat "$work_dir/source-scan.txt" >&2
		exit 1
	fi
done
: >"$work_dir/source-scan.txt"

go run ./cli/cmd/tetra check "$source_path"
go run ./cli/cmd/tetra build --target linux-x64 -o "$linux_binary" "$source_path"
go run ./cli/cmd/tetra build --target wasm32-web -o "$wasm_binary" "$source_path"
set +e
go run ./cli/cmd/tetra run --target linux-x64 "$source_path"
preinstall_exit_code="$?"
set -e
preinstall_expected_exit_code="$expected_exit_code"
if [[ "$preinstall_exit_code" -ne "$preinstall_expected_exit_code" ]]; then
	echo "surface_package_smoke: preinstall exit $preinstall_exit_code," \
		"want $preinstall_expected_exit_code for $source_path" >&2
	exit 1
fi
if [[ ! -s "$wasm_loader" ]]; then
	echo "surface_package_smoke: wasm32-web compiler-owned loader missing: $wasm_loader" >&2
	exit 1
fi

source_sha="$(sha256_file "$source_path")"
linux_build_sha="$(sha256_file "$linux_binary")"
wasm_build_sha="$(sha256_file "$wasm_binary")"

icon_asset="$work_dir/assets/app-icon.txt"
theme_asset="$work_dir/assets/theme-manifest.json"
cat >"$icon_asset" <<'ASSET'
surface-package-icon-v1
ASSET
cat >"$theme_asset" <<'JSON'
{"schema":"tetra.surface.package-theme.v1","tokens":["surface.bg","surface.fg","accent.primary"],"local_only":true}
JSON
icon_sha="$(sha256_file "$icon_asset")"
theme_sha="$(sha256_file "$theme_asset")"
icon_size="$(file_size "$icon_asset")"
theme_size="$(file_size "$theme_asset")"

asset_manifest="$work_dir/assets/asset-manifest.json"
cat >"$asset_manifest" <<JSON
{
  "schema": "tetra.surface.package-assets.v1",
  "local_only": true,
  "network_fetch_allowed": false,
  "assets": [
    {"path": $(json_string "$icon_asset"), "kind": "icon", "sha256": $(json_string "$icon_sha"), "size_bytes": $icon_size},
    {"path": $(json_string "$theme_asset"), "kind": "theme", "sha256": $(json_string "$theme_sha"), "size_bytes": $theme_size}
  ]
}
JSON
asset_manifest_sha="$(sha256_file "$asset_manifest")"

linux_root="$work_dir/linux-x64/$linux_package_name"
linux_manifest="$work_dir/linux-x64/package-manifest.json"
mkdir -p "$linux_root/bin" "$linux_root/src" "$linux_root/assets"
install -m 0755 "$linux_binary" "$linux_root/bin/$app_binary_name"
cp "$source_path" "$linux_root/src/main.tetra"
cp "$icon_asset" "$theme_asset" "$asset_manifest" "$linux_root/assets/"
cat >"$linux_manifest" <<JSON
{
  "schema": "tetra.surface.package-manifest.v1",
  "package_format": "surface-app-package-v1",
  "target": "linux-x64",
  "source": $(json_string "$source_path"),
  "reference_app": $(json_string "$reference_app"),
  "entry": $(json_string "bin/$app_binary_name"),
  "source_sha256": $(json_string "$source_sha"),
  "build_sha256": $(json_string "$linux_build_sha"),
  "asset_manifest_sha256": $(json_string "$asset_manifest_sha"),
  "local_only_assets": true
}
JSON
cp "$linux_manifest" "$linux_root/package-manifest.json"
linux_package="$packages_dir/$linux_package_name.tar.gz"
(
	cd "$work_dir/linux-x64"
	tar \
		--sort=name \
		--owner=0 \
		--group=0 \
		--numeric-owner \
		--mtime="UTC 2026-06-06" \
		-czf "../../surface-packages/$linux_package_name.tar.gz" \
		"$linux_package_name"
)
linux_package_sha="$(sha256_file "$linux_package")"

web_root="$work_dir/wasm32-web/$web_package_name"
web_manifest="$work_dir/wasm32-web/package-manifest.json"
web_entry="$work_dir/wasm32-web/index.html"
web_canvas_host="$web_root/surface-browser-canvas-host.mjs"
web_canvas_host_helpers="$web_root/surface_browser_canvas_host"
mkdir -p "$web_root" "$web_root/assets" "$web_canvas_host_helpers"
cp "$wasm_binary" "$web_root/$app_binary_name.wasm"
cp "$wasm_loader" "$web_root/$app_binary_name.mjs"
cp scripts/tools/surface_browser_canvas_host.mjs "$web_canvas_host"
cp scripts/tools/surface_browser_canvas_host/*.mjs "$web_canvas_host_helpers/"
cp "$icon_asset" "$theme_asset" "$asset_manifest" "$web_root/assets/"
cat >"$web_entry" <<HTML
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>$app_title</title>
  <style>
    html, body { margin: 0; min-height: 100%; background: #12161d; color: #d9e2ec; font-family: ui-sans-serif, system-ui, sans-serif; }
    main { min-height: 100vh; display: grid; place-items: center; gap: 12px; padding: 24px; box-sizing: border-box; }
    canvas { display: block; width: min(100%, 960px); height: auto; border: 1px solid #3f5368; background: #0b1016; image-rendering: pixelated; }
    #surface-status { margin: 0; color: #9fb3c8; font: 13px/1.5 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
  </style>
</head>
<body>
  <main>
    <canvas id="surface-canvas" width="800" height="480"></canvas>
    <pre id="surface-status">starting Tetra Surface canvas...</pre>
  </main>
  <script type="module">
    import { runSurfaceBrowserCanvas } from "./surface-browser-canvas-host.mjs";
    const canvas = document.getElementById("surface-canvas");
    const status = document.getElementById("surface-status");
    try {
      const trace = await runSurfaceBrowserCanvas({
        wasmURL: new URL("./$app_binary_name.wasm", import.meta.url),
        canvas,
        scenario: "$reference_app"
      });
      status.textContent = "tetra_main exit=" + (trace.app_exit_code | 0) + " frames=" + (trace.frames || []).length;
    } catch (err) {
      status.textContent = String(err && err.stack ? err.stack : err);
      throw err;
    }
  </script>
</body>
</html>
HTML
cp "$web_entry" "$web_root/index.html"
cat >"$web_manifest" <<JSON
{
  "schema": "tetra.surface.package-manifest.v1",
  "package_format": "surface-app-package-v1",
  "target": "wasm32-web",
  "source": $(json_string "$source_path"),
  "reference_app": $(json_string "$reference_app"),
  "entry": "index.html",
  "wasm": $(json_string "$app_binary_name.wasm"),
  "loader": $(json_string "$app_binary_name.mjs"),
  "browser_canvas_host": "surface-browser-canvas-host.mjs",
  "source_sha256": $(json_string "$source_sha"),
  "build_sha256": $(json_string "$wasm_build_sha"),
  "asset_manifest_sha256": $(json_string "$asset_manifest_sha"),
  "local_only_assets": true,
  "user_js_app_logic": false
}
JSON
cp "$web_manifest" "$web_root/package-manifest.json"
web_package="$packages_dir/$web_package_name.tar.gz"
(
	cd "$work_dir/wasm32-web"
	tar \
		--sort=name \
		--owner=0 \
		--group=0 \
		--numeric-owner \
		--mtime="UTC 2026-06-06" \
		-czf "../../surface-packages/$web_package_name.tar.gz" \
		"$web_package_name"
)
web_package_sha="$(sha256_file "$web_package")"

verify_sha "$linux_package" "$linux_package_sha"
verify_sha "$web_package" "$web_package_sha"
verify_sha "$asset_manifest" "$asset_manifest_sha"

tar -xzf "$linux_package" -C "$install_dir"
installed_binary="$install_dir/$linux_package_name/bin/$app_binary_name"
if [[ ! -x "$installed_binary" ]]; then
	echo "surface_package_smoke: installed binary missing or not executable: $installed_binary" >&2
	exit 1
fi
set +e
"$installed_binary"
install_exit_code="$?"
set -e
if [[ "$install_exit_code" -ne "$expected_exit_code" ]]; then
	echo "surface_package_smoke: installed exit $install_exit_code," \
		"want $expected_exit_code for $installed_binary" >&2
	exit 1
fi

if [[ ! -s "$install_dir/$linux_package_name/package-manifest.json" ]]; then
	echo "surface_package_smoke: installed package manifest missing" >&2
	exit 1
fi
if [[ ! -s "$web_root/package-manifest.json" || ! -s "$web_root/index.html" || ! -s "$web_root/$app_binary_name.wasm" || ! -s "$web_root/$app_binary_name.mjs" || ! -s "$web_canvas_host" ]]; then
	echo "surface_package_smoke: web package bundle is incomplete" >&2
	exit 1
fi

channel_manifest="$updates_dir/channel.json"
rollback_manifest="$updates_dir/rollback.json"
cat >"$channel_manifest" <<JSON
{
  "schema": "tetra.surface.update-channel.v1",
  "strategy": "hash-pinned-channel-manifest-v1",
  "channel": "local-stable-scoped",
  "current_version": "p23.0.0",
  "latest_version": "p23.0.0",
  "latest_package": {
    "target": "linux-x64",
    "path": $(json_string "$linux_package"),
    "sha256": $(json_string "$linux_package_sha")
  },
  "signature_required_for_stable_promotion": true,
  "auto_update_runtime_claim": false,
  "network_update_claim": false
}
JSON
cat >"$rollback_manifest" <<JSON
{
  "schema": "tetra.surface.update-rollback.v1",
  "strategy": "hash-pinned-channel-manifest-v1",
  "rollback_version": "p23.0.0",
  "package": {
    "path": $(json_string "$linux_package"),
    "sha256": $(json_string "$linux_package_sha")
  }
}
JSON

write_surface_package_report

go run ./tools/cmd/validate-surface-package --report "$report_path"
go run ./tools/cmd/validate-artifact-hashes \
	--write \
	--root "$report_dir" \
	--out "$report_dir/artifact-hashes.json"
go run ./tools/cmd/validate-artifact-hashes --manifest "$report_dir/artifact-hashes.json"

echo "Surface package report: $report_path"
echo "Surface linux package: $linux_package"
echo "Surface web package: $web_package"
echo "Surface update channel manifest: $channel_manifest"
