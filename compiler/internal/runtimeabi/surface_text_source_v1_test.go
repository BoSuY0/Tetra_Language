package runtimeabi

import "testing"

func TestSurfaceTextIntrinsicCertificatesBindClosedTableV1(t *testing.T) {
	const sourceAPI = "3902d4a27ebfbe403431cc385c5dca11" +
		"04358e47b5e903b88334b9213d3bdcda"
	const sourceABI = "b412ff1066c0281d72b1ecee3c593d31" +
		"39cfc1d784f8ce107c9327f180429a34"
	const textProfile = "e8f4b5e4a01b474e1cd6a7c264a3dd5b" +
		"c0bd7af54e0ccf25ea5e4851b29fbda0"
	if len(surfaceTextIntrinsicContractsV1) != 20 {
		t.Fatalf("intrinsic contract count = %d, want 20", len(surfaceTextIntrinsicContractsV1))
	}
	for _, contract := range surfaceTextIntrinsicContractsV1 {
		shape := surfaceTextTestShapeV1(contract)
		certificate, err := BindSurfaceTextIntrinsicCertificateV1(shape)
		if err != nil {
			t.Fatalf("bind %s: %v", contract.function, err)
		}
		if err := ValidateSurfaceTextIntrinsicCertificateV1(*certificate); err != nil {
			t.Fatalf("validate %s: %v", contract.function, err)
		}
		if certificate.CallKind != contract.kind ||
			certificate.SourceAPIDigest != sourceAPI ||
			certificate.SourceABIDigest != sourceABI ||
			certificate.TextProfileDigest != textProfile {
			t.Fatalf("certificate authority mismatch for %s", contract.function)
		}
	}
}

func TestSurfaceTextIntrinsicCertificateRejectsTamperingV1(t *testing.T) {
	certificate, err := BindSurfaceTextIntrinsicCertificateV1(
		surfaceTextTestShapeV1(surfaceTextIntrinsicContractsV1[0]),
	)
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*SurfaceTextIntrinsicCertificateV1){
		"digest": func(value *SurfaceTextIntrinsicCertificateV1) {
			value.Digest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
		},
		"span": func(value *SurfaceTextIntrinsicCertificateV1) {
			value.Params[1].Slots++
		},
		"entry": func(value *SurfaceTextIntrinsicCertificateV1) {
			value.PrivateEntry = "__tetra_unsealed"
		},
		"copy": func(value *SurfaceTextIntrinsicCertificateV1) {
			value.Params[1].CopiedInput = false
		},
	} {
		t.Run(name, func(t *testing.T) {
			tampered := CloneSurfaceTextIntrinsicCertificateV1(certificate)
			mutate(tampered)
			if ValidateSurfaceTextIntrinsicCertificateV1(*tampered) == nil {
				t.Fatal("tampered certificate was accepted")
			}
		})
	}
}

func surfaceTextTestShapeV1(
	contract surfaceTextIntrinsicContractV1,
) SurfaceTextFunctionShapeV1 {
	shape := SurfaceTextFunctionShapeV1{
		Function:       SurfaceTextIntrinsicModuleV1 + "." + contract.function,
		Registry:       contract.registry,
		Public:         contract.public,
		ParamNames:     make([]string, len(contract.params)),
		ParamTypes:     make([]string, len(contract.params)),
		ParamOwnership: make([]string, len(contract.params)),
		ParamSlots:     make([]int, len(contract.params)),
		ReturnType:     contract.returnType,
		ReturnSlots:    contract.returnSlots,
		Effects:        append([]string(nil), contract.effects...),
	}
	for index, param := range contract.params {
		shape.ParamNames[index] = param.name
		shape.ParamTypes[index] = param.typeName
		shape.ParamOwnership[index] = param.ownership
		shape.ParamSlots[index] = param.slots
	}
	return shape
}
