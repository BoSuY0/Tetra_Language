package compiler_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
)

func TestEmitLibraryAllowsNoMainAndWritesTOBJ(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "lib.tetra")
	outPath := filepath.Join(tmp, "lib.tobj")

	src := "fun foo(): i32 { return 0 }\n"
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Emit: compiler.EmitLibrary},
	); err != nil {
		t.Fatalf("build library object: %v", err)
	}
	obj, err := compiler.ReadObject(outPath)
	if err != nil {
		t.Fatalf("read object: %v", err)
	}
	if obj.Target != "linux-x64" {
		t.Fatalf("target mismatch: %q", obj.Target)
	}
	if obj.CompilerVersion != compiler.Version() {
		t.Fatalf(
			"compiler version = %q, want %q",
			obj.CompilerVersion,
			compiler.Version(),
		)
	}
	if obj.PublicAPIHash == "" {
		t.Fatalf("missing public API hash")
	}
	found := false
	for _, sym := range obj.Symbols {
		if sym.Name == "foo" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing foo symbol")
	}
}

func TestEmitLibraryWritesPublicAPIHash(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, filepath.FromSlash("math/core.t4"))
	outPath := filepath.Join(tmp, "math.tobj")
	src := []byte(`module math.core

pub func add(a: Int, b: Int) -> Int:
    return a + b
`)
	if err := os.MkdirAll(filepath.Dir(srcPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(srcPath, src, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	wantHash, err := compiler.InterfaceFingerprintFromSource(src, srcPath)
	if err != nil {
		t.Fatalf("InterfaceFingerprintFromSource: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Emit: compiler.EmitLibrary},
	); err != nil {
		t.Fatalf("build library object: %v", err)
	}
	obj, err := compiler.ReadObject(outPath)
	if err != nil {
		t.Fatalf("read object: %v", err)
	}
	if obj.Module != "math.core" {
		t.Fatalf("module = %q, want math.core", obj.Module)
	}
	if obj.CompilerVersion != compiler.Version() {
		t.Fatalf(
			"compiler version = %q, want %q",
			obj.CompilerVersion,
			compiler.Version(),
		)
	}
	if obj.PublicAPIHash != wantHash {
		t.Fatalf("public API hash = %q, want %q", obj.PublicAPIHash, wantHash)
	}
	if !emitObjectHasSymbol(obj, "math.core.add") {
		t.Fatalf("object missing math.core.add symbol: %#v", obj.Symbols)
	}
}

func TestLinuxX64OwnedAllocDropOptInLowersToMunmapObjectBytes(t *testing.T) {
	src := []byte(`
func main() -> Int
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = core.__alloc_bytes_internal(16)
        let _stored: Int = core.store_i32(p, 42, mem)
    return 0
`)
	prog, err := compiler.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	checked, err := compiler.Check(prog)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{})
	if err != nil {
		t.Fatalf("memorypipeline build: %v", err)
	}
	loweringResult, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		lower.Options{OwnedAllocDropLowering: true},
	)
	if err != nil {
		t.Fatalf("lower planned with owned alloc drops: %v", err)
	}
	if err := state.ApplyLowering(loweringResult.Program, loweringResult.Evidence); err != nil {
		t.Fatalf("apply lowering evidence: %v", err)
	}
	obj, err := compiler.CodegenObjectLinuxX64(loweringResult.Program.Funcs)
	if err != nil {
		t.Fatalf("codegen linux x64 object: %v", err)
	}
	for _, want := range [][]byte{
		{0x8B, 0x77, 0xF8},                         // mov esi, [rdi-8]
		{0x48, 0x81, 0xC6, 0x08, 0x00, 0x00, 0x00}, // add rsi, 8
		{0x48, 0x81, 0xC7, 0xF8, 0xFF, 0xFF, 0xFF}, // add rdi, -8
		{0xB8, 0x0B, 0x00, 0x00, 0x00, 0x0F, 0x05}, // munmap syscall
	} {
		if !bytes.Contains(obj.Code, want) {
			t.Fatalf("owned alloc drop object missing % x\ncode=% x", want, obj.Code)
		}
	}
}

func emitObjectHasSymbol(obj *compiler.Object, name string) bool {
	if obj == nil {
		return false
	}
	for _, sym := range obj.Symbols {
		if strings.EqualFold(sym.Name, name) || sym.Name == name {
			return true
		}
	}
	return false
}

func TestExportAddsAliasSymbol(t *testing.T) {
	src := "@export(\"X\")\nfun foo(): i32 { return 0 }\nfun main(): i32 { return foo() }\n"
	prog, err := compiler.Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	checked, err := compiler.Check(prog)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	irProg, err := compiler.Lower(checked)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	obj, err := compiler.CodegenObjectLinuxX64(irProg.Funcs)
	if err != nil {
		t.Fatalf("codegen object: %v", err)
	}

	symbols := make(map[string]uint32, len(obj.Symbols))
	for _, sym := range obj.Symbols {
		symbols[sym.Name] = sym.Offset
	}
	if _, ok := symbols["foo"]; !ok {
		t.Fatalf("missing foo symbol")
	}
	if _, ok := symbols["X"]; !ok {
		t.Fatalf("missing export alias symbol")
	}
	if symbols["X"] != symbols["foo"] {
		t.Fatalf(
			"export alias offset mismatch: X=%d foo=%d",
			symbols["X"],
			symbols["foo"],
		)
	}
}

func TestExportRejectsDuplicateNames(t *testing.T) {
	src := ("@export(\"X\")\nfun a(): i32 { return 0 }\n@export(\"X\")\nfun" +
		" b(): i32 { return 0 }\nfun main(): i32 { return a() + b() }\n")
	prog, err := compiler.Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	_, err = compiler.Check(prog)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate @export name") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExportRejectsReservedPrefixOutsideInternalModule(t *testing.T) {
	src := ("@export(\"__tetra_entry\")\nfun entry(): i32 { return 0 }\nfun" +
		" main(): i32 { return entry() }\n")
	prog, err := compiler.Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	_, err = compiler.Check(prog)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExportAllowsReservedPrefixInInternalModule(t *testing.T) {
	src := ("module __rt\n@export(\"__tetra_entry\")\nfun entry(): i32 { re" +
		"turn 0 }\nfun main(): i32 { return entry() }\n")
	file, err := compiler.ParseFile([]byte(src), "test.tetra")
	if err != nil {
		t.Fatalf("parse file: %v", err)
	}
	world := &compiler.World{
		EntryModule: file.Module,
		Files:       []*compiler.FileAST{file},
		ByModule:    map[string]*compiler.FileAST{file.Module: file},
	}
	checked, err := compiler.CheckWorld(world)
	if err != nil {
		t.Fatalf("check world: %v", err)
	}
	irProg, err := compiler.Lower(checked)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	obj, err := compiler.CodegenObjectLinuxX64(irProg.Funcs)
	if err != nil {
		t.Fatalf("codegen object: %v", err)
	}
	found := false
	for _, sym := range obj.Symbols {
		if sym.Name == "__tetra_entry" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing __tetra_entry export symbol")
	}
}

func TestEmitObjectRequiresMain(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "obj.tetra")
	outPath := filepath.Join(tmp, "obj.tobj")

	src := "fun foo(): i32 { return 0 }\n"
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Emit: compiler.EmitObject},
	); err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestEmitLibraryBuildOnlyAcrossNativeTargets(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "lib.tetra")
	if err := os.WriteFile(
		srcPath,
		[]byte(("fun foo(a: i32, b: i32, c: i32, d: i32, e: i32, f: i32, g: i32" +
			"): i32 { return a + b + c + d + e + f + g }\n")),
		0o644,
	); err != nil {
		t.Fatalf("write source: %v", err)
	}

	targets := []string{"linux-x86", "linux-x64", "macos-x64", "windows-x64"}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			outPath := filepath.Join(tmp, "lib-"+target+".tobj")
			if _, err := compiler.BuildFileWithStatsOpt(
				srcPath,
				outPath,
				target,
				compiler.BuildOptions{Emit: compiler.EmitLibrary},
			); err != nil {
				t.Fatalf("emit library for %s: %v", target, err)
			}
			obj, err := compiler.ReadObject(outPath)
			if err != nil {
				t.Fatalf("read object: %v", err)
			}
			if obj.Target != target {
				t.Fatalf("target mismatch: got %q want %q", obj.Target, target)
			}
		})
	}
}

