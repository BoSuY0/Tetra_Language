package memrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// These are pure constructor/replay tests. No frame, FS, ACTIVE word, live FD,
// source publication, writer exclusion or successful native reclaim is injected.
func TestLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3DistinctResource(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	old, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	current, err := BuildLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinuxX64KernelNormalStackCloneOwnerCandidateV2(
		identity,
		bindings,
		old,
	); err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(
		identity,
		bindings,
		current,
	); err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinuxX64KernelNormalStackCloneOwnerCandidateV2(
		identity,
		bindings,
		current,
	); err == nil {
		t.Fatal("process-image variant passed the complete V2 replay")
	}
	if err := ValidateLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(
		identity,
		bindings,
		old,
	); err == nil {
		t.Fatal("old static/M2 row passed the distinct process-image replay")
	}
	if old.Module == current.Module || old.CompilerVersion == current.CompilerVersion ||
		!bytes.Equal(old.Data, current.Data) || len(current.Data) != 320 ||
		!reflect.DeepEqual(old.RequirementProfile, current.RequirementProfile) ||
		old.BSSBytes != current.BSSBytes || old.BSSAlign != current.BSSAlign {
		t.Fatal("distinct source identity changed the shared charged owner geometry")
	}
	for _, name := range []string{
		KernelNormalStackCloneOwnerLedgerSymbolV2,
		KernelNormalStackCloneOwnerOutputSymbolV2,
	} {
		if actorProcessImageSymbolForTestV3(
			t,
			old,
			name,
		) != actorProcessImageSymbolForTestV3(
			t,
			current,
			name,
		) {
			t.Fatal("shared protected ledger or lease identity changed")
		}
	}
	if len(current.Symbols) != len(old.Symbols) {
		t.Fatal("variant added an unrelated operation or public entry")
	}
	if actorProcessImageSymbolForTestV3(
		t,
		current,
		KernelNormalStackCloneOwnerProcessImageReclaimSymbolV3,
	).ContractDigest ==
		actorProcessImageSymbolForTestV3(
			t,
			old,
			KernelNormalStackCloneOwnerReclaimSymbolV2,
		).ContractDigest {
		t.Fatal("new resource receiver copied the old reclaim contract")
	}
	oldWire, err := tobj.MarshalObject(old)
	if err != nil {
		t.Fatal(err)
	}
	// The sole integrator must separately compare this complete serialized V2
	// wire against the actual pre-factoring source. This log is not that proof.
	t.Logf("current-V2-whole-wire SHA256=%x bytes=%d", sha256.Sum256(oldWire), len(oldWire))
}

func TestLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3PreservesOperationsAndFences(
	t *testing.T,
) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	old, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	current, err := BuildLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		KernelNormalStackCloneOwnerCreateSymbolV2, KernelNormalStackCloneOwnerArmSymbolV2,
		KernelNormalStackCloneOwnerResultSymbolV2, KernelNormalStackCloneOwnerAbortSymbolV2,
		KernelNormalStackCloneOwnerBindChildrenSymbolV2,
	} {
		t.Run(name, func(t *testing.T) {
			if actorProcessImageSymbolForTestV3(
				t,
				old,
				name,
			) != actorProcessImageSymbolForTestV3(
				t,
				current,
				name,
			) ||
				!bytes.Equal(
					actorNativeSymbolCodeForTestV2(t, old, name),
					actorNativeSymbolCodeForTestV2(t, current, name),
				) {
				t.Fatal("one of the five unchanged genuine V2 operations changed")
			}
		})
	}
	oldSites, err := LinuxX64KernelNormalStackCloneOwnerReceiverSitesV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	sites, err := LinuxX64KernelNormalStackCloneOwnerProcessImageReceiverSitesV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateKernelNormalStackCloneOwnerReceiverSitesForResourceV3(
		current,
		sites,
		cloneStackProcessImageResourceV3,
	); err != nil {
		t.Fatal(err)
	}
	if len(sites) != 6 || len(oldSites) != len(sites) {
		t.Fatal("closed six-operation inventory differs")
	}
	for index := 0; index < len(sites); index++ {
		before, after := oldSites[index], sites[index]
		if index != 4 {
			if before != after {
				t.Fatal("an unchanged operation's actual receiver observations changed")
			}
			continue
		}
		if before.Final.FenceTemplate != after.Final.FenceTemplate ||
			before.Final.FenceOffset != after.Final.FenceOffset ||
			before.Final.NextMutationOffset != after.Final.NextMutationOffset ||
			before.Final.FenceTarget != after.Final.FenceTarget {
			t.Fatal("process-image evidence changed the real unconditional reclaim fence")
		}
	}
	for _, index := range []int{4, 5} {
		entry := sites[index]
		fence := current.Code[entry.Final.FenceOffset:entry.Final.NextMutationOffset]
		if len(fence) != 10 || fence[0] != 0xb8 ||
			binary.LittleEndian.Uint32(fence[1:5]) != uint32(runtimeabi.MemoryRuntimeV2StatusBusy) ||
			fence[5] != 0xe9 ||
			int64(
				entry.Final.NextMutationOffset,
			)+int64(
				int32(binary.LittleEndian.Uint32(fence[6:])),
			) != int64(
				entry.Final.FenceTarget,
			) {
			t.Fatal("resource evidence can reach reader168, startup176, unmap or debit")
		}
	}
	detached := append([]KernelNormalStackCloneOwnerReceiverEntryV2(nil), sites...)
	detached[4].Final.FenceTemplate[5] = 0x90
	if err := validateKernelNormalStackCloneOwnerReceiverSitesForResourceV3(
		current,
		detached,
		cloneStackProcessImageResourceV3,
	); err == nil {
		t.Fatal("mutated detached fence observation accepted")
	}
	fresh, err := LinuxX64KernelNormalStackCloneOwnerProcessImageReceiverSitesV3(identity, bindings)
	if err != nil || !reflect.DeepEqual(fresh, sites) {
		t.Fatal("detached view mutation changed source construction")
	}
}

func TestLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3FixedABI(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	if err := verifyKernelNormalStackCloneOwnerProcessImageABIV3(); err != nil {
		t.Fatal(err)
	}
	current, err := BuildLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	sites, err := LinuxX64KernelNormalStackCloneOwnerProcessImageReceiverSitesV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	entry := sites[4]
	if entry.Name != KernelNormalStackCloneOwnerProcessImageReclaimSymbolV3 ||
		entry.Final.ResourceOffset == 0 || entry.Final.DrainOffset <= entry.Final.ResourceOffset {
		t.Fatal("real final resource check is not part of the reclaim body")
	}
	final := current.Code[entry.Final.ResourceOffset:entry.Final.DrainOffset]
	for index, value := range runtimeabi.RuntimeProcessImageResourceFixedFieldsV2() {
		if !bytes.Contains(final, actorProcessImageCompareForTestV3(int32(index*8), value)) {
			t.Fatal("actual resource receiver did not emit a shared fixed field")
		}
	}
	for _, digest := range []struct {
		offset int32
		value  [32]byte
	}{
		{
			runtimeabi.RuntimeProcessImageResourceNativeOriginDigestOffsetV2,
			runtimeabi.RuntimeProcessImageResourceNativeOriginDigestV2(),
		},
		{
			runtimeabi.RuntimeProcessImageResourcePolicyDigestOffsetV2,
			runtimeabi.RuntimeProcessImageResourcePolicyDigestV2(),
		},
	} {
		for word := 0; word < 4; word++ {
			value := binary.LittleEndian.Uint64(digest.value[word*8:])
			if !bytes.Contains(
				final,
				actorProcessImageCompareForTestV3(digest.offset+int32(word*8), value),
			) {
				t.Fatal("actual receiver omitted a shared approved digest word")
			}
		}
	}
	alignmentAt := actorProcessImageResourceAlignmentAtForTestV3(t, current, entry)
	if !bytes.Equal(current.Code[alignmentAt:alignmentAt+6], []byte{0x48, 0xa9, 63, 0, 0, 0}) {
		t.Fatal("the actual positive getter branch does not require exact64 row alignment")
	}
	getterCount := 0
	for _, relocation := range current.Relocs {
		if relocation.Name == KernelNormalStackCloneOwnerImageResourceGetterSymbolV2 {
			t.Fatal("new receiver retained the old static/M2 getter")
		}
		if relocation.Name == KernelNormalStackCloneOwnerProcessImageResourceGetterSymbolV3 {
			if relocation.Kind != tobj.RelocCallRel32 || relocation.Addend != 0 ||
				relocation.At <= entry.CodeOffset || relocation.At+4 >= entry.CodeOffset+entry.CodeBytes ||
				current.Code[relocation.At-1] != 0xe8 {
				t.Fatal("new resource getter is not an actual owned reclaim E8")
			}
			returned := actorProcessImageSymbolForTestV3(
				t,
				current,
				KernelNormalStackCloneOwnerProcessImageResourceReturnSymbolV3,
			)
			if returned.Section != tobj.SymbolSectionCodeV1 || returned.Offset != relocation.At+4 {
				t.Fatal("new resource return is not after its actual E8")
			}
			getterCount++
		}
	}
	if getterCount != 1 {
		t.Fatal("missing or duplicated resource getter")
	}
	policy := runtimeabi.RuntimeProcessImageResourcePolicyPreimageV2()
	for _, clause := range []string{
		"function_NoEscape=unclaimed\n",
		"grade=none\n",
		"credit=none\n",
		"reclaim_permission=absent\n",
	} {
		if !strings.Contains(policy, clause) {
			t.Fatal("process-image policy added a grade, credit or native permission")
		}
	}
	if _, _, err := buildLinuxX64KernelNormalStackCloneOwnerForResourceV3(
		identity,
		bindings,
		kernelNormalStackCloneOwnerResourceKindV3(255),
	); err == nil {
		t.Fatal("unknown compiler resource kind fell back to old policy")
	}
}

func TestLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3RejectsSubstitution(
	t *testing.T,
) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	current, err := BuildLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	sites, err := LinuxX64KernelNormalStackCloneOwnerProcessImageReceiverSitesV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	entry := sites[4]
	magicAt := actorProcessImageCompareAtForTestV3(
		t,
		current,
		entry,
		runtimeabi.RuntimeProcessImageResourceMagicOffsetV2,
		runtimeabi.RuntimeProcessImageResourceRecordMagicV2,
	)
	policy := runtimeabi.RuntimeProcessImageResourcePolicyDigestV2()
	policyAt := actorProcessImageCompareAtForTestV3(
		t,
		current,
		entry,
		runtimeabi.RuntimeProcessImageResourcePolicyDigestOffsetV2,
		binary.LittleEndian.Uint64(policy[:8]),
	)
	oldPolicy := sha256.Sum256(
		[]byte("domain=domain:process\nplacement=static\ngrade=M2\nlifetime=image\ncredit=none\n"),
	)
	alignmentAt := actorProcessImageResourceAlignmentAtForTestV3(t, current, entry)
	for _, mutation := range []struct {
		name   string
		change func(*tobj.Object)
	}{
		{"old-static-getter", func(o *tobj.Object) {
			for index := range o.Relocs {
				if o.Relocs[index].Name == KernelNormalStackCloneOwnerProcessImageResourceGetterSymbolV3 {
					o.Relocs[index].Name = KernelNormalStackCloneOwnerImageResourceGetterSymbolV2
					return
				}
			}
			t.Fatal("actual new getter missing")
		}},
		{"unrelated-getter-return", func(o *tobj.Object) {
			for index := range o.Symbols {
				if o.Symbols[index].Name == KernelNormalStackCloneOwnerProcessImageResourceReturnSymbolV3 {
					o.Symbols[index].Offset++
					return
				}
			}
			t.Fatal("actual new return missing")
		}},
		{
			"old-row-magic",
			func(o *tobj.Object) { binary.LittleEndian.PutUint64(o.Code[magicAt+9:], 0x000033494d525441) },
		},
		{"old-row-alignment", func(o *tobj.Object) { o.Code[alignmentAt+2] = 7 }},
		{"old-static-M2-policy", func(o *tobj.Object) {
			binary.LittleEndian.PutUint64(o.Code[policyAt+9:], binary.LittleEndian.Uint64(oldPolicy[:8]))
		}},
		{"copied-reclaim-contract", func(o *tobj.Object) {
			old, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
			if err != nil {
				t.Fatal(err)
			}
			digest := actorProcessImageSymbolForTestV3(
				t,
				old,
				KernelNormalStackCloneOwnerReclaimSymbolV2,
			).ContractDigest
			for index := range o.Symbols {
				if o.Symbols[index].Name == entry.Name {
					o.Symbols[index].ContractDigest = digest
					return
				}
			}
			t.Fatal("actual reclaim missing")
		}},
		{"claimed-reader", func(o *tobj.Object) { o.Data[168] = 1 }},
		{"claimed-startup-join", func(o *tobj.Object) { o.Data[176] = 1 }},
		{"claimed-resource-permission", func(o *tobj.Object) {
			binary.LittleEndian.PutUint32(
				o.Code[entry.Final.FenceOffset+1:],
				uint32(runtimeabi.MemoryRuntimeV2StatusOK),
			)
		}},
		{"bypassed-resource-fence", func(o *tobj.Object) {
			binary.LittleEndian.PutUint32(o.Code[entry.Final.FenceOffset+6:], 0)
		}},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			copy := actorNativeCopyObjectForTestV2(t, current)
			mutation.change(copy)
			if err := ValidateLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(
				identity,
				bindings,
				copy,
			); err == nil {
				t.Fatal("substituted resource identity or native admission accepted")
			}
		})
	}
	if _, err := BuildLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(
		nil,
		bindings,
	); err == nil {
		t.Fatal("missing actual identity catalog accepted")
	}
	if err := ValidateLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(
		identity,
		bindings,
		nil,
	); err == nil {
		t.Fatal("missing actual emitted receiver accepted")
	}
}

