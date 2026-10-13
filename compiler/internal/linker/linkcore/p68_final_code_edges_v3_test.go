package linkcore

import (
	"slices"
	"testing"

	"golang.org/x/arch/x86/x86asm"
	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
)

func TestP68FinalCodeDecoderSeparatesImmediateFromCallV3(t *testing.T) {
	// B8 embeds E8 as an immediate byte; only the following RET is executable.
	decoded, err := decodeP68FinalCodeExtentV3(
		[]byte{0xb8, 0xe8, 0, 0, 0, 0xc3}, 0x1000,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.transfers) != 0 ||
		!slices.Equal(decoded.starts, []uint64{0x1000, 0x1005}) {
		t.Fatalf("decoded embedded E8 as control: starts=%#v edges=%#v",
			decoded.starts, decoded.transfers)
	}
	call, err := decodeP68FinalCodeExtentV3(
		[]byte{0xe8, 0, 0, 0, 0, 0xc3}, 0x2000,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(call.transfers) != 1 || call.transfers[0].at != 0x2000 ||
		call.transfers[0].target != 0x2005 || call.transfers[0].op != x64decode.OpCALL {
		t.Fatalf("missing real CALL: %#v", call.transfers)
	}
}

func TestP68FinalCodeDecoderRejectsExceptionalSystemControlV3(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
		op   x86asm.Op
	}{
		{"int80", []byte{0xcd, 0x80}, x86asm.INT},
		{"int80-with-segment-prefix", []byte{0x2e, 0xcd, 0x80}, x86asm.INT},
		{"int3", []byte{0xcc}, x86asm.INT},
		{"icebp", []byte{0xf1}, x86asm.ICEBP},
		{"rsm", []byte{0x0f, 0xaa}, x86asm.RSM},
		{"xabort", []byte{0xc6, 0xf8, 0x01}, x86asm.XABORT},
		{"xend", []byte{0x0f, 0x01, 0xd5}, x86asm.XEND},
		{"xbegin", []byte{0xc7, 0xf8, 0, 0, 0, 0}, x86asm.XBEGIN},
		{"sysenter", []byte{0x0f, 0x34}, x86asm.SYSENTER},
		{"sysexit", []byte{0x0f, 0x35}, x86asm.SYSEXIT},
		{"sysret", []byte{0x0f, 0x07}, x86asm.SYSRET},
		{"iretq", []byte{0x48, 0xcf}, x86asm.IRETQ},
	} {
		t.Run(test.name, func(t *testing.T) {
			instruction, err := x86asm.Decode(test.code, 64)
			if err != nil || instruction.Op != test.op || instruction.Len != len(test.code) {
				t.Fatalf(
					"real decoder class = %v length %d, error %v; want %v",
					instruction.Op,
					instruction.Len,
					err,
					test.op,
				)
			}
			code := append(append([]byte(nil), test.code...), 0xc3)
			if _, err := inventoryP68FinalCodeExtentV3(code, 0x4000); err == nil {
				t.Fatal("exceptional or system control was accepted as ordinary Code")
			}
			if _, err := p68ReachableFinalCodeV3(code,
				[]p68FinalRXExtentV3{{0, len(code)}}, []int{0}, 0x4000); err == nil {
				t.Fatal("exceptional or system control was accepted as ordinary final RX")
			}
		})
	}
	for _, test := range []struct {
		name string
		code []byte
	}{
		{"into-invalid-in-long-mode", []byte{0xce}},
		{"bound-invalid-in-long-mode", []byte{0x62, 0x00}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if instruction, err := x86asm.Decode(test.code, 64); err == nil && instruction.Op != 0 {
				t.Fatalf("fixture unexpectedly decoded in long mode as %s", instruction.Op)
			}
			if _, err := inventoryP68FinalCodeExtentV3(test.code, 0x4000); err == nil {
				t.Fatal("invalid long-mode control was accepted")
			}
		})
	}
}

func TestP68FinalCodeDecoderRejectsInteriorAndIndirectEdgesV3(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
	}{
		{"jump into own immediate", []byte{0xeb, 0xff, 0xc3}},
		{"register call", []byte{0xff, 0xd0, 0xc3}},
		{"register jump", []byte{0xff, 0xe0, 0xc3}},
		{"RIP-memory call", []byte{0xff, 0x15, 0, 0, 0, 0, 0xc3}},
		{"truncated instruction", []byte{0x0f}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodeP68FinalCodeExtentV3(test.code, 0x3000); err == nil {
				t.Fatal("unproved or undecodable control was accepted")
			}
		})
	}
}

