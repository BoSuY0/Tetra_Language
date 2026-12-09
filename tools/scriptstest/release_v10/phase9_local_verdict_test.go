package release_v10

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPhase9LocalVerdictRequiresCompleteAudit(t *testing.T) {
	root := repoRoot(t)
	policy := filepath.Join(root, "docs/contracts/actors/actor-capability-manifest.v1.json")
	raw, err := os.ReadFile(policy)
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Capabilities []string `json:"required_v1_capabilities"`
		LocalRelease struct {
			Checks []string `json:"required_checks"`
		} `json:"local_release"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, test := range []string{
		"complete", "failed check", "missing check", "duplicate check", "failed capability",
		"missing capability", "wrong version", "failed soak", "short soak", "RSS growth",
	} {
		t.Run(test, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name string, raw []byte) string {
				t.Helper()
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				return path
			}
			writeRows := func(name string, rows []map[string]any) string {
				t.Helper()
				var buf bytes.Buffer
				enc := json.NewEncoder(&buf)
				for _, row := range rows {
					if err := enc.Encode(row); err != nil {
						t.Fatal(err)
					}
				}
				return write(name, buf.Bytes())
			}
			var checks, rows []map[string]any
			for _, id := range manifest.LocalRelease.Checks {
				checks = append(checks, map[string]any{"id": id, "exit_code": 0})
			}
			for _, id := range manifest.Capabilities {
				rows = append(rows, map[string]any{"id": id, "local_status": "PASS"})
			}
			version := "v1.0.0"
			rss := map[string]any{
				"elapsed_ms": 300000, "rss_start_kib": 91180, "rss_peak_kib": 91180,
				"high_water_start_kib": 91180, "high_water_end_kib": 91180,
			}
			soak := map[string]any{
				"status": "PASS", "actors": 10240, "sample_seconds": 300, "rss": rss,
			}
			switch test {
			case "failed check":
				checks[0]["exit_code"] = 1
			case "missing check":
				checks = checks[1:]
			case "duplicate check":
				checks[0]["id"] = checks[1]["id"]
			case "failed capability":
				rows[0]["local_status"] = "FAIL"
			case "missing capability":
				rows = rows[1:]
			case "wrong version":
				version = "v0.4.0"
			case "failed soak":
				soak["status"] = "FAIL"
			case "short soak":
				rss["elapsed_ms"] = 299999
			case "RSS growth":
				rss["rss_peak_kib"] = 92205
			}
			soakJSON, err := json.Marshal(soak)
			if err != nil {
				t.Fatal(err)
			}
			guard := write("claim.json", []byte(`{"promotion_eligible":false}`))
			script := filepath.Join(root, "scripts/release/v1_0/actor-platform-local-verdict.jq")
			cmd := exec.Command("jq", "-n", "-f", script,
				"--arg", "head", "test-commit", "--arg", "tree", "test-tree",
				"--arg", "version", version, "--argjson", "elapsed", "400",
				"--slurpfile", "policy", policy,
				"--slurpfile", "rows", writeRows("rows.jsonl", rows),
				"--slurpfile", "checks", writeRows("checks.jsonl", checks),
				"--rawfile", "guard", guard, "--rawfile", "soak", write("soak.json", soakJSON))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("local verdict: %v\n%s", err, out)
			}
			var report struct {
				Commit     string `json:"source_commit"`
				Tree       string `json:"source_tree_git_oid"`
				Production string `json:"decision"`
				Local      struct {
					Decision string `json:"decision"`
					Eligible bool   `json:"promotion_eligible"`
				} `json:"local_release"`
			}
			if err := json.Unmarshal(out, &report); err != nil {
				t.Fatal(err)
			}
			if report.Commit != "test-commit" || report.Tree != "test-tree" ||
				report.Production != "BLOCKED" {
				t.Fatalf("local evidence changed the source or production verdict: %s", out)
			}
			want := "BLOCKED"
			if test == "complete" {
				want = "PASS"
			}
			if report.Local.Decision != want || report.Local.Eligible != (want == "PASS") {
				t.Fatalf("local verdict = %+v, want %s", report.Local, want)
			}
		})
	}
}
