package trustedunits

// OwnedSHA256MaxSegmentsV1 bounds the private scatter input descriptor array.
const OwnedSHA256MaxSegmentsV1 = 8

const shaSegmentsVectorV1 = 448
const shaSegmentsCountV1 = 456
const shaSegmentsUsedV1 = 464
const shaSegmentsFrameV1 = 488

// BuildOwnedSHA256SegmentsCodeV1 hashes up to eight immutable byte segments
// without allocating or copying their complete contents. The private SysV ABI
// is (RDI descriptors, RSI count, RDX output32) -> EAX status (0 OK, 1 invalid).
// Each descriptor is two u64 words: base and bytes. Empty segments allow base0.
// Count0 hashes the empty message and does not access the descriptor pointer.
// All callee-saved registers are preserved. The direction flag is cleared.
//
// The authenticated caller must prove that the complete descriptor array and
// input extents are readable and immutable, and output32 is writable. Arithmetic
// validation is not mapping or provenance authentication. Invalid count, null
// nonempty input, wrapping extents or a total exceeding 2^61-1 bytes returns1
// without reading input bytes or writing output. The frame has fixed size488;
// at most128 bytes of input/padding are staged, independent of message length.
// Code owns its compression routine and has no imports, syscalls or relocations.
// This constructor does not change existing one-shot SHA or trusted unit bytes.
func BuildOwnedSHA256SegmentsCodeV1() ([]byte, error) {
	g := &runtimeTrustedGateEmitterV1{labels: make(map[string]int)}
	e := runtimeTrustedSHA256X64EmitterV1{gate: g}
	for _, reg := range []int{5, 3, 12, 13, 14, 15} {
		e.push(reg)
	}
	e.sub64Imm32(4, shaSegmentsFrameV1)
	e.mov64(5, 4)
	g.code = append(g.code, 0xfc)
	e.store64(5, shaSegmentsVectorV1, 7)
	e.store64(5, shaSegmentsCountV1, 6)
	e.store64(5, runtimeTrustedSHA256OutputOffsetV1, 2)
	emitSHASegmentsPreflightV1(e)
	for index, value := range runtimeTrustedSHA256InitialV1 {
		e.mov32Imm(0, value)
		e.store32(5, runtimeTrustedSHA256StateOffsetV1+index*4, 0)
	}
	e.xor32(0, 0)
	e.store64(5, shaSegmentsUsedV1, 0)
	g.label("segment")
	e.load64(0, 5, shaSegmentsCountV1)
	e.cmp64Imm8(0, 0)
	g.je("padding")
	e.sub64Imm32(0, 1)
	e.store64(5, shaSegmentsCountV1, 0)
	e.load64(7, 5, shaSegmentsVectorV1)
	e.load64(12, 7, 0)
	e.load64(13, 7, 8)
	e.add64Imm32(7, 16)
	e.store64(5, shaSegmentsVectorV1, 7)
	e.store64(5, runtimeTrustedSHA256DataOffsetV1, 12)
	e.store64(5, runtimeTrustedSHA256RemainOffsetV1, 13)
	emitSHASegmentsConsumeV1(e)
	emitSHASegmentsPaddingV1(e)
	g.label("output")
	e.load64(12, 5, runtimeTrustedSHA256OutputOffsetV1)
	for index := range runtimeTrustedSHA256InitialV1 {
		e.load32(0, 5, runtimeTrustedSHA256StateOffsetV1+index*4)
		e.bswap32(0)
		e.store32(12, index*4, 0)
	}
	e.xor32(0, 0)
	g.jmp("return")
	g.label("invalid")
	e.mov32Imm(0, 1)
	g.label("return")
	e.add64Imm32(4, shaSegmentsFrameV1)
	for _, reg := range []int{15, 14, 13, 12, 3, 5} {
		e.pop(reg)
	}
	g.code = append(g.code, 0xc3)
	g.label("compress")
	e.emitBlockV1(12, 5)
	g.code = append(g.code, 0xc3)
	if err := g.patch(); err != nil {
		return nil, err
	}
	return g.code, nil
}

func emitSHASegmentsPreflightV1(e runtimeTrustedSHA256X64EmitterV1) {
	g := e.gate
	e.cmp64Imm8(6, OwnedSHA256MaxSegmentsV1)
	g.ja("invalid")
	e.cmp64Imm8(2, 0)
	g.je("invalid")
	e.add64Imm32(2, 32)
	g.jb("invalid")
	e.xor32(8, 8) // total length, including all segments
	e.cmp64Imm8(6, 0)
	g.je("preflight_done")
	e.cmp64Imm8(7, 0)
	g.je("invalid")
	e.mov64(0, 6)
	e.shift64Imm8(0, 4, 4)
	emitSHASegmentsRegisterV1(e, 0x01, 0, 7)
	g.jb("invalid")
	g.label("preflight_segment")
	e.load64(0, 7, 0)
	e.load64(1, 7, 8)
	e.cmp64Imm8(1, 0)
	g.je("preflight_next")
	e.cmp64Imm8(0, 0)
	g.je("invalid")
	emitSHASegmentsRegisterV1(e, 0x01, 0, 1)
	g.jb("invalid")
	emitSHASegmentsRegisterV1(e, 0x01, 8, 1)
	g.jb("invalid")
	appendRuntimeTrustedMov64ImmV1(e, 0, (uint64(1)<<61)-1)
	emitSHASegmentsRegisterV1(e, 0x39, 8, 0)
	g.ja("invalid")
	g.label("preflight_next")
	e.add64Imm32(7, 16)
	e.sub64Imm32(6, 1)
	g.jne("preflight_segment")
	g.label("preflight_done")
	e.store64(5, runtimeTrustedSHA256LengthOffsetV1, 8)
}

