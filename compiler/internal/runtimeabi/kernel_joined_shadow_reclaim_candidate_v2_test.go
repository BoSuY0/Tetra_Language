// DRAFT: unapplied, unreviewed and untested. No execution or activation grant.
package runtimeabi

import (
	"encoding/binary"
	"testing"
)

// These are pure content fixtures. They create no mapping, native origin,
// provider, executable, file or process and cannot prove hardware behavior.
func kernelJoinedShadowReclaimFixtureV2() KernelJoinedShadowReclaimContentV2 {
	return KernelJoinedShadowReclaimContentV2{
		ABIVersion: 2, RecordBytes: 256, Class: KernelThreadClassReactorV1, ShadowRow: 64,
		RootGeneration: 0x100000001, OwnerGeneration: 0x200000002,
		WorkerGeneration: 0x300000003, ActivationGeneration: 0x400000004,
		ContextGeneration: 0x500000005, AttemptGeneration: 0x600000006,
		OwnerPhysicalID: 1, ChildPhysicalID: 0, OwnerTID: 100, ChildTID: 101,
		ParentTIDCell: 0x500000100, ChildTIDCell: 0x500000104,
		NormalMappingBase: 0x200000000, NormalMappingExtent: 270336,
		NormalUsableBase: 0x200001000, NormalUsableExtent: 262144,
		OldShadowBase: 0x300000000, OldShadowExtent: 262144,
		ShadowRowsBase: 0x400000000, ShadowRowsExtent: 8192,
		LedgerBase: 0x500000000, LedgerExtent: 512, InitialSSP: 0x300040000,
		ProcessDomain:      MemoryProcessRootDomainHandleV2,
		AllocatorAuthority: MemoryProcessRootAllocatorAuthorityV1,
		MmapPostSyscallRIP: 0x700000002, MunmapPostSyscallRIP: 0x700000102,
	}
}

func kernelJoinedShadowReclaimSuccessTraceV2() []KernelJoinedShadowReclaimPhaseV2 {
	return []KernelJoinedShadowReclaimPhaseV2{
		KernelJoinedShadowReclaimIssuedPreReadyV2,
		KernelJoinedShadowReclaimNormalPreparedV2,
		KernelJoinedShadowReclaimShadowBudgetReservedV2,
		KernelJoinedShadowReclaimCloneArmedV2,
		KernelJoinedShadowReclaimChildStartedV2,
		KernelJoinedShadowReclaimFirstChildCheckedV2,
		KernelJoinedShadowReclaimFiltersSealedV2,
		KernelJoinedShadowReclaimReadyPublishedV2,
		KernelJoinedShadowReclaimDrainedV2,
		KernelJoinedShadowReclaimJoinedV2,
		KernelJoinedShadowReclaimReservationClaimedV2,
		KernelJoinedShadowReclaimReservationHeldV2,
		KernelJoinedShadowReclaimReservationReleasedV2,
		KernelJoinedShadowReclaimShadowClosedV2,
		KernelJoinedShadowReclaimNormalReleasedV2,
		KernelJoinedShadowReclaimReceiptsCheckedV2,
		KernelJoinedShadowReclaimDebitedV2,
		KernelJoinedShadowReclaimClosedV2,
	}
}

func TestKernelJoinedShadowReclaimCandidateV2Wire(t *testing.T) {
	value := kernelJoinedShadowReclaimFixtureV2()
	wire, err := EncodeKernelJoinedShadowReclaimContentV2(value)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeKernelJoinedShadowReclaimContentV2(wire[:])
	if err != nil || got != value {
		t.Fatalf("round trip differs: %v", err)
	}
	generations := [...]uint64{value.RootGeneration, value.OwnerGeneration, value.WorkerGeneration,
		value.ActivationGeneration, value.ContextGeneration, value.AttemptGeneration}
	for i, want := range generations {
		if got := binary.LittleEndian.Uint64(wire[16+i*8 : 24+i*8]); got != want {
			t.Fatalf("generation %d lost width or wire position", i)
		}
	}
	for _, n := range []int{0, 255, 257} {
		bad := make([]byte, n)
		copy(bad, wire[:])
		if _, err := DecodeKernelJoinedShadowReclaimContentV2(bad); err == nil {
			t.Fatalf("wire extent %d accepted", n)
		}
	}
	for _, offset := range []int{0, 4, 8, 12, 232, 240, 248} {
		bad := wire
		bad[offset] ^= 0x80
		if _, err := DecodeKernelJoinedShadowReclaimContentV2(bad[:]); err == nil {
			t.Fatalf("header/reserved mutation at %d accepted", offset)
		}
	}
	value.AttemptGeneration = 0
	zero, err := EncodeKernelJoinedShadowReclaimContentV2(value)
	if err == nil || zero != ([KernelJoinedShadowReclaimBytesV2]byte{}) {
		t.Fatal("invalid encode did not refuse with zero output")
	}
}

