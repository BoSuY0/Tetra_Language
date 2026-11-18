package model

import (
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/jsonexact"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	FunctionContractSchemaV1                  = "tetra.semantic.function-contract.v1"
	FunctionContractSchemaV2                  = "tetra.semantic.function-contract.v2"
	FunctionContractSchemaV3                  = "tetra.semantic.function-contract.v3"
	FunctionContractSchemaV4                  = "tetra.semantic.function-contract.v4"
	ReleaseLifecycleUnsupportedControlFlowV1  = "release lifecycle unsupported: control flow"
	ReleaseLifecycleUnsupportedCleanupFrameV1 = "release lifecycle unsupported: cleanup frame"
	ReleaseLifecycleUnsupportedAsyncV1        = ReleaseLifecycleUnsupportedCleanupFrameV1
)

const releaseLifecycleAggregateTransferV1 = "release lifecycle unsupported: " +
	"aggregate transfer"

const ReleaseLifecycleUnsupportedAggregateTransferV1 = releaseLifecycleAggregateTransferV1

const (
	SummaryParamNone    = -1
	SummaryParamUnknown = -2
)

type FunctionContractV1 struct {
	Schema                 string                       `json:"schema"`
	Name                   string                       `json:"name"`
	Generic                bool                         `json:"generic"`
	GenericArity           int                          `json:"generic_arity"`
	Public                 bool                         `json:"public"`
	Params                 []ParamContractV1            `json:"params"`
	Result                 ResultContractV1             `json:"result"`
	Throws                 *ThrowsContractV1            `json:"throws"`
	Async                  bool                         `json:"async"`
	Effects                []string                     `json:"effects"`
	Policy                 FunctionPolicyContractV1     `json:"policy"`
	TouchesMutableGlobals  bool                         `json:"touches_mutable_globals"`
	ActorTask              *ActorTaskFunctionContractV1 `json:"actor_task,omitempty"`
	SurfaceTextIntrinsicV1 *surfaceTextCertificateV1    `json:"surface_text_intrinsic_v1,omitempty"`
	Privacy                FunctionPrivacySummaryV1     `json:"privacy"`

	ReleaseLifecycleUnsupported string `json:"release_lifecycle_unsupported,omitempty"`

	InoutSliceOwnerSummary map[int]ReturnResourceSummary `json:"inout_slice_owner_summary,omitempty"`
	Digest                 string                        `json:"digest"`
}

type ActorTaskFunctionContractV1 struct {
	SourceAPISchema string                  `json:"source_api_schema"`
	SourceAPIDigest string                  `json:"source_api_digest"`
	StateDescriptor *ActorStateDescriptorV1 `json:"state_descriptor,omitempty"`
}

type ParamContractV1 struct {
	Name              string                                  `json:"name"`
	Type              string                                  `json:"type"`
	Ownership         string                                  `json:"ownership"`
	Callable          *CallableTypeContractV1                 `json:"callable"`
	ReleaseDescriptor *releasecontract.ReleaseDescriptorRefV1 `json:"release_descriptor,omitempty"`
}

type ResultContractV1 struct {
	Type              string                                  `json:"type"`
	Ownership         string                                  `json:"ownership"`
	Callable          *CallableValueContractV1                `json:"callable"`
	RegionUnknown     bool                                    `json:"region_unknown"`
	RegionSummary     map[string]int                          `json:"region_summary"`
	ResourceUnknown   bool                                    `json:"resource_unknown"`
	ResourceSummary   map[string][]ResourceProvenance         `json:"resource_summary"`
	OwnerSummary      map[string][]ResourceProvenance         `json:"owner_summary"`
	ReleaseDescriptor *releasecontract.ReleaseDescriptorRefV1 `json:"release_descriptor,omitempty"`
}

type ThrowsContractV1 struct {
	Type              string                                  `json:"type"`
	ResourceSummary   map[string][]ResourceProvenance         `json:"resource_summary"`
	ReleaseDescriptor *releasecontract.ReleaseDescriptorRefV1 `json:"release_descriptor,omitempty"`
}

type FunctionPolicyContractV1 struct {
	NoAlloc   bool  `json:"no_alloc"`
	NoBlock   bool  `json:"no_block"`
	Realtime  bool  `json:"realtime"`
	HasBudget bool  `json:"has_budget"`
	Budget    int32 `json:"budget"`
}

type CallableTypeContractV1 struct {
	ParamTypes      []string `json:"param_types"`
	ParamOwnership  []string `json:"param_ownership"`
	ReturnType      string   `json:"return_type"`
	ReturnOwnership string   `json:"return_ownership"`
	ThrowsType      string   `json:"throws_type"`
	Effects         []string `json:"effects"`
}

type CallableValueContractV1 struct {
	CallableTypeContractV1
	Symbol                string                             `json:"symbol"`
	ParamName             string                             `json:"param_name"`
	Captures              []ClosureCaptureContractV1         `json:"captures"`
	EscapeCaptures        []ClosureCaptureContractV1         `json:"escape_captures"`
	TouchesMutableGlobals bool                               `json:"touches_mutable_globals"`
	EscapeKind            string                             `json:"escape_kind"`
	HandleValue           bool                               `json:"handle_value"`
	Fields                map[string]FunctionFieldContractV1 `json:"fields"`
	EnumPayloadFunctions  map[string]FunctionFieldContractV1 `json:"enum_payload_functions"`
	EnumPayloadFields     map[string]FunctionFieldContractV1 `json:"enum_payload_fields"`
}

type FunctionFieldContractV1 struct {
	CallableTypeContractV1
	Symbol                string                     `json:"symbol"`
	ParamName             string                     `json:"param_name"`
	Captures              []ClosureCaptureContractV1 `json:"captures"`
	EscapeCaptures        []ClosureCaptureContractV1 `json:"escape_captures"`
	TouchesMutableGlobals bool                       `json:"touches_mutable_globals"`
	ReturnSnapshotAlias   bool                       `json:"return_snapshot_alias"`
	DirectSnapshotAlias   bool                       `json:"direct_snapshot_alias"`
	EscapeKind            string                     `json:"escape_kind"`
	HandleValue           bool                       `json:"handle_value"`
}

type ClosureCaptureContractV1 struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Mutable bool   `json:"mutable"`
}

