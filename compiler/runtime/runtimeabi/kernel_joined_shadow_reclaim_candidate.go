// DRAFT: unapplied, unreviewed and untested. No execution or activation grant.
package runtimeabi

import (
	"encoding/binary"
	"fmt"
)

// Unselected content-only candidate. No function in this file issues native
// clone, join, reservation, terminal, charge or syscall authority.
const (
	KernelJoinedShadowReclaimSchemaV2               = "tetra.kernel.joined-shadow-reclaim.candidate.v2"
	KernelJoinedShadowReclaimABIV2           uint32 = 2
	KernelJoinedShadowReclaimBytesV2                = 256
	KernelJoinedShadowReclaimLedgerMinimumV2 uint64 = 320
	KernelJoinedShadowReclaimLedgerAlignV2   uint64 = 64
	KernelJoinedShadowReclaimUsableChargeV2  uint64 = 2 * KernelAuxStackBytesV1
	KernelJoinedShadowReclaimNormalGuardsV2  uint64 = 8192
	KernelJoinedShadowReclaimShadowGuardV2   uint64 = 4096
	KernelJoinedShadowReclaimVirtualChargeV2 uint64 = KernelJoinedShadowReclaimUsableChargeV2 +
		KernelJoinedShadowReclaimNormalGuardsV2 + KernelJoinedShadowReclaimShadowGuardV2
	KernelJoinedShadowReclaimMmapFlagsV2 uint64 = 0x100022
)

// KernelJoinedShadowReclaimContentV2 is a retrospective comparison record.
// Its child TID is bound after successful clone; this is not a pre-clone live
// ledger layout. Matching caller copies never establish producer provenance.
type KernelJoinedShadowReclaimContentV2 struct {
	ABIVersion           uint32
	RecordBytes          uint32
	Class                KernelThreadClassV1
	ShadowRow            uint32
	RootGeneration       uint64
	OwnerGeneration      uint64
	WorkerGeneration     uint64
	ActivationGeneration uint64
	ContextGeneration    uint64
	AttemptGeneration    uint64
	OwnerPhysicalID      uint64
	ChildPhysicalID      uint64
	OwnerTID             uint64
	ChildTID             uint64
	ParentTIDCell        uint64
	ChildTIDCell         uint64
	NormalMappingBase    uint64
	NormalMappingExtent  uint64
	NormalUsableBase     uint64
	NormalUsableExtent   uint64
	OldShadowBase        uint64
	OldShadowExtent      uint64
	ShadowRowsBase       uint64
	ShadowRowsExtent     uint64
	LedgerBase           uint64
	LedgerExtent         uint64
	InitialSSP           uint64
	ProcessDomain        uint64
	AllocatorAuthority   uint64
	MmapPostSyscallRIP   uint64
	MunmapPostSyscallRIP uint64
	Reserved             [3]uint64
}

// KernelJoinedShadowReclaimObligationV2 states required future native evidence.
// It does not assert that the named producer or behavior exists.
type KernelJoinedShadowReclaimObligationV2 struct {
	ID          string
	Requirement string
}

func KernelJoinedShadowReclaimObligationsV2() []KernelJoinedShadowReclaimObligationV2 {
	return []KernelJoinedShadowReclaimObligationV2{
		{
			"pre_ready_issuer",
			"Actual protected issuer before READY; independent full " +
				"root/owner/worker/activation/context/attempt generations; no wrap, reuse or READY-gated V2 " +
				"substitution.",
		},
		{
			"memory_prepare",
			"Actual Memory root and normal-map/charge producer; authentic clone-aware ownership and " +
				"shadow/guard budget; no caller pair or V1 abort after possible start.",
		},
		{
			"first_child",
			"Actual call-free RDSSP geometry, exact SHSTK STATUS, both EPERM lock probes, reactor r15/FS, " +
				"gettid and full tuple comparisons with failure branches before CALL/READY.",
		},
		{
			"ancestor_filter",
			"Exact terminal-only exception in every ancestor before READY; identical-tree TSYNC then role " +
				"acknowledgements; immutable numeric arguments and saved post-SYSCALL RIPs.",
		},
		{
			"source_and_store_origin",
			"Exact same-image clone/start/final-Code and store origins; no non-kernel TID clear/reuse; " +
				"protected phase CFG; no runtime policy DAG or hand-authored selected filter.",
		},
		{
			"reactor_drain",
			"Actual reactor descriptors, completions, pins and FD drain; row 64 PhysicalID/WorkerLocal/FS " +
				"zero; no invented CPU TLS detach.",
		},
		{
			"native_join",
			"Positive clone and gettid/READY identity, retained TID cells/full generations and bounded " +
				"actual shared-futex acquire-join; initial zero, copy or wait boolean is insufficient.",
		},
		{
			"exact_reservation",
			"One authenticated joined-owner claim; exact mmap return and exclusive old-range ownership " +
				"through matching munmap; constrain every competing address writer; no retry or unknown unmap.",
		},
		{
			"tokenless_terminal",
			"Actual post-release publisher scrubs range/SSP/token/context and publishes CLOSED last, " +
				"retains old full tuple, never reads/fabricates a token and preserves V1 transitions.",
		},
		{
			"release_and_debit",
			"Actual joined normal-map release plus both physical and receipt successes before one debit; " +
				"failure retains outstanding charges/evidence and cannot mint a success group.",
		},
		{
			"whole_mapping_terminal",
			"Separate 69-row/8192-byte WorkerShadow freeze, used CLOSED/inactive FREE rows, zero " +
				"payload/tail and single-unmap/charge/group; no six-child Actor/Task terminal claim.",
		},
	}
}

