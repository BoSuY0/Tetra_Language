package trustedunits

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/runtimeabi"
)

// Rank 4 is retained by the verified integrated successor preimage rather
// than exposed as a separate V2 catalog leaf. Do not invent a new leaf or use
// the islands queue encoding to replace that frozen identity.
func actorTerminalKernelActorIdentityV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
) ([32]byte, error) {
	var digest [32]byte
	if err := identity.VerifyV2(); err != nil {
		return digest, err
	}
	leaf, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	const key = "terminal_group_kernel_actor_sha256="
	var value string
	for _, line := range strings.Split(leaf.SuccessorPreimage, "\n") {
		if strings.HasPrefix(line, key) {
			if value != "" {
				return digest, fmt.Errorf("Actor terminal v3: repeated rank-4 identity")
			}
			value = strings.TrimPrefix(line, key)
		}
	}
	raw, err := hex.DecodeString(value)
	if !ok || err != nil || len(raw) != len(digest) ||
		value != "8cb9cb7e3db7c95286d85394043827449295ad893c4e0961bf97160ea5c04414" {
		return digest, fmt.Errorf("Actor terminal v3: exact retained rank-4 identity absent")
	}
	copy(digest[:], raw)
	return digest, nil
}

// These two source-pointer helpers have no scan hook. The turn producer
// requires a nonzero descriptor ready sequence, but its caller owns the ring
// cells. Main has no frozen native queue placement/getter to authenticate here.
// Byte fixtures therefore cannot publish a rank-4 group receipt.
func actorTerminalKernelActorRangesV3() []actorTerminalLogicalRangeV3 {
	return []actorTerminalLogicalRangeV3{
		{rank: 4, entry: 2, count: 4096, stride: 192, predicate: "activation_ticket"},
		{rank: 4, entry: 5, count: 4096, stride: 16, predicate: "global_queue"},
	}
}

func actorTerminalKernelActorRowValidV3(entry uint32, row []byte, ordinal uint64) bool {
	if entry == 5 {
		return len(row) == 16 && ordinal < 4096 &&
			binary.LittleEndian.Uint64(row) != 0 && binary.LittleEndian.Uint64(row[8:]) == 0
	}
	if entry != 2 || len(row) != 192 || ordinal >= 4096 {
		return false
	}
	word := func(at int) uint64 { return binary.LittleEndian.Uint64(row[at:]) }
	zero := func(first, end int) bool {
		for _, value := range row[first:end] {
			if value != 0 {
				return false
			}
		}
		return true
	}
	kind, state, generation, valid := runtimeabi.UnpackKernelTicketControlV1(word(0))
	if !valid || kind != runtimeabi.TicketKindActivationV1 || !zero(8, 16) ||
		!zero(64, 168) || !zero(176, 192) {
		return false
	}
	cancel := uint64(generation) << 32
	switch runtimeabi.ActivationTicketStateV1(state) {
	case runtimeabi.ActivationTicketUnboundV1:
		return zero(16, 64) && word(168) == cancel
	case runtimeabi.ActivationTicketDormantV1:
		_, domain, ok := runtimeabi.DecodeKernelHandleV1(word(16))
		digest := runtimeabi.ActivationDescriptorDigestBytesV1()
		return ok && domain <= runtimeabi.MaximumDomainsV1 && word(24) != 0 &&
			bytes.Equal(row[32:64], digest[:]) && word(168) == cancel
	case runtimeabi.ActivationTicketRetiredV1:
		// Only the fully scrubbed post-unbind form is accepted. Retained
		// owner fields from a model-only completion retirement need a closed
		// Actor/Task proof and are outside this narrow byte candidate.
		return generation >= runtimeabi.ActivationTerminalFirstV1 && zero(16, 64) &&
			word(168) == cancel|uint64(runtimeabi.CancelReasonShutdownV1)
	}
	return false
}

