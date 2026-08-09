package t4iface

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics/model"
)

func TestInterfaceContractV4ReleasePoolRoundTripCanonicalClosure(
	t *testing.T,
) {
	report, root, child := releaseInterfaceReportForTest(t)
	reordered := report
	reordered.ReleaseDescriptorPool = cloneReleasePoolForT4ITest(
		report.ReleaseDescriptorPool,
	)
	reordered.ReleaseDescriptorPool.Descriptors[0],
		reordered.ReleaseDescriptorPool.Descriptors[1] =
		reordered.ReleaseDescriptorPool.Descriptors[1],
		reordered.ReleaseDescriptorPool.Descriptors[0]

	first, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock first: %v", err)
	}
	second, err := EncodeInterfaceContractBlock(reordered)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock reordered: %v", err)
	}
	if string(first) != string(second) {
		t.Fatal("release descriptor closure encoding is not deterministic")
	}
	if !strings.Contains(string(first), ContractBlockBeginV5) ||
		!strings.Contains(string(first), ContractBlockEndV5) {
		t.Fatalf("v5 report did not use v5 block markers:\n%s", first)
	}
	decoded, err := DecodeInterfaceContractBlock(first)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if decoded.Schema != InterfaceContractsSchemaV5 {
		t.Fatalf("Schema = %q, want %q", decoded.Schema, InterfaceContractsSchemaV5)
	}
	if decoded.ReleaseABI != releasecontract.ReleaseABIV1 {
		t.Fatalf("ReleaseABI = %q, want %q", decoded.ReleaseABI, releasecontract.ReleaseABIV1)
	}
	if decoded.ReleaseDescriptorPool == nil {
		t.Fatal("decoded release descriptor pool is nil")
	}
	if decoded.ReleaseDescriptorPool.Digest != report.ReleaseDescriptorPool.Digest {
		t.Fatalf(
			"pool digest = %q, want %q",
			decoded.ReleaseDescriptorPool.Digest,
			report.ReleaseDescriptorPool.Digest,
		)
	}
	wantIDs := []string{child.ID, root.ID}
	if root.ID < child.ID {
		wantIDs[0], wantIDs[1] = wantIDs[1], wantIDs[0]
	}
	gotIDs := []string{
		decoded.ReleaseDescriptorPool.Descriptors[0].ID,
		decoded.ReleaseDescriptorPool.Descriptors[1].ID,
	}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Fatalf("descriptor IDs = %#v, want canonical %#v", gotIDs, wantIDs)
	}
	if err := ValidateInterfaceContractBlock(decoded, "lib.memory"); err != nil {
		t.Fatalf("ValidateInterfaceContractBlock: %v", err)
	}
}

func TestInterfaceContractV3RejectsInvalidReleaseMetadata(t *testing.T) {
	base, _, _ := releaseInterfaceReportForTest(t)
	tests := []struct {
		name string
		edit func(*InterfaceFunctionContractsV1)
		want string
	}{
		{
			name: "missing ABI",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.ReleaseABI = ""
			},
			want: "release ABI",
		},
		{
			name: "wrong ABI",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.ReleaseABI = "tetra.release-abi.v0"
			},
			want: "release ABI",
		},
		{
			name: "missing pool",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.ReleaseDescriptorPool = nil
			},
			want: "descriptor pool",
		},
		{
			name: "tampered descriptor",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.ReleaseDescriptorPool.Descriptors[0].Layout.Arity++
			},
			want: "digest mismatch",
		},
		{
			name: "missing concrete descriptor",
			edit: func(report *InterfaceFunctionContractsV1) {
				pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
				if err != nil {
					panic(err)
				}
				report.ReleaseDescriptorPool = &pool
			},
			want: "missing concrete descriptor",
		},
		{
			name: "unused descriptor",
			edit: func(report *InterfaceFunctionContractsV1) {
				unused := releaseLeafDescriptorForT4ITest(t, "b")
				descriptors := append(
					[]releasecontract.ReleaseDescriptorV1(nil),
					report.ReleaseDescriptorPool.Descriptors...,
				)
				descriptors = append(descriptors, unused)
				pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
					descriptors,
				)
				if err != nil {
					panic(err)
				}
				report.ReleaseDescriptorPool = &pool
			},
			want: "unused descriptor",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := cloneReleaseInterfaceReportForT4ITest(base)
			tt.edit(&report)
			err := ValidateInterfaceContractBlock(report)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf(
					"ValidateInterfaceContractBlock error = %v, want %q",
					err,
					tt.want,
				)
			}
		})
	}
}

