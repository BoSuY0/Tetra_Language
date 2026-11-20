package allocplan

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/semantics/world"
)

var ErrFlatOptionalCaptureV4 = errors.New("flat optional collection capture")

type FlatOptionalCaptureLocalsV4 struct {
	Function string
	Bindings [4]string
	Backing  int
	Tokens   [4]int
}

type flatOptionalCaptureV4 struct {
	function, callee, abi string
	callerABI             string
	callerPhysicalABI     string
	conditional           bool
	retirement            plir.CollectionOptionalRetirementV4
	length                int32
	memberSize            int32
	result                int32
	leafPath              string
	slots                 [2]int32
	layout                ir.CollectionOptionalLeafV4
	make, member, move    ir.IRReleasePlanRefV1
	allocate, handoff     ir.IRReleasePlanRefV1
	birth, put            [2]ir.IRReleasePlanRefV1
	drop                  ir.IRReleasePlanRefV1
	locals                FlatOptionalCaptureLocalsV4
	mapped                bool
}

func (p *Plan) FlatOptionalCaptureBindingsV4(function string) ([4]string, bool) {
	for _, row := range p.flatOptionalCapturesV4 {
		if row.function == function {
			return row.locals.Bindings, true
		}
	}
	return [4]string{}, false
}

func (p *Plan) HasFlatOptionalCapturesV4() bool {
	return p != nil && len(p.flatOptionalCapturesV4) != 0
}

