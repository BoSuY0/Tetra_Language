package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

func TestAsyncFrameNativeV3ConsumesClosedP1Certificate(t *testing.T) {
	certificate := asyncFrameNativeP1CertificateForExecTestV3(t)
	contract, err := BuildAsyncFrameNativeContractFromP1V3(certificate, 0)
	if err != nil {
		t.Fatal(err)
	}
	if contract.ProofV3().EntryCount != 2 ||
		contract.ProofV3().FunctionID != certificate.FunctionID ||
		contract.DigestV3() == ([32]byte{}) {
		t.Fatal("P1 certificate projection is incomplete")
	}

	changed := certificate
	changed.Suspensions = append(
		[]plir.AsyncNativeSuspensionProofV3(nil),
		certificate.Suspensions...,
	)
	changed.Suspensions[0].TerminalClaimants = append(
		[]plir.AsyncTerminalClaimantV3(nil),
		certificate.Suspensions[0].TerminalClaimants...,
	)
	changed.Suspensions[0].TerminalClaimants[0].ReleasesFrameLast = false
	changed.Digest, _, err = asyncFrameNativeP1DigestV3(changed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildAsyncFrameNativeContractFromP1V3(changed, 0); err == nil {
		t.Fatal("P1 certificate without release-last proof was accepted")
	}

	changed = certificate
	changed.Digest = "async-lifecycle:sha256:" + string(make([]byte, 64))
	if _, err := BuildAsyncFrameNativeContractFromP1V3(changed, 0); err == nil {
		t.Fatal("P1 certificate with a stale digest was accepted")
	}

	changed = certificate
	changed.SourceCertificateDigest = ""
	changed.Digest, _, err = asyncFrameNativeP1DigestV3(changed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildAsyncFrameNativeContractFromP1V3(changed, 0); err == nil {
		t.Fatal("P1 certificate without checked-source identity was accepted")
	}

	changed = certificate
	changed.CallerCallABI.Physical.PhysicalParamSlots++
	changed.Digest, _, err = asyncFrameNativeP1DigestV3(changed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildAsyncFrameNativeContractFromP1V3(changed, 0); err == nil {
		t.Fatal("P1 certificate with a noncanonical physical CallABI was accepted")
	}

	changed = certificate
	changed.Suspensions = append(
		[]plir.AsyncNativeSuspensionProofV3(nil),
		certificate.Suspensions...,
	)
	changed.Suspensions[0].LiveOwnedFrameFacts = append(
		[]plir.AsyncLiveOwnedFrameFactV3(nil),
		certificate.Suspensions[0].LiveOwnedFrameFacts...,
	)
	changed.Suspensions[0].LiveOwnedFrameFacts[0].DescriptorID = "release:sha256:missing"
	changed.Digest, _, err = asyncFrameNativeP1DigestV3(changed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildAsyncFrameNativeContractFromP1V3(changed, 0); err == nil {
		t.Fatal("P1 certificate with an unbound frame descriptor was accepted")
	}
}

func TestAsyncFrameNativeV3ConsumesBuiltP1Certificate(t *testing.T) {
	const sourceText = `
async func step(value: Int) -> Int:
    return value

async func work(flag: Int) -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(2)
    let offset: Int = await step(flag)
    drop(bytes)
    return offset

func main() -> Int:
    return 0
`
	file, err := frontend.ParseFile([]byte(sourceText), "async-frame-native-p1-v3.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	source, err := semantics.BuildAsyncNativeAdmissionCertificateV3(checked, "work")
	if err != nil {
		t.Fatal(err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := plir.BuildAsyncNativeLifecycleCertificateV3(
		checked,
		program,
		source,
	)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := BuildAsyncFrameNativeContractFromP1V3(certificate, 0)
	if err != nil {
		t.Fatal(err)
	}
	if contract.ProofV3().EntryCount == 0 ||
		contract.ProofV3().CleanupDigest == ([32]byte{}) {
		t.Fatal("built P1 certificate lost its live frame or cleanup facts")
	}
}

func TestAsyncFrameNativeObjectV3HasClosedUnselectedEdges(t *testing.T) {
	contract := asyncFrameNativeContractForExecTestV3(t, 2)
	object, err := BuildAsyncFrameNativeObjectV3(contract)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateAsyncFrameNativeObjectV3(contract, object); err != nil {
		t.Fatal(err)
	}
	if object.RequirementProfile == nil || object.BSSBytes != 0 || len(object.Data) != 0 ||
		!bytes.Equal(object.RData, contract.CanonicalBytesV3()) ||
		!bytes.Contains(object.RData, []byte(runtimeabi.AsyncFrameNativeSelectionV3)) {
		t.Fatal("native frame object does not retain its unselected contract")
	}
	wantSymbols := map[string][2]int{
		runtimeabi.AsyncFrameNativeSuspendV3Symbol: {11, 1},
		runtimeabi.AsyncFrameNativeResumeV3Symbol:  {5, 4},
		runtimeabi.AsyncFrameNativeFailV3Symbol:    {4, 1},
		runtimeabi.AsyncFrameNativeCancelV3Symbol:  {4, 1},
		runtimeabi.AsyncFrameNativeDestroyV3Symbol: {4, 1},
	}
	for _, symbol := range object.Symbols {
		want, ok := wantSymbols[symbol.Name]
		if !ok || !symbol.HasSignature || symbol.ParamSlots != want[0] ||
			symbol.ReturnSlots != want[1] || !symbol.HasContractDigest ||
			symbol.ContractDigest == ([32]byte{}) {
			t.Fatalf("native frame symbol = %#v", symbol)
		}
		delete(wantSymbols, symbol.Name)
	}
	if len(wantSymbols) != 0 {
		t.Fatalf("missing native frame symbols: %v", wantSymbols)
	}
	queryCalls, cleanupCalls, beginCalls, finishCalls := 0, 0, 0, 0
	for _, reloc := range object.Relocs {
		if reloc.Kind != tobj.RelocCallRel32 || reloc.At == 0 ||
			int(reloc.At) > len(object.Code)-4 || object.Code[reloc.At-1] != 0xe8 {
			t.Fatalf("native frame edge is not an actual call: %#v", reloc)
		}
		switch reloc.Name {
		case runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol:
			queryCalls++
		case runtimeabi.AsyncFrameNativeCleanupEntryV3Symbol:
			cleanupCalls++
		case runtimeabi.MemoryRuntimeDropBeginV2Symbol:
			beginCalls++
		case runtimeabi.MemoryRuntimeDropFinishV2Symbol:
			finishCalls++
		default:
			t.Fatalf("native frame has foreign edge %q", reloc.Name)
		}
	}
	if queryCalls != 5 || cleanupCalls != 6 || beginCalls != 3 || finishCalls != 3 {
		t.Fatalf(
			"native edge counts query=%d cleanup=%d begin=%d finish=%d",
			queryCalls,
			cleanupCalls,
			beginCalls,
			finishCalls,
		)
	}
}

func TestAsyncFrameNativeObjectV3ReplayRejectsSubstitution(t *testing.T) {
	contract := asyncFrameNativeContractForExecTestV3(t, 1)
	for _, test := range []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{"code", func(value *tobj.Object) { value.Code[0] ^= 1 }},
		{"proof", func(value *tobj.Object) { value.RData[0] ^= 1 }},
		{"edge", func(value *tobj.Object) { value.Relocs[0].Name = "caller_query" }},
		{"signature", func(value *tobj.Object) { value.Symbols[0].ParamSlots-- }},
		{"selection", func(value *tobj.Object) { value.RequirementProfile = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			object, err := BuildAsyncFrameNativeObjectV3(contract)
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(object)
			if ValidateAsyncFrameNativeObjectV3(contract, object) == nil {
				t.Fatal("substituted native frame object was accepted")
			}
		})
	}
}

func asyncFrameNativeContractForExecTestV3(
	t *testing.T,
	entries uint32,
) runtimeabi.AsyncFrameNativeContractV3 {
	t.Helper()
	digest := func(value string) [32]byte { return sha256.Sum256([]byte(value)) }
	contract, err := runtimeabi.BuildAsyncFrameNativeContractV3(
		runtimeabi.AsyncFrameNativeProofV3{
			Schema:                     runtimeabi.AsyncFrameNativeProofSchemaV3,
			FunctionID:                 "execkernel.fixture.async.v3",
			LifecycleCertificateDigest: digest("lifecycle"),
			FrameLayoutDigest:          digest("layout"),
			CleanupDigest:              digest("cleanup"),
			LogicalCallABIDigest:       digest("logical"),
			PhysicalCallABIDigest:      digest("physical"),
			ContinuationDigest:         digest("continuation"),
			EntryCount:                 entries,
			TerminalClaimants:          1,
			ExcludesFrameReaders:       true,
			ReleasesFrameLast:          true,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func asyncFrameNativeP1CertificateForExecTestV3(
	t *testing.T,
) plir.AsyncNativeLifecycleCertificateV3 {
	t.Helper()
	descriptorA := asyncFrameNativeReleaseDescriptorForExecTestV3(t, "a")
	descriptorB := asyncFrameNativeReleaseDescriptorForExecTestV3(t, "b")
	certificate := plir.AsyncNativeLifecycleCertificateV3{
		Schema:                  plir.AsyncNativeLifecycleSchemaV3,
		FunctionID:              "execkernel.fixture.p1.async.v3",
		SourceCertificateDigest: "source:sha256:fixture",
		PLIRFunctionDigest:      "plir-function:sha256:fixture",
		CallerCallABI: asyncFrameNativeCallABIFactForExecTestV3(
			t,
			"execkernel.fixture.p1.async.v3",
			"caller",
		),
		ReleaseDescriptors: []releasecontract.ReleaseDescriptorV1{
			descriptorA,
			descriptorB,
		},
		Suspensions: []plir.AsyncNativeSuspensionProofV3{{
			OperationID:       "await:fixture",
			SourceAwaitNodeID: "source-await:fixture",
			Source:            "fixture.tetra:1:1",
			AwaitedFunctionID: "execkernel.fixture.awaited.v3",
			AwaitedCallABI: asyncFrameNativeCallABIFactForExecTestV3(
				t,
				"execkernel.fixture.awaited.v3",
				"awaited",
			),
			FrameLayoutDigest: "frame:sha256:fixture",
			CleanupDigest:     "cleanup:sha256:fixture",
			ResumeEdgeID:      "resume:fixture",
			CancelEdgeID:      "cancel:fixture",
			DestroyEdgeID:     "destroy:fixture",
			BindingStates: []plir.AsyncSuspensionBindingStateV3{
				asyncFrameNativeBindingStateForExecTestV3("a", descriptorA.ID),
				asyncFrameNativeBindingStateForExecTestV3("b", descriptorB.ID),
			},
			LiveOwnedFrameFacts: []plir.AsyncLiveOwnedFrameFactV3{
				asyncFrameNativeFrameFactForExecTestV3("a", descriptorA.ID),
				asyncFrameNativeFrameFactForExecTestV3("b", descriptorB.ID),
			},
			TerminalClaimants: []plir.AsyncTerminalClaimantV3{{
				ClaimID:           "await:fixture:terminal-claim",
				Protocol:          "one_authenticated_native_claim_v3",
				WinnerCardinality: 1,
				CoveredOutcomes: []string{
					"resume", "completion", "failure", "cancellation", "destroy",
				},
				ExcludesFrameReaders: true,
				ReleasesFrameLast:    true,
			}},
		}},
	}
	var err error
	certificate.Digest, _, err = asyncFrameNativeP1DigestV3(certificate)
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}

func asyncFrameNativeReleaseDescriptorForExecTestV3(
	t *testing.T,
	suffix string,
) releasecontract.ReleaseDescriptorV1 {
	t.Helper()
	shapeSum := sha256.Sum256([]byte("fixture.async.frame." + suffix))
	descriptor, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind: releasecontract.ReleaseLayoutAllocation,
				ShapeID: releasecontract.ReleaseShapeDigestPrefix +
					hex.EncodeToString(shapeSum[:]),
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionAllocation,
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return descriptor
}

func asyncFrameNativeBindingStateForExecTestV3(
	suffix string,
	descriptorID string,
) plir.AsyncSuspensionBindingStateV3 {
	return plir.AsyncSuspensionBindingStateV3{
		BindingID:           "owner:" + suffix,
		BindingDigest:       "release-binding:sha256:" + suffix,
		DescriptorID:        descriptorID,
		PossibleBefore:      []string{"live"},
		PossibleAfterCommit: []string{"live"},
		SuspendRole:         "inactive",
	}
}

func asyncFrameNativeFrameFactForExecTestV3(
	suffix string,
	descriptorID string,
) plir.AsyncLiveOwnedFrameFactV3 {
	return plir.AsyncLiveOwnedFrameFactV3{
		BindingID:      "owner:" + suffix,
		BindingDigest:  "release-binding:sha256:" + suffix,
		ValueID:        "value:" + suffix,
		DescriptorID:   descriptorID,
		Role:           plir.AsyncFrameBindingCaptureV1,
		PossibleBefore: []string{"live"},
		PossibleAfter:  []string{"live"},
		TokenValueIDs:  []string{"token:" + suffix},
	}
}

func asyncFrameNativeCallABIFactForExecTestV3(
	t *testing.T,
	functionID string,
	suffix string,
) plir.AsyncNativeCallABIFactV3 {
	t.Helper()
	sum := sha256.Sum256([]byte("function:" + suffix))
	functionContract := "sha256:" + hex.EncodeToString(sum[:])
	ownerTokens, err := callabi.NewOwnerTokenABIContractV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	physical, err := callabi.DeriveLinuxX64CallABIV3(
		callabi.LinuxX64CallABIRequestV3{
			LogicalFunctionContractDigest: functionContract,
			OwnerTokens:                   ownerTokens,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return plir.AsyncNativeCallABIFactV3{
		FunctionID:            functionID,
		FunctionContract:      functionContract,
		MemoryCallABIContract: callabi.MemoryCallABIContractDigestV3,
		LogicalDigest:         physical.LogicalDigest,
		Physical:              physical,
	}
}
