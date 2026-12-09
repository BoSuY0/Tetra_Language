package stdlib_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeTextArgumentsAndFlags(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the fixture uses native owned String collections and Linux argv")
	}
	path := buildOwnedIOFixture(t, "owned_text.tetra")
	run(t, path, 0, "", "--mode=", "-abvalue", "--limit", "-11", "--missing", "--",
		"--literal", "🦊", "", strings.Repeat("x", 8192))
	run(t, path, 77, "", "\xff")
}

func TestNativeOSArguments(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the fixtures use Linux x86-64 argv")
	}
	const source = `module app
import MODULE as arguments

func main() -> Int uses alloc, io, mem:
    let args = arguments.ENTRY()
    if args.len != 1 || args[0].len == 0:
        return 1
    return 0
`
	for _, row := range []struct{ name, module, entry string }{
		{"owned", "lib.core.os", "args"},
		{"compatibility", "lib.core.os.argv", "arguments"},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "app.tetra")
			code := strings.NewReplacer("MODULE", row.module, "ENTRY", row.entry).Replace(source)
			if err := os.WriteFile(input, []byte(code), 0o600); err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(dir, "args")
			opt := compiler.BuildOptions{
				Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: true,
				DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
			}
			if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			// One scratch buffer, one backing, and one owned program name.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, output, 0, 3)
		})
	}
	t.Run("legacy_bytes", func(t *testing.T) {
		input := testkit.RepoPath(t, "examples", "cli", "stdlib", "tgrep.tetra")
		output := filepath.Join(t.TempDir(), "legacy-tgrep")
		opt := compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy}
		if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt); err != nil {
			t.Fatal(err)
		}
		stdout, stderr := run(t, output, 0, "bad\xff\nother\n", "\xff")
		if stdout != "bad\xff\n" || stderr != "" {
			t.Fatalf("byte match: stdout = %q, stderr = %q", stdout, stderr)
		}
	})
}
