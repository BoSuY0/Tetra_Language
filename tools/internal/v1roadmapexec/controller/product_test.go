package controller

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecuteProductTaskStagesOnlyDeclaredImplementationOutputs(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	stage := filepath.Join(t.TempDir(), "private-stage")
	writeProductAuthorityFixture(t, repo)
	output := filepath.Join(repo, "out", "result.txt")
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte("result\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	receipt, err := ExecuteProductTask(context.Background(), ProductTaskOptions{
		RepoRoot:       repo,
		TaskID:         "V1-999",
		GraphPath:      filepath.Join(repo, "graph.json"),
		TaskIOPath:     filepath.Join(repo, "task-io.json"),
		ProofPath:      filepath.Join(repo, "proof.json"),
		PrivateStage:   stage,
		InvocationArgv: []string{"v1-roadmap-exec", "execute-task", "--task", "V1-999"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Schema != ProductImplementationStageSchema || receipt.TaskID != "V1-999" || len(receipt.Outputs) != 1 {
		t.Fatalf("receipt = %+v", receipt)
	}
	if receipt.Outputs[0].Locator != "out/result.txt" || receipt.Outputs[0].Kind != "FILE" {
		t.Fatalf("output = %+v", receipt.Outputs[0])
	}
	staged, err := os.ReadFile(filepath.Join(stage, "out", "result.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(staged) != "result\n" {
		t.Fatalf("staged bytes = %q", staged)
	}
	if _, err := os.Stat(filepath.Join(stage, ProductStageReceiptFilename)); err != nil {
		t.Fatalf("stage receipt: %v", err)
	}
}

func TestExecuteProductTaskFailsClosedWithoutDeclaredOutput(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	writeProductAuthorityFixture(t, repo)
	_, err := ExecuteProductTask(context.Background(), ProductTaskOptions{
		RepoRoot: repo, TaskID: "V1-999",
		GraphPath: filepath.Join(repo, "graph.json"), TaskIOPath: filepath.Join(repo, "task-io.json"),
		ProofPath: filepath.Join(repo, "proof.json"), PrivateStage: filepath.Join(t.TempDir(), "private-stage"),
	})
	if err == nil || !strings.Contains(err.Error(), "out/result.txt") {
		t.Fatalf("error = %v", err)
	}
}

func writeProductAuthorityFixture(t *testing.T, repo string) {
	t.Helper()
	files := map[string]string{
		"graph.json": `{"schema":"tetra.v1.roadmap.task-graph.v16","tasks":[{"id":"V1-999"}]}`,
		"proof.json": `{"schema":"tetra.v1.roadmap.proof-registry.v17","proof_contracts":[{"task_id":"V1-999"}]}`,
		"task-io.json": `{
			"schema":"tetra.v1.roadmap.task-io.v16",
			"tasks":[{
				"task_id":"V1-999",
				"paths":[{"locator":"out/result.txt","kind":"file","access":"write","producer":"V1-999","output_owner":"V1-999","availability_phase":"implementation"}],
				"commands":[{"id":"V1-999.implementation_producer.0","class":"implementation_producer","execution_phase":"implementation","shell":false}],
				"command_output_edges":[{"locator":"out/result.txt","producer_command_id":"V1-999.implementation_producer.0","publication_boundary":"PRIVATE_STAGE_BEFORE_INTEGRATION"}]
			}]
		}`,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
