package testall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func shellScript(lines ...string) []byte {
	return []byte(strings.Join(lines, "\n") + "\n")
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
		[]byte("#!/usr/bin/env bash\nset -euo pipefail\nexit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "release", "v1_0", "wasi-smoke.sh"),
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
		filepath.Join(root, "scripts", "release", "v1_0", "web-smoke.sh"),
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
		filepath.Join(root, "scripts", "release", "v1_0", "api-diff.sh"),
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
	goScript := ("#!/usr/bin/env bash\nset -euo pipefail\nfake_go_original_argv=" +
		"(\"$@\")\nfake_go_script_dir=\"$(cd \"$(dirname \"${BASH_SOURC" +
		"E[0]}\")\" && pwd -P 2>/dev/null || true)\"\nfake_go_repo_root" +
		"=\"\"\nif [[ -n \"$fake_go_script_dir\" ]]; then\n  fake_go_re" +
		"po_root=\"$(cd \"$fake_go_script_dir/..\" && pwd -P 2>/dev/nul" +
		"l || true)\"\nfi\nfake_go_trace_file=\"\"\nif [[ -n \"$fake_go" +
		"_repo_root\" ]]; then\n  mkdir -p \"$fake_go_repo_root/.test-a" +
		"ll-trace\" 2>/dev/null || true\n  fake_go_trace_file=\"$(mktem" +
		"p \"$fake_go_repo_root/.test-all-trace/go.XXXXXX.trace\" 2>/de" +
		"v/null || true)\"\nfi\ntrace_command=\"${1:-}\"\ntrace_package" +
		"=\"\"\ntrace_list_mode=0\ntrace_list_pattern=\"\"\ntrace_selec" +
		"ted_list_case=\"\"\ntrace_list_result=\"\"\ntrace_emitted_line" +
		"_count=0\ntrace_target_host_report_env_present=0\nif [[ -n \"$" +
		"{TETRA_WINDOWS_UI_RUNTIME_REPORT:-}\" ||\n  -n \"${TETRA_MACOS" +
		"_UI_RUNTIME_REPORT:-}\" ]]; then\n  trace_target_host_report_e" +
		"nv_present=1\nfi\nfake_go_cwd_relative() {\n  local cwd\n  cwd" +
		"=\"$(pwd -P 2>/dev/null || true)\"\n  if [[ -n \"$fake_go_repo" +
		"_root\" && \"$cwd\" == \"$fake_go_repo_root\" ]]; then\n    pr" +
		"intf '.'\n  elif [[ -n \"$fake_go_repo_root\" && \"$cwd\" == " +
		"\"$fake_go_repo_root/\"* ]]; then\n    printf '%s' \"${cwd#\"$" +
		"fake_go_repo_root/\"}\"\n  else\n    printf '<outside-fake-rep" +
		"o>'\n  fi\n}\nfake_go_argv() {\n  local first=1\n  local arg\n" +
		"  for arg in \"$@\"; do\n    if [[ \"$first\" == 0 ]]; then\n " +
		"     printf ' '\n    fi\n    first=0\n    printf '%q' \"$(fake" +
		"_go_sanitize_arg \"$arg\")\"\n  done\n}\nfake_go_sanitize_arg(" +
		") {\n  local arg=\"$1\"\n  local upper=\"${arg^^}\"\n  case \"" +
		"$upper\" in\n    *AUTHORIZATION*|*CREDENTIAL*|*PASSWORD*|*SECR" +
		"ET*|*TOKEN*)\n      printf '<redacted>'\n      return 0\n     " +
		" ;;\n  esac\n  if [[ -n \"$fake_go_repo_root\" && \"$arg\" == " +
		"\"$fake_go_repo_root\" ]]; then\n    printf '<fake-repo-path>'" +
		"\n  elif [[ -n \"$fake_go_repo_root\" && \"$arg\" == \"$fake_g" +
		"o_repo_root/\"* ]]; then\n    printf '<fake-repo-path>'\n  els" +
		"e\n    printf '%s' \"$arg\"\n  fi\n}\nfake_go_write_trace() {" +
		"\n  local exit_code=\"$1\"\n  shift || true\n  [[ -n \"$fake_g" +
		"o_trace_file\" ]] || return 0\n  {\n    printf 'schema=test_al" +
		"l_fake_go_trace_v1\\n'\n    printf 'pid=%s\\n' \"$$\"\n    pri" +
		"ntf 'ppid=%s\\n' \"$PPID\"\n    printf 'cwd_relative_to_fake_r" +
		"epo=%s\\n' \"$(fake_go_cwd_relative)\"\n    printf 'argv='\n  " +
		"  fake_go_argv \"$@\"\n    printf '\\n'\n    printf 'command=%" +
		"s\\n' \"$trace_command\"\n    printf 'package=%s\\n' \"$trace_" +
		"package\"\n    printf 'list_mode=%s\\n' \"$trace_list_mode\"\n" +
		"    printf 'list_pattern=%s\\n' \"$trace_list_pattern\"\n    p" +
		"rintf 'skip_unsafe_present=%s\\n' \"$([[ -n \"${TETRA_FAKE_SKI" +
		"P_UNSAFE_PROMOTION_LIST:-}\" ]] && printf 1 || printf 0)\"\n  " +
		"  printf 'skip_bounds_present=%s\\n' \"$([[ -n \"${TETRA_FAKE_" +
		"SKIP_BOUNDS_PROOF_LIST:-}\" ]] && printf 1 || printf 0)\"\n   " +
		" printf 'skip_host_leak_present=%s\\n' \"$([[ -n \"${TETRA_FAK" +
		"E_SKIP_HOST_LEAK_LIST:-}\" ]] && printf 1 || printf 0)\"\n    " +
		"printf 'skip_memory_fuzz_present=%s\\n' \"$([[ -n \"${TETRA_FA" +
		"KE_SKIP_MEMORY_FUZZ_ORACLE_LIST:-}\" ]] && printf 1 || printf " +
		"0)\"\n    printf 'skip_ram_contract_present=%s\\n' \"$([[ -n " +
		"\"${TETRA_FAKE_SKIP_RAM_CONTRACT_LIST:-}\" ]] && printf 1 || p" +
		"rintf 0)\"\n    printf 'target_host_report_env_present=%s\\n' " +
		"\"$trace_target_host_report_env_present\"\n    printf 'selecte" +
		"d_list_case=%s\\n' \"$trace_selected_list_case\"\n    printf '" +
		"list_result=%s\\n' \"$trace_list_result\"\n    printf 'emitted" +
		"_line_count=%s\\n' \"$trace_emitted_line_count\"\n    printf '" +
		"exit_code=%s\\n' \"$exit_code\"\n  } >\"$fake_go_trace_file\" " +
		"2>/dev/null || true\n}\ntrap 'fake_go_write_trace \"$?\" \"${f" +
		"ake_go_original_argv[@]}\"' EXIT\nemit_fake_go_list() {\n  tra" +
		"ce_selected_list_case=\"$1\"\n  shift\n  trace_list_result=nor" +
		"mal\n  trace_emitted_line_count=\"$#\"\n  printf '%s\\n' \"$@" +
		"\"\n}\nif [[ -n \"${TETRA_FAKE_GO_LOG:-}\" ]]; then\n  printf " +
		"'%s\\n' \"$*\" >>\"$TETRA_FAKE_GO_LOG\"\nfi\nif [[ \"${TETRA_F" +
		"AKE_FORBID_TARGET_HOST_REPORT_ENV:-}\" == \"1\" ]]; then\n  if" +
		" [[ -n \"${TETRA_WINDOWS_UI_RUNTIME_REPORT:-}\" ||\n    -n \"$" +
		"{TETRA_MACOS_UI_RUNTIME_REPORT:-}\" ]]; then\n    echo \"targe" +
		"t-host report env leaked into fake go\" >&2\n    exit 44\n  fi" +
		"\nfi\nemit_tetra_api_metadata() {\n  printf '%s' '<!-- tetra-a" +
		"pi-metadata: {\"schema\":\"tetra.api.v1alpha1\",'\n  printf '%" +
		"s' '\"api_hash\":\"sha256:ede46e5e34948c25f6ec38b0b963a2d8d42f" +
		"5aa'\n  printf '%s' '09071128581ee08271e966459\",'\n  printf '" +
		"%s\\n\\n' '\"module_count\":1,\"entry_count\":1} -->'\n}\nif [" +
		"[ \"${1:-}\" == \"run\" ]] &&\n  [[ \"${2:-}\" == \"./tools/cm" +
		"d/validate-test-all-summary\" ]] &&\n  [[ \"${TETRA_FAIL_SUMMA" +
		"RY_VALIDATOR:-}\" == \"1\" ]]; then\n  echo \"summary validato" +
		"r unavailable\" >&2\n  exit 23\nfi\nif [[ \"${1:-}\" == \"run" +
		"\" ]] &&\n  [[ \"${2:-}\" == \"./tools/cmd/validate-smoke-list" +
		"\" ]] &&\n  [[ \"${TETRA_FAKE_SMOKE_REPORT_FAIL:-}\" == \"1\" ]];" +
		" then\n  echo \"smoke list validator failed\" >&2\n  exit 23\nfi\nif" +
		" [[ \"${1:-}\" == \"run" +
		"\" && \"${2:-}\" == \"./tools/cmd/json-to-toon\" ]]; then\n  o" +
		"ut=\"\"\n  shift 2\n  while [[ $# -gt 0 ]]; do\n    case \"$1" +
		"\" in\n      --out)\n        out=\"$2\"\n        shift 2\n    " +
		"    ;;\n      *)\n        shift\n        ;;\n    esac\n  done" +
		"\n  if [[ -n \"$out\" ]]; then\n    mkdir -p \"$(dirname \"$ou" +
		"t\")\"\n    printf 'status: pass\\n' >\"$out\"\n  fi\n  exit 0" +
		"\nfi\nif [[ \"${1:-}\" == \"run\" && \"${2:-}\" == \"./tools/c" +
		"md/gen-manifest\" ]]; then\n  out=\"\"\n  shift 2\n  while [[ " +
		"$# -gt 0 ]]; do\n    case \"$1\" in\n      -o)\n        out=\"" +
		"$2\"\n        shift 2\n        ;;\n      *)\n        shift\n  " +
		"      ;;\n    esac\n  done\n  if [[ -n \"$out\" ]]; then\n    " +
		"printf '{}\\n' >\"$out\"\n  fi\nfi\nif [[ \"${1:-}\" == \"run" +
		"\" && \"${2:-}\" == \"./tools/cmd/gen-docs\" ]]; then\n  print" +
		"f '%s\\n' '# Generated Tetra API Docs' ''\n  emit_tetra_api_me" +
		"tadata\n  printf '%s\\n' '## examples' '' '### Functions' ''\n" +
		"  printf '%b\\n' '- \\x60func main() -> Int\\x60'\n  exit 0\nf" +
		"i\nif [[ \"${1:-}\" == \"run\" && \"${2:-}\" == \"./tools/cmd/" +
		"validate-safety-readiness\" ]]; then\n  if [[ \"${TETRA_FAIL_S" +
		"AFETY_READINESS:-}\" == \"1\" ]]; then\n    echo \"safety read" +
		"iness failed\" >&2\n    exit 19\n  fi\n  out=\"\"\n  shift 2\n" +
		"  while [[ $# -gt 0 ]]; do\n    case \"$1\" in\n      --out)\n" +
		"        out=\"$2\"\n        shift 2\n        ;;\n      *)\n   " +
		"     shift\n        ;;\n    esac\n  done\n  if [[ -n \"$out\" " +
		"]]; then\n    mkdir -p \"$(dirname \"$out\")\"\n    cat >\"$ou" +
		"t\" <<'JSON'\n{\"schema\":\"tetra.safety-readiness.v1\",\"stat" +
		"us\":\"pass\",\"version\":\"v0.4.0\",\"required_features\":[]}" +
		"\nJSON\n  fi\n  exit 0\nfi\nif [[ \"${1:-}\" == \"run\" && \"$" +
		"{2:-}\" == \"./tools/cmd/memory-fuzz-short\" ]]; then\n  repor" +
		"t_dir=\"\"\n  shift 2\n  while [[ $# -gt 0 ]]; do\n    case \"" +
		"$1\" in\n      --report-dir)\n        report_dir=\"$2\"\n     " +
		"   shift 2\n        ;;\n      *)\n        shift\n        ;;\n " +
		"   esac\n  done\n  if [[ -n \"$report_dir\" ]]; then\n    mkdi" +
		"r -p -- \"$report_dir\"\n    cat >\"$report_dir/memory-fuzz-or" +
		"acle.json\" <<'JSON'\n{\"schema_version\":\"tetra.memory-fuzz." +
		"oracle.v1\",\"scope\":\"memory_production_core_v1_mpc15\"}\nJS" +
		"ON\n    cat >\"$report_dir/summary.md\" <<'MD'\n# Memory Fuzz " +
		"Short Summary\n\n- tier: Tier 1 short CI smoke\n- report: memo" +
		"ry-fuzz-oracle.json\nMD\n    memory_fuzz_cmd=\"go run ./tools/" +
		"cmd/memory-fuzz-short\"\n    memory_fuzz_cmd=\"$memory_fuzz_cm" +
		"d --tier 1 --report-dir <artifact-dir>\"\n    validate_fuzz_cm" +
		"d=\"go run ./tools/cmd/validate-memory-fuzz-oracle\"\n    vali" +
		"date_fuzz_cmd=\"$validate_fuzz_cmd --report <artifact-dir>/mem" +
		"ory-fuzz-oracle.json\"\n    validate_fuzz_cmd=\"$validate_fuzz" +
		"_cmd --artifact-dir <artifact-dir>\"\n    cat >\"$report_dir/s" +
		"ummary.json\" <<JSON\n{\n  \"schema_version\": \"tetra.memory-" +
		"fuzz-short.summary.v1\",\n  \"kind\": \"tier1_short_ci_smoke\"" +
		",\n  \"tier\": \"tier1_short_ci_smoke\",\n  \"status\": \"pass" +
		"\",\n  \"artifacts\": {\n    \"oracle_report\": \"memory-fuzz-" +
		"oracle.json\",\n    \"summary_md\": \"summary.md\",\n    \"sum" +
		"mary_json\": \"summary.json\"\n  },\n  \"commands\": [\n    {" +
		"\n      \"name\": \"memory-fuzz-short\",\n      \"command\": " +
		"\"$memory_fuzz_cmd\",\n      \"status\": \"pass\"\n    },\n   " +
		" {\n      \"name\": \"validate-memory-fuzz-oracle\",\n      \"" +
		"command\": \"$validate_fuzz_cmd\",\n      \"status\": \"pass\"" +
		"\n    }\n  ]\n}\nJSON\n  fi\n  exit 0\nfi\nif [[ \"${1:-}\" ==" +
		" \"run\" && \"${2:-}\" == \"./tools/cmd/ram-contract-fuzz-shor" +
		"t\" ]]; then\n  report_dir=\"\"\n  shift 2\n  while [[ $# -gt " +
		"0 ]]; do\n    case \"$1\" in\n      --report-dir)\n        rep" +
		"ort_dir=\"$2\"\n        shift 2\n        ;;\n      *)\n       " +
		" shift\n        ;;\n    esac\n  done\n  if [[ -n \"$report_dir" +
		"\" ]]; then\n    mkdir -p -- \"$report_dir\"\n    cat >\"$repo" +
		"rt_dir/ram-contract-fuzz-oracle.json\" <<JSON\n{\"schema\":\"t" +
		"etra.ram-contract-fuzz-oracle.v1\",\"status\":\"pass\",\"artif" +
		"act_dir\":\"$report_dir\"}\nJSON\n    cat >\"$report_dir/ram-c" +
		"ontract-report.json\" <<'JSON'\n{\n  \"schema_version\": \"tet" +
		"ra.ram-contract-report.v1\",\n  \"entrypoint\": \"main\",\n  " +
		"\"target\": \"linux-x64\",\n  \"git_head\": \"e2c19b8ee276158f" +
		"8eb2c54cf61e11bd84952893\",\n  \"rows\": [],\n  \"blockers\": " +
		"[],\n  \"summary\": {\n    \"total_heap_bytes\": 0,\n    \"tot" +
		"al_copy_bytes\": 0,\n    \"unbounded_rows\": 0,\n    \"heap_bl" +
		"ockers\": 0,\n    \"copy_blockers\": 0\n  }\n}\nJSON\n    cat " +
		">\"$report_dir/memory-grade-report.json\" <<'JSON'\n{\n  \"sch" +
		"ema_version\": \"tetra.memory-grade-report.v1\",\n  \"grade\":" +
		" \"M0\",\n  \"reasons\": [\"no heap or copy blockers\"],\n  \"" +
		"ram_contract_report\": \"ram-contract-report.json\"\n}\nJSON\n" +
		"    cat >\"$report_dir/proof-store-summary.json\" <<'JSON'\n{" +
		"\"schema_version\":\"tetra.proof-store-summary.v1\",\"proofs\"" +
		":[],\"invalid_references\":[]}\nJSON\n    cat >\"$report_dir/v" +
		"alidation-pipeline-coverage.json\" <<'JSON'\n{\n  \"schema_ver" +
		"sion\": \"tetra.validation-pipeline-coverage.v1\",\n  \"stages" +
		"\": [{\"name\":\"ram-contract\",\"status\":\"pass\"}]\n}\nJSON" +
		"\n    cat >\"$report_dir/heap-blockers.json\" <<'JSON'\n{\"sch" +
		"ema_version\":\"tetra.ram-blockers.v1\",\"kind\":\"heap\",\"bl" +
		"ockers\":[]}\nJSON\n    cat >\"$report_dir/copy-blockers.json" +
		"\" <<'JSON'\n{\"schema_version\":\"tetra.ram-blockers.v1\",\"k" +
		"ind\":\"copy\",\"blockers\":[]}\nJSON\n  fi\n  exit 0\nfi\nif " +
		"[[ \"${1:-}\" == \"test\" ]]; then\n  pkg=\"${2:-}\"\n  shift " +
		"2 || true\n  list_mode=false\n  list_pattern=\"\"\n  while [[ " +
		"$# -gt 0 ]]; do\n    case \"$1\" in\n      -list)\n        lis" +
		"t_mode=true\n        list_pattern=\"${2:-}\"\n        shift 2 " +
		"|| true\n        ;;\n      -list=*)\n        list_mode=true\n " +
		"       list_pattern=\"${1#-list=}\"\n        shift\n        ;;" +
		"\n      *)\n        shift\n        ;;\n    esac\n  done\n  if " +
		"[[ \"$list_mode\" == true ]]; then\n    trace_package=\"$pkg\"" +
		"\n    trace_list_mode=1\n    trace_list_pattern=\"$list_patter" +
		"n\"\n    if [[ \"${TETRA_FAKE_SKIP_UNSAFE_PROMOTION_LIST:-}\" " +
		"== \"1\" ]] &&\n      [[ \"$list_pattern\" == *Unsafe* ]]; the" +
		"n\n      trace_selected_list_case=skip_unsafe_control\n      t" +
		"race_list_result=skipped_by_explicit_control\n      exit 0\n  " +
		"  fi\n    if [[ \"${TETRA_FAKE_SKIP_BOUNDS_PROOF_LIST:-}\" == " +
		"\"1\" ]]; then\n      case \"$list_pattern\" in\n        *Boun" +
		"ds*|*Proof*|*Unchecked*)\n          trace_selected_list_case=s" +
		"kip_bounds_control\n          trace_list_result=skipped_by_exp" +
		"licit_control\n          exit 0\n          ;;\n      esac\n   " +
		" fi\n    if [[ \"${TETRA_FAKE_SKIP_MEMORY_FUZZ_ORACLE_LIST:-}" +
		"\" == \"1\" ]] &&\n      [[ \"$pkg\" == \"./tools/cmd/memory-f" +
		"uzz-short\" ]]; then\n      trace_selected_list_case=skip_memo" +
		"ry_fuzz_control\n      trace_list_result=skipped_by_explicit_c" +
		"ontrol\n      exit 0\n    fi\n\t\tif [[ \"${TETRA_FAKE_SKIP_HO" +
		"ST_LEAK_LIST:-}\" == \"1\" && \"$pkg\" == \"./cli/internal/act" +
		"ornet\" ]]; then\n\t\t\ttrace_selected_list_case=skip_host_lea" +
		"k_control\n\t\t\ttrace_list_result=skipped_by_explicit_control" +
		"\n\t\t\texit 0\n\t\tfi\n    if [[ \"${TETRA_FAKE_SKIP_RAM_CONT" +
		"RACT_LIST:-}\" == \"1\" ]] &&\n      [[ \"$pkg\" == \"./tools/" +
		"cmd/ram-contract-fuzz-short\" ]]; then\n      trace_selected_l" +
		"ist_case=skip_ram_contract_control\n      trace_list_result=sk" +
		"ipped_by_explicit_control\n      exit 0\n    fi\n    case \"$p" +
		"kg\" in\n      ./compiler/internal/memoryfacts_test)\n        emit_" +
		"fake_go_list \"$pkg\" \\\n          TestMemoryFactsRejectsUnsa" +
		"feUnknownToSafeKnown \\\n          TestMemoryFactsRejectsDirec" +
		"tSafeBorrowedFromUnsafeUnknown \\\n          TestMemoryFactsRe" +
		"jectsDirectSafeOwnedFromUnsafeUnknown \\\n          TestMemory" +
		"FactsRejectsUnsafeUnknownNoAliasAndBoundsProofClaims \\\n     " +
		"     TestMemoryFactsRejectsUnsafeCheckedGenericPromotions \\\n" +
		"          TestMemoryFactsRejectsUnsafeVerifiedRootGenericClaim" +
		"s \\\n          TestMemoryFactsRejectsValidatedUnsafeUnknownTr" +
		"ustedStorage \\\n          TestValidateMemoryReportRejectsUnsa" +
		"feUnknownOptimizationClaims \\\n          TestValidateMemoryRe" +
		"portRejectsUnsafeCheckedGenericPromotions \\\n          TestVa" +
		"lidateMemoryReportRejectsUnsafeVerifiedRootGenericClaims \\\n " +
		"         TestValidateMemoryReportRejectsValidatedUnsafeUnknown" +
		"TrustedStorage \\\n          TestMemoryIdealV6ProjectsBoundsPr" +
		"oofFacts \\\n          TestMemoryIdealV6ProjectsMissingProofRe" +
		"jection \\\n          TestValidateMemoryReportRejectsV6BoundsR" +
		"owsWithoutParent \\\n          TestValidateMemoryReportRejects" +
		"BareBoundsCheckEliminatedWithoutProofID\n        ;;\n      ./c" +
		"ompiler/cmd/validate-memory-report)\n        emit_fake_go_list" +
		" \"$pkg\" \\\n          TestValidateMemoryReportRejectsSafeKno" +
		"wnFromUnsafeUnknown \\\n          TestValidateMemoryReportReje" +
		"ctsUnsafeUnknownOptimizationClaim \\\n          TestValidateMe" +
		"moryReportRejectsUnsafeCheckedGenericPromotion \\\n          T" +
		"estValidateMemoryReportRejectsUnsafeUnknownZeroCost \\\n      " +
		"    TestValidateMemoryReportRejectsUnsafeVerifiedRootGenericCl" +
		"aim \\\n          TestValidateMemoryReportRejectsUnsafeUnknown" +
		"TrustedStorage \\\n          TestValidateMemoryReportRejectsV6" +
		"BoundsRowsWithoutParent \\\n          TestValidateMemoryReport" +
		"RejectsBareBoundsCheckEliminatedWithoutProofID\n        ;;\n  " +
		"    ./compiler)\n        emit_fake_go_list \"$pkg\" \\\n      " +
		"    TestMemoryFuzzOracleReportCoversMPC15CategoriesAndInvarian" +
		"ts \\\n          TestClassifyMemoryFuzzOracleObservation \\\n " +
		"         TestValidateMemoryFuzzOracleReportRejectsDrift \\\n  " +
		"        TestMemoryFuzzOracleReportCoversV12ReleaseEvidence \\" +
		"\n          TestValidateMemoryFuzzOracleReportRejectsV12Releas" +
		"eEvidenceDrift \\\n          TestBuildBoundsAndProofReportsSho" +
		"wWhileRangeReason\n        ;;\n      ./compiler/internal/valid" +
		"ation)\n        emit_fake_go_list \"$pkg\" \\\n          TestC" +
		"heckBoundsProofsRejectsRemovedCheckWithoutProofID \\\n        " +
		"  TestCheckBoundsProofsWithPLIRRejectsUnknownLiveProof \\\n   " +
		"       TestValidateTranslationRejectsMissingProofIDAfterTransf" +
		"orm\n        ;;\n      ./compiler/internal/plir/plir_test)\n        emit" +
		"_fake_go_list \"$pkg\" \\\n          TestVerifierRejectsUnknow" +
		"nProofUse \\\n          TestVerifierRejectsNonDominatingProofU" +
		"se\n        ;;\n      ./compiler/internal/lower)\n        emit" +
		"_fake_go_list \"$pkg\" \\\n          TestForSliceLoopUsesProof" +
		"TaggedUncheckedIndexLoad \\\n          TestWhileLessThanLenUse" +
		"sProofTaggedUncheckedIndexLoad \\\n          TestCopyLoopSourc" +
		"eLoadUsesProofTaggedUncheckedIndexLoad\n        ;;\n      ./to" +
		"ols/cmd/validate-memory-fuzz-oracle)\n        emit_fake_go_lis" +
		"t \"$pkg\" \\\n          TestValidateMemoryFuzzOracleReportFil" +
		"eAcceptsCompilerReport \\\n          TestValidateMemoryFuzzOra" +
		"cleReportFileAcceptsTier1ArtifactBundle \\\n          TestVali" +
		"dateMemoryFuzzOracleReportFileRejectsInvalidReport \\\n       " +
		"   TestValidateMemoryFuzzOracleReportFileRejectsMissingV12Rele" +
		"aseEvidence \\\n          TestValidateMemoryFuzzOracleReportFi" +
		"leRejectsMissingArtifactSummary \\\n          TestValidateMemo" +
		"ryFuzzOracleReportFileRejectsMissingValidatorProvenance\n     " +
		"   ;;\n      ./tools/cmd/memory-fuzz-short)\n        emit_fake" +
		"_go_list \"$pkg\" \\\n          TestRunMemoryFuzzShortWritesVa" +
		"lidatedArtifacts \\\n          TestRunMemoryFuzzShortRejectsUn" +
		"supportedTier \\\n          TestRunMemoryFuzzShortRejectsStale" +
		"ReportDir\n        ;;\n      ./tools/cmd/ram-contract-fuzz-sho" +
		"rt)\n        emit_fake_go_list \"$pkg\" \\\n          TestRunR" +
		"AMContractFuzzShortWritesValidatedArtifacts \\\n          Test" +
		"RunRAMContractFuzzShortRejectsStaleReportDir\n        ;;\n    " +
		"  ./tools/cmd/validate-ram-contract-fuzz-oracle)\n        emit" +
		"_fake_go_list \"$pkg\" \\\n          TestValidateRAMContractFu" +
		"zzOracleAcceptsArtifactBundle \\\n          TestValidateRAMCon" +
		"tractFuzzOracleRejectsMissingReport\n        ;;\n      ./tools" +
		"/cmd/validate-ram-contract-report)\n        emit_fake_go_list " +
		"\"$pkg\" \\\n          TestValidateRAMContractReportFileAccept" +
		"sCompilerReport \\\n          TestValidateRAMContractReportRej" +
		"ectsMissingBlocker\n        ;;\n      ./compiler/internal/ramc" +
		"ontract)\n        emit_fake_go_list \"$pkg\" \\\n          Tes" +
		"tRAMContractFromAllocPlanTracksRowsAndBlockers \\\n          T" +
		"estRAMContractRejectsMissingBlockerExplanation \\\n          T" +
		"estRAMContractEnforcementFailsForHeap\n        ;;\n      ./cli" +
		"/internal/actornet)\n        emit_fake_go_list \"$pkg\" \\\n  " +
		"        TestBrokerCloseReopenWithoutGoroutineLeak \\\n        " +
		"  TestBrokerCloseWithoutCancelStopsServeWatcher \\\n          " +
		"TestBrokerRoutesFramesBetweenLoopbackNodesAndWritesReport \\\n" +
		"          TestBrokerReportsNodeDownForMissingDestination\n    " +
		"    ;;\n    esac\n    if [[ -z \"$trace_list_result\" ]]; then" +
		"\n      trace_selected_list_case=unknown_package\n      trace_" +
		"list_result=unknown_package\n      trace_emitted_line_count=0" +
		"\n    fi\n    exit 0\n  fi\nfi\nexit 0\n")
	marker := `if [[ "${1:-}" == "run" && "${2:-}" == "./tools/cmd/json-to-toon" ]]; then`
	currentStabilityHandlers := `if [[ "${1:-}" == "run" ]] &&
  [[ "${2:-}" == "./tools/cmd/validate-memory-closure-v2" ]]; then
  printf '%s\n' '{"schema":"tetra.memory.functional-closure.v2","status":"pass"}'
  exit 0
fi
if [[ "${1:-}" == "run" && "${2:-}" == "./tools/cmd/validate-surface2-truth" ]]; then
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
if [[ "${1:-}" == "run" && "${2:-}" == "./tools/cmd/validate-artifact-hashes" ]]; then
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
        echo '{"total":0,"passed":0,"failed":0,"files":[],"results":[]}'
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
    {"name":"compiler/selfhostrt/actors_sysv.tetra","status":"pass"},
    {"name":"compiler/selfhostrt/actors_win64.tetra","status":"pass"},
    {"name":"examples/flow/flow_hello.tetra","status":"pass"},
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