func (c *actorTerminalCodeV3) emitKernelActorCensusHelpersV3(closed actorTerminalIdentityV3) {
	x, g := c.emitter(), c.g
	bad := "logical_global_queue_invalid"
	g.label("logical_row_global_queue")
	x.groupImm32(true, 7, 2, 4096)
	g.je(bad)
	g.ja(bad)
	x.load64(0, 7, 0)
	x.cmp64Imm8(0, 0)
	g.je(bad)
	actorTerminalZeroWordsV3(x, 7, 8, 16, bad)
	x.xor32(0, 0)
	g.code = append(g.code, 0xc3)
	g.label(bad)
	x.mov32Imm(0, 1)
	g.code = append(g.code, 0xc3)

	bad = "logical_activation_ticket_invalid"
	g.label("logical_row_activation_ticket")
	x.groupImm32(true, 7, 2, 4096)
	g.je(bad)
	g.ja(bad)
	x.load64(0, 7, 0)
	x.mov64(8, 0)
	x.groupImm32(true, 4, 8, 65535)
	x.cmp64Imm8(8, 1)
	g.jne(bad)
	x.mov64(10, 0)
	x.shift64Imm8(10, 5, 32)
	x.cmp64Imm8(10, 0)
	g.je(bad)
	x.mov64(9, 0)
	x.shift64Imm8(9, 5, 16)
	x.groupImm32(true, 4, 9, 65535)
	actorTerminalZeroWordsV3(x, 7, 8, 16, bad)
	actorTerminalZeroWordsV3(x, 7, 64, 168, bad)
	actorTerminalZeroWordsV3(x, 7, 176, 192, bad)
	x.mov64(8, 10)
	x.shift64Imm8(8, 4, 32)
	x.cmp64Imm8(9, 1)
	g.je("logical_activation_ticket_dormant")
	x.cmp64Imm8(9, 0)
	g.je("logical_activation_ticket_scrubbed")
	x.cmp64Imm8(9, 5)
	g.jne(bad)
	appendRuntimeTrustedMov64ImmV1(x, 2, uint64(runtimeabi.ActivationTerminalFirstV1))
	appendRuntimeTrustedCmp64V1(x, 10, 2)
	g.jb(bad)
	x.add64Imm32(8, int(runtimeabi.CancelReasonShutdownV1))
	g.label("logical_activation_ticket_scrubbed")
	actorTerminalZeroWordsV3(x, 7, 16, 64, bad)
	g.jmp("logical_activation_ticket_cancel")
	g.label("logical_activation_ticket_dormant")
	x.load64(0, 7, 16)
	x.mov64(2, 0)
	x.shift64Imm8(2, 5, 32)
	x.cmp64Imm8(2, 0)
	g.je(bad)
	x.shift64Imm8(0, 4, 32)
	x.shift64Imm8(0, 5, 32)
	x.cmp64Imm8(0, 0)
	g.je(bad)
	x.groupImm32(true, 7, 0, runtimeabi.MaximumDomainsV1)
	g.ja(bad)
	x.load64(0, 7, 24)
	x.cmp64Imm8(0, 0)
	g.je(bad)
	digest := runtimeabi.ActivationDescriptorDigestBytesV1()
	for at := 0; at < 32; at += 8 {
		x.load64(0, 7, 32+at)
		actorTerminalEqualLiteralV3(x, 0, binary.LittleEndian.Uint64(digest[at:]), bad)
	}
	g.label("logical_activation_ticket_cancel")
	x.load64(0, 7, 168)
	appendRuntimeTrustedCmp64V1(x, 0, 8)
	g.jne(bad)
	x.xor32(0, 0)
	g.code = append(g.code, 0xc3)
	g.label(bad)
	x.mov32Imm(0, 1)
	g.code = append(g.code, 0xc3)
	for _, r := range actorTerminalKernelActorRangesV3() {
		c.emitLogicalCensusV3(r, closed.kernelActor)
	}
}
