package compiler

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/t4iface"
)

func TestGeneratedT4ICarriesPublicReleaseDescriptorClosureV4(t *testing.T) {
	t.Parallel()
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
	if report.Schema != t4iface.InterfaceContractsSchemaV6 ||
		report.OwnerTokenABI != callabi.OwnerTokenABIContractSchemaV1 ||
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

func TestGeneratedT4ICarriesOwnedAllocationSliceReleaseRefs(t *testing.T) {
	t.Parallel()
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.buffers

pub func make_bytes() -> []u8
uses alloc, mem:
    return core.make_u8(4)

pub func dispose_words(value: consume []u16) -> Int:
    drop(value)
    return 0

pub func borrow_ints(value: borrow []i32) -> Int:
    return value.len

pub func make_flags() -> []bool
uses alloc, mem:
    return core.make_bool(4)
`), "lib/buffers.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if report.ReleaseDescriptorPool == nil ||
		len(report.ReleaseDescriptorPool.Descriptors) != 3 {
		t.Fatalf("slice release descriptor closure = %#v", report.ReleaseDescriptorPool)
	}
	for _, fn := range report.Functions {
		switch fn.Name {
		case "lib.buffers.make_bytes":
			if fn.Contract.Result.ReleaseDescriptor == nil {
				t.Fatalf("make_bytes release contract = %#v", fn.Contract)
			}
		case "lib.buffers.dispose_words":
			if len(fn.Contract.Params) != 1 ||
				fn.Contract.Params[0].ReleaseDescriptor == nil {
				t.Fatalf("dispose_words release contract = %#v", fn.Contract)
			}
		case "lib.buffers.borrow_ints":
			if len(fn.Contract.Params) != 1 ||
				fn.Contract.Params[0].ReleaseDescriptor != nil {
				t.Fatalf("borrow_ints received release authority: %#v", fn.Contract)
			}
		case "lib.buffers.make_flags":
			if fn.Contract.Result.ReleaseDescriptor == nil {
				t.Fatalf("make_flags release contract = %#v", fn.Contract)
			}
		}
	}
}

func TestGeneratedGenericOwnedSliceConsumeT4IParity(t *testing.T) {
	t.Parallel()
	source := []byte(`
module lib.generic_buffers

pub func dispose<T>(tag: T, value: consume []u8) -> Int:
    drop(value)
    return 0
`)
	sourceFile, err := frontend.ParseFile(source, "lib/generic_buffers.t4")
	if err != nil {
		t.Fatalf("ParseFile(source): %v", err)
	}
	sourceChecked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: "lib.generic_buffers",
		Files:       []*frontend.FileAST{sourceFile},
		ByModule: map[string]*frontend.FileAST{
			"lib.generic_buffers": sourceFile,
		},
	}, semantics.CheckOptions{RequireMain: false})
	if err != nil {
		t.Fatalf("CheckWorldOpt(source): %v", err)
	}
	sourceSig := sourceChecked.FuncSigs["lib.generic_buffers.dispose"]
	if len(sourceSig.ParamReleaseDescriptors) != 2 ||
		sourceSig.ParamReleaseDescriptors[1] == nil {
		t.Fatalf("checked generic release signature = %#v", sourceSig)
	}
	projected, err := interfaceFunctionContractsFromChecked(
		sourceFile,
		sourceChecked,
	)
	if err != nil {
		t.Fatalf("interfaceFunctionContractsFromChecked: %v", err)
	}
	if len(projected.Functions) != 1 ||
		len(projected.Functions[0].Contract.Params) != 2 ||
		projected.Functions[0].Contract.Params[1].ReleaseDescriptor == nil {
		t.Fatalf("projected generic release contract = %#v", projected)
	}
	surfaceFile, err := frontend.ParseFile(source, "lib/generic_buffers.t4")
	if err != nil {
		t.Fatalf("ParseFile(surface): %v", err)
	}
	surfaceProjected, err := interfaceFunctionContractsFromChecked(
		surfaceFile,
		sourceChecked,
	)
	if err != nil {
		t.Fatalf("surface interfaceFunctionContractsFromChecked: %v", err)
	}
	if len(surfaceProjected.Functions) != 1 ||
		len(surfaceProjected.Functions[0].Contract.Params) != 2 ||
		surfaceProjected.Functions[0].Contract.Params[1].ReleaseDescriptor == nil {
		t.Fatalf("surface generic release contract = %#v", surfaceProjected)
	}
	surfaceRef := surfaceProjected.Functions[0].Contract.Params[1].ReleaseDescriptor
	if surfaceRef.Kind != releasecontract.DescriptorRefConcrete ||
		surfaceRef.DescriptorID == "" {
		t.Fatalf("surface generic release ref = %#v", surfaceRef)
	}
	if _, err := t4iface.EncodeInterfaceContractBlock(surfaceProjected); err != nil {
		t.Fatalf(
			"EncodeInterfaceContractBlock(surface): %v; ref=%#v pool=%#v",
			err,
			surfaceRef,
			surfaceProjected.ReleaseDescriptorPool,
		)
	}
	raw, err := GenerateInterfaceFromSource(source, "lib/generic_buffers.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 1 || !report.Functions[0].Contract.Generic ||
		report.Functions[0].Contract.GenericArity != 1 ||
		len(report.Functions[0].Contract.Params) != 2 ||
		report.Functions[0].Contract.Params[0].ReleaseDescriptor != nil ||
		report.Functions[0].Contract.Params[1].ReleaseDescriptor == nil ||
		report.ReleaseDescriptorPool == nil ||
		len(report.ReleaseDescriptorPool.Descriptors) != 1 {
		t.Fatalf("generated generic release contract = %#v", report)
	}
	app := []byte(`
module app.main
import lib.generic_buffers as buffers

func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    return buffers.dispose(0, bytes)
`)
	checked := checkAppWithInterfaceForTest(t, raw, app)
	sig := checked.FuncSigs["lib.generic_buffers.dispose"]
	if !sig.Generic || sig.GenericArity != 1 || sig.ReleaseContractLocal ||
		len(sig.ParamReleaseDescriptors) != 2 ||
		sig.ParamReleaseDescriptors[0] != nil ||
		sig.ParamReleaseDescriptors[1] == nil {
		t.Fatalf("imported generic release signature = %#v", sig)
	}

	t.Run("missing descriptor rejected", func(t *testing.T) {
		missing, err := semantics.ProjectFunctionContractV1(
			"lib.generic_buffers.dispose",
			semantics.FuncSig{
				Generic:             true,
				GenericArity:        1,
				ParamNames:          []string{"tag", "value"},
				ParamTypes:          []string{"T", "[]u8"},
				ParamOwnership:      []string{"", "consume"},
				ReturnType:          "i32",
				ReturnRegionParam:   semantics.SummaryParamNone,
				ReturnResourceParam: semantics.SummaryParamNone,
			},
		)
		if err != nil {
			t.Fatalf("ProjectFunctionContractV1: %v", err)
		}
		emptyPool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
		if err != nil {
			t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
		}
		forgedReport := report
		forgedReport.ReleaseDescriptorPool = &emptyPool
		forgedReport.Functions = append(
			[]t4iface.InterfaceFunctionContractV1(nil),
			report.Functions...,
		)
		forgedReport.Functions[0].Contract = missing
		forgedReport.Functions[0].Digest = missing.Digest
		block, err := t4iface.EncodeInterfaceContractBlock(forgedReport)
		if err != nil {
			t.Fatalf("EncodeInterfaceContractBlock: %v", err)
		}
		forged := replaceContractBlockForTest(t, raw, block)
		forged = rehashT4IForTest(t, forged)
		_, err = checkAppWithInterface(forged, []byte(`
module app.main
import lib.generic_buffers as buffers

func main() -> Int:
    return 0
`))
		if err == nil || !strings.Contains(
			err.Error(),
			("interface function \"lib.generic_buffers.dispose\" consume parameter 1 "+
				"for []u8 is missing authenticated release descriptor; regenerate .t4i"),
		) {
			t.Fatalf("missing generic descriptor error = %v", err)
		}
	})
}

func TestGeneratedT4IExcludesPrivateGenericSyntheticReleaseClosure(
	t *testing.T,
) {
	t.Parallel()
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.privacy

pub func visible() -> Int:
    return 0

func hidden() -> Int
uses alloc, mem:
    let dispose: ptr = fn<T>(tag: T, value: consume []u8) -> Int:
        drop(value)
        return 0
    let bytes: []u8 = core.make_u8(1)
    return dispose(0, bytes)
`), "lib/privacy.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 1 ||
		report.Functions[0].Name != "lib.privacy.visible" {
		t.Fatalf("private synthetic release contract escaped: %#v", report.Functions)
	}
	if report.ReleaseDescriptorPool == nil ||
		len(report.ReleaseDescriptorPool.Descriptors) != 0 {
		t.Fatalf(
			"private synthetic release descriptor escaped: %#v",
			report.ReleaseDescriptorPool,
		)
	}
}

