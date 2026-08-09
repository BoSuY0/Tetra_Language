package t4iface

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics/model"
)

func TestInterfaceContractBlockRoundTripDeterministicAndWrapped(t *testing.T) {
	report := sampleInterfaceContractReport(
		"lib.api",
		"lib.api.zeta",
		"lib.api.alpha",
	)
	first, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock first: %v", err)
	}
	second, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock second: %v", err)
	}
	if string(first) != string(second) {
		t.Fatalf("contract block encoding is not deterministic")
	}
	text := string(first)
	if strings.Count(text, ContractBlockBegin) != 1 ||
		strings.Count(text, ContractBlockEnd) != 1 {
		t.Fatalf("contract block markers = begin:%d end:%d\n%s",
			strings.Count(text, ContractBlockBegin),
			strings.Count(text, ContractBlockEnd),
			text,
		)
	}
	for _, line := range strings.Split(strings.TrimSpace(text), "\n")[1:] {
		if strings.HasPrefix(line, ContractBlockEnd) {
			break
		}
		payload := strings.TrimPrefix(line, "// ")
		if strings.ContainsAny(payload, "=") {
			t.Fatalf("base64url payload contains padding: %q", payload)
		}
		if len(payload) != 76 && !strings.Contains(
			strings.Split(text, line+"\n")[1],
			ContractBlockEnd,
		) {
			t.Fatalf(
				"non-final payload line length = %d, want 76: %q",
				len(payload),
				payload,
			)
		}
	}
	decoded, err := DecodeInterfaceContractBlock(first)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if decoded.Module != "lib.api" {
		t.Fatalf("Module = %q, want lib.api", decoded.Module)
	}
	if got := decoded.Functions[0].Name; got != "lib.api.alpha" {
		t.Fatalf("first function = %q, want sorted lib.api.alpha", got)
	}
	if err := ValidateInterfaceContractBlock(decoded, "lib.api"); err != nil {
		t.Fatalf("ValidateInterfaceContractBlock: %v", err)
	}
}

func TestInterfaceContractBlockRejectsInvalidInputs(t *testing.T) {
	report := sampleInterfaceContractReport("lib.api", "lib.api.f")
	block, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock: %v", err)
	}
	tests := []struct {
		name string
		raw  []byte
		want string
	}{
		{
			name: "duplicate block",
			raw:  append(append([]byte{}, block...), append([]byte("\n"), block...)...),
			want: "duplicate",
		},
		{
			name: "invalid base64",
			raw: []byte(ContractBlockBegin + "\n" +
				"// not+raw+url\n" +
				ContractBlockEnd + "\n"),
			want: "base64",
		},
		{
			name: "decoded payload over max",
			raw: []byte(ContractBlockBegin + "\n// " +
				base64.RawURLEncoding.EncodeToString(
					make([]byte, MaxDecodedContractBlockBytes+1),
				) +
				"\n" + ContractBlockEnd + "\n"),
			want: "exceeds",
		},
		{
			name: "wrong schema",
			raw: rawContractBlockForTest(
				[]byte(`{"schema":"wrong.schema","module":"lib.api","functions":[]}`),
			),
			want: "schema",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DecodeInterfaceContractBlock(tt.raw)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf(
					"DecodeInterfaceContractBlock error = %v, want %q",
					err,
					tt.want,
				)
			}
		})
	}
}

func rawContractBlockForTest(payload []byte) []byte {
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	var b strings.Builder
	b.WriteString(ContractBlockBegin)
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
	b.WriteString(ContractBlockEnd)
	b.WriteByte('\n')
	return []byte(b.String())
}

func TestInterfaceContractBlockValidationRejectsBadReports(t *testing.T) {
	base := sampleInterfaceContractReport("lib.api", "lib.api.f")
	tests := []struct {
		name string
		edit func(*InterfaceFunctionContractsV1)
		want string
	}{
		{
			name: "empty module",
			edit: func(report *InterfaceFunctionContractsV1) { report.Module = "" },
			want: "module",
		},
		{
			name: "missing owner token ABI",
			edit: func(report *InterfaceFunctionContractsV1) { report.OwnerTokenABI = "" },
			want: "owner token ABI",
		},
		{
			name: "wrong owner token ABI",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.OwnerTokenABI = "tetra.owner-token-abi.v0"
			},
			want: "owner token ABI",
		},
		{
			name: "stale v3 schema",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.Schema = InterfaceContractsSchemaV3
			},
			want: "regenerate for v5",
		},
		{
			name: "wrong module",
			edit: func(report *InterfaceFunctionContractsV1) {},
			want: "module",
		},
		{
			name: "duplicate function",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.Functions = append(report.Functions, report.Functions[0])
			},
			want: "duplicate",
		},
		{
			name: "invalid digest",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.Functions[0].Digest = "sha256:nope"
				report.Functions[0].Contract.Digest = "sha256:nope"
			},
			want: "digest",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := base
			report.Functions = append(
				[]InterfaceFunctionContractV1(nil),
				base.Functions...)
			tt.edit(&report)
			expectedModule := "lib.api"
			if tt.name == "wrong module" {
				expectedModule = "other.module"
			}
			err := ValidateInterfaceContractBlock(report, expectedModule)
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

