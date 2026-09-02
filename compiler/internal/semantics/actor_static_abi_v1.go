package semantics

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	DiagnosticCodeActorStaticABIHandle        = runtimeabi.ActorStaticABIDiagnosticHandleV1
	DiagnosticCodeActorStaticABITaskResult    = runtimeabi.ActorStaticABIDiagnosticTaskResultV1
	DiagnosticCodeActorStaticABIReservedEntry = runtimeabi.ActorStaticABIDiagnosticReservedEntryV1
	DiagnosticCodeActorStaticABISourceOrder   = runtimeabi.ActorStaticABIDiagnosticSourceOrderV1
	DiagnosticCodeActorStaticABIDefaultMemory = runtimeabi.ActorStaticABIDiagnosticDefaultMemoryV1
	DiagnosticCodeActorStaticABIMissingMemory = runtimeabi.ActorStaticABIDiagnosticMissingMemoryV1
	DiagnosticCodeActorStaticABIStale         = runtimeabi.ActorStaticABIDiagnosticStaleV1
	DiagnosticCodeActorStaticABISideEffect    = runtimeabi.ActorStaticABIDiagnosticSideEffectV1
	DiagnosticCodeActorStaticABIRoute         = runtimeabi.ActorStaticABIDiagnosticRouteV1
	DiagnosticCodeActorStaticABIContext       = runtimeabi.ActorStaticABIDiagnosticContextV1
	DiagnosticCodeActorStaticABINamespace     = runtimeabi.ActorStaticABIDiagnosticNamespaceV1
	DiagnosticCodeActorStaticABILifecycle     = runtimeabi.ActorStaticABIDiagnosticLifecycleV1
	DiagnosticCodeActorStaticABIEntrySet      = runtimeabi.ActorStaticABIDiagnosticEntrySetV1
)

type ActorStaticABICompilerProjection struct {
	ActorRefSlots              int
	AllocatesActorSlots        bool
	AssignsFinalProgramIDs     bool
	ContextRegisters           []string
	Diagnostics                []runtimeabi.ActorStaticABIDiagnosticV1
	EmitsDispatchCode          bool
	Entries                    []runtimeabi.ActorStaticABIEntryV1
	HasExplicitMemorySemantics bool
	LegacyOneSlotAccepted      bool
	LifecycleStates            []runtimeabi.ActorStaticABILifecycleStateV1
	MemoryBindingSource        string
	Namespaces                 []runtimeabi.ActorStaticABINamespaceV1
	ProgramEntryIDs            []uint32
	SavesR15                   bool
	SourceOrderIdentity        bool
	TaskHandleSlots            int
	TaskResultErrorValueType   string
	TaskResultSuccessValueType string
	TaskScopeSlots             int
}

func ActorStaticABICompilerProjectionV1() ActorStaticABICompilerProjection {
	projection, err := actorStaticABICompilerProjectionFromTypesV1(baseTypes())
	if err != nil {
		panic("semantics: build Actor static ABI compiler projection: " + err.Error())
	}
	return projection
}

func CloneActorStaticABICompilerProjectionV1(
	projection ActorStaticABICompilerProjection,
) ActorStaticABICompilerProjection {
	clone := projection
	clone.ContextRegisters = append([]string(nil), projection.ContextRegisters...)
	clone.Diagnostics = append(
		[]runtimeabi.ActorStaticABIDiagnosticV1(nil),
		projection.Diagnostics...,
	)
	clone.Entries = append([]runtimeabi.ActorStaticABIEntryV1(nil), projection.Entries...)
	clone.LifecycleStates = append(
		[]runtimeabi.ActorStaticABILifecycleStateV1(nil),
		projection.LifecycleStates...,
	)
	clone.Namespaces = make([]runtimeabi.ActorStaticABINamespaceV1, len(projection.Namespaces))
	for index, namespace := range projection.Namespaces {
		clone.Namespaces[index] = namespace
		clone.Namespaces[index].Types = append([]string(nil), namespace.Types...)
	}
	clone.ProgramEntryIDs = append([]uint32(nil), projection.ProgramEntryIDs...)
	return clone
}

