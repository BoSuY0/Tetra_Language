package compiler

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	ctarget "tetra_language/compiler/target"
)

func TestRuntimeObjectOverrideRejectsTrustedOnlyDynamicImportRelocation(t *testing.T) {
	t.Parallel()
	tgt, ok := ctarget.Host()
	if !ok || runtime.GOARCH != "amd64" {
		t.Skipf("unsupported host: %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	tmp := t.TempDir()
	runtimePath := filepath.Join(tmp, "untrusted-runtime.tobj")
	if err := writeCompilerTestObjectV8(runtimePath, &Object{
		Target: tgt.Triple,
		Module: "__untrusted_runtime",
		Code:   []byte{0, 0, 0, 0},
		Relocs: []Reloc{{
			At:   0,
			Kind: tobj.RelocImportCallRel32,
			Name: "libc.so.6:write",
		}},
	}); err != nil {
		t.Fatalf("WriteObject: %v", err)
	}
	sourcePath := filepath.Join(tmp, "main.tetra")
	if err := os.WriteFile(sourcePath, []byte(`
func main() -> Int
uses capability, io:
    unsafe:
        let cap: cap.io = core.cap_io()
        if core.fs_exists("README.md", cap):
            return 0
    return 1
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := BuildFileWithStatsOpt(
		sourcePath,
		filepath.Join(tmp, "app"+tgt.ExeExt),
		tgt.Triple,
		BuildOptions{RuntimeObjectPath: runtimePath},
	)
	if err == nil || !strings.Contains(err.Error(), "dynamic import relocations are trusted-runtime-only") {
		t.Fatalf("runtime object dynamic import error = %v", err)
	}
}