func TestKernelJoinedShadowReclaimCandidateV2Geometry(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*KernelJoinedShadowReclaimContentV2)
	}{
		{"cpu_class", func(v *KernelJoinedShadowReclaimContentV2) { v.Class = KernelThreadClassCPUV1 }},
		{
			"blocking_class",
			func(v *KernelJoinedShadowReclaimContentV2) { v.Class = KernelThreadClassBlockingV1 },
		},
		{"main_row", func(v *KernelJoinedShadowReclaimContentV2) { v.ShadowRow = 0 }},
		{"foreign_owner", func(v *KernelJoinedShadowReclaimContentV2) { v.OwnerPhysicalID = 2 }},
		{"cpu_child", func(v *KernelJoinedShadowReclaimContentV2) { v.ChildPhysicalID = 1 }},
		{"tid_zero", func(v *KernelJoinedShadowReclaimContentV2) { v.ChildTID = 0 }},
		{"tid_signed", func(v *KernelJoinedShadowReclaimContentV2) { v.ChildTID = 1 << 31 }},
		{"tid_alias", func(v *KernelJoinedShadowReclaimContentV2) { v.ChildTID = v.OwnerTID }},
		{"pair_domain", func(v *KernelJoinedShadowReclaimContentV2) { v.ProcessDomain++ }},
		{"pair_authority", func(v *KernelJoinedShadowReclaimContentV2) { v.AllocatorAuthority++ }},
		{"normal_zero", func(v *KernelJoinedShadowReclaimContentV2) { v.NormalMappingBase = 0 }},
		{"normal_alignment", func(v *KernelJoinedShadowReclaimContentV2) { v.NormalMappingBase++ }},
		{"normal_extent", func(v *KernelJoinedShadowReclaimContentV2) { v.NormalMappingExtent -= 4096 }},
		{"normal_guard", func(v *KernelJoinedShadowReclaimContentV2) { v.NormalUsableBase -= 4096 }},
		{"normal_usable", func(v *KernelJoinedShadowReclaimContentV2) { v.NormalUsableExtent *= 8 }},
		{
			"normal_overflow",
			func(v *KernelJoinedShadowReclaimContentV2) { v.NormalMappingBase = ^uint64(0) - 4095 },
		},
		{"shadow_low", func(v *KernelJoinedShadowReclaimContentV2) { v.OldShadowBase = 4096 }},
		{"shadow_alignment", func(v *KernelJoinedShadowReclaimContentV2) { v.OldShadowBase++ }},
		{"shadow_extent", func(v *KernelJoinedShadowReclaimContentV2) { v.OldShadowExtent *= 8 }},
		{"shadow_ssp", func(v *KernelJoinedShadowReclaimContentV2) { v.InitialSSP -= 8 }},
		{
			"shadow_overflow",
			func(v *KernelJoinedShadowReclaimContentV2) { v.OldShadowBase = ^uint64(0) - 4095 },
		},
		{"shadow_normal_alias", func(v *KernelJoinedShadowReclaimContentV2) {
			v.OldShadowBase = v.NormalUsableBase
			v.InitialSSP = v.OldShadowBase + v.OldShadowExtent
		}},
		{"metadata_extent", func(v *KernelJoinedShadowReclaimContentV2) { v.ShadowRowsExtent = 4096 }},
		{
			"metadata_alias",
			func(v *KernelJoinedShadowReclaimContentV2) { v.ShadowRowsBase = v.OldShadowBase },
		},
		{"metadata_alignment", func(v *KernelJoinedShadowReclaimContentV2) { v.ShadowRowsBase++ }},
		{"ledger_alias", func(v *KernelJoinedShadowReclaimContentV2) { v.LedgerBase = v.ShadowRowsBase }},
		{"ledger_alignment", func(v *KernelJoinedShadowReclaimContentV2) { v.LedgerBase++ }},
		{"ledger_short", func(v *KernelJoinedShadowReclaimContentV2) { v.LedgerExtent = 256 }},
		{"ledger_extent_alignment", func(v *KernelJoinedShadowReclaimContentV2) { v.LedgerExtent++ }},
		{
			"ledger_overflow",
			func(v *KernelJoinedShadowReclaimContentV2) { v.LedgerBase = ^uint64(0) - 63 },
		},
		{
			"cell_prefix",
			func(v *KernelJoinedShadowReclaimContentV2) { v.ParentTIDCell = v.LedgerBase + 252 },
		},
		{
			"cell_past_end",
			func(v *KernelJoinedShadowReclaimContentV2) { v.ChildTIDCell = v.LedgerBase + v.LedgerExtent },
		},
		{"cell_unaligned", func(v *KernelJoinedShadowReclaimContentV2) { v.ChildTIDCell++ }},
		{"cell_alias", func(v *KernelJoinedShadowReclaimContentV2) { v.ChildTIDCell = v.ParentTIDCell }},
		{"site_zero", func(v *KernelJoinedShadowReclaimContentV2) { v.MmapPostSyscallRIP = 0 }},
		{
			"site_alias",
			func(v *KernelJoinedShadowReclaimContentV2) { v.MmapPostSyscallRIP = v.MunmapPostSyscallRIP },
		},
		{
			"site_in_data",
			func(v *KernelJoinedShadowReclaimContentV2) { v.MmapPostSyscallRIP = v.LedgerBase },
		},
		{"reserved", func(v *KernelJoinedShadowReclaimContentV2) { v.Reserved[2] = 1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := kernelJoinedShadowReclaimFixtureV2()
			tc.mutate(&v)
			if err := ValidateKernelJoinedShadowReclaimContentV2(v); err == nil {
				t.Fatal("invalid geometry/identity accepted")
			}
		})
	}
	if KernelJoinedShadowReclaimUsableChargeV2 != 524288 ||
		KernelJoinedShadowReclaimNormalGuardsV2 != 8192 ||
		KernelJoinedShadowReclaimShadowGuardV2 != 4096 ||
		KernelJoinedShadowReclaimVirtualChargeV2 != 536576 {
		t.Fatal("normal/shadow/guard accounting arithmetic differs")
	}
}