func ValidateActorStaticABICompilerProjectionV1(
	projection ActorStaticABICompilerProjection,
) error {
	want := ActorStaticABICompilerProjectionV1()
	if projection.ActorRefSlots != 2 || projection.TaskHandleSlots != 2 ||
		projection.TaskScopeSlots != 2 || projection.LegacyOneSlotAccepted {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABIHandle,
			"ActorRef, Task and TaskScope handles must use two slots",
		)
	}
	if projection.TaskResultSuccessValueType != "i32" ||
		projection.TaskResultErrorValueType != "i32" {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABITaskResult,
			"TaskResult success and error values must use exact i32",
		)
	}
	for _, entryID := range projection.ProgramEntryIDs {
		if entryID < runtimeabi.ActorStaticABIEntryIDMinV1 ||
			entryID > runtimeabi.ActorStaticABIEntryIDMaxV1 {
			return actorStaticABICompilerDiagnosticV1(
				DiagnosticCodeActorStaticABIReservedEntry,
				"reserved Actor/Task program entry ID is not valid",
			)
		}
	}
	if projection.SourceOrderIdentity {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABISourceOrder,
			"source declaration order cannot define Actor/Task program identity",
		)
	}
	if projection.MemoryBindingSource == "WorkerLocal.default_domain" {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABIDefaultMemory,
			"WorkerLocal.default_domain cannot supply hidden Memory authority",
		)
	}
	if !projection.HasExplicitMemorySemantics ||
		projection.MemoryBindingSource != "authenticated-execution-context" {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABIMissingMemory,
			"ownership-crossing calls require explicit authenticated Memory semantics",
		)
	}
	if projection.SavesR15 ||
		!reflect.DeepEqual(projection.ContextRegisters, want.ContextRegisters) {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABIContext,
			"Actor context frame must be r14,r13,r12,rbp,rbx,resume_rip without r15",
		)
	}
	if projection.AllocatesActorSlots || projection.AssignsFinalProgramIDs ||
		projection.EmitsDispatchCode || len(projection.ProgramEntryIDs) != 0 {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABISideEffect,
			"static ABI cannot allocate slots, assign program IDs or emit dispatch code",
		)
	}
	if !reflect.DeepEqual(projection.Diagnostics, want.Diagnostics) {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABIStale,
			"Actor static ABI diagnostic registry is stale",
		)
	}
	if !reflect.DeepEqual(projection.Namespaces, want.Namespaces) {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABINamespace,
			"compiler-owned Actor/Task type namespaces must remain distinct",
		)
	}
	if !reflect.DeepEqual(projection.LifecycleStates, want.LifecycleStates) {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABILifecycle,
			"Actor/Task lifecycle state table differs from v1",
		)
	}
	for _, entry := range projection.Entries {
		if entry.Code == 0 || entry.Code > 21 {
			return actorStaticABICompilerDiagnosticV1(
				DiagnosticCodeActorStaticABIReservedEntry,
				"Actor/Task operation code is reserved",
			)
		}
	}
	if !reflect.DeepEqual(projection.Entries, want.Entries) {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABIEntrySet,
			"Actor/Task symbol, form, code or Memory decision differs from v1",
		)
	}
	return nil
}

func validateInstalledActorStaticABIV1(types map[string]*TypeInfo) error {
	projection, err := actorStaticABICompilerProjectionFromTypesV1(types)
	if err != nil {
		return actorStaticABICompilerDiagnosticV1(
			DiagnosticCodeActorStaticABIStale,
			"cannot derive the Actor static ABI: "+err.Error(),
		)
	}
	return ValidateActorStaticABICompilerProjectionV1(projection)
}

