package surface_release_smoke

import "testing"

func TestReleaseSurfaceBrowserAndWindowSmokeScriptsDocumentReleaseGates(t *testing.T) {
	root := repoRoot(t)
	assertSurfaceScripts(t, root, []scriptCase{
		{
			name: "surface-wasm32-web-release-browser-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-release-browser-smoke.sh"),
				"surface-wasm32-web-release-browser.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-release-browser",
				"--source examples/surface/release/surface_release_form.tetra",
				"surface-release-form.wasm",
				"go run ./tools/cmd/validate-wasm-imports",
				"go run ./tools/cmd/validate-surface-runtime",
				"wasm32-web-browser-canvas-release-v1",
				"browser accessibility snapshot/mirror",
				"Node-only",
			},
		},
		{
			name: "surface-linux-x64-release-window-smoke.sh",
			want: []string{
				usage("surface-linux-x64-release-window-smoke.sh"),
				"surface-linux-x64-release-window.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-release-window",
				"--source examples/surface/release/surface_release_form.tetra",
				"linux-x64-release-window-v1",
				"wayland-shm-rgba-release-v1",
				"go run ./tools/cmd/validate-surface-runtime",
				"clipboard",
				"composition",
				"accessibility bridge",
				"memfd starter",
			},
		},
	})
}

func TestReleaseSurfaceAccessibilitySmokeScriptsDocumentReleaseAndMetadataGates(t *testing.T) {
	root := repoRoot(t)
	assertSurfaceScripts(t, root, []scriptCase{
		{
			name: "surface-headless-release-accessibility-smoke.sh",
			want: []string{
				usage("surface-headless-release-accessibility-smoke.sh"),
				"surface-headless-release-accessibility.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless-release-accessibility",
				"--source examples/surface/release/surface_release_accessibility.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"tetra.surface.accessibility-tree.v1",
				"platform-bridge-v1",
			},
		},
		{
			name: "surface-linux-x64-release-accessibility-smoke.sh",
			want: []string{
				usage("surface-linux-x64-release-accessibility-smoke.sh"),
				"surface-linux-x64-release-accessibility.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-release-accessibility",
				"--source examples/surface/release/surface_release_accessibility.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"linux_accessibility_host_bridge_v1",
				"linux accessibility platform probe",
			},
		},
		{
			name: "surface-wasm32-web-release-accessibility-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-release-accessibility-smoke.sh"),
				"surface-wasm32-web-release-accessibility.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-release-accessibility",
				"--source examples/surface/release/surface_release_accessibility.tetra",
				"surface-release-accessibility.wasm",
				"go run ./tools/cmd/validate-wasm-imports",
				"go run ./tools/cmd/validate-surface-runtime",
				"browser accessibility snapshot/mirror",
				"Node-only",
			},
		},
		{
			name: "surface-headless-accessibility-metadata-smoke.sh",
			want: []string{
				usage("surface-headless-accessibility-metadata-smoke.sh"),
				"surface-headless-accessibility-metadata.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless-accessibility-metadata",
				"--source examples/surface/toolkit/surface_accessibility_settings.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"tetra.surface.accessibility-tree.v1",
				"platform accessibility",
			},
		},
		{
			name: "surface-linux-x64-real-window-accessibility-metadata-smoke.sh",
			want: []string{
				usage("surface-linux-x64-real-window-accessibility-metadata-smoke.sh"),
				"surface-linux-x64-real-window-accessibility-metadata.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-real-window-accessibility-metadata",
				"--source examples/surface/toolkit/surface_accessibility_settings.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"native window/input",
				"tetra.surface.accessibility-tree.v1",
			},
		},
		{
			name: "surface-wasm32-web-browser-canvas-accessibility-metadata-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-browser-canvas-accessibility-metadata-smoke.sh"),
				"surface-wasm32-web-browser-canvas-accessibility-metadata.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-browser-canvas-accessibility-metadata",
				"--source examples/surface/toolkit/surface_accessibility_settings.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"browser canvas",
				"tetra.surface.accessibility-tree.v1",
				"Node-only",
			},
		},
	})
}
