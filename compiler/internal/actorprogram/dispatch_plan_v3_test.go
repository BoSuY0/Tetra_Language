package actorprogram

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"testing"
)

func dispatchFixtureForTestV3(t *testing.T, kinds []EntryKindV1) (RegistryV1, DispatchBindingV3) {
	t.Helper()
	r := dispatchRegistryForKindsV2(t, kinds)
	b := DispatchBindingV3{DispatchSectionAddress: 0x400000,
		RegistryAddress: 0x20000000, ProviderSectionAddress: 0x600000,
	}
	b.LeafSectionAddress = b.DispatchSectionAddress +
		uint64(DispatchSectionBytesV2(r.Header.ActorRowCount, r.Header.TaskRowCount))
	d, err := BuildLeafDirectoryV2(r, b.LeafSectionAddress, b.RegistryAddress,
		leafCodesForTestV2(r, b.LeafSectionAddress, b.RegistryAddress))
	if err != nil {
		t.Fatal(err)
	}
	p := mustProviderDirectoryForTestV2(t)
	b.LeafDirectoryBytes, b.LeafSectionBytes = d.Bytes, d.Code
	b.ProviderDirectoryBytes, b.ProviderSectionBytes = p.Bytes, p.Code
	return r, b
}

func TestDispatchPlanV3BalancedTreeAndVersionedProof(t *testing.T) {
	for _, kinds := range [][]EntryKindV1{nil, {1}, {2}, {1, 2, 1},
		repeatedDispatchKindsV2(MaxRowsV1, 1),
		append([]EntryKindV1{1}, repeatedDispatchKindsV2(MaxRowsV1-1, 2)...)} {
		t.Run(fmt.Sprintf("rows%d_first%v", len(kinds), kinds[:minLengthV3(len(kinds))]),
			func(t *testing.T) {
				r, b := dispatchFixtureForTestV3(t, kinds)
				plan, err := BuildDispatchPlanV3(r, b)
				if err != nil {
					t.Fatal(err)
				}
				if err := ValidateDispatchPlanV3(r, plan, b); err != nil {
					t.Fatal(err)
				}
				if len(plan.Rel32Sites) != len(kinds)*3+2 || plan.MaxComparisons > 13 ||
					len(plan.Code) > 94256 {
					t.Fatal("bounded dispatch geometry differs")
				}
				checkDispatchProofV3(t, r, plan)
				leaves, err := ParseLeafDirectoryV2(b.LeafDirectoryBytes, b.LeafSectionBytes,
					r, b.LeafSectionAddress, b.RegistryAddress)
				if err != nil {
					t.Fatal(err)
				}
				ids := []uint32{0, FirstEntryIDV1 - 1, LastEntryIDV1 + 1, math.MaxUint32}
				for _, row := range r.Rows {
					ids = append(ids, row.EntryID)
				}
				for _, kind := range []EntryKindV1{1, 2} {
					for _, id := range ids {
						leaf, ok := leaves.Row(id)
						want := uint64(0)
						if ok && leaf.EntryKind == kind {
							want = b.LeafSectionAddress + leaf.LeafOffset
						}
						got := walkDispatchForTestV3(t, plan, b, kind, id)
						if got != want {
							t.Fatalf("kind%d id%x target%x want%x", kind, id, got, want)
						}
					}
				}
				poison := r
				poison.Rows = append([]RowV1(nil), r.Rows...)
				poison.Header.ActorRowCount = math.MaxUint32
				if len(poison.Rows) != 0 {
					poison.Rows[0].EntryID++
				}
				fresh, err := BuildDispatchPlanV3(poison, b)
				if err != nil || !reflect.DeepEqual(plan, fresh) {
					t.Fatal("mutable registry metadata controlled the canonical bytes")
				}
			})
	}
}

func minLengthV3(length int) int {
	if length == 0 {
		return 0
	}
	return 1
}