func ValidateFuncSigContract(
	name string,
	sig FuncSig,
	types map[string]*TypeInfo,
) error {
	if err := validateFuncSigSurfaceTextIntrinsicV1(name, sig); err != nil {
		return err
	}
	if err := validateFuncSigActorTaskIdentityV1(name, sig); err != nil {
		return err
	}
	if err := validateReleaseLifecycleUnsupported(
		sig.ReleaseLifecycleUnsupported,
	); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := validateGenericArity(name, sig.Generic, sig.GenericArity); err != nil {
		return err
	}
	paramCount := len(sig.ParamTypes)
	if err := validateOptionalParamLen("ParamNames", len(sig.ParamNames), paramCount); err != nil {
		return err
	}
	if err := validateOptionalParamLen(
		"ParamOwnership",
		len(
			sig.ParamOwnership,
		),
		paramCount,
	); err !=
		nil {
		return err
	}
	if err := validateOptionalParamLen(
		"ParamFunctionTypes",
		len(
			sig.ParamFunctionTypes,
		),
		paramCount,
	); err !=
		nil {
		return err
	}
	if err := validateOptionalParamLen(
		"ParamFunctionParams",
		len(
			sig.ParamFunctionParams,
		),
		paramCount,
	); err !=
		nil {
		return err
	}
	if err := validateOptionalParamLen(
		"ParamFunctionOwnership",
		len(
			sig.ParamFunctionOwnership,
		),
		paramCount,
	); err !=
		nil {
		return err
	}
	if err := validateOptionalParamLen(
		"ParamFunctionReturns",
		len(
			sig.ParamFunctionReturns,
		),
		paramCount,
	); err !=
		nil {
		return err
	}
	if err := validateOptionalParamLen(("ParamFunctionReturnOwn" +
		"ership"), len(sig.ParamFunctionReturnOwnership), paramCount); err != nil {
		return err
	}
	if err := validateOptionalParamLen(
		"ParamFunctionThrows",
		len(
			sig.ParamFunctionThrows,
		),
		paramCount,
	); err !=
		nil {
		return err
	}
	if err := validateOptionalParamLen(
		"ParamFunctionEffects",
		len(
			sig.ParamFunctionEffects,
		),
		paramCount,
	); err !=
		nil {
		return err
	}
	if err := validateOptionalParamLen(
		"ParamReleaseDescriptors",
		len(sig.ParamReleaseDescriptors),
		paramCount,
	); err != nil {
		return err
	}
	for i, ownership := range sig.ParamOwnership {
		if err := validateOwnership("ParamOwnership", i, ownership); err != nil {
			return err
		}
	}
	for i, ref := range sig.ParamReleaseDescriptors {
		if ref == nil {
			continue
		}
		if err := validateReleaseDescriptorRef(
			fmt.Sprintf("ParamReleaseDescriptors[%d]", i),
			*ref,
			sig.GenericArity,
		); err != nil {
			return err
		}
		if normalizeOwnership(stringAt(sig.ParamOwnership, i)) == "borrow" {
			return fmt.Errorf(
				"%s: borrowed parameter %d cannot carry a release descriptor",
				name,
				i,
			)
		}
	}
	if err := validateOwnershipValue("ReturnOwnership", sig.ReturnOwnership); err != nil {
		return err
	}
	if sig.ReturnReleaseDescriptor != nil {
		if err := validateReleaseDescriptorRef(
			"ReturnReleaseDescriptor",
			*sig.ReturnReleaseDescriptor,
			sig.GenericArity,
		); err != nil {
			return err
		}
		if normalizeOwnership(sig.ReturnOwnership) == "borrow" {
			return fmt.Errorf("%s: borrowed result cannot carry a release descriptor", name)
		}
	}
	if sig.ThrowReleaseDescriptor != nil {
		if sig.ThrowsType == "" {
			return fmt.Errorf("%s: ThrowReleaseDescriptor requires ThrowsType", name)
		}
		if err := validateReleaseDescriptorRef(
			"ThrowReleaseDescriptor",
			*sig.ThrowReleaseDescriptor,
			sig.GenericArity,
		); err != nil {
			return err
		}
	}
	if err := validateEffects("Effects", sig.Effects); err != nil {
		return err
	}
	if err := validateSummaryParam(
		"ReturnRegionParam",
		sig.ReturnRegionParam,
		paramCount,
	); err !=
		nil {
		return err
	}
	if err := validateSummaryParam(
		"ReturnResourceParam",
		sig.ReturnResourceParam,
		paramCount,
	); err !=
		nil {
		return err
	}
	if sig.ReturnResourceParam >= 0 {
		if err := validateSummaryPath("ReturnResourcePath", sig.ReturnResourcePath); err != nil {
			return err
		}
	}
	if err := validateRegionSummary(
		"ReturnRegionSummary",
		sig.ReturnRegionSummary,
		paramCount,
	); err !=
		nil {
		return err
	}
	if err := validateResourceSummary(
		"ReturnResourceSummary",
		sig.ReturnResourceSummary,
		paramCount,
	); err !=
		nil {
		return err
	}
	if err := validateResourceSummary(
		"ReturnOwnerSummary",
		sig.ReturnOwnerSummary,
		paramCount,
	); err != nil {
		return err
	}
	if err := validateResourceSummary(
		"ThrowResourceSummary",
		sig.ThrowResourceSummary,
		paramCount,
	); err !=
		nil {
		return err
	}
	if len(sig.ThrowResourceSummary) > 0 && sig.ThrowsType == "" {
		return fmt.Errorf("%s: ThrowResourceSummary requires ThrowsType", name)
	}
	if err := validateInoutSliceOwnerSummary(
		"InoutSliceOwnerSummary",
		sig.InoutSliceOwnerSummary,
		sig.ParamOwnership,
		paramCount,
	); err != nil {
		return err
	}
	if sig.Budget < 0 {
		return fmt.Errorf("%s: budget < 0", name)
	}
	if sig.HasRealtime && (!sig.HasNoAlloc || !sig.HasNoBlock) {
		return fmt.Errorf("%s: realtime requires noalloc and noblock", name)
	}
	for i := 0; i < paramCount; i++ {
		if paramFunctionTypeAt(sig, i) {
			if err := validateCallableType(
				fmt.Sprintf(
					"Param[%d].Callable",
					i,
				),
				paramCallableType(
					sig,
					i,
				),
			); err !=
				nil {
				return err
			}
		}
	}
	if sig.ReturnFunctionType {
		if err := validateCallableType("Result.Callable", returnCallableType(sig)); err != nil {
			return err
		}
	}
	if sig.ReturnFunctionHandleValue {
		if err := validateCallableEscape(
			"Result.Callable",
			sig.ReturnFunctionEscapeKind,
			true,
		); err !=
			nil {
			return err
		}
		if sig.ReturnSlots != CallableHandleSlotCount {
			return fmt.Errorf(
				"%s: ReturnFunctionHandleValue requires ReturnSlots=%d, got %d",
				name,
				CallableHandleSlotCount,
				sig.ReturnSlots,
			)
		}
	} else if sig.ReturnFunctionEscapeKind != "" {
		if err := validateCallableEscape(
			"Result.Callable",
			sig.ReturnFunctionEscapeKind,
			false,
		); err !=
			nil {
			return err
		}
	}
	if err := validateFunctionFieldMap("ReturnFunctionFields", sig.ReturnFunctionFields); err != nil {
		return err
	}
	if err := validateFunctionFieldMap(("ReturnEnumPayloadFunct" +
		"ions"), sig.ReturnEnumPayloadFunctions); err != nil {
		return err
	}
	if err := validateFunctionFieldMap(("ReturnEnumPayloadField" +
		"s"), sig.ReturnEnumPayloadFields); err != nil {
		return err
	}
	return nil
}

func ProjectFunctionContractV1(name string, sig FuncSig) (FunctionContractV1, error) {
	BindFuncSigActorTaskIdentityV1(&sig)
	privacy, err := CanonicalFunctionPrivacySummaryV1(name, sig)
	if err != nil {
		return FunctionContractV1{}, err
	}
	sig.Privacy = &privacy
	if err := ValidateFuncSigContract(name, sig, nil); err != nil {
		return FunctionContractV1{}, err
	}
	sig = CloneFuncSig(sig)
	contract := FunctionContractV1{
		Schema:       FunctionContractSchemaV4,
		Name:         name,
		Generic:      sig.Generic,
		GenericArity: sig.GenericArity,
		Public:       sig.Public,
		Params:       projectParams(sig),
		Result: ResultContractV1{
			Type:      sig.ReturnType,
			Ownership: projectResultOwnership(sig),
			Callable:  projectReturnCallable(sig),
			RegionUnknown: sig.ReturnRegionParam == SummaryParamUnknown &&
				len(sig.ReturnRegionSummary) == 0,
			RegionSummary: projectRegionSummary(sig),
			ResourceUnknown: sig.ReturnResourceParam == SummaryParamUnknown &&
				len(sig.ReturnResourceSummary) == 0,
			ResourceSummary: projectResourceSummary(sig),
			OwnerSummary: cloneSortedResourceSummary(
				sig.ReturnOwnerSummary,
			),
			ReleaseDescriptor: cloneReleaseDescriptorRef(
				sig.ReturnReleaseDescriptor,
			),
		},
		Throws: projectThrows(sig),
		Async:  sig.Async,
		Effects: sortedEffectsCopy(
			sig.Effects,
		),
		Policy: FunctionPolicyContractV1{
			NoAlloc:   sig.HasNoAlloc,
			NoBlock:   sig.HasNoBlock,
			Realtime:  sig.HasRealtime,
			HasBudget: sig.HasBudget,
			Budget:    sig.Budget,
		},
		TouchesMutableGlobals: sig.TouchesMutableGlobals,
		ActorTask:             projectActorTaskFunctionContractV1(sig),
		SurfaceTextIntrinsicV1: runtimeabi.CloneSurfaceTextIntrinsicCertificateV1(
			sig.SurfaceTextIntrinsicV1,
		),
		Privacy:                     privacy,
		ReleaseLifecycleUnsupported: sig.ReleaseLifecycleUnsupported,
		InoutSliceOwnerSummary: cloneInoutSliceOwnerSummary(
			sig.InoutSliceOwnerSummary,
		),
	}
	digest, err := functionContractDigest(contract)
	if err != nil {
		return FunctionContractV1{}, err
	}
	contract.Digest = digest
	return contract, nil
}

func BindFuncSigActorTaskIdentityV1(sig *FuncSig) {
	if sig == nil || !funcSigUsesActorTaskIdentityV1(sig) {
		return
	}
	if sig.ActorTaskSourceAPISchema == "" && sig.ActorTaskSourceAPIDigest == "" {
		sig.ActorTaskSourceAPISchema = ActorTaskSourceAPISchemaV1
		sig.ActorTaskSourceAPIDigest = ActorTaskSourceAPIDigestV1
	}
}

func projectActorTaskFunctionContractV1(
	sig FuncSig,
) *ActorTaskFunctionContractV1 {
	if sig.ActorTaskSourceAPISchema == "" && sig.ActorTaskSourceAPIDigest == "" &&
		sig.ActorStateDescriptor == nil {
		return nil
	}
	return &ActorTaskFunctionContractV1{
		SourceAPISchema: sig.ActorTaskSourceAPISchema,
		SourceAPIDigest: sig.ActorTaskSourceAPIDigest,
		StateDescriptor: CloneActorStateDescriptorV1(sig.ActorStateDescriptor),
	}
}

