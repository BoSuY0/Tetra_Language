package structure

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurfaceRuntimeEvidenceRoutesRefuseWithoutPass(t *testing.T) {
	const sliceSource = "examples/surface/morph_flagship/surface_morph_rendered_studio_shell.tetra"
	for _, test := range []struct {
		wrapper       string
		modes         []string
		source        string
		report        string
		blockedReport bool
	}{
		{
			wrapper: "surface-product-slice-gate.sh",
			modes: []string{
				"headless-block-system",
				"linux-x64-real-window-block-system",
				"wasm32-web-browser-canvas-block-system",
			},
			source: sliceSource,
			report: "surface-product-slice-summary.json",
		},
		{
			wrapper: "surface-wasm32-web-smoke.sh",
			modes:   []string{"wasm32-web"},
			source:  "examples/surface/runtime/surface_counter.tetra",
			report:  "surface-wasm32-web.json",
		},
		{
			wrapper: "surface-wasm32-web-browser-canvas-smoke.sh",
			modes:   []string{"wasm32-web-browser-canvas"},
			source:  "examples/surface/release/surface_release_counter.tetra",
			report:  "surface-wasm32-web-browser-canvas.json",
		},
		{
			wrapper:       "surface-wasm32-web-release-browser-smoke.sh",
			modes:         []string{"wasm32-web-release-browser"},
			source:        "examples/surface/release/surface_release_form.tetra",
			report:        "surface-wasm32-web-release-browser.json",
			blockedReport: true,
		},
	} {
		t.Run(test.wrapper, func(t *testing.T) {
			root := t.TempDir()
			surfaceDir := filepath.Join("scripts", "release", "surface")
			bin := filepath.Join(root, "bin")
			for _, dir := range []string{filepath.Join(root, surfaceDir), bin} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for _, file := range []string{
				test.wrapper, "runtime-evidence-unavailable.sh", "report-dir-guard.sh",
			} {
				rel := filepath.Join(surfaceDir, file)
				raw, err := os.ReadFile(filepath.Join(repoRoot(t), rel))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, rel), raw, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for name, script := range map[string]string{
				"go": `#!/bin/sh
printf '%s\n' "$*" >>"$GO_CAPTURE"
[ "$*" = "env GOHOSTOS" ] || exit 73
printf 'linux\n'
`,
				"timeout": "#!/bin/sh\nshift 2\nexec \"$@\"\n",
			} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			capture := filepath.Join(root, "go-invocations")
			cmd := exec.Command("bash", filepath.Join(surfaceDir, test.wrapper), "--report-dir", "reports")
			cmd.Dir = root
			cmd.Env = append(os.Environ(),
				"GO_CAPTURE="+capture,
				"GOCACHE="+filepath.Join(root, "go-cache"),
				"GOTMPDIR="+filepath.Join(root, "go-tmp"),
				"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
				"SURFACE_BROWSER_SMOKE_TIMEOUT_SECONDS=120",
			)
			output, err := cmd.CombinedOutput()
			if status, ok := err.(*exec.ExitError); !ok || status.ExitCode() != 1 {
				t.Fatalf("runtime obligation did not refuse (err %v):\n%s", err, output)
			}
			report := filepath.Join(root, "reports", test.report)
			if test.blockedReport {
				raw, err := os.ReadFile(report)
				if err != nil {
					t.Fatal(err)
				}
				var got struct {
					Status          string `json:"status"`
					Pass            bool   `json:"pass"`
					ProductionClaim bool   `json:"production_claim"`
				}
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if got.Status != "blocked" || got.Pass || got.ProductionClaim {
					t.Fatalf("refusal produced a success or promotion report: %s", raw)
				}
				log, err := os.ReadFile(filepath.Join(root, "reports", "runtime-evidence.log"))
				if err != nil {
					t.Fatal(err)
				}
				output = append(output, log...)
				calls, err := os.ReadFile(capture)
				if err != nil || string(calls) != "env GOHOSTOS\n" {
					t.Fatalf("unexpected Go commands beyond host metadata: %q (%v)", calls, err)
				}
			} else {
				if _, err := os.Stat(report); !os.IsNotExist(err) {
					t.Fatalf("refusal left a success report at %s: %v", report, err)
				}
				if _, err := os.Stat(capture); !os.IsNotExist(err) {
					t.Fatalf("refused route invoked a Go command: %v", err)
				}
			}
			for _, mode := range test.modes {
				want := "blocked: no equivalent source-bound Surface 2 runtime producer for " + mode
				if !strings.Contains(string(output), want) {
					t.Fatalf("missing refusal for %s:\n%s", mode, output)
				}
			}
			if !strings.Contains(string(output), "source: "+test.source) {
				t.Fatalf("refusal doesn't identify required source %s:\n%s", test.source, output)
			}
		})
	}
}
