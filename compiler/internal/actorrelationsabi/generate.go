// Command actorrelationsabi generates the TD-005-RS relation ABI and schema.
//
//go:generate go run ./generate.go
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/internal/strictjson"
)

const (
	relationSelectorV1 = "schema=tetra.actor.relations-supervision.physical-abi.v1"

	relationAuthoredSHA256V1 = "f6cf13a0bfaa446e13209be0f9312269" +
		"723dd025b1cf4cc77a17e9a20bcf16ee"
	relationActiveSHA256V1 = "2f6799bd477f351a531f97122f986914" +
		"1313a87db690dd0ed9e73e201cf7aee4"
	actorSourceAPISHA256V1 = "0fd516062ea487887cfbf2e5482d90b27" +
		"158c43478272b373cc4b391edb09bb9"

	relationAuthorityPathV1 = "docs/architecture/actor_relations_supervision_v1.md"
	relationSuccessorPathV1 = "docs/architecture/" +
		"shared_runtime_digest_cascade_authority_successor_v1.md"
)

type authorityInputsV1 struct {
	Relations []byte
	Successor []byte
}

type fieldSpecV1 struct {
	Name   string `json:"name"`
	Offset uint64 `json:"offset_bytes"`
	Size   uint64 `json:"size_bytes"`
	Type   string `json:"type"`
}

type recordSpecV1 struct {
	Align  uint64        `json:"align_bytes"`
	Count  uint64        `json:"count"`
	Fields []fieldSpecV1 `json:"fields"`
	Name   string        `json:"name"`
	Size   uint64        `json:"size_bytes"`
}

type artifactsV1 struct {
	RuntimeABI []byte
	Schema     []byte
}

