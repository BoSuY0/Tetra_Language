package allocplan

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

const LoopCurrentOwnerPhysicalSchemaV1 = "tetra.allocplan.loop-current-owner-physical.v1"

// LoopCurrentOwnerPhysicalV1 describes one lower-produced loop body. Its row
// and digest do not authorize the body. VerifyLoopCurrentOwnerPhysicalIRV1
// must join it to the checked plan and the actual complete IR function.
type LoopCurrentOwnerPhysicalV1 struct {
	LiteralV2          *LiteralIslandLoopPhysicalV2    `json:"literal_v2,omitempty"`
	Schema             string                          `json:"schema"`
	SourcePlanDigest   string                          `json:"source_plan_digest"`
	ReleaseABI         string                          `json:"release_abi"`
	Module             string                          `json:"module"`
	Function           string                          `json:"function"`
	WhileSource        string                          `json:"while_source"`
	PreOptIRFuncDigest string                          `json:"pre_opt_ir_func_digest"`
	PreOptIRFuncWire   []byte                          `json:"pre_opt_ir_func_wire"`
	Root               LoopCurrentOwnerSlotTripleV1    `json:"root"`
	Scratch            LoopCurrentOwnerSlotTripleV1    `json:"scratch"`
	IndexLocal         int                             `json:"index_local"`
	LimitLocal         int                             `json:"limit_local"`
	Entry              LoopCurrentOwnerEntryPhysicalV1 `json:"entry"`
	Loop               LoopCurrentOwnerLoopPhysicalV1  `json:"loop"`
	Exit               LoopCurrentOwnerExitPhysicalV1  `json:"exit"`
	Digest             string                          `json:"digest"`
}

type LoopCurrentOwnerSlotTripleV1 struct {
	Present    int                  `json:"present"`
	Capability int                  `json:"capability"`
	Tag        int                  `json:"tag"`
	Kinds      [3]ir.IRScalarKindV1 `json:"kinds"`
}

type LoopCurrentOwnerEntryPhysicalV1 struct {
	ProducerIndex    int                   `json:"producer_index"`
	RootStoreIndices [3]int                `json:"root_store_indices"`
	ProduceRef       ir.IRReleasePlanRefV1 `json:"produce_ref"`
}

type LoopCurrentOwnerLoopPhysicalV1 struct {
	HeaderLabelIndex      int                   `json:"header_label_index"`
	HeaderLabel           int                   `json:"header_label"`
	ConditionStartIndex   int                   `json:"condition_start_index"`
	FalseJumpIndex        int                   `json:"false_jump_index"`
	BodyStartIndex        int                   `json:"body_start_index"`
	BodyProducerIndex     int                   `json:"body_producer_index"`
	ScratchStoreIndices   [3]int                `json:"scratch_store_indices"`
	GuardIndex            int                   `json:"guard_index"`
	OldDropIndex          int                   `json:"old_drop_index"`
	OldFreeIndex          int                   `json:"old_free_index"`
	TransferLoadIndex     int                   `json:"transfer_load_index"`
	ProduceStoreIndex     int                   `json:"produce_store_index"`
	RootGuardStoreIndices [2]int                `json:"root_guard_store_indices"`
	ScratchZeroIndices    [3]int                `json:"scratch_zero_indices"`
	LatchJumpIndex        int                   `json:"latch_jump_index"`
	AfterLabelIndex       int                   `json:"after_label_index"`
	AfterLabel            int                   `json:"after_label"`
	FreshProduceRef       ir.IRReleasePlanRefV1 `json:"fresh_produce_ref"`
	OldDropRef            ir.IRReleasePlanRefV1 `json:"old_drop_ref"`
	TransferRef           ir.IRReleasePlanRefV1 `json:"transfer_ref"`
	TargetProduceRef      ir.IRReleasePlanRefV1 `json:"target_produce_ref"`
}

type LoopCurrentOwnerExitPhysicalV1 struct {
	GuardIndex  int                   `json:"guard_index"`
	DropIndex   int                   `json:"drop_index"`
	FreeIndex   int                   `json:"free_index"`
	ReturnIndex int                   `json:"return_index"`
	DropRef     ir.IRReleasePlanRefV1 `json:"drop_ref"`
}

