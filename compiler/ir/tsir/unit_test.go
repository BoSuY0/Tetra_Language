package tsir

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/frontend/module"
)

func TestTodexStudioBindings(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(root, "examples/apps/tetra_studio")
	raw, err := os.ReadFile(filepath.Join(app, "tetra_studio.tdx"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"func main(", "tetra_surface_linux", "lib.platform.linux", root} {
		if bytes.Contains(b.payload, []byte(s)) {
			t.Fatalf("nonportable payload contains %q", s)
		}
	}
	w, err := module.LoadWorldOpt(filepath.Join(app, "main.t4"), module.LoadOptions{
		Root: app, DependencyRoots: []module.ModuleRoot{
			{Root: filepath.Join(root, "packages/tetra-surface")},
			{Root: filepath.Join(root, "packages/tetra-ui")}, {Root: root},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := SurfaceProgram(w, IO|Surface|SurfaceLibrary)
	if err != nil {
		t.Fatal(err)
	}
	var e encoder
	e.program(p)
	if e.err != nil || !bytes.Equal(e.buf, b.payload) || len(p.Render.Kernels) == 0 {
		t.Fatalf("Studio bundle does not match the application and render graph: %v", e.err)
	}
	for _, tc := range []struct {
		want string
		edit func(*Program)
	}{
		{"provider content mismatch", func(p *Program) { p.LibraryDigest = "" }},
		{"memory plan differs", func(p *Program) { p.Units[0].MemoryPlan = "" }},
		{"invalid Surface library grants", func(p *Program) { p.Allow &^= Surface }},
		{"io missing", func(p *Program) { p.Allow &^= IO }},
		{"invalid operand", func(p *Program) { p.Units[0].Code[0].Args = []Ref{1} }},
		{"RenderIR differs", func(p *Program) { p.Render.Kernels[0].Name = "changed" }},
	} {
		t.Run(tc.want, func(t *testing.T) {
			q := b.Program()
			tc.edit(&q)
			if err := openMalformed(t, q); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted %q, got %v", tc.want, err)
			}
		})
	}
}
