package model

import (
	"strings"
	"testing"
)

func TestFunctionContractV4BindsPrivacySummary(t *testing.T) {
	sig := FuncSig{
		ParamNames:  []string{"value"},
		ParamTypes:  []string{"secret.i32"},
		ParamSlots:  1,
		ReturnType:  "i32",
		ReturnSlots: 1,
		Privacy: &FunctionPrivacySummaryV1{
			Result: PrivacyValueContractV1{
				Class:            PrivacyClassSecretV1,
				PurposeMask:      PrivacyAllProductionPurposesV1,
				ParameterSources: []int{0},
			},
		},
	}
	contract, err := ProjectFunctionContractV1("pkg.reveal", sig)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	if contract.Schema != FunctionContractSchemaV4 {
		t.Fatalf("schema = %q, want %q", contract.Schema, FunctionContractSchemaV4)
	}
	if contract.Privacy.Schema != FunctionPrivacySummarySchemaV1 ||
		contract.Privacy.PurposeRegistrySHA256 != PrivacyPurposeRegistrySHA256V1 ||
		contract.Privacy.SinkPolicySHA256 != PrivacySinkPolicySHA256V1 {
		t.Fatalf("privacy authority = %#v", contract.Privacy)
	}
	if contract.Privacy.Result.Class != PrivacyClassSecretV1 ||
		len(contract.Privacy.Result.ParameterSources) != 1 ||
		contract.Privacy.Result.ParameterSources[0] != 0 ||
		!strings.HasPrefix(contract.Privacy.Digest, "sha256:") {
		t.Fatalf("privacy summary = %#v", contract.Privacy)
	}
	if err := ValidateFunctionContractV1(contract); err != nil {
		t.Fatalf("ValidateFunctionContractV1: %v", err)
	}

	imported, err := ApplyFunctionContractV1ToFuncSig("pkg.reveal", sig, contract)
	if err != nil {
		t.Fatalf("ApplyFunctionContractV1ToFuncSig: %v", err)
	}
	if imported.Privacy == nil || imported.Privacy.Digest != contract.Privacy.Digest {
		t.Fatalf("imported privacy = %#v", imported.Privacy)
	}
}

func TestFunctionContractV4RejectsMissingOrStalePrivacySummary(t *testing.T) {
	sig := FuncSig{
		ReturnType:          "i32",
		ReturnSlots:         1,
		ReturnRegionParam:   SummaryParamNone,
		ReturnResourceParam: SummaryParamNone,
	}
	contract, err := ProjectFunctionContractV1("pkg.value", sig)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}

	missing := contract
	missing.Privacy = FunctionPrivacySummaryV1{}
	missing.Digest = ""
	missing.Digest, err = functionContractDigest(missing)
	if err != nil {
		t.Fatalf("missing digest: %v", err)
	}
	if err := ValidateFunctionContractV1(missing); err == nil ||
		!strings.Contains(err.Error(), "privacy summary") {
		t.Fatalf("missing privacy error = %v", err)
	}

	stale := contract
	stale.Privacy.PurposeRegistrySHA256 = strings.Repeat("0", 64)
	stale.Privacy.Digest = ""
	stale.Privacy.Digest, err = functionPrivacySummaryDigestV1(stale.Privacy)
	if err != nil {
		t.Fatalf("stale summary digest: %v", err)
	}
	stale.Digest = ""
	stale.Digest, err = functionContractDigest(stale)
	if err != nil {
		t.Fatalf("stale contract digest: %v", err)
	}
	if err := ValidateFunctionContractV1(stale); err == nil ||
		!strings.Contains(err.Error(), "purpose registry") {
		t.Fatalf("stale privacy error = %v", err)
	}
}

func TestMissingIndirectFunctionPrivacySummaryV1IsCredentialEmpty(t *testing.T) {
	summary := MissingIndirectFunctionPrivacySummaryV1(2)
	if !summary.UnknownDispatch || summary.Result.Class != PrivacyClassCredentialV1 ||
		summary.Result.PurposeMask != PrivacyNoPurposesV1 ||
		summary.Result.Provenance != PrivacyUnknownDispatchProvenanceV1 ||
		!summary.HasObservableEffects ||
		summary.ObservableEffects.Class != PrivacyClassCredentialV1 ||
		summary.ObservableEffects.PurposeMask != PrivacyNoPurposesV1 ||
		summary.ObservableEffects.Provenance != PrivacyUnknownDispatchProvenanceV1 ||
		len(summary.Parameters) != 2 {
		t.Fatalf("summary = %#v", summary)
	}
	if err := ValidateFunctionPrivacySummaryV1(summary, 2); err != nil {
		t.Fatalf("ValidateFunctionPrivacySummaryV1: %v", err)
	}
	missingDynamic := summary
	missingDynamic.ObservableEffects.Flags = nil
	if err := ValidateFunctionPrivacySummaryV1(missingDynamic, 2); err == nil ||
		!strings.Contains(err.Error(), "UNKNOWN_DISPATCH") {
		t.Fatalf("missing dynamic flag error = %v", err)
	}
}

func TestPrivacySummaryChangesFunctionContractDigest(t *testing.T) {
	base := FuncSig{
		ReturnType:          "i32",
		ReturnSlots:         1,
		ReturnRegionParam:   SummaryParamNone,
		ReturnResourceParam: SummaryParamNone,
	}
	plain, err := FunctionContractDigest("pkg.value", base)
	if err != nil {
		t.Fatalf("plain digest: %v", err)
	}
	changed := CloneFuncSig(base)
	changed.Privacy = &FunctionPrivacySummaryV1{
		Result: PrivacyValueContractV1{
			Class:       PrivacyClassSensitiveV1,
			PurposeMask: PrivacyAllProductionPurposesV1,
		},
	}
	private, err := FunctionContractDigest("pkg.value", changed)
	if err != nil {
		t.Fatalf("privacy digest: %v", err)
	}
	if plain == private {
		t.Fatalf("privacy summary did not change function contract digest")
	}
}

func TestIntersectPrivacyPurposeMasksV1UsesAll256BitsAndRejectsReservedBits(t *testing.T) {
	left := "000000000000000b000000000000000000000000000000000000000000000000"
	right := "0000000000000006000000000000000000000000000000000000000000000000"
	got, err := IntersectPrivacyPurposeMasksV1(left, right)
	if err != nil {
		t.Fatalf("IntersectPrivacyPurposeMasksV1: %v", err)
	}
	want := "0000000000000002000000000000000000000000000000000000000000000000"
	if got != want {
		t.Fatalf("intersection = %q, want %q", got, want)
	}
	reserved := "0000000001000000000000000000000000000000000000000000000000000000"
	if _, err := IntersectPrivacyPurposeMasksV1(left, reserved); err == nil ||
		!strings.Contains(err.Error(), "reserved bit") {
		t.Fatalf("reserved intersection error = %v", err)
	}
}

func TestPrivacyAllProductionPurposesV1ExcludesTestFixture(t *testing.T) {
	want := "00000000007fffff000000000000000000000000000000000000000000000000"
	if PrivacyAllProductionPurposesV1 != want {
		t.Fatalf(
			"production purpose mask = %q, want frozen ids 0..22 only (%q)",
			PrivacyAllProductionPurposesV1,
			want,
		)
	}
}
