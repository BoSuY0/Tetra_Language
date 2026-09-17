package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAggregateFieldReinitLegacyRequiresCompleteNativeLifecycle(t *testing.T) {
	source := strings.Replace(canonicalAggregateReinitSourceV1,
		"pair = Pair(first: third, second: fourth)", "pair.first = third", 1)
	source = strings.Replace(source, "pair.second.len - 24", "pair.second.len - 48", 1)
	for _, canonical := range []bool{false} {
		t.Run(fmt.Sprintf("canonical=%t", canonical), func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
			if err := os.WriteFile(input, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := BuildFileWithStatsOpt(input, output, "linux-x64", BuildOptions{
				Jobs: 1, MemoryRuntimeV2: canonical, ReleaseOptimize: true,
			})
			want := "ACTV1098"
			if canonical {
				want = "release lifecycle"
			}
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("field assignment lacks the expected native proof boundary %q: %v", want, err)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("unproved field assignment emitted an executable: %v", err)
			}
		})
	}
}

func TestCanonicalAggregateFieldPendingNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := strings.Replace(canonicalAggregateReinitSourceV1,
		"pair = Pair(first: third, second: fourth)", "pair.first = third", 1)
	source = strings.Replace(source, "pair.second.len - 24", "pair.second.len - 48", 1)
	for _, optimized := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimized), func(t *testing.T) {
			assertCanonicalAggregateSourceNativeV1(t, source, optimized)
		})
	}
}

func TestCanonicalAggregateFieldClaimedStateRemainsFenced(t *testing.T) {
	for name, prior := range map[string]string{
		"whole": "    drop(pair)\n",
	} {
		t.Run(name, func(t *testing.T) {
			source := strings.Replace(canonicalAggregateReinitSourceV1,
				"pair = Pair(first: third, second: fourth)", "pair.first = third", 1)
			source = strings.Replace(source, "    let third:", prior+"    let third:", 1)
			source = strings.Replace(source, "return pair.first.len + pair.second.len - 24",
				"return pair.first.len - 11", 1)
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
			if err := os.WriteFile(input, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := BuildFileWithStatsOpt(input, output, "linux-x64", BuildOptions{
				Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: true,
			})
			if err == nil || !strings.Contains(err.Error(), "release lifecycle") {
				t.Fatalf("claimed field state lacks its proof boundary: %v", err)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("unproved field state emitted an executable: %v", err)
			}
		})
	}
}

func TestCanonicalAggregateFieldRestoreNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := strings.Replace(canonicalAggregateReinitSourceV1,
		"pair = Pair(first: third, second: fourth)", "drop(pair.first)\n    pair.first = third", 1)
	source = strings.Replace(source, "pair.second.len - 24", "pair.second.len - 48", 1)
	for _, optimized := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimized), func(t *testing.T) {
			assertCanonicalAggregateSourceNativeV1(t, source, optimized)
		})
	}
}

func TestCanonicalAggregateFieldsRestoreNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := strings.Replace(canonicalAggregateReinitSourceV1,
		"pair = Pair(first: third, second: fourth)",
		"drop(pair.first)\n    drop(pair.second)\n    pair.first = third\n"+
			"    let observed: Int = pair.first.len\n    pair.second = fourth", 1)
	source = strings.Replace(source, "pair.second.len - 24", "pair.second.len + observed - 35", 1)
	for _, optimized := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimized), func(t *testing.T) {
			assertCanonicalAggregateSourceNativeV1(t, source, optimized)
		})
	}
}

func TestCanonicalAggregateStageCleanupNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := strings.Replace(canonicalAggregateReinitSourceV1,
		"pair = Pair(first: third, second: fourth)", "pair.first = third", 1)
	source = strings.Replace(source, "    let third:",
		"    drop(pair.first)\n    drop(pair.second)\n    let third:", 1)
	source = strings.Replace(source, "return pair.first.len + pair.second.len - 24",
		"return pair.first.len + fourth.len - 24", 1)
	for _, optimized := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimized), func(t *testing.T) {
			assertCanonicalAggregateSourceNativeV1(t, source, optimized)
		})
	}
}

func TestCanonicalAggregateStageDropNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for name, ending := range map[string]string{
		"cleanup": "return fourth.len - 13",
		"restore": "let fifth: []u8 = core.make_u8(2)\n    pair.first = fifth\n" +
			"    pair.second = fourth\n    return pair.first.len + pair.second.len - 15",
	} {
		source := strings.Replace(canonicalAggregateReinitSourceV1,
			"pair = Pair(first: third, second: fourth)",
			"drop(pair.first)\n    drop(pair.second)\n    pair.first = third\n    drop(pair.first)", 1)
		source = strings.Replace(source, "return pair.first.len + pair.second.len - 24", ending, 1)
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimized=%t", name, optimized), func(t *testing.T) {
				assertCanonicalAggregateSourceNativeV1(t, source, optimized)
			})
		}
	}
}
