package linux_x64

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/scalarrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
)

const processHeapMmapFailureDiagnosticForTest = "tetra: process heap mmap allocation failed\n"

func TestCodegenObjectLinuxX64ProcessHeapMmapFailureIsDiagnostic(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	main := ir.IRFunc{
		Name:        "main",
		LocalSlots:  2,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 1 << 30},
			{Kind: ir.IRMakeSliceU8},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
	object, err := CodegenObjectLinuxX64WithOptions(
		[]ir.IRFunc{main},
		x64.CodegenOptions{},
	)
	if err != nil {
		t.Fatalf("CodegenObjectLinuxX64WithOptions: %v", err)
	}
	runtimeObject, err := scalarrt.BuildLinuxX64Object()
	if err != nil {
		t.Fatalf("BuildLinuxX64Object: %v", err)
	}
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{object, runtimeObject},
		"main",
	)
	if err != nil {
		t.Fatalf("LinkLinuxX64: %v", err)
	}
	path := filepath.Join(t.TempDir(), "process-heap-mmap-failure")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatalf("WriteELF64LinuxX64: %v", err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatalf("chmod: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(
		ctx,
		"sh",
		"-c",
		"ulimit -v 65536; exec \"$1\"",
		"process-heap-mmap-failure",
		path,
	)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	stdout, err := command.Output()
	if ctx.Err() != nil {
		t.Fatalf("native allocation failure timed out: %v", ctx.Err())
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
		t.Fatalf("native allocation failure = %v, want exit 2", err)
	}
	if len(stdout) != 0 {
		t.Fatalf("native allocation failure stdout = %q, want empty", stdout)
	}
	if got := stderr.String(); got != processHeapMmapFailureDiagnosticForTest {
		t.Fatalf(
			"native allocation failure stderr = %q, want %q",
			got,
			processHeapMmapFailureDiagnosticForTest,
		)
	}
}
