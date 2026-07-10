package model

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func TestFunctionContractRoundTripPreservesReleaseRoots(t *testing.T) {
	paramDescriptor := releaseDescriptorRef(strings.Repeat("a", 64))
	resultDescriptor := releaseDescriptorRef(strings.Repeat("b", 64))
	throwDescriptor := releaseDescriptorRef(strings.Repeat("c", 64))
	sig := FuncSig{
		ParamNames:          []string{"payload", "view"},
		ParamTypes:          []string{"Box", "[]u8"},
		ParamOwnership:      []string{"consume", "borrow"},
		ParamSlots:          5,
		ReturnType:          "Box",
		ReturnSlots:         4,
		ThrowsType:          "Failure",
		ReturnRegionParam:   SummaryParamNone,
		ReturnResourceParam: SummaryParamNone,
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{
			&paramDescriptor,
			nil,
		},
		ReturnReleaseDescriptor: &resultDescriptor,
		ThrowReleaseDescriptor:  &throwDescriptor,
	}
	contract, err := ProjectFunctionContractV1("pkg.transfer", sig)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	if contract.Params[0].ReleaseDescriptor == nil ||
		*contract.Params[0].ReleaseDescriptor != paramDescriptor {
		t.Fatalf("param release root = %#v, want %#v", contract.Params[0], paramDescriptor)
	}
	if contract.Params[1].ReleaseDescriptor != nil {
		t.Fatalf("borrowed param unexpectedly has release root: %#v", contract.Params[1])
	}
	if contract.Result.ReleaseDescriptor == nil ||
		*contract.Result.ReleaseDescriptor != resultDescriptor {
		t.Fatalf("result release root = %#v, want %#v", contract.Result, resultDescriptor)
	}
	if contract.Throws == nil || contract.Throws.ReleaseDescriptor == nil ||
		*contract.Throws.ReleaseDescriptor != throwDescriptor {
		t.Fatalf("throws release root = %#v, want %#v", contract.Throws, throwDescriptor)
	}

	base := sig
	base.ParamReleaseDescriptors = nil
	base.ReturnReleaseDescriptor = nil
	base.ThrowReleaseDescriptor = nil
	imported, err := ApplyFunctionContractV1ToFuncSig("pkg.transfer", base, contract)
	if err != nil {
		t.Fatalf("ApplyFunctionContractV1ToFuncSig: %v", err)
	}
	if !reflect.DeepEqual(imported.ParamReleaseDescriptors, sig.ParamReleaseDescriptors) ||
		!reflect.DeepEqual(imported.ReturnReleaseDescriptor, sig.ReturnReleaseDescriptor) ||
		!reflect.DeepEqual(imported.ThrowReleaseDescriptor, sig.ThrowReleaseDescriptor) {
		t.Fatalf("imported release roots = %#v, want %#v", imported, sig)
	}
}

func TestFunctionContractDigestAuthenticatesReleaseRoots(t *testing.T) {
	base := FuncSig{
		ParamNames:          []string{"payload"},
		ParamTypes:          []string{"Box"},
		ParamOwnership:      []string{"consume"},
		ParamSlots:          1,
		ReturnType:          "i32",
		ReturnSlots:         1,
		ReturnRegionParam:   SummaryParamNone,
		ReturnResourceParam: SummaryParamNone,
	}
	without, err := FunctionContractDigest("pkg.consume", base)
	if err != nil {
		t.Fatalf("FunctionContractDigest without release root: %v", err)
	}
	ref := releaseDescriptorRef(strings.Repeat("d", 64))
	base.ParamReleaseDescriptors = []*releasecontract.ReleaseDescriptorRefV1{&ref}
	with, err := FunctionContractDigest("pkg.consume", base)
	if err != nil {
		t.Fatalf("FunctionContractDigest with release root: %v", err)
	}
	if with == without {
		t.Fatalf("release root did not change contract digest %q", with)
	}
	clone := CloneFuncSig(base)
	clone.ParamReleaseDescriptors[0].DescriptorID =
		"release:sha256:" + strings.Repeat("e", 64)
	if base.ParamReleaseDescriptors[0].DescriptorID ==
		clone.ParamReleaseDescriptors[0].DescriptorID {
		t.Fatal("CloneFuncSig shared release descriptor storage")
	}
}

func TestFunctionContractRejectsBorrowedReleaseRoot(t *testing.T) {
	ref := releaseDescriptorRef(strings.Repeat("f", 64))
	err := ValidateFuncSigContract("pkg.bad", FuncSig{
		ParamNames:              []string{"view"},
		ParamTypes:              []string{"[]u8"},
		ParamOwnership:          []string{"borrow"},
		ReturnType:              "i32",
		ReturnRegionParam:       SummaryParamNone,
		ReturnResourceParam:     SummaryParamNone,
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{&ref},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "borrowed parameter") {
		t.Fatalf("ValidateFuncSigContract error = %v, want borrowed release-root rejection", err)
	}
}

func TestFunctionContractAuthenticatesAggregateReleaseQuarantine(t *testing.T) {
	sig := FuncSig{
		ReturnType:                  "i32",
		ReturnSlots:                 1,
		ReturnRegionParam:           SummaryParamNone,
		ReturnResourceParam:         SummaryParamNone,
		ReleaseLifecycleUnsupported: ReleaseLifecycleUnsupportedAggregateTransferV1,
	}
	contract, err := ProjectFunctionContractV1("pkg.aggregate", sig)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	if contract.ReleaseLifecycleUnsupported !=
		ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf("release quarantine = %q", contract.ReleaseLifecycleUnsupported)
	}
	base := sig
	base.ReleaseLifecycleUnsupported = ""
	imported, err := ApplyFunctionContractV1ToFuncSig(
		"pkg.aggregate",
		base,
		contract,
	)
	if err != nil {
		t.Fatalf("ApplyFunctionContractV1ToFuncSig: %v", err)
	}
	if imported.ReleaseLifecycleUnsupported !=
		ReleaseLifecycleUnsupportedAggregateTransferV1 {
		t.Fatalf("imported release quarantine = %q", imported.ReleaseLifecycleUnsupported)
	}

	contract.ReleaseLifecycleUnsupported = ""
	err = ValidateFunctionContractV1(contract)
	if err == nil || !strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("ValidateFunctionContractV1 tamper error = %v", err)
	}
}

func releaseDescriptorRef(hexDigest string) releasecontract.ReleaseDescriptorRefV1 {
	return releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: "release:sha256:" + hexDigest,
	}
}
