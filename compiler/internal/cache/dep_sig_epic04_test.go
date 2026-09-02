package cache

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/semantics"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
)

func TestDepSigHashFromDepsMissingFunctionSignatureDiagnostic(t *testing.T) {
	_, err := DepSigHashFromDeps(
		[]string{"engine.math.add_one"},
		nil,
		nil,
		nil,
	)
	if err == nil {
		t.Fatalf("expected missing function signature error")
	}
	if !strings.Contains(err.Error(), "missing signature for 'engine.math.add_one'") {
		t.Fatalf("error = %v", err)
	}
}

func TestDepSigHashFromDepsMissingTypeSignatureDiagnosticText(t *testing.T) {
	_, err := DepSigHashFromDeps(
		nil,
		[]string{"engine.types.Vec"},
		nil,
		nil,
	)
	if err == nil {
		t.Fatalf("expected missing type signature error")
	}
	if !strings.Contains(err.Error(), "missing type signature for 'engine.types.Vec'") {
		t.Fatalf("error = %v", err)
	}
}

func TestDepSigHashFromDepsIncludesInterfaceHashes(t *testing.T) {
	sigs := map[string]semantics.FuncSig{
		"math.core.add": {
			ParamTypes: []string{"i32", "i32"},
			ReturnType: "i32",
			Public:     true,
		},
	}
	hash1, err := DepSigHashFromDepsWithInterfaceHashes(
		[]string{"math.core.add"},
		nil,
		sigs,
		nil,
		map[string]string{"math.core": "sha256:1111"},
	)
	if err != nil {
		t.Fatalf("DepSigHashFromDepsWithInterfaceHashes hash1: %v", err)
	}
	hash2, err := DepSigHashFromDepsWithInterfaceHashes(
		[]string{"math.core.add"},
		nil,
		sigs,
		nil,
		map[string]string{"math.core": "sha256:2222"},
	)
	if err != nil {
		t.Fatalf("DepSigHashFromDepsWithInterfaceHashes hash2: %v", err)
	}
	if hash1 == hash2 {
		t.Fatalf("interface hash change did not affect dep signature")
	}
}

func TestDepSigHashIncludesInoutSliceOwnerContract(t *testing.T) {
	base := inoutSliceOwnerContractSig(0)
	changed := inoutSliceOwnerContractSig(1)

	baseHash, err := DepSigHashFromDeps(
		[]string{"memory.move"},
		nil,
		map[string]semantics.FuncSig{"memory.move": base},
		nil,
	)
	if err != nil {
		t.Fatalf("DepSigHashFromDeps base: %v", err)
	}
	changedHash, err := DepSigHashFromDeps(
		[]string{"memory.move"},
		nil,
		map[string]semantics.FuncSig{"memory.move": changed},
		nil,
	)
	if err != nil {
		t.Fatalf("DepSigHashFromDeps changed: %v", err)
	}
	if baseHash == changedHash {
		t.Fatalf("inout slice owner contract change did not affect dependency hash")
	}
}

func TestWorldSigHashIncludesInoutSliceOwnerContract(t *testing.T) {
	base := &semantics.CheckedProgram{FuncSigs: map[string]semantics.FuncSig{
		"memory.move": inoutSliceOwnerContractSig(0),
	}}
	changed := &semantics.CheckedProgram{FuncSigs: map[string]semantics.FuncSig{
		"memory.move": inoutSliceOwnerContractSig(1),
	}}

	if WorldSigHash(base) == WorldSigHash(changed) {
		t.Fatalf("inout slice owner contract change did not affect world hash")
	}
}

func TestFormatFuncSigIncludesCanonicalFunctionContractDigest(t *testing.T) {
	sig := inoutSliceOwnerContractSig(0)
	want, err := semantics.FunctionContractDigest("memory.move", sig)
	if err != nil {
		t.Fatalf("FunctionContractDigest: %v", err)
	}

	if got := formatFuncSig("memory.move", sig); !strings.Contains(got, want) {
		t.Fatalf("formatFuncSig = %q, want canonical digest %q", got, want)
	}
}

func TestWorldSigHashSeparatesTypedActorStateDescriptorIdentity(t *testing.T) {
	types := map[string]*semanticsmodel.TypeInfo{
		"i32": {Name: "i32", Kind: semanticsmodel.TypeI32, SlotCount: 1},
	}
	typeDigest, err := semanticsmodel.ActorStateTypeDigestV1("i32", types)
	if err != nil {
		t.Fatalf("ActorStateTypeDigestV1: %v", err)
	}
	makeDescriptor := func(mutable bool) *semantics.ActorStateDescriptorV1 {
		descriptor, err := semanticsmodel.NewActorStateDescriptorV1(
			"app.Worker",
			[]semanticsmodel.ActorStateDescriptorFieldV1{{
				Name: "count", TypeName: "i32", TypeDigest: typeDigest,
				Slot: 0, Slots: 1, Mutable: mutable, Const: !mutable,
			}},
		)
		if err != nil {
			t.Fatalf("NewActorStateDescriptorV1: %v", err)
		}
		return &descriptor
	}
	baseSig := semantics.FuncSig{
		ReturnType:           "i32",
		ReturnRegionParam:    semantics.SummaryParamNone,
		ReturnResourceParam:  semantics.SummaryParamNone,
		ActorStateDescriptor: makeDescriptor(true),
	}
	changedSig := semanticsmodel.CloneFuncSig(baseSig)
	changedSig.ActorStateDescriptor = makeDescriptor(false)
	base := &semantics.CheckedProgram{FuncSigs: map[string]semantics.FuncSig{
		"app.Worker.run": baseSig,
	}}
	changed := &semantics.CheckedProgram{FuncSigs: map[string]semantics.FuncSig{
		"app.Worker.run": changedSig,
	}}
	if WorldSigHash(base) == WorldSigHash(changed) {
		t.Fatalf("typed Actor state identity did not change world/cache signature")
	}
}

func inoutSliceOwnerContractSig(ownerParam int) semantics.FuncSig {
	return semantics.FuncSig{
		ParamTypes:          []string{"island", "[]u8"},
		ParamOwnership:      []string{"borrow", "inout"},
		ReturnType:          "i32",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
		InoutSliceOwnerSummary: map[int]semantics.ReturnResourceSummary{
			1: {"": {{ParamIndex: ownerParam}}},
		},
	}
}
