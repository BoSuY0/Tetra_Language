// Command actorabi generates the ActorSlotV1 physical layout and its JSON
// contract from one field table bound to the TD-005-C digest.
//
//go:generate go run ./generate.go
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strconv"

	"tetra_language/internal/strictjson"
)

const actorTaskCompositeLayoutDigestV1 = "ff1955e100fcdfecafe53c6154d6aa0c" +
	"ddadf400c2cc32ab6056c5d2beea4927"

type actorSlotFieldV1 struct {
	GoName      string `json:"-"`
	GoType      string `json:"-"`
	Name        string `json:"name"`
	OffsetBytes uint32 `json:"offset_bytes"`
	SizeBytes   uint32 `json:"size_bytes"`
	Type        string `json:"type"`
}

var actorSlotFieldsV1 = []actorSlotFieldV1{
	{"Generation", "uint64", "generation", 0, 8, "u64"},
	{"LifecycleWord", "atomic.Uint64", "lifecycle_word", 8, 8, "atomic_u64"},
	{"ContextRSP", "uint64", "context_rsp", 16, 8, "u64"},
	{"StackBase", "uint64", "stack_base", 24, 8, "u64"},
	{"StackBytes", "uint64", "stack_bytes", 32, 8, "u64"},
	{"TypedStateRoot", "uint64", "typed_state_root", 40, 8, "u64"},
	{"StateTypeDigest", "[32]byte", "state_type_digest", 48, 32, "bytes32"},
	{"UserMailbox", "uint64", "user_mailbox", 80, 8, "u64"},
	{"SystemMailbox", "uint64", "system_mailbox", 88, 8, "u64"},
	{"WaiterWord", "atomic.Uint64", "waiter_word", 96, 8, "atomic_u64"},
	{"ScopeOwnerRoot", "uint64", "scope_owner_root", 104, 8, "u64"},
	{"SupervisionRoot", "uint64", "supervision_root", 112, 8, "u64"},
	{"LinksRoot", "uint64", "links_root", 120, 8, "u64"},
	{"MonitorsRoot", "uint64", "monitors_root", 128, 8, "u64"},
	{"WatchesRoot", "uint64", "watches_root", 136, 8, "u64"},
	{"ReactorOpsRoot", "uint64", "reactor_ops_root", 144, 8, "u64"},
	{"OwnedRegionsReservedZero", "uint64", "owned_regions_reserved_zero", 152, 8, "u64"},
	{"CommittedCharge", "uint64", "committed_charge", 160, 8, "u64"},
	{"ReservedVirtualCharge", "uint64", "reserved_virtual_charge", 168, 8, "u64"},
	{"ReadyTicket", "uint64", "ready_ticket", 176, 8, "u64"},
	{"RegistryNameHandle", "uint64", "registry_name_handle", 184, 8, "u64"},
	{"DeadlineOwnerNode", "uint64", "deadline_owner_node", 192, 8, "u64"},
	{"RouteIndex", "uint32", "route_index", 200, 4, "u32"},
	{"ActorSlot", "uint32", "actor_slot", 204, 4, "u32"},
	{"TerminalReason", "uint32", "terminal_reason", 208, 4, "u32"},
	{"RestartCount", "uint32", "restart_count", 212, 4, "u32"},
	{"ProgramEntryID", "uint32", "program_entry_id", 216, 4, "u32"},
	{"MailboxCountReservedZero", "[12]byte", "mailbox_count_reserved_zero", 220, 12, "bytes12"},
	{"LinkCount", "uint32", "link_count", 232, 4, "u32"},
	{"MonitorCount", "uint32", "monitor_count", 236, 4, "u32"},
	{"WatchCount", "uint32", "watch_count", 240, 4, "u32"},
	{
		"StructuredChildCountReservedZero",
		"uint32",
		"structured_child_count_reserved_zero",
		244,
		4,
		"u32",
	},
	{"ReactorCount", "uint32", "reactor_count", 248, 4, "u32"},
	{"BlockingCount", "uint32", "blocking_count", 252, 4, "u32"},
	{"SafePointCount", "uint64", "safe_point_count", 256, 8, "u64"},
	{"DispatchCount", "uint64", "dispatch_count", 264, 8, "u64"},
	{"LastRunSequence", "uint64", "last_run_sequence", 272, 8, "u64"},
	{"SlotFlags", "uint64", "slot_flags", 280, 8, "u64"},
	{"ResourceClassCharges", "[8]uint64", "resource_class_charges", 288, 64, "u64[8]"},
	{"CleanupPending", "atomic.Uint64", "cleanup_pending", 352, 8, "atomic_u64"},
	{"CompletionWord", "atomic.Uint64", "completion_word", 360, 8, "atomic_u64"},
	{"NodeEpoch", "uint64", "node_epoch", 368, 8, "u64"},
	{"CreatedSequence", "uint64", "created_sequence", 376, 8, "u64"},
	{"TraceID", "[16]byte", "trace_id", 384, 16, "bytes16"},
	{"ActorTypeDigest", "[32]byte", "actor_type_digest", 400, 32, "bytes32"},
	{"ReadySequence", "uint64", "ready_sequence", 432, 8, "u64"},
	{"ReadyAge", "atomic.Uint32", "ready_age", 440, 4, "atomic_u32"},
	{"ReadyQueueKind", "atomic.Uint32", "ready_queue_kind", 444, 4, "atomic_u32"},
	{"ContextGeneration", "uint64", "context_generation", 448, 8, "u64"},
	{"CleanupEpoch", "uint64", "cleanup_epoch", 456, 8, "u64"},
	{"MemoryDomainHandle", "uint64", "memory_domain_handle", 464, 8, "u64"},
	{"AllocatorAuthority", "uint64", "allocator_authority", 472, 8, "u64"},
	{"WaitTarget", "ActorWaitTargetV1", "wait_target", 480, 32, "ActorWaitTargetV1"},
}

