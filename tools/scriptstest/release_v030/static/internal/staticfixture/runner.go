package staticfixture

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func RunGate(t *testing.T, root string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{"scripts/release/v0_3_0/gate.sh"}, args...)...)
	cmd.Dir = root
	return cmd.CombinedOutput()
}

func RunRunnableGate(t *testing.T, root, reportDir string) ([]byte, error) {
	t.Helper()
	return RunRunnableGateWithEnv(t, root, reportDir, []string{
		"TETRA_SECURITY_REVIEW_SIGNOFF=" + filepath.Join(root, "security-review.md"),
	})
}

func RunRunnableGateWithEnv(
	t *testing.T,
	root, reportDir string,
	env []string,
) ([]byte, error) {
	t.Helper()
	macosReport, windowsReport := writeRuntimeSmokeReports(t, root)
	cmd := exec.Command("bash", "scripts/release/v0_3_0/gate.sh", "--report-dir", reportDir)
	cmd.Dir = root
	cmd.Env = append(FilteredGateEnv(),
		"PATH="+filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
	)
	if !EnvHasPrefix(env, "TETRA_MACOS_RUNTIME_SMOKE_REPORT=") {
		cmd.Env = append(cmd.Env, "TETRA_MACOS_RUNTIME_SMOKE_REPORT="+macosReport)
	}
	if !EnvHasPrefix(env, "TETRA_WINDOWS_RUNTIME_SMOKE_REPORT=") {
		cmd.Env = append(cmd.Env, "TETRA_WINDOWS_RUNTIME_SMOKE_REPORT="+windowsReport)
	}
	cmd.Env = append(cmd.Env, env...)
	return cmd.CombinedOutput()
}

func EnvHasPrefix(env []string, prefix string) bool {
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return true
		}
	}
	return false
}

func FilteredGateEnv() []string {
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

func WriteRuntimeSmokeReports(t *testing.T, root string) (string, string) {
	t.Helper()
	return writeRuntimeSmokeReports(t, root)
}

func writeRuntimeSmokeReports(t *testing.T, root string) (string, string) {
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
  "host": "` + target + `",
  "version": "v0.3.0",
  "git_head": "fake-head-for-release-v030-test",
  "islands_debug": false,
  "total": 8,
  "passed": 8,
  "failed": 0,
  "cases": [
    {"name":"actors_pingpong","src_path":"examples/actors/actors_pingpong.tetra","out_path":"/tmp/actors_pingpong","expected_exit":0,"actual_exit":0,"ran":true,"pass":true},
    {"name":"actor_sleep_pingpong","src_path":"examples/actors/actor_sleep_pingpong.tetra","out_path":"/tmp/actor_sleep_pingpong","expected_exit":0,"actual_exit":0,"ran":true,"pass":true},
    {"name":"task_smoke","src_path":"examples/tasks/task_smoke.tetra","out_path":"/tmp/task_smoke","expected_exit":42,"actual_exit":42,"ran":true,"pass":true},
    {"name":"time_sleep_smoke","src_path":"examples/async/time_sleep_smoke.tetra","out_path":"/tmp/time_sleep_smoke","expected_exit":0,"actual_exit":0,"ran":true,"pass":true},
    {"name":"task_sleep_deadline_smoke","src_path":"examples/tasks/task_sleep_deadline_smoke.tetra","out_path":"/tmp/task_sleep_deadline_smoke","expected_exit":0,"actual_exit":0,"ran":true,"pass":true},
    {"name":"task_join_wait_smoke","src_path":"examples/tasks/task_join_wait_smoke.tetra","out_path":"/tmp/task_join_wait_smoke","expected_exit":5,"actual_exit":5,"ran":true,"pass":true},
    {"name":"deadline_aware_waits_smoke","src_path":"examples/async/deadline_aware_waits_smoke.tetra","out_path":"/tmp/deadline_aware_waits_smoke","expected_exit":0,"actual_exit":0,"ran":true,"pass":true},
    {"name":"wait_composition_smoke","src_path":"examples/async/wait_composition_smoke.tetra","out_path":"/tmp/wait_composition_smoke","expected_exit":0,"actual_exit":0,"ran":true,"pass":true}
  ]
}
`
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return write("macos-x64"), write("windows-x64")
}
