package driver

import (
	"path/filepath"
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestScalarRecordReplacementPreservesInitializationOrder(t *testing.T) {
	const source = `module rows

struct Sample:
    dropped: Int
    spare: Int
    chosen: Int

var seen: Int = 0

func mark(n: Int) -> Int:
    seen = seen * 10 + n
    return n

func read() -> Int:
    let row = Sample(chosen: mark(3), dropped: mark(1), spare: 90895)
    let pair = (mark(4), mark(5))
    return row.chosen + pair.0

pub func main() -> Int:
    let result = read()
    if result != 7 || seen != 1345:
        return 1
    return 0
`
	root := t.TempDir()
	entry := filepath.Join(root, "rows.tetra")
	writeTestFiles(t, root, map[string]string{"rows.tetra": source})
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			path := filepath.Join(root, "rows-"+string(level))
			opt := BuildOptions{Optimization: level, MemoryRuntimePolicy: MemoryRuntimeV2}
			if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			if output, status := runBinary(t, path); status != 0 || output != "" {
				t.Fatalf("initialization test exited %d: %q", status, output)
			}
		})
	}
}