func validateFuncSigActorTaskIdentityV1(name string, sig FuncSig) error {
	required := funcSigUsesActorTaskIdentityV1(&sig)
	present := sig.ActorTaskSourceAPISchema != "" || sig.ActorTaskSourceAPIDigest != "" ||
		sig.ActorStateDescriptor != nil
	if required && !present {
		return fmt.Errorf("%s: Actor/Task source identity is required", name)
	}
	if !present {
		return nil
	}
	contract := projectActorTaskFunctionContractV1(sig)
	if err := validateActorTaskFunctionContractV1(contract); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func validateActorTaskFunctionContractV1(
	contract *ActorTaskFunctionContractV1,
) error {
	if contract == nil {
		return nil
	}
	if contract.SourceAPISchema != ActorTaskSourceAPISchemaV1 {
		return fmt.Errorf(
			"Actor/Task source schema %q, want %q",
			contract.SourceAPISchema,
			ActorTaskSourceAPISchemaV1,
		)
	}
	if contract.SourceAPIDigest != ActorTaskSourceAPIDigestV1 {
		return fmt.Errorf(
			"Actor/Task source digest %q, want %q",
			contract.SourceAPIDigest,
			ActorTaskSourceAPIDigestV1,
		)
	}
	if contract.StateDescriptor != nil {
		if err := ValidateActorStateDescriptorV1(*contract.StateDescriptor); err != nil {
			return err
		}
	}
	return nil
}

func actorTaskFunctionContractMatchesFuncSigV1(
	sig FuncSig,
	contract *ActorTaskFunctionContractV1,
) bool {
	projected := projectActorTaskFunctionContractV1(sig)
	if projected == nil || contract == nil {
		return projected == nil && contract == nil
	}
	if projected.SourceAPISchema != contract.SourceAPISchema ||
		projected.SourceAPIDigest != contract.SourceAPIDigest {
		return false
	}
	if projected.StateDescriptor == nil || contract.StateDescriptor == nil {
		return projected.StateDescriptor == nil && contract.StateDescriptor == nil
	}
	return projected.StateDescriptor.Schema == contract.StateDescriptor.Schema &&
		projected.StateDescriptor.Actor == contract.StateDescriptor.Actor &&
		projected.StateDescriptor.Digest == contract.StateDescriptor.Digest
}

func funcSigUsesActorTaskIdentityV1(sig *FuncSig) bool {
	if sig.ActorStateDescriptor != nil {
		return true
	}
	if anyActorTaskTypeIdentityV1(sig.ParamTypes) ||
		isActorTaskTypeIdentityV1(sig.ReturnType) ||
		isActorTaskTypeIdentityV1(sig.ThrowsType) {
		return true
	}
	for _, row := range sig.ParamFunctionParams {
		if anyActorTaskTypeIdentityV1(row) {
			return true
		}
	}
	if anyActorTaskTypeIdentityV1(sig.ParamFunctionReturns) ||
		anyActorTaskTypeIdentityV1(sig.ParamFunctionThrows) ||
		anyActorTaskTypeIdentityV1(sig.ReturnFunctionParams) ||
		isActorTaskTypeIdentityV1(sig.ReturnFunctionReturn) ||
		isActorTaskTypeIdentityV1(sig.ReturnFunctionThrows) {
		return true
	}
	return anyFunctionFieldActorTaskTypeIdentityV1(sig.ReturnFunctionFields) ||
		anyFunctionFieldActorTaskTypeIdentityV1(sig.ReturnEnumPayloadFunctions) ||
		anyFunctionFieldActorTaskTypeIdentityV1(sig.ReturnEnumPayloadFields)
}

func anyActorTaskTypeIdentityV1(typeNames []string) bool {
	for _, typeName := range typeNames {
		if isActorTaskTypeIdentityV1(typeName) {
			return true
		}
	}
	return false
}

func anyFunctionFieldActorTaskTypeIdentityV1(fields map[string]FunctionFieldInfo) bool {
	for _, field := range fields {
		if anyActorTaskTypeIdentityV1(field.FunctionParamTypes) ||
			isActorTaskTypeIdentityV1(field.FunctionReturnType) ||
			isActorTaskTypeIdentityV1(field.FunctionThrowsType) {
			return true
		}
	}
	return false
}

// actorTaskGenericTypeNamesV1 are the generic Actor/Task types, each spelled
// up to and including its opening angle bracket.
var actorTaskGenericTypeNamesV1 = [...]string{
	"ActorRef<", "ActorEntry<", "ActorSpawnResult<", "ReceiveResult<",
	"SendResult<", "Task<", "TaskEntry<", "TaskScopeOpenResult<",
	"TaskPayloadSpawnResult<", "TaskResult<", "TaskJoinResult<",
	"TaskJoinUntilResult<", "TaskPollResult<",
}

func isActorTaskTypeIdentityV1(typeName string) bool {
	typeName = strings.TrimSpace(typeName)
	// Every generic name holds an angle bracket, so a type without one holds
	// none of them.
	if strings.IndexByte(typeName, '<') >= 0 {
		for index := range actorTaskGenericTypeNamesV1 {
			if strings.Contains(typeName, actorTaskGenericTypeNamesV1[index]) {
				return true
			}
		}
	}
	switch typeName {
	case "ActorSpawnFailure", "SendFailure", "TaskScope", "Instant",
		"TaskScopeOpenFailure", "TaskCancelCause", "TaskCancelRequestResult",
		"TaskCheckpoint", "TaskScopeExit", "TaskSpawnFailure",
		"TaskTransferFailure":
		return true
	default:
		return false
	}
}

func projectResultOwnership(sig FuncSig) string {
	if strings.TrimSpace(sig.ReturnOwnership) != "" {
		return normalizeOwnership(sig.ReturnOwnership)
	}
	if borrowedRegionSummaryType(sig.ReturnType) && returnRegionHasBorrowAuthorityV2(sig) {
		return "borrow"
	}
	return normalizeOwnership(sig.ReturnOwnership)
}

// Region provenance identifies storage, not ownership. A non-consuming
// default parameter lends caller storage just as an explicit borrow does.
func returnRegionHasBorrowAuthorityV2(sig FuncSig) bool {
	if sig.ReturnReleaseDescriptor != nil {
		return false
	}
	borrowed := func(index int) bool {
		if index < 0 || index >= len(sig.ParamTypes) ||
			releaseDescriptorRefAt(sig.ParamReleaseDescriptors, index) != nil {
			return false
		}
		ownership := stringAt(sig.ParamOwnership, index)
		return ownership == "" || ownership == "borrow"
	}
	if len(sig.ReturnRegionSummary) != 0 {
		for _, index := range sig.ReturnRegionSummary {
			if !borrowed(index) {
				return false
			}
		}
		return true
	}
	return borrowed(sig.ReturnRegionParam)
}

func borrowedRegionSummaryType(typeName string) bool {
	typeName = strings.TrimSpace(typeName)
	baseName := summaryTypeBaseName(typeName)
	return typeName == "String" || typeName == "str" || typeName == "str?" ||
		strings.HasPrefix(typeName, "[]") ||
		strings.Contains(strings.ToLower(baseName), "resource")
}

func summaryTypeBaseName(typeName string) string {
	typeName = strings.TrimSpace(typeName)
	if generic := strings.Index(typeName, "<"); generic >= 0 {
		typeName = typeName[:generic]
	}
	if dot := strings.LastIndex(typeName, "."); dot >= 0 {
		return typeName[dot+1:]
	}
	return typeName
}

func FunctionContractDigest(name string, sig FuncSig) (string, error) {
	contract, err := ProjectFunctionContractV1(name, sig)
	if err != nil {
		return "", err
	}
	return contract.Digest, nil
}

func ValidateFunctionContractV1(contract FunctionContractV1) error {
	if contract.Schema != FunctionContractSchemaV4 {
		return fmt.Errorf("function contract schema %q, want %q",
			contract.Schema,
			FunctionContractSchemaV4,
		)
	}
	if contract.Name == "" {
		return fmt.Errorf("function contract name is empty")
	}
	if err := validateActorTaskFunctionContractV1(contract.ActorTask); err != nil {
		return fmt.Errorf("%s: %w", contract.Name, err)
	}
	if err := validateFunctionContractSurfaceTextIntrinsicV1(contract); err != nil {
		return err
	}
	if err := ValidateFunctionPrivacySummaryV1(
		contract.Privacy,
		len(contract.Params),
	); err != nil {
		return fmt.Errorf("%s privacy summary: %w", contract.Name, err)
	}
	if err := validateReleaseLifecycleUnsupported(
		contract.ReleaseLifecycleUnsupported,
	); err != nil {
		return err
	}
	if err := validateGenericArity(
		contract.Name,
		contract.Generic,
		contract.GenericArity,
	); err != nil {
		return err
	}
	for i, param := range contract.Params {
		if param.ReleaseDescriptor == nil {
			continue
		}
		if err := validateReleaseDescriptorRef(
			fmt.Sprintf("Params[%d].ReleaseDescriptor", i),
			*param.ReleaseDescriptor,
			contract.GenericArity,
		); err != nil {
			return err
		}
	}
	if contract.Result.ReleaseDescriptor != nil {
		if err := validateReleaseDescriptorRef(
			"Result.ReleaseDescriptor",
			*contract.Result.ReleaseDescriptor,
			contract.GenericArity,
		); err != nil {
			return err
		}
	}
	if contract.Throws != nil && contract.Throws.ReleaseDescriptor != nil {
		if err := validateReleaseDescriptorRef(
			"Throws.ReleaseDescriptor",
			*contract.Throws.ReleaseDescriptor,
			contract.GenericArity,
		); err != nil {
			return err
		}
	}
	if err := validateDigestFormat(contract.Digest); err != nil {
		return err
	}
	digest, err := functionContractDigest(contract)
	if err != nil {
		return err
	}
	if digest != contract.Digest {
		return fmt.Errorf(
			"function contract digest mismatch for %s: declared %s, computed %s",
			contract.Name,
			contract.Digest,
			digest,
		)
	}
	return nil
}

func ApplyFunctionContractV1ToFuncSig(
	name string,
	base FuncSig,
	contract FunctionContractV1,
) (FuncSig, error) {
	var empty FuncSig
	if err := ValidateFunctionContractV1(contract); err != nil {
		return empty, err
	}
	if contract.Name != name {
		return empty, fmt.Errorf("function contract name %q does not match %q",
			contract.Name,
			name,
		)
	}
	if err := validateContractSignatureMatchesFuncSig(name, base, contract); err != nil {
		return empty, err
	}
	out := CloneFuncSig(base)
	out.Generic = contract.Generic
	out.GenericArity = contract.GenericArity
	out.Public = contract.Public
	out.HasNoAlloc = contract.Policy.NoAlloc
	out.HasNoBlock = contract.Policy.NoBlock
	out.HasRealtime = contract.Policy.Realtime
	out.HasBudget = contract.Policy.HasBudget
	out.Budget = contract.Policy.Budget
	out.ParamNames = contractParamNames(contract.Params)
	out.ParamTypes = contractParamTypes(contract.Params)
	out.ParamOwnership = contractParamOwnership(contract.Params)
	out.ParamReleaseDescriptors = contractParamReleaseDescriptors(contract.Params)
	out.ReturnOwnership = unnormalizeOwnership(contract.Result.Ownership)
	out.ThrowsType = ""
	if contract.Throws != nil {
		out.ThrowsType = contract.Throws.Type
		out.ThrowResourceSummary = contractResourceSummary(
			contract.Throws.ResourceSummary,
		)
		out.ThrowReleaseDescriptor = cloneReleaseDescriptorRef(
			contract.Throws.ReleaseDescriptor,
		)
	} else {
		out.ThrowResourceSummary = nil
		out.ThrowReleaseDescriptor = nil
	}
	out.Async = contract.Async
	out.Effects = sortedEffectsCopy(contract.Effects)
	out.TouchesMutableGlobals = contract.TouchesMutableGlobals
	out.Privacy = func() *FunctionPrivacySummaryV1 {
		privacy := cloneFunctionPrivacySummaryV1(contract.Privacy)
		return &privacy
	}()
	out.ActorTaskSourceAPISchema = ""
	out.ActorTaskSourceAPIDigest = ""
	out.ActorStateDescriptor = nil
	out.SurfaceTextIntrinsicV1 = runtimeabi.CloneSurfaceTextIntrinsicCertificateV1(
		contract.SurfaceTextIntrinsicV1,
	)
	if contract.ActorTask != nil {
		out.ActorTaskSourceAPISchema = contract.ActorTask.SourceAPISchema
		out.ActorTaskSourceAPIDigest = contract.ActorTask.SourceAPIDigest
		out.ActorStateDescriptor = CloneActorStateDescriptorV1(
			contract.ActorTask.StateDescriptor,
		)
	}
	out.ReleaseLifecycleUnsupported = contract.ReleaseLifecycleUnsupported
	out.InoutSliceOwnerSummary = cloneInoutSliceOwnerSummary(
		contract.InoutSliceOwnerSummary,
	)
	applyResultContractToFuncSig(&out, contract.Result)
	if contract.Result.Callable != nil {
		applyCallableValueContractToReturn(&out, *contract.Result.Callable)
	}
	projected, err := ProjectFunctionContractV1(name, out)
	if err != nil {
		return empty, err
	}
	if projected.Digest != contract.Digest {
		return empty, fmt.Errorf(
			"function contract digest mismatch for %s after apply: declared %s, projected %s",
			name,
			contract.Digest,
			projected.Digest,
		)
	}
	return out, nil
}

func validateReleaseLifecycleUnsupported(reason string) error {
	switch reason {
	case "", ReleaseLifecycleUnsupportedControlFlowV1,
		ReleaseLifecycleUnsupportedAggregateTransferV1,
		ReleaseLifecycleUnsupportedCleanupFrameV1:
		return nil
	default:
		return fmt.Errorf(
			"release lifecycle unsupported reason %q is not recognized",
			reason,
		)
	}
}

func CloneFuncSig(sig FuncSig) FuncSig {
	out := sig
	out.ParamNames = cloneStrings(sig.ParamNames)
	out.ParamTypes = cloneStrings(sig.ParamTypes)
	out.ParamFunctionTypes = cloneBools(sig.ParamFunctionTypes)
	out.ParamFunctionParams = cloneStringSlices(sig.ParamFunctionParams)
	out.ParamFunctionOwnership = cloneStringSlices(sig.ParamFunctionOwnership)
	out.ParamFunctionReturns = cloneStrings(sig.ParamFunctionReturns)
	out.ParamFunctionReturnOwnership = cloneStrings(sig.ParamFunctionReturnOwnership)
	out.ParamFunctionThrows = cloneStrings(sig.ParamFunctionThrows)
	out.ParamFunctionEffects = cloneStringSlices(sig.ParamFunctionEffects)
	out.ParamOwnership = cloneStrings(sig.ParamOwnership)
	out.ParamReleaseDescriptors = cloneReleaseDescriptorRefs(
		sig.ParamReleaseDescriptors,
	)
	out.ReturnFunctionParams = cloneStrings(sig.ReturnFunctionParams)
	out.ReturnFunctionParamOwnership = cloneStrings(sig.ReturnFunctionParamOwnership)
	out.ReturnFunctionEffects = cloneStrings(sig.ReturnFunctionEffects)
	out.ReturnFunctionCaptures = cloneClosureCaptures(sig.ReturnFunctionCaptures)
	out.ReturnFunctionFields = cloneFunctionFieldMap(sig.ReturnFunctionFields)
	out.ReturnEnumPayloadFunctions = cloneFunctionFieldMap(
		sig.ReturnEnumPayloadFunctions,
	)
	out.ReturnEnumPayloadFields = cloneFunctionFieldMap(sig.ReturnEnumPayloadFields)
	out.CallableContract = cloneCallableValueContractPtr(sig.CallableContract)
	out.ReturnRegionSummary = cloneRegionSummary(sig.ReturnRegionSummary)
	out.ReturnResourceSummary = cloneResourceSummary(sig.ReturnResourceSummary)
	out.ReturnOwnerSummary = cloneResourceSummary(sig.ReturnOwnerSummary)
	out.ReturnReleaseDescriptor = cloneReleaseDescriptorRef(
		sig.ReturnReleaseDescriptor,
	)
	out.ThrowResourceSummary = cloneResourceSummary(sig.ThrowResourceSummary)
	out.ThrowReleaseDescriptor = cloneReleaseDescriptorRef(sig.ThrowReleaseDescriptor)
	out.InoutSliceOwnerSummary = cloneInoutSliceOwnerSummary(
		sig.InoutSliceOwnerSummary,
	)
	out.Effects = cloneStrings(sig.Effects)
	out.ActorStateDescriptor = CloneActorStateDescriptorV1(sig.ActorStateDescriptor)
	out.SurfaceTextIntrinsicV1 = runtimeabi.CloneSurfaceTextIntrinsicCertificateV1(
		sig.SurfaceTextIntrinsicV1,
	)
	if sig.Privacy != nil {
		privacy := cloneFunctionPrivacySummaryV1(*sig.Privacy)
		out.Privacy = &privacy
	}
	return out
}

func validateContractSignatureMatchesFuncSig(
	name string,
	sig FuncSig,
	contract FunctionContractV1,
) error {
	if sig.Generic != contract.Generic {
		return fmt.Errorf("%s: contract generic marker mismatch", name)
	}
	if sig.GenericArity != contract.GenericArity {
		return fmt.Errorf("%s: contract generic arity mismatch", name)
	}
	if sig.Public != contract.Public {
		return fmt.Errorf("%s: contract public marker mismatch", name)
	}
	if len(sig.ParamTypes) != len(contract.Params) {
		return fmt.Errorf("%s: contract parameter count = %d, declaration has %d",
			name,
			len(contract.Params),
			len(sig.ParamTypes),
		)
	}
	for i, param := range contract.Params {
		if stringAt(sig.ParamNames, i) != param.Name {
			return fmt.Errorf("%s: contract parameter %d name %q, declaration has %q",
				name,
				i,
				param.Name,
				stringAt(sig.ParamNames, i),
			)
		}
		if sig.ParamTypes[i] != param.Type {
			return fmt.Errorf("%s: contract parameter %s type %q, declaration has %q",
				name,
				param.Name,
				param.Type,
				sig.ParamTypes[i],
			)
		}
		if normalizeOwnership(
			stringAt(sig.ParamOwnership, i),
		) != normalizeOwnership(
			param.Ownership,
		) {
			return fmt.Errorf(
				"%s: contract parameter %s ownership %q, declaration has %q",
				name,
				param.Name,
				param.Ownership,
				stringAt(sig.ParamOwnership, i),
			)
		}
	}
	if sig.ReturnType != contract.Result.Type {
		return fmt.Errorf("%s: contract result type %q, declaration has %q",
			name,
			contract.Result.Type,
			sig.ReturnType,
		)
	}
	if normalizeOwnership(
		sig.ReturnOwnership,
	) != normalizeOwnership(
		contract.Result.Ownership,
	) {
		return fmt.Errorf("%s: contract result ownership %q, declaration has %q",
			name,
			contract.Result.Ownership,
			sig.ReturnOwnership,
		)
	}
	throwsType := ""
	if contract.Throws != nil {
		throwsType = contract.Throws.Type
	}
	if sig.ThrowsType != throwsType {
		return fmt.Errorf("%s: contract throws type %q, declaration has %q",
			name,
			throwsType,
			sig.ThrowsType,
		)
	}
	if sig.Async != contract.Async {
		return fmt.Errorf("%s: contract async marker mismatch", name)
	}
	if !stringSlicesEqual(
		sortedEffectsCopy(sig.Effects),
		sortedEffectsCopy(contract.Effects),
	) {
		return fmt.Errorf("%s: contract declared effects mismatch", name)
	}
	if !actorTaskFunctionContractMatchesFuncSigV1(sig, contract.ActorTask) {
		return fmt.Errorf("%s: contract Actor/Task identity mismatch", name)
	}
	if (sig.SurfaceTextIntrinsicV1 == nil) != (contract.SurfaceTextIntrinsicV1 == nil) ||
		sig.SurfaceTextIntrinsicV1 != nil &&
			sig.SurfaceTextIntrinsicV1.Digest != contract.SurfaceTextIntrinsicV1.Digest {
		return fmt.Errorf("%s: contract Surface Text intrinsic identity mismatch", name)
	}
	return nil
}

func applyResultContractToFuncSig(sig *FuncSig, result ResultContractV1) {
	sig.ReturnRegionParam = SummaryParamNone
	sig.ReturnRegionSummary = nil
	if result.RegionUnknown {
		sig.ReturnRegionParam = SummaryParamUnknown
	} else if len(result.RegionSummary) > 0 {
		sig.ReturnRegionSummary = ReturnRegionSummary(sortedIntMap(result.RegionSummary))
		if param, ok := result.RegionSummary[""]; ok {
			sig.ReturnRegionParam = param
		}
	}
	sig.ReturnResourceParam = SummaryParamNone
	sig.ReturnResourcePath = ""
	sig.ReturnResourceSummary = nil
	sig.ReturnOwnerSummary = contractResourceSummary(result.OwnerSummary)
	sig.ReturnReleaseDescriptor = cloneReleaseDescriptorRef(result.ReleaseDescriptor)
	if result.ResourceUnknown {
		sig.ReturnResourceParam = SummaryParamUnknown
	} else if len(result.ResourceSummary) > 0 {
		sig.ReturnResourceSummary = contractResourceSummary(result.ResourceSummary)
		if provenances := result.ResourceSummary[""]; len(provenances) == 1 {
			sig.ReturnResourceParam = provenances[0].ParamIndex
			sig.ReturnResourcePath = provenances[0].ParamPath
		}
	}
	if result.Callable == nil {
		sig.ReturnFunctionSymbol = ""
		sig.ReturnFunctionParamName = ""
		sig.ReturnFunctionCaptures = nil
		sig.ReturnFunctionTouchesMutableGlobals = false
		sig.ReturnFunctionEscapeKind = ""
		sig.ReturnFunctionHandleValue = false
		sig.ReturnFunctionFields = nil
		sig.ReturnEnumPayloadFunctions = nil
		sig.ReturnEnumPayloadFields = nil
	}
}

func applyCallableValueContractToReturn(
	sig *FuncSig,
	callable CallableValueContractV1,
) {
	sig.ReturnFunctionType = true
	sig.ReturnFunctionParams = cloneStrings(callable.ParamTypes)
	sig.ReturnFunctionParamOwnership = unnormalizeOwnershipSlice(
		callable.ParamOwnership,
	)
	sig.ReturnFunctionReturn = callable.ReturnType
	sig.ReturnFunctionReturnOwnership = unnormalizeOwnership(callable.ReturnOwnership)
	sig.ReturnFunctionThrows = callable.ThrowsType
	sig.ReturnFunctionEffects = sortedEffectsCopy(callable.Effects)
	sig.ReturnFunctionSymbol = callable.Symbol
	sig.ReturnFunctionParamName = callable.ParamName
	sig.ReturnFunctionCaptures = contractCaptures(callable.Captures)
	sig.ReturnFunctionTouchesMutableGlobals = callable.TouchesMutableGlobals
	sig.ReturnFunctionEscapeKind = CallableEscapeKind(callable.EscapeKind)
	sig.ReturnFunctionHandleValue = callable.HandleValue
	if callable.HandleValue {
		sig.ReturnSlots = CallableHandleSlotCount
	}
	sig.ReturnFunctionFields = contractFunctionFieldMap(callable.Fields)
	sig.ReturnEnumPayloadFunctions = contractFunctionFieldMap(
		callable.EnumPayloadFunctions,
	)
	sig.ReturnEnumPayloadFields = contractFunctionFieldMap(callable.EnumPayloadFields)
}

func contractParamNames(params []ParamContractV1) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		out = append(out, param.Name)
	}
	return out
}