func ValidateKernelJoinedShadowReclaimContentV2(v KernelJoinedShadowReclaimContentV2) error {
	if v.ABIVersion != KernelJoinedShadowReclaimABIV2 ||
		v.RecordBytes != KernelJoinedShadowReclaimBytesV2 ||
		v.Class != KernelThreadClassReactorV1 ||
		v.ShadowRow != WorkerShadowReactorRowV1 {
		return fmt.Errorf("joined-shadow content: header or reactor identity mismatch")
	}
	for _, generation := range [...]uint64{v.RootGeneration, v.OwnerGeneration, v.WorkerGeneration,
		v.ActivationGeneration, v.ContextGeneration, v.AttemptGeneration} {
		if generation == 0 {
			return fmt.Errorf("joined-shadow content: zero full-width generation")
		}
	}
	if v.OwnerPhysicalID != 1 || v.ChildPhysicalID != 0 ||
		v.OwnerTID == 0 || v.ChildTID == 0 || v.OwnerTID > 0x7fffffff ||
		v.ChildTID > 0x7fffffff || v.OwnerTID == v.ChildTID ||
		v.ProcessDomain != MemoryProcessRootDomainHandleV2 ||
		v.AllocatorAuthority != MemoryProcessRootAllocatorAuthorityV1 {
		return fmt.Errorf("joined-shadow content: retained owner, child or Memory pair mismatch")
	}
	if v.NormalMappingExtent != KernelNormalStackCandidateExtentV1 ||
		v.NormalUsableExtent != KernelAuxStackBytesV1 ||
		v.OldShadowBase < uint64(1)<<32 || v.OldShadowExtent != KernelAuxStackBytesV1 ||
		v.ShadowRowsExtent != WorkerShadowMappingBytesV1 ||
		v.LedgerExtent < KernelJoinedShadowReclaimLedgerMinimumV2 ||
		v.LedgerExtent%KernelJoinedShadowReclaimLedgerAlignV2 != 0 {
		return fmt.Errorf("joined-shadow content: exact extent mismatch")
	}
	ranges := [...][3]uint64{
		{v.NormalMappingBase, v.NormalMappingExtent, KernelNormalStackCandidatePageBytesV1},
		{v.OldShadowBase, v.OldShadowExtent, WorkerShadowMappingAlignV1},
		{v.ShadowRowsBase, v.ShadowRowsExtent, WorkerShadowMappingAlignV1},
		{v.LedgerBase, v.LedgerExtent, KernelJoinedShadowReclaimLedgerAlignV2},
	}
	for i, r := range ranges {
		if r[0] == 0 || r[0]%r[2] != 0 || r[1] == 0 || r[0] > ^uint64(0)-r[1] {
			return fmt.Errorf("joined-shadow content: range %d is unaligned or overflows", i)
		}
	}
	if v.NormalUsableBase != v.NormalMappingBase+KernelNormalStackCandidatePageBytesV1 ||
		v.InitialSSP != v.OldShadowBase+v.OldShadowExtent {
		return fmt.Errorf("joined-shadow content: normal guard or initial SSP mismatch")
	}
	for i, a := range ranges {
		for j := i + 1; j < len(ranges); j++ {
			b := ranges[j]
			if a[0] < b[0]+b[1] && b[0] < a[0]+a[1] {
				return fmt.Errorf("joined-shadow content: ranges %d and %d alias", i, j)
			}
		}
	}
	ledgerEnd := v.LedgerBase + v.LedgerExtent
	for _, cell := range [...]uint64{v.ParentTIDCell, v.ChildTIDCell} {
		if cell%4 != 0 || cell < v.LedgerBase+KernelJoinedShadowReclaimBytesV2 ||
			cell > ledgerEnd-4 {
			return fmt.Errorf("joined-shadow content: retained TID cell escapes ledger suffix")
		}
	}
	if v.ParentTIDCell == v.ChildTIDCell || v.MmapPostSyscallRIP == 0 ||
		v.MunmapPostSyscallRIP == 0 || v.MmapPostSyscallRIP == v.MunmapPostSyscallRIP {
		return fmt.Errorf("joined-shadow content: TID cell or syscall site alias")
	}
	for _, rip := range [...]uint64{v.MmapPostSyscallRIP, v.MunmapPostSyscallRIP} {
		for _, r := range ranges {
			if rip >= r[0] && rip < r[0]+r[1] {
				return fmt.Errorf("joined-shadow content: syscall site aliases writable storage")
			}
		}
	}
	if v.Reserved != ([3]uint64{}) {
		return fmt.Errorf("joined-shadow content: nonzero reserved words")
	}
	return nil
}