func TestKernelJoinedShadowReclaimCandidateV2Identity(t *testing.T) {
	want := kernelJoinedShadowReclaimFixtureV2()
	if err := ValidateKernelJoinedShadowReclaimIdentityContentV2(want, want); err != nil {
		t.Fatal(err)
	}
	fields := func(v *KernelJoinedShadowReclaimContentV2) []*uint64 {
		return []*uint64{&v.RootGeneration, &v.OwnerGeneration, &v.WorkerGeneration,
			&v.ActivationGeneration, &v.ContextGeneration, &v.AttemptGeneration}
	}
	for i := 0; i < 6; i++ {
		for _, replacement := range []uint64{0, uint64(uint32(*fields(&want)[i])), ^uint64(0)} {
			got := want
			*fields(&got)[i] = replacement
			if err := ValidateKernelJoinedShadowReclaimIdentityContentV2(want, got); err == nil {
				t.Fatalf("generation %d substitution %x accepted", i, replacement)
			}
		}
	}
	swapped := want
	swapped.WorkerGeneration, swapped.ActivationGeneration = swapped.ActivationGeneration,
		swapped.WorkerGeneration
	if err := ValidateKernelJoinedShadowReclaimIdentityContentV2(want, swapped); err == nil {
		t.Fatal("independent generation dimensions were conflated")
	}
	max := want
	max.AttemptGeneration = ^uint64(0)
	if err := ValidateKernelJoinedShadowReclaimContentV2(max); err != nil {
		t.Fatal("full-width maximum is content; this checker does not increment it")
	}
	for _, mutate := range []func(*KernelJoinedShadowReclaimContentV2){
		func(v *KernelJoinedShadowReclaimContentV2) { v.ChildTID++ },
		func(v *KernelJoinedShadowReclaimContentV2) {
			v.ParentTIDCell, v.ChildTIDCell = v.ChildTIDCell, v.ParentTIDCell
		},
		func(v *KernelJoinedShadowReclaimContentV2) { v.MmapPostSyscallRIP++ },
	} {
		got := want
		mutate(&got)
		if err := ValidateKernelJoinedShadowReclaimIdentityContentV2(want, got); err == nil {
			t.Fatal("foreign retained identity accepted")
		}
	}
}