func actorSlotContractFieldsV1() []actorSlotFieldV1 {
	fields := append([]actorSlotFieldV1(nil), actorSlotFieldsV1[:len(actorSlotFieldsV1)-1]...)
	return append(fields,
		actorSlotFieldV1{Name: "wait_target_plus_one", OffsetBytes: 480, SizeBytes: 4, Type: "u32"},
		actorSlotFieldV1{Name: "wait_target_kind", OffsetBytes: 484, SizeBytes: 4, Type: "u32"},
		actorSlotFieldV1{Name: "wait_target_generation", OffsetBytes: 488, SizeBytes: 8, Type: "u64"},
		actorSlotFieldV1{
			Name: "wait_target_waiter_generation", OffsetBytes: 496, SizeBytes: 8, Type: "u64",
		},
		actorSlotFieldV1{Name: "wait_target_observed_epoch", OffsetBytes: 504, SizeBytes: 8, Type: "u64"},
	)
}

type actorSlotReservedZeroV1 struct {
	Name        string `json:"name"`
	OffsetBytes uint32 `json:"offset_bytes"`
	SizeBytes   uint32 `json:"size_bytes"`
}

type actorSlotLayoutContractV1 struct {
	AlignBytes            uint32                    `json:"align_bytes"`
	CompositeLayoutSHA256 string                    `json:"composite_layout_sha256"`
	Fields                []actorSlotFieldV1        `json:"fields"`
	ReservedZero          []actorSlotReservedZeroV1 `json:"reserved_zero"`
	Schema                string                    `json:"schema"`
	SizeBytes             uint32                    `json:"size_bytes"`
	Target                string                    `json:"target"`
	Version               uint32                    `json:"version"`
}

