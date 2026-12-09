package buildruntime

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/buildruntime/execkernel"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/buildruntime/trustedunits"
	"tetra_language/compiler/runtime/runtimeabi"
)

func actorNativeSiteFromRelocV3(
	loc NativeOriginLocationV3,
	relocation tobj.Reloc,
	object *tobj.Object,
	index *actorNativeSymbolIndexV3,
) (NativeOriginSiteV3, error) {
	kind := actorNativePatchForRelocV3(relocation.Kind)
	instruction, template, err := actorNativeTemplateV3(object.Code, relocation.At, kind)
	if err != nil {
		return NativeOriginSiteV3{}, err
	}
	site := NativeOriginSiteV3{
		Source:              loc,
		InstructionOffset:   instruction,
		PatchOffset:         relocation.At,
		PatchKind:           kind,
		InstructionTemplate: template,
	}
	target, found := index.symbols[relocation.Name]
	if !found {
		return NativeOriginSiteV3{}, fmt.Errorf("Actor native v3: exact target%q absent", relocation.Name)
	}
	site.Target = target.location
	site.TargetSymbol = target.symbol.Name
	site.TargetAddend = relocation.Addend
	switch relocation.Kind {
	case tobj.RelocDataDisp32:
		if target.symbol.Section != tobj.SymbolSectionDataV1 {
			return NativeOriginSiteV3{}, fmt.Errorf("Actor native v3: source Data target changed section")
		}
		site.TargetKind = NativeOriginTargetDataSymbolV3
	case tobj.RelocCallRel32, tobj.RelocFuncAddrDisp32:
		if target.symbol.Section != tobj.SymbolSectionCodeV1 {
			return NativeOriginSiteV3{}, fmt.Errorf("Actor native v3: source Code target changed section")
		}
		site.TargetKind = NativeOriginTargetCodeSymbolV3
		if relocation.Kind == tobj.RelocCallRel32 &&
			(!target.symbol.HasSignature || relocation.Addend != 0) {
			return NativeOriginSiteV3{}, fmt.Errorf("Actor native v3: CALL target ABI/addend absent")
		}
		if relocation.Kind == tobj.RelocFuncAddrDisp32 && relocation.Addend == 0 &&
			target.symbol.Offset >= 4 {
			if callee, present := index.calls[actorNativeCallKeyV3{
				target.location,
				target.symbol.Offset - 4,
			}]; present {
				site.TargetKind = NativeOriginTargetSourceContinuationV3
				site.TargetSymbol = ""
				site.ContinuationCallOffset = target.symbol.Offset - 4
				site.Callee = callee.location
				site.CalleeSymbol = callee.symbol.Name
			}
		}
	default:
		return NativeOriginSiteV3{}, fmt.Errorf("Actor native v3: native relocation kind is not closed")
	}
	return site, nil
}

func actorNativeEntryCalleeIdentityV3(entry uint32) (NativeOriginLocationV3, string, error) {
	switch entry {
	case NativeOriginEntryEnterV3:
		return NativeOriginLocationV3{
			NativeOriginLocationTrustedV3,
			3,
		}, "__rtm_lifecycle_coordinator_entry_v1", nil
	case NativeOriginEntryBridgeV3:
		return NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeRuntimeOwnerObjectV3,
		}, trustedunits.ActorRuntimeEntryBridgeSymbolV3, nil
	case NativeOriginEntryCaptureV3:
		return NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeRetainedMainObjectV3,
		}, execkernel.ActorRetainedMainCaptureSymbolV2, nil
	case NativeOriginEntryChildrenV3:
		return NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeChildrenCoordinatorObjectV3,
		}, ActorChildrenInitializeNativeSymbolV3, nil
	case NativeOriginEntryBindV3:
		return NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeRetainedMainObjectV3,
		}, execkernel.ActorRetainedMainBindChildrenSymbolV2, nil
	default:
		return NativeOriginLocationV3{}, "", fmt.Errorf(
			"Actor native v3: actual-entry callee enum is not closed",
		)
	}
}

func actorNativeAddEntryGateV3(
	sites *[]NativeOriginSiteV3,
	loc NativeOriginLocationV3,
	object *tobj.Object,
	instruction, field, kind, entry uint32,
	index *actorNativeSymbolIndexV3,
) error {
	at, template, err := actorNativeTemplateV3(object.Code, field, kind)
	if err != nil {
		return err
	}
	if instruction != at {
		return fmt.Errorf("Actor native v3: recorded gate instruction changed")
	}
	calleeLocation, calleeName, err := actorNativeEntryCalleeIdentityV3(entry)
	if err != nil {
		return err
	}
	callee, found := index.symbols[calleeName]
	if !found || callee.location != calleeLocation ||
		callee.symbol.Section != tobj.SymbolSectionCodeV1 ||
		!callee.symbol.HasSignature {
		return fmt.Errorf(
			"Actor native v3: actual-entry callee is absent from authentic source: %s",
			calleeName,
		)
	}
	*sites = append(
		*sites,
		NativeOriginSiteV3{
			Source:              loc,
			InstructionOffset:   at,
			PatchOffset:         field,
			PatchKind:           kind,
			InstructionTemplate: template,
			TargetKind:          NativeOriginTargetEntryContinuationV3,
			EntryContinuation:   entry,
			Callee:              calleeLocation,
			CalleeSymbol:        calleeName,
		},
	)
	return nil
}

func actorNativeAddSymbolGateV3(
	sites *[]NativeOriginSiteV3,
	loc NativeOriginLocationV3,
	object *tobj.Object,
	instruction, field, kind uint32,
	index *actorNativeSymbolIndexV3,
	name string,
	addend uint32,
) error {
	at, template, err := actorNativeTemplateV3(object.Code, field, kind)
	if err != nil {
		return err
	}
	target, found := index.symbols[name]
	if at != instruction || !found || target.symbol.Section != tobj.SymbolSectionCodeV1 ||
		addend != 0 {
		return fmt.Errorf("Actor native v3: recorded callee gate changed")
	}
	*sites = append(
		*sites,
		NativeOriginSiteV3{
			Source:              loc,
			InstructionOffset:   at,
			PatchOffset:         field,
			PatchKind:           kind,
			InstructionTemplate: template,
			TargetKind:          NativeOriginTargetCodeSymbolV3,
			Target:              target.location,
			TargetSymbol:        name,
			TargetAddend:        addend,
		},
	)
	return nil
}

