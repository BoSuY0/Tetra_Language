package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEcoVerifyManifestV1PermissionsAndLockMetadata(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	core := filepath.Join(dir, "Core.capsule")
	app := filepath.Join(dir, "Tetra.capsule")
	writeCapsuleFile(t, core, `manifest "tetra.capsule.v1"
capsule Core:
    id "tetra://core"
    version "0.1.0"
    target "linux-x64"
    permission "io"
`)
	writeCapsuleFile(t, app, `manifest "tetra.capsule.v1"
capsule App:
    id "tetra://app"
    version "0.1.0"
    target "linux-x64"
    permission "io"
    dependency "tetra://core" "0.1.0"
`)

	lockPath := filepath.Join(dir, "tetra.lock.json")
	var stdout, stderr bytes.Buffer
	code := runCLI(
		[]string{"eco", "verify", "--target", "linux-x64", "--lock", lockPath, app, core},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf(
			"eco verify exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatalf("read lock: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`"schema": "tetra.eco.lock.v1"`,
		`"manifest_schema": "tetra.capsule.v1"`,
		`"permissions_model": "tetra.eco.permissions.v1"`,
		`"permissions": [`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("lock missing %q:\n%s", want, text)
		}
	}
}

func TestEcoVerifyRejectsMissingRequiredManifestFields(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "capsule declaration",
			text: `manifest "tetra.capsule.v1"
id "tetra://app"
version "0.1.0"
target "linux-x64"
`,
			want: "missing capsule declaration",
		},
		{
			name: "id",
			text: `manifest "tetra.capsule.v1"
capsule App:
version "0.1.0"
target "linux-x64"
`,
			want: "missing capsule id",
		},
		{
			name: "version",
			text: `manifest "tetra.capsule.v1"
capsule App:
id "tetra://app"
target "linux-x64"
`,
			want: "missing capsule version",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			capsule := filepath.Join(dir, "Tetra.capsule")
			writeCapsuleFile(t, capsule, tt.text)
			var stderr bytes.Buffer
			if code := runCLI([]string{"eco", "verify", capsule}, &bytes.Buffer{}, &stderr); code == 0 {
				t.Fatalf("expected eco verify failure")
			}
			if !strings.Contains(stderr.String(), tt.want) {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tt.want)
			}
		})
	}
}

func TestEcoCapsuleFixtureMatrix(t *testing.T) {
	t.Parallel()
	root, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	fixtureDir := filepath.Join(root, "cli", "cmd", "tetra", "testdata", "eco_capsules", "matrix")
	tests := []struct {
		name    string
		files   []string
		target  string
		wantOK  bool
		wantErr string
	}{
		{
			name:   "valid graph",
			files:  []string{"valid/Tetra.capsule", "valid/Core.capsule"},
			target: "linux-x64",
			wantOK: true,
		},
		{
			name:    "missing dependency",
			files:   []string{"missing_dependency/Tetra.capsule"},
			target:  "linux-x64",
			wantErr: "missing dependency tetra://fixture/missing",
		},
		{
			name:    "malformed manifest",
			files:   []string{"malformed/Tetra.capsule"},
			wantErr: "expected quoted string",
		},
		{
			name:    "unsupported target",
			files:   []string{"unsupported_target/Tetra.capsule"},
			wantErr: "unsupported target plan9-x64",
		},
		{
			name: "duplicate dependency",
			files: []string{
				"duplicate_dependency/Tetra.capsule",
				"duplicate_dependency/Core.capsule",
			},
			target:  "linux-x64",
			wantErr: "duplicate dependency tetra://fixture/core 0.1.0",
		},
		{
			name: "permission mismatch",
			files: []string{
				"permission_mismatch/Tetra.capsule",
				"permission_mismatch/Core.capsule",
			},
			target:  "linux-x64",
			wantErr: "missing required permission mmio for dependency tetra://fixture/core",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []string{"eco", "verify"}
			if tt.target != "" {
				args = append(args, "--target", tt.target)
			}
			for _, file := range tt.files {
				args = append(args, filepath.Join(fixtureDir, file))
			}
			var stdout, stderr bytes.Buffer
			code := runCLI(args, &stdout, &stderr)
			if tt.wantOK {
				if code != 0 {
					t.Fatalf(
						"eco verify exit code = %d, stdout=%q stderr=%q",
						code,
						stdout.String(),
						stderr.String(),
					)
				}
				return
			}
			if code == 0 {
				t.Fatalf(
					"expected eco verify failure, stdout=%q stderr=%q",
					stdout.String(),
					stderr.String(),
				)
			}
			if !strings.Contains(stderr.String(), tt.wantErr) {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tt.wantErr)
			}
		})
	}
}