func emitSHASegmentsConsumeV1(e runtimeTrustedSHA256X64EmitterV1) {
	g := e.gate
	g.label("consume")
	e.load64(12, 5, runtimeTrustedSHA256DataOffsetV1)
	e.load64(13, 5, runtimeTrustedSHA256RemainOffsetV1)
	e.cmp64Imm8(13, 0)
	g.je("segment")
	e.load64(8, 5, shaSegmentsUsedV1)
	e.cmp64Imm8(8, 0)
	g.jne("copy_partial")
	e.cmp64Imm8(13, 64)
	g.jb("copy_partial")
	// Compression preserves R12/R13; the caller frame is addressed by RBP.
	g.call("compress")
	e.add64Imm32(12, 64)
	e.sub64Imm32(13, 64)
	e.store64(5, runtimeTrustedSHA256DataOffsetV1, 12)
	e.store64(5, runtimeTrustedSHA256RemainOffsetV1, 13)
	g.jmp("consume")
	g.label("copy_partial")
	e.mov32Imm(1, 64)
	emitSHASegmentsRegisterV1(e, 0x29, 1, 8)
	emitSHASegmentsRegisterV1(e, 0x39, 1, 13)
	g.jb("copy_count")
	e.mov64(1, 13)
	g.label("copy_count")
	e.mov64(14, 1)
	e.mov64(6, 12)
	e.lea64(7, 5, runtimeTrustedSHA256PaddingOffsetV1)
	emitSHASegmentsRegisterV1(e, 0x01, 7, 8)
	g.code = append(g.code, 0xf3, 0xa4)
	e.store64(5, runtimeTrustedSHA256DataOffsetV1, 6)
	emitSHASegmentsRegisterV1(e, 0x29, 13, 14)
	e.store64(5, runtimeTrustedSHA256RemainOffsetV1, 13)
	emitSHASegmentsRegisterV1(e, 0x01, 8, 14)
	e.store64(5, shaSegmentsUsedV1, 8)
	e.cmp64Imm8(8, 64)
	g.jne("consume")
	e.lea64(12, 5, runtimeTrustedSHA256PaddingOffsetV1)
	g.call("compress")
	e.xor32(0, 0)
	e.store64(5, shaSegmentsUsedV1, 0)
	g.jmp("consume")
}

func emitSHASegmentsPaddingV1(e runtimeTrustedSHA256X64EmitterV1) {
	g := e.gate
	g.label("padding")
	e.load64(13, 5, shaSegmentsUsedV1)
	e.lea64(7, 5, runtimeTrustedSHA256PaddingOffsetV1)
	emitSHASegmentsRegisterV1(e, 0x01, 7, 13)
	e.mov32Imm(1, 128)
	emitSHASegmentsRegisterV1(e, 0x29, 1, 13)
	e.xor32(0, 0)
	g.code = append(g.code, 0xf3, 0xaa) // zero only the unused padding buffer
	e.lea64(7, 5, runtimeTrustedSHA256PaddingOffsetV1)
	emitSHASegmentsRegisterV1(e, 0x01, 7, 13)
	g.code = append(g.code, 0xc6, 0x07, 0x80)
	e.load64(0, 5, runtimeTrustedSHA256LengthOffsetV1)
	e.shift64Imm8(0, 4, 3)
	e.bswap64(0)
	e.cmp64Imm8(13, 55)
	g.ja("two_blocks")
	e.store64(5, runtimeTrustedSHA256PaddingOffsetV1+56, 0)
	e.lea64(12, 5, runtimeTrustedSHA256PaddingOffsetV1)
	g.call("compress")
	g.jmp("output")
	g.label("two_blocks")
	e.store64(5, runtimeTrustedSHA256PaddingOffsetV1+120, 0)
	e.lea64(12, 5, runtimeTrustedSHA256PaddingOffsetV1)
	g.call("compress")
	e.add64Imm32(12, 64)
	g.call("compress")
}

// Numeric register IDs follow runtimeTrustedX64RAXV1 through R15V1. Keeping the
// new 64-bit register operation here leaves the frozen one-shot emitter intact.
func emitSHASegmentsRegisterV1(e runtimeTrustedSHA256X64EmitterV1, op byte, dst, src int) {
	e.rex(true, src, 0, dst)
	e.gate.code = append(e.gate.code, op)
	e.modRM(3, src, dst)
}