func CloneLoopCurrentOwnerPhysicalV1(in LoopCurrentOwnerPhysicalV1) LoopCurrentOwnerPhysicalV1 {
	out := in
	out.LiteralV2 = cloneLiteralIslandLoopPhysicalV2(in.LiteralV2)
	out.PreOptIRFuncWire = slices.Clone(in.PreOptIRFuncWire)
	return out
}

// LoopCurrentOwnerIRFuncDigestV1 binds the complete ordered IRFunc wire.
func LoopCurrentOwnerIRFuncDigestV1(fn ir.IRFunc) (string, error) {
	raw, err := json.Marshal(fn)
	if err != nil {
		return "", err
	}
	return LoopCurrentOwnerIRFuncWireDigestV1(raw), nil
}

// LoopCurrentOwnerIRFuncWireDigestV1 is LoopCurrentOwnerIRFuncDigestV1 for a
// caller that already holds json.Marshal(fn) as wire.
func LoopCurrentOwnerIRFuncWireDigestV1(wire []byte) string {
	return loopCurrentOwnerIRFuncWireSumDigestV1(sha256.Sum256(wire))
}

// FinalizeLoopCurrentOwnerPhysicalV1 validates row shape and computes its
// content digest. It does not verify checked source or executable behavior.
func FinalizeLoopCurrentOwnerPhysicalV1(
	in LoopCurrentOwnerPhysicalV1,
) (LoopCurrentOwnerPhysicalV1, error) {
	if in.LiteralV2 != nil {
		return finalizeLiteralIslandLoopPhysicalV2(in)
	}
	out := CloneLoopCurrentOwnerPhysicalV1(in)
	if out.Schema != LoopCurrentOwnerPhysicalSchemaV1 || out.SourcePlanDigest == "" ||
		out.ReleaseABI == "" || out.Function == "" || out.WhileSource == "" ||
		out.PreOptIRFuncDigest == "" || len(out.PreOptIRFuncWire) == 0 ||
		out.IndexLocal < 0 || out.LimitLocal < 0 ||
		!validLoopCurrentOwnerSlotTripleV1(out.Root) ||
		!validLoopCurrentOwnerSlotTripleV1(out.Scratch) ||
		!validLoopCurrentOwnerPhysicalIndicesV1(out) {
		return LoopCurrentOwnerPhysicalV1{}, fmt.Errorf("loop current owner physical: incomplete row")
	}
	wireSum := sha256.Sum256(out.PreOptIRFuncWire)
	name, decoded, canonical := loopCurrentOwnerIRFuncWiresV1.check(
		wireSum, out.PreOptIRFuncWire,
	)
	// A canonical wire is valid JSON. Any other wire is ruled on in the order
	// of the checks: JSON syntax, strict decoding and the name, canonical form.
	if !canonical && !json.Valid(out.PreOptIRFuncWire) {
		return LoopCurrentOwnerPhysicalV1{}, fmt.Errorf("loop current owner physical: incomplete row")
	}
	if !decoded || name != out.Function {
		return LoopCurrentOwnerPhysicalV1{}, fmt.Errorf(
			"loop current owner physical: invalid function wire",
		)
	}
	if !canonical {
		return LoopCurrentOwnerPhysicalV1{}, fmt.Errorf(
			"loop current owner physical: noncanonical function wire",
		)
	}
	if loopCurrentOwnerIRFuncWireSumDigestV1(wireSum) != out.PreOptIRFuncDigest {
		return LoopCurrentOwnerPhysicalV1{}, fmt.Errorf(
			"loop current owner physical: function digest changed",
		)
	}
	out.Digest = ""
	raw, err := json.Marshal(out)
	if err != nil {
		return LoopCurrentOwnerPhysicalV1{}, err
	}
	sum := sha256.Sum256(raw)
	out.Digest = "loop-current-owner-physical:sha256:" + hex.EncodeToString(sum[:])
	return out, nil
}

func validLoopCurrentOwnerSlotTripleV1(slots LoopCurrentOwnerSlotTripleV1) bool {
	if slots.Present < 0 || slots.Capability < 0 || slots.Tag < 0 ||
		slots.Present == slots.Capability || slots.Present == slots.Tag ||
		slots.Capability == slots.Tag {
		return false
	}
	return true
}

