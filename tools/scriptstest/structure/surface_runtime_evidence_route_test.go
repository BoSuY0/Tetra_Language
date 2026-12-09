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
	const sliceSource = "examples/apps/surface/morph_flagship/surface_morph_rendered_studio_shell.tetra"
	const counterSource = "examples/apps/surface/runtime/surface_counter.tetra"
	const releaseSource = "examples/apps/surface/release/surface_release_form.tetra"
	for _, test := range []struct {
		wrapper       string
		modes         []string
		source        string
		report        string
		blockedReport bool
		log           string
		goCalls       string
		display       string
		missingHost   bool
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
			source:  counterSource,
			report:  "surface-wasm32-web.json",
		},
		{
			wrapper: "surface-wasm32-web-browser-canvas-smoke.sh",
			modes:   []string{"wasm32-web-browser-canvas"},
			source:  "examples/apps/surface/release/surface_release_counter.tetra",
			report:  "surface-wasm32-web-browser-canvas.json",
		},
		{
			wrapper:       "surface-wasm32-web-release-browser-smoke.sh",
			modes:         []string{"wasm32-web-release-browser"},
			source:        releaseSource,
			report:        "surface-wasm32-web-release-browser.json",
			blockedReport: true,
			log:           "runtime-evidence.log",
			goCalls:       "env GOHOSTOS\n",
		},
		{
			wrapper: "surface-headless-smoke.sh",
			modes:   []string{"headless"},
			source:  counterSource,
			report:  "surface-headless.json",
		},
		{
			wrapper: "surface-linux-x64-smoke.sh",
			modes:   []string{"linux-x64"},
			source:  counterSource,
			report:  "surface-linux-x64.json",
		},
		{
			wrapper: "surface-linux-x64-real-window-smoke.sh",
			modes:   []string{"linux-x64-real-window"},
			source:  "examples/apps/surface/release/surface_release_counter.tetra",
			report:  "surface-linux-x64-real-window.json",
		},
		{
			wrapper:       "surface-linux-x64-release-window-smoke.sh",
			modes:         []string{"linux-x64-release-window"},
			source:        releaseSource,
			report:        "surface-linux-x64-release-window.json",
			blockedReport: true,
			display:       "isolated-harness-display",
		},
		{
			wrapper:       "surface-linux-x64-release-window-smoke.sh",
			source:        releaseSource,
			report:        "surface-linux-x64-release-window.json",
			blockedReport: true,
			missingHost:   true,
		},
	} {
		name := test.wrapper
		if test.missingHost {
			name += "/missing-display"
		}
		t.Run(name, func(t *testing.T) {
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
				"SURFACE_LINUX_RELEASE_WINDOW_TIMEOUT_SECONDS=120",
				"WAYLAND_DISPLAY="+test.display,
				"DISPLAY=",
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
					Source          string `json:"source"`
					BlockedReason   string `json:"blocked_reason"`
				}
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if got.Status != "blocked" || got.Pass || got.ProductionClaim ||
					got.Source != test.source || got.BlockedReason == "" {
					t.Fatalf("refusal produced a success or promotion report: %s", raw)
				}
				if test.missingHost != strings.Contains(got.BlockedReason, "missing WAYLAND_DISPLAY") {
					t.Fatalf("blocked reason conflated producer and host availability: %s", raw)
				}
			} else if _, err := os.Stat(report); !os.IsNotExist(err) {
				t.Fatalf("refusal left a success report at %s: %v", report, err)
			}
			if test.log != "" {
				log, err := os.ReadFile(filepath.Join(root, "reports", test.log))
				if err != nil {
					t.Fatal(err)
				}
				output = append(output, log...)
			}
			if test.goCalls == "" {
				if _, err := os.Stat(capture); !os.IsNotExist(err) {
					t.Fatalf("refused route invoked a Go command: %v", err)
				}
			} else if calls, err := os.ReadFile(capture); err != nil || string(calls) != test.goCalls {
				t.Fatalf("unexpected Go commands beyond host metadata: %q (%v)", calls, err)
			}
			const refused = "blocked: no equivalent source-bound Surface 2 runtime producer"
			if test.missingHost {
				if !strings.Contains(string(output), "missing WAYLAND_DISPLAY or DISPLAY") ||
					strings.Contains(string(output), refused) {
					t.Fatalf("missing display did not stay a distinct host refusal:\n%s", output)
				}
				return
			}
			for _, mode := range test.modes {
				want := refused + " for " + mode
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
