package cmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTestAllScriptInterface(t *testing.T) {
	t.Parallel()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Clean(filepath.Join(wd, "..", "..", ".."))
	script := filepath.Join(root, "scripts", "ci", "test-all.sh")

	if out, err := exec.Command("bash", "-n", script).CombinedOutput(); err != nil {
		t.Fatalf("bash -n failed: %v\n%s", err, string(out))
	}

	help := exec.Command("bash", script, "--help")
	help.Dir = root
	helpOut, err := help.CombinedOutput()
	if err != nil {
		t.Fatalf("--help failed: %v\n%s", err, string(helpOut))
	}
	for _, want := range []string{
		"--keep-going",
		"--json-only",
		"--report-format",
		"Exit codes",
		"--report-dir",
	} {
		if !strings.Contains(string(helpOut), want) {
			t.Fatalf("help missing %q:\n%s", want, string(helpOut))
		}
	}

	bad := exec.Command("bash", script, "--definitely-not-a-real-option")
	bad.Dir = root
	badOut, err := bad.CombinedOutput()
	if err == nil {
		t.Fatalf("invalid option unexpectedly succeeded:\n%s", string(badOut))
	}
	if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 2 {
		t.Fatalf("invalid option exit = %v, output:\n%s", err, string(badOut))
	}
}

func TestTestAllScriptKeepGoingJSONOnly(t *testing.T) {
	t.Parallel()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Clean(filepath.Join(wd, "..", "..", ".."))
	scriptRaw, err := os.ReadFile(filepath.Join(root, "scripts", "ci", "test-all.sh"))
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "scripts", "ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "scripts", "ci", "test-all"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"blocker_gates.sh",
		"core_checks.sh",
		"helpers.sh",
		"reporting.sh",
		"smoke_docs_checks.sh",
		"tooling_checks.sh",
	} {
		raw, err := os.ReadFile(filepath.Join(root, "scripts", "ci", "test-all", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(
			filepath.Join(dir, "scripts", "ci", "test-all", name),
			raw,
			0o644,
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "scripts", "dev"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "scripts", "release", "post_v0_4"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "scripts", "ci", "test-all.sh"),
		scriptRaw,
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "scripts", "ci", "test.sh"),
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\nexit 1\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "scripts", "dev", "bootstrap.sh"),
		[]byte("#!/usr/bin/env bash\ncp ./tetra ./t\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(
		dir,
		"scripts",
		"release",
		"post_v0_4",
		"memory-100-prod-stable-gate.sh",
	), []byte(("#!/usr/bin/env bash\nset -euo pipefail\nreport_dir=\"\"\nwhile " +
		"[[ $# -gt 0 ]]; do case \"$1\" in --report-dir) " +
		"report_dir=\"$2\"; shift 2 ;; *) shift ;; esac; done\nmkdir -p " +
		"-- \"$report_dir\"\nprintf '{\"schema\":" +
		"\"tetra.memory-100.prod-stable.v1\",\"status\":\"pass\"}\\n' " +
		">\"$report_dir/memory-100-prod-stable-manifest.json\"\nprintf " +
		"'{\"schema\":\"tetra.artifact-hashes.v1\",\"artifacts\":[]}\\n' " +
		">\"$report_dir/artifact-hashes.json\"\n")), 0o755); err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "go"), []byte(`#!/usr/bin/env bash
if [[ "${1-} ${2-} ${3-}" == "test -json ./..." ||
      "${1-} ${2-}" == "run ./tools/cmd/go-shard" ]]; then
  exit 1
fi
if [[ "${1-}" == test ]]; then
  touch "$PWD/repeated-go-test"
  exit 26
fi
if [[ "${1-} ${2-} ${3-}" == "build -buildvcs=false -o" ]]; then
  printf '#!/usr/bin/env bash\nexit 0\n' >"$4"
  chmod +x "$4"
fi
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(`#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "rev-parse" && "${2:-}" == "HEAD" ]]; then
  echo "e2c19b8ee276158f8eb2c54cf61e11bd84952893"
  exit 0
fi
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tetra"), []byte(`#!/usr/bin/env bash
case "$1" in
  version) echo "v0.3.0"; exit 0 ;;
  fmt|smoke) exit 0 ;;
  test) echo '{"cases":[]}'; exit 0 ;;
  check)
    for arg in "$@"; do
      if [[ "$arg" == "--diagnostics=json" ]]; then
        case "$*" in
          *missing-effect-diagnostic.tetra*)
            cat >&2 <<'JSON'
{
  "code": "TETRA2001",
  "message": "function main uses effect 'io' but does not declare it",
  "severity": "error"
}
JSON
            ;;
          *tabs-diagnostic.tetra*)
            cat >&2 <<'JSON'
{
  "code": "TETRA0001",
  "message": "tabs are not supported in Flow indentation",
  "severity": "error"
}
JSON
            ;;
          *planned-actor-diagnostic.tetra*)
            cat >&2 <<'JSON'
{
  "code": "TETRA0001",
  "message": "actor declarations currently support state fields and func methods only",
  "severity": "error"
}
JSON
            ;;
          *)
            cat >&2 <<'JSON'
{
  "code": "TETRA2001",
  "message": "unknown function missing_call",
  "severity": "error"
}
JSON
            ;;
        esac
        exit 1
      fi
    done
    exit 0
    ;;
  build)
    out=""
    prev=""
    for arg in "$@"; do
      if [[ "$prev" == "-o" ]]; then
        out="$arg"
      fi
      prev="$arg"
    done
    if [[ -n "$out" ]]; then
      mkdir -p "$(dirname "$out")"
      printf '\x00\x61\x73\x6d\x01\x00\x00\x00' >"$out"
    fi
    exit 0
    ;;
  targets)
    cat <<'JSON'
{
  "supported": [
    "linux-x64",
    "windows-x64",
    "macos-x64"
  ],
  "build_only": [
    "wasm32-wasi",
    "wasm32-web"
  ],
  "planned": []
}
JSON
    exit 0
    ;;
  doctor)
    cat <<'JSON'
{
  "status": "pass",
  "checks": [
    {"name": "version", "status": "pass"},
    {"name": "supported targets", "status": "pass"},
    {"name": "build-only targets", "status": "pass"},
    {"name": "planned targets", "status": "pass"},
    {"name": "repo root", "status": "pass"},
    {"name": "runtime/selfhost/actors_sysv.tetra", "status": "pass"},
    {"name": "runtime/selfhost/actors_win64.tetra", "status": "pass"},
    {"name": "runtime/selfhost/actors_sysv.tetra", "status": "pass"},
    {"name": "runtime/selfhost/actors_win64.tetra", "status": "pass"},
    {"name": "examples/cli/flow/flow_hello.tetra", "status": "pass"},
    {"name": "docs/generated/manifest.json", "status": "pass"},
    {"name": "docs manifest version", "status": "pass"},
    {"name": "docs manifest surface", "status": "pass"},
    {"name": "smoke sources", "status": "pass"},
    {"name": "runtime exports", "status": "pass"},
    {"name": "target metadata", "status": "pass"},
    {"name": "tooling commands", "status": "pass"}
  ]
}
JSON
    exit 0
    ;;
  *) exit 2 ;;
