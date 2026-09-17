package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func canonicalAggregateReinitNestedSourceV1(prior string) string {
	source := "struct Wrapper:\n    value: Pair\n" + canonicalAggregateReinitSourceV1
	source = strings.Replace(source, "    let third:", prior+"    let third:", 1)
	return strings.Replace(source, "    return pair.first.len + pair.second.len - 24",
		"    let wrapper = Wrapper(value: pair)\n"+
			"    return wrapper.value.first.len + wrapper.value.second.len - 24", 1)
}

func TestCanonicalAggregateReinitNestedNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for name, prior := range map[string]string{
		"live": "", "partial": "    drop(pair.first)\n", "dropped": "    drop(pair)\n",
	} {
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimized=%t", name, optimized), func(t *testing.T) {
				assertCanonicalAggregateSourceNativeV1(t,
					canonicalAggregateReinitNestedSourceV1(prior), optimized)
			})
		}
	}
}

func TestCanonicalAggregateReinitNestedRejectsInvalidOwnership(t *testing.T) {
	const tail = "return wrapper.value.first.len + wrapper.value.second.len - 24"
	for name, change := range map[string]struct{ old, replacement, want string }{
		"old-alias":          {tail, "return first.len", "consumed value"},
		"retired-root-alias": {tail, "drop(wrapper)\n    return pair.first.len", "consumed value"},
		"retired-leaf-alias": {tail, "drop(wrapper)\n    return third.len", "consumed value"},
		"partial-child": {"let wrapper = Wrapper(value: pair)",
			"drop(pair.first)\n    let wrapper = Wrapper(value: pair)", "consumed value"},
		"duplicate-child": {tail,
			"let other = Wrapper(value: pair)\n    return other.value.second.len - 13", "release lifecycle"},
	} {
		t.Run(name, func(t *testing.T) {
			source := strings.Replace(canonicalAggregateReinitNestedSourceV1(""),
				change.old, change.replacement, 1)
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
				t.Fatalf("invalid forwarding emitted an executable: %v", err)
			}
		})
	}
}
