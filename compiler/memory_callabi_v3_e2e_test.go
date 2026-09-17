package compiler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/internal/buildplan"
)

func TestLinuxX64InheritedMemoryCallABIV3BuildsAndRuns(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "memory_binding.tetra")
	outputPath := filepath.Join(dir, "memory_binding")
	source := []byte(`
func child(value: Int) -> Int uses mem:
    return value + 1

func main() -> Int uses mem:
    let result: Int = child(36)
    return result - 37
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildFileWithStatsOpt(sourcePath, outputPath, "linux-x64", BuildOptions{
		Jobs: 1, MemoryRuntimeV2: true, InheritedMemoryCallABIV3: true,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if output, err := exec.CommandContext(ctx, outputPath).CombinedOutput(); err != nil {
		t.Fatalf("native inherited memory CallABI v3: %v\n%s", err, output)
	}
}

func TestInheritedMemoryCallABIV3BuildTagIsDistinct(t *testing.T) {
	v2 := BuildOptions{MemoryRuntimeV2: true}
	v3 := v2
	v3.InheritedMemoryCallABIV3 = true
	base := buildplan.BuildTagFromOptions(v2, nil)
	experimental := buildplan.BuildTagFromOptions(v3, nil)
	const tag = "linux-x64-inherited-memory-call-abi-v3"
	if experimental == base || strings.Contains(base, tag) || !strings.Contains(experimental, tag) {
		t.Fatalf("memory ABI cache tags: default=%q experimental=%q", base, experimental)
	}
}

func TestInheritedMemoryCallABIV3RequiresMemoryRuntimeV2(t *testing.T) {
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "main.tetra")
	source := []byte("func main() -> Int:\n    return 0\n")
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := BuildFileWithStatsOpt(sourcePath, filepath.Join(dir, "main"), "linux-x64",
		BuildOptions{Jobs: 1, InheritedMemoryCallABIV3: true})
	if err == nil || !strings.Contains(err.Error(), "requires memory runtime v2") {
		t.Fatalf("v3 without memory runtime: %v", err)
	}
}

func TestLinuxX64InheritedMemoryCallABIV3AllocatesAndCleansUp(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		body   string
		result string
	}{
		{
			name: "explicit-drop",
			body: `
    let bytes: []u8 = make_u8(size)
    let result: Int = bytes.len
    drop(bytes)
    return result
`,
			result: "child(17, false) + child(4097, false) + child(32769, false) - 36883",
		},
		{
			name: "branch-return-cleanup",
			body: `
    let bytes: []u8 = make_u8(size)
    if early:
        return bytes.len
    return bytes.len + 1
`,
			result: "child(17, true) + child(4097, false) + child(32769, true) - 36884",
		},
		{
			name: "empty-allocation",
			body: `
    let bytes: []u8 = make_u8(size)
    return bytes.len
`,
			result: "child(0, false)",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "main.tetra")
			outputPath := filepath.Join(dir, "main")
			source := "func child(size: Int, early: Bool) -> Int uses alloc, mem:\n" +
				test.body + "\nfunc main() -> Int uses alloc, mem:\n    return " +
				test.result + "\n"
			if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := BuildFileWithStatsOpt(sourcePath, outputPath, "linux-x64", BuildOptions{
				Jobs: 1, MemoryRuntimeV2: true, InheritedMemoryCallABIV3: true,
			})
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if output, err := exec.CommandContext(ctx, outputPath).CombinedOutput(); err != nil {
				t.Fatalf("native inherited allocation: %v\n%s", err, output)
			}
		})
	}
}

func TestLinuxX64EarlyReturnCleanupAcrossMemoryABIs(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, abi := range []string{"default-v2", "inherited-v3"} {
		for _, elem := range []string{"u8", "u16", "i32", "bool"} {
			t.Run(abi+"/"+elem, func(t *testing.T) {
				dir := t.TempDir()
				sourcePath := filepath.Join(dir, "main.tetra")
				outputPath := filepath.Join(dir, "main")
				source := strings.ReplaceAll(`
func child(size: Int, early: Bool) -> Int uses alloc, mem:
    let bytes: []ELEMENT = core.make_ELEMENT(size)
    if early:
        return 1 + (bytes.len - 2)
    return bytes.len + 1

func main() -> Int uses alloc, mem:
    return child(17, true) + child(4097, false) + child(32769, true) - 36882
`, "ELEMENT", elem)
				if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
				_, err := BuildFileWithStatsOpt(sourcePath, outputPath, "linux-x64", BuildOptions{
					Jobs: 1, MemoryRuntimeV2: true, InheritedMemoryCallABIV3: abi == "inherited-v3",
				})
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if output, err := exec.CommandContext(ctx, outputPath).CombinedOutput(); err != nil {
					t.Fatalf("native early-return cleanup: %v\n%s", err, output)
				}
			})
		}
	}
}
