package materialize

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/ir/tsir"
)

const surfaceWindowSource = "testdata/surface_window/main.t4"

func TestTodexSurfaceWindow(t *testing.T) {
	ctx := context.Background()
	_, _, err := Compile(ctx, surfaceWindowSource, SourceOptions{Allow: tsir.IO})
	if err == nil || !strings.Contains(err.Error(), "missing from allow") {
		t.Fatalf("Surface without a grant: %v", err)
	}
	p, _, err := Compile(ctx, surfaceWindowSource, SourceOptions{Allow: tsir.IO | tsir.Surface})
	if err != nil {
		t.Fatal(err)
	}
	bundle := verified(t, p)
	if !usesSurface(bundle.Program()) {
		t.Fatal("the signed program has no Surface operation")
	}
	t.Logf("signed window Todex SHA-256: %x", bundle.Digest())
	for _, target := range []string{"linux-x64", "wasm32-web"} {
		t.Run(target, func(t *testing.T) {
			builder, err := Prepare(Options{Target: target})
			if err != nil {
				t.Fatal(err)
			}
			name := "window"
			if target == "wasm32-web" {
				name += ".wasm"
			}
			output := filepath.Join(t.TempDir(), name)
			if err := builder.Build(ctx, bundle, output, ProfileOptions{}); err != nil {
				t.Fatal(err)
			}
		})
	}
	b, err := Prepare(Options{Target: "linux-x64", Sandbox: true})
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "window")
	if err := b.Build(ctx, bundle, output, ProfileOptions{}); err == nil ||
		!strings.Contains(err.Error(), "sandbox does not support Surface") {
		t.Fatalf("Surface sandbox request: %v", err)
	}
}

func TestTodexSurfaceRejectsAliasedOutput(t *testing.T) {
	p, _, err := Compile(context.Background(), surfaceWindowSource, SourceOptions{
		Allow: tsir.IO | tsir.Surface,
	})
	if err != nil {
		t.Fatal(err)
	}
	for f := range p.Functions {
		for b := range p.Functions[f].Blocks {
			for i := range p.Functions[f].Blocks[b].Code {
				op := &p.Functions[f].Blocks[b].Code[i]
				if op.Op == tsir.SurfaceExchange {
					op.Args[1] = op.Args[2]
					err := tsir.Verify(p)
					if err == nil || !strings.Contains(err.Error(), "aliased mutable buffer") {
						t.Fatalf("aliased Surface buffers: %v", err)
					}
					return
				}
			}
		}
	}
	t.Fatal("the test source did not lower to a Surface operation")
}
