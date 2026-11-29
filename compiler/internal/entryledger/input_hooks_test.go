package entryledger_test

import (
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/buildlink"
	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/entryledger"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ramcontract"
)

func TestBuildInputReadHooks(t *testing.T) {
	for _, test := range []struct {
		name string
		read func(string)
	}{
		{"link object", func(path string) {
			_, _ = buildlink.ReadLinkObjects([]string{path}, "linux-x64")
		}},
		{"object", func(path string) { _, _ = tobj.ReadObject(path) }},
		{"RAM contract", func(path string) { _, _ = ramcontract.ReadContractFile(path) }},
		{"native manifest", func(path string) {
			_, _ = buildnative.LoadTrustedNativeBundle(path, "linux-x64")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, ledger := filepath.Join(dir, "input"), filepath.Join(dir, "ledger")
			raw := []byte("invalid content, but an input nonetheless")
			if err := os.WriteFile(input, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
			build := entryledger.BeginBuild(input, filepath.Join(dir, "out"), "linux-x64",
				buildapi.BuildOptions{}, false)
			test.read(input)
			build.Finish(nil, nil)
			entries := readLedgerEntries(t, ledger)
			if len(entries) != 1 {
				t.Fatalf("entries = %d, want 1", len(entries))
			}
			for _, file := range entries[0].Build.Files {
				if file.Class == "captured" && file.Path == input &&
					file.Digest == entryledger.Digest(raw) && string(file.Bytes) == string(raw) {
					return
				}
			}
			t.Fatalf("%s read was not captured", test.name)
		})
	}
}
