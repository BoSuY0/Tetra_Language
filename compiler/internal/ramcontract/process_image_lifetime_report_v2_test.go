package ramcontract

import (
	"bytes"
	"crypto/sha256"
	"math"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

// All identities and offsets in this fixture are invented shape metadata.
// No test constructs a native candidate or issues semantic/Memory authority.
func processImageDescriptiveFixtureV2() ProcessImageLifetimeReportV2 {
	digest := func(label string) [32]byte {
		return sha256.Sum256(
			[]byte("descriptive-fixture:" + label),
		)
	}
	physical := runtimeabi.RuntimeProcessImageResourcePhysicalBytesV2
	flow := func(
		kind ProcessImageAddressFlowKindV2,
		at uint32,
		ownerOffset uint64,
		retained uint32,
	) ProcessImageAddressFlowV2 {
		return ProcessImageAddressFlowV2{Kind: kind, SourceKind: 2, SourceIndex: 11, SourceCodeBytes: 512,
			SourceCodeDigest: digest("reactor-Code"), InstructionOffset: at, InstructionBytes: 1,
			OwnerOffset: ownerOffset, OwnerBytes: physical - ownerOffset, RetainedDataOffset: retained}
	}
	return ProcessImageLifetimeReportV2{
		SchemaVersion: runtimeabi.RuntimeProcessImageLifetimeReportSchemaV2, Target: "linux-x64",
		SourceKind: 2, SourceIndex: 11, OrdinaryObjectCount: 16,
		LogicalBytes:  runtimeabi.RuntimeProcessImageResourceLogicalBytesV2,
		PhysicalBytes: physical, ZeroTailBytes: runtimeabi.RuntimeProcessImageResourceZeroTailBytesV2,
		Alignment: 4096, BSSImageOffset: 0x100000, BSSVirtualAddress: 0x500000,
		ContractDigest:             runtimeabi.RuntimeProcessImageLifetimeReportContractDigestV2(),
		ResourcePolicyDigest:       runtimeabi.RuntimeProcessImageResourcePolicyDigestV2(),
		NativeOriginContractDigest: runtimeabi.RuntimeProcessImageResourceNativeOriginDigestV2(),
		SourceConstructorDigest:    digest("constructor"), SourceWireDigest: digest("source-wire"),
		FinalCodeDigest: digest("final-Code"), FinalELFDigest: digest("final-ELF"),
		ClosedOriginProofDigest: digest("origin-proof"), AddressUseProofDigest: digest("use-proof"),
		LifetimeProofDigest: digest("lifetime-proof"),
		Flows: []ProcessImageAddressFlowV2{
			flow(ProcessImageAddressProduceV2, 0, 0, 0),
			flow(ProcessImageAddressReadV2, 16, 0, 0),
			flow(ProcessImageAddressWriteV2, 32, 0, 0),
			flow(ProcessImageAddressRetainSourceV2, 48, 0, 96),
			flow(ProcessImageAddressRetainSourceV2, 64, 4194304, 104),
			flow(ProcessImageAddressReturnV2, 80, 0, 0),
			flow(ProcessImageAddressReturnV2, 96, 4194304, 0),
			flow(ProcessImageAddressReturnSourceV2, 112, 0, 0),
			flow(ProcessImageAddressStackSpillV2, 128, 0, 0),
			flow(ProcessImageAddressStackRestoreV2, 144, 0, 0),
			flow(ProcessImageAddressCallTransferV2, 160, 0, 0),
			flow(ProcessImageAddressSyscallBorrowV2, 176, 0, 0),
		},
	}
}

func cloneProcessImageDescriptiveFixtureV2(
	report ProcessImageLifetimeReportV2,
) ProcessImageLifetimeReportV2 {
	report.Flows = append([]ProcessImageAddressFlowV2(nil), report.Flows...)
	return report
}

func TestProcessImageLifetimeReportV2DescriptiveRoundTrip(t *testing.T) {
	report := processImageDescriptiveFixtureV2()
	if err := ValidateProcessImageLifetimeReportShapeV2(report); err != nil {
		t.Fatal(err)
	}
	wire, err := MarshalProcessImageLifetimeReportV2(report)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseProcessImageLifetimeReportV2(wire)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(parsed, report) {
		t.Fatal("descriptive fields changed during strict round trip")
	}
	digest, err := ProcessImageLifetimeReportDigestV2(report)
	if err != nil || digest != sha256.Sum256(wire) {
		t.Fatal("canonical descriptive digest differs", err)
	}
	spaced := append([]byte(" \n"), wire...)
	spaced = append(spaced, '\n', ' ')
	parsed, err = ParseProcessImageLifetimeReportV2(spaced)
	if err != nil {
		t.Fatal(err)
	}
	second, err := MarshalProcessImageLifetimeReportV2(parsed)
	if err != nil || !bytes.Equal(second, wire) {
		t.Fatal("whitespace changed canonical descriptive bytes", err)
	}
	parsed.Flows[0].InstructionOffset = 7
	if report.Flows[0].InstructionOffset != 0 {
		t.Fatal("parsed flow inventory aliases caller metadata")
	}
	changed := cloneProcessImageDescriptiveFixtureV2(report)
	changed.FinalCodeDigest[0] ^= 1
	other, err := ProcessImageLifetimeReportDigestV2(changed)
	if err != nil || other == digest {
		t.Fatal("changed output identity retained the descriptive digest", err)
	}
	// The fixture passes syntax despite invented proof hashes. That is the
	// explicit shape boundary; it must never be consumed as semantic authority.
}

func TestProcessImageLifetimeReportV2RefusesGeometryAndIdentityDrift(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ProcessImageLifetimeReportV2)
	}{
		{"schema", func(r *ProcessImageLifetimeReportV2) { r.SchemaVersion = ReportSchemaV1 }},
		{"target", func(r *ProcessImageLifetimeReportV2) { r.Target = "linux-x32" }},
		{"source-kind", func(r *ProcessImageLifetimeReportV2) { r.SourceKind = 1 }},
		{"source-index", func(r *ProcessImageLifetimeReportV2) { r.SourceIndex = 12 }},
		{"inventory", func(r *ProcessImageLifetimeReportV2) { r.OrdinaryObjectCount = 11 }},
		{"logical", func(r *ProcessImageLifetimeReportV2) { r.LogicalBytes++ }},
		{"physical", func(r *ProcessImageLifetimeReportV2) { r.PhysicalBytes++ }},
		{"tail", func(r *ProcessImageLifetimeReportV2) { r.ZeroTailBytes = 0 }},
		{"alignment", func(r *ProcessImageLifetimeReportV2) { r.Alignment = 8192 }},
		{
			"double-count",
			func(r *ProcessImageLifetimeReportV2) { r.PhysicalBytes += r.LogicalBytes + r.ZeroTailBytes },
		},
		{
			"zero-offset",
			func(r *ProcessImageLifetimeReportV2) { r.BSSImageOffset = 0; r.BSSVirtualAddress = 0x400000 },
		},
		{
			"offset-alignment",
			func(r *ProcessImageLifetimeReportV2) { r.BSSImageOffset++; r.BSSVirtualAddress++ },
		},
		{"address-pair", func(r *ProcessImageLifetimeReportV2) { r.BSSVirtualAddress += 4096 }},
		{
			"sum-overflow",
			func(r *ProcessImageLifetimeReportV2) { r.BSSImageOffset = math.MaxUint64 - 4095 },
		},
		{"canonical-end", func(r *ProcessImageLifetimeReportV2) {
			r.BSSVirtualAddress = 0x0000800000000000 - 4096
			r.BSSImageOffset = r.BSSVirtualAddress - 0x400000
		}},
		{"report-contract", func(r *ProcessImageLifetimeReportV2) { r.ContractDigest[0] ^= 1 }},
		{"old-M2-policy", func(r *ProcessImageLifetimeReportV2) {
			r.ResourcePolicyDigest = sha256.Sum256(
				[]byte("domain=domain:process\nplacement=static\ngrade=M2\nlifetime=image\ncredit=none\n"),
			)
		}},
		{
			"native-contract",
			func(r *ProcessImageLifetimeReportV2) { r.NativeOriginContractDigest[0] ^= 1 },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			report := processImageDescriptiveFixtureV2()
			test.edit(&report)
			if err := ValidateProcessImageLifetimeReportShapeV2(report); err == nil {
				t.Fatal("changed descriptive geometry or policy accepted")
			}
			if raw, err := MarshalProcessImageLifetimeReportV2(report); err == nil || raw != nil {
				t.Fatal("invalid shape serialized")
			}
		})
	}
	for _, field := range []string{
		"SourceConstructorDigest",
		"SourceWireDigest",
		"FinalCodeDigest",
		"FinalELFDigest",
		"ClosedOriginProofDigest",
		"AddressUseProofDigest",
		"LifetimeProofDigest",
	} {
		t.Run(field, func(t *testing.T) {
			report := processImageDescriptiveFixtureV2()
			reflect.ValueOf(&report).Elem().FieldByName(field).Set(reflect.ValueOf([32]byte{}))
			if err := ValidateProcessImageLifetimeReportShapeV2(report); err == nil {
				t.Fatal("absent descriptive identity accepted")
			}
		})
	}
}

