package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/releasefixture"
)

func TestAuthoritySuccessorURLPolicyRejectsStructuredJSON(t *testing.T) {
	dir := t.TempDir()
	installStrictAuthorityTestFixture(t, dir)
	line := `{"$id":"https://tetra.invalid/schema/v1/example",` +
		`"padding":"` + strings.Repeat("x", 80) + `"}` + "\n"
	writeFile(t, dir, "fixture/contracts/example.json", line)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--root", "fixture/contracts",
			"--max", "100", "--strict",
		},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf("long JSON containing URL escaped strict validation: %d %s",
			exitCode, stdout.String())
	}
	if !strings.Contains(stderr.String(), "fixture/contracts/example.json:1:") {
		t.Fatalf("missing structured-URL violation:\n%s", stderr.String())
	}
}

func TestAuthoritySuccessorURLPolicyKeepsNarrowProseForm(t *testing.T) {
	line := "see https://example.com/" + strings.Repeat("a", 120)
	if !urlPattern.MatchString(line) {
		t.Fatal("narrow prose URL form was rejected")
	}
	for _, candidate := range []string{
		`{"url":"https://example.com/` + strings.Repeat("a", 120) + `"}`,
		`value = "https://example.com/` + strings.Repeat("a", 120) + `"`,
	} {
		if urlPattern.MatchString(candidate) {
			t.Fatalf("structured URL form was accepted: %q", candidate)
		}
	}
}

func TestAuthorityRegistryJCSFilesHaveExactDigestExceptions(t *testing.T) {
	expected := map[string]string{
		authorityRegistryPath:        authorityRegistrySHA,
		authorityRegistrySchemaPath:  authorityRegistrySchemaSHA,
		authorityRegistryArchivePath: authorityRegistryArchiveSHA,
	}
	for path, digest := range expected {
		matches := 0
		for _, exception := range digestBoundFileExceptions {
			if exception.Path != path {
				continue
			}
			matches++
			if exception.SHA256 != digest {
				t.Fatalf("%s digest = %s, want %s", path, exception.SHA256, digest)
			}
		}
		if matches != 1 {
			t.Fatalf("%s registrations = %d, want 1", path, matches)
		}
		raw := readRepositoryFile(t, path)
		dir := t.TempDir()
		writeFile(t, dir, path, string(raw))
		ok, err := digestBoundWholeFile(
			filepath.Join(dir, filepath.FromSlash(path)),
			path,
		)
		if err != nil || !ok {
			t.Fatalf("%s exception did not bind live bytes: %v", path, err)
		}
	}
}

func TestSendTypedAuthorityGenerationFourPinsAndExactLine(t *testing.T) {
	root := releasefixture.Authority(t, "../../../..")
	loaded, err := loadAuthorityLineBindings(root, lineConfig{Max: 100})
	if err != nil {
		t.Fatal(err)
	}
	defer loaded.Close()
	var instance authorityLineBindingInstance
	if err := json.Unmarshal(readRepositoryFile(t, authorityLineBindingInstancePath),
		&instance); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name       string
		generation int
		wantError  bool
	}{
		{"current", 4, false},
		{"predecessor", 3, true},
		{"unregistered successor", 5, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := instance
			candidate.RegistryGeneration = test.generation
			err := validateAuthorityLineInstance(candidate, 100)
			if (err != nil) != test.wantError {
				t.Fatalf("generation %d: error = %v", test.generation, err)
			}
		})
	}
	path := "docs/architecture/actor_send_typed_process_root_owned_successor_v2.md"
	raw := readRepositoryFile(t, path)
	lines := bytes.SplitAfter(raw, []byte("\n"))
	line := bytes.TrimSuffix(lines[71], []byte("\n"))
	if !loaded.allowsLine(path, 72, line, 105) {
		t.Fatal("registered successor's exact authority line was rejected")
	}
	for _, test := range []struct {
		name    string
		number  int
		line    []byte
		visible int
	}{
		{"wrong line", 71, line, 105},
		{"wrong length", 72, line, 104},
		{"changed payload", 72, append([]byte("X"), line[1:]...), 105},
	} {
		t.Run(test.name, func(t *testing.T) {
			if loaded.allowsLine(path, test.number, test.line, test.visible) {
				t.Fatal("modified authority line was accepted")
			}
		})
	}
}

