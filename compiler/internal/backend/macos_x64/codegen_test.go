package macos_x64

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
)

func TestCodegenObjectMacOSX64SetsTargetAndUsesSysVRelocs(t *testing.T) {
	obj, err := CodegenObjectMacOSX64([]ir.IRFunc{writeHelloMainFunc()})
	if err != nil {
		t.Fatalf("CodegenObjectMacOSX64: %v", err)
	}
	if obj.Target != "macos-x64" {
		t.Fatalf("target = %q, want macos-x64", obj.Target)
	}
	if len(obj.Code) == 0 {
		t.Fatalf("expected object code")
	}
	if !bytes.Contains(obj.RData, []byte("hello")) {
		t.Fatalf("rdata = %q, want hello literal", string(obj.RData))
	}
	if hasRelocKind(obj.Relocs, tobj.RelocIATDisp32) {
		t.Fatalf(
			"macOS object unexpectedly collected Windows IAT relocs: %#v",
			obj.Relocs,
		)
	}
	var writeCalls int
	for _, reloc := range obj.Relocs {
		if reloc.Kind == tobj.RelocDarwinGOTCallDisp32 && reloc.Name == "_write" {
			writeCalls++
		}
	}
	if writeCalls != 1 || bytes.Contains(obj.Code, []byte{0x0f, 0x05}) {
		t.Fatalf("expected one libSystem _write call without a raw syscall: %#v", obj.Relocs)
	}
	if !hasSymbol(obj.Symbols, "main", 0, 1) {
		t.Fatalf("missing main symbol with expected ABI: %#v", obj.Symbols)
	}
}

func TestCodegenObjectMacOSX64UsesValidatedIntelAVX2Policy(t *testing.T) {
	opt := intelAVX2CodegenOptions(t)
	obj, err := CodegenObjectMacOSX64WithOptions(
		[]ir.IRFunc{intelAVX2CopyU8IRFunc()},
		opt,
	)
	if err != nil {
		t.Fatalf("CodegenObjectMacOSX64WithOptions: %v", err)
	}
	if obj.EmittedISARequirement != tobj.EmittedISARequirementIntelAVX2 {
		t.Fatalf("macOS Intel AVX2 emitted ISA requirement = %q", obj.EmittedISARequirement)
	}
	for _, want := range [][]byte{
		{0xC4, 0xC1, 0x7E, 0x6F, 0x04, 0x09},
		{0xC5, 0xFE, 0x7F, 0x04, 0x0F},
		{0x83, 0xC1, 0x20},
		{0xC5, 0xF8, 0x77},
	} {
		if !bytes.Contains(obj.Code, want) {
			t.Fatalf("macOS Intel AVX2 copy path missing % x: % x", want, obj.Code)
		}
	}
}

func TestCodegenObjectMacOSX64UsesValidatedIntelAVX512FPolicy(t *testing.T) {
	opt := intelAVX512FCodegenOptions(t)
	obj, err := CodegenObjectMacOSX64WithOptions(
		[]ir.IRFunc{
			intelAVX2CopyU8IRFunc(),
			intelMemsetZeroU8IRFunc(),
			intelMapAddI32IRFunc(),
			intelSliceSumIRFunc(),
		},
		opt,
	)
	if err != nil {
		t.Fatalf("CodegenObjectMacOSX64WithOptions: %v", err)
	}
	if obj.EmittedISARequirement != tobj.EmittedISARequirementIntelAVX512F {
		t.Fatalf("macOS Intel AVX-512F emitted ISA requirement = %q", obj.EmittedISARequirement)
	}
	for _, want := range [][]byte{
		{0x62, 0xF1, 0x7D, 0x48, 0xEF, 0xC0},
		{0x62, 0xD1, 0x7E, 0x48, 0x6F, 0x04, 0x09},
		{0x62, 0xF1, 0x7E, 0x48, 0x7F, 0x04, 0x0F},
		{0x62, 0xF2, 0x7D, 0x48, 0x58, 0xC9},
		{0x62, 0xD1, 0x7E, 0x48, 0x6F, 0x04, 0x89},
		{0x62, 0xF1, 0x7D, 0x48, 0xFE, 0xC1},
		{0x62, 0xD1, 0x7E, 0x48, 0x7F, 0x04, 0x89},
		{0x62, 0xF1, 0x75, 0x48, 0xEF, 0xC9},
		{0x62, 0xF1, 0x75, 0x48, 0xFE, 0xC8},
		{0x62, 0xF3, 0xFD, 0x48, 0x3B, 0xC8, 0x01},
		{0x83, 0xC1, 0x40},
		{0xC5, 0xF8, 0x77},
	} {
		if !bytes.Contains(obj.Code, want) {
			t.Fatalf("macOS Intel AVX-512F copy path missing % x: % x", want, obj.Code)
		}
	}
}