func actorStaticABICompilerProjectionFromTypesV1(
	types map[string]*TypeInfo,
) (ActorStaticABICompilerProjection, error) {
	if types == nil {
		return ActorStaticABICompilerProjection{}, fmt.Errorf("semantic type table is nil")
	}
	actorRef := opaqueActorTaskTypeInfoV1(
		"ActorRef<__actor_static_message_v1>",
		"ActorRef",
		[]string{"__actor_static_message_v1"},
	)
	task := opaqueActorTaskTypeInfoV1(
		"Task<__actor_static_error_v1>",
		"Task",
		[]string{"__actor_static_error_v1"},
	)
	taskScope := types["TaskScope"]
	legacyActor := types["actor"]
	if taskScope == nil || legacyActor == nil ||
		legacyActor.SlotCount != actorRef.SlotCount {
		return ActorStaticABICompilerProjection{}, fmt.Errorf(
			"ActorRef or TaskScope semantic type is missing or stale",
		)
	}

	localTypes := make(map[string]*TypeInfo, len(types)+1)
	for name, info := range types {
		localTypes[name] = info
	}
	errorType := "__actor_static_error_v1"
	localTypes[errorType] = &TypeInfo{
		Name: errorType, Kind: TypeI32, SlotCount: 1,
	}
	resolve := func(name string) (*TypeInfo, error) {
		info := localTypes[name]
		if info == nil {
			return nil, fmt.Errorf("static ABI type %q is not installed", name)
		}
		return info, nil
	}
	result, err := actorTaskResultTypeInfoV1(
		"TaskResult<"+errorType+">",
		"TaskResult",
		[]string{errorType},
		localTypes,
		resolve,
	)
	if err != nil {
		return ActorStaticABICompilerProjection{}, err
	}
	success, successOK := result.CaseMap["success"]
	errorCase, errorOK := result.CaseMap["error"]
	if !successOK || !errorOK || len(success.PayloadTypes) != 1 ||
		len(errorCase.PayloadTypes) != 2 {
		return ActorStaticABICompilerProjection{}, fmt.Errorf(
			"TaskResult semantic cases are missing or stale",
		)
	}

	contract := runtimeabi.ActorStaticABIContractV1()
	language := ActorTaskLanguageContractV1()
	for _, namespace := range contract.Namespaces {
		for _, typeName := range namespace.Types {
			if _, ok := language.OpaqueTypes[typeName]; !ok {
				return ActorStaticABICompilerProjection{}, fmt.Errorf(
					"compiler-owned type %q is absent from the source contract",
					typeName,
				)
			}
		}
	}
	registers := make([]string, 0, len(contract.ContextFrame.Fields))
	for _, field := range contract.ContextFrame.Fields {
		registers = append(registers, field.Name)
	}
	return ActorStaticABICompilerProjection{
		ActorRefSlots:              actorRef.SlotCount,
		ContextRegisters:           registers,
		Diagnostics:                appendActorStaticABIDiagnosticsV1(contract.Diagnostics),
		Entries:                    appendActorStaticABIEntriesV1(contract.Entries),
		HasExplicitMemorySemantics: contract.MemoryBinding.ExplicitPair,
		LifecycleStates: append(
			[]runtimeabi.ActorStaticABILifecycleStateV1(nil),
			contract.LifecycleStates...,
		),
		MemoryBindingSource:        contract.MemoryBinding.Source,
		Namespaces:                 cloneActorStaticABINamespacesV1(contract.Namespaces),
		ProgramEntryIDs:            []uint32{},
		TaskHandleSlots:            task.SlotCount,
		TaskResultErrorValueType:   errorCase.PayloadTypes[0],
		TaskResultSuccessValueType: success.PayloadTypes[0],
		TaskScopeSlots:             taskScope.SlotCount,
	}, nil
}

func appendActorStaticABIDiagnosticsV1(
	diagnostics []runtimeabi.ActorStaticABIDiagnosticV1,
) []runtimeabi.ActorStaticABIDiagnosticV1 {
	return append([]runtimeabi.ActorStaticABIDiagnosticV1(nil), diagnostics...)
}

func appendActorStaticABIEntriesV1(
	entries []runtimeabi.ActorStaticABIEntryV1,
) []runtimeabi.ActorStaticABIEntryV1 {
	return append([]runtimeabi.ActorStaticABIEntryV1(nil), entries...)
}

func cloneActorStaticABINamespacesV1(
	namespaces []runtimeabi.ActorStaticABINamespaceV1,
) []runtimeabi.ActorStaticABINamespaceV1 {
	clone := make([]runtimeabi.ActorStaticABINamespaceV1, len(namespaces))
	for index, namespace := range namespaces {
		clone[index] = namespace
		clone[index].Types = append([]string(nil), namespace.Types...)
	}
	return clone
}

func actorStaticABICompilerDiagnosticV1(code string, message string) error {
	return safetyDiagnosticf(frontend.Position{}, code, "%s", message)
}