func mustWorkingDirectory(t *testing.T) string {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

func TestRoadmapOutputSourceAuthoritiesHaveExactDigestExceptions(t *testing.T) {
	expected := map[string]string{
		roadmapLocalOutputCatalogPath: roadmapLocalOutputCatalogSHA,
		roadmapJSONResolutionPath:     roadmapJSONResolutionSHA,
		roadmapPublicationEffectsPath: roadmapPublicationEffectsSHA,
	}
	for path, digest := range expected {
		matches := 0
		for _, exception := range digestBoundFileExceptions {
			if exception.Path != path {
				continue
			}
			matches++
			if exception.SHA256 != digest {
				t.Fatalf("%s digest = %s, want %s", path, exception.SHA256, digest)
			}
		}
		if matches != 1 {
			t.Fatalf("%s registrations = %d, want 1", path, matches)
		}
		raw := readRepositoryFile(t, path)
		dir := t.TempDir()
		file := filepath.Join(dir, filepath.FromSlash(path))
		writeFile(t, dir, path, string(raw))
		ok, err := digestBoundWholeFile(file, path)
		if err != nil || !ok {
			t.Fatalf("%s exception did not bind live bytes: %v", path, err)
		}
	}
}

func TestRoadmapOutputSourceAuthorityExceptionsFailClosed(t *testing.T) {
	for _, path := range []string{
		roadmapLocalOutputCatalogPath,
		roadmapJSONResolutionPath,
		roadmapPublicationEffectsPath,
	} {
		raw := readRepositoryFile(t, path)
		mutated := append([]byte(nil), raw...)
		mutated[len(mutated)-2] ^= 1
		dir := t.TempDir()
		installStrictAuthorityTestFixture(t, dir)
		installRegisteredMachineArtifactsForRoot(
			t,
			dir,
			filepath.ToSlash(filepath.Dir(path)),
		)
		file := filepath.Join(dir, filepath.FromSlash(path))
		writeFile(t, dir, path, string(mutated))
		ok, err := digestBoundWholeFile(file, path)
		if err != nil {
			t.Fatalf("%s mutated exception check: %v", path, err)
		}
		if ok {
			t.Fatalf("%s mutated bytes retained exception", path)
		}

		var stdout, stderr bytes.Buffer
		exitCode := runLineLength(
			[]string{
				"--root", filepath.ToSlash(filepath.Dir(path)),
				"--max", "100", "--strict",
			},
			&stdout,
			&stderr,
			dir,
		)
		if exitCode != 1 || !strings.Contains(stderr.String(), path+":") {
			t.Fatalf(
				"%s mutated authority escaped strict validation: %d\n%s",
				path,
				exitCode,
				stderr.String(),
			)
		}
	}
}

func installRegisteredMachineArtifactsForRoot(
	t *testing.T,
	destination string,
	selectedRoot string,
) {
	t.Helper()
	repositoryRoot := releasefixture.Root(t, "authority", "roadmap", "roadmap-proof", "machine")
	authority, err := loadMachineArtifactAuthority(repositoryRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range authority.Rows() {
		if !machineArtifactWithinRoots(row.Path, []string{selectedRoot}) {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(
			repositoryRoot,
			filepath.FromSlash(row.Path),
		))
		if readErr != nil {
			t.Fatal(readErr)
		}
		writeBytes(t, destination, row.Path, raw)
	}
}

func TestTrustSuccessorCanonicalRangesAreDigestBound(t *testing.T) {
	raw := readRepositoryFile(t, trustAuthorityPath)
	expected := map[string]string{
		trustProfileMarker: trustProfileSHA,
		trustPublicMarker:  trustPublicSHA,
		trustRuntimeMarker: trustRuntimeSHA,
	}
	for marker, digest := range expected {
		matches := 0
		for _, exception := range canonicalBlockExceptions {
			if exception.Path != trustAuthorityPath || exception.Marker != marker {
				continue
			}
			matches++
			if exception.SHA256 != digest {
				t.Fatalf("%s digest = %s, want %s", marker, exception.SHA256, digest)
			}
			if _, ok := digestBoundCanonicalRange(
				raw, trustAuthorityPath, exception,
			); !ok {
				t.Fatalf("canonical range %s did not bind live bytes", marker)
			}
		}
		if matches != 1 {
			t.Fatalf("%s registrations = %d, want 1", marker, matches)
		}
	}
}

func TestTrustSuccessorExceptionsFailClosedOnPayloadMutation(t *testing.T) {
	raw := readRepositoryFile(t, trustAuthorityPath)
	mutated := bytes.Replace(
		raw,
		[]byte("public_report_scope=PUBLIC_TRUST_ONLY"),
		[]byte("public_report_scope=PUBLIC_TRUST_DRIFT"),
		1,
	)
	if bytes.Equal(raw, mutated) {
		t.Fatal("trust public mutation source was absent")
	}
	for _, exception := range canonicalBlockExceptions {
		if exception.Path == trustAuthorityPath &&
			exception.Marker == trustPublicMarker {
			if _, ok := digestBoundCanonicalRange(
				mutated, trustAuthorityPath, exception,
			); ok {
				t.Fatal("mutated trust public block retained exception")
			}
			return
		}
	}
	t.Fatal("trust public exception was absent")
}

func readRepositoryFile(t *testing.T, relative string) []byte {
	t.Helper()
	if strings.HasPrefix(relative, "docs/contracts/release/") {
		if strings.Contains(relative, "v1-roadmap-") {
			return releasefixture.File(t, "roadmap", relative)
		}
		return releasefixture.File(t, "authority", relative)
	}
	root := filepath.Clean(filepath.Join(mustWorkingDirectory(t), "../../../.."))
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
