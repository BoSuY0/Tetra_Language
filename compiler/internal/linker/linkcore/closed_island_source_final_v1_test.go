package linkcore

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64core"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func closedIslandSourceObjectFixtureV1(
	t *testing.T,
) (*tobj.Object, x64obj.P68InstructionInventoryV3) {
	t.Helper()
	return closedIslandSourceCallObjectFixtureV1(t, runtimeabi.MemoryRuntimeIslandNewV2Symbol)
}

func closedIslandSourceCallObjectFixtureV1(
	t *testing.T, name string,
) (*tobj.Object, x64obj.P68InstructionInventoryV3) {
	t.Helper()
	functions := []ir.IRFunc{{Name: "main"}}
	emit := func(e *x64.Emitter, _ ir.IRFunc, _ *[][]byte,
		_ *[]x64obj.LeaPatch, calls *[]x64obj.CallPatch,
		_ *[]x64obj.ImportPatch, _ x64.CodegenOptions) error {
		e.Emit(0xe8, 0, 0, 0, 0, 0xc3)
		*calls = append(*calls, x64obj.CallPatch{
			At: 1, Name: name,
			Kind: x64obj.PatchCallRel32,
		})
		return nil
	}
	object, witness, err := x64obj.BuildObjectWithDataPrefixAndCodeWitnessV3(
		functions, nil, emit, x64.CodegenOptions{}, x64obj.Options{},
	)
	if err != nil {
		t.Fatal(err)
	}
	instruction, err := witness.InspectInstructionSitesV3(object)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	object.Module = "app.main"
	object.Target = "linux-x64"
	object.RequirementProfile = &profile
	return object, instruction
}

func closedIslandInputFixtureV1(t *testing.T) ([]*tobj.Object, ClosedIslandLinkOriginV1) {
	t.Helper()
	source, instruction := closedIslandSourceObjectFixtureV1(t)
	sourceWire, err := tobj.MarshalObject(source)
	if err != nil {
		t.Fatal(err)
	}
	sourceOrigin, err := CaptureClosedIslandSourceObjectV1(
		source.Module,
		source,
		sourceWire,
		instruction,
	)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	generated := &tobj.Object{Target: "linux-x64", Module: "generated",
		Code: []byte{0xc3}, RequirementProfile: &profile,
		Symbols: []tobj.Symbol{{Name: "generated", Section: tobj.SymbolSectionCodeV1}}}
	generatedOrigin, err := CaptureClosedIslandGeneratedObjectV1(generated)
	if err != nil {
		t.Fatal(err)
	}
	provider := runtimeTrustProviderFixtureV1(t)
	providerOrigin, err := CaptureClosedIslandGeneratedObjectV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	return []*tobj.Object{source, generated, provider}, ClosedIslandLinkOriginV1{
		Sources:   []ClosedIslandSourceObjectV1{sourceOrigin},
		Generated: []ClosedIslandGeneratedObjectV1{generatedOrigin, providerOrigin},
	}
}

func TestClosedIslandInputBindsExactOrderAndFinalProviderV1(t *testing.T) {
	objects, origin := closedIslandInputFixtureV1(t)
	if err := ValidateClosedIslandInputV1(objects, origin); err != nil {
		t.Fatal(err)
	}
	t.Run("source and generated reorder", func(t *testing.T) {
		wrong := append([]*tobj.Object(nil), objects...)
		wrong[0], wrong[1] = wrong[1], wrong[0]
		if err := ValidateClosedIslandInputV1(wrong, origin); err == nil {
			t.Fatal("reordered inputs passed")
		}
	})
	t.Run("provider not final", func(t *testing.T) {
		wrong := append([]*tobj.Object(nil), objects...)
		wrong[1], wrong[2] = wrong[2], wrong[1]
		if err := ValidateClosedIslandInputV1(wrong, origin); err == nil {
			t.Fatal("provider position passed")
		}
	})
	t.Run("substituted provider pointer", func(t *testing.T) {
		wrong := append([]*tobj.Object(nil), objects...)
		wrong[2] = runtimeTrustProviderFixtureV1(t)
		if err := ValidateClosedIslandInputV1(wrong, origin); err == nil {
			t.Fatal("copied provider passed")
		}
	})
	t.Run("duplicate module", func(t *testing.T) {
		wrong := append([]*tobj.Object(nil), objects...)
		wrong[1].Module = objects[0].Module
		if err := ValidateClosedIslandInputV1(wrong, origin); err == nil {
			t.Fatal("duplicate module passed")
		}
		wrong[1].Module = "generated"
	})
	t.Run("mutated full provider wire", func(t *testing.T) {
		objects[2].Code[0] ^= 1
		if err := ValidateClosedIslandInputV1(objects, origin); err == nil {
			t.Fatal("mutated provider passed")
		}
		objects[2].Code[0] ^= 1
	})
}