var recordSpecsV1 = []recordSpecV1{
	{
		Name: "ActorRelationsRootV1", Size: 128, Align: 64, Count: 4_096,
		Fields: []fieldSpecV1{
			{"admission_word", 0, 8, "atomic_u64"},
			{"actor_generation", 8, 8, "u64"},
			{"relation_count_word", 16, 8, "atomic_u64"},
			{"system_credit_word", 24, 8, "atomic_u64"},
			{"system_queue_generation", 32, 8, "u64"},
			{"supervisor_runtime", 40, 8, "u64"},
			{"incoming_monitors_root", 48, 8, "u64"},
			{"trap_exit_word", 56, 8, "atomic_u64"},
			{"creation_epoch", 64, 8, "u64"},
			{"relation_wait_epoch", 72, 8, "atomic_u64"},
			{"remote_lease_root", 80, 8, "atomic_u64"},
			{"reserved_zero", 88, 40, "bytes40=0"},
		},
	},
	{
		Name: "LinkPairV1", Size: 128, Align: 64, Count: 32_768,
		Fields: []fieldSpecV1{
			{"control", 0, 8, "atomic_u64"},
			{"pair_sequence", 8, 8, "u64"},
			{"left_ref", 16, 16, "ActorRefV1"},
			{"right_ref", 32, 16, "ActorRefV1"},
			{"left_creation_epoch", 48, 8, "u64"},
			{"right_creation_epoch", 56, 8, "u64"},
			{"left_credit", 64, 8, "SystemCreditHandleV1"},
			{"right_credit", 72, 8, "SystemCreditHandleV1"},
			{"terminal_subject", 80, 16, "ActorRefV1"},
			{"terminal_reason_kind", 96, 4, "u32"},
			{"terminal_reason_code", 100, 4, "i32"},
			{"claim_bucket", 104, 4, "u32"},
			{"claim_generation", 108, 4, "u32"},
			{"left_index_slot", 112, 4, "u32"},
			{"right_index_slot", 116, 4, "u32"},
			{"reserved_zero", 120, 8, "bytes8=0"},
		},
	},
	{
		Name: "MonitorRecordV1", Size: 128, Align: 64, Count: 131_072,
		Fields: []fieldSpecV1{
			{"control", 0, 8, "atomic_u64"},
			{"relation_sequence", 8, 8, "u64"},
			{"owner_ref", 16, 16, "ActorRefV1"},
			{"subject_ref", 32, 16, "ActorRefV1"},
			{"owner_creation_epoch", 48, 8, "u64"},
			{"subject_creation_epoch", 56, 8, "u64"},
			{"reserved_credit", 64, 8, "SystemCreditHandleV1"},
			{"terminal_reason_kind", 72, 4, "u32"},
			{"terminal_reason_code", 76, 4, "i32"},
			{"owner_index_slot", 80, 4, "u32"},
			{"subject_index_slot", 84, 4, "u32"},
			{"remote_monitor_token", 88, 32, "bytes32"},
			{"reserved_zero", 120, 8, "bytes8=0"},
		},
	},
	{
		Name: "NodeWatchRecordV1", Size: 128, Align: 64, Count: 32_768,
		Fields: []fieldSpecV1{
			{"control", 0, 8, "atomic_u64"},
			{"relation_sequence", 8, 8, "u64"},
			{"owner_ref", 16, 16, "ActorRefV1"},
			{"node_identity", 32, 24, "NodeIdentityV1"},
			{"owner_creation_epoch", 56, 8, "u64"},
			{"reserved_credit", 64, 8, "SystemCreditHandleV1"},
			{"terminal_reason_kind", 72, 4, "u32"},
			{"terminal_reason_code", 76, 4, "i32"},
			{"owner_index_slot", 80, 4, "u32"},
			{"reserved_zero_u32", 84, 4, "u32=0"},
			{"route_prev", 88, 8, "RelationHandleV1"},
			{"route_next", 96, 8, "RelationHandleV1"},
			{"terminal_outage_generation", 104, 8, "u64"},
			{"route_state_sequence", 112, 8, "u64"},
			{"reserved_zero", 120, 8, "bytes8=0"},
		},
	},
	{
		Name: "SystemCreditMetaV1", Size: 32, Align: 8, Count: 262_144,
		Fields: []fieldSpecV1{
			{"control", 0, 8, "atomic_u64"},
			{"destination_ref", 8, 16, "ActorRefV1"},
			{"system_queue_generation", 24, 8, "u64"},
		},
	},
	{
		Name: "SystemEventV1", Size: 64, Align: 64, Count: 262_144,
		Fields: []fieldSpecV1{
			{"credit_handle", 0, 8, "SystemCreditHandleV1"},
			{"kind", 8, 4, "u32"},
			{"flags", 12, 4, "u32"},
			{"relation_handle", 16, 8, "RelationHandleV1"},
			{"subject_ref", 24, 16, "ActorRefV1"},
			{"node_id", 40, 4, "u32"},
			{"reason_kind", 44, 4, "u32"},
			{"node_epoch", 48, 8, "u64"},
			{"reason_code", 56, 4, "i32"},
			{"reserved_zero", 60, 4, "u32=0"},
		},
	},
	{
		Name: "LinkClaimV1", Size: 64, Align: 64, Count: 65_536,
		Fields: []fieldSpecV1{
			{"control", 0, 8, "atomic_u64"},
			{"left_ref", 8, 16, "ActorRefV1"},
			{"right_ref", 24, 16, "ActorRefV1"},
			{"pair_handle", 40, 8, "RelationHandleV1"},
			{"claim_sequence", 48, 8, "u64"},
			{"reserved_zero", 56, 8, "u64=0"},
		},
	},
}

func loadAuthorityInputsV1(root string) (authorityInputsV1, error) {
	read := func(path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	}
	relations, err := read(relationAuthorityPathV1)
	if err != nil {
		return authorityInputsV1{}, err
	}
	successor, err := read(relationSuccessorPathV1)
	if err != nil {
		return authorityInputsV1{}, err
	}
	return authorityInputsV1{Relations: relations, Successor: successor}, nil
}

