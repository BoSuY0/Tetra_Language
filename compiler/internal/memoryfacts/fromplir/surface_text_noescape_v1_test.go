package fromplir

import (
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

func TestSurfaceTextNoEscapeSummariesRequireAuthenticatedContractV1(t *testing.T) {
	path := filepath.Join("../../../..",
		"packages/tetra-surface/lib/core/widgets/text_editor.tetra")
	world, err := module.LoadWorld(path)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	checked, err := semantics.CheckWorldOpt(
		world,
		semantics.CheckOptions{ExplicitMemoryRuntimeV2: true},
	)
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}

	summaries := buildAllocationReadOnlyCallSummaries(program)
	moduleName := runtimeabi.SurfaceTextIntrinsicModuleV1
	open := summaries[moduleName+".open"]
	if !open.Params[1] || !open.Params[3] || open.Params[2] {
		t.Fatalf("open no-escape summary = %#v", open)
	}
	copyUTF8 := summaries[moduleName+".copy_utf8"]
	if !copyUTF8.InoutWriterParams[2] || copyUTF8.Params[2] {
		t.Fatalf("copy_utf8 no-escape summary = %#v", copyUTF8)
	}

	bodyless := plir.Function{
		Name: "test.bodyless",
		Summary: &plir.FunctionSummary{
			ParamNames:     []string{"bytes"},
			ParamTypes:     []string{"[]u8"},
			ParamOwnership: []string{"borrow"},
		},
	}
	if _, ok := buildAllocationReadOnlyCallSummaries(
		&plir.Program{Funcs: []plir.Function{bodyless}},
	)[bodyless.Name]; ok {
		t.Fatal("bodyless uncertified function acquired a no-escape summary")
	}

	openFunction := surfaceTextPLIRFunctionV1(t, program, moduleName+".open")
	tampered := openFunction
	tamperedSummary := *openFunction.Summary
	tamperedContract := *openFunction.Summary.SemanticContract
	tamperedCertificate := runtimeabi.CloneSurfaceTextIntrinsicCertificateV1(
		tamperedContract.SurfaceTextIntrinsicV1,
	)
	tamperedCertificate.Digest = "sha256:bad"
	tamperedContract.SurfaceTextIntrinsicV1 = tamperedCertificate
	tamperedSummary.SemanticContract = &tamperedContract
	tampered.Summary = &tamperedSummary
	if _, ok := buildAllocationReadOnlyCallSummaries(
		&plir.Program{Funcs: []plir.Function{tampered}},
	)[tampered.Name]; ok {
		t.Fatal("tampered Surface Text contract acquired a no-escape summary")
	}
}

func surfaceTextPLIRFunctionV1(
	t *testing.T,
	program *plir.Program,
	name string,
) plir.Function {
	t.Helper()
	for _, function := range program.Funcs {
		if function.Name == name {
			return function
		}
	}
	t.Fatalf("missing PLIR function %s", name)
	return plir.Function{}
}
