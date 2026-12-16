package workflows

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContainerBuilderUsesNativeBootstrap(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	for _, need := range []string{
		"binutils", "diffutils", "gzip", "util-linux",
		"COPY tetra-compiler/ tetra-compiler/",
		"RUN --network=none bash scripts/dev/bootstrap.sh",
		"COPY --from=build /src/tetra /usr/local/bin/tetra",
		"COPY --from=build /src/t /usr/local/bin/t",
		"cmp /usr/local/bin/tetra /usr/local/bin/t && t doctor",
	} {
		if !strings.Contains(string(raw), need) {
			t.Errorf("missing native builder requirement: %s", need)
		}
	}
	for _, forbidden := range []string{"golang", "go build", "go run", "./cli/cmd/tetra"} {
		if strings.Contains(string(raw), forbidden) {
			t.Errorf("container depends on Go: %s", forbidden)
		}
	}
	ignore, err := os.ReadFile(filepath.Join(repoRoot(t), ".dockerignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains("\n"+string(ignore)+"\n", "\n**/.tetra_cache/\n") {
		t.Error("the build context must exclude nested compiler caches")
	}
}

func TestContainerCICompilesAndRunsWithoutPublishing(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	job := workflowJobSection(string(raw), "container-build-linux:")
	for _, want := range []string{
		"docker build --tag tetra-ci .", "docker run --rm --network none",
		"tetra version", "tetra check hello.tetra", "tetra build --target linux-x64",
		"/work/hello", "timeout-minutes:",
	} {
		if !strings.Contains(job, want) {
			t.Fatalf("container CI missing %q", want)
		}
	}
	for _, forbidden := range []string{"docker push", "--push", "packages: write"} {
		if strings.Contains(job, forbidden) {
			t.Fatalf("container smoke must not publish: %s", forbidden)
		}
	}
}
