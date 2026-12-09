package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"tetra_language/compiler/ir/model"
	ctarget "tetra_language/compiler/target"
)

func TestAtomicIRTargetInfoUsesX32PointerWidth(t *testing.T) {
	t.Parallel()
	tgt, err := ctarget.Parse("linux-x32")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}
	info, ok := atomicIRTargetInfo(ir.IRAtomicLoadPtr, tgt)
	if !ok {
		t.Fatalf("IRAtomicLoadPtr was not classified as a target atomic")
	}
	if info.widthBits != tgt.PointerWidthBits {
		t.Fatalf(
			"x32 pointer atomic width = %d, want pointer width %d",
			info.widthBits,
			tgt.PointerWidthBits,
		)
	}
	if info.widthBits == tgt.RegisterWidthBits {
		t.Fatalf(
			"x32 pointer atomic width followed register width %d instead of pointer width",
			tgt.RegisterWidthBits,
		)
	}
}

func TestX86RejectsI64AtomicWidthBeforeObject(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "atomic_i64_x86.tetra")
	outPath := filepath.Join(tmp, "atomic_i64_x86.tobj")
	if err := os.WriteFile(srcPath, []byte(`
func atomic_i64_probe() -> Int
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = core.__alloc_bytes_internal(8)
        let loaded: i64 = core.atomic_load_i64_acquire(p, mem)
        return 0
    return 0
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	// linux-x86 lowers the hidden Memory domain again: a mem effect alone needs
	// no physical adapter, and CallABI v3 only ever owed one for owner tokens.
	// What still refuses this source is the i386 atomic width itself, which is
	// the honest reason. Pinning the CallABI v3 message here hid a real 32-bit
	// property behind an unrelated one.
	_, err := BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x86",
		BuildOptions{Emit: EmitLibrary, Jobs: 1},
	)
	if err == nil {
		t.Fatalf("expected linux-x86 64-bit atomic width diagnostic")
	}
	want := "linux-x86 unsupported atomic width 64 bits (max=32)"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want substring %q", err, want)
	}
	if _, statErr := os.Stat(outPath); !os.IsNotExist(statErr) {
		t.Fatalf("x86 i64 atomic rejection wrote object %s, stat error = %v", outPath, statErr)
	}
}