func writeHelloMainFunc() ir.IRFunc {
	return ir.IRFunc{
		Name:        "main",
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRStrLit, Str: []byte("hello")},
			{Kind: ir.IRWrite},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
}

func intelAVX2CodegenOptions(t *testing.T) x64.CodegenOptions {
	t.Helper()
	profile, err := x64.ResolveIntelTargetProfile(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}
	policy, err := x64.NewIntelCodegenPolicy(profile, x64.IntelISATierAVX2)
	if err != nil {
		t.Fatalf("NewIntelCodegenPolicy: %v", err)
	}
	opt, err := policy.Apply(x64.CodegenOptions{})
	if err != nil {
		t.Fatalf("IntelCodegenPolicy.Apply: %v", err)
	}
	return opt
}

func intelAVX512FCodegenOptions(t *testing.T) x64.CodegenOptions {
	t.Helper()
	profile, err := x64.ResolveIntelTargetProfile(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000806f8,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1<<5 | 1<<16,
		XCR0:         1<<0 | 1<<1 | 1<<2 | 1<<5 | 1<<6 | 1<<7,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile(AVX-512F): %v", err)
	}
	policy, err := x64.NewIntelCodegenPolicy(profile, x64.IntelISATierAVX512F)
	if err != nil {
		t.Fatalf("NewIntelCodegenPolicy(AVX-512F): %v", err)
	}
	opt, err := policy.Apply(x64.CodegenOptions{})
	if err != nil {
		t.Fatalf("IntelCodegenPolicy.Apply(AVX-512F): %v", err)
	}
	return opt
}

func intelAVX2CopyU8IRFunc() ir.IRFunc {
	return ir.IRFunc{
		Name:        "copy_u8",
		ParamSlots:  3,
		LocalSlots:  4,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRStoreLocal, Local: 3},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRCmpLtI32},
			{Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRIndexLoadU8Unchecked, ProofID: "proof:copy-loop:u8:1:1"},
			{Kind: ir.IRIndexStoreU8},
			{Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRStoreLocal, Local: 3},
			{Kind: ir.IRJmp, Label: 1},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
}

func intelMemsetZeroU8IRFunc() ir.IRFunc {
	return ir.IRFunc{
		Name:        "memset_zero_u8",
		ParamSlots:  2,
		LocalSlots:  3,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRCmpLtI32},
			{Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRIndexStoreU8, ProofID: "proof:memset-loop:u8:zero:1:1"},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRJmp, Label: 1},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
}

func intelMapAddI32IRFunc() ir.IRFunc {
	return ir.IRFunc{
		Name:        "map_i32_add1",
		ParamSlots:  2,
		LocalSlots:  4,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRCmpLtI32},
			{Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRIndexLoadI32Unchecked, ProofID: "proof:map-loop:i32:1:1"},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRStoreLocal, Local: 3},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRIndexStoreI32},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRJmp, Label: 1},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
}

func intelSliceSumIRFunc() ir.IRFunc {
	return ir.IRFunc{
		Name:        "sum",
		ParamSlots:  2,
		LocalSlots:  4,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRStoreLocal, Local: 3},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRCmpLtI32},
			{Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRIndexLoadI32Unchecked, ProofID: "proof:while:i:xs:1:1"},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRStoreLocal, Local: 3},
			{Kind: ir.IRJmp, Label: 1},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRReturn},
		},
	}
}

func hasRelocKind(relocs []tobj.Reloc, kind tobj.RelocKind) bool {
	for _, reloc := range relocs {
		if reloc.Kind == kind {
			return true
		}
	}
	return false
}

func hasSymbol(symbols []tobj.Symbol, name string, params, returns int) bool {
	for _, sym := range symbols {
		if sym.Name == name && sym.HasSignature && sym.ParamSlots == params &&
			sym.ReturnSlots == returns {
			return true
		}
	}
	return false
}