func actorNativeAddDataSymbolGateV3(
	sites *[]NativeOriginSiteV3,
	loc NativeOriginLocationV3,
	object *tobj.Object,
	field uint32,
	index *actorNativeSymbolIndexV3,
	name string,
	targetLocation NativeOriginLocationV3,
) error {
	at, template, err := actorNativeTemplateV3(object.Code, field, NativeOriginPatchMovAbs64V3)
	if err != nil {
		return err
	}
	target, found := index.symbols[name]
	if !found || target.location != targetLocation ||
		target.symbol.Section != tobj.SymbolSectionDataV1 ||
		target.symbol.Offset != 0 {
		return fmt.Errorf("Actor native v3: source-owned native Data gate target changed")
	}
	*sites = append(
		*sites,
		NativeOriginSiteV3{
			Source:              loc,
			InstructionOffset:   at,
			PatchOffset:         field,
			PatchKind:           NativeOriginPatchMovAbs64V3,
			InstructionTemplate: template,
			TargetKind:          NativeOriginTargetDataSymbolV3,
			Target:              target.location,
			TargetSymbol:        name,
		},
	)
	return nil
}

func actorNativeAddAttachedKernelGlobalGateV3(
	sites *[]NativeOriginSiteV3,
	object *tobj.Object,
	field uint32,
	index *actorNativeSymbolIndexV3,
) error {
	at, template, err := actorNativeTemplateV3(object.Code, field, NativeOriginPatchMovAbs64V3)
	if err != nil {
		return err
	}
	const name = "__tetra_kernel_runtime_global_v1"
	target, found := index.symbols[name]
	if !found ||
		target.location != (NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeKernelCoreObjectV3,
		}) ||
		target.symbol.Section != tobj.SymbolSectionDataV1 ||
		target.symbol.Offset != 0 {
		return fmt.Errorf("Actor native v3: attached getter KernelGlobal native Data origin changed")
	}
	*sites = append(
		*sites,
		NativeOriginSiteV3{
			Source:              NativeOriginLocationV3{NativeOriginLocationTrustedV3, 3},
			InstructionOffset:   at,
			PatchOffset:         field,
			PatchKind:           NativeOriginPatchMovAbs64V3,
			InstructionTemplate: template,
			TargetKind:          NativeOriginTargetDataSymbolV3,
			Target:              target.location,
			TargetSymbol:        name,
		},
	)
	return nil
}

func actorNativeAddContinuationGateV3(
	sites *[]NativeOriginSiteV3,
	loc NativeOriginLocationV3,
	object *tobj.Object,
	instruction, field, kind uint32,
	target NativeOriginLocationV3,
	callField uint32,
	index *actorNativeSymbolIndexV3,
	calleeName string,
) error {
	at, template, err := actorNativeTemplateV3(object.Code, field, kind)
	if err != nil {
		return err
	}
	callee, found := index.calls[actorNativeCallKeyV3{target, callField}]
	if at != instruction || !found || callee.symbol.Name != calleeName {
		return fmt.Errorf("Actor native v3: recorded continuation gate changed")
	}
	*sites = append(
		*sites,
		NativeOriginSiteV3{
			Source:                 loc,
			InstructionOffset:      at,
			PatchOffset:            field,
			PatchKind:              kind,
			InstructionTemplate:    template,
			TargetKind:             NativeOriginTargetSourceContinuationV3,
			Target:                 target,
			ContinuationCallOffset: callField,
			Callee:                 callee.location,
			CalleeSymbol:           callee.symbol.Name,
		},
	)
	return nil
}

type actorNativeDeadlineCallV3 struct {
	immediate, field uint32
	name             string
}

func actorNativeDeadlineCallsV3(
	row execkernel.ActorDeadlineSourceEntrySiteV3,
) []actorNativeDeadlineCallV3 {
	return []actorNativeDeadlineCallV3{
		{
			row.ExpectedMemoryCreateImmediate,
			row.MemoryCreateCallDisplacement,
			memrt.ActorChildNativeCreateSymbolV2,
		},
		{
			row.ExpectedFDVerifyImmediate,
			row.FDVerifyCallDisplacement,
			"__tetra_actor_reactor_fd_owned_verify_candidate_v3",
		},
		{
			row.ExpectedFDCapabilityGetterImmediate,
			row.FDCapabilityGetterCallDisplacement,
			"__tetra_actor_reactor_fd_capability_table_get_candidate_v3",
		},
		{
			row.ExpectedFDRegistrationGetterImmediate,
			row.FDRegistrationGetterCallDisplacement,
			"__tetra_actor_reactor_fd_registration_table_get_candidate_v3",
		},
		{
			row.ExpectedFDVerifyRecheckImmediate,
			row.FDVerifyRecheckCallDisplacement,
			"__tetra_actor_reactor_fd_owned_verify_candidate_v3",
		},
		{
			row.ExpectedMemoryMarkImmediate,
			row.MemoryMarkCallDisplacement,
			memrt.ActorChildNativeMarkSymbolV2,
		},
	}
}