func contractParamTypes(params []ParamContractV1) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		out = append(out, param.Type)
	}
	return out
}

func contractParamOwnership(params []ParamContractV1) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		out = append(out, unnormalizeOwnership(param.Ownership))
	}
	return out
}

func contractParamReleaseDescriptors(
	params []ParamContractV1,
) []*releasecontract.ReleaseDescriptorRefV1 {
	if len(params) == 0 {
		return nil
	}
	out := make([]*releasecontract.ReleaseDescriptorRefV1, len(params))
	any := false
	for i := range params {
		out[i] = cloneReleaseDescriptorRef(params[i].ReleaseDescriptor)
		any = any || out[i] != nil
	}
	if !any {
		return nil
	}
	return out
}

func releaseDescriptorRefAt(
	refs []*releasecontract.ReleaseDescriptorRefV1,
	index int,
) *releasecontract.ReleaseDescriptorRefV1 {
	if index < 0 || index >= len(refs) {
		return nil
	}
	return refs[index]
}

func cloneReleaseDescriptorRef(
	ref *releasecontract.ReleaseDescriptorRefV1,
) *releasecontract.ReleaseDescriptorRefV1 {
	if ref == nil {
		return nil
	}
	out := *ref
	if ref.TypeParamIndex != nil {
		index := *ref.TypeParamIndex
		out.TypeParamIndex = &index
	}
	return &out
}

