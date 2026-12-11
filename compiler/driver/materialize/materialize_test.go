package materialize

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler/ir/tsir"
	"tetra_language/compiler/opt/optlevel"
)

func example(t *testing.T) tsir.Program {
	t.Helper()
	p, _, err := Compile(context.Background(),
		"../../../examples/cli/todex_portable/main.t4src", SourceOptions{Allow: tsir.IO})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func verified(t *testing.T, p tsir.Program) *tsir.Bundle {
	t.Helper()
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	raw, err := tsir.Sign(p, key)
	if err != nil {
		t.Fatal(err)
	}
	b, err := tsir.Open(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTodexMaterializesSameBundleAcrossTargets(t *testing.T) {
	p := example(t)
	if len(p.Memory) != 1 || len(p.Render.Kernels) != 1 || p.Functions[0].Generic == nil {
		t.Fatal("bundle should retain memory, shader, and generic evidence")
	}
	b := verified(t, p)
	digest := b.Digest()
	ctx := context.Background()
	for _, target := range []string{"linux-x64", "linux-arm64", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			builder, err := Prepare(Options{Target: target, Render: "spirv", Optimization: optlevel.O3})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "program")
			if err := builder.Build(ctx, b, path, ProfileOptions{}); err != nil {
				t.Fatal(err)
			}
			spv, err := os.ReadFile(filepath.Join(path+".render", "0000.spv"))
			if err != nil || !bytes.HasPrefix(spv, []byte{3, 2, 35, 7}) {
				t.Fatalf("invalid SPIR-V: %v", err)
			}
			if target == "wasm32-wasi" {
				wasm, err := os.ReadFile(path)
				if err != nil || !bytes.HasPrefix(wasm, []byte("\x00asm\x01\x00\x00\x00")) {
					t.Fatalf("invalid WebAssembly: %v", err)
				}
				return
			}
			info, err := elf.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer info.Close()
			machine := elf.EM_X86_64
			if target == "linux-arm64" {
				machine = elf.EM_AARCH64
			}
			if info.Machine != machine || info.Type != elf.ET_EXEC || info.Entry == 0 {
				t.Fatal("invalid static executable")
			}
			if target == "linux-x64" && runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
				assertRun(t, path, "Portable Todex OK\n")
			}
		})
	}
	if b.Digest() != digest {
		t.Fatal("materialization changed the bundle")
	}
}

func TestTodexCheckedInFixtureMatchesSource(t *testing.T) {
	raw, err := os.ReadFile("../../../examples/cli/todex_portable/app.tdx")
	if err != nil {
		t.Fatal(err)
	}
	b, err := tsir.Open(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if verified(t, b.Program()).Digest() != verified(t, example(t)).Digest() {
		t.Fatal("checked-in Todex does not match the checked example")
	}
}

func TestTodexIncrementalReusesUnchangedNativeFunctions(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native execution requires Linux x64")
	}
	ctx := context.Background()
	p := example(t)
	builder, err := Prepare(Options{Target: "linux-x64", Render: "none", Optimization: optlevel.O1})
	if err != nil {
		t.Fatal(err)
	}
	session, err := builder.Incremental()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "program")
	got, err := session.Update(ctx, verified(t, p), path)
	if err != nil || got.Compiled != len(p.Functions) || got.Reused != 0 {
		t.Fatalf("first materialization: %+v, %v", got, err)
	}
	assertRun(t, path, "Portable Todex OK\n")
	fact := p.Memory[0]
	p.Functions[fact.Function].Blocks[fact.Block].Code[fact.Instruction].Text = "New literal\n"
	p.Memory = tsir.MemoryFacts(p)
	got, err = session.Update(ctx, verified(t, p), path)
	if err != nil || got.Compiled != 1 || got.Reused != len(p.Functions)-1 {
		t.Fatalf("second materialization: %+v, %v", got, err)
	}
	assertRun(t, path, "New literal\n")
}

func TestTodexProfileFromO1FeedsO3(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native profiling requires Linux x64")
	}
	b := verified(t, example(t))
	dir := t.TempDir()
	profile := filepath.Join(dir, "profile")
	opt := Options{Target: "linux-x64", Render: "none", Optimization: optlevel.O1}
	baseline, err := Prepare(opt)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	path := filepath.Join(dir, "baseline")
	if err := baseline.Build(ctx, b, path, ProfileOptions{Generate: profile}); err != nil {
		t.Fatal(err)
	}
	assertRun(t, path, "Portable Todex OK\n")
	opt.Optimization = optlevel.O3
	optimize, err := Prepare(opt)
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "optimized")
	if err := optimize.Build(ctx, b, path, ProfileOptions{Use: profile}); err != nil {
		t.Fatal(err)
	}
	assertRun(t, path, "Portable Todex OK\n")
	p := b.Program()
	p.Functions[0].Blocks[0].Code = []tsir.Instr{{Op: tsir.Const, Int: 1}}
	p.Functions[0].Blocks[0].End.Value = 2
	if err := optimize.Build(ctx, verified(t, p), path, ProfileOptions{Use: profile}); err == nil {
		t.Fatal("accepted a profile from different signed semantics")
	}
}

func TestTodexWideFrameSparseEdges(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native execution requires Linux x64")
	}
	// A frame can have more local slots than a single edge can carry.
	// Only the accumulator and the last local need to cross the loop.
	var src bytes.Buffer
	src.WriteString("func main() -> Int:\n    var total = 0\n")
	for i := range 320 {
		fmt.Fprintf(&src, "    let n%d = %d\n    total += n%d\n", i, i, i)
	}
	src.WriteString("    while total > 50721:\n        total -= n319\n    return total - 50721\n")
	dir := t.TempDir()
	input := filepath.Join(dir, "wide.t4")
	if err := os.WriteFile(input, src.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	p, _, err := Compile(ctx, input, SourceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	builder, err := Prepare(Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "wide")
	if err := builder.Build(ctx, verified(t, p), output, ProfileOptions{}); err != nil {
		t.Fatal(err)
	}
	assertRun(t, output, "")
}

func assertRun(t *testing.T, path, want string) {
	t.Helper()
	got, err := exec.Command(path).CombinedOutput()
	if err != nil || string(got) != want {
		t.Fatalf("run %s: %v, got %q, want %q", path, err, got, want)
	}
}