func TestGeneratedT4IKeepsSemanticallyPublicGenericSyntheticReleaseClosure(
	t *testing.T,
) {
	t.Parallel()
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.implicit_public

func visible() -> Int
uses alloc, mem:
    let dispose: ptr = fn<T>(tag: T, value: consume []u8) -> Int:
        drop(value)
        return 0
    let bytes: []u8 = core.make_u8(1)
    return dispose(0, bytes)
`), "lib/implicit_public.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	foundSynthetic := false
	for _, fn := range report.Functions {
		if strings.HasPrefix(fn.Name, "lib.implicit_public.__closure_") {
			foundSynthetic = true
			if len(fn.Contract.Params) != 2 ||
				fn.Contract.Params[1].ReleaseDescriptor == nil {
				t.Fatalf("public synthetic release contract = %#v", fn.Contract)
			}
		}
	}
	if !foundSynthetic || report.ReleaseDescriptorPool == nil ||
		len(report.ReleaseDescriptorPool.Descriptors) != 1 {
		t.Fatalf("public synthetic release closure = %#v", report)
	}
}

func TestGeneratedGenericExactOwnedSliceReturnT4IParity(t *testing.T) {
	t.Parallel()
	for _, elem := range []string{"u8", "u16", "i32"} {
		t.Run(elem, func(t *testing.T) {
			moduleName := "lib.generic_return_" + elem
			sliceType := "[]" + elem
			source := []byte(fmt.Sprintf(`
module %s

pub func produce<T>(tag: T) -> %s
uses alloc, mem:
    return core.make_%s(1)
`, moduleName, sliceType, elem))
			raw, err := GenerateInterfaceFromSource(
				source,
				"lib/generic_return_"+elem+".t4",
			)
			if err != nil {
				t.Fatalf("GenerateInterfaceFromSource: %v", err)
			}
			report, err := t4iface.DecodeInterfaceContractBlock(raw)
			if err != nil {
				t.Fatalf("DecodeInterfaceContractBlock: %v", err)
			}
			if len(report.Functions) != 1 ||
				report.Functions[0].Contract.Result.ReleaseDescriptor == nil ||
				report.ReleaseDescriptorPool == nil ||
				len(report.ReleaseDescriptorPool.Descriptors) != 1 {
				t.Fatalf("generic return release closure = %#v", report)
			}

			app := []byte(fmt.Sprintf(`
module app.main
import %s as buffers

func main() -> Int
uses alloc, mem:
    let value: %s = buffers.produce(0)
    drop(value)
    return 0
`, moduleName, sliceType))
			checked := checkAppWithInterfaceForTest(t, raw, app)
			instanceName := moduleName + ".produce__T_i32"
			instance := checked.FuncSigs[instanceName]
			if instance.ReturnReleaseDescriptor == nil ||
				instance.ReturnReleaseDescriptor.Kind !=
					releasecontract.DescriptorRefConcrete {
				t.Fatalf(
					"specialized generic return release authority = %#v",
					instance,
				)
			}
			if _, err := BuildPLIR(checked); err != nil {
				t.Fatalf("BuildPLIR after imported generic return/drop: %v", err)
			}

			t.Run("missing result descriptor rejected", func(t *testing.T) {
				missing, err := semantics.ProjectFunctionContractV1(
					moduleName+".produce",
					semantics.FuncSig{
						Generic:             true,
						GenericArity:        1,
						ParamNames:          []string{"tag"},
						ParamTypes:          []string{"T"},
						ParamOwnership:      []string{""},
						ReturnType:          sliceType,
						ReturnRegionParam:   semantics.SummaryParamNone,
						ReturnResourceParam: semantics.SummaryParamNone,
						Effects:             []string{"alloc", "mem"},
					},
				)
				if err != nil {
					t.Fatalf("ProjectFunctionContractV1: %v", err)
				}
				emptyPool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
				if err != nil {
					t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
				}
				forgedReport := report
				forgedReport.ReleaseDescriptorPool = &emptyPool
				forgedReport.Functions = append(
					[]t4iface.InterfaceFunctionContractV1(nil),
					report.Functions...,
				)
				forgedReport.Functions[0].Contract = missing
				forgedReport.Functions[0].Digest = missing.Digest
				forgedReport.Functions[0].LogicalCallABIDigest, err =
					callabi.DeriveLogicalCallABIDigestV3(
						callabi.LogicalCallABIRequestV3{
							FunctionContractDigest: missing.Digest,
							RequiresMemDomain:      true,
						},
					)
				if err != nil {
					t.Fatalf("DeriveLogicalCallABIDigestV3: %v", err)
				}
				block, err := t4iface.EncodeInterfaceContractBlock(forgedReport)
				if err != nil {
					t.Fatalf("EncodeInterfaceContractBlock: %v", err)
				}
				forged := replaceContractBlockForTest(t, raw, block)
				forged = rehashT4IForTest(t, forged)
				_, err = checkAppWithInterface(forged, []byte(`
module app.main

func main() -> Int:
    return 0
`))
				want := fmt.Sprintf(
					("interface function %q owned return for %s is missing " +
						"authenticated release descriptor; regenerate .t4i"),
					moduleName+".produce",
					sliceType,
				)
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("missing generic result descriptor error = %v", err)
				}
			})
		})
	}
}

func TestGenerateInterfaceRejectsUnprovedGenericExactOwnedSliceReturn(
	t *testing.T,
) {
	t.Parallel()
	_, err := GenerateInterfaceFromSource([]byte(`
module lib.generic_unproved

pub func produce<T>(tag: T) -> []u8
uses alloc, mem:
    let value: []u8 = core.make_u8(1)
    return value
`), "lib/generic_unproved.t4")
	if err == nil || !strings.Contains(
		err.Error(),
		("public generic function 'produce' owned []u8 return is not proven; "+
			"return a direct exact owned allocation source"),
	) {
		t.Fatalf("unproved generic owned return error = %v", err)
	}
}

func TestGenerateInterfaceRejectsShadowedOwnedSliceBuiltinAliasProof(
	t *testing.T,
) {
	t.Parallel()
	_, err := GenerateInterfaceFromSource([]byte(`
module lib.generic_shadow

pub func produce<T>(
    tag: T,
    make_u8: fn(borrow []u8) -> borrow []u8,
    fallback: borrow []u8
) -> []u8:
    return make_u8(fallback)
`), "lib/generic_shadow.t4")
	if err == nil || !strings.Contains(
		err.Error(),
		("public generic function 'produce' owned []u8 return is not proven; "+
			"return a direct exact owned allocation source"),
	) {
		t.Fatalf("shadowed builtin alias generic return error = %v", err)
	}
}

func TestImportedGenericReleaseQuarantineSurvivesSpecialization(t *testing.T) {
	t.Parallel()
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.generic_buffers

pub func maybe_dispose<T>(
    tag: T,
    value: consume []u8,
    flag: Bool
) -> Int:
    let callback: fn(Bool) -> Bool = zflag
    if callback(flag):
        drop(value)
    return 0

pub func zflag(value: Bool) -> Bool:
    return value
`), "lib/generic_buffers.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 2 ||
		report.Functions[0].Contract.ReleaseLifecycleUnsupported !=
			semantics.ReleaseLifecycleUnsupportedControlFlowV1 {
		t.Fatalf("generic template quarantine = %#v", report.Functions)
	}
	checked := checkAppWithInterfaceForTest(t, raw, []byte(`
module app.main
import lib.generic_buffers as buffers

func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    return buffers.maybe_dispose(0, bytes, true)
`))
	instance := checked.FuncSigs["lib.generic_buffers.maybe_dispose__T_i32"]
	if instance.ReleaseLifecycleUnsupported !=
		semantics.ReleaseLifecycleUnsupportedControlFlowV1 {
		t.Fatalf(
			"generic specialization quarantine = %q",
			instance.ReleaseLifecycleUnsupported,
		)
	}
}

