package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func canonicalAggregateReinitConsumeSourceV1(prior string) string {
	source := strings.Replace(canonicalAggregateReinitSourceV1, "func main()",
		"func dispose(value: consume Pair) -> Int uses mem:\n"+
			"    return value.first.len + value.second.len\nfunc main()", 1)
	source = strings.Replace(source, "    let third:", prior+"    let third:", 1)
	return strings.Replace(source, "return pair.first.len + pair.second.len - 24",
		"return dispose(pair) - 24", 1)
}

func TestCanonicalAggregateReinitConsumeNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for name, prior := range map[string]string{
		"live": "", "partial": "    drop(pair.first)\n", "dropped": "    drop(pair)\n",
		"consumed": "    let before: Int = dispose(pair)\n",
	} {
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimized=%t", name, optimized), func(t *testing.T) {
				assertCanonicalAggregateSourceNativeV1(t,
					canonicalAggregateReinitConsumeSourceV1(prior), optimized)
			})
		}
	}
}

func TestCanonicalAggregateReinitConsumeRejectsRetiredOrPartialGeneration(t *testing.T) {
	for name, change := range map[string]struct{ prior, tail, want string }{
		"partial-before-reinit": {"    drop(pair.first)\n    let before: Int = dispose(pair)\n",
			"return dispose(pair) - 24", "consumed value"},
		"old-alias": {"    let before: Int = dispose(pair)\n", "return first.len", "consumed value"},
		"new-alias": {"", "let after: Int = dispose(pair)\n    return third.len", "consumed value"},
		"new-root": {"", "let after: Int = dispose(pair)\n    return pair.first.len",
			"consumed value"},
		"double-consume": {"", "let after: Int = dispose(pair)\n    return dispose(pair)",
			"consumed value"},
	} {
		t.Run(name, func(t *testing.T) {
			source := strings.Replace(canonicalAggregateReinitConsumeSourceV1(change.prior),
				"return dispose(pair) - 24", change.tail, 1)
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
				t.Fatalf("invalid generation emitted an executable: %v", err)
			}
		})
	}
}