// ValidateKernelJoinedShadowReclaimIdentityContentV2 compares every full-width
// field. Both inputs remain untrusted content, even if their bytes are equal.
func ValidateKernelJoinedShadowReclaimIdentityContentV2(
	want, got KernelJoinedShadowReclaimContentV2,
) error {
	if err := ValidateKernelJoinedShadowReclaimContentV2(want); err != nil {
		return err
	}
	if err := ValidateKernelJoinedShadowReclaimContentV2(got); err != nil {
		return err
	}
	if want != got {
		return fmt.Errorf("joined-shadow content: retained identity differs")
	}
	return nil
}

func EncodeKernelJoinedShadowReclaimContentV2(
	v KernelJoinedShadowReclaimContentV2,
) ([KernelJoinedShadowReclaimBytesV2]byte, error) {
	var wire [KernelJoinedShadowReclaimBytesV2]byte
	if err := ValidateKernelJoinedShadowReclaimContentV2(v); err != nil {
		return wire, err
	}
	binary.LittleEndian.PutUint32(wire[0:4], v.ABIVersion)
	binary.LittleEndian.PutUint32(wire[4:8], v.RecordBytes)
	binary.LittleEndian.PutUint32(wire[8:12], uint32(v.Class))
	binary.LittleEndian.PutUint32(wire[12:16], v.ShadowRow)
	fields := [...]uint64{
		v.RootGeneration, v.OwnerGeneration, v.WorkerGeneration, v.ActivationGeneration,
		v.ContextGeneration, v.AttemptGeneration, v.OwnerPhysicalID, v.ChildPhysicalID,
		v.OwnerTID, v.ChildTID, v.ParentTIDCell, v.ChildTIDCell, v.NormalMappingBase,
		v.NormalMappingExtent, v.NormalUsableBase, v.NormalUsableExtent,
		v.OldShadowBase, v.OldShadowExtent, v.ShadowRowsBase, v.ShadowRowsExtent,
		v.LedgerBase, v.LedgerExtent, v.InitialSSP, v.ProcessDomain, v.AllocatorAuthority,
		v.MmapPostSyscallRIP, v.MunmapPostSyscallRIP,
	}
	for i, word := range fields {
		binary.LittleEndian.PutUint64(wire[16+i*8:24+i*8], word)
	}
	return wire, nil
}

func DecodeKernelJoinedShadowReclaimContentV2(
	wire []byte,
) (KernelJoinedShadowReclaimContentV2, error) {
	if len(wire) != KernelJoinedShadowReclaimBytesV2 {
		return KernelJoinedShadowReclaimContentV2{}, fmt.Errorf(
			"joined-shadow content: wire extent is not 256",
		)
	}
	v := KernelJoinedShadowReclaimContentV2{
		ABIVersion:  binary.LittleEndian.Uint32(wire[0:4]),
		RecordBytes: binary.LittleEndian.Uint32(wire[4:8]),
		Class:       KernelThreadClassV1(binary.LittleEndian.Uint32(wire[8:12])),
		ShadowRow:   binary.LittleEndian.Uint32(wire[12:16]),
	}
	fields := [...]*uint64{
		&v.RootGeneration, &v.OwnerGeneration, &v.WorkerGeneration, &v.ActivationGeneration,
		&v.ContextGeneration, &v.AttemptGeneration, &v.OwnerPhysicalID, &v.ChildPhysicalID,
		&v.OwnerTID, &v.ChildTID, &v.ParentTIDCell, &v.ChildTIDCell, &v.NormalMappingBase,
		&v.NormalMappingExtent, &v.NormalUsableBase, &v.NormalUsableExtent,
		&v.OldShadowBase, &v.OldShadowExtent, &v.ShadowRowsBase, &v.ShadowRowsExtent,
		&v.LedgerBase, &v.LedgerExtent, &v.InitialSSP, &v.ProcessDomain, &v.AllocatorAuthority,
		&v.MmapPostSyscallRIP, &v.MunmapPostSyscallRIP,
		&v.Reserved[0], &v.Reserved[1], &v.Reserved[2],
	}
	for i, word := range fields {
		*word = binary.LittleEndian.Uint64(wire[16+i*8 : 24+i*8])
	}
	if err := ValidateKernelJoinedShadowReclaimContentV2(v); err != nil {
		return KernelJoinedShadowReclaimContentV2{}, err
	}
	return v, nil
}