func actorNativeDeadlineGatesV3(
	sites *[]NativeOriginSiteV3,
	deadline *execkernel.ActorDeadlineSourceNativeCandidateV3,
	objects []*tobj.Object,
	index *actorNativeSymbolIndexV3,
) error {
	rows := deadline.EntrySitesV3()
	if len(rows) != 3 {
		return fmt.Errorf("Actor native v3: exact deadline source gates absent")
	}
	returns := []string{
		"__rtm_actor_source_create_return_06_v3",
		"__rtm_actor_source_prepare_return_06_v3",
		"__rtm_actor_source_initialize_return_06_v3",
	}
	loc := NativeOriginLocationV3{2, actorNativeChild06ObjectV3}
	object := objects[actorNativeChild06ObjectV3]
	for i, row := range rows {
		ret, found := index.symbols[returns[i]]
		if !found ||
			ret.location != (NativeOriginLocationV3{2, actorNativeChildrenCoordinatorObjectV3}) ||
			ret.symbol.Offset < 4 {
			return fmt.Errorf("Actor native v3: exact deadline coordinator CALL absent")
		}
		if err := actorNativeAddContinuationGateV3(
			sites,
			loc,
			object,
			row.ExpectedContinuationImmediate-2,
			row.ExpectedContinuationImmediate,
			NativeOriginPatchMovAbs64V3,
			ret.location,
			ret.symbol.Offset-4,
			index,
			row.EntrySymbol,
		); err != nil {
			return err
		}
		for _, call := range actorNativeDeadlineCallsV3(row) {
			if call.immediate == 0 && call.field == 0 {
				continue
			}
			if call.immediate == 0 || call.field == 0 {
				return fmt.Errorf("Actor native v3: partial deadline callee gate")
			}
			if err := actorNativeAddSymbolGateV3(
				sites,
				loc,
				object,
				call.immediate-2,
				call.immediate,
				NativeOriginPatchMovAbs64V3,
				index,
				call.name,
				0,
			); err != nil {
				return err
			}
			if err := actorNativeAddSymbolGateV3(
				sites,
				loc,
				object,
				call.field-1,
				call.field,
				NativeOriginPatchCallRel32V3,
				index,
				call.name,
				0,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// The reactor constructor records every incoming continuation and lower-owner
// target. These fields remain zero until the private successor transform binds
// the exact source CALLs. Ordinary BSS LEAs remain ordinary placement edges.
func actorNativeReactorGatesV3(
	sites *[]NativeOriginSiteV3,
	objects []*tobj.Object,
	index *actorNativeSymbolIndexV3,
) error {
	view, err := execkernel.ActorReactorFDOwnerNativeCandidateSitesV3()
	if err != nil {
		return err
	}
	loc := NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeReactorObjectV3}
	object := objects[actorNativeReactorObjectV3]
	for _, gate := range []struct {
		field            int
		returned, callee string
	}{
		{
			view.StartContinuationImmediateAt,
			"__rtm_actor_reactor_start_return_v3",
			execkernel.ActorReactorFDOwnerStartSymbolV3,
		},
		{
			view.BindChildrenContinuationImmediateAt,
			"__rtm_actor_reactor_bind_children_return_v3",
			execkernel.ActorReactorFDOwnerBindChildrenSymbolV3,
		},
		{
			view.StartupDrainContinuationImmediateAt,
			"__rtm_actor_reactor_startup_drain_return_v3",
			execkernel.ActorReactorStartupDrainSymbolV3,
		},
		{
			view.StartupJoinContinuationImmediateAt,
			"__rtm_actor_reactor_startup_join_return_v3",
			execkernel.ActorReactorStartupJoinSymbolV3,
		},
	} {
		field, err := actorNativeRecordedOffsetV3(gate.field, 2)
		if err != nil {
			return err
		}
		returned, found := index.symbols[gate.returned]
		if !found ||
			returned.location != (NativeOriginLocationV3{
				NativeOriginLocationOrdinaryV3,
				actorNativeChildrenCoordinatorObjectV3,
			}) ||
			returned.symbol.Offset < 4 {
			return fmt.Errorf("Actor native v3: exact reactor coordinator continuation absent")
		}
		if err := actorNativeAddContinuationGateV3(
			sites,
			loc,
			object,
			field-2,
			field,
			NativeOriginPatchMovAbs64V3,
			returned.location,
			returned.symbol.Offset-4,
			index,
			gate.callee,
		); err != nil {
			return err
		}
	}
	if len(view.MemoryCalls) != len(view.MemoryTargetImmediateAt) ||
		len(view.OwnerCalls) != len(view.OwnerTargetImmediateAt) {
		return fmt.Errorf("Actor native v3: reactor lower-owner gate inventory differs")
	}
	for group, edges := range [][]execkernel.ActorReactorNativeCallSiteV3{
		view.MemoryCalls,
		view.OwnerCalls,
	} {
		fields := view.MemoryTargetImmediateAt
		if group == 1 {
			fields = view.OwnerTargetImmediateAt
		}
		for i, edge := range edges {
			if edge.ExpectedTargetImmediateAt != fields[i] {
				return fmt.Errorf("Actor native v3: reactor lower-owner site order differs")
			}
			field, err := actorNativeRecordedOffsetV3(edge.ExpectedTargetImmediateAt, 2)
			if err != nil {
				return err
			}
			call, err := actorNativeRecordedOffsetV3(edge.CallDisplacementAt, 1)
			if err != nil {
				return err
			}
			callee, found := index.calls[actorNativeCallKeyV3{loc, call}]
			returned, present := index.symbols[edge.ReturnSymbol]
			if !found || callee.symbol.Name != edge.TargetSymbol || !callee.symbol.HasSignature ||
				callee.symbol.ParamSlots != 0 ||
				callee.symbol.ReturnSlots != 1 ||
				!present ||
				returned.location != loc ||
				returned.symbol.HasSignature ||
				returned.symbol.Offset != call+4 {
				return fmt.Errorf("Actor native v3: reactor lower-owner exact E8/return/ABI differs")
			}
			if err := actorNativeAddSymbolGateV3(
				sites,
				loc,
				object,
				field-2,
				field,
				NativeOriginPatchMovAbs64V3,
				index,
				edge.TargetSymbol,
				0,
			); err != nil {
				return err
			}
		}
	}
	for _, group := range []struct {
		immediates, leas []int
		name             string
		target           NativeOriginLocationV3
	}{
		{
			view.MainGlobalTargetImmediateAt,
			view.MainGlobalLEADisplacementAt,
			"__tetra_kernel_runtime_global_v1",
			NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeKernelCoreObjectV3},
		},
		{
			view.MainWitnessTargetImmediateAt,
			view.MainWitnessLEADisplacementAt,
			"__rtm_actor_lifecycle_enter_witness_v3",
			NativeOriginLocationV3{NativeOriginLocationTrustedV3, 3},
		},
	} {
		if len(group.immediates) == 0 || len(group.immediates) != len(group.leas) {
			return fmt.Errorf("Actor native v3: attached reactor Data gate pair absent")
		}
		for i, raw := range group.immediates {
			field, err := actorNativeRecordedOffsetV3(raw, 2)
			if err != nil {
				return err
			}
			lea, err := actorNativeRecordedOffsetV3(group.leas[i], 3)
			if err != nil {
				return err
			}
			matches := 0
			for _, site := range *sites {
				if site.Source == loc && site.PatchOffset == lea &&
					site.PatchKind == NativeOriginPatchLEARIPRel32V3 &&
					site.TargetKind == NativeOriginTargetDataSymbolV3 &&
					site.Target == group.target &&
					site.TargetSymbol == group.name &&
					site.TargetAddend == 0 {
					matches++
				}
			}
			if matches != 1 {
				return fmt.Errorf("Actor native v3: attached reactor named Data LEA differs")
			}
			if err := actorNativeAddDataSymbolGateV3(
				sites,
				loc,
				object,
				field,
				index,
				group.name,
				group.target,
			); err != nil {
				return err
			}
		}
	}
	for _, raw := range view.OwnedBSSLEADisplacementAt {
		field, err := actorNativeRecordedOffsetV3(raw, 3)
		if err != nil {
			return err
		}
		if _, _, err := actorNativeTemplateV3(
			object.Code,
			field,
			NativeOriginPatchLEARIPRel32V3,
		); err != nil {
			return err
		}
		count := 0
		for _, relocation := range object.Relocs {
			if relocation.Kind == tobj.RelocBSSDisp32 && relocation.At == field && relocation.Name == "" &&
				relocation.Addend == 0 {
				count++
			}
		}
		if count != 1 {
			return fmt.Errorf("Actor native v3: reactor own-BSS placement edge differs")
		}
	}
	if len(view.OwnedBSSLEADisplacementAt) == 0 {
		return fmt.Errorf("Actor native v3: reactor owned image placement absent")
	}
	return nil
}

func actorNativeDeadlineOwnerGatesV3(
	sites *[]NativeOriginSiteV3,
	owner *execkernel.ActorDeadlineInternalOwnerNativeCandidateV2,
	witness *trustedunits.ActorLifecycleWitnessNativeCandidateV3,
	units []trustedunits.RuntimeTrustedUnitV1,
	objects []*tobj.Object,
	index *actorNativeSymbolIndexV3,
) error {
	rows := owner.EntrySitesV2()
	if len(rows) != 7 {
		return fmt.Errorf("Actor native v3: private Deadline owner entry set absent")
	}
	loc := NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeDeadlineOwnerObjectV3}
	object := objects[actorNativeDeadlineOwnerObjectV3]
	witnessCalls := 0
	for i, row := range rows {
		returned, found := index.symbols[row.IncomingReturnSymbol]
		caller := NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeReactorObjectV3}
		if i == 6 {
			caller = NativeOriginLocationV3{NativeOriginLocationTrustedV3, 1}
		}
		if !found || returned.location != caller || returned.symbol.HasSignature ||
			returned.symbol.Offset < 4 {
			return fmt.Errorf("Actor native v3: private Deadline owner actual incoming CALL absent")
		}
		if err := actorNativeAddContinuationGateV3(
			sites,
			loc,
			object,
			row.ExpectedContinuationImmediate-2,
			row.ExpectedContinuationImmediate,
			NativeOriginPatchMovAbs64V3,
			caller,
			returned.symbol.Offset-4,
			index,
			row.EntrySymbol,
		); err != nil {
			return err
		}
		if i == 0 {
			if row.FrameDelta != 104 || row.GetterFrameDelta != 184 ||
				row.ExpectedReactorStartContinuationImmediate == 0 ||
				row.ExpectedEntryChildrenContinuationImmediate == 0 {
				return fmt.Errorf("Actor native v3: private Deadline owner actual entry stack chain changed")
			}
			start, found := index.symbols["__rtm_actor_reactor_start_return_v3"]
			if !found ||
				start.location != (NativeOriginLocationV3{
					NativeOriginLocationOrdinaryV3,
					actorNativeChildrenCoordinatorObjectV3,
				}) ||
				start.symbol.Offset < 4 {
				return fmt.Errorf("Actor native v3: private Deadline owner reactor start origin absent")
			}
			field := row.ExpectedReactorStartContinuationImmediate
			if err := actorNativeAddContinuationGateV3(
				sites,
				loc,
				object,
				field-2,
				field,
				NativeOriginPatchMovAbs64V3,
				start.location,
				start.symbol.Offset-4,
				index,
				execkernel.ActorReactorFDOwnerStartSymbolV3,
			); err != nil {
				return err
			}
			field = row.ExpectedEntryChildrenContinuationImmediate
			if err := actorNativeAddEntryGateV3(
				sites,
				loc,
				object,
				field-2,
				field,
				NativeOriginPatchMovAbs64V3,
				NativeOriginEntryChildrenV3,
				index,
			); err != nil {
				return err
			}
		} else if row.FrameDelta != 0 ||
			row.GetterFrameDelta != 0 ||
			row.ExpectedReactorStartContinuationImmediate != 0 ||
			row.ExpectedEntryChildrenContinuationImmediate != 0 {
			return fmt.Errorf("Actor native v3: private Deadline owner undeclared entry stack gate")
		}
		for _, call := range row.Calls {
			if err := actorNativeAddSymbolGateV3(
				sites,
				loc,
				object,
				call.ExpectedTargetImmediate-2,
				call.ExpectedTargetImmediate,
				NativeOriginPatchMovAbs64V3,
				index,
				call.TargetSymbol,
				0,
			); err != nil {
				return err
			}
			if err := actorNativeAddSymbolGateV3(
				sites,
				loc,
				object,
				call.CallDisplacement-1,
				call.CallDisplacement,
				NativeOriginPatchCallRel32V3,
				index,
				call.TargetSymbol,
				0,
			); err != nil {
				return err
			}
			if call.TargetSymbol == trustedunits.ActorLifecycleDeadlineOwnerWitnessGetterSymbolV3 {
				if i != 0 {
					return fmt.Errorf("Actor native v3: private Deadline live witness caller changed")
				}
				field, err := witness.DeadlineOwnerGetterContinuationImmediateOffsetV3()
				if err != nil {
					return err
				}
				if err := actorNativeAddContinuationGateV3(
					sites,
					NativeOriginLocationV3{NativeOriginLocationTrustedV3, 3},
					units[3].Object,
					field-2,
					field,
					NativeOriginPatchMovAbs64V3,
					loc,
					call.CallDisplacement,
					index,
					call.TargetSymbol,
				); err != nil {
					return err
				}
				witnessCalls++
			}
		}
	}
	if witnessCalls != 1 {
		return fmt.Errorf("Actor native v3: private Deadline live witness184 CALL absent")
	}
	return nil
}

