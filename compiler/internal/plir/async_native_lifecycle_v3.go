package plir

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const (
	AsyncNativeLifecycleSchemaV3 = "tetra.plir.async-native-lifecycle.v3"
	asyncNativeTerminalClaimV3   = "one_authenticated_native_claim_v3"
)

// AsyncNativeLifecycleCertificateV3 proves the checked PLIR frame facts. It is
// an unselected artifact. No admission or lowering path consumes it yet.
type AsyncNativeLifecycleCertificateV3 struct {
	Schema                  string                                `json:"schema"`
	FunctionID              string                                `json:"function_id"`
	SourceCertificateDigest string                                `json:"source_certificate_digest"`
	PLIRFunctionDigest      string                                `json:"plir_function_digest"`
	CallerCallABI           AsyncNativeCallABIFactV3              `json:"caller_call_abi"`
	ConditionalLifecycle    []AsyncConditionalLifecycleFactV3     `json:"conditional_lifecycle"`
	ReleaseDescriptors      []releasecontract.ReleaseDescriptorV1 `json:"release_descriptors"`
	Suspensions             []AsyncNativeSuspensionProofV3        `json:"suspensions"`
	Digest                  string                                `json:"digest"`
}

type AsyncNativeCallABIFactV3 struct {
	FunctionID            string                    `json:"function_id"`
	FunctionContract      string                    `json:"function_contract"`
	RequiresMemoryDomain  bool                      `json:"requires_memory_domain"`
	MemoryCallABIContract string                    `json:"memory_call_abi_contract"`
	LogicalDigest         string                    `json:"logical_digest"`
	Physical              callabi.LinuxX64CallABIV3 `json:"physical"`
}

type AsyncConditionalLifecycleFactV3 struct {
	ID            string         `json:"id"`
	BindingID     string         `json:"binding_id"`
	BindingDigest string         `json:"binding_digest"`
	DescriptorID  string         `json:"descriptor_id"`
	Event         string         `json:"event"`
	OperationID   string         `json:"operation_id,omitempty"`
	BlockID       string         `json:"block_id"`
	Source        string         `json:"source"`
	GuardIDs      []string       `json:"guard_ids,omitempty"`
	ReleaseRole   ReleaseUseRole `json:"release_role,omitempty"`
}

type AsyncNativeSuspensionProofV3 struct {
	OperationID         string                          `json:"operation_id"`
	SourceAwaitNodeID   string                          `json:"source_await_node_id"`
	Source              string                          `json:"source"`
	AwaitedFunctionID   string                          `json:"awaited_function_id"`
	AwaitedCallABI      AsyncNativeCallABIFactV3        `json:"awaited_call_abi"`
	FrameLayoutDigest   string                          `json:"frame_layout_digest"`
	CleanupDigest       string                          `json:"cleanup_digest"`
	ResumeEdgeID        string                          `json:"resume_edge_id"`
	CancelEdgeID        string                          `json:"cancel_edge_id"`
	DestroyEdgeID       string                          `json:"destroy_edge_id"`
	BindingStates       []AsyncSuspensionBindingStateV3 `json:"binding_states"`
	LiveOwnedFrameFacts []AsyncLiveOwnedFrameFactV3     `json:"live_owned_frame_facts"`
	TerminalClaimants   []AsyncTerminalClaimantV3       `json:"terminal_claimants"`
}

type AsyncSuspensionBindingStateV3 struct {
	BindingID           string   `json:"binding_id"`
	BindingDigest       string   `json:"binding_digest"`
	DescriptorID        string   `json:"descriptor_id"`
	PossibleBefore      []string `json:"possible_before"`
	PossibleAfterCommit []string `json:"possible_after_commit"`
	SuspendRole         string   `json:"suspend_role"`
	GuardIDs            []string `json:"guard_ids,omitempty"`
}

type AsyncLiveOwnedFrameFactV3 struct {
	BindingID         string   `json:"binding_id"`
	BindingDigest     string   `json:"binding_digest"`
	ValueID           string   `json:"value_id"`
	DescriptorID      string   `json:"descriptor_id"`
	Role              string   `json:"role"`
	PossibleBefore    []string `json:"possible_before"`
	PossibleAfter     []string `json:"possible_after"`
	GuardIDs          []string `json:"guard_ids,omitempty"`
	TokenValueIDs     []string `json:"token_value_ids"`
	LiveStateValueIDs []string `json:"live_state_value_ids,omitempty"`
	TokenIsLiveState  bool     `json:"token_is_live_state"`
}