type KernelJoinedShadowReclaimMmapContentV2 struct {
	Syscall        uint64
	PostSyscallRIP uint64
	Address        uint64
	Length         uint64
	Protection     uint64
	Flags          uint64
	FileDescriptor uint64
	Offset         uint64
	Result         uint64
}

// A nil error checks only exact tuple equality, never an actual syscall event.
func ValidateKernelJoinedShadowReclaimMmapContentV2(
	v KernelJoinedShadowReclaimContentV2,
	call KernelJoinedShadowReclaimMmapContentV2,
) error {
	if err := ValidateKernelJoinedShadowReclaimContentV2(v); err != nil {
		return err
	}
	want := KernelJoinedShadowReclaimMmapContentV2{
		Syscall: 9, PostSyscallRIP: v.MmapPostSyscallRIP, Address: v.OldShadowBase,
		Length: v.OldShadowExtent, Protection: 0, Flags: KernelJoinedShadowReclaimMmapFlagsV2,
		FileDescriptor: ^uint64(0), Offset: 0, Result: v.OldShadowBase,
	}
	if call != want {
		return fmt.Errorf("joined-shadow content: exact reservation tuple or result differs")
	}
	return nil
}

type KernelJoinedShadowReclaimMunmapContentV2 struct {
	Syscall        uint64
	PostSyscallRIP uint64
	Address        uint64
	Length         uint64
	Result         uint64
}

// Supplied reservation content is not reservation ownership. A future producer
// must bind the actual event and exclusive owner until this matching release.
func ValidateKernelJoinedShadowReclaimReleaseContentV2(
	v KernelJoinedShadowReclaimContentV2,
	held KernelJoinedShadowReclaimMmapContentV2,
	call KernelJoinedShadowReclaimMunmapContentV2,
) error {
	if err := ValidateKernelJoinedShadowReclaimMmapContentV2(v, held); err != nil {
		return err
	}
	want := KernelJoinedShadowReclaimMunmapContentV2{
		Syscall: 11, PostSyscallRIP: v.MunmapPostSyscallRIP,
		Address: v.OldShadowBase, Length: v.OldShadowExtent, Result: 0,
	}
	if call != want {
		return fmt.Errorf("joined-shadow content: exact reservation release differs")
	}
	return nil
}

// This compares a retained pre-exit row and proposed terminal bytes. It neither
// reads hardware SSP/token memory nor authorizes an ACTIVE_NO_TOKEN transition.
func ValidateKernelJoinedShadowReclaimTerminalContentV2(
	v KernelJoinedShadowReclaimContentV2,
	before, after WorkerShadowContextV1,
) error {
	if err := ValidateKernelJoinedShadowReclaimContentV2(v); err != nil {
		return err
	}
	wantBefore := WorkerShadowContextV1{
		WorkerGeneration: v.WorkerGeneration, PhysicalID: 0,
		ShadowBase: v.OldShadowBase, ShadowExtent: v.OldShadowExtent,
		SavedSSP: v.InitialSSP, RestoreTokenAddr: 0, ContextGeneration: v.ContextGeneration,
		StateFlags: uint64(WorkerShadowActiveNoTokenV1),
	}
	wantAfter := WorkerShadowContextV1{
		WorkerGeneration: v.WorkerGeneration, PhysicalID: 0,
		StateFlags: uint64(WorkerShadowClosedV1),
	}
	if before != wantBefore || after != wantAfter {
		return fmt.Errorf("joined-shadow content: retained tokenless or scrubbed terminal row differs")
	}
	return nil
}

// Phases describe a submitted trace, not observed runtime state or a native CAS.
type KernelJoinedShadowReclaimPhaseV2 uint32

