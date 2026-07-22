package controller

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

func mutationCases() []MutationCaseV1 {
	var cases []MutationCaseV1
	for index := 1; index <= 51; index++ {
		cases = append(cases, MutationCaseV1{ID: formatCaseID("EXCEPTION", index), Class: MutationClassException, FailureCode: "CLOSED_FAILURE_" + formatOrdinal(index), Checkpoint: "exception-" + formatOrdinal(index), ExpectedExit: 23, Postcondition: "CANONICAL_STATE_UNCHANGED_V1"})
	}
	for index := 1; index <= 33; index++ {
		cases = append(cases, MutationCaseV1{ID: formatCaseID("PRECOMMIT-DEATH", index), Class: MutationClassPrecommitDeath, FailureCode: "PROCESS_KILLED", Checkpoint: "precommit-" + formatOrdinal(index), ExpectedExit: 137, Postcondition: "ALL_OLD_AUTHORITY_V1"})
	}
	cases = append(cases, MutationCaseV1{ID: "POST-POINTER-DEATH-001", Class: MutationClassPostPointerDeath, FailureCode: "PROCESS_KILLED", Checkpoint: "post-pointer", ExpectedExit: 137, Postcondition: "ALL_NEW_AUTHORITY_V1"})
	return cases
}

func validCorpus(t *testing.T) MutationCorpusV1 {
	t.Helper()
	corpus := MutationCorpusV1{Schema: MutationCorpusSchema, TaskID: "WK-EXE-05", RunnerArgv: canonicalMutationRunnerArgv(), Cases: mutationCases(), CorpusRootSHA256: strings.Repeat("0", 64)}
	root, err := mutationCorpusRoot(corpus)
	if err != nil {
		t.Fatal(err)
	}
	corpus.CorpusRootSHA256 = root
	return corpus
}

func TestMutationCorpusRequiresExactClosedCountsAndRoot(t *testing.T) {
	corpus := validCorpus(t)
	if err := validateMutationCorpus(corpus); err != nil {
		t.Fatal(err)
	}
	bad := corpus
	bad.Cases = append([]MutationCaseV1(nil), corpus.Cases[:84]...)
	bad.CorpusRootSHA256 = strings.Repeat("0", 64)
	bad.CorpusRootSHA256, _ = mutationCorpusRoot(bad)
	if err := validateMutationCorpus(bad); err == nil || !strings.Contains(err.Error(), "MUTATION_CASE_COUNT_MISMATCH") {
		t.Fatalf("count error = %v", err)
	}
	bad = corpus
	bad.CorpusRootSHA256 = strings.Repeat("a", 64)
	if err := validateMutationCorpus(bad); err == nil || !strings.Contains(err.Error(), "MUTATION_CORPUS_ROOT_MISMATCH") {
		t.Fatalf("root error = %v", err)
	}
}

func TestMutationRunnerAcceptsFreezeConsumerTask(t *testing.T) {
	_, err := RunBootstrapMutationCorpus(context.Background(), MutationRunOptions{TaskID: "WK-EXE-06", RepoRoot: "/missing"})
	if err == nil || strings.Contains(err.Error(), "MUTATION_TASK_IDENTITY_MISMATCH") {
		t.Fatalf("WK-EXE-06 was rejected before validating its paths: %v", err)
	}
}

func TestRunBootstrapMutationCorpusBindsStageAndSummary(t *testing.T) {
	repo := bootstrapFixtureRepository(t)
	corpus := validCorpus(t)
	corpusPath := filepath.Join(repo, ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/mutation-corpus.v1.json")
	if err := os.MkdirAll(filepath.Dir(corpusPath), 0o755); err != nil {
		t.Fatal(err)
	}
	writeCanonicalTestFile(t, corpusPath, corpus)
	scriptPath := filepath.Join(repo, "tools/scriptstest/release_v10/roadmap_execution_kernel_test.py")
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	summary := MutationSummaryV1{Schema: MutationSummarySchema, TaskID: "WK-EXE-05", CorpusRootSHA256: corpus.CorpusRootSHA256, ExceptionCount: 51, PrecommitDeathCount: 33, PostPointerDeathCount: 1, FailureCodes: []string{}, Verdict: "PASS"}
	encoded, _ := json.Marshal(summary)
	encoded, _ = canonical.Canonicalize(encoded)
	script := "import sys\nif sys.argv[1:] != ['--suite','all']: raise SystemExit(2)\nprint(" + string(mustJSON(t, string(encoded))) + ")\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	mutationTree := filepath.Join(repo, "tools/roadmapexec/mutation-corpus")
	if err := os.MkdirAll(mutationTree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mutationTree, "README.txt"), []byte("closed corpus\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeBootstrapTaskIOFixture(t, repo, bootstrapTaskIOFixture("WK-EXE-05", []bootstrapFixturePath{
		{Locator: ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/mutation-corpus.v1.json", Kind: "file", Role: "generated", Access: "write"},
		{Locator: "tools/roadmapexec/mutation-corpus", Kind: "directory", Role: "new", Access: "write"},
		{Locator: "tools/scriptstest/release_v10/roadmap_execution_kernel_test.py", Kind: "file", Role: "new", Access: "write"},
	}))
	command(t, repo, "/usr/bin/git", "add", ".")
	command(t, repo, "/usr/bin/git", "commit", "-q", "-m", "add mutation fixture")
	stage := filepath.Join(t.TempDir(), "stage")
	receipt := filepath.Join(t.TempDir(), "receipt.json")
	if _, err := ExecuteBootstrapTask(context.Background(), BootstrapTaskOptions{RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "WK-EXE-05", PrivateStage: stage, ProvisionalReceipt: receipt}); err != nil {
		t.Fatal(err)
	}
	resultPath := filepath.Join(t.TempDir(), "result.json")
	result, err := RunBootstrapMutationCorpus(context.Background(), MutationRunOptions{RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "WK-EXE-05", CorpusPath: corpusPath, PrivateStage: stage, RawResult: resultPath, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if result.Verdict != "PASS" || result.ExceptionCount != 51 || result.PrecommitDeathCount != 33 || result.PostPointerDeathCount != 1 {
		t.Fatalf("result = %+v", result)
	}
	if _, err := os.Stat(resultPath); err != nil {
		t.Fatal(err)
	}
	if dirty, err := runGit(context.Background(), "/usr/bin/git", repo, "status", "--porcelain=v1", "-z", "--untracked-files=all"); err != nil || len(dirty) != 0 {
		t.Fatalf("runner changed source: %q err=%v", dirty, err)
	}
}

func writeCanonicalTestFile(t *testing.T, path string, value any) {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err = canonical.Canonicalize(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustJSON(t *testing.T, value string) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