func generateArtifactsV1(input authorityInputsV1) (artifactsV1, error) {
	preimage, err := validateAuthorityInputsV1(input)
	if err != nil {
		return artifactsV1{}, err
	}
	source, err := format.Source([]byte(runtimeABISourceV1))
	if err != nil {
		return artifactsV1{}, fmt.Errorf("actorrelationsabi: format runtime ABI: %w", err)
	}
	contract := map[string]any{
		"active_physical_abi_sha256":   relationActiveSHA256V1,
		"actor_source_api_sha256":      actorSourceAPISHA256V1,
		"authored_preimage_sha256":     relationAuthoredSHA256V1,
		"authority_path":               relationAuthorityPathV1,
		"canonical_preimage_bytes_u64": fmt.Sprintf("%d", len(preimage)),
		"events": map[string]any{
			"flags": map[string]uint32{"internal": 4, "remote": 2, "trapped": 1},
			"kinds": map[string]uint32{
				"down": 2, "exit": 1, "internal_terminal_intent": 4, "node_down": 3,
			},
			"reason_kinds": []string{
				"NORMAL", "SHUTDOWN", "ERROR", "CANCELED", "KILLED",
				"NODE_DOWN", "PROTOCOL_ERROR", "RUNTIME_ERROR",
			},
			"source_visible_kinds": []string{"EXIT", "DOWN", "NODE_DOWN"},
		},
		"handles": map[string]any{
			"generation_bits": "32..63", "kind_bits": "18..19",
			"reserved_zero_bits": "20..31", "slot_plus_one_bits": "0..17",
			"kinds": map[string]uint32{"LINK_PAIR": 1, "MONITOR": 2, "NODE_WATCH": 3},
		},
		"limits": map[string]uint64{
			"actor_incoming_monitors": 512, "actor_links": 32,
			"actor_node_watches": 32, "actor_owned_monitors": 128,
			"actor_system_credits": 512, "link_claims": 65_536,
			"link_pairs": 32_768, "monitors": 131_072,
			"node_watches": 32_768, "system_events": 262_144,
		},
		"records": recordSpecsV1,
		"relation_states": []string{
			"FREE", "RESERVING", "ACTIVE", "TERMINAL_CLAIMED",
			"TERMINAL_READY", "CANCELING", "CLOSED", "RETIRED",
		},
		"schema": "tetra.actor.system-message-schema.v1",
		"source_contract": map[string]any{
			"erased_identities_are_authority":  false,
			"monitor_ref_affine":               true,
			"node_watch_ref_affine":            true,
			"system_events_user_constructible": false,
		},
		"successor_path": relationSuccessorPathV1,
		"target":         "linux-x64",
		"version":        1,
	}
	encoded, err := json.Marshal(contract)
	if err != nil {
		return artifactsV1{}, err
	}
	raw, err := strictjson.Canonicalize(encoded)
	if err != nil {
		return artifactsV1{}, err
	}
	return artifactsV1{RuntimeABI: source, Schema: raw}, nil
}

func validateAuthorityInputsV1(input authorityInputsV1) ([]byte, error) {
	preimage, err := extractCanonicalPreimageV1(input.Relations, relationSelectorV1)
	if err != nil {
		return nil, err
	}
	if err := verifySHA256V1(preimage, relationAuthoredSHA256V1); err != nil {
		return nil, err
	}
	row := "| Actor relations | `" + relationAuthoredSHA256V1 + "` | `" +
		relationActiveSHA256V1 + "` |"
	if bytes.Count(input.Successor, []byte(row)) != 1 {
		return nil, errors.New("actorrelationsabi: active successor row is absent or duplicated")
	}
	required := []string{
		"relation_handle|size=8|slot_plus_one=bits0..17",
		"relation_state|FREE=0|RESERVING=1|ACTIVE=2|TERMINAL_CLAIMED=3",
		"relations_root|size=128|align=64",
		"link_pair|size=128|align=64",
		"monitor_record|size=128|align=64",
		"node_watch_record|size=128|align=64",
		"system_event|size=64|align=64",
		"system_event_kind|EXIT=1|DOWN=2|NODE_DOWN=3|INTERNAL_TERMINAL_INTENT=4",
		"relation_metadata_arena|bytes=67108864",
	}
	for _, snippet := range required {
		if !bytes.Contains(preimage, []byte(snippet)) {
			return nil, fmt.Errorf("actorrelationsabi: missing authority row %q", snippet)
		}
	}
	return preimage, nil
}

