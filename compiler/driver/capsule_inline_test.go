package driver

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestCapsuleInliningKeepsWideValuesAndTracksCalleeChanges(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"app.tetra": `module app
import mathops

var input: Int = 1

func main() -> Int:
    return mathops.offset((input as u64) << 40) as Int
`})
	entry, output := filepath.Join(root, "app.tetra"), filepath.Join(root, "app")
	for _, offset := range []int{41, 43} {
		writeTestFiles(t, root, map[string]string{"mathops.tetra": fmt.Sprintf(`module mathops

pub func offset(value: u64) -> u64:
    return (value >> 40) + %du64
`, offset)})
		opt := BuildOptions{Optimization: optlevel.O3}
		stats, err := BuildFileWithStatsOpt(entry, output, "linux-x64", opt)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(stats.CompiledModules, "mathops") {
			t.Error("the cross-module call kept a separate callee object")
		}
		if text, status := runBinary(t, output); status != offset+1 || text != "" {
			t.Fatalf("build with offset %d exited %d: %s", offset, status, text)
		}
	}
}