func TestProcessImageLifetimeReportV2RefusesUnknownDuplicateAndOutOfOwnerFlows(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ProcessImageLifetimeReportV2)
	}{
		{"missing", func(r *ProcessImageLifetimeReportV2) { r.Flows = nil }},
		{"unknown-use", func(r *ProcessImageLifetimeReportV2) { r.Flows[0].Kind = "indirect_unknown" }},
		{"NoEscape", func(r *ProcessImageLifetimeReportV2) { r.Flows[0].Kind = "no_escape" }},
		{"location-kind", func(r *ProcessImageLifetimeReportV2) { r.Flows[0].SourceKind = 0 }},
		{
			"outside-source",
			func(r *ProcessImageLifetimeReportV2) { r.Flows[0].SourceIndex = r.OrdinaryObjectCount },
		},
		{
			"wrong-role",
			func(r *ProcessImageLifetimeReportV2) { r.Flows[0].SourceKind = 1; r.Flows[0].SourceIndex = 0 },
		},
		{
			"missing-Code",
			func(r *ProcessImageLifetimeReportV2) { r.Flows[0].SourceCodeDigest = [32]byte{} },
		},
		{"different-Code", func(r *ProcessImageLifetimeReportV2) { r.Flows[1].SourceCodeDigest[0] ^= 1 }},
		{"different-extent", func(r *ProcessImageLifetimeReportV2) { r.Flows[1].SourceCodeBytes++ }},
		{"zero-instruction", func(r *ProcessImageLifetimeReportV2) { r.Flows[0].InstructionBytes = 0 }},
		{"long-instruction", func(r *ProcessImageLifetimeReportV2) { r.Flows[0].InstructionBytes = 16 }},
		{
			"Code-end",
			func(
				r *ProcessImageLifetimeReportV2,
			) {
				r.Flows[0].InstructionOffset = r.Flows[0].SourceCodeBytes
			},
		},
		{"instruction-overflow", func(r *ProcessImageLifetimeReportV2) {
			r.Flows[0].InstructionOffset = math.MaxUint32
			r.Flows[0].InstructionBytes = 15
		}},
		{"zero-range", func(r *ProcessImageLifetimeReportV2) { r.Flows[0].OwnerBytes = 0 }},
		{"owner-end", func(r *ProcessImageLifetimeReportV2) { r.Flows[0].OwnerOffset = r.PhysicalBytes }},
		{
			"range-overflow",
			func(r *ProcessImageLifetimeReportV2) { r.Flows[0].OwnerBytes = math.MaxUint64 },
		},
		{"duplicate", func(r *ProcessImageLifetimeReportV2) {
			r.Flows = append([]ProcessImageAddressFlowV2{r.Flows[0]}, r.Flows...)
		}},
		{
			"order",
			func(r *ProcessImageLifetimeReportV2) { r.Flows[0], r.Flows[1] = r.Flows[1], r.Flows[0] },
		},
		{"overlap", func(r *ProcessImageLifetimeReportV2) {
			r.Flows[0].InstructionBytes = 15
			r.Flows[1].InstructionOffset = 8
		}},
		{
			"wrong-retention-slot",
			func(r *ProcessImageLifetimeReportV2) { r.Flows[3].RetainedDataOffset = 112 },
		},
		{"wrong-retained-base", func(r *ProcessImageLifetimeReportV2) { r.Flows[4].OwnerOffset = 0 }},
		{"extra-retention", func(r *ProcessImageLifetimeReportV2) {
			extra := r.Flows[3]
			extra.InstructionOffset = 56
			r.Flows = append(r.Flows[:4], append([]ProcessImageAddressFlowV2{extra}, r.Flows[4:]...)...)
		}},
		{
			"missing-retention",
			func(r *ProcessImageLifetimeReportV2) { r.Flows = append(r.Flows[:4], r.Flows[5:]...) },
		},
		{
			"missing-container-return",
			func(r *ProcessImageLifetimeReportV2) { r.Flows[7].Kind = ProcessImageAddressReadV2 },
		},
		{"foreign-return", func(r *ProcessImageLifetimeReportV2) { r.Flows[5].SourceIndex = 9 }},
		{
			"extra-Data-field",
			func(r *ProcessImageLifetimeReportV2) { r.Flows[0].RetainedDataOffset = 96 },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			report := processImageDescriptiveFixtureV2()
			test.edit(&report)
			if err := ValidateProcessImageLifetimeReportShapeV2(report); err == nil {
				t.Fatal("changed address-flow description accepted")
			}
		})
	}
}

