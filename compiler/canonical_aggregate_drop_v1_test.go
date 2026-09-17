package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanonicalAggregateWholeDropOwnershipBoundary(t *testing.T) {
	const base = `
struct Pair:
    first: []u8
    second: []u8
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let pair = Pair(first: first, second: second)
    drop(pair)
    return 0
`
	for _, mode := range []string{
		"source-alias", "field", "duplicate", "partial", "shared", "borrowed", "legacy", "mem",
	} {
		t.Run(mode, func(t *testing.T) {
			source, canonical := base, true
			want := "cannot use consumed value"
			switch mode {
			case "source-alias":
				source = strings.Replace(source, "    return 0", "    return first.len", 1)
			case "field":
				source = strings.Replace(source, "    return 0", "    return pair.first.len", 1)
			case "duplicate":
				source = strings.Replace(source, "    return 0", "    drop(pair)\n    return 0", 1)
			case "partial":
				source = strings.Replace(source, "    drop(pair)",
					"    drop(pair.first)\n    drop(pair)", 1)
			case "shared":
				source = strings.Replace(source, "second: second", "second: first", 1)
				want = "aggregate drop requires owned allocation authority"
			case "borrowed":
				source += "\nfunc bad(pair: borrow Pair) -> Int uses mem:\n    drop(pair)\n    return 0\n"
				want = "aggregate drop requires owned allocation authority"
			case "legacy":
				canonical, want = false, "ACTV1098"
			case "mem":
				source = strings.Replace(source, "uses alloc, mem", "uses alloc", 1)
				want = "effect 'mem'"
			}
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
			if err := os.WriteFile(input, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := BuildFileWithStatsOpt(input, output, "linux-x64", BuildOptions{
				Jobs: 1, MemoryRuntimeV2: canonical, ReleaseOptimize: true,
			})
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("%s lacks expected ownership rejection %q: %v", mode, want, err)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("invalid drop emitted an executable: %v", err)
			}
		})
	}
}
