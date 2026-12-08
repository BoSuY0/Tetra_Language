package runtimeabi_test

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	linuxx32 "tetra_language/compiler/internal/backend/linux_x32"
	linuxx64 "tetra_language/compiler/internal/backend/linux_x64"
	linuxx86 "tetra_language/compiler/internal/backend/linux_x86"
	macosx64 "tetra_language/compiler/internal/backend/macos_x64"
	wasm32wasi "tetra_language/compiler/internal/backend/wasm32_wasi"
	wasm32web "tetra_language/compiler/internal/backend/wasm32_web"
	windowsx64 "tetra_language/compiler/internal/backend/windows_x64"
	"tetra_language/compiler/internal/buildruntime/scalarrt"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestScalarTrapV1ContractAndSevenPhysicalProfilesAreExact(t *testing.T) {
	contract := runtimeabi.ScalarTrapContractV1()
	if contract.Schema != runtimeabi.ScalarTrapABISchemaV1 ||
		contract.Digest != "4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727" ||
		contract.Symbol != "__tetra_scalar_trap_v1" || contract.ParamSlots != 1 ||
		contract.ReturnSlots != 0 || !contract.NoReturn || contract.ExitEquivalent != 70 {
		t.Fatalf("scalar trap contract = %#v", contract)
	}
	if string(contract.IntegerDivideByZeroDiagnostic) !=
		"tetra: fatal scalar INTEGER_DIVIDE_BY_ZERO\n" {
		t.Fatalf("divide diagnostic = %q", contract.IntegerDivideByZeroDiagnostic)
	}
	want := map[string]string{
		"linux-x64":   "8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521",
		"windows-x64": "4cd25f614a87e8cd39ff1af3058a6ed4c0a9a96f5c07b6f76b16609a051aa1cf",
		"macos-x64":   "94649934257980b69c4ea970fe07c6dba509fb5651544e370b2a890fcf5983f0",
		"linux-x32":   "ca01d3c0d1e3efbd674a920d9cd5472f840e00d6b3267d62a794ed14c9696eec",
		"linux-x86":   "ef85fadedcd0af1d2c3be96f218acacb271e726dcbc843819f37ca2494485762",
		"wasm32-wasi": "0c29ad8338f251903c975f4310497e6aa4611470fe6586b6429a20e1fe581694",
		"wasm32-web":  "59ba6ba955a3edf8d8f20247216b818c5c6eabd32299f3e478e54f6b4274a417",
	}
	for target, digest := range want {
		profile, err := runtimeabi.ScalarPhysicalABIForTargetV1(target)
		if err != nil {
			t.Fatalf("ScalarPhysicalABIForTargetV1(%s): %v", target, err)
		}
		if profile.Digest != digest || profile.SourceSemanticsDigest !=
			"c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e" ||
			profile.TrapABIDigest != contract.Digest {
			t.Fatalf("profile %s = %#v", target, profile)
		}
	}
	if _, err := runtimeabi.ScalarPhysicalABIForTargetV1("linux-arm64"); err == nil {
		t.Fatalf("accepted unowned scalar target")
	}
}

func TestIntegerABILinuxX64SlotsNormalizeAndRejectHighBits(t *testing.T) {
	for _, tc := range []struct {
		kind runtimeabi.ScalarKindV1
		bits uint64
	}{
		{runtimeabi.ScalarIntV1, 0x80000000},
		{runtimeabi.ScalarU32V1, 0xffffffff},
		{runtimeabi.ScalarI64V1, 0xffffffffffffffff},
	} {
		slot, err := runtimeabi.EncodeLinuxX64ScalarSlotV1(tc.kind, tc.bits)
		if err != nil {
			t.Fatalf("encode %s: %v", tc.kind, err)
		}
		got, err := runtimeabi.DecodeLinuxX64ScalarSlotV1(tc.kind, slot)
		if err != nil || got != tc.bits {
			t.Fatalf("round trip %s = %#x, %v", tc.kind, got, err)
		}
		if tc.kind != runtimeabi.ScalarI64V1 && binary.LittleEndian.Uint32(slot[4:]) != 0 {
			t.Fatalf("%s high bits are nonzero: %x", tc.kind, slot)
		}
	}
	for _, high := range []uint32{1, 0x80000000, 0xffffffff} {
		var slot [8]byte
		binary.LittleEndian.PutUint32(slot[:4], 7)
		binary.LittleEndian.PutUint32(slot[4:], high)
		for _, kind := range []runtimeabi.ScalarKindV1{
			runtimeabi.ScalarIntV1,
			runtimeabi.ScalarU32V1,
		} {
			if _, err := runtimeabi.DecodeLinuxX64ScalarSlotV1(kind, slot); err == nil ||
				!strings.Contains(err.Error(), "ABI_MISMATCH") {
				t.Fatalf("decode %s accepted high bits %#x: %v", kind, high, err)
			}
		}
	}
}