func (p *Plan) BindFlatOptionalCapturesV4(checked *semantics.CheckedProgram, prog *plir.Program) error {
	if p == nil || checked == nil || prog == nil {
		return flatOptionalErrorV4("", "missing verified executable plan")
	}
	if !hasOptionalCaptureLayoutV4(checked.Types) {
		return nil
	}
	frames := make(map[string]*semantics.CheckedFunc, len(checked.Funcs))
	required := map[string]bool{}
	for i := range checked.Funcs {
		fn := &checked.Funcs[i]
		frames[fn.Name] = fn
		for _, local := range fn.Locals {
			if semantics.IsNominalOptionalCollectionV4(checked.Types[local.TypeName]) {
				required[fn.Name] = true
				break
			}
		}
	}
	verified := make(map[string]*plir.Function, len(prog.Funcs))
	for i := range prog.Funcs {
		fn := &prog.Funcs[i]
		verified[fn.Name] = fn
	}
	for _, fn := range prog.Funcs {
		row, applicable, err := flatOptionalCaptureSourceV4(frames[fn.Name], frames, checked, fn)
		if err != nil {
			return flatOptionalErrorV4(fn.Name, err.Error())
		}
		if !applicable {
			continue
		}
		planned := functionPlanByNameFlatOptionalV4(p, fn.Name)
		if planned == nil {
			return flatOptionalErrorV4(fn.Name, "missing function release plan")
		}
		producer, producerPlan := verified[row.callee], functionPlanByNameFlatOptionalV4(p, row.callee)
		if producer == nil || producerPlan == nil || len(producer.Ops) != 2 ||
			len(producer.ReleaseBindings) != 1 || len(producer.CleanupPlan) != 0 {
			return flatOptionalErrorV4(fn.Name, "missing fresh member return plan")
		}
		allocation := producer.ReleaseBindings[0]
		birth, ret := producer.Ops[0], producer.Ops[1]
		if birth.Kind != plir.OpAllocIntent || ret.Kind != plir.OpReturn ||
			allocation.TypeName != "[]u8" || len(allocation.Tokens) != 1 ||
			allocation.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationIntent ||
			allocation.Tokens[0].Allocation.AllocationValueID != allocation.ValueID ||
			len(birth.ReleaseUses) != 1 || len(ret.ReleaseUses) != 1 {
			return flatOptionalErrorV4(fn.Name, "member return does not own one allocation")
		}
		cleanup := "cleanup:" + strconv.Itoa(fn.CleanupPlan[0].Order)
		call, first := row.operationOffsets()
		for _, action := range []struct {
			ref         *ir.IRReleasePlanRefV1
			plan        *FunctionPlan
			id, binding string
			role        plir.ReleaseUseRole
		}{
			{&row.allocate, producerPlan, birth.ID, allocation.ID, plir.ReleaseUseProduce},
			{&row.handoff, producerPlan, ret.ID, allocation.ID, plir.ReleaseUseTransfer},
			{&row.make, planned, fn.Ops[0].ID, row.locals.Bindings[0], plir.ReleaseUseProduce},
			{&row.member, planned, fn.Ops[call].ID, row.locals.Bindings[1], plir.ReleaseUseProduce},
			{&row.move, planned, fn.Ops[first].ID, row.locals.Bindings[1], plir.ReleaseUseTransfer},
			{&row.birth[0], planned, fn.Ops[first].ID, row.locals.Bindings[2], plir.ReleaseUseProduce},
			{&row.put[0], planned, fn.Ops[first+1].ID, row.locals.Bindings[2], plir.ReleaseUseTransfer},
			{&row.birth[1], planned, fn.Ops[first+2].ID, row.locals.Bindings[3], plir.ReleaseUseProduce},
			{&row.put[1], planned, fn.Ops[first+3].ID, row.locals.Bindings[3], plir.ReleaseUseTransfer},
			{&row.drop, planned, cleanup, row.locals.Bindings[0], plir.ReleaseUseDrop},
		} {
			for _, release := range action.plan.Releases {
				if release.ActionID == action.id && release.BindingID == action.binding && release.Role == action.role {
					if action.ref.PlanID != "" {
						return flatOptionalErrorV4(fn.Name, "duplicate planned action")
					}
					if row.retirement.InitialPutID != "" {
						var token string
						switch action.ref {
						case &row.member:
							token = row.retirement.MemberTokenID
						case &row.put[0]:
							token = row.retirement.ResidentTokenID
						}
						if token != "" && (len(release.Tokens) != 1 || release.Tokens[0].TokenValueID != token) {
							return flatOptionalErrorV4(fn.Name, "planned retirement lost its token chain")
						}
					}
					*action.ref = release.IRRefV1()
				}
			}
			if action.ref.PlanID == "" {
				return flatOptionalErrorV4(fn.Name, "missing planned action")
			}
		}
		if row.allocate.DescriptorID != row.member.DescriptorID ||
			row.allocate.DescriptorID == row.make.DescriptorID {
			return flatOptionalErrorV4(fn.Name, "member and backing descriptors disagree")
		}
		p.flatOptionalCapturesV4 = append(p.flatOptionalCapturesV4, row)
		if row.leafPath != "value" {
			delete(required, fn.Name)
		}
	}
	for _, fn := range checked.Funcs {
		if required[fn.Name] {
			return flatOptionalErrorV4(fn.Name, "nominal collection requires its executable capture")
		}
	}
	return nil
}

func hasOptionalCaptureLayoutV4(types map[string]*semantics.TypeInfo) bool {
	info := types["[]([]u8?)"]
	if info != nil && info.CollectionElement != nil && info.CollectionElement.OptionalV4 != nil {
		return true
	}
	for _, info := range types {
		if semantics.IsNominalOptionalCollectionV4(info) {
			return true
		}
	}
	return false
}

func (row flatOptionalCaptureV4) operationOffsets() (call, first int) {
	call, first = 1, 3
	if row.leafPath != "value" {
		first++
	}
	if row.conditional {
		call++
		first++
	}
	return call, first
}

func functionPlanByNameFlatOptionalV4(p *Plan, name string) *FunctionPlan {
	for i := range p.Functions {
		if p.Functions[i].Name == name {
			return &p.Functions[i]
		}
	}
	return nil
}