func TestGeneratedT4ICarriesCleanupFrameQuarantine(t *testing.T) {
	t.Parallel()
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.async_buffers

pub async func make_bytes() -> []u8
uses alloc, mem:
    return core.make_u8(1)
`), "lib/async_buffers.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 1 ||
		report.Functions[0].Contract.ReleaseLifecycleUnsupported !=
			semantics.ReleaseLifecycleUnsupportedCleanupFrameV1 {
		t.Fatalf("generated cleanup-frame quarantine = %#v", report.Functions)
	}
}

func TestImportedOwnedSliceReleaseRefSurvivesModuleBoundary(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.buffers

pub func make_bytes() -> []u8
uses alloc, mem:
    return core.make_u8(4)
`), "lib/buffers.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	iface, err := frontend.ParseFile(ifaceRaw, "lib/buffers.t4i")
	if err != nil {
		t.Fatalf("ParseFile(interface): %v", err)
	}
	app, err := frontend.ParseFile([]byte(`
module app.main
import lib.buffers as buffers

func main() -> Int
uses alloc, mem:
    let bytes: []u8 = buffers.make_bytes()
    drop(bytes)
    return 0
`), "app/main.t4")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule:      "app.main",
		Files:            []*frontend.FileAST{iface, app},
		InterfaceModules: map[string]bool{"lib.buffers": true},
		ByModule: map[string]*frontend.FileAST{
			"lib.buffers": iface,
			"app.main":    app,
		},
	}, semantics.CheckOptions{RequireMain: true})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	sig := checked.FuncSigs["lib.buffers.make_bytes"]
	if sig.ReturnReleaseDescriptor == nil || len(checked.ReleaseDescriptors) != 1 {
		t.Fatalf(
			"imported slice release contract: root=%#v pool=%#v",
			sig.ReturnReleaseDescriptor,
			checked.ReleaseDescriptors,
		)
	}
}