func TestProcessImageLifetimeReportV2StrictParserCannotAddAuthorityFields(t *testing.T) {
	wire, err := MarshalProcessImageLifetimeReportV2(processImageDescriptiveFixtureV2())
	if err != nil {
		t.Fatal(err)
	}
	for _, extra := range []string{
		`"Validated":true`,
		`"grade":"M2"`,
		`"NoEscape":true`,
		`"owner":"domain:actor"`,
		`"issuer":"caller"`,
	} {
		raw := append([]byte{'{'}, []byte(extra+",")...)
		raw = append(raw, wire[1:]...)
		if _, err := ParseProcessImageLifetimeReportV2(raw); err == nil {
			t.Fatal("hidden authority or V1 field accepted")
		}
	}
	duplicate := append([]byte(`{"target":"linux-x64",`), wire[1:]...)
	if _, err := ParseProcessImageLifetimeReportV2(duplicate); err == nil {
		t.Fatal("duplicate canonical field accepted")
	}
	if _, err := ParseProcessImageLifetimeReportV2(
		append(append([]byte(nil), wire...), []byte(" {}")...),
	); err == nil {
		t.Fatal("trailing report accepted")
	}
	if _, err := ParseProcessImageLifetimeReportV2([]byte{0xff}); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
}

func TestProcessImageLifetimeReportV2PreservesV1StaticNoEscapeRequirement(t *testing.T) {
	if err := ValidateProcessImageLifetimeReportShapeV2(
		processImageDescriptiveFixtureV2(),
	); err != nil {
		t.Fatal(err)
	}
	row := Row{
		SiteID:         "descriptive-fixture",
		ValueID:        "escaped-address",
		Function:       "fixture",
		Intent:         IntentAllocation,
		RequestedBytes: 8425472,
		Bounded:        true,
		Owner:          "process:current",
		Lifetime:       "image",
		EscapeStatus:   EscapeReturn,
		Placement:      PlacementStatic,
		ProofIDs: []string{
			"invented-fixture-proof",
		},
		ContractGrade:    GradeM2,
		ValidationStatus: ValidationValidated,
	}
	issues := validateRow(0, row, map[string]ProofSummary{"invented-fixture-proof": {
		ProofID:    "invented-fixture-proof",
		Kind:       "fixture",
		Subject:    "escaped-address",
		StableHash: "fixture",
		Status:     "proven",
	}})
	if !strings.Contains(strings.Join(issues, ";"), "requires no_escape escape_status") {
		t.Fatal("separate image report weakened the unchanged V1 Static/NoEscape rule")
	}
}