func cloneReleaseDescriptorRefs(
	refs []*releasecontract.ReleaseDescriptorRefV1,
) []*releasecontract.ReleaseDescriptorRefV1 {
	if refs == nil {
		return nil
	}
	out := make([]*releasecontract.ReleaseDescriptorRefV1, len(refs))
	for i := range refs {
		out[i] = cloneReleaseDescriptorRef(refs[i])
	}
	return out
}

func contractResourceSummary(in map[string][]ResourceProvenance) ReturnResourceSummary {
	if len(in) == 0 {
		return nil
	}
	out := make(ReturnResourceSummary, len(in))
	for key, provenances := range in {
		out[key] = append([]ResourceProvenance(nil), provenances...)
	}
	return out
}

func contractCaptures(in []ClosureCaptureContractV1) []frontend.ClosureCapture {
	if len(in) == 0 {
		return nil
	}
	out := make([]frontend.ClosureCapture, 0, len(in))
	for _, capture := range in {
		out = append(out, frontend.ClosureCapture{
			Name:    capture.Name,
			Type:    frontend.TypeRef{Name: capture.Type},
			Mutable: capture.Mutable,
		})
	}
	return out
}

func contractFunctionFieldMap(
	in map[string]FunctionFieldContractV1,
) map[string]FunctionFieldInfo {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]FunctionFieldInfo, len(in))
	for key, field := range in {
		out[key] = FunctionFieldInfo{
			FunctionValue:                 field.Symbol,
			FunctionParamName:             field.ParamName,
			FunctionCaptures:              contractCaptures(field.Captures),
			FunctionEscapeCaptures:        contractCaptures(field.EscapeCaptures),
			FunctionTouchesMutableGlobals: field.TouchesMutableGlobals,
			FunctionReturnSnapshotAlias:   field.ReturnSnapshotAlias,
			FunctionDirectSnapshotAlias:   field.DirectSnapshotAlias,
			FunctionEscapeKind:            CallableEscapeKind(field.EscapeKind),
			FunctionHandleValue:           field.HandleValue,
			FunctionParamTypes:            cloneStrings(field.ParamTypes),
			FunctionParamOwnership: unnormalizeOwnershipSlice(
				field.ParamOwnership,
			),
			FunctionReturnType:      field.ReturnType,
			FunctionReturnOwnership: unnormalizeOwnership(field.ReturnOwnership),
			FunctionThrowsType:      field.ThrowsType,
			FunctionEffects:         sortedEffectsCopy(field.Effects),
		}
	}
	return out
}

