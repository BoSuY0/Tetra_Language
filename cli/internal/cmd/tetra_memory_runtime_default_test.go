package cmd

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/internal/strictjson"
)

func TestBuildCommandMemoryRuntimeDefaultSelectionV8(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 selection")
	}
	for _, test := range []struct {
		name, policy, route string
		flags               []string
	}{
		{name: "auto", policy: "auto", route: "v2"},
		{name: "v2", policy: "v2", route: "v2", flags: []string{"--memory-runtime-v2"}},
		{name: "global", policy: "v2", route: "v2", flags: []string{"--allocator=global"}},
		{name: "arena", policy: "legacy", route: "legacy", flags: []string{"--allocator=arena"}},
		{
			name: "legacy", policy: "legacy", route: "legacy",
			flags: []string{"--legacy-memory-runtime"},
		},
		{
			name: "false", policy: "legacy", route: "legacy",
			flags: []string{"--memory-runtime-v2=false"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
			if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 0\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			args := []string{"build", "--target=linux-x64", "--emit-memory-report"}
			args = append(args, test.flags...)
			args = append(args, "-o", output, input)
			var stdout, stderr bytes.Buffer
			code := runCLI(args, &stdout, &stderr)
			if code != 0 || stdout.String() != "Built: "+output+"\n" || stderr.Len() != 0 {
				t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
			}
			var choice compiler.MemoryRuntimeSelectionV8
			if err := strictjson.DecodeFile(
				output+".memory-runtime.json", &choice, strictjson.DefaultLimits(),
			); err != nil {
				t.Fatal(err)
			}
			if choice.RequestedPolicy != test.policy || choice.SelectedRoute != test.route ||
				choice.V2Refusal != "" {
				t.Fatalf("selection = %#v, want %s/%s", choice, test.policy, test.route)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			result, err := exec.CommandContext(
				ctx, "prlimit", "--as=1638400000", "--", output,
			).CombinedOutput()
			if err != nil || len(result) != 0 {
				t.Fatalf("native result: %v, output %q", err, result)
			}
		})
	}
}

func TestBuildCommandAllocatorRejectsNoneForHostedTarget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{
		"build", "--target=linux-x64", "--allocator=none", "-o", output, input,
	}, &stdout, &stderr)
	want := []byte("allocator none requires a freestanding build")
	if code == 0 || !bytes.Contains(stderr.Bytes(), want) {
		t.Fatalf("hosted build exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("allocator refusal published output: %v", err)
	}
}

func TestBuildCommandAllocatorProtocolRunsNative(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 allocation")
	}
	root, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(root, "examples", "cli", "core", "memory", "allocator.t4")
	output := filepath.Join(t.TempDir(), "program")
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{
		"build", "--target=linux-x64", "--allocator=global", "-o", output, input,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if result, err := exec.CommandContext(ctx, output).CombinedOutput(); err != nil {
		t.Fatalf("native result: %v, output %q", err, result)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{
		"run", "--target=linux-x64", "--allocator=global", "-o", output, input,
	}, &stdout, &stderr); code != 0 || stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("run exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
}

func TestBuildCommandMemoryRuntimeDefaultSelectionV8Conflict(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{
		"build", "--target=linux-x64", "--memory-runtime-v2", "--legacy-memory-runtime",
		"-o", output, input,
	}, &stdout, &stderr)
	want := "build --memory-runtime-v2=true conflicts with --legacy-memory-runtime\n"
	if code != 2 || stdout.Len() != 0 || stderr.String() != want {
		t.Fatalf("conflict exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("conflict published output: %v", err)
	}
}
