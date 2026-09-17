package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCanonicalAggregateLocalCleanupNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := `
struct Pair:
    first: []u8
    second: []u8
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let pair = Pair(first: first, second: second)
    return pair.first.len + pair.second.len - 56
`
	nested := "struct Wrapper:\n    value: Pair\n" + source
	nested = strings.Replace(nested, "    return pair.first.len + pair.second.len - 56",
		"    let wrapper = Wrapper(value: pair)\n"+
			"    return wrapper.value.first.len + wrapper.value.second.len - 56", 1)
	multiple := strings.Replace(source, "    return pair.first.len + pair.second.len - 56",
		"    let third: []u8 = core.make_u8(11)\n"+
			"    let fourth: []u8 = core.make_u8(13)\n"+
			"    let other = Pair(first: third, second: fourth)\n"+
			"    return pair.first.len + other.second.len - 32", 1)
	sibling := strings.Replace(source, "    return pair.first.len + pair.second.len - 56",
		"    let tail: []u8 = core.make_u8(7)\n    return pair.first.len + tail.len - 26", 1)
	cases := map[string]string{
		"simple": source, "nested": nested, "multiple": multiple, "sibling": sibling,
	}
	for name, body := range map[string]string{
		"drop-first":   "    drop(pair.first)\n    return pair.second.len - 37",
		"drop-second":  "    drop(pair.second)\n    return pair.first.len - 19",
		"drop-both":    "    drop(pair.first)\n    drop(pair.second)\n    return 0",
		"drop-reverse": "    drop(pair.second)\n    drop(pair.first)\n    return 0",
		"drop-whole":   "    drop(pair)\n    return 0",
	} {
		cases[name] = strings.Replace(source,
			"    return pair.first.len + pair.second.len - 56", body, 1)
	}
	for name, source := range cases {
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimized=%t", name, optimized), func(t *testing.T) {
				assertCanonicalAggregateSourceNativeV1(t, source, optimized)
			})
		}
	}
}

func TestCanonicalAggregateLocalPartialDropRejectsUseAfterDrop(t *testing.T) {
	for name, body := range map[string]string{
		"field":        "    return pair.first.len",
		"source-alias": "    return first.len",
		"duplicate":    "    drop(pair.first)\n    return 0",
		"escape":       "    return dispose(pair)",
	} {
		t.Run(name, func(t *testing.T) {
			source := `
struct Pair:
    first: []u8
    second: []u8
func dispose(value: consume Pair) -> Int uses mem:
    return 0
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let pair = Pair(first: first, second: second)
    drop(pair.first)
` + body + "\n"
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
			if err := os.WriteFile(input, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := BuildFileWithStatsOpt(input, output, "linux-x64", BuildOptions{
				Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: true,
			})
			want := "cannot use consumed value 'first'"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("dropped allocation lacks expected rejection %q: %v", want, err)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("invalid ownership emitted an executable: %v", err)
			}
		})
	}
}
