package t4iface

import (
	"encoding/base64"
	"strings"
	"testing"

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
			t.Fatalf("non-final payload line length = %d, want 76: %q", len(payload), payload)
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
				base64.RawURLEncoding.EncodeToString(make([]byte, MaxDecodedContractBlockBytes+1)) +
				"\n" + ContractBlockEnd + "\n"),
			want: "exceeds",
		},
		{
			name: "wrong schema",
			raw:  rawContractBlockForTest([]byte(`{"schema":"wrong.schema","module":"lib.api","functions":[]}`)),
			want: "schema",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DecodeInterfaceContractBlock(tt.raw)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("DecodeInterfaceContractBlock error = %v, want %q", err, tt.want)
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
			report.Functions = append([]InterfaceFunctionContractV1(nil), base.Functions...)
			tt.edit(&report)
			expectedModule := "lib.api"
			if tt.name == "wrong module" {
				expectedModule = "other.module"
			}
			err := ValidateInterfaceContractBlock(report, expectedModule)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateInterfaceContractBlock error = %v, want %q", err, tt.want)
			}
		})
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
		Schema:    InterfaceContractsSchemaV1,
		Module:    module,
		Functions: functions,
	}
}