func flatOptionalCaptureSourceV4(
	checked *semantics.CheckedFunc, frames map[string]*semantics.CheckedFunc,
	program *semantics.CheckedProgram, fn plir.Function,
) (flatOptionalCaptureV4, bool, error) {
	var row flatOptionalCaptureV4
	if checked == nil || checked.Decl == nil || !checked.ExplicitMemoryRuntimeV2 ||
		!checked.CanonicalAggregateReleaseV1 || checked.Async || checked.ThrowsType != "" ||
		checked.ReturnType != "i32" || checked.Decl.Closure {
		return row, false, nil
	}
	nominal, isNominal := semantics.NominalOptionalCollectionSourceV4(
		checked.Decl, program.Types, checked.Module, checked.Imports,
	)
	rootType, element := "[]([]u8?)", "[]u8?"
	row.leafPath = "value"
	var root, present, empty *frontend.LetStmt
	var ret *frontend.ReturnStmt
	var puts [2]*frontend.AssignStmt
	params := 0
	if isNominal {
		rootType, element = nominal.CollectionType, nominal.OptionalType
		root, present, empty = nominal.Root, nominal.Present, nominal.Empty
		ret, puts = nominal.Return, nominal.Puts
		row.leafPath += "/" + nominal.Member
		row.conditional = nominal.Branch != nil
		if row.conditional {
			params = 1
		}
	} else {
		body := checked.Decl.Body
		if len(checked.Decl.Params) != 0 || len(body) != 6 {
			return row, false, nil
		}
		root, _ = body[0].(*frontend.LetStmt)
		present, _ = body[1].(*frontend.LetStmt)
		empty, _ = body[3].(*frontend.LetStmt)
		ret, _ = body[5].(*frontend.ReturnStmt)
		puts[0], _ = body[2].(*frontend.AssignStmt)
		puts[1], _ = body[4].(*frontend.AssignStmt)
	}
	if root == nil || present == nil || empty == nil || ret == nil ||
		present.Mutable || empty.Mutable || checked.ParamSlots != params ||
		checked.Locals[root.Name].TypeName != rootType ||
		checked.Locals[present.Name].TypeName != element ||
		checked.Locals[empty.Name].TypeName != element {
		return row, false, nil
	}
	makeCall, makeOK := root.Value.(*frontend.CallExpr)
	call, callOK := present.Value.(*frontend.CallExpr)
	if isNominal {
		call, callOK = nominal.Producer, true
	}
	_, none := empty.Value.(*frontend.NoneLitExpr)
	if !makeOK || makeCall.Name != "core.collection_new" || len(makeCall.Args) != 1 ||
		!callOK || len(call.Args) != 0 || !none {
		return row, false, nil
	}
	length, lengthOK := flatOptionalConstV4(makeCall.Args[0])
	if !lengthOK || length < 2 && !row.conditional && !nominal.Retires || length > 2147483647/48 {
		return row, false, nil
	}
	sub, subtract := ret.Value.(*frontend.BinaryExpr)
	if !subtract || sub.Op != frontend.TokenMinus {
		return row, false, nil
	}
	field, fieldOK := sub.Left.(*frontend.FieldAccessExpr)
	tail, tailOK := flatOptionalConstV4(sub.Right)
	if !fieldOK || field.Field != "len" || !flatOptionalNameV4(field.Base, root.Name) || !tailOK {
		return row, false, nil
	}
	row.result = length - tail
	for i, source := range [2]string{present.Name, empty.Name} {
		put := puts[i]
		if put == nil || !flatOptionalNameV4(put.Value, source) {
			return row, false, nil
		}
		index, ok := put.Target.(*frontend.IndexExpr)
		if !ok || !flatOptionalNameV4(index.Base, root.Name) {
			return row, false, nil
		}
		slot, ok := flatOptionalConstV4(index.Index)
		if !ok || slot < 0 || slot >= length {
			return row, false, nil
		}
		row.slots[i] = slot
	}
	if (row.slots[0] == row.slots[1]) != (row.conditional || nominal.Retires) {
		return row, false, nil
	}
	calleeName, err := world.ResolveKnownCallName(call.Name, func(name string) bool {
		return frames[name] != nil
	}, checked.Module, checked.Imports, call.At)
	callee := frames[calleeName]
	if err != nil || callee == nil || callee.Module != checked.Module || callee.Decl == nil ||
		callee.Async || callee.ThrowsType != "" || callee.Decl.Closure ||
		callee.ParamSlots != 0 || len(callee.Decl.Params) != 0 ||
		len(callee.Decl.Body) != 1 || callee.ReturnType != "[]u8" {
		return row, false, nil
	}
	if isNominal && (len(callee.Decl.Uses) != 2 ||
		!slices.Contains(callee.Decl.Uses, "alloc") || !slices.Contains(callee.Decl.Uses, "mem")) {
		return row, false, nil
	}
	returned, direct := callee.Decl.Body[0].(*frontend.ReturnStmt)
	if !direct {
		return row, false, nil
	}
	allocator, direct := returned.Value.(*frontend.CallExpr)
	if !direct || allocator.Name != "core.make_u8" || len(allocator.Args) != 1 {
		return row, false, nil
	}
	size, ok := flatOptionalConstV4(allocator.Args[0])
	if !ok || size <= 0 {
		return row, false, nil
	}

	sig := program.FuncSigs[checked.Name]
	callerABI, err := physicalabi.DeriveLinuxX64FunctionV3WithReleaseDescriptors(
		checked.Name, sig, program.Types, program.ReleaseDescriptors,
	)
	if err != nil || !flatOptionalMemoryOnlyABIV4(callerABI, params, 1, 0) {
		return row, false, nil
	}
	if row.conditional {
		if !slices.Equal(sig.ParamTypes, []string{"bool"}) ||
			!slices.Equal(callerABI.ParamLayouts, []callabi.LinuxX64ParamLayoutV2{
				{Mode: callabi.LinuxX64ParamInputV2, InputValueSlots: 1},
			}) {
			return row, false, nil
		}
	}
	if row.conditional || nominal.Retires {
		row.callerABI, row.callerPhysicalABI = callerABI.LogicalDigest, callerABI.Digest
	}
	producerABI, err := physicalabi.DeriveLinuxX64FunctionV3WithReleaseDescriptors(
		callee.Name, program.FuncSigs[callee.Name], program.Types, program.ReleaseDescriptors,
	)
	if err != nil || !flatOptionalMemoryOnlyABIV4(producerABI, 0, 2, 1) {
		return row, false, nil
	}

	disagree := errors.New("checked source disagrees with verified release capture")
	ops := fn.Ops
	callAt, first := row.operationOffsets()
	if len(ops) != first+5 {
		return row, false, disagree
	}
	if row.conditional {
		if !conditionalOptionalCaptureCFGV4(fn, nominal, checked.Decl.Params[0].Name, first) {
			return row, false, disagree
		}
	} else if len(fn.Blocks) != 1 || len(fn.Blocks[0].Ops) != len(ops) ||
		!fn.Blocks[0].Entry || !fn.Blocks[0].Exit {
		return row, false, disagree
	} else {
		for i, op := range ops {
			if op.ID != fn.Blocks[0].Ops[i] {
				return row, false, disagree
			}
		}
	}
	info := program.Types[rootType]
	if info == nil || isNominal && (!semantics.IsNominalOptionalCollectionV4(info) ||
		info.Kind != semantics.TypeSlice || info.ElemType != element) {
		return row, false, disagree
	}
	layout := info.CollectionElement
	if layout == nil || layout.OptionalV4 == nil || len(layout.OptionalV4.Leaves) != 1 ||
		layout.ValueBytes != 24 || layout.Stride != 48 {
		return row, false, disagree
	}
	leaf := layout.OptionalV4.Leaves[0]
	if leaf.Path != row.leafPath || leaf.TypeName != "[]u8" || leaf.ValueOffset != 0 ||
		layout.OptionalV4.TagOffset != 16 || layout.OptionalV4.FilledOffset != 24 ||
		leaf.TokenOffset != 32 || leaf.LiveOffset != 40 ||
		leaf.TagOffset != 16 || leaf.PresentValue != 1 {
		return row, false, disagree
	}
	row.layout = ir.CollectionOptionalLeafV4{
		ValueOffset: leaf.ValueOffset, TokenOffset: leaf.TokenOffset, LiveOffset: leaf.LiveOffset,
		TagOffset: leaf.TagOffset, PresentValue: leaf.PresentValue,
	}
	callOp := ops[callAt]
	if ops[0].Kind != plir.OpAllocIntent || callOp.Kind != plir.OpCall ||
		callOp.CallDispatch != plir.CallDispatchDirect || callOp.CallTarget != callee.Name ||
		len(callOp.Inputs) != 0 || ops[callAt+1].Kind != plir.OpAggregate ||
		isNominal && ops[callAt+2].Kind != plir.OpAggregate ||
		ops[first+4].Kind != plir.OpReturn ||
		fn.Summary == nil || fn.Summary.ContractDigest != callerABI.LogicalFunctionContractDigest ||
		callOp.CallContractDigest != producerABI.LogicalFunctionContractDigest ||
		callOp.LogicalCallABIDigest != producerABI.LogicalDigest || len(fn.CleanupPlan) != 1 ||
		len(fn.ReleaseBindings) != 4 {
		return row, false, disagree
	}
	for i, op := range [4]plir.Operation{ops[0], callOp, ops[first], ops[first+2]} {
		for _, use := range op.ReleaseUses {
			if use.Role == plir.ReleaseUseProduce {
				row.locals.Bindings[i] = use.BindingID
			}
		}
		if row.locals.Bindings[i] == "" {
			return row, false, disagree
		}
	}
	for i, pair := range [2][2]int{{first, first + 1}, {first + 2, first + 3}} {
		birth, put := ops[pair[0]], ops[pair[1]]
		name, absent, marked := plir.OptionalRootSlotOperationV2(birth)
		want := [2]string{present.Name, empty.Name}[i]
		if !marked || absent != (i == 1) || name != want ||
			(i == 0 && plir.OptionalRootInitialNominalMemberV4(birth) != isNominal) ||
			put.Kind != plir.OpIndexStore || put.CollectionElementStoreV2 == nil ||
			len(put.Inputs) != 3 || put.Inputs[0] != root.Name ||
			put.Inputs[1] != strconv.Itoa(int(row.slots[i])) ||
			strings.TrimPrefix(put.Inputs[2], "local:") != want ||
			len(put.ReleaseUses) != 1 || put.ReleaseUses[0].Role != plir.ReleaseUseTransfer ||
			put.ReleaseUses[0].BindingID != row.locals.Bindings[2+i] {
			return row, false, disagree
		}
		occ := put.CollectionElementStoreV2.RetirementV4
		if (occ != nil) != (i == 1 && nominal.Retires) {
			return row, false, disagree
		}
		if occ != nil {
			row.retirement = *occ
		}
	}
	byID := make(map[string]plir.ReleaseBindingV1, 4)
	for _, binding := range fn.ReleaseBindings {
		byID[binding.ID] = binding
	}
	backing, member := byID[row.locals.Bindings[0]], byID[row.locals.Bindings[1]]
	if len(backing.Tokens) != 1 || backing.TypeName != rootType ||
		backing.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationIntent ||
		backing.Tokens[0].Allocation.AllocationValueID != backing.ValueID ||
		backing.ValueID != "alloc_intent:"+root.Name ||
		len(member.Tokens) != 1 || member.TypeName != "[]u8" ||
		member.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		member.Tokens[0].TokenValueID == backing.Tokens[0].TokenValueID ||
		fn.CleanupPlan[0].OwnerPath != root.Name ||
		fn.CleanupPlan[0].ReleaseBindingID != backing.ID ||
		fn.CleanupPlan[0].ReleaseDescriptorID != backing.DescriptorID ||
		row.conditional && fn.CleanupPlan[0].Source != "return@"+ops[first+4].Source {
		return row, false, disagree
	}
	if len(ops[first].ReleaseUses) != 2 || ops[first].ReleaseUses[0].Role != plir.ReleaseUseTransfer ||
		ops[first].ReleaseUses[0].BindingID != member.ID || len(ops[first+2].ReleaseUses) != 1 {
		return row, false, disagree
	}
	if nominal.Retires {
		resident := byID[row.locals.Bindings[2]]
		if len(resident.Tokens) != 1 || row.retirement != (plir.CollectionOptionalRetirementV4{
			InitialPutID: ops[first+1].ID, BackingBindingID: backing.ID, Slot: row.slots[0],
			ResidentBindingID: resident.ID, ResidentTokenID: resident.Tokens[0].TokenValueID,
			LeafPath:        row.leafPath,
			MemberBindingID: member.ID, MemberTokenID: member.Tokens[0].TokenValueID,
			MemberDescriptor: member.DescriptorID,
		}) {
			return row, false, disagree
		}
	}
	row.function, row.callee, row.abi = fn.Name, callee.Name, producerABI.LogicalDigest
	row.locals.Function, row.length = fn.Name, length
	row.memberSize = size
	return row, true, nil
}

