package releasefixture

import (
	"os"
	"path/filepath"
	"testing"
)

func WASISmokeFakeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{
		"bin",
		"examples/ui",
		"examples/projects/dogfood_wasi/src",
		"scripts",
		"scripts/release/v1_0",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "release", "v1_0", "wasi-smoke.sh"),
		filepath.Join(root, "scripts", "release", "v1_0", "wasi-smoke.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "examples", "ui", "ui_web_smoke.tetra"),
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "examples", "projects", "dogfood_wasi", "src", "main.tetra"),
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	writeScript := func(rel, body string) {
		t.Helper()
		if err := os.WriteFile(
			filepath.Join(root, filepath.FromSlash(rel)),
			[]byte(body),
			0o755,
		); err != nil {
			t.Fatal(err)
		}
	}

	writeScript("tetra", `#!/usr/bin/env bash
set -euo pipefail
cmd="${1:-}"
shift || true
case "$cmd" in
  smoke)
    printf '%s\n' "$*" >>tetra-smoke.log
	    for arg in "$@"; do
	      if [[ "$arg" == "--list" ]]; then
	        cat <<'JSON'
{
  "target": "wasm32-wasi",
  "cases": [
    {
      "name": "dogfood_wasi",
      "src_path": "examples/projects/dogfood_wasi/src/main.tetra"
    },
    {
      "name": "ui_web_smoke",
      "src_path": "examples/ui/ui_web_smoke.tetra"
    }
  ]
}
JSON
	        exit 0
	      fi
	    done
    report=""
    run=""
    list_mode="false"
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --list)
          list_mode="true"
          shift
          ;;
        --report)
          report="$2"
          shift 2
          ;;
        --run=*)
          run="${1#--run=}"
          shift
          ;;
        *)
          shift
          ;;
      esac
	    done
	    if [[ "$list_mode" == "true" ]]; then
	      cat <<'JSON'
{
  "target": "wasm32-wasi",
  "build_only": true,
  "run_supported": true,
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
    if [[ -z "$report" ]]; then
      echo "missing --report" >&2
      exit 2
    fi
    mkdir -p "$(dirname "$report")"
    if [[ "$run" == "true" ]]; then
      printf '{"target":"wasm32-wasi","runner":"unified-cli","total":1,"passed":1,"failed":0,"cases":[]}\n' >"$report"
    else
      printf '{"target":"wasm32-wasi","build_only":false,"total":1,"passed":1,"failed":0,"cases":[]}\n' >"$report"
    fi
    ;;
  build)
    out=""
    src=""
    while [[ $# -gt 0 ]]; do
      case "$1" in
        -o)
          out="$2"
          shift 2
          ;;
        *)
          src="$1"
          shift
          ;;
      esac
    done
    if [[ -z "$out" ]]; then
      echo "missing -o" >&2
      exit 2
    fi
    printf 'wasm:%s\n' "$src" >"$out"
    if [[ "$src" == "examples/ui/ui_web_smoke.tetra" ]]; then
      printf '{"schema":"tetra.ui.v0.4.0"}\n' >"$out.ui.json"
    fi
    ;;
  *)
    echo "unexpected tetra command: $cmd $*" >&2
    exit 2
    ;;
esac
`)
	writeScript("bin/go", `#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" != "run" ]]; then
  exit 0
fi
shift
tool="${1:-}"
shift || true
printf '%s %s\n' "$(basename "$tool")" "$*" >>validator.log
case "$tool" in
  ./tools/cmd/smoke-report-to-checklist)
    report=""
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --report)
          report="$2"
          shift 2
          ;;
        *)
          shift
          ;;
      esac
    done
    if [[ -z "$report" || ! -s "$report" ]]; then
      echo "missing smoke report: $report" >&2
      exit 1
    fi
    ;;
esac
exit 0
`)
	return root
}
