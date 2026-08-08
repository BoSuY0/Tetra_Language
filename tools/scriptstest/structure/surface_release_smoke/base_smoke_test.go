package surface_release_smoke

import "testing"

func TestReleaseSurfaceSmokeScriptsDocumentHeadlessAndPendingLinuxX64Gates(t *testing.T) {
	root := repoRoot(t)
	assertSurfaceScripts(t, root, []scriptCase{
		{
			name: "surface-headless-smoke.sh",
			want: []string{
				usage("surface-headless-smoke.sh"),
				"surface-headless.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode headless",
				"go run ./tools/cmd/validate-surface-runtime",
				"tetra.surface.runtime.v1",
			},
		},
		{
			name: "surface-linux-x64-smoke.sh",
			want: []string{
				usage("surface-linux-x64-smoke.sh"),
				"surface-linux-x64.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64",
				"go run ./tools/cmd/validate-surface-runtime",
				"real Linux-x64 Surface host",
				"headless/stub evidence is not accepted",
			},
		},
		{
			name: "surface-wasm32-web-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-smoke.sh"),
				"surface-wasm32-web.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web",
				"go run ./tools/cmd/validate-surface-runtime",
				"go run ./tools/cmd/validate-wasm-imports",
				"compiler-owned wasm Surface loader",
				"legacy UI sidecars are not accepted",
			},
		},
		{
			name: "surface-linux-x64-real-window-smoke.sh",
			want: []string{
				usage("surface-linux-x64-real-window-smoke.sh"),
				"surface-linux-x64-real-window.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode linux-x64-real-window",
				"--source examples/surface/release/surface_release_counter.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"linux-x64-real-window",
				"real Linux window",
			},
		},
		{
			name: "surface-wasm32-web-browser-canvas-smoke.sh",
			want: []string{
				usage("surface-wasm32-web-browser-canvas-smoke.sh"),
				"surface-wasm32-web-browser-canvas.json",
				"go run ./tools/cmd/surface-runtime-smoke",
				"--mode wasm32-web-browser-canvas",
				"--source examples/surface/release/surface_release_counter.tetra",
				"go run ./tools/cmd/validate-surface-runtime",
				"go run ./tools/cmd/validate-wasm-imports",
				"real",
				"browser canvas",
				"pointer/key/resize/text input evidence",
				"Node-only",
			},
		},
	})
}