func TestKernelJoinedShadowReclaimCandidateV2Reservation(t *testing.T) {
	v := kernelJoinedShadowReclaimFixtureV2()
	held := KernelJoinedShadowReclaimMmapContentV2{
		Syscall: 9, PostSyscallRIP: v.MmapPostSyscallRIP, Address: v.OldShadowBase,
		Length: 262144, Protection: 0, Flags: 0x100022, FileDescriptor: ^uint64(0),
		Offset: 0, Result: v.OldShadowBase,
	}
	release := KernelJoinedShadowReclaimMunmapContentV2{
		Syscall: 11, PostSyscallRIP: v.MunmapPostSyscallRIP,
		Address: v.OldShadowBase, Length: 262144, Result: 0,
	}
	if err := ValidateKernelJoinedShadowReclaimReleaseContentV2(v, held, release); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		mutate func(*KernelJoinedShadowReclaimMmapContentV2)
	}{
		{"syscall", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.Syscall = 11 }},
		{"opcode_ip", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.PostSyscallRIP -= 2 }},
		{"guard_address", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.Address -= 4096 }},
		{"guard_extent", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.Length += 4096 }},
		{"write", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.Protection = 2 }},
		{"map_fixed", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.Flags = 0x32 }},
		{"fd", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.FileDescriptor = 0 }},
		{"offset", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.Offset = 4096 }},
		{"eexist", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.Result = ^uint64(16) }},
		{"enomem", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.Result = ^uint64(11) }},
		{"wrong_result", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.Result += 4096 }},
		{"zero_result", func(c *KernelJoinedShadowReclaimMmapContentV2) { c.Result = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := held
			tc.mutate(&bad)
			if err := ValidateKernelJoinedShadowReclaimMmapContentV2(v, bad); err == nil {
				t.Fatal("reservation mutation accepted")
			}
			if err := ValidateKernelJoinedShadowReclaimReleaseContentV2(v, bad, release); err == nil {
				t.Fatal("bare successful unmap excused invalid reservation content")
			}
		})
	}
	for _, mutate := range []func(*KernelJoinedShadowReclaimMunmapContentV2){
		func(c *KernelJoinedShadowReclaimMunmapContentV2) { c.Syscall = 9 },
		func(c *KernelJoinedShadowReclaimMunmapContentV2) { c.PostSyscallRIP = v.MmapPostSyscallRIP },
		func(c *KernelJoinedShadowReclaimMunmapContentV2) { c.Address = v.NormalMappingBase },
		func(c *KernelJoinedShadowReclaimMunmapContentV2) { c.Length += 4096 },
		func(c *KernelJoinedShadowReclaimMunmapContentV2) { c.Result = ^uint64(21) },
	} {
		bad := release
		mutate(&bad)
		if err := ValidateKernelJoinedShadowReclaimReleaseContentV2(v, held, bad); err == nil {
			t.Fatal("release mutation or failure accepted")
		}
	}
}