func TestEcoLockFixtureRejectsGraphHashMismatch(t *testing.T) {
	t.Parallel()
	root, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(
		root,
		"cli",
		"cmd",
		"tetra",
		"testdata",
		"eco_capsules",
		"matrix",
		"lock_mismatch",
		"tetra.lock.json",
	)
	cmd := testCommand(t, "go", "run", "./tools/cmd/repo", "validate-eco-lock", "--lock", lock)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected validate-eco-lock failure\n%s", out)
	}
	if !strings.Contains(string(out), "graph_sha256 mismatch") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestEcoVerifyManifestV1RejectsDependencyPermissionEscalation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	core := filepath.Join(dir, "Core.capsule")
	app := filepath.Join(dir, "Tetra.capsule")
	writeCapsuleFile(t, core, `manifest "tetra.capsule.v1"
capsule Core:
    id "tetra://core"
    version "0.1.0"
    target "linux-x64"
    permission "mmio"
`)
	writeCapsuleFile(t, app, `manifest "tetra.capsule.v1"
capsule App:
    id "tetra://app"
    version "0.1.0"
    target "linux-x64"
    dependency "tetra://core" "0.1.0"
`)

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"eco", "verify", "--target", "linux-x64", app, core}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf(
			"expected eco verify permission failure, stdout=%q stderr=%q",
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(
		stderr.String(),
		"missing required permission mmio for dependency tetra://core",
	) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestEcoVerifyRejectsDependencyVersionMismatch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	core := filepath.Join(dir, "Core.capsule")
	app := filepath.Join(dir, "Tetra.capsule")
	writeCapsuleFile(t, core, `manifest "tetra.capsule.v1"
capsule Core:
    id "tetra://core"
    version "0.2.0"
    target "linux-x64"
    permission "io"
`)
	writeCapsuleFile(t, app, `manifest "tetra.capsule.v1"
capsule App:
    id "tetra://app"
    version "0.1.0"
    target "linux-x64"
    permission "io"
    dependency "tetra://core" "0.1.0"
`)
	var stderr bytes.Buffer
	if code := runCLI(
		[]string{"eco", "verify", "--target", "linux-x64", app, core},
		&bytes.Buffer{},
		&stderr,
	); code == 0 {
		t.Fatalf("expected eco verify failure")
	}
	if !strings.Contains(stderr.String(), "version mismatch") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestEcoSeedExportImportRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	capsule := filepath.Join(dir, "Tetra.capsule")
	writeCapsuleFile(t, capsule, `manifest "tetra.capsule.v1"
capsule App:
    id "tetra://app"
    version "0.1.0"
    target "linux-x64"
    permission "io"
`)
	seedPath := filepath.Join(dir, "tetra.seed.json")
	lockPath := filepath.Join(dir, "imported.lock.json")

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"eco", "seed", "export", "--out", seedPath, capsule}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf(
			"eco seed export exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	code = runCLI(
		[]string{"eco", "seed", "import", "--seed", seedPath, "--lock", lockPath},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf(
			"eco seed import exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("expected imported lock file: %v", err)
	}
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatalf("read imported lock: %v", err)
	}
	if !strings.Contains(string(raw), `"schema": "tetra.eco.lock.v1"`) {
		t.Fatalf("imported lock missing schema: %s", string(raw))
	}
}