func checkDispatchProofV3(t *testing.T, r RegistryV1, plan DispatchPlanV3) {
	t.Helper()
	preimage := []byte("tetra.actor-task-program-dispatch-plan.provider-bound.linux-x64.v3\x00")
	preimage = append(preimage, plan.ProviderDigest[:]...)
	preimage = append(preimage, plan.LeafDirectoryDigest[:]...)
	for _, role := range []DispatchRoleV3{3, 4} {
		abi, _ := DispatchRoleCallABIDigestV3(role)
		preimage = append(preimage, abi[:]...)
	}
	preimage = binary.LittleEndian.AppendUint32(preimage, r.Header.ActorRowCount)
	preimage = append(preimage, plan.ActorTreeEncoding...)
	preimage = binary.LittleEndian.AppendUint32(preimage, r.Header.TaskRowCount)
	preimage = append(preimage, plan.TaskTreeEncoding...)
	if sha256.Sum256(preimage) != plan.PlanDigest ||
		!bytes.Equal(plan.Proof[:32], plan.PlanDigest[:]) ||
		!bytes.Equal(plan.Proof[32:], r.Header.RegistryDigest[:]) {
		t.Fatal("independent provider/ABI/tree proof mismatch")
	}
	for i, row := range r.Rows {
		abi, _ := leafCallABIDigestV3(row.Kind)
		input := []byte("tetra.actor-task-program-dispatch-case.v2\x00")
		input = binary.LittleEndian.AppendUint32(input, row.EntryID)
		input = binary.LittleEndian.AppendUint16(input, uint16(row.Kind))
		input = binary.LittleEndian.AppendUint16(input, row.SpawnOperation)
		input = append(input, row.EntrySymbolDigest[:]...)
		input = append(input, abi[:]...)
		input = append(input, row.RowDigest[:]...)
		if sha256.Sum256(input) != plan.Cases[i].Digest {
			t.Fatal("independent case digest mismatch")
		}
	}
}

func walkDispatchForTestV3(
	t *testing.T, plan DispatchPlanV3, b DispatchBindingV3, kind EntryKindV1, id uint32,
) uint64 {
	t.Helper()
	slice := plan.ActorSlice
	if kind == EntryKindTaskV1 {
		slice = plan.TaskSlice
	}
	offset := slice.StartOffset
	for depth := 0; depth <= 13; depth++ {
		if offset == slice.FailureOffset {
			return 0
		}
		if depth == 13 || offset < slice.StartOffset || offset+23 > slice.FailureOffset {
			t.Fatal("tree exceeded its comparison or owned extent bound")
		}
		node := plan.Code[offset:][:23]
		if !bytes.Equal(node[:2], []byte{0x81, 0xff}) ||
			!bytes.Equal(node[6:8], []byte{0x0f, 0x84}) ||
			!bytes.Equal(node[12:14], []byte{0x0f, 0x82}) || node[18] != 0xe9 {
			t.Fatal("unexpected direct-tree grammar")
		}
		pivot := binary.LittleEndian.Uint32(node[2:6])
		field := 19
		if id == pivot {
			field = 8
		} else if id < pivot {
			field = 14
		}
		delta := int64(int32(binary.LittleEndian.Uint32(node[field:])))
		target := uint64(int64(b.DispatchSectionAddress+uint64(offset)+uint64(field+4)) + delta)
		if id == pivot {
			return target
		}
		if target < b.DispatchSectionAddress || target-b.DispatchSectionAddress > math.MaxUint32 {
			t.Fatal("non-leaf branch escaped dispatcher")
		}
		offset = uint32(target - b.DispatchSectionAddress)
	}
	t.Fatal("unreachable traversal limit")
	return 0
}

