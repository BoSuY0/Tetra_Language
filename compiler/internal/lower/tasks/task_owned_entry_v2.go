package tasks

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

// OwnedEntryPlanV2 is a replayed source/physical-carrier plan. It grants no
// P68 entry permit and cannot select an executable runtime. Private fields
// prevent a caller from replacing its target or physical allocation token.
type OwnedEntryPlanV2 struct {
	target    string
	entry     runtimeabi.TaskOwnedEntryABIV2
	workerABI callabi.LinuxX64CallABIV3
}

func BuildOwnedEntryPlanV2(
	checked *semantics.CheckedProgram, target string,
) (*OwnedEntryPlanV2, error) {
	if checked == nil || target == "" {
		return nil, fmt.Errorf("task owned result v2: checked named entry is absent")
	}
	sig, ok := checked.FuncSigs[target]
	if !ok {
		return nil, fmt.Errorf("task owned result v2: unknown entry %q", target)
	}
	var source *semantics.CheckedFunc
	for i := range checked.Funcs {
		if checked.Funcs[i].Name != target {
			continue
		}
		if source != nil {
			return nil, fmt.Errorf("task owned result v2: duplicate checked entry %q", target)
		}
		source = &checked.Funcs[i]
	}
	if source == nil || !source.ExplicitMemoryRuntimeV2 {
		return nil, fmt.Errorf("task owned result v2 requires explicit --memory-runtime-v2 on linux-x64")
	}
	if len(sig.ParamTypes) != 0 || sig.ParamSlots != 0 || sig.Generic || sig.Async ||
		sig.ReturnFunctionType || len(sig.ReturnFunctionCaptures) != 0 || sig.TouchesMutableGlobals {
		return nil, fmt.Errorf(
			"task owned result v2: entry must be named, zero-capture, synchronous and parameterless")
	}
	if source.ParamSlots != sig.ParamSlots || source.ReturnType != sig.ReturnType ||
		source.ReturnOwnership != sig.ReturnOwnership || source.ReturnSlots != sig.ReturnSlots ||
		source.ThrowsType != sig.ThrowsType || source.Async != sig.Async ||
		source.TouchesMutableGlobals != sig.TouchesMutableGlobals ||
		!reflect.DeepEqual(source.Effects, sig.Effects) {
		return nil, fmt.Errorf("task owned result v2: checked entry signature changed")
	}
	if _, err := PlanOwnedResultV2(sig.ReturnType, sig.ReturnOwnership, true); err != nil {
		return nil, err
	}
	if sig.ThrowsType != "" {
		return nil, fmt.Errorf("task owned result v2: throwing entry outcome carrier is not bound")
	}
	for _, effect := range sig.Effects {
		if effect != "alloc" && effect != "mem" {
			return nil, fmt.Errorf(
				"task owned result v2: entry effect %q is not admitted by the slice carrier", effect)
		}
	}
	abi, err := physicalabi.DeriveLinuxX64FunctionV3WithOwnerTokenMode(
		target, sig, checked.Types, checked.ReleaseDescriptors, true)
	if err != nil {
		return nil, err
	}
	if abi == nil || !abi.RequiresMemDomain || abi.PhysicalParamSlots != 2 ||
		abi.MemoryDomainSlot != 0 || abi.AllocatorAuthoritySlot != 1 ||
		abi.Transport != callabi.LinuxX64ReturnRegistersV2 || abi.ResultSlotCount != 3 ||
		len(abi.ResultSlots) != 3 || abi.ResultSlots[2].Kind != callabi.LinuxX64SlotResultTokenV2 ||
		abi.ResultValueSlots != 2 || len(abi.ParamTokenSlots) != 0 || len(abi.RawPointerBounds) != 0 {
		return nil, fmt.Errorf(
			"task owned result v2: exact pointer/length/physical-token worker CallABI is absent")
	}
	entry, err := runtimeabi.BuildTaskOwnedEntryABIV2(sig.ReturnType)
	if err != nil {
		return nil, err
	}
	return &OwnedEntryPlanV2{target: target, entry: entry, workerABI: *abi}, nil
}

func (plan *OwnedEntryPlanV2) Verify(checked *semantics.CheckedProgram) error {
	if plan == nil {
		return fmt.Errorf("task owned result v2: absent entry plan")
	}
	want, err := BuildOwnedEntryPlanV2(checked, plan.target)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan, want) {
		return fmt.Errorf("task owned result v2: source or physical entry plan changed")
	}
	return nil
}