func closedIslandFinalFixtureV1(
	t *testing.T,
) (*Result, *RuntimeTrustLinkOutputV1, ClosedIslandLinkOriginV1) {
	t.Helper()
	return closedIslandFinalCallFixtureV1(t, runtimeabi.MemoryRuntimeIslandNewV2Symbol)
}

func closedIslandFinalCallFixtureV1(
	t *testing.T, name string,
) (*Result, *RuntimeTrustLinkOutputV1, ClosedIslandLinkOriginV1) {
	t.Helper()
	source, instruction := closedIslandSourceCallObjectFixtureV1(t, name)
	sourceWire, err := tobj.MarshalObject(source)
	if err != nil {
		t.Fatal(err)
	}
	sourceOrigin, err := CaptureClosedIslandSourceObjectV1(
		source.Module,
		source,
		sourceWire,
		instruction,
	)
	if err != nil {
		t.Fatal(err)
	}
	provider := runtimeTrustProviderFixtureV1(t)
	providerOrigin, err := CaptureClosedIslandGeneratedObjectV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := memrt.BuildLinuxX64IslandConsumerObject()
	if err != nil {
		t.Fatal(err)
	}
	consumerOrigin, err := CaptureClosedIslandGeneratedObjectV1(consumer)
	if err != nil {
		t.Fatal(err)
	}
	var providerSymbol tobj.Symbol
	for _, symbol := range consumer.Symbols {
		if symbol.Name == runtimeabi.MemoryRuntimeIslandNewV2Symbol {
			providerSymbol = symbol
			break
		}
	}
	if providerSymbol.Name == "" {
		t.Fatal("Island consumer lacks new")
	}
	codeBase := 16
	consumerBase := 32
	text := make([]byte, consumerBase+len(consumer.Code))
	copy(text[codeBase:], source.Code)
	copy(text[consumerBase:], consumer.Code)
	symbols := map[string]int{"main": codeBase}
	for _, symbol := range consumer.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			symbols[symbol.Name] = consumerBase + int(symbol.Offset)
		}
	}
	result := &Result{
		Text:         text,
		Symbols:      symbols,
		RDataSymbols: map[string]int{}, DataSymbols: map[string]int{},
		runtimeTrustOrdinary: &runtimeTrustOrdinaryBindingV1{
			providerSymbols: map[string]tobj.Symbol{},
		},
	}
	result.p68OriginLedgerV3, err = captureP68OriginLedgerV3(result,
		[]*tobj.Object{source, consumer}, map[*tobj.Object]p68ObjectPlacementV3{
			source:   {codeBase: codeBase, bssBase: -1},
			consumer: {codeBase: consumerBase, bssBase: -1},
		})
	if err != nil {
		t.Fatal(err)
	}
	providerBase := len(text) + 16
	coordinatorBase := providerBase + len(provider.Code) + 16
	finalCode := make([]byte, coordinatorBase+16)
	copy(finalCode, text)
	target := consumerBase + int(providerSymbol.Offset)
	binary.LittleEndian.PutUint32(finalCode[codeBase+1:codeBase+5],
		uint32(int32(target-(codeBase+1+4))))
	linked := &RuntimeTrustLinkOutputV1{
		Profile:              runtimeobjecttrust.ProfileStandalone,
		OriginRegistryClosed: true,
		Code:                 finalCode,
		Layout: RuntimeTrustSectionLayoutV1{
			ProviderCodeOffset:    providerBase,
			CoordinatorCodeOffset: coordinatorBase,
			CodeBytes:             len(finalCode),
		},
	}
	return result, linked, ClosedIslandLinkOriginV1{
		Sources:   []ClosedIslandSourceObjectV1{sourceOrigin},
		Generated: []ClosedIslandGeneratedObjectV1{consumerOrigin, providerOrigin},
	}
}

