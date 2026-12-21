package testall

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func shellScript(lines ...string) []byte {
	return []byte(strings.Join(lines, "\n") + "\n")
}

func fakeGoStageEvents(t *testing.T, mode string) []byte {
	t.Helper()
	fixtures := filepath.Join(repoRoot(t), "tools", "scriptstest", "test_all", "testdata")
	path := filepath.Join(fixtures, "emit-go-events")
	out, err := exec.Command("bash", path, mode).Output()
	if err != nil {
		t.Fatalf("read fake Go results: %v", err)
	}
	return out
}

func testAllFakeRepo(t *testing.T, failFmt bool) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "dev"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "release", "v1_0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "release", "post_v0_4"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "ci", "test-all.sh"),
		filepath.Join(root, "scripts", "ci", "test-all.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	testAllHelperDir := filepath.Join(root, "scripts", "ci", "test-all")
	if err := os.MkdirAll(testAllHelperDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"helpers.sh",
		"reporting.sh",
		"core_checks.sh",
		"blocker_gates.sh",
		"go_results.py",
		"smoke_docs_checks.sh",
		"tooling_checks.sh",
	} {
		if err := copyFile(
			filepath.Join(repoRoot(t), "scripts", "ci", "test-all", name),
			filepath.Join(testAllHelperDir, name),
			0o644,
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "dev", "bootstrap.sh"),
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\ncp ./tetra ./t\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "ci", "test.sh"),
		shellScript("#!/usr/bin/env bash", "set -euo pipefail",
			"go test -json ./... ./compiler/... ./cli/... ./tools/..."),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "release", "wasi-smoke.sh"),
		shellScript(
			"#!/usr/bin/env bash",
			"set -euo pipefail",
			`report=""`,
			`while [[ $# -gt 0 ]]; do`,
			`  case "$1" in`,
			`    --report) report="$2"; shift 2 ;;`,
			`    *) shift ;;`,
			`  esac`,
			`done`,
			`mkdir -p "$(dirname "$report")"`,
			`printf '{"status":"pass","cases":[]}\n' >"$report"`,
		),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "release", "web-smoke.sh"),
		shellScript(
			"#!/usr/bin/env bash",
			"set -euo pipefail",
			`report=""`,
			`while [[ $# -gt 0 ]]; do`,
			`  case "$1" in`,
			`    --report) report="$2"; shift 2 ;;`,
			`    *) shift ;;`,
			`  esac`,
			`done`,
			`if [[ "${TETRA_FAKE_SKIP_WEB_UI_SMOKE_REPORT:-}" == "1" ]]; then`,
			`  exit 0`,
			`fi`,
			`mkdir -p "$(dirname "$report")"`,
			`printf '{"status":"pass","ui_schema":"tetra.ui.bundle.v1","cases":[]}\n' >"$report"`,
		),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "release", "api-diff.sh"),
		shellScript(
			"#!/usr/bin/env bash",
			"set -euo pipefail",
			`report_dir=""`,
			`while [[ $# -gt 0 ]]; do`,
			`  case "$1" in`,
			`    --report-dir) report_dir="$2"; shift 2 ;;`,
			`    *) shift ;;`,
			`  esac`,
			`done`,
			`mkdir -p "$report_dir"`,
			`cat >"$report_dir/api-diff.json" <<'JSON'`,
			`{"review":{"status":"clean"},"diff":{"added":[],"removed":[],"changed":[]}}`,
			`JSON`,
		),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "release", "post_v0_4", "memory-100-prod-stable-gate.sh"),
		shellScript(
			"#!/usr/bin/env bash",
			"set -euo pipefail",
			`report_dir=""`,
			`while [[ $# -gt 0 ]]; do`,
			`  case "$1" in`,
			`    --report-dir) report_dir="$2"; shift 2 ;;`,
			`    *) shift ;;`,
			`  esac`,
			`done`,
			`mkdir -p -- "$report_dir"`,
			`cat >"$report_dir/memory-100-prod-stable-manifest.json" <<'JSON'`,
			`{"schema":"tetra.memory-100.prod-stable.v1","status":"pass"}`,
			`JSON`,
			`cat >"$report_dir/artifact-hashes.json" <<'JSON'`,
			`{"schema":"tetra.artifact-hashes.v1","artifacts":[]}`,
			`JSON`,
		),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs", "generated"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "docs", "generated", "manifest.json"),
		[]byte("{}\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"emit-go-events", "go-stage.tsv"} {
		path := filepath.Join(repoRoot(t), "tools", "scriptstest", "test_all", "testdata", name)
		if err := copyFile(path, filepath.Join(binDir, name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	goScript := ("#!/usr/bin/env bash\nset -euo pipefail\nfake_go_original_argv=" +
		"(\"$@\")\nfake_go_script_dir=\"$(cd \"$(dirname \"${BASH_SOURCE[0]" +
		"}\")\" && pwd -P 2>/dev/null || true)\"\nfake_go_repo_root=\"\"\nif" +
		" [[ -n \"$fake_go_script_dir\" ]]; then\n  fake_go_repo_root=\"$" +
		"(cd \"$fake_go_script_dir/..\" && pwd -P 2>/dev/null || true)\"" +
		"\nfi\nfake_go_trace_file=\"\"\nif [[ -n \"$fake_go_repo_root\" ]]; " +
		"then\n  mkdir -p \"$fake_go_repo_root/.test-all-trace\" 2>/dev/" +
		"null || true\n  fake_go_trace_file=\"$(mktemp \"$fake_go_repo_r" +
		"oot/.test-all-trace/go.XXXXXX.trace\" 2>/dev/null || true)\"\nf" +
		"i\ntrace_command=\"${1:-}\"\ntrace_package=\"\"\ntrace_list_mode=0\n" +
		"trace_list_pattern=\"\"\ntrace_selected_list_case=\"\"\ntrace_list" +
		"_result=\"\"\ntrace_emitted_line_count=0\ntrace_target_host_repo" +
		"rt_env_present=0\nif [[ -n \"${TETRA_WINDOWS_UI_RUNTIME_REPORT" +
		":-}\" ||\n  -n \"${TETRA_MACOS_UI_RUNTIME_REPORT:-}\" ]]; then\n " +
		" trace_target_host_report_env_present=1\nfi\nfake_go_cwd_relat" +
		"ive() {\n  local cwd\n  cwd=\"$(pwd -P 2>/dev/null || true)\"\n  " +
		"if [[ -n \"$fake_go_repo_root\" && \"$cwd\" == \"$fake_go_repo_ro" +
		"ot\" ]]; then\n    printf '.'\n  elif [[ -n \"$fake_go_repo_root" +
		"\" && \"$cwd\" == \"$fake_go_repo_root/\"* ]]; then\n    printf '%" +
		"s' \"${cwd#\"$fake_go_repo_root/\"}\"\n  else\n    printf '<outsid" +
		"e-fake-repo>'\n  fi\n}\nfake_go_argv() {\n  local first=1\n  loca" +
		"l arg\n  for arg in \"$@\"; do\n    if [[ \"$first\" == 0 ]]; then" +
		"\n      printf ' '\n    fi\n    first=0\n    printf '%q' \"$(fake" +
		"_go_sanitize_arg \"$arg\")\"\n  done\n}\nfake_go_sanitize_arg() {\n" +
		"  local arg=\"$1\"\n  local upper=\"${arg^^}\"\n  case \"$upper\" in" +
		"\n    *AUTHORIZATION*|*CREDENTIAL*|*PASSWORD*|*SECRET*|*TOKEN" +
		"*)\n      printf '<redacted>'\n      return 0\n      ;;\n  esac\n" +
		"  if [[ -n \"$fake_go_repo_root\" && \"$arg\" == \"$fake_go_repo_" +
		"root\" ]]; then\n    printf '<fake-repo-path>'\n  elif [[ -n \"$" +
		"fake_go_repo_root\" && \"$arg\" == \"$fake_go_repo_root/\"* ]]; t" +
		"hen\n    printf '<fake-repo-path>'\n  else\n    printf '%s' \"$a" +
		"rg\"\n  fi\n}\nfake_go_write_trace() {\n  local exit_code=\"$1\"\n  " +
		"shift || true\n  [[ -n \"$fake_go_trace_file\" ]] || return 0\n " +
		" {\n    printf 'schema=test_all_fake_go_trace_v1\\n'\n    print" +
		"f 'pid=%s\\n' \"$$\"\n    printf 'ppid=%s\\n' \"$PPID\"\n    printf " +
		"'cwd_relative_to_fake_repo=%s\\n' \"$(fake_go_cwd_relative)\"\n " +
		"   printf 'argv='\n    fake_go_argv \"$@\"\n    printf '\\n'\n    " +
		"printf 'command=%s\\n' \"$trace_command\"\n    printf 'package=%" +
		"s\\n' \"$trace_package\"\n    printf 'list_mode=%s\\n' \"$trace_li" +
		"st_mode\"\n    printf 'list_pattern=%s\\n' \"$trace_list_pattern" +
		"\"\n    printf 'skip_unsafe_present=%s\\n' \"$([[ -n \"${TETRA_FA" +
		"KE_SKIP_UNSAFE_PROMOTION_LIST:-}\" ]] && printf 1 || printf 0" +
		")\"\n    printf 'skip_bounds_present=%s\\n' \"$([[ -n \"${TETRA_F" +
		"AKE_SKIP_BOUNDS_PROOF_LIST:-}\" ]] && printf 1 || printf 0)\"\n" +
		"    printf 'skip_host_leak_present=%s\\n' \"$([[ -n \"${TETRA_F" +
		"AKE_SKIP_HOST_LEAK_LIST:-}\" ]] && printf 1 || printf 0)\"\n   " +
		" printf 'skip_memory_fuzz_present=%s\\n' \"$([[ -n \"${TETRA_FA" +
		"KE_SKIP_MEMORY_FUZZ_ORACLE_LIST:-}\" ]] && printf 1 || printf" +
		" 0)\"\n    printf 'skip_ram_contract_present=%s\\n' \"$([[ -n \"$" +
		"{TETRA_FAKE_SKIP_RAM_CONTRACT_LIST:-}\" ]] && printf 1 || pri" +
		"ntf 0)\"\n    printf 'target_host_report_env_present=%s\\n' \"$t" +
		"race_target_host_report_env_present\"\n    printf 'selected_li" +
		"st_case=%s\\n' \"$trace_selected_list_case\"\n    printf 'list_r" +
		"esult=%s\\n' \"$trace_list_result\"\n    printf 'emitted_line_co" +
		"unt=%s\\n' \"$trace_emitted_line_count\"\n    printf 'exit_code=" +
		"%s\\n' \"$exit_code\"\n  } >\"$fake_go_trace_file\" 2>/dev/null ||" +
		" true\n}\ntrap 'fake_go_write_trace \"$?\" \"${fake_go_original_a" +
		"rgv[@]}\"' EXIT\nif [[ -n \"${TETRA_FAKE_GO_LOG:-}\" ]]; then\n  " +
		"printf '%s\\n' \"$*\" >>\"$TETRA_FAKE_GO_LOG\"\nfi\nif [[ \"${TETRA_" +
		"FAKE_FORBID_TARGET_HOST_REPORT_ENV:-}\" == \"1\" ]]; then\n  if " +
		"[[ -n \"${TETRA_WINDOWS_UI_RUNTIME_REPORT:-}\" ||\n    -n \"${TE" +
		"TRA_MACOS_UI_RUNTIME_REPORT:-}\" ]]; then\n    echo \"target-ho" +
		"st report env leaked into fake go\" >&2\n    exit 44\n  fi\nfi\n" +
		`if [[ "${1-} ${2-}" == "run ./tools/cmd/repo" ]]; then
  set -- run "$3" "${@:4}"
fi
if [[ "${1-} ${2-} ${3-}" == "run validate-test-report --run-native=./tetra" ]]; then
  [[ "$4 $5" == "--source-roots=examples,lib,packages --source-target=linux-x64" ]]
  exec ./tetra test --require-tests --report=json --target=linux-x64 examples lib packages
fi
` +
		"emit_tetra_api_metadata() {\n  printf '%s' '<!-- tetra-api-met" +
		"adata: {\"schema\":\"tetra.api.v1alpha1\",'\n  printf '%s' '\"api_" +
		"hash\":\"sha256:ede46e5e34948c25f6ec38b0b963a2d8d42f5aa'\n  pri" +
		"ntf '%s' '09071128581ee08271e966459\",'\n  printf '%s\\n\\n' '\"m" +
		"odule_count\":1,\"entry_count\":1} -->'\n}\nif [[ \"${1:-}\" == \"ru" +
		"n\" ]] &&\n  [[ \"${2:-}\" == \"validate-test-all-sum" +
		"mary\" ]] &&\n  [[ \"${TETRA_FAIL_SUMMARY_VALIDATOR:-}\" == \"1\" " +
		"]]; then\n  echo \"summary validator unavailable\" >&2\n  exit 2" +
		"3\nfi\nif [[ \"${1:-}\" == \"run\" ]] &&\n  [[ \"${2:-}\" == \"" +
		"validate-smoke-list\" ]] &&\n  [[ \"${TETRA_FAKE_SMOKE_REP" +
		"ORT_FAIL:-}\" == \"1\" ]]; then\n  echo \"smoke list validator fa" +
		"iled\" >&2\n  exit 23\nfi\nif [[ \"${1:-}\" == \"run\" && \"${2:-}\" =" +
		"= \"./tools/cmd/json-to-toon\" ]]; then\n  out=\"\"\n  shift 2\n  w" +
		"hile [[ $# -gt 0 ]]; do\n    case \"$1\" in\n      --out)\n      " +
		"  out=\"$2\"\n        shift 2\n        ;;\n      *)\n        shift" +
		"\n        ;;\n    esac\n  done\n  if [[ -n \"$out\" ]]; then\n    m" +
		"kdir -p \"$(dirname \"$out\")\"\n    printf 'status: pass\\n' >\"$o" +
		"ut\"\n  fi\n  exit 0\nfi\nif [[ \"${1:-}\" == \"run\" && \"${2:-}\" == " +
		"\"gen-manifest\" ]]; then\n  out=\"\"\n  shift 2\n  whi" +
		"le [[ $# -gt 0 ]]; do\n    case \"$1\" in\n      -o)\n        out" +
		"=\"$2\"\n        shift 2\n        ;;\n      *)\n        shift\n    " +
		"    ;;\n    esac\n  done\n  if [[ -n \"$out\" ]]; then\n    printf" +
		" '{}\\n' >\"$out\"\n  fi\nfi\nif [[ \"${1:-}\" == \"run\" && \"${2:-}\" " +
		"== \"gen-docs\" ]]; then\n  printf '%s\\n' '# Genera" +
		"ted Tetra API Docs' ''\n  emit_tetra_api_metadata\n  printf '%" +
		"s\\n' '## examples' '' '### Functions' ''\n  printf '%b\\n' '- " +
		"\\x60func main() -> Int\\x60'\n  exit 0\nfi\nif [[ \"${1:-}\" == \"r" +
		"un\" && \"${2:-}\" == \"validate-safety-readiness\" ]" +
		"]; then\n  if [[ \"${TETRA_FAIL_SAFETY_READINESS:-}\" == \"1\" ]]" +
		"; then\n    echo \"safety readiness failed\" >&2\n    exit 19\n  " +
		"fi\n  out=\"\"\n  shift 2\n  while [[ $# -gt 0 ]]; do\n    case \"$" +
		"1\" in\n      --out)\n        out=\"$2\"\n        shift 2\n        " +
		";;\n      *)\n        shift\n        ;;\n    esac\n  done\n  if [[" +
		" -n \"$out\" ]]; then\n    mkdir -p \"$(dirname \"$out\")\"\n    cat" +
		" >\"$out\" <<'JSON'\n{\"schema\":\"tetra.safety-readiness.v1\",\"sta" +
		"tus\":\"pass\",\"version\":\"v0.4.0\",\"required_features\":[]}\nJSON\n" +
		"  fi\n  exit 0\nfi\nif [[ \"${1:-}\" == \"run\" && \"${2:-}\" == \"" +
		"memory-fuzz-short\" ]]; then\n  report_dir=\"\"\n  shift" +
		" 2\n  while [[ $# -gt 0 ]]; do\n    case \"$1\" in\n      --repor" +
		"t-dir)\n        report_dir=\"$2\"\n        shift 2\n        ;;\n  " +
		"    *)\n        shift\n        ;;\n    esac\n  done\n  if [[ -n \"" +
		"$report_dir\" ]]; then\n    mkdir -p -- \"$report_dir\"\n    cat " +
		">\"$report_dir/memory-fuzz-oracle.json\" <<'JSON'\n{\"schema_ver" +
		"sion\":\"tetra.memory-fuzz.oracle.v1\",\"scope\":\"memory_producti" +
		"on_core_v1_mpc15\"}\nJSON\n    cat >\"$report_dir/summary.md\" <<" +
		"'MD'\n# Memory Fuzz Short Summary\n\n- tier: Tier 1 short CI sm" +
		"oke\n- report: memory-fuzz-oracle.json\nMD\n    memory_fuzz_cmd" +
		"=\"go run ./tools/cmd/repo memory-fuzz-short\"\n    memory_fuzz_cmd=" +
		"\"$memory_fuzz_cmd --tier 1 --report-dir <artifact-dir>\"\n    " +
		"validate_fuzz_cmd=\"go run ./tools/cmd/repo validate-memory-fuzz-o" +
		"racle\"\n    validate_fuzz_cmd=\"$validate_fuzz_cmd --report <a" +
		"rtifact-dir>/memory-fuzz-oracle.json\"\n    validate_fuzz_cmd=" +
		"\"$validate_fuzz_cmd --artifact-dir <artifact-dir>\"\n    cat >" +
		"\"$report_dir/summary.json\" <<JSON\n{\n  \"schema_version\": \"tet" +
		"ra.memory-fuzz-short.summary.v1\",\n  \"kind\": \"tier1_short_ci_" +
		"smoke\",\n  \"tier\": \"tier1_short_ci_smoke\",\n  \"status\": \"pass\"" +
		",\n  \"artifacts\": {\n    \"oracle_report\": \"memory-fuzz-oracle." +
		"json\",\n    \"summary_md\": \"summary.md\",\n    \"summary_json\": \"" +
		"summary.json\"\n  },\n  \"commands\": [\n    {\n      \"name\": \"memo" +
		"ry-fuzz-short\",\n      \"command\": \"$memory_fuzz_cmd\",\n      \"" +
		"status\": \"pass\"\n    },\n    {\n      \"name\": \"validate-memory-" +
		"fuzz-oracle\",\n      \"command\": \"$validate_fuzz_cmd\",\n      \"" +
		"status\": \"pass\"\n    }\n  ]\n}\nJSON\n  fi\n  exit 0\nfi\nif [[ \"${1" +
		":-}\" == \"run\" && \"${2:-}\" == \"ram-contract-fuzz-" +
		"short\" ]]; then\n  report_dir=\"\"\n  shift 2\n  while [[ $# -gt " +
		"0 ]]; do\n    case \"$1\" in\n      --report-dir)\n        report" +
		"_dir=\"$2\"\n        shift 2\n        ;;\n      *)\n        shift\n" +
		"        ;;\n    esac\n  done\n  if [[ -n \"$report_dir\" ]]; then" +
		"\n    mkdir -p -- \"$report_dir\"\n    cat >\"$report_dir/ram-con" +
		"tract-fuzz-oracle.json\" <<JSON\n{\"schema\":\"tetra.ram-contract" +
		"-fuzz-oracle.v1\",\"status\":\"pass\",\"artifact_dir\":\"$report_dir" +
		"\"}\nJSON\n    cat >\"$report_dir/ram-contract-report.json\" <<'J" +
		"SON'\n{\n  \"schema_version\": \"tetra.ram-contract-report.v1\",\n " +
		" \"entrypoint\": \"main\",\n  \"target\": \"linux-x64\",\n  \"git_head\"" +
		": \"e2c19b8ee276158f8eb2c54cf61e11bd84952893\",\n  \"rows\": [],\n" +
		"  \"blockers\": [],\n  \"summary\": {\n    \"total_heap_bytes\": 0,\n" +
		"    \"total_copy_bytes\": 0,\n    \"unbounded_rows\": 0,\n    \"hea" +
		"p_blockers\": 0,\n    \"copy_blockers\": 0\n  }\n}\nJSON\n    cat >\"" +
		"$report_dir/memory-grade-report.json\" <<'JSON'\n{\n  \"schema_v" +
		"ersion\": \"tetra.memory-grade-report.v1\",\n  \"grade\": \"M0\",\n  " +
		"\"reasons\": [\"no heap or copy blockers\"],\n  \"ram_contract_rep" +
		"ort\": \"ram-contract-report.json\"\n}\nJSON\n    cat >\"$report_di" +
		"r/proof-store-summary.json\" <<'JSON'\n{\"schema_version\":\"tetr" +
		"a.proof-store-summary.v1\",\"proofs\":[],\"invalid_references\":[" +
		"]}\nJSON\n    cat >\"$report_dir/validation-pipeline-coverage.j" +
		"son\" <<'JSON'\n{\n  \"schema_version\": \"tetra.validation-pipeli" +
		"ne-coverage.v1\",\n  \"stages\": [{\"name\":\"ram-contract\",\"status" +
		"\":\"pass\"}]\n}\nJSON\n    cat >\"$report_dir/heap-blockers.json\" " +
		"<<'JSON'\n{\"schema_version\":\"tetra.ram-blockers.v1\",\"kind\":\"h" +
		"eap\",\"blockers\":[]}\nJSON\n    cat >\"$report_dir/copy-blockers" +
		".json\" <<'JSON'\n{\"schema_version\":\"tetra.ram-blockers.v1\",\"k" +
		"ind\":\"copy\",\"blockers\":[]}\nJSON\n  fi\n  exit 0\nfi\nif [[ \"${1-" +
		"}\" == test && \"${2-}\" == -json && \"${3-}\" == ./... ]] ||\n   " +
		"[[ \"${1-}\" == run && \"${2-}\" == ./tools/cmd/go-shard ]]; the" +
		"n\n  trace_package=./...\n  trace_list_result=normal\n  if [[ \"" +
		"${TETRA_FAKE_SKIP_UNSAFE_PROMOTION_LIST:-0}\" == 1 ||\n      \"" +
		"${TETRA_FAKE_SKIP_BOUNDS_PROOF_LIST:-0}\" == 1 ||\n      \"${TE" +
		"TRA_FAKE_SKIP_HOST_LEAK_LIST:-0}\" == 1 ||\n      \"${TETRA_FAK" +
		"E_SKIP_MEMORY_FUZZ_ORACLE_LIST:-0}\" == 1 ||\n      \"${TETRA_F" +
		"AKE_SKIP_RAM_CONTRACT_LIST:-0}\" == 1 ]]; then\n    trace_list" +
		"_result=skipped_by_explicit_control\n  fi\n  bash \"$fake_go_re" +
		"po_root/bin/emit-go-events\"\n  exit $?\nfi\nif [[ \"${1-}\" == bu" +
		"ild && \"${2-}\" == -buildvcs=false && \"${3-}\" == -o ]]; then\n" +
		"  printf '#!/usr/bin/env bash\nexec %q run %q \"$@\"\n' \"$0\" \"$5" +
		"\" >\"$4\"\n  chmod +x \"$4\"\nfi\nexit 0\n")
	marker := `if [[ "${1:-}" == "run" && "${2:-}" == "./tools/cmd/json-to-toon" ]]; then`
	currentStabilityHandlers := `if [[ "${1:-}" == "run" ]] &&
  [[ "${2:-}" == "validate-memory-closure-v2" ]]; then
  printf '%s\n' '{"schema":"tetra.memory.functional-closure.v2","status":"pass"}'
  exit 0
fi
if [[ "${1:-}" == "run" && "${2:-}" == "validate-surface2-truth" ]]; then
  out=""
  shift 2
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --out) out="$2"; shift 2 ;;
      *) shift ;;
    esac
  done
  if [[ -n "$out" ]]; then
    mkdir -p "$(dirname "$out")"
    printf '%s\n' \
      '{"schema":"tetra.surface2.truth-reset.v1","status":"promotion_candidate"}' >"$out"
  fi
  exit 0
fi
if [[ "${1:-}" == "run" && "${2:-}" == "validate-artifact-hashes" ]]; then
  out=""
  write=false
  shift 2
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --write) write=true; shift ;;
      --out) out="$2"; shift 2 ;;
      *) shift ;;
    esac
  done
  if [[ "$write" == true && -n "$out" ]]; then
    mkdir -p "$(dirname "$out")"
    printf '%s\n' '{"schema":"tetra.release-artifact-hashes.v1alpha1","artifacts":[]}' >"$out"
  fi
  exit 0
fi
`
	goScript = strings.Replace(goScript, marker, currentStabilityHandlers+marker, 1)
	if err := os.WriteFile(filepath.Join(binDir, "go"), []byte(goScript), 0o755); err != nil {
		t.Fatal(err)
	}
	gitScript := `#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "rev-parse" && "${2:-}" == "HEAD" ]]; then
  echo "e2c19b8ee276158f8eb2c54cf61e11bd84952893"
  exit 0
fi
if [[ "${1:-}" == "diff" && "${2:-}" == "--check" ]]; then
  exit 0
fi
exit 0
`
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(gitScript), 0o755); err != nil {
		t.Fatal(err)
	}
	tetra := `#!/usr/bin/env bash
set -euo pipefail
emit_tetra_api_metadata() {
  printf '%s' '<!-- tetra-api-metadata: {"schema":"tetra.api.v1alpha1",'
  printf '%s' '"api_hash":"sha256:ede46e5e34948c25f6ec38b0b963a2d8d42f5aa'
  printf '%s' '09071128581ee08271e966459",'
  printf '%s\n\n' '"module_count":1,"entry_count":1} -->'
}
emit_diag() {
  printf '{"code":"%s","message":"%s","severity":"error"}\n' "$1" "$2" >&2
}
cmd="${1:-}"
shift || true
	case "$cmd" in
	  version)
	    echo "${TETRA_FAKE_TETRA_VERSION:-v0.4.0}"
	    ;;
  fmt)
    if [[ "${TETRA_FAIL_FMT:-}" == "1" ]]; then
      echo "format mismatch" >&2
      exit 7
    fi
    ;;
  test)
    for arg in "$@"; do
      if [[ "$arg" == "--report=json" ]]; then
        cat <<'JSON'
{"total":1,"passed":1,"failed":0,"target":"linux-x64","duration_ms":1,
"files":[{"filename":"examples/a.t4","total":1,"passed":1,"failed":0,"duration_ms":1}],
"results":[{"name":"ok","filename":"examples/a.t4","index":0,
"function_name":"__tetra_test_0_ok","exit_code":0,"passed":true,"duration_ms":1}]}
JSON
        exit 0
      fi
    done
    ;;
  check)
    for arg in "$@"; do
      if [[ "$arg" == "--diagnostics=json" ]]; then
        case "$*" in
          *missing-effect-diagnostic.tetra*)
            emit_diag "TETRA2001" "function main uses effect 'io' but does not declare it"
            ;;
          *tabs-diagnostic.tetra*)
            emit_diag "TETRA0001" "tabs are not supported in Flow indentation"
            ;;
          *planned-actor-diagnostic.tetra*)
            actor_msg="actor declarations currently support state fields"
            actor_msg="$actor_msg and func methods only"
            emit_diag "TETRA0001" "$actor_msg"
            ;;
          *)
            emit_diag "TETRA2001" "unknown function missing_call"
            ;;
        esac
        exit 1
      fi
    done
    ;;
  doc)
    printf '%s\n' '# Tetra API Docs' ''
    emit_tetra_api_metadata
    printf '%s\n' '## examples' '' '### Functions' ''
    printf '%b\n' '- \x60func main() -> Int\x60'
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
    ;;
  targets)
    cat <<'JSON'
{
  "supported": ["linux-x64","windows-x64","macos-x64"],
  "build_only": ["wasm32-wasi","wasm32-web"],
  "planned": []
}
JSON
    ;;
  features)
    printf '{"schema":"tetra.features.v1","version":"v0.4.0","features":[]}\n'
    ;;
  doctor)
    if [[ "${TETRA_FAKE_ZERO_DOCTOR_REPORT:-}" == "1" ]]; then
      exit 0
    fi
    cat <<'JSON'
{
  "status": "pass",
  "checks": [
    {"name":"version","status":"pass"},
    {"name":"supported targets","status":"pass"},
    {"name":"build-only targets","status":"pass"},
    {"name":"planned targets","status":"pass"},
    {"name":"repo root","status":"pass"},
    {"name":"__rt/actors_sysv.tetra","status":"pass"},
    {"name":"__rt/actors_win64.tetra","status":"pass"},
    {"name":"runtime/selfhost/actors_sysv.tetra","status":"pass"},
    {"name":"runtime/selfhost/actors_win64.tetra","status":"pass"},
    {"name":"examples/cli/flow/flow_hello.tetra","status":"pass"},
    {"name":"docs/generated/manifest.json","status":"pass"},
    {"name":"docs manifest version","status":"pass"},
    {"name":"docs manifest surface","status":"pass"},
    {"name":"smoke sources","status":"pass"},
    {"name":"runtime exports","status":"pass"}
  ]
}
JSON
    ;;
  smoke)
    report=""
    target=linux-x64
    ran=false
    actual_exit=
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --target)
          target="$2"
          shift 2
          ;;
        --run=true)
          ran=true
          actual_exit=',"actual_exit":0'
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
    if [[ -n "$report" && ( "${TETRA_FAKE_SMOKE_REPORT_FAIL:-}" == "1" ||
      "${TETRA_FAKE_SMOKE_FAILURE_TARGET:-}" == "$target" ) ]]; then
      echo "smoke report failed" >&2
      exit 23
    fi
    if [[ -n "$report" ]]; then
      row="$(printf '{"name":"fixture","ran":%s,"pass":true%s}' "$ran" "$actual_exit")"
      printf '{"target":"%s","host":"linux-x64","cases":[%s]}\n' "$target" "$row" >"$report"
    fi
    echo "Smoke linux-x64: 0/0 passed"
    ;;
  lsp)
    if [[ "${1:-}" == "--stdio" ]]; then
      cat >/dev/null
      printf '{"result":{"capabilities":{}}}\n'
      printf '{"method":"textDocument/publishDiagnostics","params":{"diagnostics":[]}}\n'
    else
      printf '{"diagnostics":[]}\n'
    fi
    ;;
  eco)
    sub="${1:-}"
    shift || true
    case "$sub" in
      verify)
        lock=""
        while [[ $# -gt 0 ]]; do
          case "$1" in
            --lock)
              lock="$2"
              shift 2
              ;;
            *)
              shift
              ;;
          esac
        done
        if [[ -n "$lock" ]]; then
          mkdir -p "$(dirname "$lock")"
          cat >"$lock" <<'JSON'
{
  "schema": "tetra.eco.lock.v1",
  "manifest_schema": "tetra.capsule.v1",
  "permissions_model": "tetra.eco.permissions.v1",
  "graph_sha256": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "capsules": [
    {
      "id": "tetra://app",
      "name": "App",
      "version": "0.1.0",
      "path": "Tetra.capsule",
      "targets": ["linux-x64"],
      "permissions": ["io"]
    }
  ]
}
JSON
        fi
        ;;
      seed)
        action="${1:-}"
        shift || true
        case "$action" in
          export)
            out="tetra.seed.json"
            while [[ $# -gt 0 ]]; do
              case "$1" in
                --out)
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
          import)
            lock=""
            capsules_dir=""
            while [[ $# -gt 0 ]]; do
              case "$1" in
                --lock)
                  lock="$2"
                  shift 2
                  ;;
                --capsules-dir)
                  capsules_dir="$2"
                  shift 2
                  ;;
                *)
                  shift
                  ;;
              esac
            done
            if [[ -n "$lock" ]]; then
              mkdir -p "$(dirname "$lock")"
              printf '{}\n' >"$lock"
            fi
            if [[ -n "$capsules_dir" ]]; then
              mkdir -p "$capsules_dir"
              cat >"$capsules_dir/App.capsule" <<'CAPSULE'
capsule App:
  id "tetra://app"
  version "0.1.0"
CAPSULE
            fi
            ;;
        esac
        ;;
      needmap)
        out="tetra.needmap.json"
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
      pack)
        out=""
        while [[ $# -gt 0 ]]; do
          case "$1" in
            -o|--out)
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
          printf 'todex\n' >"$out"
        fi
        ;;
      unpack)
        out=""
        while [[ $# -gt 0 ]]; do
          case "$1" in
            -C|--dir)
              out="$2"
              shift 2
              ;;
            *)
              shift
              ;;
          esac
        done
        if [[ -n "$out" ]]; then
          mkdir -p "$out/src"
          cat >"$out/Tetra.capsule" <<'CAPSULE'
capsule App:
  id "tetra://app"
  version "0.1.0"
  target "linux-x64"
CAPSULE
          printf 'func main() -> Int:\n    return 0\n' >"$out/src/main.tetra"
          cat >"$out/tetra.package.json" <<'JSON'
{
  "schema": "tetra.eco.package.v1",
  "compression": "gzip",
  "mtime_unix": 0,
  "file_count": 2,
  "files": [
    {
      "path": "Tetra.capsule",
      "sha256": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "size": 68
    },
    {
      "path": "src/main.tetra",
      "sha256": "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
      "size": 32
    }
  ]
}
JSON
        fi
        ;;
      vault)
        action="${1:-}"
        shift || true
        store=".tetra/todex-vault"
        while [[ $# -gt 0 ]]; do
          case "$1" in
            --store)
              store="$2"
              shift 2
              ;;
            *)
              shift
              ;;
          esac
        done
        mkdir -p "$store/objects/sha256"
        printf '{}' >"$store/records.json"
        if [[ "$action" == "add" ]]; then
          printf '%s' "Vault added: sha256:"
          printf '%s' "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
          printf '%s\n' " source fixture"
        fi
        if [[ "$action" == "verify" ]]; then
          echo "Vault OK: 1 records"
        fi
        ;;
      trust)
        action="${1:-}"
        shift || true
        if [[ "$action" == "snapshot" ]]; then
          out="tetra.trust-snapshot.json"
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
        fi
        ;;
      materialize)
        out="."
        while [[ $# -gt 0 ]]; do
          case "$1" in
            -C|--dir)
              out="$2"
              shift 2
              ;;
            *)
              shift
              ;;
          esac
        done
        mkdir -p "$out"
        printf '{}\n' >"$out/tetra.materialization.json"
        ;;
      publish)
        registry=".tetra/registry-beta"
        while [[ $# -gt 0 ]]; do
          case "$1" in
            --registry)
              registry="$2"
              shift 2
              ;;
            *)
              shift
              ;;
          esac
        done
        mkdir -p "$registry/packages/tetra_app/0.1.0/linux-x64"
        printf 'todex\n' >"$registry/packages/tetra_app/0.1.0/linux-x64/package.todex"
        cat >"$registry/packages/tetra_app/0.1.0/linux-x64/metadata.json" <<'JSON'
{
  "schema": "tetra.eco.publish.v1beta",
  "channel": "beta",
  "hub": "local-beta",
  "published_at_unix": 0,
  "capsule": {
    "id": "tetra://app",
    "name": "App",
    "version": "0.1.0",
    "target": "linux-x64",
    "targets": ["linux-x64"],
    "permissions": ["io"]
  },
  "package": {
    "file": "package.todex",
    "size": 6,
    "sha256": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
  },
  "downloads": [
    {
      "target": "linux-x64",
      "path": "packages/tetra_app/0.1.0/linux-x64/package.todex"
    }
  ]
}
JSON
        ;;
      download)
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
        if [[ -n "$out" ]]; then
          mkdir -p "$(dirname "$out")"
          printf 'todex\n' >"$out"
        fi
        ;;
      tetrahub)
        action="${1:-}"
        shift || true
        if [[ "$action" == "publish" ]]; then
          store=".tetra/tetrahub-beta"
          while [[ $# -gt 0 ]]; do
            case "$1" in
              --store)
                store="$2"
                shift 2
                ;;
              *)
                shift
                ;;
            esac
          done
          mkdir -p "$store/packages/tetra_app/0.1.0/linux-x64"
          printf 'todex\n' >"$store/packages/tetra_app/0.1.0/linux-x64/package.todex"
        elif [[ "$action" == "download" ]]; then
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
          if [[ -n "$out" ]]; then
            mkdir -p "$(dirname "$out")"
            printf 'todex\n' >"$out"
          fi
        fi
        ;;
    esac
    ;;
  *)
    ;;
esac
`
	if failFmt && len(tetra) == 0 {
		t.Fatal("unreachable")
	}
	if err := os.WriteFile(filepath.Join(root, "tetra"), []byte(tetra), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}