func TestEmitLibraryLinuxX32WritesRealX32TOBJ(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "libx32.tetra")
	outPath := filepath.Join(tmp, "libx32.tobj")
	src := "fun say(): i32 uses io {\n  print(\"x32 object\\n\")\n  return 0\n}\n"
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x32",
		compiler.BuildOptions{Emit: compiler.EmitLibrary},
	); err != nil {
		t.Fatalf("emit linux-x32 library object: %v", err)
	}
	obj, err := compiler.ReadObject(outPath)
	if err != nil {
		t.Fatalf("read object: %v", err)
	}
	if obj.Target != "linux-x32" {
		t.Fatalf("target mismatch: got %q want linux-x32", obj.Target)
	}
	if !emitObjectHasSymbol(obj, "say") {
		t.Fatalf("object missing say symbol: %#v", obj.Symbols)
	}
	if !containsMovEaxImm32(obj.Code, 0x40000001) {
		t.Fatalf("missing x32 write syscall number in object code: % x", obj.Code)
	}
	if containsMovEaxImm32(obj.Code, 1) {
		t.Fatalf(
			"linux-x32 object emitted plain x64 write syscall number: % x",
			obj.Code,
		)
	}
	for _, reloc := range obj.Relocs {
		if reloc.Kind == compiler.RelocIATDisp32 {
			t.Fatalf(
				"linux-x32 object unexpectedly has Windows IAT reloc: %#v",
				obj.Relocs,
			)
		}
	}
}