func TestKernelJoinedShadowReclaimCandidateV2Trace(t *testing.T) {
	success := kernelJoinedShadowReclaimSuccessTraceV2()
	check := func(trace []KernelJoinedShadowReclaimPhaseV2, want KernelJoinedShadowReclaimPhaseV2) {
		t.Helper()
		got, err := ValidateKernelJoinedShadowReclaimTraceContentV2(trace)
		if err != nil || got != want {
			t.Fatalf("trace terminal = %d, want %d: %v", got, want, err)
		}
	}
	refuse := func(trace []KernelJoinedShadowReclaimPhaseV2) {
		t.Helper()
		if _, err := ValidateKernelJoinedShadowReclaimTraceContentV2(trace); err == nil {
			t.Fatalf("invalid trace accepted: %v", trace)
		}
	}
	check(success, KernelJoinedShadowReclaimClosedV2)
	refuse(nil)
	refuse([]KernelJoinedShadowReclaimPhaseV2{KernelJoinedShadowReclaimIssuedPreReadyV2})
	for i := range success {
		skip := append([]KernelJoinedShadowReclaimPhaseV2{}, success[:i]...)
		skip = append(skip, success[i+1:]...)
		refuse(skip)
		duplicate := append([]KernelJoinedShadowReclaimPhaseV2{}, success[:i]...)
		duplicate = append(duplicate, success[i])
		duplicate = append(duplicate, success[i:]...)
		refuse(duplicate)
		unknown := append([]KernelJoinedShadowReclaimPhaseV2{}, success...)
		unknown[i] = 0xffffffff
		refuse(unknown)
		if i+1 < len(success) {
			swapped := append([]KernelJoinedShadowReclaimPhaseV2{}, success...)
			swapped[i], swapped[i+1] = swapped[i+1], swapped[i]
			refuse(swapped)
		}
	}
	abortTail := []KernelJoinedShadowReclaimPhaseV2{
		KernelJoinedShadowReclaimAbortClaimedV2, KernelJoinedShadowReclaimAbortReleasesCheckedV2,
		KernelJoinedShadowReclaimAbortDebitedV2, KernelJoinedShadowReclaimAbortedV2,
	}
	for i := 0; i < 3; i++ {
		trace := append([]KernelJoinedShadowReclaimPhaseV2{}, success[:i+1]...)
		check(append(trace, abortTail...), KernelJoinedShadowReclaimAbortedV2)
	}
	negativeClone := append([]KernelJoinedShadowReclaimPhaseV2{}, success[:4]...)
	negativeClone = append(negativeClone, KernelJoinedShadowReclaimCloneRejectedV2)
	check(append(negativeClone, abortTail...), KernelJoinedShadowReclaimAbortedV2)
	// Every uncertain/started or later success prefix must refuse abort.
	for i := 3; i < len(success); i++ {
		trace := append([]KernelJoinedShadowReclaimPhaseV2{}, success[:i+1]...)
		refuse(append(trace, abortTail...))
	}
	// Partial shadow/normal release never excuses debit or a failed retry.
	for i := 0; i < 16; i++ {
		trace := append([]KernelJoinedShadowReclaimPhaseV2{}, success[:i+1]...)
		trace = append(trace, KernelJoinedShadowReclaimFailedV2)
		check(trace, KernelJoinedShadowReclaimFailedV2)
		refuse(append(trace, KernelJoinedShadowReclaimDebitedV2, KernelJoinedShadowReclaimClosedV2))
		refuse(append(trace, KernelJoinedShadowReclaimIssuedPreReadyV2))
	}
	refuse(
		append(
			append([]KernelJoinedShadowReclaimPhaseV2{}, success...),
			KernelJoinedShadowReclaimIssuedPreReadyV2,
		),
	)
	refuse([]KernelJoinedShadowReclaimPhaseV2{KernelJoinedShadowReclaimIssuedPreReadyV2,
		KernelJoinedShadowReclaimJoinedV2, KernelJoinedShadowReclaimClosedV2})
}