func TestScalarTrapV1LinuxX64ObjectAndProviderSelection(t *testing.T) {
	obj, err := scalarrt.BuildLinuxX64Object()
	if err != nil {
		t.Fatalf("BuildLinuxX64Object: %v", err)
	}
	if err := scalarrt.ValidateObject(obj); err != nil {
		t.Fatalf("ValidateObject: %v", err)
	}
	if obj.Target != "linux-x64" || obj.Module != runtimeabi.ScalarTrapRuntimeModuleV1 ||
		len(obj.Code) == 0 || len(obj.Symbols) != 1 {
		t.Fatalf("scalar runtime object = %#v", obj)
	}
	sym := obj.Symbols[0]
	contract := runtimeabi.ScalarTrapContractV1()
	if sym.Name != contract.Symbol || !sym.HasSignature || sym.ParamSlots != 1 ||
		sym.ReturnSlots != 0 || !sym.HasContractDigest ||
		sym.ContractDigest != contract.DigestBytes {
		t.Fatalf("scalar trap symbol = %#v", sym)
	}

	reference := &tobj.Object{
		Target: "linux-x64",
		Module: "app",
		Code:   []byte{0xe8, 0, 0, 0, 0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name:         "main",
			Offset:       0,
			HasSignature: true,
		}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32,
			At:   1,
			Name: contract.Symbol,
		}},
	}
	selected, err := scalarrt.SelectProvider("linux-x64", []*tobj.Object{reference})
	if err != nil {
		t.Fatalf("SelectProvider: %v", err)
	}
	if len(selected) != 2 || selected[0] != reference {
		t.Fatalf("selected objects = %#v", selected)
	}
	if _, err := scalarrt.SelectProvider("windows-x64", []*tobj.Object{reference}); err == nil {
		t.Fatalf("selected Linux scalar provider for Windows")
	}
}

func TestScalarTrapV1AllNativeProvidersCarryReturnedDiagnosticGuards(t *testing.T) {
	contract := runtimeabi.ScalarTrapContractV1()
	builders := map[string]func() (*tobj.Object, error){
		"linux-x64":   scalarrt.BuildLinuxX64Object,
		"windows-x64": scalarrt.BuildWindowsX64Object,
		"macos-x64":   scalarrt.BuildMacOSX64Object,
		"linux-x32":   scalarrt.BuildLinuxX32Object,
		"linux-x86":   scalarrt.BuildLinuxX86Object,
	}
	returnedOffset := uint32(len(contract.UnknownCodeDiagnostic) +
		len(contract.IntegerDivideByZeroDiagnostic))
	for target, build := range builders {
		t.Run(target, func(t *testing.T) {
			obj, err := build()
			if err != nil {
				t.Fatalf("build provider: %v", err)
			}
			if err := scalarrt.ValidateObject(obj); err != nil {
				t.Fatalf("validate provider: %v", err)
			}
			returnedRefs := 0
			for _, reloc := range obj.Relocs {
				if reloc.Addend == returnedOffset {
					returnedRefs++
				}
			}
			if returnedRefs != 2 {
				t.Fatalf("returned diagnostic refs = %d, want 2: %#v", returnedRefs, obj.Relocs)
			}
			selected, err := scalarrt.SelectProvider(target, []*tobj.Object{{
				Target: target,
				Module: "app",
				Code:   []byte{0},
				Relocs: []tobj.Reloc{{Name: contract.Symbol}},
			}})
			if err != nil || len(selected) != 2 || selected[1].Target != target {
				t.Fatalf("SelectProvider(%s) = %#v, %v", target, selected, err)
			}
		})
	}

	obj, err := scalarrt.BuildLinuxX64Object()
	if err != nil {
		t.Fatalf("BuildLinuxX64Object: %v", err)
	}
	obj.Data[len(obj.Data)-1] ^= 1
	if err := scalarrt.ValidateObject(obj); err == nil ||
		!strings.Contains(err.Error(), "diagnostic data mismatch") {
		t.Fatalf("accepted mutated diagnostic data: %v", err)
	}
}