func TestClosedIslandFinalSourceExactPatchAndPlacementV1(t *testing.T) {
	result, linked, origin := closedIslandFinalFixtureV1(t)
	observe := func() error {
		return ObserveClosedIslandSourceFinalV1(result, linked, origin,
			0x401000, 0x404000, 0x406000)
	}
	if err := observe(); err != nil {
		t.Fatal(err)
	}
	t.Run("post relocation CALL substitution", func(t *testing.T) {
		linked.Code[17] ^= 1
		if err := observe(); err == nil {
			t.Fatal("changed final CALL target passed")
		}
		linked.Code[17] ^= 1
	})
	t.Run("unpatched byte mutation", func(t *testing.T) {
		linked.Code[21] ^= 1
		if err := observe(); err == nil {
			t.Fatal("changed final source Code passed")
		}
		linked.Code[21] ^= 1
	})
	t.Run("foreign ledger object", func(t *testing.T) {
		original := result.p68OriginLedgerV3.entries[0].object
		result.p68OriginLedgerV3.entries[0].object = &tobj.Object{}
		if err := observe(); err == nil {
			t.Fatal("foreign placement passed")
		}
		result.p68OriginLedgerV3.entries[0].object = original
	})
	t.Run("source relocation mutation", func(t *testing.T) {
		original := origin.Sources[0].object.Relocs[0].Addend
		origin.Sources[0].object.Relocs[0].Addend = 1
		if err := observe(); err == nil {
			t.Fatal("post-capture relocation mutation passed")
		}
		origin.Sources[0].object.Relocs[0].Addend = original
	})
}

func TestClosedIslandFinalSourceForeignCallNamesSymbolV1(t *testing.T) {
	for _, name := range []string{
		"__tetra_foreign_private_call",
		runtimeabi.ScalarTrapSymbolV1,
		runtimeabi.MemoryRuntimeInitV2Symbol,
	} {
		for _, selected := range []bool{false, true} {
			profile := "ordinary"
			if selected {
				profile = "selected provider"
			}
			for _, explicit := range []bool{false, true} {
				lane := "Auto"
				if explicit {
					lane = "V2"
				}
				t.Run(name+"/"+profile+"/"+lane, func(t *testing.T) {
					result, linked, origin := closedIslandFinalCallFixtureV1(t, name)
					origin.ExplicitMemoryRuntimeV2 = explicit
					if selected {
						result.runtimeTrustOrdinary.providerSymbols[name] = tobj.Symbol{
							Name: name, Section: tobj.SymbolSectionCodeV1,
						}
					}
					err := ObserveClosedIslandSourceFinalV1(result, linked, origin,
						0x401000, 0x404000, 0x406000)
					want := "closed Island source has a foreign private CALL"
					if explicit {
						want += " \"" + name + "\""
					}
					if err == nil || err.Error() != want {
						t.Fatalf("foreign CALL diagnostic = %v, want %q", err, want)
					}
				})
			}
		}
	}
}

