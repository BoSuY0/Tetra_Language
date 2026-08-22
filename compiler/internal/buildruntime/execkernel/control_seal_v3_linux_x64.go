package execkernel

import (
	"fmt"
	"sync"

	"tetra_language/compiler/internal/runtimeabi"
)

// BootstrapCapabilityPlanRowV3 is one fixed target in the two-cohort
// control-seal bootstrap transaction.
type BootstrapCapabilityPlanRowV3 struct {
	Ordinal   uint32
	Recipient uint32
	TargetFD  uint32
	Role      uint32
	Access    uint32
}

// BootstrapCapabilityPlanV3 returns the frozen nine-row capability plan.
func BootstrapCapabilityPlanV3() []BootstrapCapabilityPlanRowV3 {
	rows := runtimeabi.CanonicalControlSealDescriptorRowsV1()
	result := make([]BootstrapCapabilityPlanRowV3, len(rows))
	for index, row := range rows {
		result[index] = BootstrapCapabilityPlanRowV3{
			Ordinal:   row.Ordinal,
			Recipient: row.Recipient,
			TargetFD:  row.TargetFD,
			Role:      row.Role,
			Access:    row.Access,
		}
	}
	return result
}

// ValidateBootstrapCapabilityPlanV3 rejects every target, order, role, or
// same-recipient collision outside the frozen plan.
func ValidateBootstrapCapabilityPlanV3(rows []BootstrapCapabilityPlanRowV3) error {
	want := BootstrapCapabilityPlanV3()
	if len(rows) != len(want) {
		return fmt.Errorf("CSE3002: bootstrap capability count = %d, want %d", len(rows), len(want))
	}
	targets := make(map[uint32]map[uint32]struct{}, 2)
	for index, row := range rows {
		if row != want[index] {
			return fmt.Errorf("CSE3002: bootstrap capability row %d drifted", index)
		}
		if targets[row.Recipient] == nil {
			targets[row.Recipient] = make(map[uint32]struct{})
		}
		if _, exists := targets[row.Recipient][row.TargetFD]; exists {
			return fmt.Errorf("CSE3002: same-recipient target fd %d is duplicated", row.TargetFD)
		}
		targets[row.Recipient][row.TargetFD] = struct{}{}
	}
	return nil
}

// ControlSealEventV3 names one irreversible control-seal lifecycle event.
type ControlSealEventV3 string

const (
	ControlSealEventProtectedExecV3                  ControlSealEventV3 = "PROTECTED_EXEC"
	ControlSealEventTraceReceiptsVerifiedV3          ControlSealEventV3 = "TRACE_RECEIPTS_VERIFIED"
	ControlSealEventCaptureReadyAcceptedV3           ControlSealEventV3 = "CAPTURE_READY_ACCEPTED"
	ControlSealEventBootstrapResourcesMaterializedV3 ControlSealEventV3 = "BOOTSTRAP_RESOURCES_MATERIALIZED"
	ControlSealEventCapabilitiesPreparedV3           ControlSealEventV3 = "CAPABILITIES_PREPARED"
	ControlSealEventCapabilitiesCommittedV3          ControlSealEventV3 = "CAPABILITIES_COMMITTED"
	ControlSealEventCandidateControlClosedV3         ControlSealEventV3 = "CANDIDATE_CONTROL_CLOSED"
	ControlSealEventReceiptSealedV3                  ControlSealEventV3 = "RECEIPT_SEALED"
	ControlSealEventProcTransferSentV3               ControlSealEventV3 = "PROC_TRANSFER_SENT"
	ControlSealEventCandidateSourcesClosedV3         ControlSealEventV3 = "CANDIDATE_SOURCES_CLOSED"
	ControlSealEventProcAdoptionAckedV3              ControlSealEventV3 = "PROC_ADOPTION_ACKED"
	ControlSealEventDirectChannelClosedV3            ControlSealEventV3 = "DIRECT_CHANNEL_CLOSED"
	ControlSealEventWorkerProcReadyV3                ControlSealEventV3 = "WORKER_PROC_READY"
	ControlSealEventCandidateStoppedV3               ControlSealEventV3 = "CANDIDATE_STOPPED"
	ControlSealEventWorkerActivatedV3                ControlSealEventV3 = "WORKER_ACTIVATED"
)

var controlSealLifecycleOrderV3 = [...]ControlSealEventV3{
	ControlSealEventProtectedExecV3,
	ControlSealEventTraceReceiptsVerifiedV3,
	ControlSealEventCaptureReadyAcceptedV3,
	ControlSealEventBootstrapResourcesMaterializedV3,
	ControlSealEventCapabilitiesPreparedV3,
	ControlSealEventCapabilitiesCommittedV3,
	ControlSealEventCandidateControlClosedV3,
	ControlSealEventReceiptSealedV3,
	ControlSealEventProcTransferSentV3,
	ControlSealEventCandidateSourcesClosedV3,
	ControlSealEventProcAdoptionAckedV3,
	ControlSealEventDirectChannelClosedV3,
	ControlSealEventWorkerProcReadyV3,
	ControlSealEventCandidateStoppedV3,
	ControlSealEventWorkerActivatedV3,
}

// ControlSealLifecycleV3 accepts only the exact irreversible event order.
type ControlSealLifecycleV3 struct {
	mu   sync.Mutex
	next int
}

func NewControlSealLifecycleV3() *ControlSealLifecycleV3 {
	return &ControlSealLifecycleV3{}
}