func TestScalarTrapV1AllTargetCodegenCarriesTrapAndPostCallGuard(t *testing.T) {
	funcs := scalarTrapIRProgramV1()
	contract := runtimeabi.ScalarTrapContractV1()
	nativeBuilders := map[string]func([]ir.IRFunc) (*tobj.Object, error){
		"linux-x64":   linuxx64.CodegenObjectLinuxX64,
		"windows-x64": windowsx64.CodegenObjectWindowsX64,
		"macos-x64":   macosx64.CodegenObjectMacOSX64,
		"linux-x32":   linuxx32.CodegenObjectLinuxX32,
		"linux-x86":   linuxx86.CodegenObjectLinuxX86,
	}
	for target, build := range nativeBuilders {
		t.Run(target, func(t *testing.T) {
			obj, err := build(funcs)
			if err != nil {
				t.Fatalf("codegen: %v", err)
			}
			guardData := obj.RData
			guardRelocKind := tobj.RelocRDataDisp32
			if target == "linux-x86" {
				guardData = obj.Data
				guardRelocKind = tobj.RelocDataAbs32
			}
			if !bytes.Contains(guardData, contract.ReturnedDiagnostic) {
				t.Fatalf("post-call returned diagnostic missing from immutable object data")
			}
			trapCalls := 0
			returnedDataRefs := 0
			returnedOffset := uint32(bytes.Index(guardData, contract.ReturnedDiagnostic))
			for _, reloc := range obj.Relocs {
				if reloc.Name == contract.Symbol && reloc.Kind == tobj.RelocCallRel32 {
					trapCalls++
				}
				if reloc.Name == "" && reloc.Addend == returnedOffset &&
					reloc.Kind == guardRelocKind {
					returnedDataRefs++
				}
			}
			if trapCalls == 0 || returnedDataRefs == 0 {
				t.Fatalf(
					"trap/guard relocs = trap %d returned %d: %#v",
					trapCalls,
					returnedDataRefs,
					obj.Relocs,
				)
			}
		})
	}

	wasiObj, err := wasm32wasi.CodegenObject(funcs, "main")
	if err != nil {
		t.Fatalf("WASI codegen: %v", err)
	}
	wasi, err := wasm32wasi.LinkObject(wasiObj)
	if err != nil {
		t.Fatalf("WASI link: %v", err)
	}
	assertWASIScalarTrapV1(t, wasi, uint32(2+len(funcs)))

	webObj, err := wasm32web.CodegenObject(funcs, "main")
	if err != nil {
		t.Fatalf("Web codegen: %v", err)
	}
	web, err := wasm32web.LinkObject(webObj)
	if err != nil {
		t.Fatalf("Web link: %v", err)
	}
	assertWasmScalarTrapV1(t, web)
	loader := wasm32web.LoaderModule("app.wasm")
	for _, want := range [][]byte{
		[]byte(`"tetra.runtime": createScalarRuntimeV1()`),
		[]byte(`scalar_trap_v1(code)`),
		[]byte(`tetra: fatal scalar INTEGER_DIVIDE_BY_ZERO\n`),
		[]byte(`tetra: fatal scalar ABI_MISMATCH\n`),
		[]byte(`this.exitEquivalent = TETRA_SCALAR_TRAP_EXIT_EQUIVALENT`),
	} {
		if !bytes.Contains(loader, want) {
			t.Fatalf("Web loader missing scalar runtime contract %q", want)
		}
	}
}

func scalarTrapIRProgramV1() []ir.IRFunc {
	return []ir.IRFunc{{
		Name: "main", LocalSlots: 0, ReturnSlots: 1,
		ReturnScalarKinds: []ir.IRScalarKindV1{ir.IRScalarI32V1},
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 7},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRDivI32},
			{Kind: ir.IRReturn},
		},
	}}
}

func assertWASIScalarTrapV1(t *testing.T, module []byte, index uint32) {
	t.Helper()
	if index >= 128 {
		t.Fatal("fixture no longer has a one-byte scalar trap index")
	}
	if bytes.Contains(module, []byte("tetra.runtime")) {
		t.Fatal("WASI must not require a private host import")
	}
	contract := runtimeabi.ScalarTrapContractV1()
	for _, want := range [][]byte{
		[]byte(contract.Symbol),
		contract.IntegerDivideByZeroDiagnostic,
		contract.UnknownCodeDiagnostic,
		{0x10, byte(index), 0x00}, // call the in-module trap, then unreachable
	} {
		if !bytes.Contains(module, want) {
			t.Fatalf("WASI scalar trap contract missing bytes %x", want)
		}
	}
}

func assertWasmScalarTrapV1(t *testing.T, module []byte) {
	t.Helper()
	for _, want := range [][]byte{
		[]byte("tetra.runtime"),
		[]byte("scalar_trap_v1"),
		{0x10, 0x02, 0x00}, // call import index 2, then unreachable
	} {
		if !bytes.Contains(module, want) {
			t.Fatalf("Wasm scalar trap contract missing bytes %x", want)
		}
	}
}