func TestInterfaceContractV3PrivateNonGenericRefStaysOutsidePublicClosure(
	t *testing.T,
) {
	descriptor := releaseLeafDescriptorForT4ITest(t, "private")
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		[]releasecontract.ReleaseDescriptorV1{descriptor},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	ref := releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: descriptor.ID,
	}
	contract, err := model.ProjectFunctionContractV1(
		"lib.memory.__closure_private",
		model.FuncSig{
			ReturnType:              "OwnedValue",
			ReturnOwnership:         "owned",
			ReturnReleaseDescriptor: &ref,
			ReturnRegionParam:       model.SummaryParamNone,
			ReturnResourceParam:     model.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	report := InterfaceFunctionContractsV1{
		Schema:                InterfaceContractsSchemaV5,
		Module:                "lib.memory",
		ReleaseABI:            releasecontract.ReleaseABIV1,
		OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
		ReleaseDescriptorPool: &pool,
		Functions: []InterfaceFunctionContractV1{{
			Name:     contract.Name,
			Digest:   contract.Digest,
			Contract: contract,
		}},
	}
	err = ValidateInterfaceContractBlock(report)
	if err == nil || !strings.Contains(err.Error(), "unused descriptor") {
		t.Fatalf("private non-generic closure error = %v", err)
	}
}

func TestInterfaceContractV3AcceptsGenericChildInPublicGenericClosure(
	t *testing.T,
) {
	report := genericChildInterfaceReportForT4ITest(t, true)
	block, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock: %v", err)
	}
	decoded, err := DecodeInterfaceContractBlock(block)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if decoded.Functions[0].Contract.GenericArity != 1 {
		t.Fatalf(
			"decoded GenericArity = %d, want 1",
			decoded.Functions[0].Contract.GenericArity,
		)
	}
	child := decoded.ReleaseDescriptorPool.Descriptors[0].Children[0]
	if child.TypeParamIndex == nil || *child.TypeParamIndex != 0 {
		t.Fatalf("decoded generic child = %#v", child)
	}
}

