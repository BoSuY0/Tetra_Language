package compiler_test

import (
	"bytes"
	debugmacho "debug/macho"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"

	"tetra_language/compiler/internal/backend/macos_x64"
	"tetra_language/compiler/internal/format/macho"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/testkit"
)

func TestBuildMachOHeaders(t *testing.T) {
	tmp := t.TempDir()
	src := "fun main(): i32 uses io {\n  print(\"Hi\")\n  return 0\n}\n"
	srcPath := filepath.Join(tmp, "main.tetra")
	outPath := filepath.Join(tmp, "app")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if err := compiler.BuildFile(srcPath, outPath, "macos-x64"); err != nil {
		t.Fatalf("build: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read macho: %v", err)
	}
	info := parseMachOInfo(t, data)
	if info.magic != macho.MachOMagic64 {
		t.Fatalf("bad magic: 0x%x", info.magic)
	}
	if info.cpuType != macho.MachOCpuTypeX86_64 {
		t.Fatalf("bad cpu type: 0x%x", info.cpuType)
	}
	if info.fileType != macho.MachOFiletypeExecute {
		t.Fatalf("bad file type: 0x%x", info.fileType)
	}
	text := findMachOSection(t, info.sections, "__TEXT", "__text")
	if info.entry < text.addr || info.entry-text.addr >= text.size {
		t.Fatalf("entry %#x is outside __text at %#x", info.entry, text.addr)
	}
	findMachOSection(t, info.sections, "__TEXT", "__const")
	findMachOSection(t, info.sections, "__DATA", "__data")
	findMachOSection(t, info.sections, "__DATA_CONST", "__got")
	if len(info.sections) != 4 {
		t.Fatalf("section count = %d, want 4", len(info.sections))
	}
	file, err := debugmacho.Open(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	zero := file.Segment("__PAGEZERO")
	if zero == nil || zero.Addr != 0 || zero.Memsz != 0x100000000 || zero.Filesz != 0 {
		t.Fatalf("invalid page-zero segment: %v", zero)
	}
	libraries, err := file.ImportedLibraries()
	if err != nil || len(libraries) != 1 || libraries[0] != "/usr/lib/libSystem.B.dylib" {
		t.Fatalf("libraries: %v (%v)", libraries, err)
	}
	symbols, err := file.ImportedSymbols()
	if err != nil || len(symbols) != 1 || symbols[0] != "_write" {
		t.Fatalf("imports: %v (%v)", symbols, err)
	}
	for _, cmd := range []uint32{2, 0xb, 0xe, 0x1d, 0x80000028, 0x80000034} {
		if !info.commands[cmd] {
			t.Fatalf("missing load command %#x", cmd)
		}
	}
}

func TestMachOAsyncObjectCallsTheActorScheduler(t *testing.T) {
	program, err := compiler.Parse([]byte(`
async func worker(value: Int) -> Int:
    return value

async func caller() -> Int:
    return await worker(42)

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	lowered, err := compiler.Lower(checked)
	if err != nil {
		t.Fatal(err)
	}
	object, err := macos_x64.CodegenObjectMacOSX64(lowered.Funcs)
	if err != nil {
		t.Fatal(err)
	}
	if object.Target != "macos-x64" {
		t.Fatalf("object target = %q", object.Target)
	}
	var scheduler, worker bool
	for _, symbol := range object.Symbols {
		if symbol.Name == "worker" && symbol.HasSignature {
			worker = symbol.ParamSlots == 1 && symbol.ReturnSlots == 1
		}
	}
	for _, relocation := range object.Relocs {
		if relocation.Name == runtimeabi.ActorAwaitTurnSymbol {
			scheduler = relocation.Kind == tobj.RelocCallRel32 && relocation.Addend == 0
		}
	}
	if !scheduler || !worker {
		t.Fatalf("expected a SysV scheduler call and worker entry: call=%t entry=%t", scheduler, worker)
	}
}

func TestMachOCStringInSection(t *testing.T) {
	tmp := t.TempDir()
	marker := "HELLO_CSTRING"
	src := "fun main(): i32 uses io {\n  print(\"" + marker + "\")\n  return 0\n}\n"
	srcPath := filepath.Join(tmp, "main.tetra")
	outPath := filepath.Join(tmp, "app")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if err := compiler.BuildFile(srcPath, outPath, "macos-x64"); err != nil {
		t.Fatalf("build: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read macho: %v", err)
	}
	info := parseMachOInfo(t, data)
	text := machoSectionData(t, data, info.sections, "__TEXT", "__text")
	constant := machoSectionData(t, data, info.sections, "__TEXT", "__const")
	if !bytes.Contains(constant, []byte(marker)) {
		t.Fatalf("missing marker in __TEXT,__const")
	}
	if bytes.Contains(text, []byte(marker)) {
		t.Fatalf("marker should not be in __text")
	}
}

func TestMachOCStringRelocPointsToCstring(t *testing.T) {
	tmp := t.TempDir()
	marker := "CSTRING_RELOC"
	src := "fun main(): i32 uses io {\n  print(\"" + marker + "\")\n  return 0\n}\n"
	srcPath := filepath.Join(tmp, "main.tetra")
	outPath := filepath.Join(tmp, "app")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if err := compiler.BuildFile(srcPath, outPath, "macos-x64"); err != nil {
		t.Fatalf("build: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read macho: %v", err)
	}
	info := parseMachOInfo(t, data)
	textSec := findMachOSection(t, info.sections, "__TEXT", "__text")
	constantSec := findMachOSection(t, info.sections, "__TEXT", "__const")
	text := machoSectionData(t, data, info.sections, "__TEXT", "__text")

	found := false
	for i := 0; i+7 <= len(text); i++ {
		if text[i] != 0x48 || text[i+1] != 0x8D {
			continue
		}
		if text[i+2] != 0x05 && text[i+2] != 0x15 && text[i+2] != 0x35 {
			continue
		}
		disp := int32(binary.LittleEndian.Uint32(text[i+3 : i+7]))
		next := int64(textSec.addr) + int64(i+7)
		target := uint64(next + int64(disp))
		if target < constantSec.addr || target >= constantSec.addr+constantSec.size {
			continue
		}
		targetOff := constantSec.offset + uint32(target-constantSec.addr)
		if int(targetOff) >= len(data) {
			continue
		}
		if bytes.HasPrefix(data[targetOff:], []byte(marker)) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing lea relocation to __TEXT,__const marker")
	}
}

func TestBuildMachOMmioRejectsWithoutCallABIV3Adapter(t *testing.T) {
	tmp := t.TempDir()
	srcPath := testkit.RepoPath(t, "examples", "memory", "raw", "mmio_smoke.tetra")
	if _, err := os.Stat(srcPath); err != nil {
		t.Fatalf("missing example: %v", err)
	}
	outPath := filepath.Join(tmp, "mmio")
	err := compiler.BuildFile(srcPath, outPath, "macos-x64")
	want := `lower: target "macos-x64" has no physical adapter for hidden Memory or ` +
		`owner-token CallABI v3`
	if err == nil || err.Error() != want {
		t.Fatalf("Mach-O CallABI v3 adapter rejection = %v, want %q", err, want)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("unsupported Mach-O CallABI v3 build wrote %s (stat error %v)", outPath, err)
	}
}

func TestBuildMachOActors(t *testing.T) {
	tmp := t.TempDir()
	srcPath := testkit.RepoPath(t, "examples", "actors", "actors_pingpong.tetra")
	if _, err := os.Stat(srcPath); err != nil {
		t.Fatalf("missing example: %v", err)
	}
	outPath := filepath.Join(tmp, "actors")
	if err := compiler.BuildFile(srcPath, outPath, "macos-x64"); err != nil {
		t.Fatalf("build: %v", err)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("missing output: %v", err)
	}
}

func TestMachORuntimeOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin only")
	}
	tmp := t.TempDir()
	src := "fun main(): i32 uses io {\n  print(\"OK\\n\")\n  return 7\n}\n"
	srcPath := filepath.Join(tmp, "main.tetra")
	outPath := filepath.Join(tmp, "app")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if err := compiler.BuildFile(srcPath, outPath, "macos-x64"); err != nil {
		t.Fatalf("build: %v", err)
	}
	stdout, exitCode := testkit.RunBinary(t, outPath)
	if stdout != "OK\n" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 7 {
		t.Fatalf("exit code mismatch: %d", exitCode)
	}
}

func TestMachOIslandsRuntimeOnDarwin(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "main.tetra")
	if err := os.WriteFile(srcPath, []byte(`
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(0)
        drop(isl)
    return 0
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	outPath := filepath.Join(tmp, "app")
	err := compiler.BuildFile(srcPath, outPath, "macos-x64")
	want := `lower: target "macos-x64" has no physical adapter for hidden Memory or ` +
		`owner-token CallABI v3`
	if err == nil || err.Error() != want {
		t.Fatalf("Mach-O Island build error = %v, want %q", err, want)
	}
	if _, statErr := os.Stat(outPath); !os.IsNotExist(statErr) {
		t.Fatalf("rejected Mach-O Island build wrote %s (stat error %v)", outPath, statErr)
	}
}

func TestMachOBuildsHighArityCallSurface(t *testing.T) {
	tmp := t.TempDir()
	src := `
fun f8(a: i32, b: i32, c: i32, d: i32, e: i32, f: i32, g: i32, h: i32): i32 {
  return a + b + c + d + e + f + g + h
}
fun main(): i32 {
  return f8(1, 2, 3, 4, 5, 6, 7, 8)
}
`
	srcPath := filepath.Join(tmp, "main.tetra")
	outPath := filepath.Join(tmp, "app")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if err := compiler.BuildFile(srcPath, outPath, "macos-x64"); err != nil {
		t.Fatalf("build: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read macho: %v", err)
	}
	info := parseMachOInfo(t, data)
	if info.entry == 0 {
		t.Fatalf("missing entry offset")
	}
}

func TestMachOLinkRejectsNonMacOSObjectTarget(t *testing.T) {
	_, err := compiler.LinkMacOSX64([]*compiler.Object{{
		Target:  "windows-x64",
		Module:  "wrong",
		Code:    []byte{0xC3},
		Symbols: []compiler.Symbol{{Name: "main", Offset: 0}},
	}}, "main")
	if err == nil {
		t.Fatalf("expected mismatch error")
	}
	if !strings.Contains(err.Error(), "linker target mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

type machoSection struct {
	segname  string
	sectname string
	addr     uint64
	size     uint64
	offset   uint32
}

type machoInfo struct {
	magic    uint32
	cpuType  uint32
	fileType uint32
	commands map[uint32]bool
	entry    uint64
	sections []machoSection
}

func parseMachOInfo(t *testing.T, data []byte) machoInfo {
	t.Helper()
	if len(data) < 32 {
		t.Fatalf("file too small")
	}
	magic := binary.LittleEndian.Uint32(data[0:])
	cpuType := binary.LittleEndian.Uint32(data[4:])
	fileType := binary.LittleEndian.Uint32(data[12:])
	ncmds := binary.LittleEndian.Uint32(data[16:])
	sizeofcmds := binary.LittleEndian.Uint32(data[20:])
	if len(data) < 32+int(sizeofcmds) {
		t.Fatalf("truncated load commands")
	}
	off := 32
	var entry uint64
	var textAddress uint64
	var sections []machoSection
	commands := make(map[uint32]bool)

	for i := 0; i < int(ncmds); i++ {
		if off+8 > len(data) {
			t.Fatalf("truncated load command")
		}
		cmd := binary.LittleEndian.Uint32(data[off:])
		cmdsize := binary.LittleEndian.Uint32(data[off+4:])
		if cmdsize == 0 || off+int(cmdsize) > len(data) {
			t.Fatalf("invalid load command size")
		}
		if cmd != macho.MachOCmdSegment64 && commands[cmd] {
			t.Fatalf("duplicate load command %#x", cmd)
		}
		commands[cmd] = true
		switch cmd {
		case macho.MachOCmdSegment64:
			segOff := off
			if segOff+72 > len(data) {
				t.Fatalf("truncated segment command")
			}
			segname := readMachOName(data[segOff+8 : segOff+24])
			if segname == "__TEXT" {
				textAddress = binary.LittleEndian.Uint64(data[segOff+24:])
			}
			nsects := binary.LittleEndian.Uint32(data[segOff+64:])
			sectOff := segOff + 72
			for s := 0; s < int(nsects); s++ {
				if sectOff+80 > len(data) {
					t.Fatalf("truncated section")
				}
				sectname := readMachOName(data[sectOff : sectOff+16])
				sectSeg := readMachOName(data[sectOff+16 : sectOff+32])
				addr := binary.LittleEndian.Uint64(data[sectOff+32:])
				size := binary.LittleEndian.Uint64(data[sectOff+40:])
				offset := binary.LittleEndian.Uint32(data[sectOff+48:])
				sections = append(sections, machoSection{
					segname:  sectSeg,
					sectname: sectname,
					addr:     addr,
					size:     size,
					offset:   offset,
				})
				sectOff += 80
			}
			if segname == "" {
				t.Fatalf("missing segment name")
			}
		case macho.MachOCmdMain:
			if cmdsize != 24 {
				t.Fatal("invalid LC_MAIN size")
			}
			entry = binary.LittleEndian.Uint64(data[off+8:])
		case macho.MachOCmdUnixThread:
			t.Fatal("dyld executable must use LC_MAIN instead of a thread state")
		}
		off += int(cmdsize)
	}

	return machoInfo{
		magic:    magic,
		cpuType:  cpuType,
		fileType: fileType,
		commands: commands,
		entry:    textAddress + entry,
		sections: sections,
	}
}

func readMachOName(b []byte) string {
	for i, ch := range b {
		if ch == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func findMachOSection(
	t *testing.T,
	sections []machoSection,
	seg, sect string,
) machoSection {
	t.Helper()
	for _, sec := range sections {
		if sec.segname == seg && sec.sectname == sect {
			return sec
		}
	}
	t.Fatalf("section %s,%s not found", seg, sect)
	return machoSection{}
}

func machoSectionData(
	t *testing.T,
	data []byte,
	sections []machoSection,
	seg, sect string,
) []byte {
	t.Helper()
	sec := findMachOSection(t, sections, seg, sect)
	start := int(sec.offset)
	end := start + int(sec.size)
	if start < 0 || end > len(data) || start > end {
		t.Fatalf("section %s,%s out of range", seg, sect)
	}
	return data[start:end]
}