func actorNativeImageResourceGatesV3(
	sites *[]NativeOriginSiteV3,
	source *ActorTaskMemoryRuntimeImageResourceSourceV3,
	objects []*tobj.Object,
	index *actorNativeSymbolIndexV3,
) error {
	rows, err := source.EntrySitesV3()
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return fmt.Errorf("Actor native v3: exact static image getter source absent")
	}
	returned, found := index.symbols[ActorRuntimeImageResourceMemoryReturnSymbolV3]
	caller := NativeOriginLocationV3{NativeOriginLocationTrustedV3, 1}
	if !found || returned.location != caller || returned.symbol.HasSignature ||
		returned.symbol.Offset < 4 {
		return fmt.Errorf("Actor native v3: actual Memory static image getter CALL absent")
	}
	field := rows[0].ExpectedContinuationImmediateOffset
	loc := NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeImageResourceObjectV3}
	return actorNativeAddContinuationGateV3(
		sites,
		loc,
		objects[actorNativeImageResourceObjectV3],
		field-2,
		field,
		NativeOriginPatchMovAbs64V3,
		caller,
		returned.symbol.Offset-4,
		index,
		ActorRuntimeImageResourceGetterSymbolV3,
	)
}

func actorNativeRecordedOffsetV3(raw int, prefix uint32) (uint32, error) {
	if raw < 0 || uint64(raw) > math.MaxUint32 || uint64(raw) < uint64(prefix) {
		return 0, fmt.Errorf("Actor native v3: constructor-recorded offset exceeds field bounds")
	}
	return uint32(raw), nil
}

