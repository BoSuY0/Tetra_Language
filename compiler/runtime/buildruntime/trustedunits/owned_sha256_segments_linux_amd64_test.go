//go:build linux && amd64

package trustedunits

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

type shaSegmentForTestV1 struct {
	offset uint64
	bytes  uint64
	base   uint64
	raw    bool
}

type shaSegmentsCaseV1 struct {
	segments []shaSegmentForTestV1
	count    uint64
	vector   uint64
	output   uint64
	bad      bool
	badVec   bool
	badOut   bool
	guardEnd bool
	stack4K  bool
}

func TestOwnedSHA256SegmentsV1Native(t *testing.T) {
	// Every split exercises staging across segment boundaries, including the
	// 55/56-byte padding boundary and both sides of each complete block.
	input := make([]byte, 129)
	for i := range input {
		input[i] = byte(i*131 + 17)
	}
	for split := 0; split <= len(input); split++ {
		t.Run(fmt.Sprintf("split%d", split), func(t *testing.T) {
			c := shaSegmentsCaseV1{count: 2, segments: []shaSegmentForTestV1{
				{bytes: uint64(split)},
				{offset: uint64(split), bytes: uint64(len(input) - split)},
			}}
			runSHASegmentsCaseV1(t, input, c)
		})
	}
	for _, size := range []int{0, 1, 55, 56, 63, 64, 65, 119, 120, 127, 128, 4096} {
		t.Run(testSizeNameV1(size), func(t *testing.T) {
			input := bytes.Repeat([]byte{0x37}, size)
			c := shaSegmentsCaseV1{count: 8}
			for i := 0; i < 8; i++ {
				start, end := size*i/8, size*(i+1)/8
				c.segments = append(c.segments, shaSegmentForTestV1{
					offset: uint64(start), bytes: uint64(end - start),
				})
			}
			runSHASegmentsCaseV1(t, input, c)
		})
	}
	t.Run("empty_no_descriptors", func(t *testing.T) {
		runSHASegmentsCaseV1(t, nil, shaSegmentsCaseV1{badVec: true})
	})
	t.Run("empty_segments_null_bases", func(t *testing.T) {
		c := shaSegmentsCaseV1{count: 8}
		for i := 0; i < 8; i++ {
			c.segments = append(c.segments, shaSegmentForTestV1{raw: true})
		}
		runSHASegmentsCaseV1(t, nil, c)
	})
	t.Run("maximum_P61_preimage", func(t *testing.T) {
		// Prefix, discontiguous header, zero self digest, remaining registry.
		// The stored digest is nonzero and must never enter the hash stream.
		prefix := []byte("tetra.actor-task-program-registry.v1\x00")
		input := append(prefix, make([]byte, 128+4096*448+32)...)
		for i := len(prefix); i < len(input)-32; i++ {
			input[i] = byte(i*73 + 19)
		}
		p := uint64(len(prefix))
		c := shaSegmentsCaseV1{count: 4, stack4K: true, segments: []shaSegmentForTestV1{
			{bytes: p}, {offset: p, bytes: 48},
			{offset: uint64(len(input) - 32), bytes: 32},
			{offset: p + 80, bytes: uint64(len(input)-32) - p - 80},
		}}
		runSHASegmentsCaseV1(t, input, c)
	})
}

func TestOwnedSHA256SegmentsV1DoesNotReadPastInput(t *testing.T) {
	for _, size := range []int{1, 55, 56, 63, 64, 65, 127, 128, 129, 4096} {
		t.Run(testSizeNameV1(size), func(t *testing.T) {
			c := shaSegmentsCaseV1{count: 1, guardEnd: true,
				segments: []shaSegmentForTestV1{{bytes: uint64(size)}},
			}
			runSHASegmentsCaseV1(t, bytes.Repeat([]byte{0xe3}, size), c)
		})
	}
}