func TestImportedOwnedSliceThrowRejectsMissingAuthenticatedDescriptor(t *testing.T) {
	t.Parallel()
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.errors

pub enum Boom:
    case bad

pub func fail() -> Int throws Boom:
    return 0
`), "lib/errors.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	contract, err := semantics.ProjectFunctionContractV1(
		"lib.errors.fail",
		semantics.FuncSig{
			Public:              true,
			ReturnType:          "i32",
			ThrowsType:          "[]u8",
			ReturnRegionParam:   semantics.SummaryParamNone,
			ReturnResourceParam: semantics.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	for index := range report.Functions {
		if report.Functions[index].Name != contract.Name {
			continue
		}
		report.Functions[index].Digest = contract.Digest
		report.Functions[index].Contract = contract
	}
	block, err := t4iface.EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock: %v", err)
	}
	forged := strings.Replace(string(raw), "throws Boom", "throws []u8", 1)
	if forged == string(raw) {
		t.Fatal("generated interface did not contain throws Boom surface")
	}
	forgedRaw := replaceContractBlockForTest(t, []byte(forged), block)
	forgedRaw = rehashT4IForTest(t, forgedRaw)
	_, err = checkAppWithInterface(forgedRaw, []byte(`
module app.main
import lib.errors as errors

func main() -> Int:
    return 0
`))
	if err == nil || !strings.Contains(err.Error(), "missing authenticated release descriptor") {
		t.Fatalf("CheckWorld error = %v, want missing throw descriptor rejection", err)
	}
}

func TestGenerateInterfaceFromSourceCarriesOwnedSliceThrowDescriptor(t *testing.T) {
	t.Parallel()
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.errors

pub func fail() -> Int throws []u8
uses alloc, mem:
    throw core.make_u8(1)
`), "lib/errors.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if report.ReleaseDescriptorPool == nil ||
		len(report.ReleaseDescriptorPool.Descriptors) == 0 {
		t.Fatalf("owned throw release pool = %#v", report.ReleaseDescriptorPool)
	}
	found := false
	for _, fn := range report.Functions {
		if fn.Name != "lib.errors.fail" {
			continue
		}
		found = fn.Contract.Throws.ReleaseDescriptor != nil
	}
	if !found {
		t.Fatalf("generated owned throw contract = %#v", report.Functions)
	}
}

