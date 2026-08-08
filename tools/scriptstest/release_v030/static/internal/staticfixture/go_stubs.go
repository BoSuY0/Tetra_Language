package staticfixture

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func InstallSummaryEchoingGo(t *testing.T, root string) {
	t.Helper()
	goScript := `#!/usr/bin/env bash
set -euo pipefail

if [[ "${1:-}" != "run" || "${2:-}" != "./tools/cmd/validate-release-state" ]]; then
  exit 0
fi

format="text"
report_dir=""
shift 2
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

if [[ -z "$report_dir" ]]; then
  echo "missing --report-dir" >&2
  exit 2
fi

summary="$report_dir/summary.json"
status="$(sed -n 's/.*"status": "\([^"]*\)".*/\1/p' "$summary" | head -n 1)"
step_count="$(sed -n 's/.*"step_count": \([0-9][0-9]*\).*/\1/p' "$summary" | head -n 1)"
failed_count="$(sed -n 's/.*"failed_count": \([0-9][0-9]*\).*/\1/p' "$summary" | head -n 1)"

if [[ "$format" == "json" ]]; then
  printf '{"status":"pass","last_gate_evidence":{"status":"%s","step_count":%s,"failed_count":%s}}\n' "$status" "$step_count" "$failed_count"
else
  printf 'status: pass\n'
  printf 'last gate evidence: %s (%s failed of %s steps, %s)\n' "$status" "$failed_count" "$step_count" "$summary"
fi
`
	if err := os.WriteFile(filepath.Join(root, "bin", "go"), []byte(goScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

func InstallCanonicalArtifactGo(t *testing.T, root string) {
	t.Helper()
	goScript := `#!/usr/bin/env bash
set -euo pipefail

if [[ "${1:-}" != "run" ]]; then
  exit 0
fi

tool="${2:-}"
shift 2
case "$tool" in
  "./tools/cmd/validate-release-state")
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
    if [[ "$format" == "json" ]]; then
      printf '{"schema":"tetra.release-state.v1alpha1","status":"pass","report_dir":"%s","security_review":{"status":"deferred"}}\n' "$report_dir"
    else
      printf 'status: pass\nreport_dir: %s\n' "$report_dir"
      printf 'security review evidence: deferred (%s/artifacts/security-review.md)\n' "$report_dir"
    fi
    ;;
  "./tools/cmd/validate-artifact-hashes")
    root=""
    out=""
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
      mkdir -p "$(dirname "$out")"
      {
        printf '{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":['
        first=1
        while IFS= read -r file; do
          rel="${file#"$root"/}"
          rel="${rel#./}"
          if [[ "$rel" == "$(basename "$out")" ]]; then
            continue
          fi
          if [[ "$first" -eq 0 ]]; then
            printf ','
          fi
          first=0
          printf '{"path":"%s","sha256":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","size":1}' "$rel"
        done < <(find "$root" -type f | sort)
        printf ']}\n'
      } >"$out"
    fi
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "bin", "go"), []byte(goScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

func InstallCIMissingSignoffFailingFinalArtifactHashGo(t *testing.T, root string) {
	t.Helper()
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("look up go: %v", err)
	}
	counterPath := filepath.Join(root, "artifact-hashes-count")
	goScript := `#!/usr/bin/env bash
set -euo pipefail

if [[ "${1:-}" != "run" ]]; then
  exit 0
fi

tool="${2:-}"
shift 2
case "$tool" in
  */validate_residual_risks.go)
    exec ` + ShellSingleQuote(realGo) + ` run "$tool" "$@"
    ;;
  "./tools/cmd/validate-release-state")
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
    status="$(sed -n 's/.*"status": "\([^"]*\)".*/\1/p' "$summary" | head -n 1)"
    step_count="$(sed -n 's/.*"step_count": \([0-9][0-9]*\).*/\1/p' "$summary" | head -n 1)"
    failed_count="$(sed -n 's/.*"failed_count": \([0-9][0-9]*\).*/\1/p' "$summary" | head -n 1)"
    if [[ "$format" == "json" ]]; then
      printf '{"status":"pass","last_gate_evidence":{"status":"%s","step_count":%s,"failed_count":%s}}\n' "$status" "$step_count" "$failed_count"
    else
      printf 'status: pass\n'
      printf 'last gate evidence: %s (%s failed of %s steps, %s)\n' "$status" "$failed_count" "$step_count" "$summary"
    fi
    ;;
  "./tools/cmd/validate-artifact-hashes")
    count=0
    if [[ -f ` + ShellSingleQuote(counterPath) + ` ]]; then
      count="$(cat ` + ShellSingleQuote(counterPath) + `)"
    fi
    count=$((count + 1))
    printf '%s\n' "$count" >` + ShellSingleQuote(counterPath) + `
    if [[ "$count" -ge 3 ]]; then
      echo "forced CI final artifact-hashes failure" >&2
      exit 1
    fi

    root=""
    out=""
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
      mkdir -p "$(dirname "$out")"
      printf '{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":[]}\n' >"$out"
    fi
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "bin", "go"), []byte(goScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

func InstallFailingFinalArtifactHashGo(t *testing.T, root string) {
	t.Helper()
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("look up go: %v", err)
	}
	counterPath := filepath.Join(root, "artifact-hashes-count")
	goScript := `#!/usr/bin/env bash
set -euo pipefail

if [[ "${1:-}" != "run" ]]; then
  exit 0
fi

tool="${2:-}"
shift 2
case "$tool" in
  */validate_residual_risks.go)
    exec ` + ShellSingleQuote(realGo) + ` run "$tool" "$@"
    ;;
  "./tools/cmd/validate-release-state")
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
    if [[ "$format" == "json" ]]; then
      printf '{"schema":"tetra.release-state.v1alpha1","status":"pass","report_dir":"%s","security_review":{"status":"deferred"}}\n' "$report_dir"
    else
      printf 'status: pass\nreport_dir: %s\n' "$report_dir"
      printf 'security review evidence: deferred (%s/artifacts/security-review.md)\n' "$report_dir"
    fi
    ;;
  "./tools/cmd/validate-artifact-hashes")
    count=0
    if [[ -f ` + ShellSingleQuote(counterPath) + ` ]]; then
      count="$(cat ` + ShellSingleQuote(counterPath) + `)"
    fi
    count=$((count + 1))
    printf '%s\n' "$count" >` + ShellSingleQuote(counterPath) + `
    if [[ "$count" -ge 5 ]]; then
      echo "forced final artifact-hashes failure" >&2
      exit 1
    fi

    root=""
    out=""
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
      mkdir -p "$(dirname "$out")"
      {
        printf '{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":['
        first=1
        while IFS= read -r file; do
          rel="${file#"$root"/}"
          rel="${rel#./}"
          if [[ "$rel" == "$(basename "$out")" ]]; then
            continue
          fi
          if [[ "$first" -eq 0 ]]; then
            printf ','
          fi
          first=0
          printf '{"path":"%s","sha256":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","size":1}' "$rel"
        done < <(find "$root" -type f | sort)
        printf ']}\n'
      } >"$out"
    fi
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "bin", "go"), []byte(goScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

func InstallFailingSecurityReviewSha256(t *testing.T, root string) {
	t.Helper()
	realSha256sum, err := exec.LookPath("sha256sum")
	if err != nil {
		t.Fatalf("look up sha256sum: %v", err)
	}
	shaScript := `#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  */artifacts/security-review.md)
    echo "forced detached security-review hash failure" >&2
    exit 1
    ;;
esac
exec ` + ShellSingleQuote(realSha256sum) + ` "$@"
`
	if err := os.WriteFile(
		filepath.Join(root, "bin", "sha256sum"),
		[]byte(shaScript),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
}

func InstallPortablePythonCanonicalizers(t *testing.T, root string) string {
	t.Helper()
	binDir := filepath.Join(root, "bin")
	markerPath := filepath.Join(root, "python3-canonicalizer.log")
	pythonScript := `#!/usr/bin/env bash
set -euo pipefail
echo "bare python should not be required for artifact manifest canonicalization" >&2
exit 127
`
	if err := os.WriteFile(filepath.Join(binDir, "python"), []byte(pythonScript), 0o755); err != nil {
		t.Fatal(err)
	}
	python3Script := `#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" != "-" || -z "${2:-}" ]]; then
  echo "unexpected python3 canonicalizer args: $*" >&2
  exit 2
fi
cat >/dev/null
manifest_path="$2"
printf 'python3 canonicalized %s\n' "$manifest_path" >>` + ShellSingleQuote(markerPath) + `
cat >"$manifest_path" <<'JSON'
{
  "schema": "tetra.release-artifact-hashes.v1alpha1",
  "root": ".",
  "artifacts": [
    {
      "path": "summary.json",
      "sha256": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "size": 1
    }
  ]
}
JSON
`
	if err := os.WriteFile(
		filepath.Join(binDir, "python3"),
		[]byte(python3Script),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	return markerPath
}
