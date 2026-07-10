package compiler

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/t4iface"
)

func TestGeneratedT4ICarriesPublicReleaseDescriptorClosureV3(t *testing.T) {
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.memory

pub func dispose(value: consume island) -> Int:
    drop(value)
    return 0

pub func raw(value: consume ptr) -> ptr:
    return value
`), "lib/memory.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if report.Schema != t4iface.InterfaceContractsSchemaV3 ||
		report.ReleaseABI != releasecontract.ReleaseABIV1 ||
		report.ReleaseDescriptorPool == nil ||
		len(report.ReleaseDescriptorPool.Descriptors) != 1 {
		t.Fatalf("generated release report = %#v", report)
	}
	for _, fn := range report.Functions {
		switch fn.Name {
		case "lib.memory.dispose":
			if len(fn.Contract.Params) != 1 ||
				fn.Contract.Params[0].ReleaseDescriptor == nil {
				t.Fatalf("dispose release contract = %#v", fn.Contract)
			}
		case "lib.memory.raw":
			if len(fn.Contract.Params) != 1 ||
				fn.Contract.Params[0].ReleaseDescriptor != nil ||
				fn.Contract.Result.ReleaseDescriptor != nil {
				t.Fatalf("raw pointer received release contract %#v", fn.Contract)
			}
		}
	}
}

func TestGeneratedT4IWithoutReleaseRefsCarriesEmptyV3ABI(t *testing.T) {
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.scalar

pub func identity(value: Int) -> Int:
    return value
`), "lib/scalar.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if report.Schema != t4iface.InterfaceContractsSchemaV3 ||
		report.ReleaseABI != releasecontract.ReleaseABIV1 ||
		report.ReleaseDescriptorPool == nil ||
		len(report.ReleaseDescriptorPool.Descriptors) != 0 {
		t.Fatalf("non-memory report = %#v", report)
	}
}

func TestGeneratedT4IReleasePoolIsConsumedAcrossModuleBoundary(t *testing.T) {
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.memory

pub func dispose(value: consume island) -> Int:
    drop(value)
    return 0
`), "lib/memory.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	iface, err := frontend.ParseFile(ifaceRaw, "lib/memory.t4i")
	if err != nil {
		t.Fatalf("ParseFile(interface): %v", err)
	}
	app, err := frontend.ParseFile([]byte(`
module app.main
import lib.memory as memory

func make_owned() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(64)

func main() -> Int
uses alloc, islands, mem:
    let value: island = make_owned()
    return memory.dispose(value)
`), "app/main.t4")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule:      "app.main",
		Files:            []*frontend.FileAST{iface, app},
		InterfaceModules: map[string]bool{"lib.memory": true},
		ByModule: map[string]*frontend.FileAST{
			"lib.memory": iface,
			"app.main":   app,
		},
	}, semantics.CheckOptions{RequireMain: true})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	sig := checked.FuncSigs["lib.memory.dispose"]
	if len(sig.ParamReleaseDescriptors) != 1 ||
		sig.ParamReleaseDescriptors[0] == nil ||
		len(checked.ReleaseDescriptors) != 1 {
		t.Fatalf(
			"imported release contract: roots=%#v pool=%#v",
			sig.ParamReleaseDescriptors,
			checked.ReleaseDescriptors,
		)
	}
}

func TestInterfaceReleaseClosureKeepsGenericChildUnsubstituted(t *testing.T) {
	index := 0
	root, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind: releasecontract.ReleaseLayoutStruct,
				ShapeID: releasecontract.ReleaseShapeDigestPrefix +
					"4444444444444444444444444444444444444444444444444444444444444444",
				Arity: 1,
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionChildren,
			},
			Children: []releasecontract.ReleaseChildV1{{
				Path:           "returned",
				TypeParamIndex: &index,
			}},
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1: %v", err)
	}
	ref := releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: root.ID,
	}
	contract, err := semantics.ProjectFunctionContractV1(
		"lib.actor.send_result",
		semantics.FuncSig{
			Generic:                 true,
			GenericArity:            1,
			Public:                  true,
			ReturnType:              "SendResult<M>",
			ReturnOwnership:         "owned",
			ReturnReleaseDescriptor: &ref,
			ReturnRegionParam:       semantics.SummaryParamNone,
			ReturnResourceParam:     semantics.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	report := t4iface.InterfaceFunctionContractsV1{
		Schema: t4iface.InterfaceContractsSchemaV3,
		Module: "lib.actor",
		Functions: []t4iface.InterfaceFunctionContractV1{{
			Name:     contract.Name,
			Digest:   contract.Digest,
			Contract: contract,
		}},
	}
	checked := &semantics.CheckedProgram{
		ReleaseABI:         releasecontract.ReleaseABIV1,
		ReleaseDescriptors: []releasecontract.ReleaseDescriptorV1{root},
	}
	if err := attachInterfaceReleaseContract(&report, checked); err != nil {
		t.Fatalf("attachInterfaceReleaseContract: %v", err)
	}
	if report.ReleaseDescriptorPool == nil ||
		len(report.ReleaseDescriptorPool.Descriptors) != 1 ||
		report.ReleaseDescriptorPool.Descriptors[0].Children[0].TypeParamIndex == nil {
		t.Fatalf("generic release closure = %#v", report.ReleaseDescriptorPool)
	}
	if err := t4iface.ValidateInterfaceContractBlock(report); err != nil {
		t.Fatalf("ValidateInterfaceContractBlock: %v", err)
	}
}
