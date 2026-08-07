package freeze

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/runner"
)

func TestGenerationCommitmentVector(t *testing.T) {
	t.Parallel()
	got, err := GenerationCommitment(strings.Repeat("11", 32), strings.Repeat("22", 32), strings.Repeat("33", 32), strings.Repeat("44", 32))
	if err != nil {
		t.Fatal(err)
	}
	if want := "05ea6fdb284fddaaa65244a90405de03c7d44861f475000c55e5d1a8cf1221c2"; got != want {
		t.Fatalf("commitment = %s, want %s", got, want)
	}
}

func TestProvenanceRootsDetectMutation(t *testing.T) {
	t.Parallel()
	ledger, err := finalizeLedger(SourceDigestLedgerV1{
		Schema: ledgerSchema, SourceCommit: strings.Repeat("1", 40),
		AuthorityManifestSHA256: strings.Repeat("2", 64), OrderedEntryCount: 1,
		Entries: []SourceDigestRowV1{{Path: "source.go", Kind: "FILE", DigestRule: "SHA256_BYTES", BytesU64: "1", SHA256: strings.Repeat("3", 64)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mutated := ledger
	mutated.Entries[0].BytesU64 = "2"
	mutated, err = finalizeLedger(mutated)
	if err != nil {
		t.Fatal(err)
	}
	if mutated.LedgerRootSHA256 == ledger.LedgerRootSHA256 {
		t.Fatal("ledger mutation preserved the provenance root")
	}
}

func TestCapsuleProvenanceRejectsIncompleteClosure(t *testing.T) {
	t.Parallel()
	digest := strings.Repeat("1", 64)
	ca := CapsuleObjectV1{ObjectID: "ca", ObjectKind: "CA_BUNDLE", Path: "ca.pem", BytesU64: "1", SHA256: digest}
	objects := []CapsuleObjectV1{ca}
	executables := make([]runner.ExecutableBindingV1, 8)
	for index := range executables {
		id := "exec-" + string(rune('a'+index))
		objects = append(objects, CapsuleObjectV1{ObjectID: id, ObjectKind: "EXECUTABLE", Path: "bin/" + id, BytesU64: "1", SHA256: digest})
		executables[index] = runner.ExecutableBindingV1{
			ExecutableID: id, TargetOS: "linux", TargetArch: "x86_64", ObjectSHA256: digest,
			SourceTreeSHA256: digest, BuildRecipeSHA256: digest, Format: "ELF_STATIC",
			DependencyObjectIDs: []string{}, SubprocessExecutableIDs: []string{},
			ConfigurationObjectIDs: []string{}, CABundleObjectID: "ca", CapsuleTreeSHA256: digest,
			ProducerReceiptSHA256: digest,
		}
	}
	capsule := ToolCapsuleV1{Schema: capsuleSchema, Target: "linux-x64", TreeSHA256: digest, Objects: objects, Executables: executables, DynamicDependencySetSHA256: dynamicDependencyDigest(objects), CABundleSHA256: digest, ProducerReceiptSHA256: digest}
	if err := validateToolCapsule(capsule); err != nil {
		t.Fatalf("valid capsule rejected: %v", err)
	}
	capsule.Executables[0].SubprocessExecutableIDs = nil
	if err := validateToolCapsule(capsule); err == nil {
		t.Fatal("null subprocess closure was accepted instead of a canonical empty array")
	}
	capsule.Executables[0].SubprocessExecutableIDs = []string{}
	capsule.Executables[0].DependencyObjectIDs = []string{"ambient-library"}
	if err := validateToolCapsule(capsule); err == nil {
		t.Fatal("missing dependency closure was accepted")
	}
}

func TestTreeV2RejectsSymlinksAndBindsExecutableMode(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "tool")
	if err := os.WriteFile(path, []byte("tool\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plain, _, err := digestTreeV2(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	executable, _, err := digestTreeV2(root)
	if err != nil {
		t.Fatal(err)
	}
	if plain == executable {
		t.Fatal("executable mode class did not affect TREE_V2")
	}
	if err := os.Symlink("tool", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := digestTreeV2(root); err == nil {
		t.Fatal("symlinked capsule entry was accepted")
	}
}

func TestCapsulePythonClosureIsEngineSpecificAndClosed(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"_hashlib.cpython-314-x86_64-linux-gnu.so", "_json.cpython-314-x86_64-linux-gnu.so", "_sha2.cpython-314-x86_64-linux-gnu.so", "zlib.cpython-314-x86_64-linux-gnu.so"} {
		if !selectedPythonExtension(name) {
			t.Fatalf("required engine extension %s was omitted", name)
		}
	}
	if selectedPythonExtension("_tkinter.cpython-314-x86_64-linux-gnu.so") {
		t.Fatal("unreachable tkinter dependency entered the engine capsule")
	}
}

func writeCanonicalFreezeTestFile(t *testing.T, path string, value any) {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err = canonical.Canonicalize(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(encoded, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}