func validateDigestFormat(digest string) error {
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		return fmt.Errorf("invalid function contract digest %q", digest)
	}
	if _, err := hex.DecodeString(strings.TrimPrefix(digest, "sha256:")); err != nil {
		return fmt.Errorf("invalid function contract digest %q: %w", digest, err)
	}
	return nil
}

func validateReleaseDescriptorRef(
	name string,
	ref releasecontract.ReleaseDescriptorRefV1,
	genericArity int,
) error {
	switch ref.Kind {
	case releasecontract.DescriptorRefConcrete:
		if ref.TypeParamIndex != nil {
			return fmt.Errorf("%s concrete ref cannot carry type_param_index", name)
		}
		if !strings.HasPrefix(ref.DescriptorID, releasecontract.ReleaseDescriptorDigestPrefix) ||
			len(ref.DescriptorID) != len(releasecontract.ReleaseDescriptorDigestPrefix)+64 {
			return fmt.Errorf("%s has invalid descriptor_id %q", name, ref.DescriptorID)
		}
		if _, err := hex.DecodeString(
			strings.TrimPrefix(ref.DescriptorID, releasecontract.ReleaseDescriptorDigestPrefix),
		); err != nil {
			return fmt.Errorf("%s has invalid descriptor_id %q: %w", name, ref.DescriptorID, err)
		}
	case releasecontract.DescriptorRefTypeParam:
		if genericArity <= 0 {
			return fmt.Errorf("%s type-param ref requires a generic function", name)
		}
		if ref.DescriptorID != "" {
			return fmt.Errorf("%s type-param ref cannot carry descriptor_id", name)
		}
		if ref.TypeParamIndex == nil || *ref.TypeParamIndex < 0 {
			return fmt.Errorf("%s has invalid type_param_index", name)
		}
		if *ref.TypeParamIndex >= genericArity {
			return fmt.Errorf(
				"%s type_param_index %d is outside generic arity %d",
				name,
				*ref.TypeParamIndex,
				genericArity,
			)
		}
	default:
		return fmt.Errorf("%s has invalid descriptor ref kind %q", name, ref.Kind)
	}
	return nil
}

func validateGenericArity(scope string, generic bool, arity int) error {
	if arity < 0 {
		return fmt.Errorf("%s: generic arity must be non-negative", scope)
	}
	if generic && arity == 0 {
		return fmt.Errorf("%s: generic function requires positive generic arity", scope)
	}
	if !generic && arity != 0 {
		return fmt.Errorf("%s: non-generic function requires generic arity 0", scope)
	}
	return nil
}

func unnormalizeOwnership(ownership string) string {
	if ownership == "owned" {
		return ""
	}
	return ownership
}

func unnormalizeOwnershipSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	for i, ownership := range in {
		out[i] = unnormalizeOwnership(ownership)
	}
	return out
}

func stringSlicesEqual(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func projectParams(sig FuncSig) []ParamContractV1 {
	out := make([]ParamContractV1, 0, len(sig.ParamTypes))
	for i, typ := range sig.ParamTypes {
		param := ParamContractV1{
			Name:      stringAt(sig.ParamNames, i),
			Type:      typ,
			Ownership: normalizeOwnership(stringAt(sig.ParamOwnership, i)),
			ReleaseDescriptor: cloneReleaseDescriptorRef(
				releaseDescriptorRefAt(sig.ParamReleaseDescriptors, i),
			),
		}
		if paramFunctionTypeAt(sig, i) {
			callable := paramCallableType(sig, i)
			param.Callable = &callable
		}
		out = append(out, param)
	}
	return out
}

func projectReturnCallable(sig FuncSig) *CallableValueContractV1 {
	if !sig.ReturnFunctionType &&
		sig.ReturnFunctionSymbol == "" &&
		len(sig.ReturnFunctionCaptures) == 0 &&
		len(sig.ReturnFunctionFields) == 0 &&
		len(sig.ReturnEnumPayloadFunctions) == 0 &&
		len(sig.ReturnEnumPayloadFields) == 0 {
		return nil
	}
	out := CallableValueContractV1{
		CallableTypeContractV1: returnCallableType(sig),
		Symbol:                 sig.ReturnFunctionSymbol,
		ParamName:              sig.ReturnFunctionParamName,
		Captures:               projectCaptures(sig.ReturnFunctionCaptures),
		TouchesMutableGlobals:  sig.ReturnFunctionTouchesMutableGlobals,
		EscapeKind:             string(sig.ReturnFunctionEscapeKind),
		HandleValue:            sig.ReturnFunctionHandleValue,
		Fields:                 projectFunctionFieldMap(sig.ReturnFunctionFields),
		EnumPayloadFunctions:   projectFunctionFieldMap(sig.ReturnEnumPayloadFunctions),
		EnumPayloadFields:      projectFunctionFieldMap(sig.ReturnEnumPayloadFields),
	}
	return &out
}

func projectThrows(sig FuncSig) *ThrowsContractV1 {
	if sig.ThrowsType == "" && len(sig.ThrowResourceSummary) == 0 {
		return nil
	}
	return &ThrowsContractV1{
		Type:              sig.ThrowsType,
		ResourceSummary:   cloneSortedResourceSummary(sig.ThrowResourceSummary),
		ReleaseDescriptor: cloneReleaseDescriptorRef(sig.ThrowReleaseDescriptor),
	}
}

func projectRegionSummary(sig FuncSig) map[string]int {
	out := cloneRegionSummary(sig.ReturnRegionSummary)
	if len(out) == 0 && sig.ReturnRegionParam >= 0 {
		out = map[string]int{"": sig.ReturnRegionParam}
	}
	return sortedIntMap(out)
}

func projectResourceSummary(sig FuncSig) map[string][]ResourceProvenance {
	out := cloneResourceSummary(sig.ReturnResourceSummary)
	if len(out) == 0 && sig.ReturnResourceParam >= 0 {
		out = ReturnResourceSummary{
			sig.ReturnResourcePath: {
				{
					ParamIndex: sig.ReturnResourceParam,
					ParamPath:  sig.ReturnResourcePath,
				},
			},
		}
	}
	return cloneSortedResourceSummary(out)
}

func paramCallableType(sig FuncSig, i int) CallableTypeContractV1 {
	return CallableTypeContractV1{
		ParamTypes: cloneStrings(stringSliceAt(sig.ParamFunctionParams, i)),
		ParamOwnership: normalizeOwnershipSlice(
			stringSliceAt(sig.ParamFunctionOwnership, i),
		),
		ReturnType: stringAt(sig.ParamFunctionReturns, i),
		ReturnOwnership: normalizeOwnership(
			stringAt(sig.ParamFunctionReturnOwnership, i),
		),
		ThrowsType: stringAt(sig.ParamFunctionThrows, i),
		Effects:    sortedEffectsCopy(stringSliceAt(sig.ParamFunctionEffects, i)),
	}
}

func returnCallableType(sig FuncSig) CallableTypeContractV1 {
	return CallableTypeContractV1{
		ParamTypes:      cloneStrings(sig.ReturnFunctionParams),
		ParamOwnership:  normalizeOwnershipSlice(sig.ReturnFunctionParamOwnership),
		ReturnType:      sig.ReturnFunctionReturn,
		ReturnOwnership: normalizeOwnership(sig.ReturnFunctionReturnOwnership),
		ThrowsType:      sig.ReturnFunctionThrows,
		Effects:         sortedEffectsCopy(sig.ReturnFunctionEffects),
	}
}

func projectFunctionFieldMap(
	in map[string]FunctionFieldInfo,
) map[string]FunctionFieldContractV1 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]FunctionFieldContractV1, len(in))
	for key, info := range in {
		out[key] = FunctionFieldContractV1{
			CallableTypeContractV1: CallableTypeContractV1{
				ParamTypes:      cloneStrings(info.FunctionParamTypes),
				ParamOwnership:  normalizeOwnershipSlice(info.FunctionParamOwnership),
				ReturnType:      info.FunctionReturnType,
				ReturnOwnership: normalizeOwnership(info.FunctionReturnOwnership),
				ThrowsType:      info.FunctionThrowsType,
				Effects:         sortedEffectsCopy(info.FunctionEffects),
			},
			Symbol:                info.FunctionValue,
			ParamName:             info.FunctionParamName,
			Captures:              projectCaptures(info.FunctionCaptures),
			EscapeCaptures:        projectCaptures(info.FunctionEscapeCaptures),
			TouchesMutableGlobals: info.FunctionTouchesMutableGlobals,
			ReturnSnapshotAlias:   info.FunctionReturnSnapshotAlias,
			DirectSnapshotAlias:   info.FunctionDirectSnapshotAlias,
			EscapeKind:            string(info.FunctionEscapeKind),
			HandleValue:           info.FunctionHandleValue,
		}
	}
	return out
}