func TestEcoSeedImportRejectsUnsupportedPermissionsModel(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	seedPath := filepath.Join(dir, "seed.json")
	lockPath := filepath.Join(dir, "lock.json")
	if err := os.WriteFile(seedPath, []byte(`{
  "schema": "tetra.eco.seed.v1",
  "generated_at_unix": 0,
  "lock": {
    "schema": "tetra.eco.lock.v1",
    "manifest_schema": "tetra.capsule.v1",
    "permissions_model": "tetra.eco.permissions.v2",
    "capsules": [
      {
        "id": "tetra://app",
        "name": "App",
        "version": "0.1.0",
        "path": "Tetra.capsule",
        "targets": ["linux-x64"],
        "permissions": ["io"]
      }
    ]
  }
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := runCLI(
		[]string{"eco", "seed", "import", "--seed", seedPath, "--lock", lockPath},
		&bytes.Buffer{},
		&stderr,
	); code == 0 {
		t.Fatalf("expected eco seed import failure")
	}
	if !strings.Contains(stderr.String(), "unsupported lock permissions model") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestEcoPackProjectBundleIsDeterministic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	if err := os.MkdirAll(filepath.Join(project, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	capsule := filepath.Join(project, "Tetra.capsule")
	writeCapsuleFile(t, capsule, `manifest "tetra.capsule.v1"
capsule Demo:
    id "tetra://demo"
    version "0.1.0"
    target "linux-x64"
    permission "io"
`)
	if err := os.WriteFile(
		filepath.Join(project, "src", "main.tetra"),
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(dir, "first.todex")
	second := filepath.Join(dir, "second.todex")
	var stdout, stderr bytes.Buffer
	if code := runCLI(
		[]string{"eco", "pack", "--project", capsule, "-o", first},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"first eco pack exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "pack", "--project", capsule, "-o", second},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"second eco pack exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	firstRaw, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstRaw, secondRaw) {
		t.Fatalf("project bundle output is not deterministic")
	}
}

func TestEcoUnpackRejectsUnsafeArchivePath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pkgPath := filepath.Join(dir, "unsafe.todex")
	writeTarGzFixture(t, pkgPath, "../evil.tetra", []byte("func main() -> Int:\n    return 0\n"))
	var stderr bytes.Buffer
	if code := runCLI(
		[]string{"eco", "unpack", pkgPath, "-C", filepath.Join(dir, "out")},
		&bytes.Buffer{},
		&stderr,
	); code == 0 {
		t.Fatalf("expected eco unpack failure")
	}
	if !strings.Contains(stderr.String(), "unsafe archive path") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestEcoUnpackRejectsArchiveSymlinkEntry(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pkgPath := filepath.Join(dir, "symlink-entry.todex")
	writeTodexWithSymlinkEntry(t, pkgPath)

	var stdout, stderr bytes.Buffer
	if code := runCLI(
		[]string{"eco", "unpack", pkgPath, "-C", filepath.Join(dir, "out")},
		&stdout,
		&stderr,
	); code == 0 {
		t.Fatalf(
			"expected symlink archive entry rejection, stdout=%q stderr=%q",
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stderr.String(), "unsupported archive entry type") {
		t.Fatalf("stderr = %q, want unsupported archive entry type", stderr.String())
	}
}

func TestEcoUnpackRejectsOutputSymlinkAncestor(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_, capsule := writeEcoProjectFixture(t, dir)
	pkgPath := filepath.Join(dir, "demo.todex")
	outDir := filepath.Join(dir, "out")
	outside := filepath.Join(dir, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(outDir, "src")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	var stdout, stderr bytes.Buffer
	if code := runCLI(
		[]string{"eco", "pack", "--project", capsule, "-o", pkgPath},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco pack --project exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{"eco", "unpack", pkgPath, "-C", outDir}, &stdout, &stderr); code == 0 {
		t.Fatalf(
			"expected output symlink rejection, stdout=%q stderr=%q",
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stderr.String(), "symlink") {
		t.Fatalf("stderr = %q, want symlink rejection", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(outside, "main.tetra")); !os.IsNotExist(err) {
		t.Fatalf("unpack wrote through symlink ancestor: %v", err)
	}
}

func TestEcoNeedMapTrustSnapshotAndMaterialize(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	capsule := filepath.Join(dir, "Tetra.capsule")
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "src", "main.tetra"),
		[]byte("func main() -> Int:\n    return 0\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	writeCapsuleFile(t, capsule, `manifest "tetra.capsule.v1"
capsule Demo:
    id "tetra://demo"
    version "0.1.0"
    target "linux-x64"
    permission "io"
`)

	lockPath := filepath.Join(dir, "tetra.lock.json")
	needMapPath := filepath.Join(dir, "needmap.json")
	trustPath := filepath.Join(dir, "trust.snapshot.json")
	pkgPath := filepath.Join(dir, "demo.todex")
	store := filepath.Join(dir, "vault")
	outDir := filepath.Join(dir, "materialized")

	var stdout, stderr bytes.Buffer
	if code := runCLI(
		[]string{"eco", "verify", "--target", "linux-x64", "--lock", lockPath, capsule},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco verify exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "needmap", "--lock", lockPath, "-o", needMapPath},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco needmap exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "vault", "add", "--store", store, "--kind", "source", filepath.Join(
			dir,
			"src",
			"main.tetra",
		)},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco vault add exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "trust", "snapshot", "--lock", lockPath, "--store", store, "-o", trustPath},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco trust snapshot exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "pack", "--project", capsule, "-o", pkgPath},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco pack --project exit code = %d, stdout=%q stderr=%q",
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
			"materialize",
			pkgPath,
			"--target",
			"linux-x64",
			"--trust",
			trustPath,
			"-C",
			outDir,
		},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco materialize exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if _, err := os.Stat(filepath.Join(outDir, "tetra.materialization.json")); err != nil {
		t.Fatalf("expected materialization metadata: %v", err)
	}
	rawNeedMap, err := os.ReadFile(needMapPath)
	if err != nil {
		t.Fatalf("read needmap: %v", err)
	}
	if !strings.Contains(string(rawNeedMap), `"schema": "tetra.eco.needmap.v1"`) {
		t.Fatalf("needmap missing schema: %s", string(rawNeedMap))
	}
	rawTrust, err := os.ReadFile(trustPath)
	if err != nil {
		t.Fatalf("read trust snapshot: %v", err)
	}
	if !strings.Contains(string(rawTrust), `"schema": "tetra.eco.trust-snapshot.v1"`) {
		t.Fatalf("trust snapshot missing schema: %s", string(rawTrust))
	}
}

func TestEcoNeedMapRejectsUnsupportedLockSchema(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "tetra.lock.json")
	if err := os.WriteFile(lockPath, []byte(`{
  "schema": "tetra.eco.lock.v2",
  "manifest_schema": "tetra.capsule.v1",
  "permissions_model": "tetra.eco.permissions.v1",
  "capsules": [
    {
      "id": "tetra://app",
      "name": "App",
      "version": "0.1.0",
      "path": "Tetra.capsule",
      "targets": ["linux-x64"],
      "permissions": ["io"]
    }
  ]
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := runCLI(
		[]string{"eco", "needmap", "--lock", lockPath, "-o", filepath.Join(dir, "needmap.json")},
		&bytes.Buffer{},
		&stderr,
	); code == 0 {
		t.Fatalf("expected eco needmap failure")
	}
	if !strings.Contains(stderr.String(), "unsupported lock schema") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestEcoTrustSnapshotRejectsLockGraphHashMismatch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	capsule := filepath.Join(dir, "Tetra.capsule")
	writeCapsuleFile(t, capsule, `manifest "tetra.capsule.v1"
capsule App:
    id "tetra://app"
    version "0.1.0"
    target "linux-x64"
    permission "io"
`)
	lockPath := filepath.Join(dir, "tetra.lock.json")
	var stdout, stderr bytes.Buffer
	if code := runCLI(
		[]string{"eco", "verify", "--target", "linux-x64", "--lock", lockPath, capsule},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf(
			"eco verify exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	var lock map[string]any
	if err := json.Unmarshal(raw, &lock); err != nil {
		t.Fatal(err)
	}
	lock["graph_sha256"] = "sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	raw, err = json.MarshalIndent(lock, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(lockPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(
		[]string{"eco", "trust", "snapshot", "--lock", lockPath, "--store", filepath.Join(
			dir,
			"vault",
		), "-o", filepath.Join(
			dir,
			"trust.json",
		)},
		&stdout,
		&stderr,
	); code == 0 {
		t.Fatalf(
			"expected eco trust snapshot failure, stdout=%q stderr=%q",
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stderr.String(), "lock graph_sha256 mismatch") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestEcoTrustSnapshotRejectsUnreadableVaultStore(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(t *testing.T, store string)
	}{
		{
			name: "missing index",
			setup: func(t *testing.T, store string) {
				if err := os.MkdirAll(store, 0o755); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "broken index",
			setup: func(t *testing.T, store string) {
				if err := os.MkdirAll(store, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(
					filepath.Join(store, "records.json"),
					[]byte("{not json\n"),
					0o644,
				); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			capsule := filepath.Join(dir, "Tetra.capsule")
			writeCapsuleFile(t, capsule, `manifest "tetra.capsule.v1"
capsule App:
    id "tetra://app"
    version "0.1.0"
    target "linux-x64"
    permission "io"
`)
			lockPath := filepath.Join(dir, "tetra.lock.json")
			store := filepath.Join(dir, "vault")
			trustPath := filepath.Join(dir, "trust.json")
			tt.setup(t, store)

			var stdout, stderr bytes.Buffer
			if code := runCLI(
				[]string{"eco", "verify", "--target", "linux-x64", "--lock", lockPath, capsule},
				&stdout,
				&stderr,
			); code != 0 {
				t.Fatalf(
					"eco verify exit code = %d, stdout=%q stderr=%q",
					code,
					stdout.String(),
					stderr.String(),
				)
			}
			stdout.Reset()
			stderr.Reset()
			if code := runCLI(
				[]string{"eco", "trust", "snapshot", "--lock", lockPath, "--store", store, "-o", trustPath},
				&stdout,
				&stderr,
			); code == 0 {
				t.Fatalf(
					"expected eco trust snapshot failure, stdout=%q stderr=%q",
					stdout.String(),
					stderr.String(),
				)
			}
			if !strings.Contains(stderr.String(), "read vault store") {
				t.Fatalf("unexpected stderr: %q", stderr.String())
			}
			if _, err := os.Stat(trustPath); err == nil {
				t.Fatalf("trust snapshot should not be written for unreadable vault store")
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
		})
	}
}
