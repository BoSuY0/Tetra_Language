package release_v040

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBootstrapBuildsTetraAndTAlias(t *testing.T) {
	assertLegacyFileRemoved(t, "scripts/bootstrap.sh", "scripts/dev/bootstrap.sh")
	devRaw, err := os.ReadFile(
		filepath.Join(repoRoot(t), "scripts", "dev", "bootstrap.sh"),
	)
	if err != nil {
		t.Fatalf("read dev bootstrap: %v", err)
	}
	devText := string(devRaw)
	assertNoLegacyMention(
		t,
		devText,
		"scripts/bootstrap.sh",
		"scripts/dev/bootstrap.sh help",
	)
	for _, want := range []string{
		`release_artifact="tetra.release.v1_0_0.bootstrap-binaries.v1"`,
		`go build -buildvcs=false -o "./tetra${exe}" ./cli/cmd/tetra`,
		`cp "./tetra${exe}" "./t${exe}"`,
		`Built: ./tetra${exe} ./t${exe}`,
	} {
		if !strings.Contains(devText, want) {
			t.Fatalf("dev bootstrap missing %q", want)
		}
	}
}

func TestBootstrapUsesTheRuntimeTrustBuildSettings(t *testing.T) {
	root := t.TempDir()
	script, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "dev", "bootstrap.sh"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "scripts", "dev")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bootstrap.sh"), script, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeGo := `#!/usr/bin/env bash
set -euo pipefail
[[ "$GOTOOLCHAIN" == go1.26.5 && "$GOEXPERIMENT" == nodwarf5 ]]
[[ "$CGO_ENABLED" == 0 && "$GOAMD64" == v1 ]]
if [[ "$*" == 'env GOOS' ]]; then
  echo linux
  exit 0
fi
[[ "$*" == 'build -buildvcs=false -o ./tetra ./cli/cmd/tetra' ]]
printf 'test binary\n' > ./tetra
`
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fakeGo), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", filepath.Join(dir, "bootstrap.sh"))
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"GOTOOLCHAIN=local", "GOEXPERIMENT=", "CGO_ENABLED=1", "GOAMD64=v3")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bootstrap with inherited incompatible settings: %v\n%s", err, output)
	}
	for _, name := range []string{"tetra", "t"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(raw) != "test binary\n" {
			t.Fatalf("%s contents = %q, err=%v", name, raw, err)
		}
	}
}