func conditionalOptionalCaptureCFGV4(
	fn plir.Function, shape semantics.NominalOptionalCollectionV4, condition string, first int,
) bool {
	if len(fn.Blocks) != 4 {
		return false
	}
	ops := fn.Ops
	guard := ops[1]
	branchSource := frontend.FormatPos(shape.Branch.At)
	if guard.Kind != plir.OpGuard || guard.Source != branchSource ||
		!slices.Equal(guard.Inputs, []string{condition}) ||
		ops[first+1].Source != frontend.FormatPos(shape.Puts[0].At) ||
		ops[first+3].Source != frontend.FormatPos(shape.Puts[1].At) ||
		ops[first+4].Source != frontend.FormatPos(shape.Return.At) {
		return false
	}
	var entry, present, absent, join plir.BasicBlock
	for _, block := range fn.Blocks {
		switch {
		case block.Entry:
			entry = block
		case block.Kind == "if_then":
			present = block
		case block.Kind == "if_else":
			absent = block
		case block.Kind == "if_join":
			join = block
		}
	}
	if entry.ID == "" || present.ID == "" || absent.ID == "" || join.ID == "" ||
		entry.Exit || present.Exit || absent.Exit || !join.Exit ||
		present.Source != branchSource || absent.Source != branchSource ||
		join.Source != branchSource ||
		len(entry.Succs) != 2 || !slices.Contains(entry.Succs, present.ID) ||
		!slices.Contains(entry.Succs, absent.ID) ||
		!slices.Equal(present.Succs, []string{join.ID}) ||
		!slices.Equal(absent.Succs, []string{join.ID}) || len(join.Succs) != 0 {
		return false
	}
	for _, sequence := range []struct {
		block plir.BasicBlock
		ops   []plir.Operation
	}{
		{entry, ops[:2]}, {present, ops[2 : first+2]},
		{absent, ops[first+2 : first+4]}, {join, ops[first+4:]},
	} {
		if len(sequence.block.Ops) != len(sequence.ops) {
			return false
		}
		for i, op := range sequence.ops {
			if op.ID != sequence.block.Ops[i] || op.Block != sequence.block.ID {
				return false
			}
		}
	}
	return true
}