type AsyncTerminalClaimantV3 struct {
	ClaimID              string   `json:"claim_id"`
	Protocol             string   `json:"protocol"`
	WinnerCardinality    int      `json:"winner_cardinality"`
	CoveredOutcomes      []string `json:"covered_outcomes"`
	ExcludesFrameReaders bool     `json:"excludes_frame_readers"`
	ReleasesFrameLast    bool     `json:"releases_frame_last"`
}

func BuildAsyncNativeLifecycleCertificateV3(
	checked *semantics.CheckedProgram,
	program *Program,
	source semantics.AsyncNativeAdmissionCertificateV3,
) (AsyncNativeLifecycleCertificateV3, error) {
	if checked == nil || program == nil {
		return AsyncNativeLifecycleCertificateV3{}, fmt.Errorf(
			"async native lifecycle v3: checked program and PLIR are required",
		)
	}
	if err := semantics.ValidateAsyncNativeAdmissionCertificateV3(checked, source); err != nil {
		return AsyncNativeLifecycleCertificateV3{}, fmt.Errorf(
			"async native lifecycle v3: checked-source certificate: %w",
			err,
		)
	}
	if err := VerifyProgram(program); err != nil {
		return AsyncNativeLifecycleCertificateV3{}, fmt.Errorf(
			"async native lifecycle v3: PLIR verification: %w",
			err,
		)
	}
	fn, ok := asyncNativePLIRFunctionV3(program, source.FunctionID)
	if !ok {
		return AsyncNativeLifecycleCertificateV3{}, fmt.Errorf(
			"async native lifecycle v3: missing PLIR function %q",
			source.FunctionID,
		)
	}
	if fn.Summary == nil || !fn.Summary.Async ||
		fn.Summary.ContractDigest != source.FunctionContractDigest {
		return AsyncNativeLifecycleCertificateV3{}, fmt.Errorf(
			"async native lifecycle v3: function %q summary does not match checked source",
			source.FunctionID,
		)
	}
	descriptors, err := asyncNativeDescriptorIndexV3(program.ReleaseDescriptorPool)
	if err != nil {
		return AsyncNativeLifecycleCertificateV3{}, err
	}
	if err := asyncNativeMatchSourceDescriptorsV3(source.ReleaseDescriptors, descriptors); err != nil {
		return AsyncNativeLifecycleCertificateV3{}, err
	}
	if fn.ReleaseUnsupported != nil && fn.ReleaseUnsupported.Reason !=
		ReleaseLifecycleUnsupportedCleanupFrameReasonV1 {
		return AsyncNativeLifecycleCertificateV3{}, fmt.Errorf(
			"async native lifecycle v3: function %q retains unsupported release shape %q",
			fn.Name,
			fn.ReleaseUnsupported.Reason,
		)
	}
	checkedSig, ok := checked.FuncSigs[source.FunctionID]
	if !ok {
		return AsyncNativeLifecycleCertificateV3{}, fmt.Errorf(
			"async native lifecycle v3: missing checked signature %q",
			source.FunctionID,
		)
	}
	callerABI, err := asyncNativeCallABIFactV3(
		checked,
		source.FunctionID,
		checkedSig,
	)
	if err != nil {
		return AsyncNativeLifecycleCertificateV3{}, err
	}
	if callerABI.LogicalDigest != source.LogicalCallABIDigest ||
		callerABI.RequiresMemoryDomain != source.RequiresMemoryDomain {
		return AsyncNativeLifecycleCertificateV3{}, fmt.Errorf(
			"async native lifecycle v3: caller CallABI does not match checked source",
		)
	}

	lifecycle, descriptorIDs, err := asyncNativeLifecycleFactsV3(fn)
	if err != nil {
		return AsyncNativeLifecycleCertificateV3{}, err
	}
	for _, descriptor := range source.ReleaseDescriptors {
		descriptorIDs[descriptor.ID] = true
	}
	certificateDescriptors, err := asyncNativeDescriptorClosurePLIRV3(
		descriptors,
		descriptorIDs,
	)
	if err != nil {
		return AsyncNativeLifecycleCertificateV3{}, err
	}
	tracks, err := asyncNativeBindingTracksV3(fn, descriptors)
	if err != nil {
		return AsyncNativeLifecycleCertificateV3{}, err
	}
	suspensions, err := asyncNativeSuspensionProofsV3(
		checked,
		fn,
		source,
		tracks,
	)
	if err != nil {
		return AsyncNativeLifecycleCertificateV3{}, err
	}
	functionDigest, err := asyncNativePLIRFunctionDigestV3(fn)
	if err != nil {
		return AsyncNativeLifecycleCertificateV3{}, err
	}
	certificate := AsyncNativeLifecycleCertificateV3{
		Schema:                  AsyncNativeLifecycleSchemaV3,
		FunctionID:              fn.Name,
		SourceCertificateDigest: source.Digest,
		PLIRFunctionDigest:      functionDigest,
		CallerCallABI:           callerABI,
		ConditionalLifecycle:    lifecycle,
		ReleaseDescriptors:      certificateDescriptors,
		Suspensions:             suspensions,
	}
	certificate.Digest, err = asyncNativeLifecycleDigestV3(certificate)
	if err != nil {
		return AsyncNativeLifecycleCertificateV3{}, err
	}
	return certificate, nil
}

