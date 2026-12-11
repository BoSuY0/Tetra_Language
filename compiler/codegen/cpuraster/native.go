package cpuraster

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"

	ir "tetra_language/compiler/ir/renderir"
)

// Materializer produces a native object using a local C compiler.
// Compiler defaults to cc. Set it to a compiler path to select a toolchain.
type Materializer struct {
	Compiler string
}

var _ ir.Materializer = Materializer{}

func (m Materializer) Materialize(k ir.Kernel) ([]byte, error) {
	return m.Compile(context.Background(), k)
}

func (m Materializer) Compile(ctx context.Context, k ir.Kernel) ([]byte, error) {
	src, err := Emit(k)
	if err != nil {
		return nil, err
	}
	compiler := m.Compiler
	if compiler == "" {
		compiler = "cc"
	}
	f, err := os.CreateTemp("", "tetra-shader-*.o")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	defer os.Remove(path)
	if err := f.Close(); err != nil {
		return nil, err
	}
	args := []string{"-std=c11", "-O2", "-ffp-contract=off", "-x", "c", "-c", "-", "-o", path}
	cmd := exec.CommandContext(ctx, compiler, args...)
	cmd.Stdin = bytes.NewReader(src)
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("compiling native shader %q: %w: %s", k.Name, err, output)
	}
	object, err := os.ReadFile(path)
	if err == nil && len(object) == 0 {
		return nil, fmt.Errorf("compiling native shader %q: compiler produced an empty object", k.Name)
	}
	return object, err
}