// Validation is separate from table construction. It verifies the concrete
// zero instructions, ownership, extents, target ABI and all disjoint fields.
// Its inputs stay private; an exported descriptor copy cannot enter this path.
func actorNativeSortValidateSitesV3(
	sites []NativeOriginSiteV3,
	units []trustedunits.RuntimeTrustedUnitV1,
	objects []*tobj.Object,
) error {
	sort.Slice(sites, func(a, b int) bool {
		left, right := sites[a], sites[b]
		if left.Source.Kind != right.Source.Kind {
			return left.Source.Kind < right.Source.Kind
		}
		if left.Source.Index != right.Source.Index {
			return left.Source.Index < right.Source.Index
		}
		return left.PatchOffset < right.PatchOffset
	})
	get := func(loc NativeOriginLocationV3) (*tobj.Object, error) {
		switch loc.Kind {
		case 1:
			if (loc.Index != 1 && loc.Index != 3) || int(loc.Index) >= len(units) {
				return nil, fmt.Errorf("Actor native v3: trusted native location outside exact pair")
			}
			return units[loc.Index].Object, nil
		case 2:
			if int(loc.Index) >= len(objects) {
				return nil, fmt.Errorf("Actor native v3: ordinary native location outside fixed inventory")
			}
			return objects[loc.Index], nil
		default:
			return nil, fmt.Errorf("Actor native v3: unknown native location kind")
		}
	}
	zero := NativeOriginLocationV3{}
	for i, site := range sites {
		source, err := get(site.Source)
		if err != nil {
			return err
		}
		at, template, err := actorNativeTemplateV3(source.Code, site.PatchOffset, site.PatchKind)
		if err != nil {
			return err
		}
		if site.InstructionOffset != at || !bytes.Equal(template, site.InstructionTemplate) {
			return fmt.Errorf("Actor native v3: exact constructor instruction template changed")
		}
		width := uint64(4)
		if site.PatchKind == NativeOriginPatchMovAbs64V3 {
			width = 8
		}
		if i > 0 && site.Source == sites[i-1].Source {
			previousWidth := uint64(4)
			if sites[i-1].PatchKind == NativeOriginPatchMovAbs64V3 {
				previousWidth = 8
			}
			if uint64(site.PatchOffset) < uint64(sites[i-1].PatchOffset)+previousWidth {
				return fmt.Errorf("Actor native v3: duplicate/overlapping native-origin field")
			}
		}
		for _, relocation := range source.Relocs {
			if relocation.Kind == tobj.RelocDataFuncDisp32 || relocation.Kind == tobj.RelocDataFuncAbs64 ||
				relocation.Kind == tobj.RelocDataDataAbs64 {
				continue
			}
			if actorNativeRangesOverlapV3(uint64(site.PatchOffset), width, uint64(relocation.At), 4) {
				return fmt.Errorf("Actor native v3: native-origin field overlaps ordinary relocation")
			}
		}
		if site.Source.Kind == 1 {
			for _, field := range units[site.Source.Index].Sites {
				if actorNativeRangesOverlapV3(
					uint64(site.PatchOffset),
					width,
					field.PatchOffset,
					uint64(field.PatchWidth),
				) {
					return fmt.Errorf("Actor native v3: native-origin field overlaps protected field")
				}
			}
		}
		switch site.TargetKind {
		case NativeOriginTargetEntryContinuationV3:
			calleeLocation, calleeName, err := actorNativeEntryCalleeIdentityV3(site.EntryContinuation)
			if err != nil {
				return err
			}
			if site.Target != zero || site.TargetSymbol != "" || site.TargetAddend != 0 ||
				site.ContinuationCallOffset != 0 ||
				site.Callee != calleeLocation ||
				site.CalleeSymbol != calleeName ||
				site.PatchKind == NativeOriginPatchCallRel32V3 {
				return fmt.Errorf("Actor native v3: actual-entry gate callee fields are not canonical")
			}
			callee, err := get(site.Callee)
			if err != nil {
				return err
			}
			symbol, err := actorNativeUniqueSymbolV3(callee, site.CalleeSymbol, tobj.SymbolSectionCodeV1)
			if err != nil {
				return err
			}
			if !symbol.HasSignature || uint64(symbol.Offset) >= uint64(len(callee.Code)) {
				return fmt.Errorf("Actor native v3: actual-entry gate callee ABI/extent changed")
			}
		case NativeOriginTargetCodeSymbolV3, NativeOriginTargetDataSymbolV3:
			if site.EntryContinuation != 0 || site.ContinuationCallOffset != 0 || site.Callee != zero ||
				site.CalleeSymbol != "" ||
				site.TargetSymbol == "" {
				return fmt.Errorf("Actor native v3: Code/Data target fields are not canonical")
			}
			target, err := get(site.Target)
			if err != nil {
				return err
			}
			section := tobj.SymbolSectionCodeV1
			extent := len(target.Code)
			if site.TargetKind == NativeOriginTargetDataSymbolV3 {
				section = tobj.SymbolSectionDataV1
				extent = len(target.Data)
				if site.PatchKind == NativeOriginPatchCallRel32V3 {
					return fmt.Errorf("Actor native v3: Data is not a CALL target")
				}
			}
			symbol, err := actorNativeUniqueSymbolV3(target, site.TargetSymbol, section)
			if err != nil {
				return err
			}
			if uint64(symbol.Offset)+uint64(site.TargetAddend) >= uint64(extent) {
				return fmt.Errorf("Actor native v3: target addend outside actual section")
			}
			if site.PatchKind == NativeOriginPatchCallRel32V3 &&
				(!symbol.HasSignature || site.TargetAddend != 0) {
				return fmt.Errorf("Actor native v3: exact CALL target ABI/addend changed")
			}
		case NativeOriginTargetSourceContinuationV3:
			if site.EntryContinuation != 0 || site.TargetSymbol != "" || site.TargetAddend != 0 ||
				site.CalleeSymbol == "" ||
				site.PatchKind == NativeOriginPatchCallRel32V3 {
				return fmt.Errorf("Actor native v3: source continuation fields are not canonical")
			}
			target, err := get(site.Target)
			if err != nil {
				return err
			}
			field := site.ContinuationCallOffset
			if _, _, err := actorNativeTemplateV3(
				target.Code,
				field,
				NativeOriginPatchCallRel32V3,
			); err != nil {
				return err
			}
			callee, err := get(site.Callee)
			if err != nil {
				return err
			}
			symbol, err := actorNativeUniqueSymbolV3(callee, site.CalleeSymbol, tobj.SymbolSectionCodeV1)
			if err != nil {
				return err
			}
			if !symbol.HasSignature {
				return fmt.Errorf("Actor native v3: source continuation callee ABI absent")
			}
			matches := 0
			for _, call := range sites {
				if call.Source == site.Target && call.PatchOffset == field &&
					call.PatchKind == NativeOriginPatchCallRel32V3 &&
					call.TargetKind == NativeOriginTargetCodeSymbolV3 &&
					call.Target == site.Callee &&
					call.TargetSymbol == site.CalleeSymbol &&
					call.TargetAddend == 0 {
					matches++
				}
			}
			for _, call := range target.Relocs {
				if call.Kind == tobj.RelocCallRel32 && call.At == field && call.Name == site.CalleeSymbol &&
					call.Addend == 0 {
					matches++
				}
			}
			if matches != 1 {
				return fmt.Errorf("Actor native v3: source continuation lacks one exact actual E8 target")
			}
		default:
			return fmt.Errorf("Actor native v3: native target kind is not closed")
		}
	}
	return nil
}