func TestGenerateInterfaceRejectsMixedOwnedBorrowedSliceReturn(t *testing.T) {
	t.Parallel()
	_, err := GenerateInterfaceFromSource([]byte(`
module lib.buffers

pub func maybe_owned(flag: Bool, fallback: borrow []u8) -> []u8
uses alloc, mem:
    if flag:
        return fallback.borrow()
    return core.make_u8(1)
`), "lib/buffers.t4")
	if err == nil || !strings.Contains(
		err.Error(),
		"owned slice return mixes owned allocation and borrowed authority",
	) {
		t.Fatalf("GenerateInterfaceFromSource error = %v, want mixed return rejection", err)
	}
}

// The library function here used to be a pure pass-through, `wrap(value) ->
// Box(bytes: value)`. That shape is no longer quarantined: the allocation is
// born in the *caller's* frame, so this frame holds no release for it, and
// functionHasCanonicalAggregateParameterTransferV1 clears the marker. Pinning
// it as unsupported recorded a limitation as if it were a contract.
//
// What this test is for -- a quarantine computed in a library crossing the
// `.t4i` boundary and being re-read by the importer -- is unchanged, so the
// body became the shape the quarantine actually protects: an allocation born
// *here* and returned inside the struct. On the canonical release lane that is
// a measured use-after-free (the plan frees it at the return and the caller
// reads freed memory, rc=139 on linux-x64), which is why it is still refused.
func TestImportedAggregateReleaseQuarantineSurvivesModuleBoundary(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.buffers

pub struct Box:
    bytes: []u8

pub func wrap(value: []u8) -> Box
uses alloc, mem:
    let copied: []u8 = core.make_u8(value.len)
    return Box(bytes: copied)
`), "lib/buffers.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(ifaceRaw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 1 ||
		report.Functions[0].Contract.ReleaseLifecycleUnsupported !=
			semantics.ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf("generated aggregate quarantine = %#v", report.Functions)
	}

	iface, err := frontend.ParseFile(ifaceRaw, "lib/buffers.t4i")
	if err != nil {
		t.Fatalf("ParseFile(interface): %v", err)
	}
	app, err := frontend.ParseFile([]byte(`
module app.main
import lib.buffers as buffers

func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let box: buffers.Box = buffers.wrap(source)
    return source.len + box.bytes.len - 2
`), "app/main.t4")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule:      "app.main",
		Files:            []*frontend.FileAST{iface, app},
		InterfaceModules: map[string]bool{"lib.buffers": true},
		ByModule: map[string]*frontend.FileAST{
			"lib.buffers": iface,
			"app.main":    app,
		},
	}, semantics.CheckOptions{RequireMain: true})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	if checked.FuncSigs["lib.buffers.wrap"].ReleaseLifecycleUnsupported !=
		semantics.ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf(
			"imported aggregate quarantine = %q",
			checked.FuncSigs["lib.buffers.wrap"].ReleaseLifecycleUnsupported,
		)
	}
	// The caller is clear, and that is the eighteenth slice rather than a
	// hole. `wrap` does not consume `source`, so `main` still holds the one
	// allocation it made and reads it back through a binding that never
	// moved; it never releases the struct it received. The hazard belongs to
	// `wrap`, whose quarantine above is what stops the whole module from
	// lowering -- measured: this program is still refused at build time on
	// the canonical lane, naming `lib.buffers.wrap`.
	if got := checked.FuncSigs["app.main.main"].
		ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("app.main.main quarantine = %q, want none", got)
	}
}

// The other side of the boundary the test above moved: a pass-through carries
// no quarantine, and the importer must see that too. Without this pin the
// carve-out could silently regress into "quarantined again" and only the
// corpus would notice.
func TestImportedAggregatePassThroughCrossesTheBoundaryClear(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.buffers

pub struct Box:
    bytes: []u8

pub func wrap(value: []u8) -> Box:
    return Box(bytes: value)
`), "lib/buffers.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(ifaceRaw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 1 ||
		report.Functions[0].Contract.ReleaseLifecycleUnsupported != "" {
		t.Fatalf(
			"generated pass-through quarantine = %q",
			report.Functions[0].Contract.ReleaseLifecycleUnsupported,
		)
	}

	iface, err := frontend.ParseFile(ifaceRaw, "lib/buffers.t4i")
	if err != nil {
		t.Fatalf("ParseFile(interface): %v", err)
	}
	app, err := frontend.ParseFile([]byte(`
module app.main
import lib.buffers as buffers

func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let box: buffers.Box = buffers.wrap(source)
    return box.bytes.len - 1
`), "app/main.t4")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule:      "app.main",
		Files:            []*frontend.FileAST{iface, app},
		InterfaceModules: map[string]bool{"lib.buffers": true},
		ByModule: map[string]*frontend.FileAST{
			"lib.buffers": iface,
			"app.main":    app,
		},
	}, semantics.CheckOptions{RequireMain: true})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	// The importing frame is the receiving half: it hands its owner over once
	// and only reads the struct it gets back, so it is clear as well.
	for _, name := range []string{"lib.buffers.wrap", "app.main.main"} {
		if got := checked.FuncSigs[name].ReleaseLifecycleUnsupported; got != "" {
			t.Fatalf("%s imported quarantine = %q, want none", name, got)
		}
	}
}

