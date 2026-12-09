package entryledger_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
)

func TestInternalReparseDoesNotRecordPublicParseFile(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 build")
	}
	dir := t.TempDir()
	input, output, ledger := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program"),
		filepath.Join(dir, "ledger")
	source := []byte(`func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
    return 0
`)
	if err := os.WriteFile(input, source, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
		compiler.BuildOptions{Jobs: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.ParseFile(source, input); err != nil {
		t.Fatal(err)
	}
	var builds, publicParses int
	for _, entry := range readLedgerEntries(t, ledger) {
		switch entry.Entry {
		case "BuildFileWithStatsOpt":
			builds++
		case "ParseFile":
			publicParses++
			if !entry.Unrecordable {
				t.Fatal("a direct public parse must be unrecordable")
			}
		default:
			t.Fatalf("unexpected compiler entry %q", entry.Entry)
		}
	}
	if builds != 1 || publicParses != 1 {
		t.Fatalf("builds = %d, direct parses = %d; want one of each", builds, publicParses)
	}
}