func actorNativeRangesOverlapV3(a, an, b, bn uint64) bool { return a < b+bn && b < a+an }

// The coordinator owns all transaction states. Sources never perform local
// abort. Before a reactor CALL can possibly clone, only reverse06..01 abort is
// allowed. After that CALL, cleanup must pass actual cold drain, acquire join,
// private owner retirement and protected Memory admission before reverse abort.
// Any missing proof remains fatal with mappings and charges retained.
func buildActorChildrenCoordinatorNativeV3(identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2) (*tobj.Object, error) {
	object, _, err := buildActorChildrenCoordinatorWithSitesNativeV3(identity, bindings)
	return object, err
}

func buildActorChildrenCoordinatorWithSitesNativeV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, ActorChildrenCoordinatorProtocolSiteV3, error) {
	root, err := actorNativeCatalogsV3(identity, bindings)
	if err != nil {
		return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_actor_children_coordinator_native_v3",
		CompilerVersion:    "tetra-actor-children-coordinator-native-v3",
		RequirementProfile: &profile,
		Data:               make([]byte, 64),
	}
	c := &actorNativeCoordinatorEmitterV3{e: &x64.Emitter{}, object: object, root: root}
	e := c.e
	e.Emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0xfc)
	e.MovRaxFromRspDisp(40)
	gate := uint32(len(e.Buf))
	e.Emit(0x48, 0x8d, 0x15, 0, 0, 0, 0)
	e.CmpRaxRdx()
	c.refuse = append(c.refuse, e.JnzRel32())
	e.Emit(0x80, 0x78, 0xfb, 0xe8)
	c.refuse = append(c.refuse, e.JnzRel32())
	e.Emit(0x48, 0x63, 0x48, 0xfc, 0x48, 0x01, 0xc1)
	c.named(2, ActorChildrenInitializeNativeSymbolV3, true)
	e.Emit(0x48, 0x39, 0xd1)
	c.refuse = append(c.refuse, e.JnzRel32())
	e.Emit(0x4c, 0x8d, 0x64, 0x24, 48, 0x49, 0xf7, 0xc4, 0x3f, 0, 0, 0)
	c.refuse = append(c.refuse, e.JnzRel32())
	attached, err := trustedunits.EmitActorCoordinatorAttachedMainGuardV3(e)
	if err != nil {
		return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
	}
	object.Relocs = append(object.Relocs, attached.Relocations...)
	c.refuse = append(c.refuse, attached.RefusalBranches...)
	c.named(3, ActorChildrenCoordinatorSourceSymbolV3, false)
	c.named(13, trustedunits.ActorRuntimeEntrySourceSymbolV3, false)
	c.context()
	for offset := int32(0); offset < 64; offset += 8 {
		c.word(3, offset, 0, false)
	}
	c.phase(0, 1)
	for _, pair := range []struct{ bridge, own int32 }{{40, 8}, {48, 16}, {56, 24}} {
		c.load(0, 13, pair.bridge)
		c.store(3, pair.own, 0)
	}
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(root[8*word:]))
		c.store(3, int32(32+8*word), 0)
	}
	for kind := 1; kind <= 6; kind++ {
		c.call(
			fmt.Sprintf("__rtm_actor_child_source_create_%02d_v3", kind),
			fmt.Sprintf("__rtm_actor_source_create_return_%02d_v3", kind),
		)
		e.TestRaxRax()
		c.abort = append(c.abort, e.JnzRel32())
		c.source(kind, 2, false)
	}
	c.phase(1, 2)
	for kind := 1; kind <= 5; kind++ {
		c.call(
			fmt.Sprintf("__rtm_actor_child_source_initialize_%02d_v3", kind),
			fmt.Sprintf("__rtm_actor_source_initialize_return_%02d_v3", kind),
		)
		e.TestRaxRax()
		c.abort = append(c.abort, e.JnzRel32())
		c.source(kind, 3, false)
	}
	c.protocol.Prepare06CallDisplacementOffset = c.call(
		"__rtm_actor_child_source_prepare_06_v3",
		"__rtm_actor_source_prepare_return_06_v3",
	)
	e.TestRaxRax()
	c.abort = append(c.abort, e.JnzRel32())
	c.source(6, 2, false)
	// Crossing this CALL forbids the generic reverse-abort path. Even a
	// nonzero return can follow an armed or possible-positive clone.
	c.protocol.StartCallDisplacementOffset = c.call(
		"__tetra_actor_reactor_fd_owner_start_candidate_v3",
		"__rtm_actor_reactor_start_return_v3",
	)
	e.TestRaxRax()
	c.startup = append(c.startup, e.JnzRel32())
	c.protocol.Finalize06CallDisplacementOffset = c.call(
		"__rtm_actor_child_source_finalize_06_v3",
		"__rtm_actor_source_initialize_return_06_v3",
	)
	e.TestRaxRax()
	c.startup = append(c.startup, e.JnzRel32())
	beforeSource := len(c.abort)
	c.source(6, 3, false)
	c.startup = append(c.startup, c.abort[beforeSource:]...)
	c.abort = c.abort[:beforeSource]
	c.phase(2, 3)
	c.load(7, 3, 16)
	c.load(6, 3, 24)
	c.load(2, 3, 8)
	c.protocol.CommitCallDisplacementOffset = c.call(
		memrt.ActorChildNativeCommitSymbolV2,
		"__rtm_actor_children_commit_return_v3",
	)
	e.TestRaxRax()
	c.startup = append(c.startup, e.JnzRel32())
	c.protocol.CommittedPhaseInstructionOffset = c.phase(3, 4)
	c.protocol.ReaderBindCallDisplacementOffset = c.call(
		"__tetra_actor_reactor_fd_owner_bind_children_candidate_v3",
		"__rtm_actor_reactor_bind_children_return_v3",
	)
	e.TestRaxRax()
	c.fatal = append(c.fatal, e.JnzRel32())
	e.XorEaxEax()
	success := e.JmpRel32()
	startupAt := len(e.Buf)
	// Source controls stay CREATED/INITIALIZED while cold shutdown runs. The
	// actual Memory reclaim below the reactor join must prove OPEN1, masks,
	// virgin readers/copies, complete FD census and private owner retirement.
	// A possible-positive clone or normal-stack join alone is insufficient.
	c.load(0, 3, 0)
	e.CmpRaxImm32(2)
	startupFromInit := e.JzRel32()
	e.CmpRaxImm32(3)
	c.fatal = append(c.fatal, e.JnzRel32())
	c.phase(3, 5)
	startupFromExposure := e.JmpRel32()
	startupInitAt := len(e.Buf)
	c.phase(2, 5)
	startupDrainAt := len(e.Buf)
	c.protocol.StartupDrainCallDisplacementOffset = c.call(
		"__tetra_actor_reactor_fd_owner_startup_drain_candidate_v3",
		"__rtm_actor_reactor_startup_drain_return_v3",
	)
	e.TestRaxRax()
	c.fatal = append(c.fatal, e.JnzRel32())
	c.protocol.StartupJoinCallDisplacementOffset = c.call(
		"__tetra_actor_reactor_fd_owner_startup_join_candidate_v3",
		"__rtm_actor_reactor_startup_join_return_v3",
	)
	e.TestRaxRax()
	c.fatal = append(c.fatal, e.JnzRel32())
	startupToAbortRows := e.JmpRel32()
	abortAt := len(e.Buf)
	// The phase can be CREATE_PASS or INITIALIZE_PASS. No possible-clone
	// branch reaches this block. The Memory receiver independently enforces
	// exact pending masks and its native clone-owner ledger lifetime guard.
	c.load(0, 3, 0)
	e.CmpRaxImm32(1)
	fromCreate := e.JzRel32()
	e.CmpRaxImm32(2)
	c.fatal = append(c.fatal, e.JnzRel32())
	c.phase(2, 5)
	fromInit := e.JmpRel32()
	createAbortAt := len(e.Buf)
	c.phase(1, 5)
	abortRowsAt := len(e.Buf)
	for kind := 6; kind >= 1; kind-- {
		c.named(14, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind), false)
		c.load(0, 14, 64)
		e.CmpRaxImm32(2)
		created := e.JzRel32()
		e.CmpRaxImm32(3)
		initialized := e.JzRel32()
		e.CmpRaxImm32(0)
		virgin := e.JzRel32()
		e.CmpRaxImm32(1)
		claiming := e.JzRel32()
		e.CmpRaxImm32(6)
		failed := e.JzRel32()
		c.fatal = append(c.fatal, e.JmpRel32())
		abortOneAt := len(e.Buf)
		c.e.MovEdxImm32(4)
		c.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x56, 64)
		c.fatal = append(c.fatal, e.JnzRel32())
		c.load(7, 14, 24)
		c.protocol.AbortCallDisplacementOffsets[kind-1] = c.call(
			memrt.ActorChildNativeAbortSymbolV2,
			fmt.Sprintf("__rtm_actor_child_coordinator_abort_return_%02d_v3", kind),
		)
		e.TestRaxRax()
		c.fatal = append(c.fatal, e.JnzRel32())
		e.MovEaxImm32(4)
		e.MovEdxImm32(5)
		e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x56, 64)
		c.fatal = append(c.fatal, e.JnzRel32())
		nextAt := len(e.Buf)
		for _, at := range []int{created, initialized} {
			if err := x64.PatchRel32(e.Buf, at, abortOneAt); err != nil {
				return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
			}
		}
		for _, at := range []int{virgin, claiming, failed} {
			if err := x64.PatchRel32(e.Buf, at, nextAt); err != nil {
				return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
			}
		}
	}
	c.phase(5, 6)
	failureAt := len(e.Buf)
	e.MovEaxImm32(1)
	returnAt := len(e.Buf)
	c.protocol.FailureReturnEpilogueOffset = uint32(returnAt)
	e.Emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	// The real entry checks this nonzero result before any retained bind or
	// continuation and reaches its existing exit_group231 fence. Preserve the
	// exact CALL/RET shadow-stack chain. This is no cleanup or join success.
	fatalAt := len(e.Buf)
	c.protocol.FatalStatusInstructionOffset = uint32(fatalAt)
	e.MovEaxImm32(1)
	fatalReturn := e.JmpRel32()
	c.protocol.FatalReturnJumpDisplacementOffset = uint32(fatalReturn)
	for _, at := range c.refuse {
		if err := x64.PatchRel32(e.Buf, at, failureAt); err != nil {
			return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
		}
	}
	for _, at := range c.abort {
		if err := x64.PatchRel32(e.Buf, at, abortAt); err != nil {
			return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
		}
	}
	for _, at := range c.startup {
		if err := x64.PatchRel32(e.Buf, at, startupAt); err != nil {
			return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
		}
	}
	for _, at := range c.fatal {
		if err := x64.PatchRel32(e.Buf, at, fatalAt); err != nil {
			return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
		}
	}
	for _, p := range []struct{ at, to int }{
		{success, returnAt},
		{fatalReturn, returnAt},
		{fromCreate, createAbortAt},
		{fromInit, abortRowsAt},
		{startupFromInit, startupInitAt},
		{startupFromExposure, startupDrainAt},
		{startupToAbortRows, abortRowsAt},
	} {
		if err := x64.PatchRel32(e.Buf, p.at, p.to); err != nil {
			return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
		}
	}
	mainAt := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	object.Code = e.Buf
	object.Symbols = append(
		object.Symbols,
		tobj.Symbol{
			Name:         ActorChildrenInitializeNativeSymbolV3,
			Section:      tobj.SymbolSectionCodeV1,
			HasSignature: true,
			ReturnSlots:  1,
		},
		tobj.Symbol{
			Name:         ActorRetainedNativeFatalMainSymbolV3,
			Section:      tobj.SymbolSectionCodeV1,
			Offset:       uint32(mainAt),
			HasSignature: true,
			ReturnSlots:  1,
		},
		tobj.Symbol{
			Name:    ActorChildrenEntryExpectedReturnGateSymbolV3,
			Section: tobj.SymbolSectionCodeV1,
			Offset:  gate,
		},
		tobj.Symbol{Name: ActorChildrenCoordinatorSourceSymbolV3, Section: tobj.SymbolSectionDataV1},
	)
	c.protocol.Source = NativeOriginLocationV3{
		NativeOriginLocationOrdinaryV3,
		actorNativeChildrenCoordinatorObjectV3,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
	}
	return object, c.protocol, nil
}

