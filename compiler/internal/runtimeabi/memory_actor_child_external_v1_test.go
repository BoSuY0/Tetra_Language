package runtimeabi

import (
	"encoding/hex"
	"testing"
)

func TestMemoryActorChildExternalV1ClosedMappings(t *testing.T) {
	want := []struct {
		kind, rank, entry uint32
		extent            uint64
		digest            string
	}{
		{1, 1, 2, 262_144, "89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8"},
		{2, 2, 1, 46_153_728, "bbe8a09823bb2b0d4588099fd72329bf375210347451774498629809eeace462"},
		{3, 3, 1, 67_108_864, "f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee"},
		{4, 3, 2, 16_777_216, "f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee"},
		{5, 5, 1, 2_113_536, "377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af"},
		{6, 5, 2, 548_864, "377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af"},
	}
	var total uint64
	for _, row := range want {
		got, ok := MemoryActorChildDescriptorForKindV1(MemoryActorChildKindV1(row.kind))
		if !ok || uint32(got.Kind) != row.kind || got.GroupRank != row.rank ||
			got.EntryKind != row.entry || got.Extent != row.extent ||
			hex.EncodeToString(got.LayoutDigest[:]) != row.digest || got.Extent%4096 != 0 {
			t.Fatalf("kind %d has wrong closed mapping: %+v, present=%v", row.kind, got, ok)
		}
		total += got.Extent
	}
	if total != 132_964_352 {
		t.Fatalf("fixed charge changed: %d", total)
	}
	for _, kind := range []MemoryActorChildKindV1{0, 7, ^MemoryActorChildKindV1(0)} {
		if _, ok := MemoryActorChildDescriptorForKindV1(kind); ok {
			t.Fatalf("unknown kind %d acquired a mapping", kind)
		}
	}
}

func TestMemoryActorChildExternalV1LedgerAndPrivateSymbols(t *testing.T) {
	if MemoryActorChildLedgerBytesV1 != 1280 || MemoryActorChildRequiredMaskV1 != 0x3f ||
		MemoryActorChildHeaderBytesV1%64 != 0 || MemoryActorChildRowBytesV1%64 != 0 ||
		MemoryActorChildRowReceiptDigestOffsetV1+32 > MemoryActorChildRowBytesV1 ||
		MemoryActorChildOutReservedOffsetV1+4 != MemoryActorChildOutBytesV1 {
		t.Fatal("protected ledger or out64 layout changed")
	}
	seen := map[string]bool{}
	for _, entry := range MemoryActorChildPrivateSymbolsV1() {
		if entry.Name == "" || seen[entry.Name] || entry.ReturnSlots != 1 ||
			entry.Digest == ([32]byte{}) {
			t.Fatalf("invalid private entry: %+v", entry)
		}
		seen[entry.Name] = true
	}
	if len(seen) != 7 {
		t.Fatalf("private entry count: %d", len(seen))
	}
}