func projectCaptures(in []frontend.ClosureCapture) []ClosureCaptureContractV1 {
	if len(in) == 0 {
		return nil
	}
	out := make([]ClosureCaptureContractV1, 0, len(in))
	for _, capture := range in {
		out = append(out, ClosureCaptureContractV1{
			Name:    capture.Name,
			Type:    captureTypeName(capture.Type),
			Mutable: capture.Mutable,
		})
	}
	return out
}

// functionContractDigestPayload is what the digest of a function contract
// covers.
type functionContractDigestPayload struct {
	Schema                      string
	Name                        string
	Generic                     bool
	GenericArity                int
	Public                      bool
	Params                      []ParamContractV1
	Result                      ResultContractV1
	Throws                      *ThrowsContractV1
	Async                       bool
	Effects                     []string
	Policy                      FunctionPolicyContractV1
	TouchesMutableGlobals       bool
	ActorTask                   *ActorTaskFunctionContractV1
	SurfaceTextIntrinsicV1      *surfaceTextCertificateV1 `json:"SurfaceTextIntrinsicV1,omitempty"`
	Privacy                     FunctionPrivacySummaryV1
	ReleaseLifecycleUnsupported string
	InoutSliceOwnerSummary      map[int]ReturnResourceSummary
}

func functionContractDigestPayloadOf(
	contract FunctionContractV1,
) functionContractDigestPayload {
	return functionContractDigestPayload{
		Schema:                      contract.Schema,
		Name:                        contract.Name,
		Generic:                     contract.Generic,
		GenericArity:                contract.GenericArity,
		Public:                      contract.Public,
		Params:                      contract.Params,
		Result:                      contract.Result,
		Throws:                      contract.Throws,
		Async:                       contract.Async,
		Effects:                     contract.Effects,
		Policy:                      contract.Policy,
		TouchesMutableGlobals:       contract.TouchesMutableGlobals,
		ActorTask:                   contract.ActorTask,
		SurfaceTextIntrinsicV1:      contract.SurfaceTextIntrinsicV1,
		Privacy:                     contract.Privacy,
		ReleaseLifecycleUnsupported: contract.ReleaseLifecycleUnsupported,
		InoutSliceOwnerSummary:      contract.InoutSliceOwnerSummary,
	}
}

func functionContractDigest(contract FunctionContractV1) (string, error) {
	payload := functionContractDigestPayloadOf(contract)
	sum, err := jsonexact.SHA256("", &payload)
	if err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func validateOptionalParamLen(name string, got, want int) error {
	if got == 0 || got == want {
		return nil
	}
	return fmt.Errorf("%s length = %d, want 0 or %d", name, got, want)
}

func validateOwnership(name string, index int, ownership string) error {
	if err := validateOwnershipValue(name, ownership); err != nil {
		return fmt.Errorf("%s[%d]: %w", name, index, err)
	}
	return nil
}

func validateOwnershipValue(name, ownership string) error {
	switch ownership {
	case "", "owned", "borrow", "inout", "consume":
		return nil
	default:
		return fmt.Errorf("%s has unknown ownership marker %q", name, ownership)
	}
}

func normalizeOwnership(ownership string) string {
	if ownership == "" {
		return "owned"
	}
	return ownership
}

func normalizeOwnershipSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	for i, ownership := range in {
		out[i] = normalizeOwnership(ownership)
	}
	return out
}

func validateEffects(name string, effects []string) error {
	seen := map[string]struct{}{}
	for _, effect := range effects {
		if _, ok := canonicalContractEffects[effect]; !ok {
			return fmt.Errorf("%s contains non-canonical effect %q", name, effect)
		}
		if _, ok := seen[effect]; ok {
			return fmt.Errorf("%s contains duplicate effect %q", name, effect)
		}
		seen[effect] = struct{}{}
	}
	return nil
}

func sortedEffectsCopy(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := cloneStrings(in)
	sort.Strings(out)
	return out
}

func validateSummaryParam(name string, param, paramCount int) error {
	if param == SummaryParamNone || param == SummaryParamUnknown {
		return nil
	}
	if param >= 0 && param < paramCount {
		return nil
	}
	return fmt.Errorf("%s has invalid parameter index %d", name, param)
}

func validateRegionSummary(
	name string,
	summary ReturnRegionSummary,
	paramCount int,
) error {
	for path, param := range summary {
		if err := validateSummaryPath(name, path); err != nil {
			return err
		}
		if param < 0 || param >= paramCount {
			return fmt.Errorf(
				"%s[%q] has invalid parameter index %d",
				name,
				path,
				param,
			)
		}
	}
	return nil
}

func validateResourceSummary(
	name string,
	summary ReturnResourceSummary,
	paramCount int,
) error {
	for path, provenances := range summary {
		if err := validateSummaryPath(name, path); err != nil {
			return err
		}
		seen := map[ResourceProvenance]struct{}{}
		for _, provenance := range provenances {
			if provenance.ParamIndex < 0 || provenance.ParamIndex >= paramCount {
				return fmt.Errorf(
					"%s[%q] has invalid parameter index %d",
					name,
					path,
					provenance.ParamIndex,
				)
			}
			if err := validateSummaryPath(name, provenance.ParamPath); err != nil {
				return err
			}
			if _, ok := seen[provenance]; ok {
				return fmt.Errorf(
					"%s[%q] contains duplicate provenance %#v",
					name,
					path,
					provenance,
				)
			}
			seen[provenance] = struct{}{}
		}
	}
	return nil
}

func validateInoutSliceOwnerSummary(
	name string,
	summaries map[int]ReturnResourceSummary,
	ownership []string,
	paramCount int,
) error {
	for destination, summary := range summaries {
		if destination < 0 || destination >= paramCount {
			return fmt.Errorf("%s has invalid destination parameter %d", name, destination)
		}
		if destination >= len(ownership) || ownership[destination] != "inout" {
			return fmt.Errorf("%s destination parameter %d is not inout", name, destination)
		}
		for path, provenances := range summary {
			if err := validateSummaryPath(name, path); err != nil {
				return err
			}
			seen := map[ResourceProvenance]struct{}{}
			for _, provenance := range provenances {
				if provenance.ParamIndex != SummaryParamNone &&
					provenance.ParamIndex != SummaryParamUnknown &&
					(provenance.ParamIndex < 0 || provenance.ParamIndex >= paramCount) {
					return fmt.Errorf(
						"%s[%d][%q] has invalid source parameter %d",
						name,
						destination,
						path,
						provenance.ParamIndex,
					)
				}
				if provenance.ParamIndex < 0 && provenance.ParamPath != "" {
					return fmt.Errorf(
						"%s[%d][%q] marker source cannot have path %q",
						name,
						destination,
						path,
						provenance.ParamPath,
					)
				}
				if err := validateSummaryPath(name, provenance.ParamPath); err != nil {
					return err
				}
				if _, duplicate := seen[provenance]; duplicate {
					return fmt.Errorf(
						"%s[%d][%q] contains duplicate provenance %#v",
						name,
						destination,
						path,
						provenance,
					)
				}
				seen[provenance] = struct{}{}
			}
		}
	}
	return nil
}