// A frame handed an aggregate it only reads holds no release at all, and the
// seventeenth slice stopped quarantining one. Two separate rules used to mark
// these functions and both are pinned here: `total` carries the aggregate as a
// by-value parameter, which the signature rule marked without reading the
// body, and `find` hands a borrowed one straight into a call, which marked the
// calling frame at the argument.
func TestImportedReadOnlyAggregateFrameCrossesTheBoundaryClear(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.stores

pub struct Store:
    words: []i32
    count: Int

pub func total(store: Store) -> Int:
    return store.count

pub func word_at(store: borrow Store, index: Int) -> i32:
    if index < 0 || index >= store.count:
        return 0
    return store.words[index]

pub func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if word_at(store, index) == needle:
            return index
        index = index + 1
    return -1
`), "lib/stores.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(ifaceRaw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 3 {
		t.Fatalf("generated %d contracts, want 3", len(report.Functions))
	}
	for _, fn := range report.Functions {
		if fn.Contract.ReleaseLifecycleUnsupported != "" {
			t.Fatalf(
				"%s quarantine = %q, want none",
				fn.Name,
				fn.Contract.ReleaseLifecycleUnsupported,
			)
		}
	}
}

// The eighteenth slice across the boundary. `build` allocates, hands the
// allocation to a packer that does not consume it, reads the owner back, and
// hands the struct it got to a reader -- the whole caller half in one frame.
// The contract it publishes must say the release is canonical, because the
// module that imports it reads this and nothing else.
func TestImportedNonConsumingHandOffCrossesTheBoundaryClear(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.stores

pub struct Store:
    words: []i32
    count: Int

pub func pack(words: []i32, count: Int) -> Store:
    return Store(words: words, count: count)

pub func total(store: Store) -> Int:
    return store.count

pub func build(seed: i32) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = seed
    let first: Store = pack(words, 1)
    let second: Store = pack(words, 2)
    return first.words[0] + words[0] + total(second) + second.count
`), "lib/stores.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(ifaceRaw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 3 {
		t.Fatalf("generated %d contracts, want 3", len(report.Functions))
	}
	for _, fn := range report.Functions {
		if fn.Contract.ReleaseLifecycleUnsupported != "" {
			t.Fatalf(
				"%s quarantine = %q, want none",
				fn.Name,
				fn.Contract.ReleaseLifecycleUnsupported,
			)
		}
	}
}

// The nineteenth slice across the boundary: `put` is handed a store it does
// not own, hands it to a reader, then writes an element and a field through
// it. Neither store creates, strands or moves an allocation, so the contract
// the importing module reads must say the release is canonical.
func TestImportedNonOwningMutatingFrameCrossesTheBoundaryClear(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.stores

pub struct Store:
    words: []i32
    count: Int

pub func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

pub func put(store: inout Store, value: i32) -> Int:
    let existing: Int = find(store, value)
    if existing >= 0:
        return existing
    store.words[store.count] = value
    store.count = store.count + 1
    return store.count
`), "lib/stores.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(ifaceRaw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 2 {
		t.Fatalf("generated %d contracts, want 2", len(report.Functions))
	}
	for _, fn := range report.Functions {
		if fn.Contract.ReleaseLifecycleUnsupported != "" {
			t.Fatalf(
				"%s quarantine = %q, want none",
				fn.Name,
				fn.Contract.ReleaseLifecycleUnsupported,
			)
		}
	}
}

// The boundary of that store rule. `swap_words` overwrites a field that
// carries an allocation, which strands one and adopts another, so the frame
// keeps its quarantine across the boundary.
func TestImportedAdoptingAggregateStoreKeepsItsQuarantine(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.stores

pub struct Store:
    words: []i32
    count: Int

pub func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

pub func swap_words(store: inout Store, other: Store) -> Int:
    let existing: Int = find(store, 0)
    store.words = other.words
    return existing
`), "lib/stores.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(ifaceRaw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	quarantined := 0
	for _, fn := range report.Functions {
		if fn.Contract.ReleaseLifecycleUnsupported != "" {
			quarantined++
		}
	}
	if quarantined == 0 {
		t.Fatal("no contract kept its quarantine")
	}
}

