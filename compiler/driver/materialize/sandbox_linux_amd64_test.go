package materialize

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/tsir"
)

func TestTodexSandboxAppliesKernelPolicy(t *testing.T) {
	b, err := Prepare(Options{Target: "linux-x64", Sandbox: true, Render: "none"})
	if err != nil {
		t.Fatal(err)
	}
	p := example(t)
	output := filepath.Join(t.TempDir(), "program")
	if err := b.Build(context.Background(), verified(t, p), output, ProfileOptions{}); err != nil {
		t.Fatal(err)
	}
	assertRun(t, output, "Portable Todex OK\n")

	// This compiler-internal witness attempts a harmless syscall that TSIR
	// cannot express. It proves the filter is active in the final executable.
	obj := &tobj.Object{
		Module: "sandbox_test", Target: "linux-x64",
		// mov eax, getpid; syscall; xor eax, eax; ret
		Code: []byte{0xb8, 39, 0, 0, 0, 0x0f, 0x05, 0x31, 0xc0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1, HasSignature: true, ReturnSlots: 1,
		}},
	}
	if err := coreObjectProfile(obj); err != nil {
		t.Fatal(err)
	}
	semanticMain := tsir.Program{Main: "main", Functions: []tsir.Function{
		{Name: "main", Result: tsir.I32},
	}}
	if err := b.link(output, []*tobj.Object{obj}, semanticMain); err != nil {
		t.Fatal(err)
	}
	var exit *exec.ExitError
	cmd := exec.Command(output)
	cmd.Dir = filepath.Dir(output)
	err = cmd.Run()
	if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGSYS {
		t.Fatalf("kernel did not reject the syscall: %v", err)
	}
}