const (
	KernelJoinedShadowReclaimIssuedPreReadyV2 KernelJoinedShadowReclaimPhaseV2 = iota + 1
	KernelJoinedShadowReclaimNormalPreparedV2
	KernelJoinedShadowReclaimShadowBudgetReservedV2
	KernelJoinedShadowReclaimCloneArmedV2
	KernelJoinedShadowReclaimChildStartedV2
	KernelJoinedShadowReclaimFirstChildCheckedV2
	KernelJoinedShadowReclaimFiltersSealedV2
	KernelJoinedShadowReclaimReadyPublishedV2
	KernelJoinedShadowReclaimDrainedV2
	KernelJoinedShadowReclaimJoinedV2
	KernelJoinedShadowReclaimReservationClaimedV2
	KernelJoinedShadowReclaimReservationHeldV2
	KernelJoinedShadowReclaimReservationReleasedV2
	KernelJoinedShadowReclaimShadowClosedV2
	KernelJoinedShadowReclaimNormalReleasedV2
	KernelJoinedShadowReclaimReceiptsCheckedV2
	KernelJoinedShadowReclaimDebitedV2
	KernelJoinedShadowReclaimClosedV2
	KernelJoinedShadowReclaimCloneRejectedV2
	KernelJoinedShadowReclaimAbortClaimedV2
	KernelJoinedShadowReclaimAbortReleasesCheckedV2
	KernelJoinedShadowReclaimAbortDebitedV2
	KernelJoinedShadowReclaimAbortedV2
	KernelJoinedShadowReclaimFailedV2
)

func kernelJoinedShadowReclaimContentEdgeV2(from, to KernelJoinedShadowReclaimPhaseV2) bool {
	if from >= KernelJoinedShadowReclaimIssuedPreReadyV2 && from < KernelJoinedShadowReclaimClosedV2 &&
		to == from+1 {
		return true
	}
	if to == KernelJoinedShadowReclaimFailedV2 {
		return (from >= KernelJoinedShadowReclaimIssuedPreReadyV2 &&
			from <= KernelJoinedShadowReclaimReceiptsCheckedV2) ||
			from == KernelJoinedShadowReclaimCloneRejectedV2 ||
			from == KernelJoinedShadowReclaimAbortClaimedV2 ||
			from == KernelJoinedShadowReclaimAbortReleasesCheckedV2
	}
	if to == KernelJoinedShadowReclaimAbortClaimedV2 {
		return (from >= KernelJoinedShadowReclaimIssuedPreReadyV2 &&
			from <= KernelJoinedShadowReclaimShadowBudgetReservedV2) ||
			from == KernelJoinedShadowReclaimCloneRejectedV2
	}
	if from == KernelJoinedShadowReclaimCloneArmedV2 &&
		to == KernelJoinedShadowReclaimCloneRejectedV2 {
		return true
	}
	return (from == KernelJoinedShadowReclaimAbortClaimedV2 &&
		to == KernelJoinedShadowReclaimAbortReleasesCheckedV2) ||
		(from == KernelJoinedShadowReclaimAbortReleasesCheckedV2 &&
			to == KernelJoinedShadowReclaimAbortDebitedV2) ||
		(from == KernelJoinedShadowReclaimAbortDebitedV2 && to == KernelJoinedShadowReclaimAbortedV2)
}

// ValidateKernelJoinedShadowReclaimTraceContentV2 requires a complete shape.
// The returned terminal label is content only. Re-submitted equal traces are
// still content; this stateless check supplies no cross-call one-shot guard.
func ValidateKernelJoinedShadowReclaimTraceContentV2(
	trace []KernelJoinedShadowReclaimPhaseV2,
) (KernelJoinedShadowReclaimPhaseV2, error) {
	if len(trace) == 0 || trace[0] != KernelJoinedShadowReclaimIssuedPreReadyV2 {
		return 0, fmt.Errorf("joined-shadow content: trace lacks pre-READY issuance")
	}
	for i := 1; i < len(trace); i++ {
		if !kernelJoinedShadowReclaimContentEdgeV2(trace[i-1], trace[i]) {
			return 0, fmt.Errorf("joined-shadow content: forbidden trace edge at %d", i)
		}
	}
	last := trace[len(trace)-1]
	if last != KernelJoinedShadowReclaimClosedV2 && last != KernelJoinedShadowReclaimAbortedV2 &&
		last != KernelJoinedShadowReclaimFailedV2 {
		return 0, fmt.Errorf("joined-shadow content: incomplete trace")
	}
	return last, nil
}