// The boundary of that relaxation. `widen` consumes the struct, so the frame
// that hands it over does lose the release, and both frames stay quarantined
// across the boundary.
func TestImportedConsumingAggregateHandOffKeepsItsQuarantine(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.stores

pub struct Store:
    words: []i32
    count: Int

pub func pack(words: []i32, count: Int) -> Store:
    return Store(words: words, count: count)

pub func widen(store: consume Store) -> Int:
    return store.count

pub func build(seed: i32) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = seed
    let store: Store = pack(words, 1)
    return widen(store)
`), "lib/stores.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(ifaceRaw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	quarantined := 0
	for _, fn := range report.Functions {
		if fn.Contract.ReleaseLifecycleUnsupported != "" {
			quarantined++
		}
	}
	if quarantined == 0 {
		t.Fatal("a consuming aggregate hand-off crossed the boundary clear")
	}
}

// The other side of the same line. This frame reads the aggregate too, but it
// also allocates, so it holds a release of its own and the seventeenth slice's
// argument -- an empty release plan is canonical by construction -- does not
// apply to it. The quarantine has to survive the boundary.
func TestImportedAllocatingAggregateFrameKeepsItsQuarantine(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.stores

pub struct Store:
    words: []i32
    count: Int

pub func grow(store: Store) -> Int
uses alloc, mem:
    var extra: []i32 = core.make_i32(4)
    extra[0] = store.count
    return extra[0]
`), "lib/stores.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(ifaceRaw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 1 {
		t.Fatalf("generated %d contracts, want 1", len(report.Functions))
	}
	if got := report.Functions[0].Contract.ReleaseLifecycleUnsupported; got == "" {
		t.Fatal("an allocating aggregate frame crossed the boundary clear")
	}
}

func TestImportedControlFlowReleaseQuarantineSurvivesModuleBoundary(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.buffers

pub func dispose_branch(value: consume []u8, flag: Bool) -> Int
uses mem:
    let callback: fn(Bool) -> Bool = zflag
    if callback(flag):
        drop(value)
    else:
        drop(value)
    return 0

pub func zflag(value: Bool) -> Bool:
    return value
`), "lib/buffers.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(ifaceRaw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if len(report.Functions) != 2 ||
		report.Functions[0].Contract.ReleaseLifecycleUnsupported !=
			semantics.ReleaseLifecycleUnsupportedControlFlowV1 {
		t.Fatalf("generated control-flow quarantine = %#v", report.Functions)
	}

	iface, err := frontend.ParseFile(ifaceRaw, "lib/buffers.t4i")
	if err != nil {
		t.Fatalf("ParseFile(interface): %v", err)
	}
	app, err := frontend.ParseFile([]byte(`
module app.main
import lib.buffers as buffers

func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    return buffers.dispose_branch(source, true)
`), "app/main.t4")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule:      "app.main",
		Files:            []*frontend.FileAST{iface, app},
		InterfaceModules: map[string]bool{"lib.buffers": true},
		ByModule: map[string]*frontend.FileAST{
			"lib.buffers": iface,
			"app.main":    app,
		},
	}, semantics.CheckOptions{RequireMain: true})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	for _, name := range []string{"lib.buffers.dispose_branch", "app.main.main"} {
		if checked.FuncSigs[name].ReleaseLifecycleUnsupported !=
			semantics.ReleaseLifecycleUnsupportedControlFlowV1 {
			t.Fatalf(
				"%s imported control-flow quarantine = %q",
				name,
				checked.FuncSigs[name].ReleaseLifecycleUnsupported,
			)
		}
	}
}

func TestOwnedSliceAuthorityFromCorePrefixedModuleSurvivesBoundary(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module core.buffers

pub func make_bytes() -> []u8
uses alloc, mem:
    return core.make_u8(1)
`), "core/buffers.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	iface, err := frontend.ParseFile(ifaceRaw, "core/buffers.t4i")
	if err != nil {
		t.Fatalf("ParseFile(interface): %v", err)
	}
	app, err := frontend.ParseFile([]byte(`
module app.main
import core.buffers as buffers

func main() -> Int
uses alloc, mem:
    let bytes: []u8 = buffers.make_bytes()
    drop(bytes)
    return 0
`), "app/main.t4")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule:      "app.main",
		Files:            []*frontend.FileAST{iface, app},
		InterfaceModules: map[string]bool{"core.buffers": true},
		ByModule: map[string]*frontend.FileAST{
			"core.buffers": iface,
			"app.main":     app,
		},
	}, semantics.CheckOptions{RequireMain: true})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	if checked.FuncSigs["core.buffers.make_bytes"].ReturnReleaseDescriptor == nil {
		t.Fatal("core-prefixed imported return lost owned allocation authority")
	}
}