func TestInterfaceContractV3RejectsRootTypeParameterOutsideGenericArity(
	t *testing.T,
) {
	index := 0
	ref := releasecontract.ReleaseDescriptorRefV1{
		Kind:           releasecontract.DescriptorRefTypeParam,
		TypeParamIndex: &index,
	}
	contract, err := model.ProjectFunctionContractV1(
		"lib.actor.identity",
		model.FuncSig{
			Generic:                 true,
			GenericArity:            1,
			Public:                  true,
			ReturnType:              "M",
			ReturnOwnership:         "owned",
			ReturnReleaseDescriptor: &ref,
			ReturnRegionParam:       model.SummaryParamNone,
			ReturnResourceParam:     model.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	invalid := 999
	contract.Result.ReleaseDescriptor.TypeParamIndex = &invalid
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	report := InterfaceFunctionContractsV1{
		Schema:                InterfaceContractsSchemaV5,
		Module:                "lib.actor",
		ReleaseABI:            releasecontract.ReleaseABIV1,
		OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
		ReleaseDescriptorPool: &pool,
		Functions: []InterfaceFunctionContractV1{{
			Name:     contract.Name,
			Digest:   contract.Digest,
			Contract: contract,
		}},
	}
	err = ValidateInterfaceContractBlock(report)
	if err == nil || !strings.Contains(err.Error(), "outside generic arity 1") {
		t.Fatalf("error = %v, want root generic-arity rejection", err)
	}
}

func TestInterfaceContractV3RejectsGenericChildInNonGenericClosure(
	t *testing.T,
) {
	report := genericChildInterfaceReportForT4ITest(t, false)
	err := ValidateInterfaceContractBlock(report)
	if err == nil || !strings.Contains(err.Error(), "requires generic function") {
		t.Fatalf("error = %v, want generic-context rejection", err)
	}
}

func TestInterfaceContractV3RejectsNestedTypeParameterOutsideGenericArity(
	t *testing.T,
) {
	report := genericChildInterfaceReportForT4ITest(t, true)
	root := report.ReleaseDescriptorPool.Descriptors[0]
	index := 999
	root.Children[0].TypeParamIndex = &index
	root, err := releasecontract.FinalizeReleaseDescriptorV1(root)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1: %v", err)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		[]releasecontract.ReleaseDescriptorV1{root},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	ref := releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: root.ID,
	}
	contract, err := model.ProjectFunctionContractV1(
		"lib.actor.send_result",
		model.FuncSig{
			Generic:                 true,
			GenericArity:            1,
			Public:                  true,
			ReturnType:              "SendResult<M>",
			ReturnOwnership:         "owned",
			ReturnReleaseDescriptor: &ref,
			ReturnRegionParam:       model.SummaryParamNone,
			ReturnResourceParam:     model.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	report.ReleaseDescriptorPool = &pool
	report.Functions[0] = InterfaceFunctionContractV1{
		Name:     contract.Name,
		Digest:   contract.Digest,
		Contract: contract,
	}
	err = ValidateInterfaceContractBlock(report)
	if err == nil || !strings.Contains(err.Error(), "outside generic arity 1") {
		t.Fatalf("error = %v, want nested generic-arity rejection", err)
	}
}

func TestInterfaceContractV3ChecksGenericContextForEveryPublicRoot(
	t *testing.T,
) {
	report := genericChildInterfaceReportForT4ITest(t, true)
	rootID := report.ReleaseDescriptorPool.Descriptors[0].ID
	ref := releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: rootID,
	}
	contract, err := model.ProjectFunctionContractV1(
		"lib.actor.z_non_generic",
		model.FuncSig{
			Public:                  true,
			ReturnType:              "ConcreteSendResult",
			ReturnOwnership:         "owned",
			ReturnReleaseDescriptor: &ref,
			ReturnRegionParam:       model.SummaryParamNone,
			ReturnResourceParam:     model.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	report.Functions = append(report.Functions, InterfaceFunctionContractV1{
		Name:     contract.Name,
		Digest:   contract.Digest,
		Contract: contract,
	})
	err = ValidateInterfaceContractBlock(report)
	if err == nil || !strings.Contains(err.Error(), "requires generic function") {
		t.Fatalf("error = %v, want per-root generic-context rejection", err)
	}
}

func TestInterfaceContractV2RejectsReleaseRefsAsStale(t *testing.T) {
	report, _, _ := releaseInterfaceReportForTest(t)
	report.Schema = InterfaceContractsSchemaV2
	report.ReleaseABI = ""
	report.ReleaseDescriptorPool = nil
	payload, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	raw := rawInterfaceContractBlockWithMarkersForT4ITest(
		payload,
		LegacyContractBlockBeginV2,
		LegacyContractBlockEndV2,
	)
	_, err = DecodeInterfaceContractBlock(raw)
	if err == nil || !strings.Contains(err.Error(), "schema v2 is stale") {
		t.Fatalf("DecodeInterfaceContractBlock error = %v, want stale v2", err)
	}
}

func TestInterfaceContractV2MarkersCannotCarryV3ReleaseMetadata(t *testing.T) {
	report, _, _ := releaseInterfaceReportForTest(t)
	payload, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	raw := rawInterfaceContractBlockWithMarkersForT4ITest(
		payload,
		LegacyContractBlockBeginV2,
		LegacyContractBlockEndV2,
	)
	_, err = DecodeInterfaceContractBlock(raw)
	if err == nil || !strings.Contains(err.Error(), "markers") {
		t.Fatalf("DecodeInterfaceContractBlock error = %v, want marker mismatch", err)
	}
}

func TestInterfaceContractV2WithoutReleaseMetadataIsStale(
	t *testing.T,
) {
	report := sampleInterfaceContractReport("lib.api", "lib.api.f")
	report.Schema = InterfaceContractsSchemaV2
	report.ReleaseABI = ""
	report.ReleaseDescriptorPool = nil
	payload, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	raw := rawInterfaceContractBlockWithMarkersForT4ITest(
		payload,
		LegacyContractBlockBeginV2,
		LegacyContractBlockEndV2,
	)
	_, err = DecodeInterfaceContractBlock(raw)
	if err == nil || !strings.Contains(err.Error(), "schema v2 is stale") {
		t.Fatalf("DecodeInterfaceContractBlock error = %v, want stale v2", err)
	}
}

func releaseInterfaceReportForTest(
	t *testing.T,
) (InterfaceFunctionContractsV1, releasecontract.ReleaseDescriptorV1,
	releasecontract.ReleaseDescriptorV1) {
	t.Helper()
	child := releaseLeafDescriptorForT4ITest(t, "c")
	root, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutStruct,
				ShapeID: releaseShapeDigestForT4ITest("2"),
				Arity:   1,
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionChildren,
			},
			Children: []releasecontract.ReleaseChildV1{{
				Path:         "payload",
				DescriptorID: child.ID,
			}},
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1(root): %v", err)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		[]releasecontract.ReleaseDescriptorV1{root, child},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	ref := releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: root.ID,
	}
	contract, err := model.ProjectFunctionContractV1(
		"lib.memory.take",
		model.FuncSig{
			Public:                  true,
			ParamNames:              []string{"value"},
			ParamTypes:              []string{"OwnedBox"},
			ParamOwnership:          []string{"consume"},
			ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{&ref},
			ParamSlots:              1,
			ReturnType:              "OwnedBox",
			ReturnOwnership:         "owned",
			ReturnSlots:             2,
			ReturnReleaseDescriptor: &ref,
			ReturnRegionParam:       model.SummaryParamNone,
			ReturnResourceParam:     model.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	return InterfaceFunctionContractsV1{
		Schema:                InterfaceContractsSchemaV5,
		Module:                "lib.memory",
		ReleaseABI:            releasecontract.ReleaseABIV1,
		OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
		ReleaseDescriptorPool: &pool,
		Functions: []InterfaceFunctionContractV1{{
			Name:     contract.Name,
			Digest:   contract.Digest,
			Contract: contract,
		}},
	}, root, child
}

func releaseLeafDescriptorForT4ITest(
	t *testing.T,
	shapeSeed string,
) releasecontract.ReleaseDescriptorV1 {
	t.Helper()
	descriptor, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutAllocation,
				ShapeID: releaseShapeDigestForT4ITest(shapeSeed),
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionAllocation,
			},
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1(leaf): %v", err)
	}
	return descriptor
}

func genericChildInterfaceReportForT4ITest(
	t *testing.T,
	generic bool,
) InterfaceFunctionContractsV1 {
	t.Helper()
	index := 0
	root, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutStruct,
				ShapeID: releaseShapeDigestForT4ITest("d"),
				Arity:   1,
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
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		[]releasecontract.ReleaseDescriptorV1{root},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	ref := releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: root.ID,
	}
	genericArity := 0
	if generic {
		genericArity = 1
	}
	contract, err := model.ProjectFunctionContractV1(
		"lib.actor.send_result",
		model.FuncSig{
			Generic:                 generic,
			GenericArity:            genericArity,
			Public:                  true,
			ReturnType:              "SendResult<M>",
			ReturnOwnership:         "owned",
			ReturnReleaseDescriptor: &ref,
			ReturnRegionParam:       model.SummaryParamNone,
			ReturnResourceParam:     model.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	return InterfaceFunctionContractsV1{
		Schema:                InterfaceContractsSchemaV5,
		Module:                "lib.actor",
		ReleaseABI:            releasecontract.ReleaseABIV1,
		OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
		ReleaseDescriptorPool: &pool,
		Functions: []InterfaceFunctionContractV1{{
			Name:     contract.Name,
			Digest:   contract.Digest,
			Contract: contract,
		}},
	}
}

func releaseShapeDigestForT4ITest(seed string) string {
	if len(seed) != 1 {
		seed = "a"
	}
	return releasecontract.ReleaseShapeDigestPrefix + strings.Repeat(seed, 64)
}

func cloneReleaseInterfaceReportForT4ITest(
	in InterfaceFunctionContractsV1,
) InterfaceFunctionContractsV1 {
	out := in
	out.Functions = append([]InterfaceFunctionContractV1(nil), in.Functions...)
	out.ReleaseDescriptorPool = cloneReleasePoolForT4ITest(
		in.ReleaseDescriptorPool,
	)
	return out
}

func cloneReleasePoolForT4ITest(
	in *releasecontract.ReleaseDescriptorPoolV1,
) *releasecontract.ReleaseDescriptorPoolV1 {
	if in == nil {
		return nil
	}
	out := releasecontract.CanonicalReleaseDescriptorPoolV1(*in)
	return &out
}

func rawInterfaceContractBlockWithMarkersForT4ITest(
	payload []byte,
	begin string,
	end string,
) []byte {
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	var b strings.Builder
	b.WriteString(begin)
	b.WriteByte('\n')
	for len(encoded) > ContractBlockLineLength {
		b.WriteString("// ")
		b.WriteString(encoded[:ContractBlockLineLength])
		b.WriteByte('\n')
		encoded = encoded[ContractBlockLineLength:]
	}
	b.WriteString("// ")
	b.WriteString(encoded)
	b.WriteByte('\n')
	b.WriteString(end)
	b.WriteByte('\n')
	return []byte(b.String())
}