func validLoopCurrentOwnerPhysicalIndicesV1(row LoopCurrentOwnerPhysicalV1) bool {
	indices := []int{
		row.Entry.ProducerIndex,
		row.Loop.HeaderLabelIndex, row.Loop.ConditionStartIndex,
		row.Loop.FalseJumpIndex, row.Loop.BodyStartIndex,
		row.Loop.BodyProducerIndex, row.Loop.GuardIndex,
		row.Loop.OldDropIndex, row.Loop.OldFreeIndex,
		row.Loop.TransferLoadIndex, row.Loop.ProduceStoreIndex,
		row.Loop.LatchJumpIndex, row.Loop.AfterLabelIndex,
		row.Exit.GuardIndex, row.Exit.DropIndex,
		row.Exit.FreeIndex, row.Exit.ReturnIndex,
	}
	indices = append(indices, row.Entry.RootStoreIndices[:]...)
	indices = append(indices, row.Loop.ScratchStoreIndices[:]...)
	indices = append(indices, row.Loop.RootGuardStoreIndices[:]...)
	indices = append(indices, row.Loop.ScratchZeroIndices[:]...)
	for _, index := range indices {
		if index < 0 {
			return false
		}
	}
	return true
}

// VerifyLoopCurrentOwnerPhysicalRowsV1 checks row identity against the
// complete ordered logical plan. It does not prove the actual IR CFG.
func VerifyLoopCurrentOwnerPhysicalRowsV1(plan *Plan) error {
	if plan == nil {
		return fmt.Errorf("loop current owner physical: missing plan")
	}
	if err := verifyLoopCurrentOwnerPhiPlanRowsV1(plan.LoopCurrentOwnerPhisV1); err != nil {
		return err
	}
	if len(plan.LoopCurrentOwnerPhysicalV1) != len(plan.LoopCurrentOwnerPhisV1) {
		return fmt.Errorf("loop current owner physical: source and physical row counts differ")
	}
	seen := make(map[string]bool, len(plan.LoopCurrentOwnerPhysicalV1))
	for index, source := range plan.LoopCurrentOwnerPhisV1 {
		row := plan.LoopCurrentOwnerPhysicalV1[index]
		want, err := FinalizeLoopCurrentOwnerPhysicalV1(row)
		if err != nil || !reflect.DeepEqual(row, want) ||
			row.SourcePlanDigest != source.Digest ||
			row.ReleaseABI != plan.ReleaseABI ||
			row.Module != source.Source.Module ||
			row.Function != source.Source.FunctionID ||
			row.WhileSource != source.Source.WhileSource ||
			seen[row.Function] {
			return fmt.Errorf("loop current owner physical: row %d differs from checked plan", index)
		}
		seen[row.Function] = true
	}
	return nil
}

// VerifyLoopCurrentOwnerPhysicalIRV1 independently checks the one supported
// pre-optimization CFG. A row and its full-function digest are descriptive;
// neither can authorize instructions without the Plan release/action join.
func VerifyLoopCurrentOwnerPhysicalIRV1(plan *Plan, program *ir.IRProgram) error {
	if err := VerifyLoopCurrentOwnerPhysicalRowsV1(plan); err != nil {
		return err
	}
	if program == nil {
		return fmt.Errorf("loop current owner physical: missing IR program")
	}
	if len(plan.LoopCurrentOwnerPhysicalV1) == 0 {
		return nil
	}
	// The first physical contract admits exactly one direct source loop. More
	// than one row needs a separate inter-function and caller proof.
	if len(plan.LoopCurrentOwnerPhysicalV1) != 1 ||
		len(plan.LoopCurrentOwnerPhisV1) != 1 {
		return fmt.Errorf("loop current owner physical: unsupported row count")
	}
	row := plan.LoopCurrentOwnerPhysicalV1[0]
	var actual *ir.IRFunc
	seen := make(map[string]bool, len(program.Funcs))
	for index := range program.Funcs {
		fn := &program.Funcs[index]
		if fn.Name == "" || seen[fn.Name] {
			return fmt.Errorf("loop current owner physical: duplicate or unnamed IR function")
		}
		seen[fn.Name] = true
		if fn.Name == row.Function {
			actual = fn
		}
	}
	if actual == nil {
		return fmt.Errorf("loop current owner physical: missing IR function %q", row.Function)
	}
	if err := loopCurrentOwnerPhysicalFunctionWireV1(row, *actual); err != nil {
		return err
	}
	return verifyLoopCurrentOwnerPhysicalFunctionV1(
		plan, plan.LoopCurrentOwnerPhisV1[0], row, *actual,
	)
}