func validateSummaryPath(name, path string) error {
	if path == "" {
		return nil
	}
	if strings.HasPrefix(path, ".") ||
		strings.HasSuffix(path, ".") ||
		strings.Contains(path, "..") ||
		strings.Contains(path, " ") {
		return fmt.Errorf("%s has non-canonical path %q", name, path)
	}
	return nil
}

func validateCallableType(name string, callable CallableTypeContractV1) error {
	paramCount := len(callable.ParamTypes)
	if len(callable.ParamOwnership) != 0 && len(callable.ParamOwnership) != paramCount {
		return fmt.Errorf(
			"%s ParamOwnership length = %d, want 0 or %d",
			name,
			len(callable.ParamOwnership),
			paramCount,
		)
	}
	for i, ownership := range callable.ParamOwnership {
		if err := validateOwnership(name+".ParamOwnership", i, ownership); err != nil {
			return err
		}
	}
	if err := validateOwnershipValue(name+".ReturnOwnership", callable.ReturnOwnership); err != nil {
		return err
	}
	if err := validateEffects(name+".Effects", callable.Effects); err != nil {
		return err
	}
	return nil
}

func validateCallableEscape(name string, kind CallableEscapeKind, handle bool) error {
	if kind == "" && !handle {
		return nil
	}
	switch kind {
	case CallableEscapeLocalSnapshot,
		CallableEscapeHeap,
		CallableEscapeGlobal,
		CallableEscapeThread:
		return nil
	default:
		return fmt.Errorf("%s has unsupported callable escape kind %q", name, kind)
	}
}

func validateFunctionFieldMap(name string, fields map[string]FunctionFieldInfo) error {
	for key, field := range fields {
		if key == "" || strings.Contains(key, "..") || strings.Contains(key, " ") {
			return fmt.Errorf("%s has non-canonical key %q", name, key)
		}
		callable := CallableTypeContractV1{
			ParamTypes:      field.FunctionParamTypes,
			ParamOwnership:  field.FunctionParamOwnership,
			ReturnType:      field.FunctionReturnType,
			ReturnOwnership: field.FunctionReturnOwnership,
			ThrowsType:      field.FunctionThrowsType,
			Effects:         field.FunctionEffects,
		}
		if err := validateCallableType(name+"["+key+"]", callable); err != nil {
			return err
		}
		if field.FunctionHandleValue {
			if err := validateCallableEscape(name+"["+key+"]", field.FunctionEscapeKind, true); err != nil {
				return err
			}
		} else if field.FunctionEscapeKind != "" {
			if err := validateCallableEscape(name+"["+key+"]", field.FunctionEscapeKind, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func paramFunctionTypeAt(sig FuncSig, i int) bool {
	return boolAt(sig.ParamFunctionTypes, i)
}

func boolAt(in []bool, i int) bool {
	if i < 0 || i >= len(in) {
		return false
	}
	return in[i]
}

func stringAt(in []string, i int) string {
	if i < 0 || i >= len(in) {
		return ""
	}
	return in[i]
}

func stringSliceAt(in [][]string, i int) []string {
	if i < 0 || i >= len(in) {
		return nil
	}
	return in[i]
}

func captureTypeName(ref frontend.TypeRef) string {
	if ref.Name != "" {
		return ref.Name
	}
	if ref.Kind == frontend.TypeRefFunction {
		return "fn"
	}
	return ""
}

func cloneStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return append([]string(nil), in...)
}

func cloneBools(in []bool) []bool {
	if len(in) == 0 {
		return nil
	}
	return append([]bool(nil), in...)
}

func cloneStringSlices(in [][]string) [][]string {
	if len(in) == 0 {
		return nil
	}
	out := make([][]string, len(in))
	for i := range in {
		out[i] = cloneStrings(in[i])
	}
	return out
}

func cloneClosureCaptures(in []frontend.ClosureCapture) []frontend.ClosureCapture {
	if len(in) == 0 {
		return nil
	}
	return append([]frontend.ClosureCapture(nil), in...)
}

func cloneFunctionFieldMap(
	in map[string]FunctionFieldInfo,
) map[string]FunctionFieldInfo {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]FunctionFieldInfo, len(in))
	for key, info := range in {
		out[key] = cloneFunctionFieldInfo(info)
	}
	return out
}

func cloneFunctionFieldInfo(info FunctionFieldInfo) FunctionFieldInfo {
	out := info
	out.FunctionCaptures = cloneClosureCaptures(info.FunctionCaptures)
	out.FunctionEscapeCaptures = cloneClosureCaptures(info.FunctionEscapeCaptures)
	out.FunctionParamTypes = cloneStrings(info.FunctionParamTypes)
	out.FunctionParamOwnership = cloneStrings(info.FunctionParamOwnership)
	out.FunctionEffects = cloneStrings(info.FunctionEffects)
	out.CallableContract = cloneCallableValueContractPtr(info.CallableContract)
	return out
}

func cloneCallableValueContractPtr(
	in *CallableValueContractV1,
) *CallableValueContractV1 {
	if in == nil {
		return nil
	}
	out := *in
	out.ParamTypes = cloneStrings(in.ParamTypes)
	out.ParamOwnership = cloneStrings(in.ParamOwnership)
	out.Effects = cloneStrings(in.Effects)
	out.Captures = cloneClosureCaptureContracts(in.Captures)
	out.EscapeCaptures = cloneClosureCaptureContracts(in.EscapeCaptures)
	out.Fields = cloneFunctionFieldContractMap(in.Fields)
	out.EnumPayloadFunctions = cloneFunctionFieldContractMap(in.EnumPayloadFunctions)
	out.EnumPayloadFields = cloneFunctionFieldContractMap(in.EnumPayloadFields)
	return &out
}

func cloneClosureCaptureContracts(
	in []ClosureCaptureContractV1,
) []ClosureCaptureContractV1 {
	if len(in) == 0 {
		return nil
	}
	return append([]ClosureCaptureContractV1(nil), in...)
}

func cloneFunctionFieldContractMap(
	in map[string]FunctionFieldContractV1,
) map[string]FunctionFieldContractV1 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]FunctionFieldContractV1, len(in))
	for key, value := range in {
		clone := value
		clone.ParamTypes = cloneStrings(value.ParamTypes)
		clone.ParamOwnership = cloneStrings(value.ParamOwnership)
		clone.Effects = cloneStrings(value.Effects)
		clone.Captures = cloneClosureCaptureContracts(value.Captures)
		clone.EscapeCaptures = cloneClosureCaptureContracts(value.EscapeCaptures)
		out[key] = clone
	}
	return out
}

func cloneRegionSummary(in ReturnRegionSummary) ReturnRegionSummary {
	if len(in) == 0 {
		return nil
	}
	out := make(ReturnRegionSummary, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func cloneResourceSummary(in ReturnResourceSummary) ReturnResourceSummary {
	if len(in) == 0 {
		return nil
	}
	out := make(ReturnResourceSummary, len(in))
	for key, provenances := range in {
		out[key] = append([]ResourceProvenance(nil), provenances...)
	}
	return out
}

func cloneInoutSliceOwnerSummary(
	in map[int]ReturnResourceSummary,
) map[int]ReturnResourceSummary {
	if len(in) == 0 {
		return nil
	}
	out := make(map[int]ReturnResourceSummary, len(in))
	for destination, summary := range in {
		out[destination] = cloneSortedResourceSummary(summary)
	}
	return out
}

func sortedIntMap(in map[string]int) map[string]int {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]int, len(in))
	keys := make([]string, 0, len(in))
	for key := range in {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		out[key] = in[key]
	}
	return out
}

func cloneSortedResourceSummary(
	in ReturnResourceSummary,
) map[string][]ResourceProvenance {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]ResourceProvenance, len(in))
	keys := make([]string, 0, len(in))
	for key := range in {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		provenances := append([]ResourceProvenance(nil), in[key]...)
		sort.Slice(provenances, func(i, j int) bool {
			if provenances[i].ParamIndex != provenances[j].ParamIndex {
				return provenances[i].ParamIndex < provenances[j].ParamIndex
			}
			return provenances[i].ParamPath < provenances[j].ParamPath
		})
		out[key] = provenances
	}
	return out
}

var canonicalContractEffects = map[string]struct{}{
	"actors":      {},
	"alloc":       {},
	"budget":      {},
	"capability":  {},
	"capsule.io":  {},
	"capsule.mem": {},
	"control":     {},
	"io":          {},
	"islands":     {},
	"link":        {},
	"mem":         {},
	"mmio":        {},
	"privacy":     {},
	"runtime":     {},
	"surface":     {},
	"tasks":       {},
}