func TestOwnedSHA256SegmentsV1RejectsBeforeInputRead(t *testing.T) {
	const max = ^uint64(0)
	for name, c := range map[string]shaSegmentsCaseV1{
		"too_many":        {count: 9},
		"wide_count":      {count: 1 << 32},
		"null_vector":     {count: 1, badVec: true},
		"wrapping_vector": {count: 1, badVec: true, vector: max - 7},
		"null_output":     {count: 0, badOut: true},
		"wrapping_output": {count: 0, badOut: true, output: max - 15},
		"null_nonempty": {count: 1,
			segments: []shaSegmentForTestV1{{raw: true, bytes: 1}}},
		"wrapping_segment": {count: 1,
			segments: []shaSegmentForTestV1{{raw: true, base: max - 15, bytes: 32}}},
		"length_bit_overflow": {count: 1,
			segments: []shaSegmentForTestV1{{raw: true, base: 1, bytes: 1 << 61}}},
		"total_bit_overflow": {count: 2, segments: []shaSegmentForTestV1{
			{raw: true, base: 1, bytes: (1 << 61) - 1},
			{raw: true, base: 1, bytes: 1},
		}},
		"invalid_second_before_unmapped_first_read": {count: 2,
			segments: []shaSegmentForTestV1{
				{raw: true, base: 1, bytes: 64}, {raw: true, bytes: 1},
			}},
	} {
		t.Run(name, func(t *testing.T) {
			c.bad = true
			runSHASegmentsCaseV1(t, nil, c)
		})
	}
}

func runSHASegmentsCaseV1(t *testing.T, input []byte, c shaSegmentsCaseV1) {
	t.Helper()
	body, err := BuildOwnedSHA256SegmentsCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	want := bytes.Repeat([]byte{0xa5}, 32)
	if !c.bad {
		h := sha256.New()
		for _, segment := range c.segments {
			if segment.bytes != 0 {
				h.Write(input[segment.offset : segment.offset+segment.bytes])
			}
		}
		want = h.Sum(nil)
	}
	probe := shaSegmentsWrapperV1(t, body, c)
	image := buildRuntimeTrustedSHA256ProbeELFV1(t, probe, input)
	path := filepath.Join(t.TempDir(), "sha-segments")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path).CombinedOutput()
	if err != nil || ctx.Err() != nil || !bytes.Equal(out, want) {
		t.Fatalf("segmented SHA: err=%v timeout=%v got=%x want=%x", err, ctx.Err(), out, want)
	}
}

func shaSegmentsWrapperV1(t *testing.T, body []byte, c shaSegmentsCaseV1) []byte {
	t.Helper()
	g := &runtimeTrustedGateEmitterV1{labels: make(map[string]int)}
	e := runtimeTrustedSHA256X64EmitterV1{gate: g}
	const frame = 200
	const sentinel = uint64(0xa5a5a5a5a5a5a5a5)
	for _, reg := range []int{5, 3, 12, 13, 14, 15} {
		e.push(reg)
	}
	e.sub64Imm32(4, frame)
	e.store64(4, 128, 2)
	e.store64(4, 136, 7)
	e.store64(4, 144, 4)
	appendRuntimeTrustedMov64ImmV1(e, 0, sentinel)
	for i := 0; i < 32; i += 8 {
		e.store64(2, i, 0)
	}
	if c.guardEnd || c.stack4K {
		emitSHASegmentsGuardMappingV1(e, c)
	}
	for i, segment := range c.segments {
		if segment.raw {
			appendRuntimeTrustedMov64ImmV1(e, 0, segment.base)
		} else {
			base := 136
			if c.guardEnd {
				base = 152
			}
			e.load64(0, 4, base)
			e.add64Imm32(0, int(segment.offset))
		}
		e.store64(4, i*16, 0)
		appendRuntimeTrustedMov64ImmV1(e, 0, segment.bytes)
		e.store64(4, i*16+8, 0)
	}
	e.mov64(7, 4)
	if c.badVec {
		appendRuntimeTrustedMov64ImmV1(e, 7, c.vector)
	}
	appendRuntimeTrustedMov64ImmV1(e, 6, c.count)
	e.load64(2, 4, 128)
	if c.badOut {
		appendRuntimeTrustedMov64ImmV1(e, 2, c.output)
	}
	for _, reg := range []int{5, 3, 12, 13, 14, 15} {
		appendRuntimeTrustedMov64ImmV1(e, reg, sentinel+uint64(reg))
	}
	if c.stack4K {
		e.mov64(3, 4)
		e.load64(4, 4, 160)
		e.add64Imm32(4, 8192)
	}
	g.code = append(g.code, 0xfd) // helper must clear DF even on rejection
	g.call("helper")
	if c.stack4K {
		e.mov64(4, 3)
	}
	wantStatus := byte(0)
	if c.bad {
		wantStatus = 1
	}
	e.cmp64Imm8(0, wantStatus)
	g.jne("failed")
	e.load64(0, 4, 144)
	emitSHASegmentsRegisterV1(e, 0x39, 0, 4)
	g.jne("failed")
	for _, reg := range []int{5, 3, 12, 13, 14, 15} {
		if reg == 3 && c.stack4K {
			continue // RBX carried the original frame, already checked above.
		}
		appendRuntimeTrustedMov64ImmV1(e, 0, sentinel+uint64(reg))
		emitSHASegmentsRegisterV1(e, 0x39, reg, 0)
		g.jne("failed")
	}
	g.code = append(g.code, 0x9c, 0x58) // pushfq; pop rax
	e.groupImm32(true, 4, 0, 1<<10)
	e.cmp64Imm8(0, 0)
	g.jne("failed")
	e.xor32(0, 0)
	g.jmp("return")
	g.label("failed")
	g.code = append(g.code, 0xfc)
	e.mov32Imm(0, 1)
	g.label("return")
	e.add64Imm32(4, frame)
	for _, reg := range []int{15, 14, 13, 12, 3, 5} {
		e.pop(reg)
	}
	g.code = append(g.code, 0xc3)
	g.label("helper")
	g.code = append(g.code, body...)
	if err := g.patch(); err != nil {
		t.Fatal(err)
	}
	return g.code
}

