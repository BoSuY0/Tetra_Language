package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateHistoricalEvidenceAndRejectMissingPassingGate(t *testing.T) {
	repo := filepath.Join("..", "..", "..")
	report := filepath.Join("reports", "toon-v33-conformance", "report.json")
	if err := validateHistorical(repo, report); err != nil {
		t.Fatal(err)
	}
	if err := validateClaimResults(nil); err == nil {
		t.Fatal("accepted conformance claim without every passing result")
	}
}

func gitHead(t *testing.T, repo string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestLiveEvidenceRequiresExactHeadUniquePassingResultsAndStableLogs(t *testing.T) {
	repo := filepath.Join("..", "..", "..")
	head := gitHead(t, repo)
	dir := t.TempDir()
	resultsPath := filepath.Join(dir, "results.jsonl")
	logsDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var lines []byte
	for _, name := range liveRequiredResults() {
		logRel := filepath.ToSlash(filepath.Join("logs", name+".log"))
		if err := os.WriteFile(
			filepath.Join(dir, filepath.FromSlash(logRel)),
			[]byte("pass\n"),
			0o644,
		); err != nil {
			t.Fatal(err)
		}
		line := `{"name":"` + name + `","command":"go test",` +
			`"status":"pass","log":"` + logRel + `"}` + "\n"
		lines = append(lines, []byte(line)...)
	}
	if err := os.WriteFile(resultsPath, lines, 0o644); err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(dir, "report.json")
	if err := writeLive(repo, reportPath, resultsPath, head, "local", "pr", ""); err != nil {
		t.Fatal(err)
	}
	if err := validateLive(repo, reportPath, head); err != nil {
		t.Fatal(err)
	}
	if err := validateLive(repo, reportPath, "0000000000000000000000000000000000000000"); err == nil {
		t.Fatal("live evidence accepted the wrong checkout SHA")
	}
	if err := validateLive(repo, reportPath, "not-a-full-sha"); err == nil {
		t.Fatal("live evidence accepted a malformed checkout SHA")
	}
	if err := os.WriteFile(
		filepath.Join(logsDir, liveRequiredResults()[0]+".log"),
		[]byte("changed\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := validateLive(repo, reportPath, head); err == nil {
		t.Fatal("live evidence accepted a changed log")
	}
}

func TestLiveEvidenceRejectsSymlinkArtifacts(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.log")
	link := filepath.Join(dir, "log")
	if err := os.WriteFile(target, []byte("pass\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.log", link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := requireRegularArtifact(link); err == nil {
		t.Fatal("accepted symlink evidence artifact")
	}
}

func TestLiveResultSetRejectsMissingDuplicateAndFailedTargets(t *testing.T) {
	valid := make([]result, 0, len(liveRequiredResults()))
	for _, name := range liveRequiredResults() {
		valid = append(valid, result{
			Name: name, Command: "go test", Status: "pass",
			Log: "logs/x", LogSHA256: "abc",
		})
	}
	if err := validateLiveResults(valid); err != nil {
		t.Fatal(err)
	}
	if err := validateLiveResults(valid[:len(valid)-1]); err == nil {
		t.Fatal("accepted missing live target")
	}
	duplicate := append(append([]result(nil), valid...), valid[0])
	if err := validateLiveResults(duplicate); err == nil {
		t.Fatal("accepted duplicate live target")
	}
	failed := append([]result(nil), valid...)
	failed[0].Status = "fail"
	if err := validateLiveResults(failed); err == nil {
		t.Fatal("accepted failed live target")
	}
}
