//go:build linux && amd64

package memrt

import (
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
)

// Shared native-test linker used by the maintenance and remote-route tests.
func linkMemoryRuntimeObjectsForTest(
	t *testing.T,
	name string,
	objects ...*tobj.Object,
) string {
	t.Helper()
	prepareMemoryRuntimeObjectsV8ForTest(t, objects...)
	image, err := linker.LinkLinuxX64(objects, "main")
	if err != nil {
		t.Fatalf("LinkLinuxX64: %v", err)
	}
	path := filepath.Join(t.TempDir(), "memrt-concurrent-"+name)
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatalf("WriteELF64LinuxX64: %v", err)
	}
	return path
}