func TestClosedIslandTerminalBudgetEmitterV2(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*ir.IRFunc, *x64.CodegenOptions)
		inline bool
	}{
		{"exact-handler", func(*ir.IRFunc, *x64.CodegenOptions) {}, true},
		{"auto-native-authority", func(fn *ir.IRFunc, _ *x64.CodegenOptions) {
			fn.ExplicitMemoryRuntimeV2 = false
		}, false},
		{"legacy-lane", func(fn *ir.IRFunc, _ *x64.CodegenOptions) {
			fn.NativeIslandCapabilityV2 = false
		}, false},
		{"no-budget", func(fn *ir.IRFunc, _ *x64.CodegenOptions) {
			fn.Policy.HasBudget = false
		}, false},
		{"different-failure-label", func(fn *ir.IRFunc, _ *x64.CodegenOptions) {
			fn.Policy.FailLabel = 8
		}, false},
		{"different-code", func(fn *ir.IRFunc, _ *x64.CodegenOptions) {
			fn.Instrs[4].Imm = 1
		}, false},
		{"not-terminal", func(fn *ir.IRFunc, _ *x64.CodegenOptions) {
			fn.Instrs[6] = ir.IRInstr{Kind: ir.IRReturn}
		}, false},
		{"ordinary-heap", func(fn *ir.IRFunc, _ *x64.CodegenOptions) {
			fn.Instrs[1] = ir.IRInstr{Kind: ir.IRStoreLocal, Local: 0}
		}, false},
		{"verified-result-relay", func(fn *ir.IRFunc, _ *x64.CodegenOptions) {
			closedIslandBudgetRelayFixtureV2(fn)
		}, true},
		{"auto-result-relay", func(fn *ir.IRFunc, _ *x64.CodegenOptions) {
			closedIslandBudgetRelayFixtureV2(fn)
			fn.ExplicitMemoryRuntimeV2 = false
		}, false},
		{"relay-missing-binding", func(fn *ir.IRFunc, _ *x64.CodegenOptions) {
			closedIslandBudgetRelayFixtureV2(fn)
			fn.Instrs[3].IslandResultPlansV2[0].Plan.BindingID = ""
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := ir.IRFunc{Name: "main", LocalSlots: 1, NativeIslandCapabilityV2: true,
				ExplicitMemoryRuntimeV2: true,
				Policy:                  ir.IRPolicy{HasBudget: true, Budget: 1, BudgetLocal: 0, FailLabel: 7},
				Instrs: []ir.IRInstr{
					{Kind: ir.IRConstI32}, {Kind: ir.IRIslandFree}, {Kind: ir.IRReturn},
					{Kind: ir.IRLabel, Label: 7}, {Kind: ir.IRConstI32, Imm: 0x5001},
					{Kind: ir.IRCall, Name: runtimeabi.ScalarTrapSymbolV1, ArgSlots: 1},
					{Kind: ir.IRJmp, Label: 7},
				}}
			opt := x64.CodegenOptions{DisableMachinePaths: true}
			tc.change(&fn, &opt)
			object, witness, err := x64obj.BuildObjectWithDataPrefixAndCodeWitnessV3(
				[]ir.IRFunc{fn}, nil, x64core.NewEmitFunc(x64abi.LinuxSysV()),
				opt, x64obj.Options{},
			)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := witness.InspectInstructionSitesV3(object); err != nil {
				t.Fatal(err)
			}
			foreign := 0
			for _, reloc := range object.Relocs {
				if reloc.Kind == tobj.RelocCallRel32 && reloc.Name == runtimeabi.ScalarTrapSymbolV1 {
					foreign++
				}
			}
			if (foreign == 0) != tc.inline {
				t.Fatalf("scalar trap CALL count = %d, inline = %t", foreign, tc.inline)
			}
			if tc.inline {
				if !bytes.Contains(object.RData, runtimeabi.ScalarTrapContractV1().UnknownCodeDiagnostic) ||
					!bytes.Contains(object.Code, []byte{0xb8, 0xe7, 0, 0, 0, 0x0f, 0x05, 0x0f, 0x0b}) {
					t.Fatal("Island-local budget trap lost its diagnostic, exit_group or UD2 guard")
				}
			}
		})
	}
}

func closedIslandBudgetRelayFixtureV2(fn *ir.IRFunc) {
	fn.ReturnSlots = 1
	fn.Instrs[1] = ir.IRInstr{Kind: ir.IRStoreLocal, Local: 0}
	fn.Instrs[2].IslandResultPlansV2 = []ir.IRIslandResultPlanV2{{Slot: 0,
		Plan: ir.IRReleasePlanRefV1{PlanID: "plan", PlanDigest: "digest",
			ActionID: "action", ActionSource: "source", Role: "transfer",
			BindingID: "binding", BindingDigest: "binding-digest", DescriptorID: "descriptor",
			DescriptorAction: "release_island", EarlyReleaseSafe: true}}}
	tail := append([]ir.IRInstr{{Kind: ir.IRConstI32}}, fn.Instrs[2:]...)
	fn.Instrs = append(fn.Instrs[:2], tail...)
}