type actorNativeCoordinatorEmitterV3 struct {
	e                             *x64.Emitter
	object                        *tobj.Object
	root                          [32]byte
	protocol                      ActorChildrenCoordinatorProtocolSiteV3
	refuse, abort, startup, fatal []int
}

func (c *actorNativeCoordinatorEmitterV3) load(reg, base byte, offset int32) {
	c.mem(0x8b, reg, base, offset)
}

func (c *actorNativeCoordinatorEmitterV3) store(base byte, offset int32, reg byte) {
	c.mem(0x89, reg, base, offset)
}

func (c *actorNativeCoordinatorEmitterV3) mem(op, reg, base byte, offset int32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	if base >= 8 {
		rex |= 1
	}
	c.e.Emit(rex, op, 0x80|(reg&7)<<3|(base&7))
	if base&7 == 4 {
		c.e.Emit(0x24)
	}
	c.e.Buf = binary.LittleEndian.AppendUint32(c.e.Buf, uint32(offset))
}

func (c *actorNativeCoordinatorEmitterV3) named(reg byte, name string, code bool) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	c.e.Emit(rex, 0x8d, 0x05|(reg&7)<<3, 0, 0, 0, 0)
	kind := tobj.RelocDataDisp32
	if code {
		kind = tobj.RelocFuncAddrDisp32
	}
	c.object.Relocs = append(
		c.object.Relocs,
		tobj.Reloc{Kind: kind, At: uint32(len(c.e.Buf) - 4), Name: name},
	)
}

