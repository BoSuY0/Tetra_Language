package surface2buildmanifest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestManifestBindsReleaseIdentityAndExactBinary(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	binary := filepath.Join(dir, "app")
	if err := os.WriteFile(input, []byte("func main() -> Int: return 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("release-binary"), 0o700); err != nil {
		t.Fatal(err)
	}
	unitSHA, err := fileSHA256(input)
	if err != nil {
		t.Fatal(err)
	}
	units := []SourceUnit{{Module: "__entry", SHA256: unitSHA}}
	closureSHA, err := SourceClosureSHA256(units)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := Create(input, binary, "linux-x64", "exe", true, Provenance{
		CompilerVersion:     "test-compiler",
		CompilerPath:        binary,
		SourceClosureSHA256: closureSHA,
		SourceUnits:         units,
		VCS:                 VCSIdentity{Kind: "none"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tamperedClosure := manifest
	tamperedClosure.SourceUnits = append([]SourceUnit(nil), manifest.SourceUnits...)
	tamperedClosure.SourceUnits[0].SHA256 = strings.Repeat("f", 64)
	if err := Validate(tamperedClosure); err == nil {
		t.Fatal("source-unit mutation was accepted without a new closure hash")
	}
	raw, err := Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "build.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	verified, err := ReadAndVerify(path, binary, true)
	if err != nil {
		t.Fatal(err)
	}
	if verified.FileSHA256 != sha256Bytes(raw) || !reflect.DeepEqual(verified.Manifest, manifest) {
		t.Fatalf("verified manifest = %#v", verified)
	}
	symlinkPath := filepath.Join(dir, "build-link.json")
	if err := os.Symlink(filepath.Base(path), symlinkPath); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAndVerify(symlinkPath, binary, true); err == nil || !strings.Contains(err.Error(), "regular") {
		t.Fatalf("symlinked build manifest was accepted: %v", err)
	}
	oversizedPath := filepath.Join(dir, "oversized.json")
	oversized, err := os.Create(oversizedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := oversized.Truncate((16 << 20) + 1); err != nil {
		_ = oversized.Close()
		t.Fatal(err)
	}
	if err := oversized.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAndVerify(oversizedPath, binary, true); err == nil || !strings.Contains(err.Error(), "bounded") {
		t.Fatalf("oversized build manifest was accepted: %v", err)
	}
	if _, err := ReadAndVerify(path, binary, false); err == nil {
		t.Fatal("release identity mismatch was accepted")
	}
	var noncanonical map[string]any
	if err := json.Unmarshal(raw, &noncanonical); err != nil {
		t.Fatal(err)
	}
	noncanonical["unknown_identity"] = true
	noncanonicalRaw, err := json.MarshalIndent(noncanonical, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(noncanonicalRaw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAndVerify(path, binary, true); err == nil || !strings.Contains(err.Error(), "canonical") {
		t.Fatalf("noncanonical manifest was accepted: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("mutated"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAndVerify(path, binary, true); err == nil {
		t.Fatal("binary mutation was accepted")
	}
}

func TestManifestRejectsNonExecutableEmitIdentity(t *testing.T) {
	artifacts := []OutputArtifact{{Role: "app", File: "app", SHA256: strings.Repeat("b", 64), Bytes: 1}}
	outputSetSHA, err := OutputSetSHA256(artifacts)
	if err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		Schema:              SchemaV2,
		Target:              "linux-x64",
		Emit:                "object",
		ReleaseOptimize:     true,
		InputSHA256:         strings.Repeat("a", 64),
		CompilerVersion:     "test",
		CompilerSHA256:      strings.Repeat("c", 64),
		SourceClosureSHA256: strings.Repeat("d", 64),
		SourceUnits:         []SourceUnit{{Module: "__entry", SHA256: strings.Repeat("e", 64)}},
		OutputSetSHA256:     outputSetSHA,
		OutputArtifacts:     artifacts,
		VCS:                 VCSIdentity{Kind: "none"},
		BinarySHA256:        strings.Repeat("b", 64),
	}
	if err := Validate(manifest); err == nil {
		t.Fatal("non-executable build manifest was accepted")
	}
}

func TestManifestBindsCompleteCompilerOwnedWebOutputSet(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	app := filepath.Join(dir, "app.wasm")
	loader := filepath.Join(dir, "app.mjs")
	generationPath := filepath.Join(dir, "app.wasm-web-generation.json")
	if err := os.WriteFile(input, []byte("module main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app, []byte("wasm-app"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(loader, []byte("loader"), 0o600); err != nil {
		t.Fatal(err)
	}
	appSHA, _ := fileSHA256(app)
	loaderSHA, _ := fileSHA256(loader)
	generation := map[string]any{
		"schema":                       "tetra.wasm-web-generation.v1",
		"generation_sha256":            strings.Repeat("f", 64),
		"app":                          map[string]any{"file": "app.wasm", "sha256": appSHA, "bytes": 8},
		"loader":                       map[string]any{"file": "app.mjs", "sha256": loaderSHA, "bytes": 6},
		"surface_state_slots":          2,
		"surface_state_schema_sha256":  strings.Repeat("a", 64),
		"surface_action_count":         3,
		"surface_action_schema_sha256": strings.Repeat("b", 64),
	}
	generationRaw, err := json.Marshal(generation)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(generationPath, generationRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	unitSHA, _ := fileSHA256(input)
	units := []SourceUnit{{Module: "main", SHA256: unitSHA}}
	closureSHA, _ := SourceClosureSHA256(units)
	manifest, err := Create(input, app, "wasm32-web", "exe", true, Provenance{
		CompilerVersion: "test", CompilerPath: app, SourceClosureSHA256: closureSHA, SourceUnits: units,
		VCS: VCSIdentity{Kind: "none"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.OutputArtifacts) != 3 || manifest.OutputArtifacts[0].Role != "app" || manifest.OutputArtifacts[1].Role != "generation-manifest" || manifest.OutputArtifacts[2].Role != "loader" {
		t.Fatalf("Web output artifacts = %#v", manifest.OutputArtifacts)
	}
	raw, err := Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, "build.json")
	if err := os.WriteFile(manifestPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAndVerify(manifestPath, app, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(loader, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAndVerify(manifestPath, app, true); err == nil {
		t.Fatal("mutated Web loader was accepted")
	}
}

func TestCaptureVCSRecordsExactCommitAndDirtyState(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		command := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	run("init", "-q")
	run("config", "user.email", "surface2@example.invalid")
	run("config", "user.name", "Surface 2 Test")
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, []byte("module main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", "main.tetra")
	run("commit", "-qm", "initial")
	clean, err := CaptureVCS(input)
	if err != nil {
		t.Fatal(err)
	}
	if clean.Kind != "git" || !validGitCommit(clean.Commit) || clean.Dirty {
		t.Fatalf("clean VCS identity = %#v", clean)
	}
	if err := os.WriteFile(input, []byte("module main\n// dirty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirty, err := CaptureVCS(input)
	if err != nil {
		t.Fatal(err)
	}
	if dirty.Commit != clean.Commit || !dirty.Dirty {
		t.Fatalf("dirty VCS identity = %#v, clean = %#v", dirty, clean)
	}
}