func TestInterfaceContractV5BindsMemoryCallABIToSemanticContract(t *testing.T) {
	report := memoryInterfaceContractReport(t, "lib.memory", "lib.memory.allocate")
	block, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock: %v", err)
	}
	decoded, err := DecodeInterfaceContractBlock(block)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if decoded.MemoryCallABI != callabi.MemoryCallABIContractDigestV3 {
		t.Fatalf("MemoryCallABI = %q", decoded.MemoryCallABI)
	}
	if !decoded.Functions[0].RequiresMemDomain {
		t.Fatal("RequiresMemDomain = false, want true")
	}
	want, err := callabi.DeriveLogicalCallABIDigestV3(
		callabi.LogicalCallABIRequestV3{
			FunctionContractDigest: decoded.Functions[0].Digest,
			RequiresMemDomain:      true,
		},
	)
	if err != nil {
		t.Fatalf("DeriveLogicalCallABIDigestV3: %v", err)
	}
	if decoded.Functions[0].LogicalCallABIDigest != want {
		t.Fatalf(
			"LogicalCallABIDigest = %q, want %q",
			decoded.Functions[0].LogicalCallABIDigest,
			want,
		)
	}
}

func TestInterfaceContractV5RejectsMissingOrSubstitutedMemoryBinding(t *testing.T) {
	base := memoryInterfaceContractReport(t, "lib.memory", "lib.memory.allocate")
	tests := []struct {
		name string
		edit func(*InterfaceFunctionContractsV1)
		want string
	}{
		{
			name: "missing top-level contract",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.MemoryCallABI = ""
			},
			want: "memory CallABI",
		},
		{
			name: "missing requires bit",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.Functions[0].RequiresMemDomain = false
			},
			want: "requires_mem_domain",
		},
		{
			name: "substituted logical digest",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.Functions[0].LogicalCallABIDigest =
					"sha256:" + strings.Repeat("0", 64)
			},
			want: "logical CallABI digest",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := base
			report.Functions = append(
				[]InterfaceFunctionContractV1(nil),
				base.Functions...,
			)
			tt.edit(&report)
			err := ValidateInterfaceContractBlock(report)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateInterfaceContractBlock error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestInterfaceContractV4MemoryBindingIsStale(t *testing.T) {
	report := memoryInterfaceContractReport(t, "lib.memory", "lib.memory.allocate")
	report.Schema = InterfaceContractsSchemaV4
	payload, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	raw := rawInterfaceContractBlockWithMarkersForT4ITest(
		payload,
		ContractBlockBeginV4,
		ContractBlockEndV4,
	)
	_, err = DecodeInterfaceContractBlock(raw)
	if err == nil || !strings.Contains(err.Error(), "schema v4 is stale") {
		t.Fatalf("DecodeInterfaceContractBlock error = %v, want stale v4", err)
	}
}

func TestDecodeInterfaceContractBlockRejectsStaleV1Markers(t *testing.T) {
	block, err := EncodeInterfaceContractBlock(
		sampleInterfaceContractReport("lib.api", "lib.api.f"),
	)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock: %v", err)
	}
	legacy := strings.ReplaceAll(
		strings.ReplaceAll(
			string(block),
			ContractBlockBegin,
			LegacyContractBlockBeginV1,
		),
		ContractBlockEnd,
		LegacyContractBlockEndV1,
	)
	if !HasInterfaceContractBlock([]byte(legacy)) {
		t.Fatal("HasInterfaceContractBlock missed stale v1 markers")
	}
	_, err = DecodeInterfaceContractBlock([]byte(legacy))
	if err == nil || !strings.Contains(err.Error(), "schema v1 is stale") {
		t.Fatalf("DecodeInterfaceContractBlock error = %v, want stale v1 rejection", err)
	}
}

func TestCallableContractConsolidationT4IRoundTripPreservesCallableContract(
	t *testing.T,
) {
	captures := []frontendClosureCaptureForContractTest{
		{Name: "cap0", Type: "i32"},
		{Name: "cap1", Type: "i32"},
	}
	contract := callableContractForT4ITest(t, captures)
	report := InterfaceFunctionContractsV1{
		Schema:                InterfaceContractsSchemaV5,
		Module:                "lib.api",
		ReleaseABI:            releasecontract.ReleaseABIV1,
		OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
		ReleaseDescriptorPool: emptyReleasePoolForT4ITest(),
		Functions: []InterfaceFunctionContractV1{{
			Name:     "lib.api.make_callback",
			Digest:   contract.Digest,
			Contract: contract,
		}},
	}
	block, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock: %v", err)
	}
	decoded, err := DecodeInterfaceContractBlock(block)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	got := decoded.Functions[0].Contract.Result.Callable
	if got == nil {
		t.Fatalf("decoded callable contract is nil")
	}
	if len(got.Captures) != len(captures) {
		t.Fatalf(
			"decoded capture count = %d, want %d",
			len(got.Captures),
			len(captures),
		)
	}
	if got.EscapeKind != string(model.CallableEscapeHeap) {
		t.Fatalf(
			"decoded escape kind = %q, want %q",
			got.EscapeKind,
			model.CallableEscapeHeap,
		)
	}
	if !got.HandleValue {
		t.Fatalf("decoded HandleValue = false, want true")
	}
	if decoded.Functions[0].Digest != contract.Digest {
		t.Fatalf(
			"decoded digest = %q, want %q",
			decoded.Functions[0].Digest,
			contract.Digest,
		)
	}
}

