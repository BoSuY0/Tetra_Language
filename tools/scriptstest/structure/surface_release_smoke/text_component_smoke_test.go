package surface_release_smoke

import "testing"

func TestReleaseSurfaceTextInputSmokeScriptsDocumentInputModes(t *testing.T) {
	root := repoRoot(t)
	assertSurfaceScripts(t, root, []scriptCase{
		{
			name: "surface-headless-text-focus-input-smoke.sh",
			want: []string{
				usage("surface-headless-text-focus-input-smoke.sh"),
				"surface-headless-text-focus-input.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless-text-focus-input",
				"--source examples/surface/runtime/surface_textbox_app.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"click focus",
				"backspace/delete",
			},
		},
		{
			name: "surface-linux-x64-real-window-text-focus-input-smoke.sh",
			want: []string{
				usage("surface-linux-x64-real-window-text-focus-input-smoke.sh"),
				"surface-linux-x64-real-window-text-focus-input.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-real-window-text-focus-input",
				"--source examples/surface/runtime/surface_textbox_app.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"real-window",
				"native-input",
			},
		},
		{
			name: "surface-wasm32-web-browser-canvas-text-focus-input-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-browser-canvas-text-focus-input-smoke.sh"),
				"surface-wasm32-web-browser-canvas-text-focus-input.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-browser-canvas-text-focus-input",
				"--source examples/surface/runtime/surface_textbox_app.tetra",
				"go run ./tools/cmd/validate-wasm-imports",
				"go run ./tools/cmd/validate-surface-runtime",
				"beforeinput",
				"Node-only",
			},
		},
		{
			name: "surface-headless-release-text-input-smoke.sh",
			want: []string{
				usage("surface-headless-release-text-input-smoke.sh"),
				"surface-headless-release-text-input.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless-release-text-input",
				"--source examples/surface/release/surface_release_text_input.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"tetra.surface.text-input.v1",
				"owned UTF-8 buffer",
			},
		},
		{
			name: "surface-linux-x64-release-text-input-smoke.sh",
			want: []string{
				usage("surface-linux-x64-release-text-input-smoke.sh"),
				"surface-linux-x64-release-text-input.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-release-text-input",
				"--source examples/surface/release/surface_release_text_input.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"real-window",
				"platform clipboard or platform IME completion",
			},
		},
		{
			name: "surface-wasm32-web-release-text-input-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-release-text-input-smoke.sh"),
				"surface-wasm32-web-release-text-input.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-release-text-input",
				"--source examples/surface/release/surface_release_text_input.tetra",
				"surface-release-text-input.wasm",
				"go run ./tools/cmd/validate-wasm-imports",
				"go run ./tools/cmd/validate-surface-runtime",
				"tetra.surface.text-input.v1",
			},
		},
	})
}

func TestReleaseSurfaceComponentTreeSmokeScriptsDocumentTreeAndAPIGates(t *testing.T) {
	root := repoRoot(t)
	assertSurfaceScripts(t, root, []scriptCase{
		{
			name: "surface-headless-component-tree-smoke.sh",
			want: []string{
				usage("surface-headless-component-tree-smoke.sh"),
				"surface-headless-component-tree.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless-component-tree",
				"--source examples/surface/toolkit/surface_tree_app.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"root-to-leaf dispatch paths",
				"resize relayout",
			},
		},
		{
			name: "surface-linux-x64-real-window-component-tree-smoke.sh",
			want: []string{
				usage("surface-linux-x64-real-window-component-tree-smoke.sh"),
				"surface-linux-x64-real-window-component-tree.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-real-window-component-tree",
				"--source examples/surface/toolkit/surface_tree_app.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"real Linux window",
				"native-input",
			},
		},
		{
			name: "surface-wasm32-web-browser-canvas-component-tree-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-browser-canvas-component-tree-smoke.sh"),
				"surface-wasm32-web-browser-canvas-component-tree.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-browser-canvas-component-tree",
				"--source examples/surface/toolkit/surface_tree_app.tetra",
				"go run ./tools/cmd/validate-wasm-imports",
				"go run ./tools/cmd/validate-surface-runtime",
				"beforeinput",
				"Node-only",
			},
		},
		{
			name: "surface-headless-component-tree-api-smoke.sh",
			want: []string{
				usage("surface-headless-component-tree-api-smoke.sh"),
				"surface-headless-component-tree-api.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless-component-tree-api",
				"--source examples/surface/toolkit/surface_tree_app.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"component_tree_api",
				"manual_bookkeeping=false",
			},
		},
		{
			name: "surface-linux-x64-real-window-component-tree-api-smoke.sh",
			want: []string{
				usage("surface-linux-x64-real-window-component-tree-api-smoke.sh"),
				"surface-linux-x64-real-window-component-tree-api.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-real-window-component-tree-api",
				"--source examples/surface/toolkit/surface_tree_app.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"real Linux window",
				"component_tree_api",
			},
		},
		{
			name: "surface-wasm32-web-browser-canvas-component-tree-api-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-browser-canvas-component-tree-api-smoke.sh"),
				"surface-wasm32-web-browser-canvas-component-tree-api.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-browser-canvas-component-tree-api",
				"--source examples/surface/toolkit/surface_tree_app.tetra",
				"go run ./tools/cmd/validate-wasm-imports",
				"go run ./tools/cmd/validate-surface-runtime",
				"browser canvas",
				"component_tree_api",
				"Node-only",
			},
		},
	})
}
