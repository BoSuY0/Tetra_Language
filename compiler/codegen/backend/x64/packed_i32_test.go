package x64

import (
	"bytes"
	"testing"
)

func TestPackedAVX512FColumnUsesByteDisplacementAndExactTier(t *testing.T) {
	e := &Emitter{}
	e.AVX512FPackedI32Splat(3)
	e.AVX512FPackedI32Column(7, 3737, false)
	e.AVX512FPackedI32Binary(PackedI32Mul, 7, 3, 2)
	e.AVX512FPackedI32Column(7, 3737, true)
	// The displacement is 3737 bytes. A compressed 8-bit EVEX displacement
	// would scale with the vector width and could touch a different column.
	want := []byte{
		0x62, 0xf2, 0x7d, 0x48, 0x7c, 0xd8,
		0x62, 0xd1, 0x7e, 0x48, 0x6f, 0xbc, 0x89, 0x99, 0x0e, 0, 0,
		0x62, 0xf2, 0x65, 0x48, 0x40, 0xfa,
		0x62, 0xd1, 0x7e, 0x48, 0x7f, 0xbc, 0x89, 0x99, 0x0e, 0, 0,
	}
	if !bytes.Equal(e.Buf, want) {
		t.Fatalf("AVX-512F column bytes: got % x, want % x", e.Buf, want)
	}
	if got := e.EmittedISARequirement(); got != EmittedISARequirementIntelAVX512F {
		t.Fatalf("emitted ISA = %v, want AVX-512F", got)
	}
}

func TestPackedAVX512FStackUsesAllFourChunksAndExactTier(t *testing.T) {
	e := &Emitter{}
	e.AVX512FPackedI32Stack(PackedI32Mul, 128, 0)
	for _, want := range [][]byte{
		{0x62, 0xf3, 0x7d, 0x48, 0x38, 0xc2, 3},       // vinserti32x4 zmm0, zmm0, xmm2, 3
		{0x62, 0xf3, 0x75, 0x48, 0x38, 0xca, 3},       // vinserti32x4 zmm1, zmm1, xmm2, 3
		{0x62, 0xf2, 0x7d, 0x48, 0x40, 0xc1},          // vpmulld zmm0, zmm0, zmm1
		{0x62, 0xf3, 0x7d, 0x48, 0x39, 0xc2, 3},       // vextracti32x4 xmm2, zmm0, 3
		{0xc5, 0xfa, 0x7f, 0x9c, 0x24, 0xf0, 0, 0, 0}, // vmovdqu [rsp + 240], xmm3
	} {
		if !bytes.Contains(e.Buf, want) {
			t.Fatalf("packed stack operation lacks % x", want)
		}
	}
	if got := e.EmittedISARequirement(); got != EmittedISARequirementIntelAVX512F {
		t.Fatalf("emitted ISA = %v, want AVX-512F", got)
	}
}

func TestPackedCompactColumnUsesExactMemoryWidthAndTier(t *testing.T) {
	for _, test := range []struct {
		name string
		load func(*Emitter, byte, byte, int32, bool)
		want []byte
		tier EmittedISARequirement
	}{
		{"sse2 signed byte", (*Emitter).SSE2ExtendI32Column, []byte{
			0x66, 0x41, 0x0f, 0x6e, 0x9c, 0x09, 0xd2, 0x04, 0x00, 0x00,
			0x66, 0x0f, 0x60, 0xdb, 0x66, 0x0f, 0x61, 0xdb, 0x66, 0x0f, 0x72, 0xe3, 24,
		}, EmittedISARequirementPortable},
		{"sse4 signed byte", (*Emitter).SSE41ExtendI32Column, []byte{
			0x66, 0x41, 0x0f, 0x38, 0x21, 0x9c, 0x09, 0xd2, 0x04, 0x00, 0x00,
		}, EmittedISARequirementIntelSSE41},
		{"avx2 signed byte", (*Emitter).AVX2ExtendI32Column, []byte{
			0xc4, 0xc2, 0x7d, 0x21, 0x9c, 0x09, 0xd2, 0x04, 0x00, 0x00,
		}, EmittedISARequirementIntelAVX2},
		{"avx512 unsigned word", func(e *Emitter, reg, _ byte, offset int32, _ bool) {
			e.AVX512FExtendI32Column(reg, 2, offset, false)
		}, []byte{0x62, 0xd2, 0x7d, 0x48, 0x33, 0x9c, 0x49, 0xd2, 0x04, 0x00, 0x00},
			EmittedISARequirementIntelAVX512F},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := &Emitter{}
			test.load(e, 3, 1, 1234, true)
			if !bytes.Equal(e.Buf, test.want) || e.EmittedISARequirement() != test.tier {
				t.Fatalf("compact column bytes = % x; tier = %v", e.Buf, e.EmittedISARequirement())
			}
		})
	}
}