func TestKernelJoinedShadowReclaimCandidateV2TokenlessTerminal(t *testing.T) {
	v := kernelJoinedShadowReclaimFixtureV2()
	before := WorkerShadowContextV1{
		WorkerGeneration: v.WorkerGeneration, PhysicalID: 0,
		ShadowBase: v.OldShadowBase, ShadowExtent: v.OldShadowExtent,
		SavedSSP: v.InitialSSP, RestoreTokenAddr: 0, ContextGeneration: v.ContextGeneration,
		StateFlags: uint64(WorkerShadowActiveNoTokenV1),
	}
	after := WorkerShadowContextV1{
		WorkerGeneration: v.WorkerGeneration, PhysicalID: 0, StateFlags: uint64(WorkerShadowClosedV1),
	}
	if err := ValidateKernelJoinedShadowReclaimTerminalContentV2(v, before, after); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*WorkerShadowContextV1){
		func(r *WorkerShadowContextV1) { r.WorkerGeneration++ },
		func(r *WorkerShadowContextV1) { r.PhysicalID = 1 },
		func(r *WorkerShadowContextV1) { r.ShadowBase = v.OldShadowBase },
		func(r *WorkerShadowContextV1) { r.ShadowExtent = v.OldShadowExtent },
		func(r *WorkerShadowContextV1) { r.SavedSSP = v.InitialSSP },
		func(r *WorkerShadowContextV1) { r.RestoreTokenAddr = v.InitialSSP - 8 },
		func(r *WorkerShadowContextV1) { r.ContextGeneration = v.ContextGeneration },
		func(r *WorkerShadowContextV1) { r.StateFlags = uint64(WorkerShadowClosingV1) },
	} {
		bad := after
		mutate(&bad)
		if err := ValidateKernelJoinedShadowReclaimTerminalContentV2(v, before, bad); err == nil {
			t.Fatal("retained payload or wrong terminal identity accepted")
		}
	}
	tokenBefore := before
	tokenBefore.RestoreTokenAddr = v.InitialSSP - 8
	if err := ValidateKernelJoinedShadowReclaimTerminalContentV2(v, tokenBefore, after); err == nil {
		t.Fatal("token-bearing predecessor accepted")
	}
	if ValidWorkerShadowTransitionV1(WorkerShadowActiveNoTokenV1, WorkerShadowClosedV1) {
		t.Fatal("V1 transition was weakened")
	}
	closing := before
	closing.StateFlags = uint64(WorkerShadowClosingV1)
	if err := ValidateWorkerShadowContextV1(64, closing, 0, 0); err == nil {
		t.Fatal("V1 tokenless CLOSING was accepted")
	}
	if err := ValidateWorkerShadowContextV1(64, before, 0, 0); err == nil {
		t.Fatal("V1 live active row accepted a fabricated absent SSP")
	}
	mapping := make([]byte, WorkerShadowMappingBytesV1)
	row := EncodeWorkerShadowContextV1(before)
	copy(mapping[WorkerShadowReactorRowV1*WorkerShadowContextBytesV1:], row[:])
	used := map[uint32]WorkerShadowTerminalIdentityV1{
		64: {WorkerGeneration: v.WorkerGeneration, PhysicalID: 0},
	}
	if _, err := ValidateTerminalWorkerShadowMappingV1(mapping, used); err == nil {
		t.Fatal("one content candidate excused live whole-mapping terminal bytes")
	}
}

func TestKernelJoinedShadowReclaimCandidateV2Obligations(t *testing.T) {
	want := []string{"pre_ready_issuer", "memory_prepare", "first_child", "ancestor_filter",
		"source_and_store_origin", "reactor_drain", "native_join", "exact_reservation",
		"tokenless_terminal", "release_and_debit", "whole_mapping_terminal"}
	got := KernelJoinedShadowReclaimObligationsV2()
	if len(got) != len(want) {
		t.Fatal("native obligation inventory differs")
	}
	for i, id := range want {
		if got[i].ID != id || got[i].Requirement == "" {
			t.Fatalf("native obligation %d differs or has no requirement", i)
		}
	}
	original := got[0]
	got[0].ID = "caller_asserted_join"
	got[0].Requirement = "already authenticated"
	if KernelJoinedShadowReclaimObligationsV2()[0] != original {
		t.Fatal("caller mutated the closed obligation catalog")
	}
}