func (lifecycle *ControlSealLifecycleV3) Apply(event ControlSealEventV3) error {
	if lifecycle == nil {
		return fmt.Errorf("CSE3005: nil control-seal lifecycle")
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if lifecycle.next >= len(controlSealLifecycleOrderV3) {
		return fmt.Errorf("CSE3005: control-seal lifecycle is already terminal")
	}
	want := controlSealLifecycleOrderV3[lifecycle.next]
	if event != want {
		return fmt.Errorf("CSE3005: lifecycle event %q requires %q", event, want)
	}
	lifecycle.next++
	return nil
}

// ControlSealPreadCallV3 freezes one nonretrying proc-mem read. Destination
// addresses are disjoint across all 22 calls.
type ControlSealPreadCallV3 struct {
	Pass            uint32
	Ordinal         uint32
	CallsiteID      string
	FD              uint32
	DestinationBase uint64
	Offset          uint64
	Length          uint64
	Arg4            uint64
	Arg5            uint64
}

// ControlSealPreadPassV3 returns one exact eleven-call capture pass.
func ControlSealPreadPassV3(
	pass uint32,
	controlBase uint64,
	evidenceBase uint64,
	planBase uint64,
	destinationBase uint64,
) []ControlSealPreadCallV3 {
	if pass > 1 {
		return nil
	}
	rows := make([]ControlSealPreadCallV3, 0, 11)
	destination := destinationBase + uint64(pass)*runtimeabi.ControlSealPreadBytesPerPassV3
	appendRow := func(offset, length uint64) {
		ordinal := uint32(len(rows))
		globalOrdinal := pass*11 + ordinal
		rows = append(rows, ControlSealPreadCallV3{
			Pass:            pass,
			Ordinal:         ordinal,
			CallsiteID:      fmt.Sprintf("C6_PREAD_%02d", globalOrdinal),
			FD:              201,
			DestinationBase: destination,
			Offset:          offset,
			Length:          length,
		})
		destination += length
	}
	appendRow(controlBase, 4096)
	appendRow(evidenceBase, 4096)
	for index := uint64(0); index < 8; index++ {
		appendRow(planBase+index*65_536, 65_536)
	}
	appendRow(planBase+524_288, 4096)
	return rows
}

// ControlSealPreadPlanV3 returns the two exact pass buffers and validates all
// source and destination extents before exposing the plan.
func ControlSealPreadPlanV3(
	controlBase uint64,
	evidenceBase uint64,
	planBase uint64,
	destinationBase uint64,
) ([]ControlSealPreadCallV3, error) {
	for _, base := range []uint64{controlBase, evidenceBase, planBase, destinationBase} {
		if base == 0 || base%4096 != 0 {
			return nil, fmt.Errorf("CSE3006: pread extent base %#x is not page aligned", base)
		}
	}
	source := [][2]uint64{
		{controlBase, 4096},
		{evidenceBase, 4096},
		{planBase, runtimeabi.MemoryTeardownPlanPageExtentBytesV5},
	}
	for left := range source {
		for right := left + 1; right < len(source); right++ {
			if source[left][0] < source[right][0]+source[right][1] &&
				source[right][0] < source[left][0]+source[left][1] {
				return nil, fmt.Errorf("CSE3006: pread source extents overlap")
			}
		}
	}
	plan := append(
		ControlSealPreadPassV3(0, controlBase, evidenceBase, planBase, destinationBase),
		ControlSealPreadPassV3(1, controlBase, evidenceBase, planBase, destinationBase)...,
	)
	if err := ValidateControlSealPreadPlanV3(plan); err != nil {
		return nil, err
	}
	return plan, nil
}

// ValidateControlSealPreadPlanV3 proves the call count, byte count, exact
// offsets, unique callsites, and disjoint destination slots.
func ValidateControlSealPreadPlanV3(plan []ControlSealPreadCallV3) error {
	if len(plan) != 22 {
		return fmt.Errorf("CSE3006: pread call count = %d, want 22", len(plan))
	}
	want := append(
		ControlSealPreadPassV3(0, plan[0].Offset, plan[1].Offset, plan[2].Offset, plan[0].DestinationBase),
		ControlSealPreadPassV3(1, plan[0].Offset, plan[1].Offset, plan[2].Offset, plan[0].DestinationBase)...,
	)
	var total uint64
	seen := make(map[string]struct{}, len(plan))
	for index, row := range plan {
		if row != want[index] {
			return fmt.Errorf("CSE3006: pread row %d drifted", index)
		}
		if _, duplicate := seen[row.CallsiteID]; duplicate {
			return fmt.Errorf("CSE3006: duplicate pread callsite %q", row.CallsiteID)
		}
		seen[row.CallsiteID] = struct{}{}
		total += row.Length
	}
	if total != runtimeabi.ControlSealPreadBytesTotalV3 {
		return fmt.Errorf("CSE3006: pread total = %d, want %d", total, runtimeabi.ControlSealPreadBytesTotalV3)
	}
	return nil
}

// ControlSealRollbackFDOrderV3 returns only descriptors that can be live at
// the supplied last event, always in deterministic reverse ownership order.
func ControlSealRollbackFDOrderV3(last ControlSealEventV3) []int {
	phase := -1
	for index, event := range controlSealLifecycleOrderV3 {
		if event == last {
			phase = index
			break
		}
	}
	if phase < 0 {
		return nil
	}
	if phase < 2 {
		return []int{3}
	}
	if phase < 7 {
		return []int{3, 199, 198, 197, 194, 193, 192, 196}
	}
	return []int{206, 205, 204, 203, 202, 201, 200, 3, 199, 198, 197, 194, 193, 192, 196}
}