func sampleInterfaceContractReport(
	module string,
	names ...string,
) InterfaceFunctionContractsV1 {
	functions := make([]InterfaceFunctionContractV1, 0, len(names))
	for _, name := range names {
		contract, err := model.ProjectFunctionContractV1(name, model.FuncSig{
			Public:              true,
			ParamNames:          []string{"value"},
			ParamTypes:          []string{"i32"},
			ParamOwnership:      []string{""},
			ParamSlots:          1,
			ReturnType:          "i32",
			ReturnSlots:         1,
			ReturnRegionParam:   model.SummaryParamNone,
			ReturnResourceParam: model.SummaryParamNone,
			Effects:             []string{"io"},
		})
		if err != nil {
			panic(err)
		}
		functions = append(functions, InterfaceFunctionContractV1{
			Name:     name,
			Digest:   contract.Digest,
			Contract: contract,
		})
	}
	return InterfaceFunctionContractsV1{
		Schema:                InterfaceContractsSchemaV5,
		Module:                module,
		ReleaseABI:            releasecontract.ReleaseABIV1,
		OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
		ReleaseDescriptorPool: emptyReleasePoolForT4ITest(),
		Functions:             functions,
	}
}

func memoryInterfaceContractReport(
	t *testing.T,
	module string,
	name string,
) InterfaceFunctionContractsV1 {
	t.Helper()
	contract, err := model.ProjectFunctionContractV1(name, model.FuncSig{
		Public:              true,
		ReturnType:          "i32",
		ReturnSlots:         1,
		ReturnRegionParam:   model.SummaryParamNone,
		ReturnResourceParam: model.SummaryParamNone,
		Effects:             []string{"mem"},
	})
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	logicalDigest, err := callabi.DeriveLogicalCallABIDigestV3(
		callabi.LogicalCallABIRequestV3{
			FunctionContractDigest: contract.Digest,
			RequiresMemDomain:      true,
		},
	)
	if err != nil {
		t.Fatalf("DeriveLogicalCallABIDigestV3: %v", err)
	}
	return InterfaceFunctionContractsV1{
		Schema:                InterfaceContractsSchemaV5,
		Module:                module,
		ReleaseABI:            releasecontract.ReleaseABIV1,
		OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
		ReleaseDescriptorPool: emptyReleasePoolForT4ITest(),
		Functions: []InterfaceFunctionContractV1{{
			Name:                 name,
			Digest:               contract.Digest,
			RequiresMemDomain:    true,
			LogicalCallABIDigest: logicalDigest,
			Contract:             contract,
		}},
	}
}

func emptyReleasePoolForT4ITest() *ReleaseDescriptorPoolV1 {
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
	if err != nil {
		panic(err)
	}
	return &pool
}

type frontendClosureCaptureForContractTest struct {
	Name string
	Type string
}

func callableContractForT4ITest(
	t *testing.T,
	captures []frontendClosureCaptureForContractTest,
) model.FunctionContractV1 {
	t.Helper()
	contractCaptures := make([]frontend.ClosureCapture, 0, len(captures))
	for _, capture := range captures {
		contractCaptures = append(contractCaptures, frontend.ClosureCapture{
			Name: capture.Name,
			Type: frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: capture.Type},
		})
	}
	contract, err := model.ProjectFunctionContractV1(
		"lib.api.make_callback",
		model.FuncSig{
			Public:                       true,
			ParamNames:                   []string{"seed"},
			ParamTypes:                   []string{"i32"},
			ParamOwnership:               []string{""},
			ParamSlots:                   1,
			ReturnType:                   "fnptr",
			ReturnSlots:                  model.CallableHandleSlotCount,
			ReturnFunctionType:           true,
			ReturnFunctionParams:         []string{"i32"},
			ReturnFunctionParamOwnership: []string{""},
			ReturnFunctionReturn:         "i32",
			ReturnFunctionCaptures:       contractCaptures,
			ReturnFunctionEscapeKind:     model.CallableEscapeHeap,
			ReturnFunctionHandleValue:    true,
			ReturnRegionParam:            model.SummaryParamNone,
			ReturnResourceParam:          model.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	return contract
}