func generateActorSlotArtifactsV1(compositeDigest string) ([]byte, []byte, error) {
	if compositeDigest != actorTaskCompositeLayoutDigestV1 {
		return nil, nil, fmt.Errorf("actorabi: stale TD-005-C digest %q", compositeDigest)
	}
	if err := validateActorSlotFieldTableV1(); err != nil {
		return nil, nil, err
	}
	var source bytes.Buffer
	source.WriteString("// Code generated by compiler/internal/actorabi/generate.go; DO NOT EDIT.\n")
	source.WriteString("package actorsrt\n\n")
	source.WriteString("import (\n\t\"fmt\"\n\t\"sync/atomic\"\n\t\"unsafe\"\n)\n\n")
	source.WriteString("const (\n")
	source.WriteString("\tActorSlotBytesV1 = 512\n\tActorSlotAlignV1 = 64\n")
	source.WriteString("\tActorTaskCompositeLayoutDigestHexV1 = \"")
	source.WriteString(actorTaskCompositeLayoutDigestV1[:32])
	source.WriteString("\" +\n\t\t\"")
	source.WriteString(actorTaskCompositeLayoutDigestV1[32:])
	source.WriteString("\"\n")
	for _, field := range actorSlotFieldsV1 {
		source.WriteString("\tActorSlot")
		source.WriteString(field.GoName)
		source.WriteString("OffsetV1 = ")
		source.WriteString(strconv.FormatUint(uint64(field.OffsetBytes), 10))
		source.WriteByte('\n')
	}
	source.WriteString(")\n\n")
	source.WriteString(actorSlotTypePreludeV1)
	source.WriteString("type ActorSlotV1 struct {\n")
	for _, field := range actorSlotFieldsV1 {
		source.WriteByte('\t')
		source.WriteString(field.GoName)
		source.WriteByte(' ')
		source.WriteString(field.GoType)
		source.WriteByte('\n')
	}
	source.WriteString("}\n\n")
	source.WriteString("var (\n")
	source.WriteString("\t_ [ActorSlotBytesV1-int(unsafe.Sizeof(ActorSlotV1{}))]byte\n")
	source.WriteString("\t_ [int(unsafe.Sizeof(ActorSlotV1{}))-ActorSlotBytesV1]byte\n")
	for _, field := range actorSlotFieldsV1 {
		source.WriteString("\t_ [ActorSlot")
		source.WriteString(field.GoName)
		source.WriteString("OffsetV1 -\n\t\tint(unsafe.Offsetof(ActorSlotV1{}.")
		source.WriteString(field.GoName)
		source.WriteString("))]byte\n")
		source.WriteString("\t_ [int(unsafe.Offsetof(ActorSlotV1{}.")
		source.WriteString(field.GoName)
		source.WriteString(")) -\n\t\tActorSlot")
		source.WriteString(field.GoName)
		source.WriteString("OffsetV1]byte\n")
	}
	source.WriteString(")\n\n")
	source.WriteString(actorSlotBehaviorSourceV1)
	formatted, err := format.Source(source.Bytes())
	if err != nil {
		return nil, nil, fmt.Errorf("actorabi: format ActorSlotV1 source: %w", err)
	}
	contractValue := actorSlotLayoutContractV1{
		AlignBytes:            64,
		CompositeLayoutSHA256: actorTaskCompositeLayoutDigestV1,
		Fields:                actorSlotContractFieldsV1(),
		ReservedZero: []actorSlotReservedZeroV1{
			{"owned_regions_reserved_zero", 152, 8},
			{"mailbox_count_reserved_zero", 220, 12},
			{"structured_child_count_reserved_zero", 244, 4},
		},
		Schema:    "tetra.actor.actor-slot-layout.v1",
		SizeBytes: 512,
		Target:    "linux-x64",
		Version:   1,
	}
	contract, err := json.Marshal(contractValue)
	if err != nil {
		return nil, nil, fmt.Errorf("actorabi: marshal ActorSlotV1 contract: %w", err)
	}
	contract, err = strictjson.Canonicalize(contract)
	if err != nil {
		return nil, nil, fmt.Errorf("actorabi: canonicalize ActorSlotV1 contract: %w", err)
	}
	return formatted, contract, nil
}

func validateActorSlotFieldTableV1() error {
	var next uint32
	for _, field := range actorSlotFieldsV1 {
		if field.OffsetBytes != next || field.SizeBytes == 0 || field.Name == "" ||
			field.GoName == "" || field.GoType == "" || field.Type == "" {
			return fmt.Errorf(
				"actorabi: invalid field %q at %d, expected %d",
				field.Name,
				field.OffsetBytes,
				next,
			)
		}
		next += field.SizeBytes
	}
	if next != 512 {
		return fmt.Errorf("actorabi: ActorSlotV1 fields end at %d", next)
	}
	return nil
}