func TestDispatchPlanV3RejectsSubstitutionAndMutations(t *testing.T) {
	r, b := dispatchFixtureForTestV3(t, []EntryKindV1{1, 2, 1})
	plan, err := BuildDispatchPlanV3(r, b)
	if err != nil {
		t.Fatal(err)
	}
	for i := range plan.Code {
		bad := plan.Clone()
		bad.Code[i] ^= 1
		if ValidateDispatchPlanV3(r, bad, b) == nil {
			t.Fatalf("accepted Code byte %d", i)
		}
	}
	for _, mutate := range []func(*DispatchPlanV3){
		func(p *DispatchPlanV3) { p.Proof[0] ^= 1 },
		func(p *DispatchPlanV3) { p.PlanDigest[0] ^= 1 },
		func(p *DispatchPlanV3) { p.ProviderDigest[0] ^= 1 },
		func(p *DispatchPlanV3) { p.LeafDirectoryDigest[0] ^= 1 },
		func(p *DispatchPlanV3) { p.ActorTreeEncoding[0] ^= 1 },
		func(p *DispatchPlanV3) { p.TaskTreeEncoding[0] ^= 1 },
		func(p *DispatchPlanV3) { p.ActorSlice.RowCount++ },
		func(p *DispatchPlanV3) { p.TaskSlice.FailureOffset++ },
		func(p *DispatchPlanV3) { p.MaxComparisons++ },
		func(p *DispatchPlanV3) { p.Cases[0].Digest[0] ^= 1 },
		func(p *DispatchPlanV3) { p.Rel32Sites[0].TargetAddress++ },
	} {
		bad := plan.Clone()
		mutate(&bad)
		if ValidateDispatchPlanV3(r, bad, b) == nil {
			t.Fatal("accepted metadata substitution")
		}
	}
	for _, mutate := range []func(*DispatchBindingV3){
		func(b *DispatchBindingV3) { b.ProviderDirectoryBytes[128+56] ^= 1 },
		func(b *DispatchBindingV3) { b.ProviderSectionBytes[0] ^= 1 },
		func(b *DispatchBindingV3) { b.LeafDirectoryBytes[128+96] ^= 1 },
		func(b *DispatchBindingV3) { b.LeafSectionBytes[0] ^= 1 },
		func(b *DispatchBindingV3) { b.DispatchSectionAddress++ },
		func(b *DispatchBindingV3) { b.DispatchSectionAddress = math.MaxUint64 &^ 15 },
		func(b *DispatchBindingV3) { b.ProviderSectionAddress = b.DispatchSectionAddress },
		func(b *DispatchBindingV3) { b.ProviderSectionAddress = b.RegistryAddress },
		func(b *DispatchBindingV3) { b.ProviderSectionAddress = math.MaxUint64 &^ 15 },
		func(b *DispatchBindingV3) { b.LeafSectionAddress += 16 },
	} {
		bad := b.Clone()
		mutate(&bad)
		if _, err := BuildDispatchPlanV3(r, bad); err == nil {
			t.Fatal("accepted changed or overlapping bound payload")
		}
	}
	oldProviders := dispatchProviderFixtureV2(t, b.ProviderSectionAddress)
	oldLeaves, err := BuildFixtureLeafSectionV2(r, b.LeafSectionAddress, b.RegistryAddress)
	if err != nil {
		t.Fatal(err)
	}
	for _, predecessor := range []string{"provider", "leaf"} {
		bad := b.Clone()
		if predecessor == "provider" {
			bad.ProviderDirectoryBytes, bad.ProviderSectionBytes = oldProviders.Bytes, oldProviders.Code
		} else {
			bad.LeafDirectoryBytes, bad.LeafSectionBytes = oldLeaves.Bytes, oldLeaves.Code
		}
		if _, err := BuildDispatchPlanV3(r, bad); err == nil {
			t.Fatalf("accepted predecessor %s payload", predecessor)
		}
	}
	if _, err := BuildDispatchPlanV2(r, DispatchBindingV2(b)); err == nil {
		t.Fatal("predecessor accepted successor payloads")
	}
	if err := ValidateDispatchPlanV3(r, plan, b); err != nil {
		t.Fatalf("mutation leaked through clones: %v", err)
	}
}