func TestObjectRequirementV1DerivesFromTypedIRAndPreservesLTOInputs(t *testing.T) {
	base, err := tobj.DeriveObjectRequirementsV1("linux-x64", nil)
	if err != nil {
		t.Fatalf("derive baseline: %v", err)
	}
	for _, kind := range []tobj.ObjectContractKindV1{
		tobj.ObjectContractScalarSourceV1,
		tobj.ObjectContractScalarPhysicalV1,
		tobj.ObjectContractRegistrySchemaV1,
		tobj.ObjectContractScalarTrapABIV1,
	} {
		if !base.HasRow(kind) {
			t.Fatalf("baseline missing row %d: %#v", kind, base)
		}
	}

	plainNameOnly, err := tobj.DeriveObjectRequirementsV1("linux-x64", []ir.IRFunc{{
		Name: "fake",
		Instrs: []ir.IRInstr{{
			Kind: ir.IRCall,
			Name: "__tetra_actor_runtime_spelling_is_not_authority",
		}},
	}})
	if err != nil {
		t.Fatalf("derive name-only profile: %v", err)
	}
	if plainNameOnly.Requirements != 0 {
		t.Fatalf("requirements inferred from symbol spelling: %#v", plainNameOnly)
	}

	typed, err := tobj.DeriveObjectRequirementsV1("linux-x64", []ir.IRFunc{{
		Name: "typed",
		Instrs: []ir.IRInstr{{
			Kind:            ir.IRCall,
			Name:            "opaque_target",
			RequirementUses: ir.IRRequirementActorTaskOperation,
		}},
	}})
	if err != nil {
		t.Fatalf("derive typed actor profile: %v", err)
	}
	if !typed.HasRequirement(tobj.ObjectRequirementActorRuntimeIntegratedV1) ||
		!typed.HasRequirement(tobj.ObjectRequirementUsesMemoryV1) ||
		!typed.HasRequirement(tobj.ObjectRequirementStructuredScopeV1) ||
		!typed.HasRow(tobj.ObjectContractActorRuntimeIntegratedV1) {
		t.Fatalf("typed actor requirement closure = %#v", typed)
	}

	memory, err := tobj.DeriveObjectRequirementsV1("linux-x64", []ir.IRFunc{{
		Name:   "memory",
		Instrs: []ir.IRInstr{{Kind: ir.IRAllocBytes}},
	}})
	if err != nil {
		t.Fatalf("derive memory profile: %v", err)
	}
	merged, err := tobj.MergeObjectRequirementProfilesV1(base, typed, memory)
	if err != nil {
		t.Fatalf("merge profiles: %v", err)
	}
	for _, row := range typed.Rows {
		if !merged.HasRow(row.Kind) {
			t.Fatalf("LTO merge erased typed dependency row %d", row.Kind)
		}
	}
	for _, row := range memory.Rows {
		if !merged.HasRow(row.Kind) {
			t.Fatalf("LTO merge erased memory dependency row %d", row.Kind)
		}
	}
	tampered := typed
	tampered.Rows = append(
		[]tobj.ObjectRequirementRowIdentityV1(nil),
		typed.Rows[:len(typed.Rows)-1]...,
	)
	if _, err := tobj.MergeObjectRequirementProfilesV1(base, tampered); err == nil ||
		!strings.Contains(err.Error(), "digest-row identity set") {
		t.Fatalf("LTO merge accepted erased dependency row: %v", err)
	}
	if _, err := tobj.DeriveObjectRequirementsV1("linux-x64", []ir.IRFunc{{
		Name: "unknown-bit",
		Instrs: []ir.IRInstr{{
			Kind:            ir.IRCall,
			RequirementUses: ir.IRRequirementUseV1(1 << 63),
		}},
	}}); err == nil || !strings.Contains(err.Error(), "unknown typed IR requirement bits") {
		t.Fatalf("typed requirement derivation accepted unknown bit: %v", err)
	}
}

func TestIntegerABICallABIV3RejectsExternalUsesMemAndOldSchemaIdentity(t *testing.T) {
	ownerTokens, err := callabi.NewOwnerTokenABIContractV1(nil)
	if err != nil {
		t.Fatalf("owner tokens: %v", err)
	}
	v3, err := callabi.DeriveLinuxX64CallABIV3(callabi.LinuxX64CallABIRequestV3{
		LogicalFunctionContractDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		OwnerTokens:                   ownerTokens,
		RequiresMemDomain:             true,
	})
	if err != nil {
		t.Fatalf("derive v3: %v", err)
	}
	if err := callabi.ValidateLinuxX64CallABIV3(v3); err != nil {
		t.Fatalf("validate v3: %v", err)
	}
	if v3.Digest == "" || strings.Contains(v3.Digest, callabi.LinuxX64CallABISchemaV2) {
		t.Fatalf("v3 identity aliases v2: %#v", v3)
	}
	if err := callabi.ValidateExternalMemoryCallABIV3(true, []string{"mem"}); err == nil {
		t.Fatalf("accepted exported uses-mem function")
	}
}