func emitSHASegmentsGuardMappingV1(e runtimeTrustedSHA256X64EmitterV1, c shaSegmentsCaseV1) {
	g := e.gate
	e.mov32Imm(0, 9) // mmap two PROT_NONE pages
	e.xor32(7, 7)
	e.mov32Imm(6, 8192)
	e.xor32(2, 2)
	e.mov32Imm(10, 0x22)
	appendRuntimeTrustedMov64ImmV1(e, 8, ^uint64(0))
	e.xor32(9, 9)
	g.code = append(g.code, 0x0f, 0x05)
	appendRuntimeTrustedMov64ImmV1(e, 1, ^uint64(4095))
	emitSHASegmentsRegisterV1(e, 0x39, 0, 1)
	g.ja("failed")
	e.store64(4, 160, 0)
	e.mov64(7, 0)
	if c.stack4K {
		e.add64Imm32(7, 4096) // only the upper page becomes a writable stack
	}
	e.mov32Imm(0, 10)
	e.mov32Imm(6, 4096)
	e.mov32Imm(2, 3)
	g.code = append(g.code, 0x0f, 0x05)
	e.cmp64Imm8(0, 0)
	g.jne("failed")
	if c.guardEnd {
		size := int(c.segments[0].bytes)
		e.load64(7, 4, 160)
		e.add64Imm32(7, 4096-size)
		e.store64(4, 152, 7)
		e.load64(6, 4, 136)
		e.mov32Imm(1, uint32(size))
		g.code = append(g.code, 0xfc, 0xf3, 0xa4)
	}
}

func TestOwnedSHA256SegmentsV1Construction(t *testing.T) {
	a, err := BuildOwnedSHA256SegmentsCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	b, err := BuildOwnedSHA256SegmentsCodeV1()
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("nondeterministic owned SHA: %v", err)
	}
	if len(a) == 0 || len(a) > 32768 {
		t.Fatalf("owned SHA extent %d", len(a))
	}
	a[0] ^= 0xff
	if bytes.Equal(a, b) {
		t.Fatal("constructor buffers alias")
	}
	// The historical one-shot builder must remain identical to its public
	// owned wrapper. Provider byte identities have their own exact trust tests.
	one, err := buildRuntimeTrustedSHA256V1()
	if err != nil {
		t.Fatal(err)
	}
	owned, err := BuildOwnedSHA256CodeV1()
	if err != nil || !bytes.Equal(one, owned) {
		t.Fatalf("one-shot SHA changed: %v", err)
	}
}
