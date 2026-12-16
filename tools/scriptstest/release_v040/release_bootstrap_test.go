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
		`bash "$script_dir/selfhost.sh" -o "$product"`,
		`cmp "$product" "$tool"`,
		`Built: ./tetra ./t`,
	} {
		if !strings.Contains(devText, want) {
			t.Fatalf("dev bootstrap missing %q", want)
		}
	}
	if strings.Contains(devText, "go build") || strings.Contains(devText, "go run") {
		t.Fatal("the native installer must isolate the reference compiler")
	}
}

func TestBootstrapUsesTheRuntimeTrustBuildSettings(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "scripts", "dev")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bootstrap.sh", "go-seed.sh"} {
		script, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "dev", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), script, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeGo := `#!/usr/bin/env bash
set -euo pipefail
[[ "$GOTOOLCHAIN" == go1.26.5 && "$GOEXPERIMENT" == nodwarf5 ]]
[[ "$CGO_ENABLED" == 0 && "$GOAMD64" == v1 ]]
[[ -d $GOCACHE && -d $GOTMPDIR && $GOCACHE != "$GOTMPDIR" ]]
[[ $# == 5 && $1 == build && $2 == -buildvcs=false && $3 == -o && $5 == ./cli/cmd/tetra ]]
printf 'test binary\n' > "$4"
`
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fakeGo), 0o755); err != nil {
		t.Fatal(err)
	}
	build := func(dest string) ([]byte, error) {
		cmd := exec.Command("bash", filepath.Join(dir, "bootstrap.sh"), "--go-seed", "-o", dest)
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
			"GOTOOLCHAIN=local", "GOEXPERIMENT=", "CGO_ENABLED=1", "GOAMD64=v3")
		return cmd.CombinedOutput()
	}
	if output, err := build("reference"); err != nil {
		t.Fatalf("bootstrap with inherited incompatible settings: %v\n%s", err, output)
	}
	for _, path := range []string{"reference", "./tetra", "scripts/../t"} {
		if output, err := build(path); err == nil || !strings.Contains(string(output), "new reference") {
			t.Fatalf("reference destination %q: %v\n%s", path, err, output)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "reference"))
	if err != nil || string(raw) != "test binary\n" {
		t.Fatalf("reference contents = %q, err=%v", raw, err)
	}
	for _, name := range []string{"tetra", "t"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("reference touched %s: %v", name, err)
		}
	}
}