func loopCurrentOwnerIRRefFromPlanV1(release ReleasePlanV1) ir.IRReleasePlanRefV1 {
	return ir.IRReleasePlanRefV1{
		PlanID: release.ID, PlanDigest: release.Digest,
		ActionID: release.ActionID, ActionSource: release.ActionSource,
		Role: string(release.Role), BindingID: release.BindingID,
		BindingDigest:    release.BindingDigest,
		DescriptorID:     release.DescriptorID,
		DescriptorAction: string(release.DescriptorAction.Kind),
		EarlyReleaseSafe: release.EarlyReleaseSafe,
	}
}

func loopCurrentOwnerPlannedRefV1(
	fn FunctionPlan, actionID, actionSource, bindingID string,
	role plir.ReleaseUseRole,
) (ir.IRReleasePlanRefV1, error) {
	var found ir.IRReleasePlanRefV1
	count := 0
	for _, release := range fn.Releases {
		if release.ActionID != actionID || release.ActionSource != actionSource ||
			release.BindingID != bindingID || release.Role != role {
			continue
		}
		if err := ValidateReleasePlanV1(release); err != nil {
			return ir.IRReleasePlanRefV1{}, err
		}
		found = loopCurrentOwnerIRRefFromPlanV1(release)
		count++
	}
	if count != 1 {
		return ir.IRReleasePlanRefV1{}, fmt.Errorf(
			"loop current owner physical: expected one %s release for %q, got %d",
			role, actionID, count,
		)
	}
	return found, nil
}

func loopCurrentOwnerExitRefV1(
	fn FunctionPlan, source, bindingID string,
) (ir.IRReleasePlanRefV1, error) {
	var found ir.IRReleasePlanRefV1
	count := 0
	for _, release := range fn.Releases {
		if release.ActionSource != source ||
			release.BindingID != bindingID || release.Role != plir.ReleaseUseDrop {
			continue
		}
		if err := ValidateReleasePlanV1(release); err != nil {
			return ir.IRReleasePlanRefV1{}, err
		}
		found = loopCurrentOwnerIRRefFromPlanV1(release)
		count++
	}
	if count != 1 {
		return ir.IRReleasePlanRefV1{}, fmt.Errorf(
			"loop current owner physical: expected one exit release, got %d", count,
		)
	}
	return found, nil
}

