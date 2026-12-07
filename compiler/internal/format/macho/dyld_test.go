package macho

import (
	"bytes"
	"crypto/sha256"
	debugmacho "debug/macho"
	"encoding/binary"
	"testing"
)

func TestChainedImportsRebasesAndAdHocSignature(t *testing.T) {
	for _, cpu := range []uint32{MachOCpuTypeX86_64, MachOCpuTypeARM64} {
		t.Run(debugmacho.Cpu(cpu).String(), func(t *testing.T) {
			text := []byte{0xff, 0x15, 0, 0, 0, 0, 0xc3}
			at, page, subtype := 2, 4096, MachOCpuSubtypeX86_64
			if cpu == MachOCpuTypeARM64 {
				text = le.AppendUint32(nil, 0x90000010)  // adrp x16, import@PAGE
				text = le.AppendUint32(text, 0xf9400210) // ldr x16, [x16, import@PAGEOFF]
				text = le.AppendUint32(text, 0xd61f0200) // br x16
				at, page, subtype = 0, 16384, 0
			}
			image := &MachOImage{
				Text:         text,
				Data:         make([]byte, 16),
				ImportRelocs: []ImportReloc{{At: at, Name: "_getpid"}},
				AbsolutePtrs: []PointerReloc{{At: 0, TargetIsText: true}, {At: 8, TargetOff: 8}},
			}
			raw, err := renderExecutable(image, cpu, uint32(subtype), page)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := debugmacho.NewFile(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			defer parsed.Close()
			if parsed.Cpu != debugmacho.Cpu(cpu) || parsed.Type != debugmacho.TypeExec {
				t.Fatalf("unexpected Mach-O header: %+v", parsed.FileHeader)
			}
			checkBindAndRebases(t, parsed, raw, page)
			checkSignature(t, parsed, raw)
		})
	}
}

func checkBindAndRebases(t *testing.T, parsed *debugmacho.File, raw []byte, page int) {
	t.Helper()
	got := parsed.Section("__got")
	data := parsed.Section("__data")
	if got == nil || data == nil {
		t.Fatal("missing fixup sections")
	}
	if got.Size != 8 || le.Uint64(raw[got.Offset:]) != 1<<63 {
		t.Fatal("GOT must bind the first import")
	}
	if a, b := le.Uint64(raw[data.Offset:]), le.Uint64(raw[data.Offset+8:]); a !=
		uint64(page)|2<<51 || b != uint64(data.Offset)+8 {
		t.Fatalf("invalid two-pointer chain: %#x %#x", a, b)
	}
	fixups := findLoad(t, parsed, machODyldFixups)
	body := raw[le.Uint32(fixups[8:]):][:le.Uint32(fixups[12:])]
	imports, symbols := le.Uint32(body[8:]), le.Uint32(body[12:])
	if le.Uint32(body[16:]) != 1 || le.Uint32(body[imports:]) != 1 ||
		!bytes.HasPrefix(body[symbols:], []byte("_getpid\x00")) {
		t.Fatal("dyld chain does not bind _getpid from library ordinal 1")
	}
}

func checkSignature(t *testing.T, parsed *debugmacho.File, raw []byte) {
	t.Helper()
	sig := findLoad(t, parsed, machOCodeSignature)
	offset, size := int(le.Uint32(sig[8:])), int(le.Uint32(sig[12:]))
	if offset+size != len(raw) {
		t.Fatal("LC_CODE_SIGNATURE does not point to the end of the image")
	}
	be := binary.BigEndian
	blob := raw[offset:]
	dir := blob[be.Uint32(blob[16:]):]
	if be.Uint32(blob) != 0xfade0cc0 || be.Uint32(dir) != 0xfade0c02 ||
		be.Uint32(dir[12:])&2 == 0 || int(be.Uint32(dir[32:])) != offset {
		t.Fatal("invalid ad-hoc code directory")
	}
	hashesAt := int(be.Uint32(dir[16:]))
	pages := int(be.Uint32(dir[28:]))
	if pages != (offset+4095)/4096 {
		t.Fatal("code directory must cover all file pages")
	}
	for i := range pages {
		page := raw[i*4096 : min(offset, (i+1)*4096)]
		sum := sha256.Sum256(page)
		if !bytes.Equal(dir[hashesAt+i*32:][:32], sum[:]) {
			t.Fatalf("signature hash mismatch on page %d", i)
		}
	}
}

func findLoad(t *testing.T, parsed *debugmacho.File, command uint32) []byte {
	t.Helper()
	for _, l := range parsed.Loads {
		if raw := l.Raw(); le.Uint32(raw) == command {
			return raw
		}
	}
	t.Fatalf("missing load command %#x", command)
	return nil
}
