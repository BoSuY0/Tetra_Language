package tobj

import (
	"bytes"
	"strings"
	"testing"
)

// writeObject reserves objectWireSize bytes before it writes. The size must be
// the size of the image exactly: a smaller one makes the image grow and be
// copied again, and a larger one keeps unused memory behind every image. When
// this fails after a change to the wire format, make objectWireSize count the
// new bytes.
func TestObjectWireSizeMatchesTheWireImage(t *testing.T) {
	cases := objectWireCasesForTest(t)
	paddings := make(map[int]bool)
	for name, object := range cases {
		wire, err := MarshalObject(object)
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		rows := len(object.RequirementProfile.Rows)
		if got := objectWireSize(object, rows); got != len(wire) {
			t.Fatalf("%s: objectWireSize = %d, the wire image holds %d bytes",
				name, got, len(wire))
		}
		if strings.HasPrefix(name, "padding ") {
			paddings[len(wire)-len(object.PublicAPIHash)] = true
		}
	}
	if len(paddings) != 8 {
		t.Fatalf("the cases reached %d of 8 paddings before the contract table", len(paddings))
	}
}

// objectWireCasesForTest returns valid objects that reach every part of the
// wire format: both optional symbol digests, each kind of name, every padding
// before the contract table and a section of a megabyte.
func objectWireCasesForTest(t *testing.T) map[string]*Object {
	t.Helper()
	digest := sampleContractDigest(0x42)
	callABIDigest := sampleContractDigest(0x24)
	full := func() *Object {
		return &Object{
			Target:                "linux-x64",
			Module:                "app.main",
			CompilerVersion:       "0.4.0-test",
			PublicAPIHash:         "api-hash",
			MemoryPlanSchema:      MemoryPlanSchemaV2,
			MemoryPlanDigest:      "memory-plan:sha256:abc",
			MemoryLoweringSchema:  MemoryLoweringSchemaV2,
			MemoryLoweringDigest:  "lowering:sha256:def",
			CodegenCacheVariant:   "x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1",
			EmittedISARequirement: EmittedISARequirementIntelAVX2,
			SrcHash:               sampleContractDigest(1),
			WorldSigHash:          sampleContractDigest(2),
			Code:                  bytes.Repeat([]byte{0x90}, 12),
			RData:                 []byte("literal!"),
			Data:                  []byte("mutable!"),
			BSSBytes:              64,
			BSSAlign:              8,
			Symbols: []Symbol{
				{
					Name: "helper", Section: SymbolSectionCodeV1,
					HasSignature: true, ParamSlots: 1, ReturnSlots: 1,
					HasContractDigest: true, ContractDigest: digest,
					HasCallABIDigest: true, CallABIDigest: callABIDigest,
				},
				{
					Name: "main", Section: SymbolSectionCodeV1, Offset: 1,
					HasSignature: true, ReturnSlots: 1,
					HasContractDigest: true, ContractDigest: digest,
				},
				{Name: "plain", Section: SymbolSectionCodeV1, Offset: 2},
			},
			Relocs: []Reloc{
				{Kind: RelocCallRel32, At: 1, Name: "helper"},
				{Kind: RelocDataDisp32, At: 4, Addend: 7},
				{Kind: RelocIATDisp32, At: 8, Name: "kernel32.WriteFile"},
			},
		}
	}
	cases := map[string]*Object{
		"full":    full(),
		"minimal": {Target: "linux-x64", Code: []byte{0xc3}},
	}
	// The contract table starts at a multiple of eight bytes, so the padding
	// before it takes every value from zero to seven as the header grows.
	for extra := 0; extra < 8; extra++ {
		object := full()
		object.PublicAPIHash += strings.Repeat("h", extra)
		cases["padding "+string(rune('0'+extra))] = object
	}
	large := full()
	large.Data = make([]byte, 1<<20)
	cases["large"] = large

	for _, object := range cases {
		prepareObjectV8ForTest(t, object)
	}
	return cases
}