func verifyLoopCurrentOwnerPhysicalFunctionV1(
	plan *Plan, checked LoopCurrentOwnerPhiPlanV1,
	row LoopCurrentOwnerPhysicalV1, fn ir.IRFunc,
) error {
	if row.LiteralV2 != nil || checked.Source.LiteralV2 != nil {
		return verifyLiteralIslandLoopPhysicalFunctionV2(plan, checked, row, fn)
	}
	bad := func(reason string) error {
		return fmt.Errorf("loop current owner physical: %s: %s", row.Function, reason)
	}
	source := checked.Source
	if len(fn.Instrs) != 65 || !fn.NativeIslandCapabilityV2 ||
		fn.ExportName != "" || !fn.RequiresContractDigest ||
		fn.ContractDigest == "" ||
		!fn.RequiresMemDomain || !fn.RequiresCallABIDigest ||
		fn.CallABIDigest == "" || fn.LogicalCallABIDigest == "" ||
		fn.ParamSlots != 3 || fn.ReturnSlots != 1 ||
		fn.MemoryDomainLocal != 0 || fn.AllocatorAuthorityLocal != 1 ||
		fn.SourceValueBaseLocal != 2 || len(fn.OwnedParams) != 0 ||
		fn.LocalSlots != 12 || fn.LocalSlots != len(fn.LocalScalarKinds) ||
		fn.Policy != (ir.IRPolicy{
			BudgetLocal: -1, ConsentLocal: -1, FailLabel: -1,
		}) ||
		!slices.Equal(fn.ParamScalarKinds, []ir.IRScalarKindV1{
			ir.IRScalarI64V1, ir.IRScalarI64V1, ir.IRScalarI32V1,
		}) || !slices.Equal(fn.ReturnScalarKinds,
		[]ir.IRScalarKindV1{ir.IRScalarI32V1}) ||
		!slices.Equal(fn.LocalScalarKinds[:3], fn.ParamScalarKinds) {
		return bad("unsupported function ABI")
	}
	if row.Root != (LoopCurrentOwnerSlotTripleV1{
		Present: 5, Capability: 4, Tag: 3,
		Kinds: [3]ir.IRScalarKindV1{
			ir.IRScalarI32V1, ir.IRScalarI32V1, ir.IRScalarI32V1,
		},
	}) || row.Scratch != (LoopCurrentOwnerSlotTripleV1{
		Present: 10, Capability: 9, Tag: 8,
		Kinds: [3]ir.IRScalarKindV1{
			ir.IRScalarI32V1, ir.IRScalarI32V1, ir.IRScalarI32V1,
		},
	}) || row.IndexLocal != 6 || row.LimitLocal != 2 ||
		fn.LocalScalarKinds[3] != ir.IRScalarI32V1 ||
		fn.LocalScalarKinds[4] != ir.IRScalarI32V1 ||
		fn.LocalScalarKinds[5] != ir.IRScalarI32V1 ||
		fn.LocalScalarKinds[6] != ir.IRScalarI32V1 ||
		fn.LocalScalarKinds[8] != ir.IRScalarI32V1 ||
		fn.LocalScalarKinds[9] != ir.IRScalarI32V1 ||
		fn.LocalScalarKinds[10] != ir.IRScalarI32V1 {
		return bad("owner slot or scalar kind mismatch")
	}
	if len(source.Incoming) != 2 || source.InitialBytes <= 0 ||
		source.Transition.FreshBytes <= 0 ||
		source.InitialProduceSource == "" ||
		source.Transition.ProduceSource == "" ||
		source.Transition.AssignSource == "" ||
		!strings.HasPrefix(source.ExitCleanupSource, "return@") {
		return bad("checked action sources are incomplete")
	}
	var planned *FunctionPlan
	for index := range plan.Functions {
		if plan.Functions[index].Name != row.Function {
			continue
		}
		if planned != nil {
			return bad("duplicate function plan")
		}
		planned = &plan.Functions[index]
	}
	if planned == nil || len(planned.Releases) != 8 {
		return bad("release action set is incomplete")
	}
	type releaseRequest struct {
		action, source, binding string
		role                    plir.ReleaseUseRole
		rowRef                  ir.IRReleasePlanRefV1
	}
	requests := []releaseRequest{
		{source.Incoming[0].ProduceOpID, source.InitialProduceSource,
			source.Incoming[0].BindingID, plir.ReleaseUseProduce,
			row.Entry.ProduceRef},
		{source.Transition.FreshProduceOpID, source.Transition.ProduceSource,
			source.Transition.FreshBindingID, plir.ReleaseUseProduce,
			row.Loop.FreshProduceRef},
		{source.Transition.OldDropOpID, source.Transition.AssignSource,
			source.CurrentBindingID, plir.ReleaseUseDrop,
			row.Loop.OldDropRef},
		{source.Transition.TransferProduceOpID, source.Transition.AssignSource,
			source.Transition.FreshBindingID, plir.ReleaseUseTransfer,
			row.Loop.TransferRef},
		{source.Transition.TransferProduceOpID, source.Transition.AssignSource,
			source.Transition.TargetBindingID, plir.ReleaseUseProduce,
			row.Loop.TargetProduceRef},
	}
	for _, request := range requests {
		want, err := loopCurrentOwnerPlannedRefV1(
			*planned, request.action, request.source,
			request.binding, request.role,
		)
		if err != nil || request.rowRef != want {
			return bad("release reference differs from source plan")
		}
	}
	exitRef, err := loopCurrentOwnerExitRefV1(
		*planned, source.ExitCleanupSource, source.CurrentBindingID,
	)
	if err != nil || row.Exit.DropRef != exitRef {
		return bad("exit release differs from source plan")
	}
	return verifyLoopCurrentOwnerInstructionGrammarV1(row, source, fn)
}

