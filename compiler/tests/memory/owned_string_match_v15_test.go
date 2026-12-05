package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
)

// A String-valued match expression whose arms each birth a String is admitted
// by the v2 checker since V16, so auto selects v2 for it.
const ownedStringMatchSourceV15 = `enum Kind:
    case short
    case long
func step(i: Int) -> Int uses alloc, mem:
    var kind: Kind = Kind.short
    if i % 2 == 0:
        kind = Kind.long
    let text: String = match kind:
    case Kind.short:
        "ab".copy()
    case Kind.long:
        "abcd".copy()
    if i % 2 == 0:
        return text.len - 4
    return text.len - 2
func main() -> Int uses alloc, mem:
    return step(0) + step(1)
`

func TestOwnedStringMatchSelectsV2V15(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native route evidence requires linux-x64")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, []byte(ownedStringMatchSourceV15), 0o600); err != nil {
		t.Fatal(err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, "auto"),
		"linux-x64", compiler.BuildOptions{Jobs: 1})
	if err != nil {
		t.Fatalf("auto build: %v", err)
	}
	if stats.MemoryRuntimeSelection == nil ||
		stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("auto selection = %+v", stats.MemoryRuntimeSelection)
	}
	_, err = compiler.BuildFileWithStatsOpt(input, filepath.Join(dir, "v2"), "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
	if err != nil {
		t.Fatalf("explicit v2 refused the String match expression: %v", err)
	}
}
