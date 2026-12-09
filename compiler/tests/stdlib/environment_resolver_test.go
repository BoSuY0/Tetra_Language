package stdlib_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeEnvironmentResolver(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the fixture uses the Linux x86-64 DNS and socket ABI")
	}
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("system C linker is required")
	}
	entry := testkit.RepoPath(t, "examples", "cli", "stdlib", "environment_resolver.tetra")
	output := filepath.Join(t.TempDir(), "environment")
	options := compiler.BuildOptions{Jobs: 1, Linker: "cc", ReleaseOptimize: true}
	if _, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, output)
	cmd.Env = append(os.Environ(), "TETRA_ENV_RESOLVER_FIXTURE=first")
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native environment and IPv6 resolution: %v\n%s", err, log)
	}
}