func (plan *OwnedEntryPlanV2) EntryName() string {
	if plan == nil {
		return ""
	}
	return "__tetra_task_owned_entry_v2_" + strings.TrimPrefix(
		plan.workerABI.LogicalFunctionContractDigest, "sha256:")
}

func (plan *OwnedEntryPlanV2) ABI() runtimeabi.TaskOwnedEntryABIV2 {
	if plan == nil {
		return runtimeabi.TaskOwnedEntryABIV2{}
	}
	return plan.entry
}

// LowerOwnedEntryV2 emits the concrete token-preserving entry adapter. A
// constructor-authenticated scheduler must call it with this Task's pair and
// complete generation. The context guard precedes the worker allocation. This
// adapter remains unselected until the entry permit and owner route exist.
func LowerOwnedEntryV2(
	checked *semantics.CheckedProgram, plan *OwnedEntryPlanV2,
) (ir.IRFunc, error) {
	if err := plan.Verify(checked); err != nil {
		return ir.IRFunc{}, err
	}
	owners, err := callabi.NewOwnerTokenABIContractV1(nil)
	if err != nil {
		return ir.IRFunc{}, err
	}
	entryABI, err := callabi.DeriveLinuxX64CallABIV3(callabi.LinuxX64CallABIRequestV3{
		ParamLayouts: []callabi.LinuxX64ParamLayoutV2{
			{Mode: callabi.LinuxX64ParamInputV2, InputValueSlots: 2},
		},
		ParamValueSlots: 2, ResultValueSlots: 1, RequiresMemDomain: true,
		OwnerTokens:                   owners,
		LogicalFunctionContractDigest: plan.entry.EntryDigest,
	})
	if err != nil {
		return ir.IRFunc{}, err
	}
	// params 0/1: Task pair; params 2/3: full identity. Locals 4..6:
	// physical value; 7: status. No caller birth is emitted here.
	var code []ir.IRInstr
	load := func(local int) { code = append(code, ir.IRInstr{Kind: ir.IRLoadLocal, Local: local}) }
	store := func(local int) { code = append(code, ir.IRInstr{Kind: ir.IRStoreLocal, Local: local}) }
	runtimeCall := func(name string, args, returns int) {
		code = append(code, ir.IRInstr{Kind: ir.IRCall, Name: name, ArgSlots: args, RetSlots: returns,
			RequirementUses: ir.IRRequirementActorTaskOperation})
	}
	for local := 0; local < 4; local++ {
		load(local)
	}
	runtimeCall(runtimeabi.TaskOwnedContextV2Symbol, 4, 1)
	store(7)
	load(7)
	code = append(code, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 1})
	load(7)
	code = append(code, ir.IRInstr{Kind: ir.IRReturn}, ir.IRInstr{Kind: ir.IRLabel, Label: 1})
	load(0)
	load(1)
	code = append(code, ir.IRInstr{Kind: ir.IRCall, Name: plan.target, ArgSlots: 2, RetSlots: 3,
		CallABIDigest: plan.workerABI.PhysicalDigest, LogicalCallABIDigest: plan.workerABI.LogicalDigest,
		RequiresMemDomain: true, MemoryDomainLocal: 0, AllocatorAuthorityLocal: 1})
	store(6)
	store(5)
	store(4)
	// The bounded native adapter records the token before publication and
	// releases it on every pre-commit refusal. It supplies begin/entry/publish
	// and abort; generic raw pointer IR is never used for the envelope.
	for _, local := range []int{2, 3, 4, 5, 6} {
		load(local)
	}
	runtimeCall(runtimeabi.TaskOwnedPublishSliceV2Symbol, 5, 1)
	code = append(code, ir.IRInstr{Kind: ir.IRReturn})
	return ir.IRFunc{
		Name: plan.EntryName(), ParamSlots: 4, LocalSlots: 8, ReturnSlots: 1,
		ContractDigest: plan.entry.EntryDigest, RequiresContractDigest: true,
		CallABIDigest: entryABI.PhysicalDigest, LogicalCallABIDigest: entryABI.LogicalDigest,
		RequiresCallABIDigest: true, RequiresMemDomain: true,
		MemoryDomainLocal: 0, AllocatorAuthorityLocal: 1, SourceValueBaseLocal: 2,
		ExplicitMemoryRuntimeV2: true, Instrs: code,
	}, nil
}