func flatOptionalMemoryOnlyABIV4(abi *callabi.LinuxX64CallABIV3, params, values, tokens int) bool {
	return abi != nil && abi.RequiresMemDomain && abi.MemoryDomainSlot == 0 &&
		abi.AllocatorAuthoritySlot == 1 && !abi.RequiresPrivacyContext &&
		len(abi.RawPointerBounds) == 0 && len(abi.ParamTokenSlots) == 0 &&
		abi.SourceParamCount == params && abi.ParamValueSlots == params &&
		abi.PhysicalParamSlots == callabi.LinuxX64MemoryBindingSlotCountV3+params &&
		abi.SourceValueBaseSlot == callabi.LinuxX64MemoryBindingSlotCountV3 &&
		abi.SRetFrame == nil && !abi.Throws && abi.InoutValueSlots == 0 &&
		abi.ResultValueSlots == values && abi.ResultSlotCount == values+tokens &&
		len(abi.OwnerTokens.Lanes) == tokens
}

func flatOptionalConstV4(expr frontend.Expr) (int32, bool) {
	if number, ok := expr.(*frontend.NumberExpr); ok {
		return number.Int32Value()
	}
	return 0, false
}

func flatOptionalNameV4(expr frontend.Expr, name string) bool {
	ident, ok := expr.(*frontend.IdentExpr)
	return ok && ident.Name == name
}

func flatOptionalErrorV4(function, reason string) error {
	return fmt.Errorf("%w %q: %s", ErrFlatOptionalCaptureV4, function, reason)
}
