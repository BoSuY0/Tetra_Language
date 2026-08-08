package releasefixture

import (
	"os"
	"path/filepath"
	"testing"
)

func GateFakeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{
		"bin",
		"docs/baselines",
		"docs/generated/v1_0",
		"docs/release/v1_0",
		"examples/flow",
		"examples/ui",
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
	for _, rel := range []string{
		"scripts/release/v1_0/gate.sh",
		"scripts/release/v1_0/gate/helpers.sh",
		"scripts/release/v1_0/gate/reporting.sh",
		"scripts/release/v1_0/gate/checks.sh",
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
	if err := os.WriteFile(
		filepath.Join(root, "examples", "ui", "ui_web_smoke.tetra"),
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

	writeScript("scripts/dev/bootstrap.sh", "#!/usr/bin/env bash\nset -euo pipefail\nexit 0\n")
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
	writeScript("scripts/release/v1_0/wasi-smoke.sh", `#!/usr/bin/env bash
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
	writeScript("scripts/release/v1_0/web-smoke.sh", `#!/usr/bin/env bash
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
	writeScript("scripts/release/v1_0/api-diff.sh", `#!/usr/bin/env bash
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
mkdir -p "$report_dir"
printf '# API Docs\n' >"$report_dir/api-docs.md"
printf '{"review":{"status":"clean"},"diff":{"added":[],"removed":[],"changed":[]}}\n' >"$report_dir/api-diff.json"
`)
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
		"scripts/release/v1_0/security-review.sh",
		"#!/usr/bin/env bash\nset -euo pipefail\nexit 0\n",
	)

	tetra := `#!/usr/bin/env bash
set -euo pipefail
cmd="${1:-}"
shift || true
case "$cmd" in
  version)
    echo "v1.0.0"
    ;;
  targets|doctor)
    printf '{"status":"pass"}\n'
    ;;
  check|fmt)
    if [[ "$cmd" == "check" && "${1:-}" == "--diagnostics=json" ]]; then
      printf '{"severity":"error","message":"fake diagnostic","range":{"start":{"line":1,"column":1},"end":{"line":1,"column":2}}}\n' >&2
      exit 1
    fi
    exit 0
    ;;
  test)
    printf '{"status":"pass","tests":[]}\n'
    ;;
  doc)
    printf '# Tetra Docs\n'
    ;;
  smoke)
    report=""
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
        *)
          shift
          ;;
      esac
    done
    if [[ "$list_mode" == "true" && -z "$report" ]]; then
      printf '{"status":"pass","cases":[]}\n'
      exit 0
    fi
    mkdir -p "$(dirname "$report")"
    printf '{"status":"pass","cases":[]}\n' >"$report"
    ;;
  *)
    echo "unexpected tetra command: $cmd $*" >&2
    exit 2
    ;;
esac
`
	writeScript("tetra", tetra)
	writeScript("t", tetra)

	writeScript("bin/git", `#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  ls-files)
    printf 'examples/flow/flow_hello.tetra\nexamples/ui/ui_web_smoke.tetra\n'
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
	writeScript("bin/go", `#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "run" ]]; then
  shift
  tool="${1:-}"
  shift || true
  case "$tool" in
    ./tools/cmd/gen-manifest)
      out=""
      while [[ $# -gt 0 ]]; do
        case "$1" in
          -o)
            out="$2"
            shift 2
            ;;
          *)
            shift
            ;;
        esac
      done
      mkdir -p "$(dirname "$out")"
      printf '{}\n' >"$out"
      ;;
    ./tools/cmd/gen-docs)
      printf '# API Docs\n'
      ;;
    ./tools/cmd/validate-release-state)
      format="text"
      report_dir=""
      while [[ $# -gt 0 ]]; do
        case "$1" in
          --format=*)
            format="${1#--format=}"
            shift
            ;;
          --format)
            format="$2"
            shift 2
            ;;
          --report-dir)
            report_dir="$2"
            shift 2
            ;;
          *)
            shift
            ;;
        esac
      done
      summary="$report_dir/summary.json"
      if [[ ! -s "$summary" ]]; then
        echo "validate-release-state: missing current summary $summary" >&2
        exit 1
      fi
      status="$(sed -n 's/.*"status": "\([^"]*\)".*/\1/p' "$summary" | head -n 1)"
      step_count="$(sed -n 's/.*"step_count": \([0-9][0-9]*\).*/\1/p' "$summary" | head -n 1)"
      failed_count="$(sed -n 's/.*"failed_count": \([0-9][0-9]*\).*/\1/p' "$summary" | head -n 1)"
      if [[ "$format" == "json" ]]; then
        printf '{"schema":"tetra.release-state.v1alpha1","status":"pass","last_gate_evidence":{"status":"%s","step_count":%s,"failed_count":%s}}\n' "$status" "$step_count" "$failed_count"
      else
        printf 'status: pass\nlast gate evidence: %s (%s failed of %s steps)\n' "$status" "$failed_count" "$step_count"
      fi
      ;;
    ./tools/cmd/validate-artifact-hashes)
      out=""
      root=""
      while [[ $# -gt 0 ]]; do
        case "$1" in
          --root)
            root="$2"
            shift 2
            ;;
          --out)
            out="$2"
            shift 2
            ;;
          *)
            shift
            ;;
        esac
      done
      if [[ -n "$out" ]]; then
        if [[ -z "$root" ]]; then
          root="$(dirname "$out")"
        fi
        mkdir -p "$(dirname "$out")"
        {
          printf '{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":['
          first="true"
          while IFS= read -r file; do
            rel="${file#"$root"/}"
            if [[ "$rel" == "artifact-hashes.json" ]]; then
              continue
            fi
            if [[ "$first" == "true" ]]; then
              first="false"
            else
              printf ','
            fi
            size="$(wc -c <"$file" | tr -d ' ')"
            printf '{"path":"%s","sha256":"sha256:0000000000000000000000000000000000000000000000000000000000000000","size":%s}' "$rel" "$size"
          done < <(find "$root" -type f | sort)
          printf ']}\n'
        } >"$out"
      fi
      ;;
  esac
fi
exit 0
`)

	return root
}
