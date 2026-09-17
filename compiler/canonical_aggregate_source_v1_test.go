package compiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const canonicalAggregateSourceV1 = `
struct Pair:
    first: []u8
    second: []u8
func dispose(value: consume Pair) -> Int uses mem:
DROP
    return 3 - 3
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let pair = Pair(first: first, second: second)
    return dispose(pair)
`

func TestCanonicalAggregatePublicSourceBuildNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, drops := range []string{
		"", "    drop(value.first)", "    drop(value.second)",
		"    drop(value.first)\n    drop(value.second)",
		"    drop(value)",
	} {
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimized=%t", drops, optimized), func(t *testing.T) {
				source := strings.Replace(canonicalAggregateSourceV1, "DROP", drops, 1)
				assertCanonicalAggregateSourceNativeV1(t, source, optimized)
			})
		}
	}
}

func assertCanonicalAggregateSourceNativeV1(t *testing.T, source string, optimized bool) {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
	if err := os.WriteFile(input, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildFileWithStatsOpt(input, output, "linux-x64", BuildOptions{
		Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: optimized,
	}); err != nil {
		t.Fatal(err)
	}
	if data, err := exec.Command(output).CombinedOutput(); err != nil {
		t.Fatalf("canonical aggregate source execution: %v\n%s", err, data)
	}
}

func TestCanonicalAggregatePublicSourceShapesNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	base := strings.Replace(canonicalAggregateSourceV1, "DROP", "", 1)
	swapped := strings.Replace(base, "Pair(first: first, second: second)",
		"Pair(second: first, first: second)", 1)
	swapped = strings.Replace(swapped, "return 3 - 3", "return value.first.len - 37", 1)
	scalar := strings.Replace(base, "    second: []u8", "    code: Int\n    second: []u8", 1)
	scalar = strings.Replace(scalar, "    let pair = Pair(first: first, second: second)",
		"    let code = 17\n    let pair = Pair(first: first, code: code, second: second)", 1)
	scalar = strings.Replace(scalar, "return 3 - 3", "return value.code - 17", 1)
	literal := strings.Replace(scalar, "code: code", "code: 17", 1)
	mutable := strings.Replace(base, "let pair =", "var pair =", 1)
	forwarded := strings.Replace(base, "return dispose(pair)", "return relay(pair)", 1)
	forwarded += `
func relay(value: consume Pair) -> Int uses mem:
    return dispose(value)
`
	nested := `
struct Inner:
    first: []u8
    second: []u8
struct Pair:
    inner: Inner
    third: []u8
func dispose(value: consume Pair) -> Int uses mem:
    drop(value.inner.second)
    return value.third.len - 53
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let third: []u8 = core.make_u8(53)
    let pair = Pair(inner: Inner(first: first, second: second), third: third)
    return dispose(pair)
`
	namedNested := strings.Replace(nested,
		"    let pair = Pair(inner: Inner(first: first, second: second), third: third)",
		"    let inner = Inner(first: first, second: second)\n"+
			"    let pair = Pair(inner: inner, third: third)", 1)
	for name, source := range map[string]string{
		"swapped": swapped, "scalar": scalar, "forwarded": forwarded, "nested": nested,
		"named-nested": namedNested,
		"literal":      literal, "mutable": mutable,
	} {
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optimized=%t", name, optimized), func(t *testing.T) {
				assertCanonicalAggregateSourceNativeV1(t, source, optimized)
			})
		}
	}
}

func TestCanonicalAggregatePublicSourceRejectsIncompleteLifecycle(t *testing.T) {
	for _, form := range []string{"mixed-local", "control-flow", "short-circuit", "temporary"} {
		t.Run(form, func(t *testing.T) {
			source := strings.Replace(canonicalAggregateSourceV1, "DROP", "", 1)
			switch form {
			case "mixed-local":
				source = `
struct Pair:
    first: []u8
    second: []u8
func use(bytes: borrow []u8) -> Int uses alloc, mem:
    let second: []u8 = core.make_u8(37)
    let pair = Pair(first: bytes, second: second)
    return 0
func main() -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(19)
    return use(bytes)
`
			case "control-flow":
				source = strings.Replace(source, "    return 3 - 3",
					"    if true:\n        return 0\n    return 0", 1)
			case "short-circuit":
				source = strings.Replace(source, "    return 3 - 3",
					"    let flag = true && value.first.len > 0\n    return 0", 1)
			case "temporary":
				source = strings.Replace(source, "uses mem:", "uses alloc, mem:", 1)
				source = strings.Replace(source, "    return 3 - 3",
					"    let length = size(core.make_u8(1))\n    return 0", 1)
				source += "\nfunc size(bytes: consume []u8) -> Int uses mem:\n    return bytes.len\n"
			}
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
			if err := os.WriteFile(input, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := BuildFileWithStatsOpt(input, output, "linux-x64", BuildOptions{
				Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: true,
			})
			want := "release lifecycle"
			if form == "temporary" {
				want = "consume argument for 'size' must be a local value"
			}
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("unsupported source lifecycle lacks its expected rejection %q: %v", want, err)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("unsupported lifecycle emitted an executable: %v", err)
			}
		})
	}
}