esac
`), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, shards := range []string{"0", "1"} {
		t.Run("shards="+shards, func(t *testing.T) {
			reportDir := filepath.Join(dir, "report-"+shards)
			cmd := exec.Command(
				"bash",
				"scripts/ci/test-all.sh",
				"--quick",
				"--keep-going",
				"--json-only",
				"--report-dir",
				reportDir,
			)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"TETRA_GO_SHARDS="+shards,
			)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("expected failing keep-going run, got success:\n%s", string(out))
			}
			if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 1 {
				t.Fatalf("exit = %v, output:\n%s", err, string(out))
			}

			var summary struct {
				Status string `json:"status"`
				Steps  []struct {
					Name   string `json:"name"`
					Status string `json:"status"`
				} `json:"steps"`
			}
			if err := json.Unmarshal(out, &summary); err != nil {
				t.Fatalf("summary JSON: %v\n%s", err, string(out))
			}
			if summary.Status != "fail" || len(summary.Steps) != 18 {
				t.Fatalf("summary = %#v", summary)
			}
			if summary.Steps[0].Name != "go test all packages" || summary.Steps[0].Status != "fail" {
				t.Fatalf("first step = %#v", summary.Steps[0])
			}
			for i, name := range []string{
				"unsafe promotion blocker suite", "bounds proof blocker suite",
				"memory fuzz oracle artifact gate", "RAM contract fuzz oracle artifact gate",
				"host leak blocker suite",
			} {
				step := summary.Steps[i+1]
				if step.Name != name || step.Status != "fail" {
					t.Fatalf("dependent gate accepted missing Go results: %#v", step)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "repeated-go-test")); !os.IsNotExist(err) {
				t.Fatalf("a dependent gate launched another Go test stage: %v", err)
			}
			if summary.Steps[6].Name != "bootstrap" || summary.Steps[6].Status != "pass" {
				t.Fatalf("bootstrap step = %#v", summary.Steps[6])
			}
			for _, step := range summary.Steps {
				if step.Name == "Memory100 prod-stable gate" {
					t.Fatalf("quick mode ran stabilization-only Memory100 gate: %#v", step)
				}
			}
			if summary.Steps[len(summary.Steps)-1].Name != "host smoke linux-x64" ||
				summary.Steps[len(summary.Steps)-1].Status != "pass" {
				t.Fatalf("last step = %#v", summary.Steps[len(summary.Steps)-1])
			}
			if _, err := os.Stat(filepath.Join(reportDir, "summary.md")); err != nil {
				t.Fatalf("missing summary.md: %v", err)
			}
		})
	}
}
