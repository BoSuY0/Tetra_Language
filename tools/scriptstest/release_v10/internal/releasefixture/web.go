package releasefixture

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type WebSmokeScriptReport struct {
	Automation string `json:"automation"`
	Status     string `json:"status"`
	Blocker    string `json:"blocker"`
}

func WebSmokeFakeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{
		"bin",
		"examples/flow",
		"scripts/release/v1_0",
		"scripts/release/v1_0/web-smoke",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{
		"scripts/release/v1_0/web-smoke.sh",
		"scripts/release/v1_0/web-smoke/helpers.sh",
		"scripts/release/v1_0/web-smoke/html.sh",
	} {
		if err := copyFile(
			filepath.Join(repoRoot(t), filepath.FromSlash(rel)),
			filepath.Join(root, filepath.FromSlash(rel)),
			0o755,
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(
		filepath.Join(root, "examples", "flow", "flow_hello.tetra"),
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"cat",
		"cp",
		"dirname",
		"find",
		"grep",
		"head",
		"mkdir",
		"mktemp",
		"node",
		"rm",
		"sed",
		"sleep",
		"sort",
	} {
		WriteToolWrapper(t, root, name)
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "git"), []byte(`#!/bin/sh
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "go"), []byte(`#!/bin/sh
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "python3"), []byte(`#!/bin/sh
if [ "${1:-}" = "-u" ] && [ "${2:-}" = "-m" ] && [ "${3:-}" = "http.server" ]; then
  echo "Serving HTTP on 127.0.0.1 port 8765 (http://127.0.0.1:8765/) ..." >&2
fi
sleep 60
`), 0o755); err != nil {
		t.Fatal(err)
	}
	tetra := `#!/bin/sh
if [ "${1:-}" = "smoke" ]; then
  shift
  list_mode="false"
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --list)
        list_mode="true"
        shift
        ;;
      *)
        shift
        ;;
    esac
  done
  if [ "$list_mode" = "true" ]; then
    cat <<'JSON'
{
  "target": "wasm32-web",
  "build_only": true,
  "run_supported": false,
  "total": 5,
  "islands_debug": false,
  "cases": [
    {
      "name": "legacy_hello",
      "src_path": "examples/smoke/basic/hello.tetra",
      "target_group": "wasm",
      "expected_exit": 0
    },
    {
      "name": "effects_io_smoke",
      "src_path": "examples/effects/effects_io_smoke.tetra",
      "target_group": "wasm",
      "expected_exit": 0
    },
    {
      "name": "ui_web_smoke",
      "src_path": "examples/ui/ui_web_smoke.tetra",
      "target_group": "wasm",
      "expected_exit": 0
    },
    {
      "name": "dogfood_wasi",
      "src_path": "examples/projects/dogfood_wasi/src/main.tetra",
      "target_group": "wasm",
      "expected_exit": 0
    },
    {
      "name": "dogfood_web_ui",
      "src_path": "examples/projects/dogfood_web_ui/src/main.tetra",
      "target_group": "wasm",
      "expected_exit": 0
    }
  ]
}
JSON
    exit 0
  fi
fi
if [ "${1:-}" = "build" ]; then
  out=""
  while [ "$#" -gt 0 ]; do
    if [ "$1" = "-o" ]; then
      out="$2"
      shift 2
    else
      shift
    fi
  done
  if [ -z "$out" ]; then
    echo "missing -o" >&2
    exit 2
  fi
  printf '%s\n' "build" > tetra-build.log
  printf '%s\n' "export async function runTetra() { return 0; }" > "$out.mjs"
  exit 0
fi
echo "unexpected tetra command: $*" >&2
exit 2
`
	if err := os.WriteFile(filepath.Join(root, "tetra"), []byte(tetra), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func WriteToolWrapper(t *testing.T, root, name string) {
	t.Helper()
	realPath, err := exec.LookPath(name)
	if err != nil {
		t.Fatalf("look up %s: %v", name, err)
	}
	wrapper := "#!/bin/sh\nexec " + shellSingleQuote(realPath) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(root, "bin", name), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
}

func WriteFakeBrowser(t *testing.T, root, name string) {
	t.Helper()
	browser := `#!/bin/sh
printf '%s\n' '<html><body><pre id="result">ok:0</pre></body></html>'
`
	if err := os.WriteFile(filepath.Join(root, "bin", name), []byte(browser), 0o755); err != nil {
		t.Fatal(err)
	}
}

func RunWebSmoke(t *testing.T, root string, args ...string) ([]byte, error) {
	t.Helper()
	bashPath, err := exec.LookPath("bash")
	if err != nil {
		t.Fatalf("look up bash: %v", err)
	}
	cmd := exec.Command(bashPath, append([]string{"scripts/release/v1_0/web-smoke.sh"}, args...)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"PATH="+filepath.Join(root, "bin"),
		"GOCACHE="+filepath.Join(root, "gocache"),
	)
	return cmd.CombinedOutput()
}

func ReadWebSmokeReport(t *testing.T, reportPath string) WebSmokeScriptReport {
	t.Helper()
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read web smoke report: %v", err)
	}
	var report WebSmokeScriptReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode web smoke report: %v\n%s", err, string(raw))
	}
	return report
}