// The first physical form has one predecessor-indexed loop with no other
// branch, alias, address, call, or hidden effect. Check every instruction
// field, not just the named row indices. The full wire check separately binds
// this proved body through later State and optimizer transitions.
func verifyLoopCurrentOwnerInstructionGrammarV1(
	row LoopCurrentOwnerPhysicalV1, source plir.LoopCurrentOwnerPhiV1,
	fn ir.IRFunc,
) error {
	bad := func(reason string) error {
		return fmt.Errorf("loop current owner physical: %s: %s", fn.Name, reason)
	}
	if row.Entry.ProducerIndex != 4 ||
		row.Entry.RootStoreIndices != [3]int{6, 7, 8} ||
		row.Loop.HeaderLabelIndex != 11 ||
		row.Loop.ConditionStartIndex != 12 ||
		row.Loop.FalseJumpIndex != 15 || row.Loop.BodyStartIndex != 16 ||
		row.Loop.BodyProducerIndex != 20 ||
		row.Loop.ScratchStoreIndices != [3]int{22, 23, 24} ||
		row.Loop.GuardIndex != 25 || row.Loop.OldDropIndex != 32 ||
		row.Loop.OldFreeIndex != 33 ||
		row.Loop.TransferLoadIndex != 35 ||
		row.Loop.ProduceStoreIndex != 36 ||
		row.Loop.RootGuardStoreIndices != [2]int{38, 40} ||
		row.Loop.ScratchZeroIndices != [3]int{42, 44, 46} ||
		row.Loop.LatchJumpIndex != 51 ||
		row.Loop.AfterLabelIndex != 52 ||
		row.Exit.GuardIndex != 54 || row.Exit.DropIndex != 61 ||
		row.Exit.FreeIndex != 62 || row.Exit.ReturnIndex != 64 {
		return bad("operation anchors changed")
	}
	header, dropSkip, after, exitSkip := row.Loop.HeaderLabel,
		fn.Instrs[34].Label, row.Loop.AfterLabel, fn.Instrs[63].Label
	if header < 0 || dropSkip < 0 || after < 0 || exitSkip < 0 ||
		header == dropSkip || header == after || header == exitSkip ||
		dropSkip == after || dropSkip == exitSkip || after == exitSkip {
		return bad("control labels are missing or aliased")
	}
	initialTemp, bodyTemp := fn.Instrs[2].Local, fn.Instrs[18].Local
	if initialTemp != 7 || bodyTemp <= row.Scratch.Present ||
		bodyTemp >= fn.LocalSlots ||
		fn.LocalScalarKinds[initialTemp] != ir.IRScalarI32V1 ||
		fn.LocalScalarKinds[bodyTemp] != ir.IRScalarI32V1 {
		return bad("producer size temporaries are not separate i32 locals")
	}
	for _, anchor := range []struct {
		index  int
		source string
	}{
		{0, source.InitialConstructorSource},
		{4, source.InitialProduceSource},
		{11, source.WhileSource}, {15, source.WhileSource},
		{16, source.Transition.ConstructorSource},
		{20, source.Transition.ProduceSource},
		{22, source.Transition.AssignSource},
		{25, source.Transition.AssignSource},
		{35, source.Transition.AssignSource},
		{38, source.Transition.AssignSource},
		{40, source.Transition.AssignSource},
		{51, source.WhileSource}, {52, source.WhileSource},
		{54, strings.TrimPrefix(source.ExitCleanupSource, "return@")},
		{61, strings.TrimPrefix(source.ExitCleanupSource, "return@")},
		{64, strings.TrimPrefix(source.ExitCleanupSource, "return@")},
	} {
		if anchor.source == "" ||
			frontend.FormatPos(fn.Instrs[anchor.index].Pos) != anchor.source {
			return bad(fmt.Sprintf("instruction %d lost checked source", anchor.index))
		}
	}
	// The PLIR initial source denotes the constructor expression. The three
	// aggregate stores instead carry the enclosing checked Let position.
	// Lower independently binds that exact AST Let; here they must remain one
	// earlier site on the same source line, with no store-site substitution.
	let := fn.Instrs[6].Pos
	constructor := fn.Instrs[0].Pos
	if fn.Instrs[7].Pos != let || fn.Instrs[8].Pos != let ||
		let.File == "" || let.File != constructor.File ||
		let.Line != constructor.Line || let.Col <= 0 ||
		let.Col >= constructor.Col {
		return bad("initial root stores lost checked Let site")
	}
	want := make([]ir.IRInstr, 65)
	assigned := make([]bool, len(want))
	put := func(index int, instr ir.IRInstr) {
		instr.Pos = fn.Instrs[index].Pos
		want[index] = instr
		assigned[index] = true
	}
	plain := func(index int, kind ir.IRInstrKind, local int, imm int32, label int) {
		put(index, ir.IRInstr{Kind: kind, Local: local, Imm: imm, Label: label})
	}
	drop := func(index int, kind ir.IRInstrKind, ref ir.IRReleasePlanRefV1) {
		put(index, ir.IRInstr{
			Kind: kind, LayoutID: "layout:island:v1",
			OwnershipDomain: ir.IROwnershipDomainIsland,
			ReleaseKind:     ir.IRReleaseKindIslandMappingV1,
			ReleasePlan:     ref,
		})
	}
	plain(0, ir.IRConstI32, 0, source.HeldOrdinal, 0)
	plain(1, ir.IRConstI32, 0, source.InitialBytes, 0)
	plain(2, ir.IRStoreLocal, initialTemp, 0, 0)
	plain(3, ir.IRLoadLocal, initialTemp, 0, 0)
	put(4, ir.IRInstr{
		Kind: ir.IRIslandNew, ReleasePlan: row.Entry.ProduceRef,
		RequiresMemDomain:       true,
		MemoryDomainLocal:       fn.MemoryDomainLocal,
		AllocatorAuthorityLocal: fn.AllocatorAuthorityLocal,
	})
	plain(5, ir.IRConstI32, 0, 1, 0)
	plain(6, ir.IRStoreLocal, row.Root.Present, 0, 0)
	plain(7, ir.IRStoreLocal, row.Root.Capability, 0, 0)
	plain(8, ir.IRStoreLocal, row.Root.Tag, 0, 0)
	plain(9, ir.IRConstI32, 0, 0, 0)
	plain(10, ir.IRStoreLocal, row.IndexLocal, 0, 0)
	plain(11, ir.IRLabel, 0, 0, header)
	plain(12, ir.IRLoadLocal, row.IndexLocal, 0, 0)
	plain(13, ir.IRLoadLocal, row.LimitLocal, 0, 0)
	plain(14, ir.IRCmpLtI32, 0, 0, 0)
	plain(15, ir.IRJmpIfZero, 0, 0, after)
	plain(16, ir.IRConstI32, 0, source.HeldOrdinal, 0)
	plain(17, ir.IRConstI32, 0, source.Transition.FreshBytes, 0)
	plain(18, ir.IRStoreLocal, bodyTemp, 0, 0)
	plain(19, ir.IRLoadLocal, bodyTemp, 0, 0)
	put(20, ir.IRInstr{
		Kind: ir.IRIslandNew, ReleasePlan: row.Loop.FreshProduceRef,
		RequiresMemDomain:       true,
		MemoryDomainLocal:       fn.MemoryDomainLocal,
		AllocatorAuthorityLocal: fn.AllocatorAuthorityLocal,
	})
	plain(21, ir.IRConstI32, 0, 1, 0)
	plain(22, ir.IRStoreLocal, row.Scratch.Present, 0, 0)
	plain(23, ir.IRStoreLocal, row.Scratch.Capability, 0, 0)
	plain(24, ir.IRStoreLocal, row.Scratch.Tag, 0, 0)
	plain(25, ir.IRLoadLocal, row.Root.Present, 0, 0)
	plain(26, ir.IRJmpIfZero, 0, 0, dropSkip)
	plain(27, ir.IRLoadLocal, row.Root.Tag, 0, 0)
	plain(28, ir.IRConstI32, 0, source.HeldOrdinal, 0)
	plain(29, ir.IRCmpEqI32, 0, 0, 0)
	plain(30, ir.IRJmpIfZero, 0, 0, dropSkip)
	plain(31, ir.IRLoadLocal, row.Root.Capability, 0, 0)
	drop(32, ir.IRDropOwned, row.Loop.OldDropRef)
	drop(33, ir.IRIslandFree, row.Loop.OldDropRef)
	plain(34, ir.IRLabel, 0, 0, dropSkip)
	put(35, ir.IRInstr{Kind: ir.IRLoadLocal, Local: row.Scratch.Capability,
		ReleaseTransferPlan: row.Loop.TransferRef})
	put(36, ir.IRInstr{Kind: ir.IRStoreLocal, Local: row.Root.Capability,
		ReleaseProducePlan: row.Loop.TargetProduceRef})
	plain(37, ir.IRLoadLocal, row.Scratch.Tag, 0, 0)
	plain(38, ir.IRStoreLocal, row.Root.Tag, 0, 0)
	plain(39, ir.IRLoadLocal, row.Scratch.Present, 0, 0)
	plain(40, ir.IRStoreLocal, row.Root.Present, 0, 0)
	plain(41, ir.IRConstI32, 0, 0, 0)
	plain(42, ir.IRStoreLocal, row.Scratch.Capability, 0, 0)
	plain(43, ir.IRConstI32, 0, 0, 0)
	plain(44, ir.IRStoreLocal, row.Scratch.Tag, 0, 0)
	plain(45, ir.IRConstI32, 0, 0, 0)
	plain(46, ir.IRStoreLocal, row.Scratch.Present, 0, 0)
	plain(47, ir.IRLoadLocal, row.IndexLocal, 0, 0)
	plain(48, ir.IRConstI32, 0, 1, 0)
	plain(49, ir.IRAddI32, 0, 0, 0)
	plain(50, ir.IRStoreLocal, row.IndexLocal, 0, 0)
	plain(51, ir.IRJmp, 0, 0, header)
	plain(52, ir.IRLabel, 0, 0, after)
	plain(53, ir.IRLoadLocal, row.IndexLocal, 0, 0)
	plain(54, ir.IRLoadLocal, row.Root.Present, 0, 0)
	plain(55, ir.IRJmpIfZero, 0, 0, exitSkip)
	plain(56, ir.IRLoadLocal, row.Root.Tag, 0, 0)
	plain(57, ir.IRConstI32, 0, source.HeldOrdinal, 0)
	plain(58, ir.IRCmpEqI32, 0, 0, 0)
	plain(59, ir.IRJmpIfZero, 0, 0, exitSkip)
	plain(60, ir.IRLoadLocal, row.Root.Capability, 0, 0)
	drop(61, ir.IRDropOwned, row.Exit.DropRef)
	drop(62, ir.IRIslandFree, row.Exit.DropRef)
	plain(63, ir.IRLabel, 0, 0, exitSkip)
	plain(64, ir.IRReturn, 0, 0, 0)
	for index := range want {
		if !assigned[index] || !reflect.DeepEqual(fn.Instrs[index], want[index]) {
			return bad(fmt.Sprintf("instruction %d differs from checked loop grammar", index))
		}
	}
	return nil
}

// loopCurrentOwnerPhysicalFunctionWireV1 compares the retained complete
// function wire with a separately supplied actual function. The full verifier
// must also reconstruct every path and release edge.
func loopCurrentOwnerPhysicalFunctionWireV1(row LoopCurrentOwnerPhysicalV1, fn ir.IRFunc) error {
	raw, err := json.Marshal(fn)
	if err != nil || !bytes.Equal(raw, row.PreOptIRFuncWire) {
		return fmt.Errorf("loop current owner physical: complete function changed")
	}
	if LoopCurrentOwnerIRFuncWireDigestV1(raw) != row.PreOptIRFuncDigest {
		return fmt.Errorf("loop current owner physical: function digest changed")
	}
	return nil
}
