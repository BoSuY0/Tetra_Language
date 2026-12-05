package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// A throwing String producer after a `.copy()` String birth in one enum
// payload stages both owners in the V12 heap-sum frame. Every iteration births
// the copy; two of three also birth the producer result. All of them release.
const throwingHeapSumStringCopySourceV13 = `enum Fault:
    case failed
enum Text:
    case empty
    case pair(String, String)
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "defg".copy()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    RECEIVER
    let text: Text = Text.pair(FIRST, try make(fail))
    match text:
    case Text.pair(first, second):
        return first.len + second.len - 7
    case Text.empty:
        return 1
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let result: Int = catch step(i % 3 == 0):
        case Fault.failed:
            0
        total = total + result
        i = i + 1
    return total
`

func TestThrowingHeapSumStringCopyReleasesOnDefaultV13(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range []struct{ name, receiver, first string }{
		{"literal_receiver", "", `"abc".copy()`},
		{"local_receiver", `let base: String = "abc"`, "base.copy()"},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := strings.NewReplacer(
				"RECEIVER", row.receiver, "FIRST", row.first,
			).Replace(throwingHeapSumStringCopySourceV13)
			dir := t.TempDir()
			input := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(dir, "default")
			stats, err := compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
				compiler.BuildOptions{Jobs: 1})
			if err != nil {
				t.Fatalf("default build: %v", err)
			}
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			// 1000 copies plus 666 producer results (i % 3 != 0).
			testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, 1666)
		})
	}
}
