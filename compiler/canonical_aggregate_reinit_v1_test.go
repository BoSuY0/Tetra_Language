package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const canonicalAggregateReinitSourceV1 = `
struct Pair:
    first: []u8
    second: []u8
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    var pair = Pair(first: first, second: second)
    let third: []u8 = core.make_u8(11)
    let fourth: []u8 = core.make_u8(13)
    pair = Pair(first: third, second: fourth)
    return pair.first.len + pair.second.len - 24
`

func TestCanonicalAggregateReinitRetiresPreviousAliases(t *testing.T) {
	source := strings.Replace(canonicalAggregateReinitSourceV1,
		"return pair.first.len + pair.second.len - 24", "return first.len", 1)
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
	if err := os.WriteFile(input, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := BuildFileWithStatsOpt(input, output, "linux-x64", BuildOptions{
		Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: true,
	})
	if err == nil || !strings.Contains(err.Error(), "consumed value") {
		t.Fatalf("overwrite retained previous allocation alias: %v", err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("invalid overwrite emitted an executable: %v", err)
	}
}

func TestCanonicalAggregateReinitNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for name, prior := range map[string]string{
		"live": "", "partial": "    drop(pair.first)\n", "dropped": "    drop(pair)\n",
	} {
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimized=%t", name, optimized), func(t *testing.T) {
				source := strings.Replace(canonicalAggregateReinitSourceV1,
					"    let third:", prior+"    let third:", 1)
				assertCanonicalAggregateSourceNativeV1(t, source, optimized)
			})
		}
	}
}

func TestCanonicalAggregateReinitRejectsInvalidLifetime(t *testing.T) {
	for name, change := range map[string]struct{ old, replacement, want string }{
		"overlap": {"first: third, second: fourth",
			"first: first, second: fourth", "aliases previous allocation"},
		"partial-old-alias": {"    let third:", "    drop(pair.first)\n    let third:", "consumed value"},
		"dropped-old-alias": {"    let third:", "    drop(pair)\n    let third:", "consumed value"},
		"replacement-double-drop": {"return pair.first.len + pair.second.len - 24",
			"drop(pair.first)\n    drop(pair.first)\n    return 0", "consumed value"},
		"replacement-partial-whole-drop": {"return pair.first.len + pair.second.len - 24",
			"drop(pair.first)\n    drop(pair)\n    return 0", "consumed value"},
		"rebound-partial-escape": {"return pair.first.len + pair.second.len - 24",
			"drop(pair.first)\n    return dispose(pair)", "consumed value"},
		"second-generation-alias": {"return pair.first.len + pair.second.len - 24",
			"let fifth: []u8 = core.make_u8(5)\n    let sixth: []u8 = core.make_u8(7)\n" +
				"    pair = Pair(first: fifth, second: sixth)\n    return third.len", "consumed value"},
	} {
		t.Run(name, func(t *testing.T) {
			source := strings.Replace(canonicalAggregateReinitSourceV1, change.old, change.replacement, 1)
			if name == "rebound-partial-escape" {
				source = strings.Replace(source, "func main()",
					"func dispose(value: consume Pair) -> Int uses mem:\n    return 0\nfunc main()", 1)
			}
			if strings.HasSuffix(name, "old-alias") {
				source = strings.Replace(source, "return pair.first.len + pair.second.len - 24",
					"return second.len", 1)
			}
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
			if err := os.WriteFile(input, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := BuildFileWithStatsOpt(input, output, "linux-x64", BuildOptions{
				Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: true,
			})
			if err == nil || !strings.Contains(err.Error(), change.want) {
				t.Fatalf("expected %q, got %v", change.want, err)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("invalid overwrite emitted executable: %v", err)
			}
		})
	}
}