func actorProcessImageSymbolForTestV3(t *testing.T, object *tobj.Object, name string) tobj.Symbol {
	t.Helper()
	var result tobj.Symbol
	matches := 0
	for _, symbol := range object.Symbols {
		if symbol.Name == name {
			result = symbol
			matches++
		}
	}
	if matches != 1 {
		t.Fatalf("actual symbol %s count=%d", name, matches)
	}
	return result
}

func actorProcessImageCompareForTestV3(offset int32, value uint64) []byte {
	body := []byte{0x48, 0x8b, 0x87, 0, 0, 0, 0, 0x48, 0xba, 0, 0, 0, 0, 0, 0, 0, 0, 0x48, 0x39, 0xd0}
	binary.LittleEndian.PutUint32(body[3:7], uint32(offset))
	binary.LittleEndian.PutUint64(body[9:17], value)
	return body
}

func actorProcessImageCompareAtForTestV3(
	t *testing.T,
	object *tobj.Object,
	entry KernelNormalStackCloneOwnerReceiverEntryV2,
	offset int32,
	value uint64,
) int {
	t.Helper()
	start, end := entry.Final.ResourceOffset, entry.Final.DrainOffset
	at := bytes.Index(object.Code[start:end], actorProcessImageCompareForTestV3(offset, value))
	if at < 0 {
		t.Fatal("actual final resource comparison absent")
	}
	return int(start) + at
}

func actorProcessImageResourceAlignmentAtForTestV3(
	t *testing.T,
	object *tobj.Object,
	entry KernelNormalStackCloneOwnerReceiverEntryV2,
) int {
	t.Helper()
	returned := actorProcessImageSymbolForTestV3(
		t,
		object,
		KernelNormalStackCloneOwnerProcessImageResourceReturnSymbolV3,
	)
	matches := 0
	for _, relocation := range object.Relocs {
		if relocation.Name == KernelNormalStackCloneOwnerProcessImageResourceGetterSymbolV3 {
			if relocation.Kind != tobj.RelocCallRel32 || relocation.Addend != 0 ||
				relocation.At == 0 || returned.Offset != relocation.At+4 ||
				object.Code[relocation.At-1] != 0xe8 {
				t.Fatal("resource row has no actual constructor-owned getter CALL/return")
			}
			matches++
		}
	}
	at, end := int(returned.Offset), int(entry.CodeOffset+entry.CodeBytes)
	if matches != 1 || at < int(entry.CodeOffset) || at+25 > end ||
		!bytes.Equal(object.Code[at:at+5], []byte{0x48, 0x85, 0xc0, 0x0f, 0x85}) ||
		object.Code[at+9] != 0xb8 ||
		binary.LittleEndian.Uint32(
			object.Code[at+10:at+14],
		) != uint32(
			runtimeabi.MemoryRuntimeV2StatusBusy,
		) ||
		object.Code[at+14] != 0xe9 {
		t.Fatal("resource return changed its native nonzero/BUSY branch template")
	}
	aligned := int64(at+9) + int64(int32(binary.LittleEndian.Uint32(object.Code[at+5:at+9])))
	if aligned != int64(at+19) || aligned+6 > int64(end) {
		t.Fatal("actual nonzero getter branch no longer reaches its own row alignment check")
	}
	return int(aligned)
}
