package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEcoDogfoodFixtureLocalLifecycle(t *testing.T) {
	t.Parallel()
	root, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(root, "examples", "cli", "projects", "eco_dogfood")
	app := filepath.Join(project, "Tetra.capsule")
	core := filepath.Join(project, "Core.capsule")
	source := filepath.Join(project, "src", "main.tetra")
	for _, path := range []string{app, core, source} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("dogfood fixture missing %s: %v", path, err)
		}
	}

	dir := t.TempDir()
	lockPath := filepath.Join(dir, "tetra.lock.json")
	pkgPath := filepath.Join(dir, "eco-dogfood.todex")
	unpackDir := filepath.Join(dir, "unpacked")
	store := filepath.Join(dir, "vault")
	registry := filepath.Join(dir, "registry")
	trustPath := filepath.Join(dir, "trust.snapshot.json")

	var stdout, stderr bytes.Buffer
	if code := runCLI(
		[]string{"eco", "verify", "--target", "linux-x64", "--lock", lockPath, app, core},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco verify dogfood exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if out, err := testCommand(
		t,
		"go",
		"run",
		"./tools/cmd/repo", "validate-eco-lock",
		"--lock",
		lockPath,
	).CombinedOutput(); err != nil {
		t.Fatalf("validate-eco-lock failed: %v\n%s", err, out)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "pack", "--project", app, "-o", pkgPath},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco pack dogfood exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "unpack", pkgPath, "-C", unpackDir},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco unpack dogfood exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if out, err := testCommand(
		t,
		"go",
		"run",
		"./tools/cmd/repo", "validate-eco-unpack",
		"--dir",
		unpackDir,
	).CombinedOutput(); err != nil {
		t.Fatalf("validate-eco-unpack failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(unpackDir, "Tetra.capsule")); err != nil {
		t.Fatalf("unpacked dogfood capsule missing: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "vault", "add", "--store", store, "--kind", "source", source},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco vault add dogfood exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "vault", "verify", "--store", store},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco vault verify dogfood exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if out, err := testCommand(
		t,
		"go",
		"run",
		"./tools/cmd/repo", "validate-eco-vault",
		"--store",
		store,
	).CombinedOutput(); err != nil {
		t.Fatalf("validate-eco-vault failed: %v\n%s", err, out)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "trust", "snapshot", "--lock", lockPath, "--store", store, "-o", trustPath},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco trust snapshot dogfood exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{
			"eco",
			"publish",
			"--package",
			pkgPath,
			"--registry",
			registry,
			"--target",
			"linux-x64",
			"--trust",
			trustPath,
		},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco publish dogfood exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	cmd := testCommand(
		t,
		"go",
		"run",
		"./tools/cmd/repo", "validate-eco-publish",
		"--registry",
		registry,
		"--id",
		"tetra://examples/eco-dogfood",
		"--version",
		"0.1.0",
		"--target",
		"linux-x64",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("validate-eco-publish failed: %v\n%s", err, out)
	}
	metaPath := filepath.Join(
		registry,
		"packages",
		"tetra_examples_eco_dogfood",
		"0.1.0",
		"linux-x64",
		"metadata.json",
	)
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("dogfood publish metadata missing: %v", err)
	}
}

func TestEcoDocsDeclareLocalOnlyBetaScope(t *testing.T) {
	t.Parallel()
	root, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(root, "docs", "spec", "policy", "eco_publishing_v1.md")
	userPath := filepath.Join(root, "docs", "user", "platform", "eco_package_guide.md")
	for _, path := range []string{specPath, userPath} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if !strings.Contains(text, "local") {
			t.Fatalf("%s should declare local scope", path)
		}
		if !strings.Contains(text, "beta") {
			t.Fatalf("%s should declare beta boundary", path)
		}
		if !strings.Contains(text, "TetraHub") {
			t.Fatalf("%s should mention TetraHub boundary", path)
		}
	}
}