func (c *actorNativeCoordinatorEmitterV3) call(name, returned string) uint32 {
	c.e.Emit(0xe8, 0, 0, 0, 0)
	c.object.Relocs = append(
		c.object.Relocs,
		tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(len(c.e.Buf) - 4), Name: name},
	)
	c.object.Symbols = append(
		c.object.Symbols,
		tobj.Symbol{Name: returned, Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(c.e.Buf))},
	)
	return uint32(len(c.e.Buf) - 4)
}

func (c *actorNativeCoordinatorEmitterV3) word(base byte, offset int32, value uint64, fatal bool) {
	c.load(0, base, offset)
	c.e.MovRdxImm64(value)
	c.e.CmpRaxRdx()
	at := c.e.JnzRel32()
	if fatal {
		c.fatal = append(c.fatal, at)
	} else {
		c.refuse = append(c.refuse, at)
	}
}

func (c *actorNativeCoordinatorEmitterV3) same(
	base byte,
	offset int32,
	other byte,
	otherOffset int32,
	fatal bool,
) {
	c.load(0, base, offset)
	c.load(2, other, otherOffset)
	c.e.CmpRaxRdx()
	at := c.e.JnzRel32()
	if fatal {
		c.fatal = append(c.fatal, at)
	} else {
		c.refuse = append(c.refuse, at)
	}
}

func (c *actorNativeCoordinatorEmitterV3) phase(old, next uint32) uint32 {
	at := uint32(len(c.e.Buf))
	c.e.MovEaxImm32(old)
	c.e.MovEdxImm32(next)
	c.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x13)
	c.fatal = append(c.fatal, c.e.JnzRel32())
	return at
}

func (c *actorNativeCoordinatorEmitterV3) context() {
	c.word(13, 0, 2, false)
	for _, pair := range []struct{ bridge, frame int32 }{{32, 600}, {64, 0}, {72, 8}} {
		c.same(13, pair.bridge, 12, pair.frame, false)
	}
	c.load(0, 13, 32)
	c.e.TestRaxRax()
	c.refuse = append(c.refuse, c.e.JzRel32())
	c.e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	c.refuse = append(c.refuse, c.e.JnzRel32())
	c.e.AddRaxImm32(128)
	c.refuse = append(c.refuse, c.e.JbRel32())
	c.e.Emit(0x49, 0x89, 0xc6)
	c.word(14, 0, 2<<32|2, false)
	for _, pair := range []struct{ row, bridge int32 }{{8, 40}, {16, 48}, {24, 56}} {
		c.same(14, pair.row, 13, pair.bridge, false)
		c.load(0, 14, pair.row)
		c.e.TestRaxRax()
		c.refuse = append(c.refuse, c.e.JzRel32())
	}
	for word := 0; word < 4; word++ {
		c.word(14, int32(32+8*word), binary.LittleEndian.Uint64(c.root[8*word:]), false)
	}
	c.word(13, 112, 0, false)
	c.word(13, 120, 0, false)
	c.word(13, 0, 2, false)
}

func (c *actorNativeCoordinatorEmitterV3) source(kind int, state uint64, fatal bool) {
	before := len(c.refuse)
	c.named(14, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind), false)
	c.word(14, 64, state, false)
	c.same(14, 72, 3, 8, false)
	c.same(14, 32, 3, 16, false)
	c.same(14, 40, 3, 24, false)
	c.word(14, 112, 0, false)
	c.word(14, 120, 0, false)
	if fatal {
		c.fatal = append(c.fatal, c.refuse[before:]...)
	} else {
		c.abort = append(c.abort, c.refuse[before:]...)
	}
	c.refuse = c.refuse[:before]
}
