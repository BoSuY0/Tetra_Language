package surface_release_smoke

import "testing"

func TestReleaseSurfaceBlockSystemSmokeScriptsDocumentBlockEvidence(t *testing.T) {
	root := repoRoot(t)
	assertSurfaceScripts(t, root, []scriptCase{
		{
			name: "surface-headless-block-system-smoke.sh",
			want: []string{
				usage("surface-headless-block-system-smoke.sh"),
				"surface-headless-block-system.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless-block-system",
				"--source examples/surface/block_core/surface_block_system.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"go run ./tools/cmd/validate-surface-block-examples",
				"surface-block-examples.json",
				"examples/surface/block_apps/surface_block_command_palette.tetra",
				"examples/surface/block_apps/surface_block_project_dashboard.tetra",
				"examples/surface/block_apps/surface_block_settings.tetra",
				"examples/surface/block_apps/surface_block_editor_shell.tetra",
				"examples/surface/block_apps/surface_block_glass_panel.tetra",
				"tetra.surface.block-system.v1",
				"golden/checksum",
			},
		},
		{
			name: "surface-linux-x64-real-window-block-system-smoke.sh",
			want: []string{
				usage("surface-linux-x64-real-window-block-system-smoke.sh"),
				"surface-block-system-linux-x64.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-real-window-block-system",
				"--source examples/surface/block_core/surface_block_system.tetra",
				"go run ./tools/cmd/validate-surface-block-report",
				"real Linux window",
				"tetra.surface.block-system.v1",
				"WAYLAND_DISPLAY",
				"blocked",
			},
		},
		{
			name: "surface-wasm32-web-browser-canvas-block-system-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-browser-canvas-block-system-smoke.sh"),
				"surface-block-system-wasm32-web.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-browser-canvas-block-system",
				"--source examples/surface/block_core/surface_block_system.tetra",
				"go run ./tools/cmd/validate-wasm-imports",
				"go run ./tools/cmd/validate-surface-block-report",
				"browser canvas",
				"RGBA readback",
				"compiler-owned loader",
				"no user JS",
				"no DOM UI",
				"Node-only",
			},
		},
	})
}

func TestReleaseSurfaceToolkitSmokeScriptsDocumentMinimalReuseAndReleaseGates(t *testing.T) {
	root := repoRoot(t)
	assertSurfaceScripts(t, root, []scriptCase{
		{
			name: "surface-headless-minimal-toolkit-smoke.sh",
			want: []string{
				usage("surface-headless-minimal-toolkit-smoke.sh"),
				"surface-headless-minimal-toolkit.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless-minimal-toolkit",
				"--source examples/surface/toolkit/surface_toolkit_form.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"tetra.surface.toolkit.v1",
				"minimal-widgets-v1",
			},
		},
		{
			name: "surface-linux-x64-real-window-minimal-toolkit-smoke.sh",
			want: []string{
				usage("surface-linux-x64-real-window-minimal-toolkit-smoke.sh"),
				"surface-linux-x64-real-window-minimal-toolkit.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-real-window-minimal-toolkit",
				"--source examples/surface/toolkit/surface_toolkit_form.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"real Linux window",
				"tetra.surface.toolkit.v1",
			},
		},
		{
			name: "surface-wasm32-web-browser-canvas-minimal-toolkit-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-browser-canvas-minimal-toolkit-smoke.sh"),
				"surface-wasm32-web-browser-canvas-minimal-toolkit.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-browser-canvas-minimal-toolkit",
				"--source examples/surface/toolkit/surface_toolkit_form.tetra",
				"go run ./tools/cmd/validate-wasm-imports",
				"go run ./tools/cmd/validate-surface-runtime",
				"browser canvas",
				"tetra.surface.toolkit.v1",
				"Node-only",
			},
		},
		{
			name: "surface-headless-toolkit-reuse-smoke.sh",
			want: []string{
				usage("surface-headless-toolkit-reuse-smoke.sh"),
				"surface-headless-toolkit-reuse.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless-toolkit-reuse",
				"--source examples/surface/toolkit/surface_toolkit_settings.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"tetra.surface.toolkit.v1",
				"toolkit-reuse-v1",
			},
		},
		{
			name: "surface-linux-x64-real-window-toolkit-reuse-smoke.sh",
			want: []string{
				usage("surface-linux-x64-real-window-toolkit-reuse-smoke.sh"),
				"surface-linux-x64-real-window-toolkit-reuse.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-real-window-toolkit-reuse",
				"--source examples/surface/toolkit/surface_toolkit_settings.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"real Linux window",
				"tetra.surface.toolkit.v1",
			},
		},
		{
			name: "surface-wasm32-web-browser-canvas-toolkit-reuse-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-browser-canvas-toolkit-reuse-smoke.sh"),
				"surface-wasm32-web-browser-canvas-toolkit-reuse.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-browser-canvas-toolkit-reuse",
				"--source examples/surface/toolkit/surface_toolkit_settings.tetra",
				"go run ./tools/cmd/validate-wasm-imports",
				"go run ./tools/cmd/validate-surface-runtime",
				"browser canvas",
				"tetra.surface.toolkit.v1",
				"Node-only",
			},
		},
		{
			name: "surface-headless-release-toolkit-smoke.sh",
			want: []string{
				usage("surface-headless-release-toolkit-smoke.sh"),
				"surface-headless-release-toolkit.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless-release-toolkit",
				"--source examples/surface/release/surface_release_form.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"tetra.surface.toolkit.v1",
				"production-widgets-v1",
			},
		},
		{
			name: "surface-linux-x64-release-toolkit-smoke.sh",
			want: []string{
				usage("surface-linux-x64-release-toolkit-smoke.sh"),
				"surface-linux-x64-release-toolkit.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-release-toolkit",
				"--source examples/surface/release/surface_release_form.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"real Linux window",
				"tetra.surface.toolkit.v1",
				"production-widgets-v1",
			},
		},
		{
			name: "surface-wasm32-web-release-toolkit-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-release-toolkit-smoke.sh"),
				"surface-wasm32-web-release-toolkit.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-release-toolkit",
				"--source examples/surface/release/surface_release_form.tetra",
				"go run ./tools/cmd/validate-wasm-imports",
				"go run ./tools/cmd/validate-surface-runtime",
				"browser canvas",
				"tetra.surface.toolkit.v1",
				"Node-only",
			},
		},
	})
}
