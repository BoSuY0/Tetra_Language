package release_v10

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func releaseV10GateFakeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{
		"bin",
		"docs/baselines",
		"docs/generated/v1_0",
		"docs/release/v1_0",
		"examples/cli/flow",
		"examples/apps/ui",
		"scripts",
		"scripts/ci",
		"scripts/dev",
		"scripts/release/v1_0",
		"scripts/release/v1_0/gate",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "release", "gate.sh"),
		filepath.Join(root, "scripts", "release", "gate.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"helpers.sh", "reporting.sh", "checks.sh"} {
		if err := copyFile(
			filepath.Join(repoRoot(t), "scripts", "release", "v1_0", "gate", name),
			filepath.Join(root, "scripts", "release", "v1_0", "gate", name),
			0o644,
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(
		filepath.Join(root, "examples", "cli", "flow", "flow_hello.tetra"),
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "examples", "apps", "ui", "ui_web_smoke.tetra"),
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "docs", "generated", "manifest.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "docs", "generated", "v1_0", "performance-regression.json"),
		[]byte("{\"status\":\"pass\"}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "docs", "baselines", "api-diff-baseline.v1alpha1.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "docs", "release", "v1_0", "v1_0_final_handoff.md"),
		[]byte("# Tetra v1.0 Final Handoff\n\nStatus: ready for lint fixture.\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "security-review.md"),
		[]byte("# Security Review\n"),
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

	writeScript(
		"scripts/dev/bootstrap.sh",
		"#!/usr/bin/env bash\nset -euo pipefail\nexit 0\n",
	)
	writeScript("scripts/ci/test-all.sh", `#!/usr/bin/env bash
set -euo pipefail
report_dir=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --report-dir)
      report_dir="$2"
      shift 2
      ;;
    *)
      shift
      ;;
  esac
done
if [[ -n "$report_dir" ]]; then
  mkdir -p "$report_dir"
  printf '{"status":"pass","steps":[]}\n' >"$report_dir/summary.json"
fi
exit 0
`)
	writeScript("scripts/release/wasi-smoke.sh", `#!/usr/bin/env bash
set -euo pipefail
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
mkdir -p "$(dirname "$report")"
printf '{"status":"pass","runner":"fake","cases":[]}\n' >"$report"
`)
	writeScript("scripts/release/web-smoke.sh", `#!/usr/bin/env bash
set -euo pipefail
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
mkdir -p "$(dirname "$report")"
printf '{"status":"pass","ui_schema":"tetra.ui.v0.4.0","cases":[]}\n' >"$report"
`)
	writeScript("scripts/release/api-diff.sh", (("#!/usr/bin/env bash\nset -euo pipefail" +
		"\nreport_dir=\"\"\nwhile") +
		" [[ $# -gt 0 ]]; do\n  case \"$1\" in\n    --report-dir)\n    " +
		"  report_dir=\"$2\"\n      shift 2\n      ;;\n    *)\n      sh" +
		"ift\n      ;;\n  esac\ndone\nmkdir -p \"$report_dir\"\nprintf " +
		"'# API Docs\\n' >\"$report_dir/api-docs.md\"\nprintf '{\"revie" +
		"w\":{\"status\":\"clean\"},\"diff\":{\"added\":[],\"removed\":" +
		"[],\"changed\":[]}}\\n' >\"$report_dir/api-diff.json\"\n"))
	for _, script := range []string{
		"release/v1_0/binary-size.sh",
		"release/v1_0/reproducible-build.sh",
	} {
		writeScript("scripts/"+script, `#!/usr/bin/env bash
set -euo pipefail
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
mkdir -p "$(dirname "$report")"
printf '{"status":"pass"}\n' >"$report"
`)
	}
	writeScript(
		"scripts/release/security-review.sh",
		"#!/usr/bin/env bash\nset -euo pipefail\nexit 0\n",
	)

	tetra := ("#!/usr/bin/env bash\nset -euo pipefail\ncmd=\"${1:-}\"\nshift " +
		"|| true\ncase \"$cmd\" in\n  version)\n    echo \"v1.0.0\"\n  " +
		"  ;;\n  targets|doctor)\n    printf '{\"status\":\"pass\"}\\n'" +
		"\n    ;;\n  check|fmt)\n    if [[ \"$cmd\" == \"check\" && \"$" +
		"{1:-}\" == \"--diagnostics=json\" ]]; then\n      printf '{\"s" +
		"everity\":\"error\",\"message\":\"fake diagnostic\",\"range\":" +
		"{\"start\":{\"line\":1,\"column\":1},\"end\":{\"line\":1,\"col" +
		"umn\":2}}}\\n' >&2\n      exit 1\n    fi\n    exit 0\n    ;;\n" +
		"  test)\n    printf '{\"status\":\"pass\",\"tests\":[]}\\n'\n " +
		"   ;;\n  doc)\n    printf '# Tetra Docs\\n'\n    ;;\n  smoke)" +
		"\n    report=\"\"\n    list_mode=\"false\"\n    while [[ $# -g" +
		"t 0 ]]; do\n      case \"$1\" in\n        --list)\n          l" +
		"ist_mode=\"true\"\n          shift\n          ;;\n        --re" +
		"port)\n          report=\"$2\"\n          shift 2\n          ;" +
		";\n        *)\n          shift\n          ;;\n      esac\n    " +
		"done\n    if [[ \"$list_mode\" == \"true\" && -z \"$report\" ]" +
		"]; then\n      printf '{\"status\":\"pass\",\"cases\":[]}\\n'" +
		"\n      exit 0\n    fi\n    mkdir -p \"$(dirname \"$report\")" +
		"\"\n    printf '{\"status\":\"pass\",\"cases\":[]}\\n' >\"$rep" +
		"ort\"\n    ;;\n  *)\n    echo \"unexpected tetra command: $cmd" +
		" $*\" >&2\n    exit 2\n    ;;\nesac\n")
	writeScript("tetra", tetra)
	writeScript("t", tetra)

	writeScript("bin/git", `#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  ls-files)
    printf 'examples/cli/flow/flow_hello.tetra\nexamples/apps/ui/ui_web_smoke.tetra\n'
    ;;
  status|diff)
    exit 0
    ;;
  branch)
    printf 'main\n'
    ;;
  *)
    exit 0
    ;;
esac
`)
	writeScript("bin/go", ("#!/usr/bin/env bash\nset -euo pipefail\nif [[ \"${1:-}\" == \"" +
		"run\" ]]; then\n  shift\n  tool=\"${1:-}\"\n  shift || true\n " +
		" case \"$tool\" in\n    ./tools/internal/repocmd/gen-manifest)\n      out=" +
		"\"\"\n      while [[ $# -gt 0 ]]; do\n        case \"$1\" in\n" +
		"          -o)\n            out=\"$2\"\n            shift 2\n  " +
		"          ;;\n          *)\n            shift\n            ;;" +
		"\n        esac\n      done\n      mkdir -p \"$(dirname \"$out" +
		"\")\"\n      printf '{}\\n' >\"$out\"\n      ;;\n    ./tools/c" +
		"md/gen-docs)\n      printf '# API Docs\\n'\n      ;;\n    ./to" +
		"ols/cmd/validate-release-state)\n      format=\"text\"\n      " +
		"report_dir=\"\"\n      while [[ $# -gt 0 ]]; do\n        case " +
		"\"$1\" in\n          --format=*)\n            format=\"${1#--f" +
		"ormat=}\"\n            shift\n            ;;\n          --form" +
		"at)\n            format=\"$2\"\n            shift 2\n         " +
		"   ;;\n          --report-dir)\n            report_dir=\"$2\"" +
		"\n            shift 2\n            ;;\n          *)\n         " +
		"   shift\n            ;;\n        esac\n      done\n      summ" +
		"ary=\"$report_dir/summary.json\"\n      if [[ ! -s \"$summary" +
		"\" ]]; then\n        echo \"validate-release-state: missing cu" +
		"rrent summary $summary\" >&2\n        exit 1\n      fi\n      " +
		"status=\"$(sed -n 's/.*\"status\": \"\\([^\"]*\\)\".*/\\1/p' " +
		"\"$summary\" | head -n 1)\"\n      step_count=\"$(sed -n 's/.*" +
		"\"step_count\": \\([0-9][0-9]*\\).*/\\1/p' \"$summary\" | head" +
		" -n 1)\"\n      failed_count=\"$(sed -n 's/.*\"failed_count\":" +
		" \\([0-9][0-9]*\\).*/\\1/p' \"$summary\" | head -n 1)\"\n     " +
		" if [[ \"$format\" == \"json\" ]]; then\n        printf '{\"sc" +
		"hema\":\"tetra.release-state.v1alpha1\",\"status\":\"pass\",\"" +
		"last_gate_evidence\":{\"status\":\"%s\",\"step_count\":%s,\"fa" +
		"iled_count\":%s}}\\n' \"$status\" \"$step_count\" \"$failed_co" +
		"unt\"\n      else\n        printf 'status: pass\\nlast gate ev" +
		"idence: %s (%s failed of %s steps)\\n' \"$status\" \"$failed_c" +
		"ount\" \"$step_count\"\n      fi\n      ;;\n    ./tools/cmd/va" +
		"lidate-artifact-hashes)\n      out=\"\"\n      root=\"\"\n    " +
		"  while [[ $# -gt 0 ]]; do\n        case \"$1\" in\n          " +
		"--root)\n            root=\"$2\"\n            shift 2\n       " +
		"     ;;\n          --out)\n            out=\"$2\"\n           " +
		" shift 2\n            ;;\n          *)\n            shift\n   " +
		"         ;;\n        esac\n      done\n      if [[ -n \"$out\"" +
		" ]]; then\n        if [[ -z \"$root\" ]]; then\n          root" +
		"=\"$(dirname \"$out\")\"\n        fi\n        mkdir -p \"$(dir" +
		"name \"$out\")\"\n        {\n          printf '{\"schema\":\"t" +
		"etra.release-artifact-hashes.v1alpha1\",\"root\":\".\",\"artif" +
		"acts\":['\n          first=\"true\"\n          while IFS= read" +
		" -r file; do\n            rel=\"${file#\"$root\"/}\"\n        " +
		"    if [[ \"$rel\" == \"artifact-hashes.json\" ]]; then\n     " +
		"         continue\n            fi\n            if [[ \"$first" +
		"\" == \"true\" ]]; then\n              first=\"false\"\n      " +
		"      else\n              printf ','\n            fi\n        " +
		"    size=\"$(wc -c <\"$file\" | tr -d ' ')\"\n            prin" +
		"tf '{\"path\":\"%s\",\"sha256\":\"sha256:000000000000000000000" +
		"0000000000000000000000000000000000000000000\",\"size\":%s}' \"" +
		"$rel\" \"$size\"\n          done < <(find \"$root\" -type f | " +
		"sort)\n          printf ']}\\n'\n        } >\"$out\"\n      fi" +
		"\n      ;;\n  esac\nfi\nexit 0\n"))

	return root
}

func releaseV10WASISmokeFakeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{
		"bin",
		"examples/apps/ui",
		"examples/cli/projects/dogfood_wasi/src",
		"scripts",
		"scripts/release/v1_0",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "release", "wasi-smoke.sh"),
		filepath.Join(root, "scripts", "release", "wasi-smoke.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "examples", "apps", "ui", "ui_web_smoke.tetra"),
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "examples", "cli", "projects", "dogfood_wasi", "src", "main.tetra"),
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

	writeScript("tetra", ("#!/usr/bin/env bash\nset -euo pipefail\ncmd=\"${1:-}\"\nshift " +
		"|| true\ncase \"$cmd\" in\n  smoke)\n    printf '%s\\n' \"$*\"" +
		" >>tetra-smoke.log\n    for arg in \"$@\"; do\n      if [[ \"$" +
		"arg\" == \"--list\" ]]; then\n        printf '{\"target\":\"wa" +
		"sm32-wasi\",\"cases\":[{\"name\":\"dogfood_wasi\",\"src_path\"" +
		":\"examples/cli/projects/dogfood_wasi/src/main.tetra\"},{\"name\":" +
		"\"ui_web_smoke\",\"src_path\":\"examples/apps/ui/ui_web_smoke.tetra" +
		"\"}]}\\n'\n        exit 0\n      fi\n    done\n    report=\"\"" +
		"\n    run=\"\"\n    list_mode=\"false\"\n    while [[ $# -gt 0" +
		" ]]; do\n      case \"$1\" in\n        --list)\n          list" +
		"_mode=\"true\"\n          shift\n          ;;\n        --repor" +
		"t)\n          report=\"$2\"\n          shift 2\n          ;;\n" +
		"        --run=*)\n          run=\"${1#--run=}\"\n          shi" +
		"ft\n          ;;\n        *)\n          shift\n          ;;\n " +
		"     esac\n    done\n    if [[ \"$list_mode\" == \"true\" ]]; " +
		"then\n      printf '{\"target\":\"wasm32-wasi\",\"build_only\"" +
		":true,\"run_supported\":true,\"total\":5,\"islands_debug\":fal" +
		"se,\"cases\":[{\"name\":\"legacy_hello\",\"src_path\":\"exampl" +
		"es/smoke/basic/hello.tetra\",\"target_group\":\"wasm\",\"expec" +
		"ted_exit\":0},{\"name\":\"effects_io_smoke\",\"src_path\":\"ex" +
		"amples/effects/effects_io_smoke.tetra\",\"target_group\":\"was" +
		"m\",\"expected_exit\":0},{\"name\":\"ui_web_smoke\",\"src_path" +
		"\":\"examples/apps/ui/ui_web_smoke.tetra\",\"target_group\":\"wasm" +
		"\",\"expected_exit\":0},{\"name\":\"dogfood_wasi\",\"src_path" +
		"\":\"examples/cli/projects/dogfood_wasi/src/main.tetra\",\"target_" +
		"group\":\"wasm\",\"expected_exit\":0},{\"name\":\"dogfood_web_" +
		"ui\",\"src_path\":\"examples/cli/projects/dogfood_web_ui/src/main." +
		"tetra\",\"target_group\":\"wasm\",\"expected_exit\":0}]}\\n'\n" +
		"      exit 0\n    fi\n    if [[ -z \"$report\" ]]; then\n     " +
		" echo \"missing --report\" >&2\n      exit 2\n    fi\n    mkdi" +
		"r -p \"$(dirname \"$report\")\"\n    if [[ \"$run\" == \"true" +
		"\" ]]; then\n      printf '{\"target\":\"wasm32-wasi\",\"runne" +
		"r\":\"unified-cli\",\"total\":1,\"passed\":1,\"failed\":0,\"ca" +
		"ses\":[]}\\n' >\"$report\"\n    else\n      printf '{\"target" +
		"\":\"wasm32-wasi\",\"build_only\":false,\"total\":1,\"passed\"" +
		":1,\"failed\":0,\"cases\":[]}\\n' >\"$report\"\n    fi\n    ;;" +
		"\n  build)\n    out=\"\"\n    src=\"\"\n    while [[ $# -gt 0 " +
		"]]; do\n      case \"$1\" in\n        -o)\n          out=\"$2" +
		"\"\n          shift 2\n          ;;\n        *)\n          src" +
		"=\"$1\"\n          shift\n          ;;\n      esac\n    done\n" +
		"    if [[ -z \"$out\" ]]; then\n      echo \"missing -o\" >&2" +
		"\n      exit 2\n    fi\n    printf 'wasm:%s\\n' \"$src\" >\"$o" +
		"ut\"\n    if [[ \"$src\" == \"examples/apps/ui/ui_web_smoke.tetra\"" +
		" ]]; then\n      printf '{\"schema\":\"tetra.ui.v0.4.0\"}\\n' " +
		">\"$out.ui.json\"\n    fi\n    ;;\n  *)\n    echo \"unexpected" +
		" tetra command: $cmd $*\" >&2\n    exit 2\n    ;;\nesac\n"))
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
  ./tools/internal/repocmd/smoke-report-to-checklist)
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

type webSmokeScriptReport struct {
	Automation string `json:"automation"`
	Status     string `json:"status"`
	Blocker    string `json:"blocker"`
}

func releaseV10WebSmokeFakeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{
		"bin",
		"examples/cli/flow",
		"scripts/release/v1_0",
		"scripts/release/v1_0/web-smoke",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(dir)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "release", "web-smoke.sh"),
		filepath.Join(root, "scripts", "release", "web-smoke.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"helpers.sh", "html.sh"} {
		if err := copyFile(
			filepath.Join(repoRoot(t), "scripts", "release", "v1_0", "web-smoke", name),
			filepath.Join(root, "scripts", "release", "v1_0", "web-smoke", name),
			0o644,
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(
		filepath.Join(root, "examples", "cli", "flow", "flow_hello.tetra"),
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
		writeToolWrapper(t, root, name)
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
	tetra := ("#!/bin/sh\nif [ \"${1:-}\" = \"smoke\" ]; then\n  shift\n  lis" +
		"t_mode=\"false\"\n  while [ \"$#\" -gt 0 ]; do\n    case \"$1" +
		"\" in\n      --list)\n        list_mode=\"true\"\n        shif" +
		"t\n        ;;\n      *)\n        shift\n        ;;\n    esac\n" +
		"  done\n  if [ \"$list_mode\" = \"true\" ]; then\n    printf '" +
		"%s\\n' '{\"target\":\"wasm32-web\",\"build_only\":true,\"run_s" +
		"upported\":false,\"total\":5,\"islands_debug\":false,\"cases\"" +
		":[{\"name\":\"legacy_hello\",\"src_path\":\"examples/cli/smoke/bas" +
		"ic/hello.tetra\",\"target_group\":\"wasm\",\"expected_exit\":0" +
		"},{\"name\":\"effects_io_smoke\",\"src_path\":\"examples/effec" +
		"ts/effects_io_smoke.tetra\",\"target_group\":\"wasm\",\"expect" +
		"ed_exit\":0},{\"name\":\"ui_web_smoke\",\"src_path\":\"example" +
		"s/ui/ui_web_smoke.tetra\",\"target_group\":\"wasm\",\"expected" +
		"_exit\":0},{\"name\":\"dogfood_wasi\",\"src_path\":\"examples/" +
		"projects/dogfood_wasi/src/main.tetra\",\"target_group\":\"wasm" +
		"\",\"expected_exit\":0},{\"name\":\"dogfood_web_ui\",\"src_pat" +
		"h\":\"examples/cli/projects/dogfood_web_ui/src/main.tetra\",\"targ" +
		"et_group\":\"wasm\",\"expected_exit\":0}]}'\n    exit 0\n  fi" +
		"\nfi\nif [ \"${1:-}\" = \"build\" ]; then\n  out=\"\"\n  while" +
		" [ \"$#\" -gt 0 ]; do\n    if [ \"$1\" = \"-o\" ]; then\n     " +
		" out=\"$2\"\n      shift 2\n    else\n      shift\n    fi\n  d" +
		"one\n  if [ -z \"$out\" ]; then\n    echo \"missing -o\" >&2\n" +
		"    exit 2\n  fi\n  printf '%s\\n' \"build\" > tetra-build.log" +
		"\n  printf '%s\\n' \"export async function runTetra() { return" +
		" 0; }\" > \"$out.mjs\"\n  exit 0\nfi\necho \"unexpected tetra " +
		"command: $*\" >&2\nexit 2\n")
	if err := os.WriteFile(filepath.Join(root, "tetra"), []byte(tetra), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func writeToolWrapper(t *testing.T, root, name string) {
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

func writeReleaseV10FakeBrowser(t *testing.T, root, name string) {
	t.Helper()
	browser := `#!/bin/sh
printf '%s\n' '<html><body><pre id="result">ok:0</pre></body></html>'
`
	if err := os.WriteFile(filepath.Join(root, "bin", name), []byte(browser), 0o755); err != nil {
		t.Fatal(err)
	}
}

func runReleaseV10WebSmoke(t *testing.T, root string, args ...string) ([]byte, error) {
	t.Helper()
	bashPath, err := exec.LookPath("bash")
	if err != nil {
		t.Fatalf("look up bash: %v", err)
	}
	cmd := exec.Command(
		bashPath,
		append([]string{"scripts/release/web-smoke.sh"}, args...)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"PATH="+filepath.Join(root, "bin"),
		"GOCACHE="+filepath.Join(root, "gocache"),
	)
	return cmd.CombinedOutput()
}

func readWebSmokeReport(t *testing.T, reportPath string) webSmokeScriptReport {
	t.Helper()
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read web smoke report: %v", err)
	}
	var report webSmokeScriptReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode web smoke report: %v\n%s", err, string(raw))
	}
	return report
}
