package slot

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This opt-in test is expensive: it captures the checkout and runs the real baseline.
func TestFullKnowledgeGraphImage(t *testing.T) {
	root := os.Getenv("TETRA_IMAGE_GRAPH_PROBE_ROOT")
	dest := os.Getenv("TETRA_IMAGE_GRAPH_PROBE_DIR")
	if root == "" || dest == "" {
		t.Skip("set task-owned image and checkout paths for the graph baseline probe")
	}
	rel, err := filepath.Rel(root, dest)
	parent, parentErr := filepath.EvalSymlinks(filepath.Dir(dest))
	if err != nil || parentErr != nil || parent != filepath.Dir(dest) ||
		!strings.HasPrefix(filepath.ToSlash(rel),
			".cache/smart-tests-20261108/impl/r5/image/") {
		t.Fatal("image must be in the task-owned fixture directory")
	}
	manifest, err := ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	image, captureErr := Capture(context.Background(), root, dest, manifest, nil, Full)
	if image.Created {
		t.Cleanup(func() {
			remove := filepath.Join(root, ".cache/smart-tests-20261108/impl/orchestrator",
				"remove-task-image.sh")
			cmd := exec.Command("bash", remove, rel)
			cmd.Dir = root
			output, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(output), "GONE ") {
				t.Errorf("remove task image: %v: %s", err, output)
			}
		})
	}
	if captureErr != nil {
		t.Fatal(captureErr)
	}
	for _, phase := range image.Phases {
		t.Logf("capture %s: %s", phase.Name, phase.Duration)
	}
	copyPath, digest, err := PrepareCodeGraphCopy(context.Background(), dest)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("captured CodeGraph copy: %s", digest)
	cmd := exec.Command("python3", "tools/knowledge_graph/verify_baseline.py")
	cmd.Dir = dest
	cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1",
		"TETRA_VERIFY_CODEGRAPH_COPY="+copyPath,
		"XDG_CACHE_HOME="+filepath.Join(dest, ".cache", "graph-probe"))
	if output, err := cmd.CombinedOutput(); err != nil {
		codegraph := filepath.Join(dest, ".codegraph-tool/node_modules/@colbymchenry",
			"codegraph-linux-x64/bin/codegraph")
		diagnostic := exec.Command(codegraph, "callers", "ParseFile", "--limit", "2000", "--json")
		diagnostic.Dir = dest
		diagnostic.Env = append(cmd.Env, "CODEGRAPH_NO_DOWNLOAD=1", "CODEGRAPH_NO_UPDATE_CHECK=1",
			"CODEGRAPH_TELEMETRY=0", "DO_NOT_TRACK=1", "NODE_DISABLE_COMPILE_CACHE=1")
		detail, queryErr := diagnostic.CombinedOutput()
		t.Fatalf("knowledge graph baseline: %v\n%s\nquery: %v\n%s", err, output, queryErr, detail)
	} else {
		t.Logf("knowledge graph baseline: %s", output)
	}
}
