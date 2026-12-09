package release_v030_static

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func copyFile(src, dst string, mode os.FileMode) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, raw, mode)
}

func assertLegacyFileRemoved(t *testing.T, rel, mustUse string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(repoRoot(t), filepath.FromSlash(rel))); err == nil {
		t.Fatalf("%s must be removed; use %s", rel, mustUse)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat %s: %v", rel, err)
	}
}

func assertNoLegacyMention(t *testing.T, text, legacy, where string) {
	t.Helper()
	if strings.Contains(text, legacy) {
		t.Fatalf("%s must not advertise removed root-level wrapper %s", where, legacy)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
}

func releaseV030FakeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	releaseGateDir := filepath.Join(root, "scripts", "release", "v0_3_0", "gate")
	if err := os.MkdirAll(filepath.Join(root, "scripts", "dev"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "release", "v1_0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts", "release", "v0_3_0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(releaseGateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"scripts/release/v0_3_0/gate.sh",
		"scripts/release/v0_3_0/gate/helpers.sh",
		"scripts/release/v0_3_0/gate/preflight.sh",
		"scripts/release/v0_3_0/gate/reporting.sh",
		"scripts/release/v0_3_0/gate/checks.sh",
		"scripts/release/v0_3_0/gate/residual_risks.sh",
		"scripts/release/v0_3_0/gate/runtime_smoke.sh",
		"scripts/release/v0_3_0/gate/security.sh",
	} {
		if err := copyFile(
			filepath.Join(repoRoot(t), filepath.FromSlash(rel)),
			filepath.Join(root, filepath.FromSlash(rel)),
			0o755,
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyFile(
		filepath.Join(repoRoot(t), "scripts", "release", "v0_3_0", "security-review.sh"),
		filepath.Join(root, "scripts", "release", "v0_3_0", "security-review.sh"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	bootstrap := `#!/usr/bin/env bash
set -euo pipefail
exit 0
`
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "dev", "bootstrap.sh"),
		[]byte(bootstrap),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	tetra := `#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "version" ]]; then
  echo "v0.2.0"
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

func releaseV030RunnableFakeRepo(t *testing.T, unstableSeedRows []string) string {
	t.Helper()
	root := releaseV030FakeRepo(t)
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tetra"), []byte(`#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "version" ]]; then
  echo "v0.3.0"
  exit 0
fi
echo "unexpected tetra command: $*" >&2
exit 2
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "t"), []byte(`#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "version" ]]; then
  echo "v0.3.0"
  exit 0
fi
echo "unexpected t command: $*" >&2
exit 2
`), 0o755); err != nil {
		t.Fatal(err)
	}
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("look up go: %v", err)
	}
	fakeGo := `#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "run" && "${2:-}" == */validate_residual_risks.go ]]; then
  exec ` + shellSingleQuote(realGo) + ` "$@"
fi
exit 0
`
	if err := os.WriteFile(filepath.Join(root, "bin", "go"), []byte(fakeGo), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "git"), []byte(`#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "rev-parse" && "${2:-}" == "--short" && "${3:-}" == "HEAD" ]]; then
  echo "fake-head-for-release-v030-test"
  exit 0
fi
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}
	fuzzNightly := ("#!/usr/bin/env bash\nset -euo pipefail\nout_dir=\"\"\nwhile [[" +
		" $# -gt 0 ]]; do\n  case \"$1\" in\n    --out-dir)\n      out_" +
		"dir=\"$2\"\n      shift 2\n      ;;\n    *)\n      shift\n    " +
		"  ;;\n  esac\ndone\nif [[ -z \"$out_dir\" ]]; then\n  echo \"m" +
		"issing --out-dir\" >&2\n  exit 2\nfi\nmkdir -p \"$out_dir/logs" +
		"\"\nprintf '{\"status\":\"pass\",\"artifacts\":{\"unstable_see" +
		"d_log\":\"%s\"}}\\n' \"$out_dir/unstable-seeds.md\" >\"$out_di" +
		"r/summary.json\"\nprintf '# Fuzz Nightly Summary\\n' >\"$out_d" +
		"ir/summary.md\"\n{\n  printf '# Unstable Fuzz Seeds\\n\\n'\n  " +
		"printf '| package | fuzz target | seed/crasher path | status |" +
		" owner | next command |\\n'\n  printf '| --- | --- | --- | ---" +
		" | --- | --- |\\n'\n")
	for _, row := range unstableSeedRows {
		fuzzNightly += "  printf '%s\\n' " + shellSingleQuote(row) + "\n"
	}
	fuzzNightly += `} >"$out_dir/unstable-seeds.md"
`
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "dev", "fuzz-nightly.sh"),
		[]byte(fuzzNightly),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(
		root,
		"scripts",
		"ci",
		"test-all.sh",
	), []byte(`#!/usr/bin/env bash
set -euo pipefail
exit 0
`), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(
		root,
		"scripts",
		"release",
		"v1_0",
		"security-review.sh",
	), []byte(`#!/usr/bin/env bash
set -euo pipefail
exit 0
`), 0o755); err != nil {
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
	if err := os.WriteFile(
		filepath.Join(root, "security-review.md"),
		[]byte("# Security Review\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	return root
}

func runReleaseV030Gate(t *testing.T, root string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command(
		"bash",
		append([]string{"scripts/release/v0_3_0/gate.sh"}, args...)...)
	cmd.Dir = root
	return cmd.CombinedOutput()
}

func runReleaseV030RunnableGate(t *testing.T, root, reportDir string) ([]byte, error) {
	t.Helper()
	return runReleaseV030RunnableGateWithEnv(t, root, reportDir, []string{
		"TETRA_SECURITY_REVIEW_SIGNOFF=" + filepath.Join(root, "security-review.md"),
	})
}

func runReleaseV030RunnableGateWithEnv(
	t *testing.T,
	root, reportDir string,
	env []string,
) ([]byte, error) {
	t.Helper()
	macosReport, windowsReport := writeReleaseV030RuntimeSmokeReports(t, root)
	cmd := exec.Command(
		"bash",
		"scripts/release/v0_3_0/gate.sh",
		"--report-dir",
		reportDir,
	)
	cmd.Dir = root
	cmd.Env = append(
		filteredReleaseV030GateEnv(),
		"PATH="+filepath.Join(
			root,
			"bin",
		)+string(
			os.PathListSeparator,
		)+os.Getenv(
			"PATH",
		),
	)
	if !envHasPrefix(env, "TETRA_MACOS_RUNTIME_SMOKE_REPORT=") {
		cmd.Env = append(cmd.Env, "TETRA_MACOS_RUNTIME_SMOKE_REPORT="+macosReport)
	}
	if !envHasPrefix(env, "TETRA_WINDOWS_RUNTIME_SMOKE_REPORT=") {
		cmd.Env = append(cmd.Env, "TETRA_WINDOWS_RUNTIME_SMOKE_REPORT="+windowsReport)
	}
	cmd.Env = append(cmd.Env, env...)
	return cmd.CombinedOutput()
}

func envHasPrefix(env []string, prefix string) bool {
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return true
		}
	}
	return false
}

func filteredReleaseV030GateEnv() []string {
	blocked := map[string]bool{
		"TETRA_SECURITY_REVIEW_SIGNOFF":                        true,
		"TETRA_RELEASE_GATE_CI_ALLOW_MISSING_SECURITY_SIGNOFF": true,
		"TETRA_MACOS_RUNTIME_SMOKE_REPORT":                     true,
		"TETRA_WINDOWS_RUNTIME_SMOKE_REPORT":                   true,
		"TETRA_RESIDUAL_RISKS_JSON":                            true,
	}
	out := make([]string, 0, len(os.Environ()))
	for _, entry := range os.Environ() {
		key, _, ok := strings.Cut(entry, "=")
		if ok && blocked[key] {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func writeReleaseV030RuntimeSmokeReports(t *testing.T, root string) (string, string) {
	t.Helper()
	dir := filepath.Join(root, "runtime-smoke")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(target string) string {
		t.Helper()
		path := filepath.Join(dir, target+".json")
		raw := `{
  "timestamp": "2026-04-30T12:00:00Z",
  "target": "` + target + `",
  "host": "` + target + ("\",\n  \"version\": \"v0.3.0\",\n  \"git_head\": \"fake-head-f" +
			"or-release-v030-test\",\n  \"islands_debug\": false,\n  \"tota" +
			"l\": 8,\n  \"passed\": 8,\n  \"failed\": 0,\n  \"cases\": [\n " +
			"   {\"name\":\"actors_pingpong\",\"src_path\":\"examples/actor" +
			"s/actors_pingpong.tetra\",\"out_path\":\"/tmp/actors_pingpong" +
			"\",\"expected_exit\":0,\"actual_exit\":0,\"ran\":true,\"pass\"" +
			":true},\n    {\"name\":\"actor_sleep_pingpong\",\"src_path\":" +
			"\"examples/actors/actor_sleep_pingpong.tetra\",\"out_path\":\"" +
			"/tmp/actor_sleep_pingpong\",\"expected_exit\":0,\"actual_exit" +
			"\":0,\"ran\":true,\"pass\":true},\n    {\"name\":\"task_smoke" +
			"\",\"src_path\":\"examples/actors/tasks/task_smoke.tetra\",\"out_path" +
			"\":\"/tmp/task_smoke\",\"expected_exit\":42,\"actual_exit\":42" +
			",\"ran\":true,\"pass\":true},\n    {\"name\":\"time_sleep_smok" +
			"e\",\"src_path\":\"examples/actors/async/time_sleep_smoke.tetra\",\"o" +
			"ut_path\":\"/tmp/time_sleep_smoke\",\"expected_exit\":0,\"actu" +
			"al_exit\":0,\"ran\":true,\"pass\":true},\n    {\"name\":\"task" +
			"_sleep_deadline_smoke\",\"src_path\":\"examples/actors/tasks/task_sle" +
			"ep_deadline_smoke.tetra\",\"out_path\":\"/tmp/task_sleep_deadl" +
			"ine_smoke\",\"expected_exit\":0,\"actual_exit\":0,\"ran\":true" +
			",\"pass\":true},\n    {\"name\":\"task_join_wait_smoke\",\"src" +
			"_path\":\"examples/actors/tasks/task_join_wait_smoke.tetra\",\"out_pa" +
			"th\":\"/tmp/task_join_wait_smoke\",\"expected_exit\":5,\"actua" +
			"l_exit\":5,\"ran\":true,\"pass\":true},\n    {\"name\":\"deadl" +
			"ine_aware_waits_smoke\",\"src_path\":\"examples/actors/async/deadline" +
			"_aware_waits_smoke.tetra\",\"out_path\":\"/tmp/deadline_aware_" +
			"waits_smoke\",\"expected_exit\":0,\"actual_exit\":0,\"ran\":tr" +
			"ue,\"pass\":true},\n    {\"name\":\"wait_composition_smoke\"," +
			"\"src_path\":\"examples/actors/async/wait_composition_smoke.tetra\"," +
			"\"out_path\":\"/tmp/wait_composition_smoke\",\"expected_exit\"" +
			":0,\"actual_exit\":0,\"ran\":true,\"pass\":true}\n  ]\n}\n")
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return write("macos-x64"), write("windows-x64")
}

func installReleaseV030SummaryEchoingGo(t *testing.T, root string) {
	t.Helper()
	goScript := ("#!/usr/bin/env bash\nset -euo pipefail\n\nif [[ \"${1:-}\" != " +
		"\"run\" || \"${2:-}\" != \"./tools/internal/repocmd/validate-release-state" +
		"\" ]]; then\n  exit 0\nfi\n\nformat=\"text\"\nreport_dir=\"\"" +
		"\nshift 2\nwhile [[ $# -gt 0 ]]; do\n  case \"$1\" in\n    --f" +
		"ormat=*)\n      format=\"${1#--format=}\"\n      shift\n      " +
		";;\n    --format)\n      format=\"$2\"\n      shift 2\n      ;" +
		";\n    --report-dir)\n      report_dir=\"$2\"\n      shift 2\n" +
		"      ;;\n    *)\n      shift\n      ;;\n  esac\ndone\n\nif [[" +
		" -z \"$report_dir\" ]]; then\n  echo \"missing --report-dir\" " +
		">&2\n  exit 2\nfi\n\nsummary=\"$report_dir/summary.json\"\nsta" +
		"tus=\"$(sed -n 's/.*\"status\": \"\\([^\"]*\\)\".*/\\1/p' \"$s" +
		"ummary\" | head -n 1)\"\nstep_count=\"$(sed -n 's/.*\"step_cou" +
		"nt\": \\([0-9][0-9]*\\).*/\\1/p' \"$summary\" | head -n 1)\"\n" +
		"failed_count=\"$(sed -n 's/.*\"failed_count\": \\([0-9][0-9]*" +
		"\\).*/\\1/p' \"$summary\" | head -n 1)\"\n\nif [[ \"$format\" " +
		"== \"json\" ]]; then\n  printf '{\"status\":\"pass\",\"last_ga" +
		"te_evidence\":{\"status\":\"%s\",\"step_count\":%s,\"failed_co" +
		"unt\":%s}}\\n' \"$status\" \"$step_count\" \"$failed_count\"\n" +
		"else\n  printf 'status: pass\\n'\n  printf 'last gate evidence" +
		": %s (%s failed of %s steps, %s)\\n' \"$status\" \"$failed_cou" +
		"nt\" \"$step_count\" \"$summary\"\nfi\n")
	if err := os.WriteFile(filepath.Join(root, "bin", "go"), []byte(goScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

func installReleaseV030CanonicalArtifactGo(t *testing.T, root string) {
	t.Helper()
	goScript := ("#!/usr/bin/env bash\nset -euo pipefail\n\nif [[ \"${1:-}\" != " +
		"\"run\" ]]; then\n  exit 0\nfi\n\ntool=\"${2:-}\"\nshift 2\nca" +
		"se \"$tool\" in\n  \"./tools/internal/repocmd/validate-release-state\")\n  " +
		"  format=\"text\"\n    report_dir=\"\"\n    while [[ $# -gt 0 " +
		"]]; do\n      case \"$1\" in\n        --format=*)\n          f" +
		"ormat=\"${1#--format=}\"\n          shift\n          ;;\n     " +
		"   --format)\n          format=\"$2\"\n          shift 2\n    " +
		"      ;;\n        --report-dir)\n          report_dir=\"$2\"\n" +
		"          shift 2\n          ;;\n        *)\n          shift\n" +
		"          ;;\n      esac\n    done\n    if [[ \"$format\" == " +
		"\"json\" ]]; then\n      printf '{\"schema\":\"tetra.release-s" +
		"tate.v1alpha1\",\"status\":\"pass\",\"report_dir\":\"%s\",\"se" +
		"curity_review\":{\"status\":\"deferred\"}}\\n' \"$report_dir\"" +
		"\n    else\n      printf 'status: pass\\nreport_dir: %s\\n' \"" +
		"$report_dir\"\n      printf 'security review evidence: deferre" +
		"d (%s/artifacts/security-review.md)\\n' \"$report_dir\"\n    f" +
		"i\n    ;;\n  \"./tools/internal/repocmd/validate-artifact-hashes\")\n    ro" +
		"ot=\"\"\n    out=\"\"\n    while [[ $# -gt 0 ]]; do\n      cas" +
		"e \"$1\" in\n        --root)\n          root=\"$2\"\n         " +
		" shift 2\n          ;;\n        --out)\n          out=\"$2\"\n" +
		"          shift 2\n          ;;\n        *)\n          shift\n" +
		"          ;;\n      esac\n    done\n    if [[ -n \"$out\" ]]; " +
		"then\n      mkdir -p \"$(dirname \"$out\")\"\n      {\n       " +
		" printf '{\"schema\":\"tetra.release-artifact-hashes.v1alpha1" +
		"\",\"root\":\".\",\"artifacts\":['\n        first=1\n        w" +
		"hile IFS= read -r file; do\n          rel=\"${file#\"$root\"/}" +
		"\"\n          rel=\"${rel#./}\"\n          if [[ \"$rel\" == " +
		"\"$(basename \"$out\")\" ]]; then\n            continue\n     " +
		"     fi\n          if [[ \"$first\" -eq 0 ]]; then\n          " +
		"  printf ','\n          fi\n          first=0\n          print" +
		"f '{\"path\":\"%s\",\"sha256\":\"sha256:aaaaaaaaaaaaaaaaaaaaaa" +
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"size\":1}' \"$r" +
		"el\"\n        done < <(find \"$root\" -type f | sort)\n       " +
		" printf ']}\\n'\n      } >\"$out\"\n    fi\n    ;;\nesac\n")
	if err := os.WriteFile(filepath.Join(root, "bin", "go"), []byte(goScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

func installReleaseV030CIMissingSignoffFailingFinalArtifactHashGo(
	t *testing.T,
	root string,
) {
	t.Helper()
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("look up go: %v", err)
	}
	counterPath := filepath.Join(root, "artifact-hashes-count")
	goScript := ("#!/usr/bin/env bash\nset -euo pipefail" +
		"\n\nif [[ \"${1:-}\" != \"run\" ]]; th" +
		"en\n  exit 0\nfi\n\ntool=\"${2:-}\"\ns" +
		"hift 2\ncase \"$tool\" in\n  */validat" +
		("e_residual_risks.go)\n" +
			"    exec ")) + shellSingleQuote(realGo) + (((" run \"$tool\" \"$@\"" +
		"\n    ;;\n  \"./t") +
		"ools/cmd/validate-releas") +
		"e-state\")\n    format=\"text\"\n    report_dir=\"\"\n    whil" +
		"e [[ $# -gt 0 ]]; do\n      case \"$1\" in\n        --format=*" +
		")\n          format=\"${1#--format=}\"\n          shift\n     " +
		"     ;;\n        --format)\n          format=\"$2\"\n         " +
		" shift 2\n          ;;\n        --report-dir)\n          repor" +
		"t_dir=\"$2\"\n          shift 2\n          ;;\n        *)\n   " +
		"       shift\n          ;;\n      esac\n    done\n    summary=" +
		"\"$report_dir/summary.json\"\n    status=\"$(sed -n 's/.*\"sta" +
		"tus\": \"\\([^\"]*\\)\".*/\\1/p' \"$summary\" | head -n 1)\"\n" +
		"    step_count=\"$(sed -n 's/.*\"step_count\": \\([0-9][0-9]*" +
		"\\).*/\\1/p' \"$summary\" | head -n 1)\"\n    failed_count=\"$" +
		"(sed -n 's/.*\"failed_count\": \\([0-9][0-9]*\\).*/\\1/p' \"$s" +
		"ummary\" | head -n 1)\"\n    if [[ \"$format\" == \"json\" ]];" +
		" then\n      printf '{\"status\":\"pass\",\"last_gate_evidence" +
		"\":{\"status\":\"%s\",\"step_count\":%s,\"failed_count\":%s}}" +
		"\\n' \"$status\" \"$step_count\" \"$failed_count\"\n    else\n" +
		"      printf 'status: pass\\n'\n      printf 'last gate eviden" +
		"ce: %s (%s failed of %s steps, %s)\\n' \"$status\" \"$failed_c" +
		"ount\" \"$step_count\" \"$summary\"\n    fi\n    ;;\n  \"./too" +
		("ls/cmd/validate-artifact-hashes\")\n  " +
			"  count=0\n    if [[ -f ")) + shellSingleQuote(counterPath) + ` ]]; then
      count="$(cat ` + shellSingleQuote(counterPath) + (")\"\n    fi\n    count=$((count + 1))" +
		("\n    printf '%s\\n' " +
			"\"$count\" >")) + shellSingleQuote(counterPath) + ((("\n    if [[ \"$count\"" +
		" -ge 3 ]]; then") +
		"\n      echo \"forced CI ") +
		"final artifact-hashes failure\" >&2\n      exit 1\n    fi\n\n " +
		"   root=\"\"\n    out=\"\"\n    while [[ $# -gt 0 ]]; do\n    " +
		"  case \"$1\" in\n        --root)\n          root=\"$2\"\n    " +
		"      shift 2\n          ;;\n        --out)\n          out=\"$" +
		"2\"\n          shift 2\n          ;;\n        *)\n          sh" +
		"ift\n          ;;\n      esac\n    done\n    if [[ -n \"$out\"" +
		" ]]; then\n      mkdir -p \"$(dirname \"$out\")\"\n      print" +
		"f '{\"schema\":\"tetra.release-artifact-hashes.v1alpha1\",\"ro" +
		"ot\":\".\",\"artifacts\":[]}\\n' >\"$out\"\n    fi\n    ;;\nes" +
		"ac\n")
	if err := os.WriteFile(filepath.Join(root, "bin", "go"), []byte(goScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

func installReleaseV030FailingFinalArtifactHashGo(t *testing.T, root string) {
	t.Helper()
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("look up go: %v", err)
	}
	counterPath := filepath.Join(root, "artifact-hashes-count")
	goScript := ("#!/usr/bin/env bash\nset -euo pipefail" +
		"\n\nif [[ \"${1:-}\" != \"run\" ]]; th" +
		"en\n  exit 0\nfi\n\ntool=\"${2:-}\"\ns" +
		"hift 2\ncase \"$tool\" in\n  */validat" +
		("e_residual_risks.go)\n" +
			"    exec ")) + shellSingleQuote(realGo) + (((" run \"$tool\" \"$@\"" +
		"\n    ;;\n  \"./t") +
		"ools/cmd/validate-releas") +
		"e-state\")\n    format=\"text\"\n    report_dir=\"\"\n    whil" +
		"e [[ $# -gt 0 ]]; do\n      case \"$1\" in\n        --format=*" +
		")\n          format=\"${1#--format=}\"\n          shift\n     " +
		"     ;;\n        --format)\n          format=\"$2\"\n         " +
		" shift 2\n          ;;\n        --report-dir)\n          repor" +
		"t_dir=\"$2\"\n          shift 2\n          ;;\n        *)\n   " +
		"       shift\n          ;;\n      esac\n    done\n    if [[ \"" +
		"$format\" == \"json\" ]]; then\n      printf '{\"schema\":\"te" +
		"tra.release-state.v1alpha1\",\"status\":\"pass\",\"report_dir" +
		"\":\"%s\",\"security_review\":{\"status\":\"deferred\"}}\\n' " +
		"\"$report_dir\"\n    else\n      printf 'status: pass\\nreport" +
		"_dir: %s\\n' \"$report_dir\"\n      printf 'security review ev" +
		"idence: deferred (%s/artifacts/security-review.md)\\n' \"$repo" +
		"rt_dir\"\n    fi\n    ;;\n  \"./tools/cmd/validate-artifact-ha" +
		"shes\")\n    count=0\n    if [[ -f ") + shellSingleQuote(counterPath) + ` ]]; then
      count="$(cat ` + shellSingleQuote(counterPath) + (")\"\n    fi\n    count=$((count + 1))" +
		("\n    printf '%s\\n' " +
			"\"$count\" >")) + shellSingleQuote(counterPath) + ((("\n    if [[ \"$count\"" +
		" -ge 5 ]]; then") +
		"\n      echo \"forced fin") +
		"al artifact-hashes failure\" >&2\n      exit 1\n    fi\n\n    " +
		"root=\"\"\n    out=\"\"\n    while [[ $# -gt 0 ]]; do\n      c" +
		"ase \"$1\" in\n        --root)\n          root=\"$2\"\n       " +
		"   shift 2\n          ;;\n        --out)\n          out=\"$2\"" +
		"\n          shift 2\n          ;;\n        *)\n          shift" +
		"\n          ;;\n      esac\n    done\n    if [[ -n \"$out\" ]]" +
		"; then\n      mkdir -p \"$(dirname \"$out\")\"\n      {\n     " +
		"   printf '{\"schema\":\"tetra.release-artifact-hashes.v1alpha" +
		"1\",\"root\":\".\",\"artifacts\":['\n        first=1\n        " +
		"while IFS= read -r file; do\n          rel=\"${file#\"$root\"/" +
		"}\"\n          rel=\"${rel#./}\"\n          if [[ \"$rel\" == " +
		"\"$(basename \"$out\")\" ]]; then\n            continue\n     " +
		"     fi\n          if [[ \"$first\" -eq 0 ]]; then\n          " +
		"  printf ','\n          fi\n          first=0\n          print" +
		"f '{\"path\":\"%s\",\"sha256\":\"sha256:aaaaaaaaaaaaaaaaaaaaaa" +
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"size\":1}' \"$r" +
		"el\"\n        done < <(find \"$root\" -type f | sort)\n       " +
		" printf ']}\\n'\n      } >\"$out\"\n    fi\n    ;;\nesac\n")
	if err := os.WriteFile(filepath.Join(root, "bin", "go"), []byte(goScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

func installReleaseV030FailingSecurityReviewSha256(t *testing.T, root string) {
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
exec ` + shellSingleQuote(realSha256sum) + ` "$@"
`
	if err := os.WriteFile(
		filepath.Join(root, "bin", "sha256sum"),
		[]byte(shaScript),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
}

func installReleaseV030PortablePythonCanonicalizers(t *testing.T, root string) string {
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
printf 'python3 canonicalized %s\n' "$manifest_path" >>` + shellSingleQuote(markerPath) + `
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