func main() {
	goOut := flag.String("go-out", "../actorsrt/actor_slot_v1.go", "ActorSlotV1 Go output")
	jsonOut := flag.String(
		"json-out",
		"../../../docs/contracts/actors/actor-slot-layout.v1.json",
		"ActorSlotV1 JSON contract output",
	)
	flag.Parse()
	if *goOut == "" || *jsonOut == "" {
		fmt.Fprintln(os.Stderr, "actorabi: output paths must be nonempty")
		os.Exit(2)
	}
	goSource, contract, err := generateActorSlotArtifactsV1(actorTaskCompositeLayoutDigestV1)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, output := range []struct {
		path string
		raw  []byte
	}{{*goOut, goSource}, {*jsonOut, contract}} {
		if err := os.MkdirAll(filepath.Dir(output.path), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(output.path, output.raw, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

const actorSlotTypePreludeV1 = `
type ActorSlotKindV1 uint64

const (
	ActorSlotKindActorV1 ActorSlotKindV1 = iota
	ActorSlotKindTaskV1
)

type ActorWaitTargetV1 struct {
	TargetPlusOne    uint32
	TargetKind       uint32
	TargetGeneration uint64
	WaiterGeneration uint64
	ObservedEpoch    uint64
}

type ActorLifecycleStateV1 uint8

const (
	ActorLifecycleFreeV1 ActorLifecycleStateV1 = iota
	ActorLifecycleInitializingV1
	ActorLifecycleReadyV1
	ActorLifecycleScheduledV1
	ActorLifecycleRunningV1
	ActorLifecycleWaitingV1
	ActorLifecycleCleanupScheduledV1
	ActorLifecycleCleanupRunningV1
	ActorLifecycleClosedV1
	ActorLifecycleRetiredV1
	ActorLifecycleTaskFinalizingV1
	ActorLifecycleTaskFinalizeReadyV1
	ActorLifecycleTaskFinalizeReleasingV1
)

type ActorWaitStateV1 uint8

const (
	ActorWaitIdleV1 ActorWaitStateV1 = iota
	ActorWaitArmingV1
	ActorWaitParkedV1
	ActorWaitNotifiedV1
)

type ActorWaitKindV1 uint8

const (
	ActorWaitNoneV1 ActorWaitKindV1 = iota
	ActorWaitMailboxV1
	ActorWaitTaskJoinV1
	ActorWaitTaskScopeV1
)

type TaskResultStateV1 uint8

const (
	TaskResultEmptyV1 TaskResultStateV1 = iota
	TaskResultBuildingV1
	TaskResultReadyV1
	TaskResultJoinClaimedV1
	TaskResultConsumedV1
	TaskResultTransferPreparingV1
	TaskResultDropClaimedV1
)

type TaskWaitStateV1 uint8

const (
	TaskWaitIdleV1 TaskWaitStateV1 = iota
	TaskWaitArmingV1
	TaskWaitParkedV1
	TaskWaitNotifiedV1
	TaskWaitTimedOutV1
	TaskWaitCanceledV1
	TaskWaitSnapshottingV1
	TaskWaitClearingV1
)

`

const actorSlotBehaviorSourceV1 = `
const (
	actorLifecycleStateMaskV1      = uint64(0x0f)
	actorLifecycleQueuedMaskV1     = uint64(1 << 4)
	actorLifecyclePendingMaskV1    = uint64(1 << 5)
	actorLifecycleCancelMaskV1     = uint64(1 << 6)
	actorLifecycleTerminalMaskV1   = uint64(1 << 7)
	actorLifecycleCleanupMaskV1    = uint64(1 << 8)
	actorLifecycleWorkerMaskV1     = uint64(0xfe00)
	actorLifecycleGenerationMaxV1 = uint64(1<<48) - 1
	actorWaiterGenerationMaxV1    = uint64(1<<60) - 1
)

func EncodeActorLifecycleWordV1(
	state ActorLifecycleStateV1,
	flags uint16,
	generation uint64,
) (uint64, error) {
	word := generation<<16 | uint64(flags) | uint64(state)
	if generation == 0 ||
		generation > actorLifecycleGenerationMaxV1 ||
		!validActorLifecycleWordV1(word) {
		return 0, fmt.Errorf("ActorSlot lifecycle identity is invalid")
	}
	return word, nil
}

func DecodeActorLifecycleWordV1(word uint64) (ActorLifecycleStateV1, uint16, uint64, bool) {
	if !validActorLifecycleWordV1(word) {
		return 0, 0, 0, false
	}
	return ActorLifecycleStateV1(word & actorLifecycleStateMaskV1),
		uint16(word & 0xfff0),
		word >> 16,
		true
}

func validActorLifecycleWordV1(word uint64) bool {
	state := ActorLifecycleStateV1(word & actorLifecycleStateMaskV1)
	generation := word >> 16
	if state > ActorLifecycleTaskFinalizeReleasingV1 ||
		generation == 0 ||
		generation > actorLifecycleGenerationMaxV1 {
		return false
	}
	queued := word&actorLifecycleQueuedMaskV1 != 0
	pending := word&actorLifecyclePendingMaskV1 != 0
	cancel := word&actorLifecycleCancelMaskV1 != 0
	terminal := word&actorLifecycleTerminalMaskV1 != 0
	cleanupStarted := word&actorLifecycleCleanupMaskV1 != 0
	queuedState := state == ActorLifecycleScheduledV1 || state == ActorLifecycleCleanupScheduledV1
	if queued != queuedState || (pending && state != ActorLifecycleRunningV1) ||
		cleanupStarted != (state == ActorLifecycleCleanupRunningV1) {
		return false
	}
	cleanupState := state == ActorLifecycleCleanupScheduledV1 ||
		state == ActorLifecycleCleanupRunningV1
	taskTerminalState := state == ActorLifecycleTaskFinalizingV1 ||
		state == ActorLifecycleTaskFinalizeReadyV1 ||
		state == ActorLifecycleTaskFinalizeReleasingV1
	if (cleanupState && (!cancel || !terminal)) || (taskTerminalState && !terminal) {
		return false
	}
	if state == ActorLifecycleFreeV1 || state == ActorLifecycleInitializingV1 ||
		state == ActorLifecycleReadyV1 || state == ActorLifecycleClosedV1 ||
		state == ActorLifecycleRetiredV1 {
		if word&(actorLifecyclePendingMaskV1|actorLifecycleCancelMaskV1|
			actorLifecycleTerminalMaskV1|actorLifecycleCleanupMaskV1) != 0 {
			return false
		}
	}
	worker := (word & actorLifecycleWorkerMaskV1) >> 9
	workerOwned := state == ActorLifecycleRunningV1 || state == ActorLifecycleCleanupRunningV1 ||
		state == ActorLifecycleTaskFinalizingV1 || state == ActorLifecycleTaskFinalizeReleasingV1
	if workerOwned {
		return worker >= 1 && worker <= 64
	}
	return worker == 0
}

func (slot *ActorSlotV1) CompareAndSwapLifecycleV1(from, to uint64) error {
	if slot == nil || !validActorLifecycleWordV1(from) || !validActorLifecycleWordV1(to) ||
		!validActorLifecycleTransitionV1(from, to) {
		return fmt.Errorf("ActorSlot lifecycle transition is invalid")
	}
	if !slot.LifecycleWord.CompareAndSwap(from, to) {
		return fmt.Errorf("ActorSlot lifecycle full-word CAS lost")
	}
	return nil
}

func validActorLifecycleTransitionV1(from, to uint64) bool {
	fromState, _, fromGeneration, _ := DecodeActorLifecycleWordV1(from)
	toState, _, toGeneration, _ := DecodeActorLifecycleWordV1(to)
	if fromState == toState {
		const mutable = actorLifecyclePendingMaskV1 | actorLifecycleCancelMaskV1 |
			actorLifecycleTerminalMaskV1
		return fromGeneration == toGeneration &&
			from&actorLifecycleWorkerMaskV1 == to&actorLifecycleWorkerMaskV1 &&
			(from^to)&^mutable == 0 && from&mutable&^to == 0
	}
	same := fromGeneration == toGeneration
	next := fromGeneration < actorLifecycleGenerationMaxV1 && toGeneration == fromGeneration+1
	const intentMask = actorLifecycleCancelMaskV1 | actorLifecycleTerminalMaskV1
	fromIntent := from & intentMask
	toIntent := to & intentMask
	noIntent := fromIntent == 0 && toIntent == 0
	preserveIntent := fromIntent == toIntent
	completeCleanupIntent := intentMask
	switch fromState {
	case ActorLifecycleFreeV1:
		return same && (toState == ActorLifecycleInitializingV1 || toState == ActorLifecycleRetiredV1)
	case ActorLifecycleInitializingV1:
		return same && (toState == ActorLifecycleReadyV1 ||
			toState == ActorLifecycleFreeV1 ||
			toState == ActorLifecycleRetiredV1)
	case ActorLifecycleReadyV1:
		return same && ((toState == ActorLifecycleScheduledV1 && toIntent == 0) ||
			toState == ActorLifecycleClosedV1)
	case ActorLifecycleScheduledV1:
		return next && ((toState == ActorLifecycleRunningV1 && noIntent) ||
			(toState == ActorLifecycleCleanupRunningV1 &&
				fromIntent == completeCleanupIntent && toIntent == completeCleanupIntent) ||
			(toState == ActorLifecycleTaskFinalizeReleasingV1 &&
				fromIntent == completeCleanupIntent && preserveIntent))
	case ActorLifecycleRunningV1:
		return same && (((toState == ActorLifecycleWaitingV1 ||
			toState == ActorLifecycleScheduledV1) && noIntent) ||
			(toState == ActorLifecycleCleanupScheduledV1 &&
				fromIntent == completeCleanupIntent && toIntent == completeCleanupIntent) ||
			(toState == ActorLifecycleTaskFinalizeReleasingV1 &&
				to&actorLifecycleTerminalMaskV1 != 0 &&
				from&actorLifecycleCancelMaskV1 == to&actorLifecycleCancelMaskV1 &&
				from&actorLifecycleWorkerMaskV1 == to&actorLifecycleWorkerMaskV1))
	case ActorLifecycleWaitingV1:
		return same && ((toState == ActorLifecycleScheduledV1 && noIntent) ||
			(toState == ActorLifecycleCleanupScheduledV1 &&
				toIntent == completeCleanupIntent && fromIntent&^toIntent == 0))
	case ActorLifecycleCleanupScheduledV1:
		return next && toState == ActorLifecycleCleanupRunningV1 && preserveIntent
	case ActorLifecycleCleanupRunningV1:
		return same && ((toState == ActorLifecycleCleanupScheduledV1 && preserveIntent) ||
			toState == ActorLifecycleClosedV1)
	case ActorLifecycleClosedV1:
		return (next && toState == ActorLifecycleFreeV1) || (same && toState == ActorLifecycleRetiredV1)
	case ActorLifecycleTaskFinalizeReleasingV1:
		return same && toState == ActorLifecycleTaskFinalizeReadyV1 && preserveIntent
	case ActorLifecycleTaskFinalizeReadyV1:
		return next && toState == ActorLifecycleTaskFinalizingV1 && preserveIntent
	case ActorLifecycleTaskFinalizingV1:
		return same && toState == ActorLifecycleClosedV1
	default:
		return false
	}
}

func EncodeActorWaiterWordV1(
	state ActorWaitStateV1,
	kind ActorWaitKindV1,
	generation uint64,
) (uint64, error) {
	if generation == 0 || generation > actorWaiterGenerationMaxV1 || state > ActorWaitNotifiedV1 ||
		kind > ActorWaitTaskScopeV1 || (state == ActorWaitIdleV1) != (kind == ActorWaitNoneV1) {
		return 0, fmt.Errorf("ActorSlot waiter identity is invalid")
	}
	return generation<<4 | uint64(kind)<<2 | uint64(state), nil
}

func DecodeActorWaiterWordV1(word uint64) (ActorWaitStateV1, ActorWaitKindV1, uint64, bool) {
	state := ActorWaitStateV1(word & 0x3)
	kind := ActorWaitKindV1((word >> 2) & 0x3)
	generation := word >> 4
	if generation == 0 || generation > actorWaiterGenerationMaxV1 ||
		(state == ActorWaitIdleV1) != (kind == ActorWaitNoneV1) {
		return 0, 0, 0, false
	}
	return state, kind, generation, true
}

func validateActorWaitTargetV1(
	kind ActorWaitKindV1,
	generation uint64,
	target ActorWaitTargetV1,
) bool {
	switch kind {
	case ActorWaitMailboxV1:
		return target == (ActorWaitTargetV1{})
	case ActorWaitTaskJoinV1, ActorWaitTaskScopeV1:
		return target.TargetPlusOne != 0 && target.TargetKind == uint32(kind) &&
			target.TargetGeneration != 0 &&
			target.WaiterGeneration == generation &&
			target.ObservedEpoch != 0
	default:
		return false
	}
}

func (slot *ActorSlotV1) ArmActorWaitV1(
	kind ActorWaitKindV1,
	target ActorWaitTargetV1,
) (uint64, error) {
	if slot == nil || kind == ActorWaitNoneV1 {
		return 0, fmt.Errorf("ActorSlot waiter kind is invalid")
	}
	current := slot.WaiterWord.Load()
	state, currentKind, generation, ok := DecodeActorWaiterWordV1(current)
	if !ok || state != ActorWaitIdleV1 ||
		currentKind != ActorWaitNoneV1 ||
		generation == actorWaiterGenerationMaxV1 {
		return 0, fmt.Errorf("ActorSlot waiter is not reusable IDLE/NONE")
	}
	nextGeneration := generation + 1
	if !validateActorWaitTargetV1(kind, nextGeneration, target) {
		return 0, fmt.Errorf("ActorSlot wait target does not match the waiter kind and generation")
	}
	armed, _ := EncodeActorWaiterWordV1(ActorWaitArmingV1, kind, nextGeneration)
	slot.WaitTarget = target
	if !slot.WaiterWord.CompareAndSwap(current, armed) {
		return 0, fmt.Errorf("ActorSlot waiter arm CAS lost after target publication")
	}
	return armed, nil
}

func (slot *ActorSlotV1) NotifyActorWaitV1(expected uint64, target ActorWaitTargetV1) error {
	if slot == nil || slot.WaiterWord.Load() != expected || slot.WaitTarget != target {
		return fmt.Errorf("ActorSlot wait notification authority mismatch")
	}
	state, kind, generation, ok := DecodeActorWaiterWordV1(expected)
	if !ok || (state != ActorWaitArmingV1 && state != ActorWaitParkedV1) ||
		!validateActorWaitTargetV1(kind, generation, target) {
		return fmt.Errorf("ActorSlot wait notification state is invalid")
	}
	notified, _ := EncodeActorWaiterWordV1(ActorWaitNotifiedV1, kind, generation)
	if !slot.WaiterWord.CompareAndSwap(expected, notified) {
		return fmt.Errorf("ActorSlot wait notification CAS lost")
	}
	return nil
}

func (slot *ActorSlotV1) ClearActorWaitV1(expected uint64, target ActorWaitTargetV1) error {
	if slot == nil || slot.WaiterWord.Load() != expected || slot.WaitTarget != target {
		return fmt.Errorf("ActorSlot wait cleanup authority mismatch")
	}
	state, kind, generation, ok := DecodeActorWaiterWordV1(expected)
	if !ok || state != ActorWaitNotifiedV1 || !validateActorWaitTargetV1(kind, generation, target) {
		return fmt.Errorf("ActorSlot waiter is not cleanup-ready")
	}
	idle, _ := EncodeActorWaiterWordV1(ActorWaitIdleV1, ActorWaitNoneV1, generation)
	if !slot.WaiterWord.CompareAndSwap(expected, idle) {
		return fmt.Errorf("ActorSlot wait cleanup CAS lost")
	}
	slot.WaitTarget = ActorWaitTargetV1{}
	return nil
}

func EncodeTaskCompletionWordV1(
	result TaskResultStateV1,
	wait TaskWaitStateV1,
	epoch uint64,
) (uint64, error) {
	if result > TaskResultDropClaimedV1 ||
		wait > TaskWaitClearingV1 ||
		epoch == 0 ||
		epoch >= uint64(1)<<56 {
		return 0, fmt.Errorf("Task completion identity is invalid")
	}
	return epoch<<8 | uint64(wait)<<3 | uint64(result), nil
}

func DecodeTaskCompletionWordV1(word uint64) (TaskResultStateV1, TaskWaitStateV1, uint64, bool) {
	result := TaskResultStateV1(word & 0x7)
	wait := TaskWaitStateV1((word >> 3) & 0x7)
	epoch := word >> 8
	if result > TaskResultDropClaimedV1 || epoch == 0 || word&0xc0 != 0 {
		return 0, 0, 0, false
	}
	return result, wait, epoch, true
}

func ValidateActorSlotReservedZeroV1(slot *ActorSlotV1) error {
	if slot == nil ||
		slot.OwnedRegionsReservedZero != 0 ||
		slot.StructuredChildCountReservedZero != 0 {
		return fmt.Errorf("ActorSlot reserved field is nonzero")
	}
	for _, value := range slot.MailboxCountReservedZero {
		if value != 0 {
			return fmt.Errorf("ActorSlot reserved byte is nonzero")
		}
	}
	return nil
}

var _ = atomic.Uint64{}
var _ = unsafe.Sizeof(ActorSlotV1{})
`