func ValidateAsyncNativeLifecycleCertificateV3(
	checked *semantics.CheckedProgram,
	program *Program,
	source semantics.AsyncNativeAdmissionCertificateV3,
	certificate AsyncNativeLifecycleCertificateV3,
) error {
	if certificate.Schema != AsyncNativeLifecycleSchemaV3 {
		return fmt.Errorf(
			"async native lifecycle v3: schema %q, want %q",
			certificate.Schema,
			AsyncNativeLifecycleSchemaV3,
		)
	}
	digest, err := asyncNativeLifecycleDigestV3(certificate)
	if err != nil {
		return err
	}
	if certificate.Digest != digest {
		return fmt.Errorf("async native lifecycle v3: certificate digest mismatch")
	}
	rebuilt, err := BuildAsyncNativeLifecycleCertificateV3(checked, program, source)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(certificate, rebuilt) {
		return fmt.Errorf(
			"async native lifecycle v3: certificate does not match checked PLIR",
		)
	}
	return nil
}

func asyncNativeLifecycleDigestV3(
	certificate AsyncNativeLifecycleCertificateV3,
) (string, error) {
	certificate.Digest = ""
	raw, err := json.Marshal(certificate)
	if err != nil {
		return "", fmt.Errorf("async native lifecycle v3: encode certificate: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-lifecycle:sha256:" + hex.EncodeToString(sum[:]), nil
}

func asyncNativePLIRFunctionDigestV3(fn Function) (string, error) {
	raw, err := json.Marshal(struct {
		Schema   string   `json:"schema"`
		Function Function `json:"function"`
	}{
		Schema:   "tetra.plir-function-identity.v3",
		Function: fn,
	})
	if err != nil {
		return "", fmt.Errorf("async native lifecycle v3: encode PLIR function: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "plir-function:sha256:" + hex.EncodeToString(sum[:]), nil
}

func asyncNativePLIRFunctionV3(program *Program, name string) (Function, bool) {
	for _, fn := range program.Funcs {
		if fn.Name == name {
			return fn, true
		}
	}
	return Function{}, false
}

func asyncNativeCallABIFactV3(
	checked *semantics.CheckedProgram,
	name string,
	sig semantics.FuncSig,
) (AsyncNativeCallABIFactV3, error) {
	contract, err := semantics.FunctionContractDigest(name, sig)
	if err != nil {
		return AsyncNativeCallABIFactV3{}, fmt.Errorf(
			"async native lifecycle v3: function %q contract: %w",
			name,
			err,
		)
	}
	requiresMemory := asyncNativeEffectsRequireMemoryPLIRV3(sig.Effects)
	logical, err := callabi.DeriveLogicalCallABIDigestV3(
		callabi.LogicalCallABIRequestV3{
			FunctionContractDigest: contract,
			RequiresMemDomain:      requiresMemory,
		},
	)
	if err != nil {
		return AsyncNativeCallABIFactV3{}, err
	}
	physical, err := physicalabi.DeriveLinuxX64FunctionV3WithReleaseDescriptors(
		name,
		sig,
		checked.Types,
		checked.ReleaseDescriptors,
	)
	if err != nil {
		return AsyncNativeCallABIFactV3{}, fmt.Errorf(
			"async native lifecycle v3: function %q physical CallABI: %w",
			name,
			err,
		)
	}
	if physical == nil {
		derived, deriveErr := asyncNativeDirectScalarCallABIV3(
			contract,
			sig,
			checked.Types,
			requiresMemory,
		)
		if deriveErr != nil {
			return AsyncNativeCallABIFactV3{}, fmt.Errorf(
				"async native lifecycle v3: function %q direct CallABI: %w",
				name,
				deriveErr,
			)
		}
		physical = &derived
	}
	if physical.LogicalDigest != logical ||
		physical.LogicalFunctionContractDigest != contract ||
		physical.RequiresMemDomain != requiresMemory {
		return AsyncNativeCallABIFactV3{}, fmt.Errorf(
			"async native lifecycle v3: function %q inconsistent CallABI derivation",
			name,
		)
	}
	return AsyncNativeCallABIFactV3{
		FunctionID:            name,
		FunctionContract:      contract,
		RequiresMemoryDomain:  requiresMemory,
		MemoryCallABIContract: callabi.MemoryCallABIContractDigestV3,
		LogicalDigest:         logical,
		Physical:              *physical,
	}, nil
}

func asyncNativeDirectScalarCallABIV3(
	contract string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	requiresMemory bool,
) (callabi.LinuxX64CallABIV3, error) {
	layouts := make([]callabi.LinuxX64ParamLayoutV2, len(sig.ParamTypes))
	paramSlots := 0
	inoutSlots := 0
	for index, typeName := range sig.ParamTypes {
		info := types[typeName]
		if info == nil || info.SlotCount < 0 {
			return callabi.LinuxX64CallABIV3{}, fmt.Errorf(
				"cannot resolve parameter %d type %q",
				index,
				typeName,
			)
		}
		mode := callabi.LinuxX64ParamInputV2
		layout := callabi.LinuxX64ParamLayoutV2{
			Mode:            mode,
			InputValueSlots: info.SlotCount,
		}
		if index < len(sig.ParamOwnership) && sig.ParamOwnership[index] == "inout" {
			layout.Mode = callabi.LinuxX64ParamInoutV2
			layout.InoutValueSlots = info.SlotCount
			inoutSlots += info.SlotCount
		}
		layouts[index] = layout
		paramSlots += info.SlotCount
	}
	resultSlots := sig.ReturnSlots
	errorSlots := 0
	if sig.ThrowsType != "" {
		result := types[sig.ReturnType]
		failure := types[sig.ThrowsType]
		if result == nil || failure == nil {
			return callabi.LinuxX64CallABIV3{}, fmt.Errorf(
				"cannot resolve throwing result layout",
			)
		}
		resultSlots = result.SlotCount
		errorSlots = failure.SlotCount
	}
	owners, err := callabi.NewOwnerTokenABIContractV1(nil)
	if err != nil {
		return callabi.LinuxX64CallABIV3{}, err
	}
	return callabi.DeriveLinuxX64CallABIV3(callabi.LinuxX64CallABIRequestV3{
		ParamLayouts:                  layouts,
		ParamValueSlots:               paramSlots,
		ResultValueSlots:              resultSlots,
		InoutValueSlots:               inoutSlots,
		ErrorValueSlots:               errorSlots,
		Throws:                        sig.ThrowsType != "",
		OwnerTokens:                   owners,
		RequiresMemDomain:             requiresMemory,
		LogicalFunctionContractDigest: contract,
	})
}

func asyncNativeEffectsRequireMemoryPLIRV3(effects []string) bool {
	for _, effect := range effects {
		if effect == "mem" {
			return true
		}
	}
	return false
}

func asyncNativeDescriptorIndexV3(
	pool releasecontract.ReleaseDescriptorPoolV1,
) (map[string]releasecontract.ReleaseDescriptorV1, error) {
	if err := releasecontract.ValidateReleaseDescriptorPoolV1(pool); err != nil {
		return nil, fmt.Errorf(
			"async native lifecycle v3: release descriptor pool: %w",
			err,
		)
	}
	result := make(map[string]releasecontract.ReleaseDescriptorV1, len(pool.Descriptors))
	for _, descriptor := range pool.Descriptors {
		result[descriptor.ID] = descriptor
	}
	return result, nil
}

func asyncNativeMatchSourceDescriptorsV3(
	source []releasecontract.ReleaseDescriptorV1,
	pool map[string]releasecontract.ReleaseDescriptorV1,
) error {
	for _, descriptor := range source {
		current, ok := pool[descriptor.ID]
		if !ok || !reflect.DeepEqual(
			releasecontract.CanonicalReleaseDescriptorV1(descriptor),
			releasecontract.CanonicalReleaseDescriptorV1(current),
		) {
			return fmt.Errorf(
				"async native lifecycle v3: source release descriptor %q mismatch",
				descriptor.ID,
			)
		}
	}
	return nil
}

func asyncNativeDescriptorClosurePLIRV3(
	pool map[string]releasecontract.ReleaseDescriptorV1,
	roots map[string]bool,
) ([]releasecontract.ReleaseDescriptorV1, error) {
	selected := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if id == "" || selected[id] {
			return nil
		}
		descriptor, ok := pool[id]
		if !ok {
			return fmt.Errorf(
				"async native lifecycle v3: unknown release descriptor %q",
				id,
			)
		}
		selected[id] = true
		for _, child := range descriptor.Children {
			if child.DescriptorID != "" {
				if err := visit(child.DescriptorID); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for id := range roots {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	result := make([]releasecontract.ReleaseDescriptorV1, 0, len(selected))
	for id := range selected {
		result = append(
			result,
			releasecontract.CanonicalReleaseDescriptorV1(pool[id]),
		)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func asyncNativeLifecycleFactsV3(
	fn Function,
) ([]AsyncConditionalLifecycleFactV3, map[string]bool, error) {
	bindings := make(map[string]ReleaseBindingV1, len(fn.ReleaseBindings))
	descriptorIDs := map[string]bool{}
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == "" || bindings[binding.ID].ID != "" {
			return nil, nil, fmt.Errorf(
				"async native lifecycle v3: function %q has invalid release binding IDs",
				fn.Name,
			)
		}
		bindings[binding.ID] = binding
		descriptorIDs[binding.DescriptorID] = true
	}
	facts := make([]AsyncConditionalLifecycleFactV3, 0)
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			binding, ok := bindings[use.BindingID]
			if !ok || binding.DescriptorID != use.DescriptorID {
				return nil, nil, fmt.Errorf(
					"async native lifecycle v3: operation %q has an unknown release use",
					op.ID,
				)
			}
			event := string(use.Role)
			if use.Role == ReleaseUseProduce {
				event = "birth"
			}
			facts = append(facts, AsyncConditionalLifecycleFactV3{
				ID:            fmt.Sprintf("plir-lifecycle:%04d", len(facts)),
				BindingID:     binding.ID,
				BindingDigest: binding.Digest,
				DescriptorID:  binding.DescriptorID,
				Event:         event,
				OperationID:   op.ID,
				BlockID:       op.Block,
				Source:        op.Source,
				GuardIDs:      asyncCloneStringsV3(use.GuardIDs),
				ReleaseRole:   use.Role,
			})
		}
	}
	for _, action := range fn.CleanupPlan {
		binding, ok := bindings[action.ReleaseBindingID]
		if !ok || binding.DescriptorID != action.ReleaseDescriptorID {
			return nil, nil, fmt.Errorf(
				"async native lifecycle v3: cleanup %q has an unknown release binding",
				action.Source,
			)
		}
		operationID := action.AfterOp
		if operationID == "" {
			operationID = action.Block + "@entry"
		}
		facts = append(facts, AsyncConditionalLifecycleFactV3{
			ID:            fmt.Sprintf("plir-lifecycle:%04d", len(facts)),
			BindingID:     binding.ID,
			BindingDigest: binding.Digest,
			DescriptorID:  binding.DescriptorID,
			Event:         "cleanup",
			OperationID:   operationID,
			BlockID:       action.Block,
			Source:        action.Source,
			GuardIDs:      asyncCloneStringsV3(action.GuardIDs),
		})
	}
	return facts, descriptorIDs, nil
}

type asyncNativeBindingTrackV3 struct {
	binding ReleaseBindingV1
	before  map[string]releaseStateV1
	after   map[string]releaseStateV1
}

func asyncNativeBindingTracksV3(
	fn Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (map[string]asyncNativeBindingTrackV3, error) {
	tracks := make(map[string]asyncNativeBindingTrackV3, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		before, after, err := asyncNativeBindingStatesV3(fn, binding, descriptors)
		if err != nil {
			return nil, err
		}
		tracks[binding.ID] = asyncNativeBindingTrackV3{
			binding: binding,
			before:  before,
			after:   after,
		}
	}
	return tracks, nil
}

func asyncNativeBindingStatesV3(
	fn Function,
	binding ReleaseBindingV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (map[string]releaseStateV1, map[string]releaseStateV1, error) {
	blocks, ops, err := verifyCFG(fn)
	if err != nil {
		return nil, nil, err
	}
	group := map[string]bool{binding.ID: true}
	aliases := releaseDataflowReadAliasesV1(fn, group)
	cleanup := map[string][]CleanupAction{}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID != binding.ID {
			continue
		}
		if action.Block != "" {
			key := action.AfterOp
			if key == "" {
				key = action.Block + "@entry"
			}
			cleanup[key] = append(cleanup[key], action)
			continue
		}
		for _, op := range fn.Ops {
			if (op.Kind == OpReturn || op.Kind == OpThrow) &&
				action.Source == string(op.Kind)+"@"+op.Source {
				cleanup[op.ID] = append(cleanup[op.ID], action)
			}
		}
	}
	initial := releaseUnbornV1
	if strings.HasPrefix(binding.BirthID, "entry:param:") {
		initial = releaseLiveV1
	}
	incoming := map[string]releaseStateV1{}
	for _, block := range fn.Blocks {
		if block.Entry {
			incoming[block.ID] = initial
		}
	}
	for changed := true; changed; {
		changed = false
		for _, block := range fn.Blocks {
			state := incoming[block.ID]
			if state == 0 {
				continue
			}
			state, _ = releaseDataflowOperationV1(
				fn,
				binding,
				group,
				nil,
				Operation{},
				cleanup[block.ID+"@entry"],
				state,
				false,
				descriptors,
			)
			errorState := releaseStateV1(0)
			for _, id := range block.Ops {
				before := state
				state, _ = releaseDataflowOperationV1(
					fn,
					binding,
					group,
					nil,
					ops[id],
					cleanup[id],
					state,
					false,
					descriptors,
				)
				if id == block.Ops[len(block.Ops)-1] && ops[id].Kind == OpCall {
					errorState = releaseTryErrorStateV1(
						fn,
						binding,
						group,
						ops[id],
						cleanup[id],
						before,
						descriptors,
					)
				}
			}
			for _, successor := range block.Succs {
				next := state
				if blocks[successor].Kind == "try_error" {
					next = errorState
				}
				joined := incoming[successor] | next
				if joined != incoming[successor] {
					incoming[successor] = joined
					changed = true
				}
			}
		}
	}
	beforeByOp := map[string]releaseStateV1{}
	afterByOp := map[string]releaseStateV1{}
	for _, block := range fn.Blocks {
		state := incoming[block.ID]
		if state == 0 {
			continue
		}
		state, err = releaseDataflowOperationV1(
			fn,
			binding,
			group,
			aliases,
			Operation{},
			cleanup[block.ID+"@entry"],
			state,
			true,
			descriptors,
		)
		if err != nil {
			return nil, nil, err
		}
		for _, id := range block.Ops {
			beforeByOp[id] = state
			operation := ops[id]
			if operation.AsyncSuspendPoint != nil {
				operation.CallNoUnwind = true
			}
			state, err = releaseDataflowOperationV1(
				fn,
				binding,
				group,
				aliases,
				operation,
				cleanup[id],
				state,
				true,
				descriptors,
			)
			if err != nil {
				return nil, nil, err
			}
			afterByOp[id] = state
		}
	}
	return beforeByOp, afterByOp, nil
}

func asyncNativeSuspensionProofsV3(
	checked *semantics.CheckedProgram,
	fn Function,
	source semantics.AsyncNativeAdmissionCertificateV3,
	tracks map[string]asyncNativeBindingTrackV3,
) ([]AsyncNativeSuspensionProofV3, error) {
	operations := make([]Operation, 0)
	for _, op := range fn.Ops {
		if op.AsyncSuspendPoint != nil {
			operations = append(operations, op)
		}
	}
	if len(operations) != len(source.AwaitSites) {
		return nil, fmt.Errorf(
			"async native lifecycle v3: function %q suspension count %d, want %d",
			fn.Name,
			len(operations),
			len(source.AwaitSites),
		)
	}
	bindings := append([]ReleaseBindingV1(nil), fn.ReleaseBindings...)
	sort.Slice(bindings, func(i, j int) bool { return bindings[i].ID < bindings[j].ID })
	proofs := make([]AsyncNativeSuspensionProofV3, 0, len(operations))
	for index, op := range operations {
		site := source.AwaitSites[index]
		point := op.AsyncSuspendPoint
		if op.CallTarget != site.Target || op.Source != site.CallSource {
			return nil, fmt.Errorf(
				"async native lifecycle v3: operation %q does not match source await %q",
				op.ID,
				site.NodeID,
			)
		}
		targetSig, ok := checked.FuncSigs[op.CallTarget]
		if !ok {
			return nil, fmt.Errorf(
				"async native lifecycle v3: await target %q has no checked signature",
				op.CallTarget,
			)
		}
		awaitedABI, err := asyncNativeCallABIFactV3(checked, op.CallTarget, targetSig)
		if err != nil {
			return nil, err
		}
		if awaitedABI.FunctionContract != site.TargetFunctionContract ||
			awaitedABI.LogicalDigest != site.TargetLogicalCallABIDigest ||
			awaitedABI.RequiresMemoryDomain != site.TargetRequiresMemoryDomain {
			return nil, fmt.Errorf(
				"async native lifecycle v3: operation %q awaited CallABI mismatch",
				op.ID,
			)
		}
		if err := asyncNativeVerifyOperationCallABIV3(op, awaitedABI); err != nil {
			return nil, err
		}
		states := make([]AsyncSuspensionBindingStateV3, 0, len(bindings))
		for _, binding := range bindings {
			track := tracks[binding.ID]
			role, guards := asyncNativeSuspendBindingRoleV3(op, binding.ID)
			states = append(states, AsyncSuspensionBindingStateV3{
				BindingID:           binding.ID,
				BindingDigest:       binding.Digest,
				DescriptorID:        binding.DescriptorID,
				PossibleBefore:      asyncNativeStateNamesV3(track.before[op.ID]),
				PossibleAfterCommit: asyncNativeStateNamesV3(track.after[op.ID]),
				SuspendRole:         role,
				GuardIDs:            guards,
			})
		}
		frameFacts, err := asyncNativeLiveFrameFactsV3(op, bindings, tracks)
		if err != nil {
			return nil, err
		}
		proofs = append(proofs, AsyncNativeSuspensionProofV3{
			OperationID:         op.ID,
			SourceAwaitNodeID:   site.NodeID,
			Source:              op.Source,
			AwaitedFunctionID:   op.CallTarget,
			AwaitedCallABI:      awaitedABI,
			FrameLayoutDigest:   point.FrameLayoutDigest,
			CleanupDigest:       point.CleanupDigest,
			ResumeEdgeID:        point.ResumeEdgeID,
			CancelEdgeID:        point.CancelEdgeID,
			DestroyEdgeID:       point.DestroyEdgeID,
			BindingStates:       states,
			LiveOwnedFrameFacts: frameFacts,
			TerminalClaimants: []AsyncTerminalClaimantV3{{
				ClaimID:           op.ID + ":terminal-claim",
				Protocol:          asyncNativeTerminalClaimV3,
				WinnerCardinality: 1,
				CoveredOutcomes: []string{
					"resume",
					"completion",
					"failure",
					"cancellation",
					"destroy",
				},
				ExcludesFrameReaders: true,
				ReleasesFrameLast:    true,
			}},
		})
	}
	return proofs, nil
}

func asyncNativeVerifyOperationCallABIV3(
	op Operation,
	fact AsyncNativeCallABIFactV3,
) error {
	if fact.RequiresMemoryDomain {
		if !op.RequiresMemDomain ||
			op.MemoryCallABIContract != fact.MemoryCallABIContract ||
			op.CallContractDigest != fact.FunctionContract ||
			op.LogicalCallABIDigest != fact.LogicalDigest {
			return fmt.Errorf(
				"async native lifecycle v3: operation %q has incomplete CallABI facts",
				op.ID,
			)
		}
		return nil
	}
	if op.RequiresMemDomain || op.MemoryCallABIContract != "" ||
		op.CallContractDigest != "" || op.LogicalCallABIDigest != "" {
		return fmt.Errorf(
			"async native lifecycle v3: operation %q has partial scalar CallABI facts",
			op.ID,
		)
	}
	return nil
}

func asyncNativeSuspendBindingRoleV3(
	op Operation,
	bindingID string,
) (string, []string) {
	role := "inactive"
	guards := []string(nil)
	for _, use := range op.ReleaseUses {
		if use.BindingID != bindingID {
			continue
		}
		guards = append(guards, use.GuardIDs...)
		switch use.Role {
		case ReleaseUseProduce:
			role = AsyncFrameBindingAdoptV1
		case ReleaseUseConsume, ReleaseUseTransfer:
			role = AsyncFrameBindingTransferV1
		default:
			role = string(use.Role)
		}
	}
	sort.Strings(guards)
	guards = asyncUniqueStringsV3(guards)
	return role, guards
}

func asyncNativeLiveFrameFactsV3(
	op Operation,
	bindings []ReleaseBindingV1,
	tracks map[string]asyncNativeBindingTrackV3,
) ([]AsyncLiveOwnedFrameFactV3, error) {
	point := op.AsyncSuspendPoint
	if point == nil {
		return nil, fmt.Errorf(
			"async native lifecycle v3: operation %q has no suspend point",
			op.ID,
		)
	}
	frameByID := make(map[string]AsyncFrameReleaseBindingV1, len(point.ReleaseBindings))
	for _, frame := range point.ReleaseBindings {
		if frame.BindingID == "" || frameByID[frame.BindingID].BindingID != "" {
			return nil, fmt.Errorf(
				"async native lifecycle v3: operation %q has duplicate frame bindings",
				op.ID,
			)
		}
		frameByID[frame.BindingID] = frame
	}
	result := make([]AsyncLiveOwnedFrameFactV3, 0)
	for _, binding := range bindings {
		track := tracks[binding.ID]
		before := track.before[op.ID]
		after := track.after[op.ID]
		role, guards := asyncNativeSuspendBindingRoleV3(op, binding.ID)
		needed := before&releaseLiveV1 != 0 || role == AsyncFrameBindingAdoptV1 ||
			role == AsyncFrameBindingTransferV1
		if !needed {
			continue
		}
		frame, ok := frameByID[binding.ID]
		if !ok {
			return nil, fmt.Errorf(
				"async native lifecycle v3: operation %q omits live frame binding %q",
				op.ID,
				binding.ID,
			)
		}
		if role == "inactive" {
			role = AsyncFrameBindingCaptureV1
		}
		if frame.Role != role || frame.ValueID != binding.ValueID ||
			frame.DescriptorID != binding.DescriptorID {
			return nil, fmt.Errorf(
				"async native lifecycle v3: operation %q substituted frame binding %q",
				op.ID,
				binding.ID,
			)
		}
		result = append(result, AsyncLiveOwnedFrameFactV3{
			BindingID:         binding.ID,
			BindingDigest:     binding.Digest,
			ValueID:           binding.ValueID,
			DescriptorID:      binding.DescriptorID,
			Role:              role,
			PossibleBefore:    asyncNativeStateNamesV3(before),
			PossibleAfter:     asyncNativeStateNamesV3(after),
			GuardIDs:          guards,
			TokenValueIDs:     asyncCloneStringsV3(frame.TokenValueIDs),
			LiveStateValueIDs: asyncCloneStringsV3(frame.LiveStateValueIDs),
			TokenIsLiveState:  frame.TokenIsLiveState,
		})
	}
	return result, nil
}

func asyncNativeStateNamesV3(state releaseStateV1) []string {
	result := make([]string, 0, 3)
	if state&releaseUnbornV1 != 0 {
		result = append(result, "unborn")
	}
	if state&releaseLiveV1 != 0 {
		result = append(result, "live")
	}
	if state&releaseReleasedV1 != 0 {
		result = append(result, "released")
	}
	return result
}

func asyncCloneStringsV3(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	return append([]string(nil), values...)
}

func asyncUniqueStringsV3(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := values[:1]
	for _, value := range values[1:] {
		if value != out[len(out)-1] {
			out = append(out, value)
		}
	}
	return out
}