func TestImportedReleaseQuarantinePropagatesThroughFunctionValues(t *testing.T) {
	t.Parallel()
	ifaceRaw, err := GenerateInterfaceFromSource([]byte(`
module lib.callbacks

pub func branch(flag: Bool) -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let callback: fn(Bool) -> Bool = zflag
    if callback(flag):
        drop(bytes)
    return 0

pub func zflag(value: Bool) -> Bool:
    return value
`), "lib/callbacks.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	iface, err := frontend.ParseFile(ifaceRaw, "lib/callbacks.t4i")
	if err != nil {
		t.Fatalf("ParseFile(interface): %v", err)
	}
	app, err := frontend.ParseFile([]byte(`
module app.main
import lib.callbacks as callbacks

func apply(flag: Bool, cb: fn(Bool) -> Int uses alloc, mem) -> Int
uses alloc, mem:
    return cb(flag)

func quarantined(flag: Bool) -> Int
uses alloc, mem:
    return callbacks.branch(flag)

func indirect(flag: Bool) -> Int
uses alloc, mem:
    let cb: fn(Bool) -> Int uses alloc, mem = quarantined
    return cb(flag)

func higher(flag: Bool) -> Int
uses alloc, mem:
    return apply(flag, quarantined)

func main() -> Int:
    return 0
`), "app/main.t4")
	if err != nil {
		t.Fatalf("ParseFile(app): %v", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule:      "app.main",
		Files:            []*frontend.FileAST{iface, app},
		InterfaceModules: map[string]bool{"lib.callbacks": true},
		ByModule: map[string]*frontend.FileAST{
			"lib.callbacks": iface,
			"app.main":      app,
		},
	}, semantics.CheckOptions{RequireMain: true})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	for _, name := range []string{
		"app.main.quarantined",
		"app.main.indirect",
		"app.main.higher",
	} {
		if checked.FuncSigs[name].ReleaseLifecycleUnsupported !=
			semantics.ReleaseLifecycleUnsupportedControlFlowV1 {
			t.Fatalf(
				"%s function-value quarantine = %q",
				name,
				checked.FuncSigs[name].ReleaseLifecycleUnsupported,
			)
		}
	}
}

func TestImportedOwnedSliceConsumeRequiresAuthenticatedReleaseRef(t *testing.T) {
	t.Parallel()
	raw, err := GenerateInterfaceFromSource([]byte(`
module lib.buffers

pub func dispose_bytes(value: consume []u8) -> Int:
    drop(value)
    return 0
`), "lib/buffers.t4")
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	contract, err := semantics.ProjectFunctionContractV1(
		"lib.buffers.dispose_bytes",
		semantics.FuncSig{
			Public:              true,
			ParamNames:          []string{"value"},
			ParamTypes:          []string{"[]u8"},
			ParamOwnership:      []string{"consume"},
			ParamSlots:          2,
			ReturnType:          "i32",
			ReturnSlots:         1,
			ReturnRegionParam:   semantics.SummaryParamNone,
			ReturnResourceParam: semantics.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	emptyPool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	report.ReleaseDescriptorPool = &emptyPool
	report.Functions[0].Contract = contract
	report.Functions[0].Digest = contract.Digest
	block, err := t4iface.EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock: %v", err)
	}
	forged := replaceContractBlockForTest(t, raw, block)
	forged = rehashT4IForTest(t, forged)
	_, err = checkAppWithInterface(forged, []byte(`
module app.main
import lib.buffers as buffers

func main() -> Int:
    return 0
`))
	if err == nil || !strings.Contains(
		err.Error(),
		("interface function \"lib.buffers.dispose_bytes\" consume parameter 0 for []u8 "+
			"is missing authenticated release descriptor; regenerate .t4i"),
	) {
		t.Fatalf("CheckWorld error = %v, want missing authenticated descriptor rejection", err)
	}
}

func TestGeneratedT4IWithoutReleaseRefsCarriesEmptyV4ABI(t *testing.T) {
	t.Parallel()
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
	if report.Schema != t4iface.InterfaceContractsSchemaV6 ||
		report.OwnerTokenABI != callabi.OwnerTokenABIContractSchemaV1 ||
		report.ReleaseABI != releasecontract.ReleaseABIV1 ||
		report.ReleaseDescriptorPool == nil ||
		len(report.ReleaseDescriptorPool.Descriptors) != 0 {
		t.Fatalf("non-memory report = %#v", report)
	}
}

func TestGeneratedT4IReleasePoolIsConsumedAcrossModuleBoundary(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
		Schema:        t4iface.InterfaceContractsSchemaV6,
		Module:        "lib.actor",
		OwnerTokenABI: callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI: callabi.MemoryCallABIContractDigestV3,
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