func TestP68FinalCodeDecoderInventoriesUnresolvedIndirectV3(t *testing.T) {
	// FF 15 reads a pointer from a RIP-relative data slot. Its displacement
	// does not name a direct Code target, even when the slot address is in Code.
	code := []byte{0xff, 0x15, 0, 0, 0, 0, 0xff, 0xd0, 0xff, 0xe0, 0xc3}
	inventory, err := inventoryP68FinalCodeExtentV3(code, 0x4000)
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.transfers) != 0 || len(inventory.indirect) != 3 {
		t.Fatalf("indirect Code misclassified: %#v", inventory)
	}
	if first := inventory.indirect[0]; first.at != 0x4000 ||
		first.op != x64decode.OpCALL || !first.hasDataSlot || first.dataSlot != 0x4006 {
		t.Fatalf("RIP-memory CALL data slot = %#v", first)
	}
	for index, at := range []uint64{0x4006, 0x4008} {
		site := inventory.indirect[index+1]
		if site.at != at || site.hasDataSlot ||
			(index == 0 && site.op != x64decode.OpCALL) ||
			(index == 1 && site.op != x64decode.OpJMP) {
			t.Fatalf("register indirect site %d = %#v", index, site)
		}
	}
	if _, err := decodeP68FinalCodeExtentV3(code, 0x4000); err == nil {
		t.Fatal("strict final decoder admitted unresolved indirect control")
	}
}

func TestP68FinalCodeDecoderLeavesCrossExtentEdgeUnresolvedV3(t *testing.T) {
	decoded, err := decodeP68FinalCodeExtentV3(
		[]byte{0xe8, 0xfb, 0x0f, 0, 0, 0xc3}, 0x4000,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.transfers) != 1 || decoded.transfers[0].target != 0x5000 {
		t.Fatalf("cross-extent target = %#v", decoded.transfers)
	}
}

func TestP68FinalCodeDecoderFindsForeignRawCallV3(t *testing.T) {
	// The source CALL has no TOBJ relocation. A metadata-only inventory misses it.
	extents, err := decodeP68FinalImageCodeV3([]p68FinalImageCodeV3{
		{base: 0x5000, code: []byte{0xc3}},
		{base: 0x4000, code: []byte{0xe8, 0xfb, 0x0f, 0, 0, 0xc3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(extents) != 2 || extents[0].base != 0x4000 ||
		len(extents[0].transfers) != 1 || extents[0].transfers[0].target != 0x5000 {
		t.Fatalf("foreign raw CALL was not inventoried: %#v", extents)
	}
}

func TestP68FinalCodeDecoderRejectsCrossExtentInteriorAndOverlapV3(t *testing.T) {
	for _, test := range []struct {
		name    string
		sources []p68FinalImageCodeV3
	}{
		{"cross-extent interior", []p68FinalImageCodeV3{
			{base: 0x4000, code: []byte{0xe8, 0xfc, 0x0f, 0, 0, 0xc3}},
			{base: 0x5000, code: []byte{0x66, 0x90, 0xc3}},
		}},
		{"overlap", []p68FinalImageCodeV3{
			{base: 0x4000, code: []byte{0x90, 0xc3}},
			{base: 0x4001, code: []byte{0xc3}},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodeP68FinalImageCodeV3(test.sources); err == nil {
				t.Fatal("unproved final Code geometry was accepted")
			}
		})
	}
}

func TestP68FinalCodeDecoderFindsNativeBridgeCallV3(t *testing.T) {
	bridge, err := trustedunits.BuildActorRuntimeEntryBridgeObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeP68FinalCodeExtentV3(bridge.Code, 0)
	if err != nil {
		t.Fatal(err)
	}
	var callAt uint64
	for _, relocation := range bridge.Relocs {
		if relocation.Kind == tobj.RelocCallRel32 &&
			relocation.Name == trustedunits.ActorRuntimeRootBootstrapSymbolV2 {
			callAt = uint64(relocation.At - 1)
		}
	}
	if callAt == 0 {
		t.Fatal("closed native bridge CALL is absent")
	}
	count := 0
	for _, transfer := range decoded.transfers {
		if transfer.at == callAt && transfer.op == x64decode.OpCALL {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("native bridge CALL at %#x appeared %d times", callAt, count)
	}
}
