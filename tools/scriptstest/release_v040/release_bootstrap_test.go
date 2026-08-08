package release_v040

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBootstrapBuildsTetraAndTAlias(t *testing.T) {
	assertLegacyFileRemoved(t, "scripts/bootstrap.sh", "scripts/dev/bootstrap.sh")
	devRaw, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "dev", "bootstrap.sh"))
	if err != nil {
		t.Fatalf("read dev bootstrap: %v", err)
	}
	devText := string(devRaw)
	assertNoLegacyMention(t, devText, "scripts/bootstrap.sh", "scripts/dev/bootstrap.sh help")
	for _, want := range []string{
		`release_artifact="tetra.release.v0_4_0.bootstrap-binaries.v1"`,
		`go build -o "./tetra${exe}" ./cli/cmd/tetra`,
		`cp "./tetra${exe}" "./t${exe}"`,
		`Built: ./tetra${exe} ./t${exe}`,
	} {
		if !strings.Contains(devText, want) {
			t.Fatalf("dev bootstrap missing %q", want)
		}
	}
}

func TestReleaseV040ScriptsStayUnderHardCeiling(t *testing.T) {
	root := repoRoot(t)
	matches, err := filepath.Glob(filepath.Join(root, "scripts", "release", "v0_4_0", "*.sh"))
	if err != nil {
		t.Fatalf("glob v0.4.0 release scripts: %v", err)
	}

	var oversized []string
	for _, path := range matches {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read v0.4.0 release script %s: %v", path, err)
		}
		if physicalLineCount(string(raw)) <= 400 {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatalf("relativize v0.4.0 release script %s: %v", path, err)
		}
		oversized = append(oversized, filepath.ToSlash(rel))
	}
	if len(oversized) > 0 {
		t.Fatalf("v0.4.0 release scripts must stay under 400 lines: %s",
			strings.Join(oversized, ", "))
	}
}
