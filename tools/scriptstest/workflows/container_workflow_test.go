package workflows

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

func TestContainerBuilderSatisfiesWorkspaceGoVersion(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		t.Fatal(err)
	}
	work, err := modfile.ParseWork("go.work", raw, nil)
	if err != nil || work.Go == nil {
		t.Fatalf("workspace Go version: %v", err)
	}
	raw, err = os.ReadFile(filepath.Join(root, "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	var builder string
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "FROM" && strings.HasPrefix(fields[1], "golang:") {
			builder = strings.Split(strings.TrimPrefix(fields[1], "golang:"), "-")[0]
			break
		}
	}
	if !semver.IsValid("v"+builder) || semver.Compare("v"+builder, "v"+work.Go.Version) < 0 {
		t.Fatalf("container Go %q is older than workspace Go %s", builder, work.Go.Version)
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