func TestEmitLibraryLinuxX32AtomicLowersWithoutOwnerTokenAdapter(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "atomic_x32.tetra")
	outPath := filepath.Join(tmp, "atomic_x32.tobj")
	src := `
func atomic_probe() -> Int
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = core.__alloc_bytes_internal(8)
        let loaded: i64 = core.atomic_load_i64_acquire(p, mem)
        let exchanged: i64 = core.atomic_exchange_i64_seq_cst(p, loaded, mem)
        let weak64: i64 = core.atomic_compare_exchange_weak_i64_seq_cst(p, loaded, exchanged, mem)
        var ignored_store: i64 = core.atomic_store_i64_release(p, weak64, mem)
        return core.atomic_compare_exchange_weak_i32_seq_cst(p, 0, 1, mem)
    return 0
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	// A mem effect alone needs no physical adapter. linux-x32 lowered this
	// source until CallABI v3 conflated the hidden Memory domain with the
	// owner-token adapter and refused both on every target but linux-x64,
	// which silently cost the 32-bit targets their whole runtime ABI surface.
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x32",
		compiler.BuildOptions{Emit: compiler.EmitLibrary},
	); err != nil {
		t.Fatalf("linux-x32 atomic library build: %v", err)
	}
	obj, err := compiler.ReadObject(outPath)
	if err != nil {
		t.Fatalf("ReadObject: %v", err)
	}
	if obj.Target != "linux-x32" {
		t.Fatalf("target = %q, want linux-x32", obj.Target)
	}
}

func TestEmitLibraryLinuxX32RejectsOwnerTokenAdapter(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "owner_token_x32.tetra")
	outPath := filepath.Join(tmp, "owner_token_x32.tobj")
	src := `
func relay(value: consume []u8) -> []u8:
    return value

func main() -> Int
uses alloc, mem:
    let original: []u8 = core.make_u8(1)
    let returned: []u8 = relay(original)
    return 0
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	_, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x32",
		compiler.BuildOptions{Jobs: 1, PhysicalOwnerTokenABI: true},
	)
	want := `target "linux-x32" has no physical adapter for hidden Memory or ` +
		`owner-token CallABI v3`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("linux-x32 owner-token rejection = %v, want %q", err, want)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("rejected linux-x32 owner-token build wrote %s (stat error %v)", outPath, err)
	}
}

func TestEmitLibraryLinuxX86WritesRealI386TOBJ(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "libx86.tetra")
	outPath := filepath.Join(tmp, "libx86.tobj")
	if err := os.WriteFile(
		srcPath,
		[]byte("fun foo(a: i32, b: i32): i32 { return a + b }\n"),
		0o644,
	); err != nil {
		t.Fatalf("write source: %v", err)
	}

	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x86",
		compiler.BuildOptions{Emit: compiler.EmitLibrary},
	); err != nil {
		t.Fatalf("emit linux-x86 library object: %v", err)
	}
	obj, err := compiler.ReadObject(outPath)
	if err != nil {
		t.Fatalf("read object: %v", err)
	}
	if obj.Target != "linux-x86" {
		t.Fatalf("target mismatch: got %q want linux-x86", obj.Target)
	}
	if !emitObjectHasSymbol(obj, "foo") {
		t.Fatalf("object missing foo symbol: %#v", obj.Symbols)
	}
	if !bytes.Contains(obj.Code, []byte{0x55, 0x89, 0xE5}) {
		t.Fatalf("missing i386 frame prologue in object code: % x", obj.Code)
	}
	if !bytes.Contains(obj.Code, []byte{0xC9, 0xC3}) {
		t.Fatalf("missing i386 leave/ret epilogue in object code: % x", obj.Code)
	}
}

func containsMovEaxImm32(buf []byte, imm uint32) bool {
	for i := 0; i+5 <= len(buf); i++ {
		if buf[i] == 0xB8 && binary.LittleEndian.Uint32(buf[i+1:i+5]) == imm {
			return true
		}
	}
	return false
}

func TestEmitLibraryObjectRelocProfileByTarget(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "libio.tetra")
	src := "fun main(): i32 uses io {\n  print(\"ObjectReloc\\n\")\n  return 0\n}\n"
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	targets := []string{"linux-x64", "macos-x64", "windows-x64"}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			outPath := filepath.Join(tmp, "obj-"+target+".tobj")
			if _, err := compiler.BuildFileWithStatsOpt(
				srcPath,
				outPath,
				target,
				compiler.BuildOptions{Emit: compiler.EmitLibrary},
			); err != nil {
				t.Fatalf("emit library for %s: %v", target, err)
			}
			obj, err := compiler.ReadObject(outPath)
			if err != nil {
				t.Fatalf("read object: %v", err)
			}
			hasRData := false
			hasIAT := false
			for _, reloc := range obj.Relocs {
				if reloc.Kind == compiler.RelocRDataDisp32 {
					hasRData = true
				}
				if reloc.Kind == compiler.RelocIATDisp32 {
					hasIAT = true
				}
			}
			if !hasRData {
				t.Fatalf("expected immutable RData relocation for %s", target)
			}
			if target == "windows-x64" && !hasIAT {
				t.Fatalf("expected IAT relocation for windows-x64")
			}
			if target != "windows-x64" && hasIAT {
				t.Fatalf("unexpected IAT relocation for %s", target)
			}
		})
	}
}