func extractCanonicalPreimageV1(document []byte, selector string) ([]byte, error) {
	marker := []byte("```text\n" + selector + "\n")
	start := bytes.Index(document, marker)
	if start < 0 || bytes.Index(document[start+len(marker):], marker) >= 0 {
		return nil, fmt.Errorf("actorrelationsabi: canonical block %q is absent or duplicated", selector)
	}
	start += len("```text\n")
	endRelative := bytes.Index(document[start:], []byte("```\n"))
	if endRelative < 0 {
		return nil, fmt.Errorf("actorrelationsabi: canonical block %q is unterminated", selector)
	}
	preimage := append([]byte(nil), document[start:start+endRelative]...)
	if len(preimage) == 0 || preimage[len(preimage)-1] != '\n' ||
		bytes.Contains(preimage, []byte("\r")) {
		return nil, errors.New("actorrelationsabi: canonical preimage is not LF terminated")
	}
	return preimage, nil
}

func verifySHA256V1(raw []byte, want string) error {
	digest := sha256.Sum256(raw)
	if got := hex.EncodeToString(digest[:]); got != want {
		return fmt.Errorf("actorrelationsabi: authority digest %s, want %s", got, want)
	}
	return nil
}

func main() {
	root := flag.String("root", "../../..", "repository root")
	goOut := flag.String(
		"go-out",
		"../runtimeabi/actor_relations_v1.go",
		"generated runtime ABI output",
	)
	jsonOut := flag.String(
		"json-out",
		"../../../docs/contracts/actors/system-message-schema.v1.json",
		"generated system-message schema output",
	)
	flag.Parse()
	if strings.TrimSpace(*goOut) == "" || strings.TrimSpace(*jsonOut) == "" {
		fmt.Fprintln(os.Stderr, "actorrelationsabi: output paths must be nonempty")
		os.Exit(2)
	}
	inputs, err := loadAuthorityInputsV1(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	artifacts, err := generateArtifactsV1(inputs)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, output := range []struct {
		path string
		raw  []byte
	}{{*goOut, artifacts.RuntimeABI}, {*jsonOut, artifacts.Schema}} {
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

const runtimeABISourceV1 = `
// Code generated by compiler/internal/actorrelationsabi/generate.go; DO NOT EDIT.
package runtimeabi

import (
	"fmt"
	"sync/atomic"
	"unsafe"
)

const (
	ActorRelationsPhysicalABISHA256V1 = "2f6799bd477f351a531f97122f986914" +
		"1313a87db690dd0ed9e73e201cf7aee4"
	ActorRelationsAuthoredSHA256V1 = "f6cf13a0bfaa446e13209be0f9312269" +
		"723dd025b1cf4cc77a17e9a20bcf16ee"
	ActorRelationsSourceAPISHA256V1 = "0fd516062ea487887cfbf2e5482d90b27" +
		"158c43478272b373cc4b391edb09bb9"
	ActorRelationsSystemMessageSchemaV1 = "tetra.actor.system-message-schema.v1"

	ActorRelationsRootBytesV1 = 128
	LinkPairBytesV1 = 128
	MonitorRecordBytesV1 = 128
	NodeWatchRecordBytesV1 = 128
	SystemCreditMetaBytesV1 = 32
	SystemEventBytesV1 = 64
	LinkClaimBytesV1 = 64

	LinkPairCountV1 = 32_768
	MonitorRecordCountV1 = 131_072
	NodeWatchRecordCountV1 = 32_768
	SystemEventCountV1 = 262_144
	LinkClaimCountV1 = 65_536
	RelationIndexNoneV1 = ^uint32(0)
)

type RelationHandleV1 uint64
type SystemCreditHandleV1 uint64
type RegistryNameV1 uint64

type RelationKindV1 uint8

const (
	RelationKindLinkPairV1 RelationKindV1 = iota + 1
	RelationKindMonitorV1
	RelationKindNodeWatchV1
)

type RelationStateV1 uint8

const (
	RelationStateFreeV1 RelationStateV1 = iota
	RelationStateReservingV1
	RelationStateActiveV1
	RelationStateTerminalClaimedV1
	RelationStateTerminalReadyV1
	RelationStateCancelingV1
	RelationStateClosedV1
	RelationStateRetiredV1
)

type SystemCreditStateV1 uint8

const (
	SystemCreditStateFreeV1 SystemCreditStateV1 = iota
	SystemCreditStateClaimingV1
	SystemCreditStateReservedV1
	SystemCreditStatePublishingV1
	SystemCreditStateQueuedV1
	SystemCreditStateSuppressedV1
	SystemCreditStateConsumingV1
	SystemCreditStateRetiredV1
)

type SystemEventKindV1 uint32

const (
	SystemEventExitV1 SystemEventKindV1 = iota + 1
	SystemEventDownV1
	SystemEventNodeDownV1
	SystemEventInternalTerminalIntentV1
)

const (
	SystemEventFlagTrappedV1 uint32 = 1
	SystemEventFlagRemoteV1 uint32 = 2
	SystemEventFlagInternalV1 uint32 = 4
)

type ExitReasonKindV1 uint32

const (
	ExitReasonNormalV1 ExitReasonKindV1 = iota
	ExitReasonShutdownV1
	ExitReasonErrorV1
	ExitReasonCanceledV1
	ExitReasonKilledV1
	ExitReasonNodeDownV1
	ExitReasonProtocolErrorV1
	ExitReasonRuntimeErrorV1
)

type NodeIdentityV1 struct {
	RouteIndex uint32
	NodeID uint32
	RouteGeneration uint32
	ReservedZero uint32
	NodeEpoch uint64
}

type ActorRelationsRootV1 struct {
	AdmissionWord atomic.Uint64
	ActorGeneration uint64
	RelationCountWord atomic.Uint64
	SystemCreditWord atomic.Uint64
	SystemQueueGeneration uint64
	SupervisorRuntime uint64
	IncomingMonitorsRoot uint64
	TrapExitWord atomic.Uint64
	CreationEpoch uint64
	RelationWaitEpoch atomic.Uint64
	RemoteLeaseRoot atomic.Uint64
	ReservedZero [40]byte
}

type LinkPairV1 struct {
	Control atomic.Uint64
	PairSequence uint64
	LeftRef ActorRefV1
	RightRef ActorRefV1
	LeftCreationEpoch uint64
	RightCreationEpoch uint64
	LeftCredit SystemCreditHandleV1
	RightCredit SystemCreditHandleV1
	TerminalSubject ActorRefV1
	TerminalReasonKind uint32
	TerminalReasonCode int32
	ClaimBucket uint32
	ClaimGeneration uint32
	LeftIndexSlot uint32
	RightIndexSlot uint32
	ReservedZero [8]byte
}

type MonitorRecordV1 struct {
	Control atomic.Uint64
	RelationSequence uint64
	OwnerRef ActorRefV1
	SubjectRef ActorRefV1
	OwnerCreationEpoch uint64
	SubjectCreationEpoch uint64
	ReservedCredit SystemCreditHandleV1
	TerminalReasonKind uint32
	TerminalReasonCode int32
	OwnerIndexSlot uint32
	SubjectIndexSlot uint32
	RemoteMonitorToken [32]byte
	ReservedZero [8]byte
}

type NodeWatchRecordV1 struct {
	Control atomic.Uint64
	RelationSequence uint64
	OwnerRef ActorRefV1
	NodeIdentity NodeIdentityV1
	OwnerCreationEpoch uint64
	ReservedCredit SystemCreditHandleV1
	TerminalReasonKind uint32
	TerminalReasonCode int32
	OwnerIndexSlot uint32
	ReservedZeroU32 uint32
	RoutePrev RelationHandleV1
	RouteNext RelationHandleV1
	TerminalOutageGeneration uint64
	RouteStateSequence uint64
	ReservedZero [8]byte
}

type SystemCreditMetaV1 struct {
	Control atomic.Uint64
	DestinationRef ActorRefV1
	SystemQueueGeneration uint64
}

type SystemEventV1 struct {
	CreditHandle SystemCreditHandleV1
	Kind uint32
	Flags uint32
	RelationHandle RelationHandleV1
	SubjectRef ActorRefV1
	NodeID uint32
	ReasonKind uint32
	NodeEpoch uint64
	ReasonCode int32
	ReservedZero uint32
}

type LinkClaimV1 struct {
	Control atomic.Uint64
	LeftRef ActorRefV1
	RightRef ActorRefV1
	PairHandle RelationHandleV1
	ClaimSequence uint64
	ReservedZero uint64
}

var (
	_ [ActorRelationsRootBytesV1-int(unsafe.Sizeof(ActorRelationsRootV1{}))]byte
	_ [int(unsafe.Sizeof(ActorRelationsRootV1{}))-ActorRelationsRootBytesV1]byte
	_ [LinkPairBytesV1-int(unsafe.Sizeof(LinkPairV1{}))]byte
	_ [int(unsafe.Sizeof(LinkPairV1{}))-LinkPairBytesV1]byte
	_ [MonitorRecordBytesV1-int(unsafe.Sizeof(MonitorRecordV1{}))]byte
	_ [int(unsafe.Sizeof(MonitorRecordV1{}))-MonitorRecordBytesV1]byte
	_ [NodeWatchRecordBytesV1-int(unsafe.Sizeof(NodeWatchRecordV1{}))]byte
	_ [int(unsafe.Sizeof(NodeWatchRecordV1{}))-NodeWatchRecordBytesV1]byte
	_ [SystemCreditMetaBytesV1-int(unsafe.Sizeof(SystemCreditMetaV1{}))]byte
	_ [int(unsafe.Sizeof(SystemCreditMetaV1{}))-SystemCreditMetaBytesV1]byte
	_ [SystemEventBytesV1-int(unsafe.Sizeof(SystemEventV1{}))]byte
	_ [int(unsafe.Sizeof(SystemEventV1{}))-SystemEventBytesV1]byte
	_ [LinkClaimBytesV1-int(unsafe.Sizeof(LinkClaimV1{}))]byte
	_ [int(unsafe.Sizeof(LinkClaimV1{}))-LinkClaimBytesV1]byte
)

func EncodeRelationHandleV1(slot uint32, kind RelationKindV1, generation uint32) (
	RelationHandleV1,
	error,
) {
	limit := relationKindLimitV1(kind)
	if slot >= limit || generation == 0 {
		return 0, fmt.Errorf("Actor relation handle identity is invalid")
	}
	return RelationHandleV1(uint64(generation)<<32 |
		uint64(kind)<<18 | uint64(slot+1)), nil
}

func DecodeRelationHandleV1(handle RelationHandleV1) (
	uint32,
	RelationKindV1,
	uint32,
	bool,
) {
	word := uint64(handle)
	slotPlusOne := uint32(word & 0x3ffff)
	kind := RelationKindV1((word >> 18) & 0x3)
	generation := uint32(word >> 32)
	if slotPlusOne == 0 || word&0xfff00000 != 0 || generation == 0 ||
		slotPlusOne > relationKindLimitV1(kind) {
		return 0, 0, 0, false
	}
	return slotPlusOne - 1, kind, generation, true
}

func relationKindLimitV1(kind RelationKindV1) uint32 {
	switch kind {
	case RelationKindLinkPairV1, RelationKindNodeWatchV1:
		return 32_768
	case RelationKindMonitorV1:
		return 131_072
	default:
		return 0
	}
}

func EncodeRelationControlV1(
	state RelationStateV1,
	kind RelationKindV1,
	generation uint32,
) (uint64, error) {
	if state > RelationStateRetiredV1 || relationKindLimitV1(kind) == 0 || generation == 0 {
		return 0, fmt.Errorf("Actor relation control identity is invalid")
	}
	return uint64(generation)<<32 | uint64(kind)<<4 | uint64(state), nil
}

func DecodeRelationControlV1(word uint64) (
	RelationStateV1,
	RelationKindV1,
	uint32,
	bool,
) {
	state := RelationStateV1(word & 0xf)
	kind := RelationKindV1((word >> 4) & 0xf)
	generation := uint32(word >> 32)
	if word&0x00000000ffffff00 != 0 || state > RelationStateRetiredV1 ||
		relationKindLimitV1(kind) == 0 || generation == 0 {
		return 0, 0, 0, false
	}
	return state, kind, generation, true
}

func ValidRelationTransitionV1(from, to uint64) bool {
	fromState, fromKind, fromGeneration, ok := DecodeRelationControlV1(from)
	if !ok {
		return false
	}
	toState, toKind, toGeneration, ok := DecodeRelationControlV1(to)
	if !ok || fromKind != toKind {
		return false
	}
	same := fromGeneration == toGeneration
	switch fromState {
	case RelationStateFreeV1:
		return same && toState == RelationStateReservingV1
	case RelationStateReservingV1:
		return same && (toState == RelationStateActiveV1 || toState == RelationStateClosedV1)
	case RelationStateActiveV1:
		return same && (toState == RelationStateTerminalClaimedV1 ||
			toState == RelationStateCancelingV1)
	case RelationStateTerminalClaimedV1:
		return same && toState == RelationStateTerminalReadyV1
	case RelationStateTerminalReadyV1, RelationStateCancelingV1:
		return same && toState == RelationStateClosedV1
	case RelationStateClosedV1:
		return toState == RelationStateFreeV1 && fromGeneration != ^uint32(0) &&
			toGeneration == fromGeneration+1 ||
			toState == RelationStateRetiredV1 && same && fromGeneration == ^uint32(0)
	default:
		return false
	}
}

func EncodeSystemCreditHandleV1(slot uint32, generation uint32) (
	SystemCreditHandleV1,
	error,
) {
	if slot >= SystemEventCountV1 || generation == 0 {
		return 0, fmt.Errorf("Actor system credit identity is invalid")
	}
	return SystemCreditHandleV1(uint64(generation)<<32 | uint64(slot+1)), nil
}

func DecodeSystemCreditHandleV1(handle SystemCreditHandleV1) (uint32, uint32, bool) {
	word := uint64(handle)
	slotPlusOne := uint32(word)
	generation := uint32(word >> 32)
	if slotPlusOne == 0 || slotPlusOne > SystemEventCountV1 || generation == 0 {
		return 0, 0, false
	}
	return slotPlusOne - 1, generation, true
}

func ValidateSystemEventV1(event SystemEventV1) error {
	if event.ReservedZero != 0 {
		return fmt.Errorf("Actor system event reserved field is nonzero")
	}
	if _, _, ok := DecodeSystemCreditHandleV1(event.CreditHandle); !ok {
		return fmt.Errorf("Actor system event credit handle is invalid")
	}
	_, relationKind, _, ok := DecodeRelationHandleV1(event.RelationHandle)
	if !ok {
		return fmt.Errorf("Actor system event relation handle is invalid")
	}
	kind := SystemEventKindV1(event.Kind)
	switch kind {
	case SystemEventExitV1:
		if event.Flags != SystemEventFlagTrappedV1 || relationKind != RelationKindLinkPairV1 ||
			!validLocalActorRefV1(event.SubjectRef) || event.NodeID != 0 || event.NodeEpoch != 0 ||
			!validLocalReasonV1(event.ReasonKind, event.ReasonCode) {
			return fmt.Errorf("Actor EXIT system event shape is invalid")
		}
	case SystemEventDownV1:
		if relationKind != RelationKindMonitorV1 {
			return fmt.Errorf("Actor DOWN system event relation kind is invalid")
		}
		if event.Flags == 0 {
			if !validLocalActorRefV1(event.SubjectRef) || event.NodeID != 0 || event.NodeEpoch != 0 ||
				!validLocalReasonV1(event.ReasonKind, event.ReasonCode) {
				return fmt.Errorf("Actor local DOWN system event shape is invalid")
			}
		} else if event.Flags == SystemEventFlagRemoteV1 {
			if !validRemoteActorRefV1(event.SubjectRef) || event.NodeID == 0 ||
				event.NodeEpoch == 0 || event.ReasonKind > uint32(ExitReasonRuntimeErrorV1) {
				return fmt.Errorf("Actor remote DOWN system event shape is invalid")
			}
		} else {
			return fmt.Errorf("Actor DOWN system event flags are invalid")
		}
	case SystemEventNodeDownV1:
		if event.Flags != SystemEventFlagRemoteV1 || relationKind != RelationKindNodeWatchV1 ||
			event.SubjectRef != (ActorRefV1{}) || event.NodeID == 0 || event.NodeEpoch == 0 ||
			event.ReasonKind != uint32(ExitReasonNodeDownV1) ||
			event.ReasonCode < 1 || event.ReasonCode > 8 {
			return fmt.Errorf("Actor NODE_DOWN system event shape is invalid")
		}
	case SystemEventInternalTerminalIntentV1:
		if event.Flags != SystemEventFlagInternalV1 || relationKind != RelationKindLinkPairV1 ||
			(!validLocalActorRefV1(event.SubjectRef) && !validRemoteActorRefV1(event.SubjectRef)) ||
			event.NodeID != 0 || event.NodeEpoch != 0 ||
			!validLocalReasonV1(event.ReasonKind, event.ReasonCode) {
			return fmt.Errorf("Actor internal terminal intent shape is invalid")
		}
	default:
		return fmt.Errorf("Actor system event kind is invalid")
	}
	return nil
}

func validLocalActorRefV1(ref ActorRefV1) bool {
	return ref.ActorSlot != 0 && ref.ActorSlot <= ActorStaticABIActorSlotCountV1 &&
		ref.RouteIndex == 0 && ref.Generation != 0
}

func validRemoteActorRefV1(ref ActorRefV1) bool {
	return ref.ActorSlot != 0 && ref.ActorSlot <= ActorStaticABIActorSlotCountV1 &&
		ref.RouteIndex != 0 && ref.RouteIndex <= ActorStaticABIMaxRemoteRoutesV1 &&
		ref.Generation != 0
}

func validLocalReasonV1(kind uint32, code int32) bool {
	switch ExitReasonKindV1(kind) {
	case ExitReasonNormalV1, ExitReasonCanceledV1, ExitReasonKilledV1:
		return code == 0
	case ExitReasonShutdownV1, ExitReasonErrorV1, ExitReasonNodeDownV1,
		ExitReasonProtocolErrorV1, ExitReasonRuntimeErrorV1:
		return true
	default:
		return false
	}
}
`
