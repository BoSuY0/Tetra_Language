package semantics

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const nominalOptionalScopeDiagnosticV4 = "nominal optional collection requires " +
	"the exact local guarded puts"

type NominalOptionalCollectionV4 struct {
	CollectionType, OptionalType, Member string
	Root, Present, Second                *frontend.LetStmt
	Producer, SecondProducer             *frontend.CallExpr
	Branch                               *frontend.IfStmt
	Retires                              bool
	Puts                                 [2]*frontend.AssignStmt
	Return                               *frontend.ReturnStmt
	Initialization                       []NominalOptionalInitializationV4
	Observation                          *NominalOptionalObservationV4
	Take                                 *frontend.LetStmt
	TakeChoice                           *NominalOptionalReadChoiceV4
	TakeIndex                            *frontend.LetStmt
	Refill                               *NominalOptionalInitializationV4
	TakenObservation                     *NominalOptionalObservationV4
	initializers                         map[*frontend.LetStmt]*frontend.CallExpr
}

type NominalOptionalInitializationV4 struct {
	Local    *frontend.LetStmt
	Put      *frontend.AssignStmt
	Producer *frontend.CallExpr
	Index    int32
}

type NominalOptionalObservationV4 struct {
	Guard      *frontend.IfLetStmt
	Read       *frontend.IndexExpr
	Result     *frontend.LetStmt
	Assign     *frontend.AssignStmt
	Projection *frontend.FieldAccessExpr
	Choice     *NominalOptionalReadChoiceV4
	Index      int32
	Default    int32
}

type NominalOptionalReadChoiceV4 struct {
	Local  *frontend.LetStmt
	Guard  *frontend.IfStmt
	Assign *frontend.AssignStmt
	Slots  [2]int32
}

func NominalOptionalCollectionSourceV4(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) (NominalOptionalCollectionV4, bool) {
	var shape NominalOptionalCollectionV4
	if fn == nil || fn.Async || fn.HasThrows || fn.Closure || len(fn.TypeParams) != 0 ||
		len(fn.Body) < 3 || len(fn.Uses) != 2 ||
		!slices.Contains(fn.Uses, "alloc") || !slices.Contains(fn.Uses, "mem") {
		return shape, false
	}
	shape, length, ok := nominalOptionalCollectionRootV4(fn, types, module, imports)
	if !ok {
		return shape, false
	}
	if observation, ok := nominalOptionalObservationSourceV4(fn, shape, length, module, imports); ok {
		return observation, true
	}
	if take, ok := nominalOptionalTakeSourceV4(fn, shape, length, module, imports); ok {
		return take, true
	}
	sub, subtract := shape.Return.Value.(*frontend.BinaryExpr)
	if !subtract || sub.Op != frontend.TokenMinus {
		return NominalOptionalCollectionV4{}, false
	}
	field, accessed := sub.Left.(*frontend.FieldAccessExpr)
	if !accessed || field.Field != "len" || !nominalOptionalNameV4(field.Base, shape.Root.Name) {
		return NominalOptionalCollectionV4{}, false
	}
	if _, ok := nominalOptionalNumberV4(sub.Right); !ok {
		return NominalOptionalCollectionV4{}, false
	}
	body := fn.Body[1 : len(fn.Body)-1]
	if legacy, ok := nominalOptionalLegacySourceV4(
		fn.Params, body, shape, length, module, imports,
	); ok {
		return legacy, true
	}
	if len(fn.Params) == 0 && len(fn.Body)%2 == 0 &&
		int64((len(fn.Body)-2)/2) <= int64(length) {
		return nominalOptionalInitializationV4(
			shape, fn.Body[1:len(fn.Body)-1], length, module, imports,
		)
	}
	return NominalOptionalCollectionV4{}, false
}

func nominalOptionalTakeSourceV4(
	fn *frontend.FuncDecl, shape NominalOptionalCollectionV4, length int32,
	module string, imports map[string]string,
) (NominalOptionalCollectionV4, bool) {
	count := len(fn.Body)
	if len(fn.Params) == 1 && (count == 6 || count == 8) {
		return nominalOptionalConditionalTakeSourceV4(fn, shape, length, module, imports)
	}
	if len(fn.Params) == 1 && (count == 12 || count == 14) {
		return nominalOptionalBoundedTakeSourceV4(fn, shape, length, module, imports)
	}
	if len(fn.Params) != 0 || count != 5 && count != 7 && count != 9 {
		return NominalOptionalCollectionV4{}, false
	}
	shape, ok := nominalOptionalInitializationV4(shape, fn.Body[1:3], length, module, imports)
	if !ok || shape.Initialization[0].Producer == nil ||
		shape.Initialization[0].Put.CompoundValue != nil {
		return NominalOptionalCollectionV4{}, false
	}
	take, local := fn.Body[3].(*frontend.LetStmt)
	if !local || take.Mutable || take.Name == shape.Root.Name ||
		take.Name == shape.Initialization[0].Local.Name {
		return NominalOptionalCollectionV4{}, false
	}
	info, err := resolveTypeName(&take.Type, module, imports)
	read, indexed := take.Value.(*frontend.IndexExpr)
	if err != nil || info != shape.OptionalType || !indexed ||
		!nominalOptionalNameV4(read.Base, shape.Root.Name) {
		return NominalOptionalCollectionV4{}, false
	}
	slot, literal := nominalOptionalNumberV4(read.Index)
	if !literal || slot != shape.Initialization[0].Index {
		return NominalOptionalCollectionV4{}, false
	}
	shape.Take = take
	if count == 5 {
		_, literal := nominalOptionalNumberV4(shape.Return.Value)
		return shape, literal
	}
	if count == 9 {
		refill, ok := nominalOptionalInitializationV4(shape, fn.Body[4:6], length, module, imports)
		if !ok {
			return NominalOptionalCollectionV4{}, false
		}
		step := refill.Initialization[0]
		if step.Index != slot || step.Producer == nil || step.Put.CompoundValue != nil ||
			step.Local.Name == take.Name || step.Local.Name == shape.Initialization[0].Local.Name {
			return NominalOptionalCollectionV4{}, false
		}
		shape.Refill = &step
		shape.Initialization = append(shape.Initialization, step)
		shape.initializers[step.Local] = step.Producer
	}
	obs := nominalOptionalScalarObservationV4(fn, shape, count-3, module, imports)
	if obs == nil || !nominalOptionalNameV4(obs.Guard.Value, take.Name) {
		return NominalOptionalCollectionV4{}, false
	}
	if obs.Guard.Name == take.Name || obs.Result.Name == take.Name {
		return NominalOptionalCollectionV4{}, false
	}
	for _, step := range shape.Initialization {
		if obs.Guard.Name == step.Local.Name || obs.Result.Name == step.Local.Name {
			return NominalOptionalCollectionV4{}, false
		}
	}
	shape.TakenObservation = obs
	return shape, true
}

func nominalOptionalConditionalTakeSourceV4(
	fn *frontend.FuncDecl, shape NominalOptionalCollectionV4, length int32,
	module string, imports map[string]string,
) (NominalOptionalCollectionV4, bool) {
	shape, ok := nominalOptionalLegacySourceV4(fn.Params, fn.Body[1:2], shape, length, module, imports)
	take, local := fn.Body[2].(*frontend.LetStmt)
	if !ok || !local || take.Mutable || shape.SecondProducer != nil ||
		shape.Puts[0].CompoundValue != nil || shape.Puts[1].CompoundValue != nil {
		return NominalOptionalCollectionV4{}, false
	}
	typ, err := resolveTypeName(&take.Type, module, imports)
	read, indexed := take.Value.(*frontend.IndexExpr)
	obs := nominalOptionalScalarObservationV4(fn, shape, len(fn.Body)-3, module, imports)
	if err != nil || typ != shape.OptionalType || !indexed ||
		!nominalOptionalNameV4(read.Base, shape.Root.Name) || obs == nil ||
		!nominalOptionalNameV4(obs.Guard.Value, take.Name) {
		return NominalOptionalCollectionV4{}, false
	}
	slot, literal := nominalOptionalNumberV4(read.Index)
	written, _ := nominalOptionalNumberV4(shape.Puts[0].Target.(*frontend.IndexExpr).Index)
	if !literal || slot != written {
		return NominalOptionalCollectionV4{}, false
	}
	names := map[string]bool{shape.Root.Name: true}
	for _, name := range []string{fn.Params[0].Name, shape.Present.Name, shape.Second.Name,
		take.Name, obs.Result.Name, obs.Guard.Name} {
		if name == "" || names[name] {
			return NominalOptionalCollectionV4{}, false
		}
		names[name] = true
	}
	shape.Take, shape.TakenObservation = take, obs
	if len(fn.Body) == 8 {
		refill, ok := nominalOptionalInitializationV4(shape, fn.Body[3:5], length, module, imports)
		if !ok {
			return NominalOptionalCollectionV4{}, false
		}
		step := refill.Initialization[0]
		if step.Index != slot || step.Producer == nil || step.Put.CompoundValue != nil ||
			step.Local.Name == "" || names[step.Local.Name] {
			return NominalOptionalCollectionV4{}, false
		}
		shape.Refill = &step
	}
	return shape, true
}

func nominalOptionalBoundedTakeSourceV4(
	fn *frontend.FuncDecl, shape NominalOptionalCollectionV4, length int32,
	module string, imports map[string]string,
) (NominalOptionalCollectionV4, bool) {
	shape, ok := nominalOptionalInitializationV4(shape, fn.Body[1:5], length, module, imports)
	if !ok {
		return NominalOptionalCollectionV4{}, false
	}
	frozen, indexLocal := fn.Body[7].(*frontend.LetStmt)
	take, takeLocal := fn.Body[8].(*frontend.LetStmt)
	if !indexLocal || frozen.Mutable || !takeLocal || take.Mutable {
		return NominalOptionalCollectionV4{}, false
	}
	indexType, indexErr := resolveTypeName(&frozen.Type, module, imports)
	takeType, takeErr := resolveTypeName(&take.Type, module, imports)
	read, indexed := take.Value.(*frontend.IndexExpr)
	if indexErr != nil || takeErr != nil || indexType != "i32" || takeType != shape.OptionalType ||
		!indexed || !nominalOptionalNameV4(read.Base, shape.Root.Name) ||
		!nominalOptionalNameV4(read.Index, frozen.Name) {
		return NominalOptionalCollectionV4{}, false
	}
	choice := nominalOptionalReadChoiceV4(fn.Params[0], fn.Body[5:7], frozen.Value, module, imports)
	obs := nominalOptionalScalarObservationV4(fn, shape, len(fn.Body)-3, module, imports)
	if choice == nil || obs == nil || !nominalOptionalNameV4(obs.Guard.Value, take.Name) {
		return NominalOptionalCollectionV4{}, false
	}
	written, hasMember := [2]bool{}, false
	names := map[string]bool{shape.Root.Name: true}
	for _, name := range []string{fn.Params[0].Name, choice.Local.Name, frozen.Name, take.Name,
		obs.Result.Name, obs.Guard.Name, shape.Initialization[0].Local.Name,
		shape.Initialization[1].Local.Name} {
		if name == "" || names[name] {
			return NominalOptionalCollectionV4{}, false
		}
		names[name] = true
	}
	for _, site := range shape.Initialization {
		if site.Put.CompoundValue != nil {
			return NominalOptionalCollectionV4{}, false
		}
		hasMember = hasMember || site.Producer != nil
		for i, slot := range choice.Slots {
			written[i] = written[i] || slot == site.Index
		}
	}
	if !hasMember || !written[0] || !written[1] {
		return NominalOptionalCollectionV4{}, false
	}
	shape.Take, shape.TakeChoice, shape.TakeIndex, shape.TakenObservation = take, choice, frozen, obs
	if len(fn.Body) == 14 {
		decl, local := fn.Body[9].(*frontend.LetStmt)
		if !local || decl.Mutable || decl.Name == "" || names[decl.Name] {
			return NominalOptionalCollectionV4{}, false
		}
		name, err := resolveTypeName(&decl.Type, module, imports)
		put, index := nominalOptionalPutTargetV4(fn.Body[10], shape.Root.Name, decl.Name)
		nominal, _ := optionalElemName(shape.OptionalType)
		call := nominalOptionalLiteralProducerV4(decl.Value, nominal, shape.Member, module, imports)
		if err != nil || name != shape.OptionalType || index == nil || put.CompoundValue != nil ||
			!nominalOptionalNameV4(index.Index, frozen.Name) || call == nil {
			return NominalOptionalCollectionV4{}, false
		}
		shape.Refill = &NominalOptionalInitializationV4{Local: decl, Put: put, Producer: call}
		shape.Initialization = append(shape.Initialization, *shape.Refill)
		shape.initializers[decl] = call
	}
	return shape, true
}

func nominalOptionalLegacySourceV4(
	params []frontend.ParamDecl, body []frontend.Stmt, shape NominalOptionalCollectionV4, length int32,
	module string, imports map[string]string,
) (NominalOptionalCollectionV4, bool) {
	var branch *frontend.IfStmt
	var arms [2][]frontend.Stmt
	switch {
	case len(params) == 0 && len(body) == 4:
		arms = [2][]frontend.Stmt{body[:2], body[2:]}
	case len(params) == 1 && len(body) == 1:
		param := params[0]
		typeName, err := resolveTypeName(&param.Type, module, imports)
		var ok bool
		branch, ok = body[0].(*frontend.IfStmt)
		if err != nil || typeName != "bool" || param.Ownership != "" || !ok ||
			!nominalOptionalNameV4(branch.Cond, param.Name) ||
			len(branch.Then) != 2 || len(branch.Else) != 2 {
			return shape, false
		}
		arms = [2][]frontend.Stmt{branch.Then, branch.Else}
	default:
		return shape, false
	}
	present, presentOK := arms[0][0].(*frontend.LetStmt)
	second, secondOK := arms[1][0].(*frontend.LetStmt)
	if !presentOK || !secondOK || present.Mutable || second.Mutable ||
		branch != nil && length != 1 {
		return shape, false
	}
	nominal, _ := optionalElemName(shape.OptionalType)
	for _, decl := range []*frontend.LetStmt{present, second} {
		name, err := resolveTypeName(&decl.Type, module, imports)
		if err != nil || name != shape.OptionalType {
			return shape, false
		}
	}
	call := nominalOptionalLiteralProducerV4(present.Value, nominal, shape.Member, module, imports)
	if call == nil {
		return shape, false
	}
	retires := branch == nil && length == 1
	var secondCall *frontend.CallExpr
	if _, none := second.Value.(*frontend.NoneLitExpr); !none {
		if !retires && (branch != nil || length != 2) {
			return shape, false
		}
		secondCall = nominalOptionalLiteralProducerV4(
			second.Value, nominal, shape.Member, module, imports,
		)
		if secondCall == nil {
			return shape, false
		}
	}
	var slots [2]int32
	for i, decl := range [2]*frontend.LetStmt{present, second} {
		put, slot, ok := nominalOptionalPutV4(arms[i][1], shape.Root.Name, decl.Name)
		if !ok || slot < 0 || slot >= length {
			return shape, false
		}
		slots[i] = slot
		shape.Puts[i] = put
	}
	if secondCall != nil && !retires && slots != [2]int32{0, 1} {
		return shape, false
	}
	if (slots[0] == slots[1]) != (branch != nil || retires) {
		return shape, false
	}
	shape.Present, shape.Second = present, second
	shape.Producer, shape.SecondProducer = call, secondCall
	shape.Branch, shape.Retires = branch, retires
	return shape, true
}

func nominalOptionalCollectionRootV4(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) (NominalOptionalCollectionV4, int32, bool) {
	var shape NominalOptionalCollectionV4
	root, rootOK := fn.Body[0].(*frontend.LetStmt)
	ret, retOK := fn.Body[len(fn.Body)-1].(*frontend.ReturnStmt)
	if !rootOK || !retOK {
		return shape, 0, false
	}
	collection, err := resolveTypeName(&root.Type, module, imports)
	if err != nil || !frontend.HasGroupedCollectionElementV4(root.Type) {
		return shape, 0, false
	}
	elem, slice := sliceElemName(collection)
	nominal, opt := optionalElemName(elem)
	member, supported := nominalOptionalCollectionMemberV4(nominal, types)
	if !slice || !opt || !supported || collection != groupedCollectionTypeNameV4("[]", elem) {
		return shape, 0, false
	}
	makeCall, direct := root.Value.(*frontend.CallExpr)
	if !direct || !collectionNewBuiltinV1(makeCall.Name) ||
		len(makeCall.TypeArgs) != 1 || len(makeCall.Args) != 1 {
		return shape, 0, false
	}
	makeElem, err := resolveTypeName(&makeCall.TypeArgs[0], module, imports)
	length, lengthOK := nominalOptionalNumberV4(makeCall.Args[0])
	if err != nil || makeElem != elem || !lengthOK || length < 1 || length > 2147483647/48 {
		return shape, 0, false
	}
	return NominalOptionalCollectionV4{
		CollectionType: collection, OptionalType: elem, Member: member,
		Root: root, Return: ret,
	}, length, true
}

func nominalOptionalObservationSourceV4(
	fn *frontend.FuncDecl, root NominalOptionalCollectionV4, length int32,
	module string, imports map[string]string,
) (NominalOptionalCollectionV4, bool) {
	count := len(fn.Body)
	selecting := len(fn.Params) == 1 && count >= 10 && count%2 == 0 &&
		int64((count-6)/2) <= int64(length)
	switch {
	case selecting:
	case len(fn.Params) == 0 && count >= 6 && count%2 == 0 &&
		int64((count-4)/2) <= int64(length):
	case len(fn.Params) == 1 && count == 5:
	default:
		return NominalOptionalCollectionV4{}, false
	}
	resultAt := count - 3
	obs := nominalOptionalScalarObservationV4(fn, root, resultAt, module, imports)
	if obs == nil {
		return NominalOptionalCollectionV4{}, false
	}
	result, guard := obs.Result, obs.Guard
	read, indexed := guard.Value.(*frontend.IndexExpr)
	if !indexed || !nominalOptionalNameV4(read.Base, root.Root.Name) {
		return NominalOptionalCollectionV4{}, false
	}
	index, constant := nominalOptionalNumberV4(read.Index)
	if !selecting && !constant {
		return NominalOptionalCollectionV4{}, false
	}
	body := fn.Body[1:resultAt]
	var choice *NominalOptionalReadChoiceV4
	names := map[string]bool{root.Root.Name: true, result.Name: true, guard.Name: true}
	if selecting {
		choice = nominalOptionalReadChoiceV4(fn.Params[0], body, read.Index, module, imports)
		if choice == nil || names[choice.Local.Name] || names[fn.Params[0].Name] {
			return NominalOptionalCollectionV4{}, false
		}
		names[choice.Local.Name], names[fn.Params[0].Name] = true, true
		body = body[:len(body)-2]
	}
	shape := root
	if len(fn.Params) == 0 || selecting {
		var ok bool
		shape, ok = nominalOptionalInitializationV4(root, body, length, module, imports)
		if !ok || len(shape.Initialization) == 1 && shape.Initialization[0].Producer == nil {
			return NominalOptionalCollectionV4{}, false
		}
		written := [2]bool{false, !selecting}
		targets := [2]int32{index, index}
		if selecting {
			targets = choice.Slots
		}
		for _, site := range shape.Initialization {
			if names[site.Local.Name] {
				return NominalOptionalCollectionV4{}, false
			}
			for i, slot := range targets {
				written[i] = written[i] || site.Index == slot
			}
		}
		if !written[0] || !written[1] {
			return NominalOptionalCollectionV4{}, false
		}
	} else {
		var ok bool
		shape, ok = nominalOptionalLegacySourceV4(fn.Params, body, root, length, module, imports)
		if !ok || shape.Branch == nil || shape.SecondProducer != nil || shape.Retires {
			return NominalOptionalCollectionV4{}, false
		}
		slot, _ := nominalOptionalNumberV4(shape.Puts[0].Target.(*frontend.IndexExpr).Index)
		names := map[string]bool{shape.Root.Name: true}
		for _, name := range []string{
			fn.Params[0].Name, shape.Present.Name, shape.Second.Name, result.Name, guard.Name,
		} {
			if names[name] {
				return NominalOptionalCollectionV4{}, false
			}
			names[name] = true
		}
		if slot != index {
			return NominalOptionalCollectionV4{}, false
		}
	}
	obs.Read, obs.Choice, obs.Index = read, choice, index
	shape.Observation = obs
	return shape, true
}

func nominalOptionalScalarObservationV4(
	fn *frontend.FuncDecl, root NominalOptionalCollectionV4, resultAt int,
	module string, imports map[string]string,
) *NominalOptionalObservationV4 {
	result, local := fn.Body[resultAt].(*frontend.LetStmt)
	guard, branch := fn.Body[resultAt+1].(*frontend.IfLetStmt)
	if !local || !result.Mutable || result.Name == root.Root.Name || !branch ||
		guard.Name == "" || guard.Name == result.Name || guard.Name == root.Root.Name ||
		len(guard.Then) != 1 || len(guard.Else) != 0 || guard.Pattern != nil ||
		!nominalOptionalNameV4(root.Return.Value, result.Name) {
		return nil
	}
	typ, err := resolveTypeName(&result.Type, module, imports)
	fallback, literal := nominalOptionalNumberV4(result.Value)
	assign, assigned := guard.Then[0].(*frontend.AssignStmt)
	if err != nil || typ != "i32" || !literal || fallback < 0 ||
		!assigned || assign.CompoundValue != nil || !nominalOptionalNameV4(assign.Target, result.Name) {
		return nil
	}
	projection, accessed := assign.Value.(*frontend.FieldAccessExpr)
	if !accessed || projection.Field != "len" {
		return nil
	}
	member, field := projection.Base.(*frontend.FieldAccessExpr)
	if !field || member.Field != root.Member || !nominalOptionalNameV4(member.Base, guard.Name) {
		return nil
	}
	return &NominalOptionalObservationV4{
		Guard: guard, Result: result, Assign: assign, Projection: projection, Default: fallback,
	}
}

func nominalOptionalReadChoiceV4(
	param frontend.ParamDecl, body []frontend.Stmt, index frontend.Expr,
	module string, imports map[string]string,
) *NominalOptionalReadChoiceV4 {
	local, declared := body[len(body)-2].(*frontend.LetStmt)
	guard, branching := body[len(body)-1].(*frontend.IfStmt)
	if !declared || !local.Mutable || local.Name == param.Name || !branching ||
		len(guard.Then) != 1 || len(guard.Else) != 0 || param.Ownership != "" ||
		!nominalOptionalNameV4(index, local.Name) ||
		!nominalOptionalNameV4(guard.Cond, param.Name) {
		return nil
	}
	paramType, paramErr := resolveTypeName(&param.Type, module, imports)
	localType, localErr := resolveTypeName(&local.Type, module, imports)
	assign, assigned := guard.Then[0].(*frontend.AssignStmt)
	if paramErr != nil || paramType != "bool" || localErr != nil || localType != "i32" ||
		!assigned || assign.CompoundValue != nil || !nominalOptionalNameV4(assign.Target, local.Name) {
		return nil
	}
	thenSlot, thenLiteral := nominalOptionalNumberV4(assign.Value)
	elseSlot, elseLiteral := nominalOptionalNumberV4(local.Value)
	if !thenLiteral || !elseLiteral || thenSlot < 0 || elseSlot < 0 || thenSlot == elseSlot {
		return nil
	}
	return &NominalOptionalReadChoiceV4{
		Local: local, Guard: guard, Assign: assign, Slots: [2]int32{thenSlot, elseSlot},
	}
}

func nominalOptionalInitializationV4(
	shape NominalOptionalCollectionV4, body []frontend.Stmt, length int32,
	module string, imports map[string]string,
) (NominalOptionalCollectionV4, bool) {
	count := len(body) / 2
	slots := make(map[int32]bool, count)
	names := map[string]bool{shape.Root.Name: true}
	shape.Initialization = make([]NominalOptionalInitializationV4, 0, count)
	shape.initializers = make(map[*frontend.LetStmt]*frontend.CallExpr, count)
	nominal, _ := optionalElemName(shape.OptionalType)
	for i := 0; i < len(body); i += 2 {
		decl, local := body[i].(*frontend.LetStmt)
		if !local || decl.Mutable || names[decl.Name] {
			return NominalOptionalCollectionV4{}, false
		}
		name, err := resolveTypeName(&decl.Type, module, imports)
		put, slot, ok := nominalOptionalPutV4(body[i+1], shape.Root.Name, decl.Name)
		if err != nil || name != shape.OptionalType || !ok || slot < 0 ||
			slot >= length || slots[slot] {
			return NominalOptionalCollectionV4{}, false
		}
		var call *frontend.CallExpr
		if _, none := decl.Value.(*frontend.NoneLitExpr); !none {
			call = nominalOptionalLiteralProducerV4(decl.Value, nominal, shape.Member, module, imports)
			if call == nil {
				return NominalOptionalCollectionV4{}, false
			}
		}
		slots[slot], names[decl.Name] = true, true
		shape.initializers[decl] = call
		shape.Initialization = append(shape.Initialization, NominalOptionalInitializationV4{
			Local: decl, Put: put, Producer: call, Index: slot,
		})
	}
	return shape, true
}

func nominalOptionalPutV4(
	stmt frontend.Stmt, root, name string,
) (*frontend.AssignStmt, int32, bool) {
	put, index := nominalOptionalPutTargetV4(stmt, root, name)
	if index == nil {
		return nil, 0, false
	}
	slot, ok := nominalOptionalNumberV4(index.Index)
	return put, slot, ok
}

func nominalOptionalPutTargetV4(
	stmt frontend.Stmt, root, name string,
) (*frontend.AssignStmt, *frontend.IndexExpr) {
	put, assigned := stmt.(*frontend.AssignStmt)
	if !assigned || !nominalOptionalNameV4(put.Value, name) {
		return nil, nil
	}
	index, indexed := put.Target.(*frontend.IndexExpr)
	if !indexed || !nominalOptionalNameV4(index.Base, root) {
		return nil, nil
	}
	return put, index
}

func nominalOptionalLiteralProducerV4(
	value frontend.Expr, nominal, member, module string, imports map[string]string,
) *frontend.CallExpr {
	lit, literal := value.(*frontend.StructLitExpr)
	if !literal || len(lit.Type.TypeArgs) != 0 || len(lit.Fields) != 1 ||
		lit.Fields[0].Name != member {
		return nil
	}
	litType, err := resolveTypeName(&lit.Type, module, imports)
	call, direct := lit.Fields[0].Value.(*frontend.CallExpr)
	if err != nil || litType != nominal || !direct || len(call.Args) != 0 || len(call.TypeArgs) != 0 {
		return nil
	}
	return call
}

func (shape NominalOptionalCollectionV4) IsPresentBirth(stmt *frontend.LetStmt) bool {
	if shape.Refill != nil && stmt == shape.Refill.Local {
		return true
	}
	if shape.Initialization != nil {
		return shape.initializers[stmt] != nil
	}
	return stmt != nil && (stmt == shape.Present ||
		stmt == shape.Second && shape.SecondProducer != nil)
}

func (shape NominalOptionalCollectionV4) IsSlotBirth(stmt *frontend.LetStmt) bool {
	if shape.Refill != nil && stmt == shape.Refill.Local {
		return true
	}
	if shape.Initialization != nil {
		_, ok := shape.initializers[stmt]
		return ok
	}
	return stmt != nil && (stmt == shape.Present || stmt == shape.Second)
}

func nominalOptionalCollectionMemberV4(name string, types map[string]*TypeInfo) (string, bool) {
	info := types[name]
	if info == nil || info.Kind != TypeStruct || info.Repr != frontend.StructReprDefault ||
		info.SlotCount != 2 || info.RuntimeOwned || info.CompilerOwned || info.Opaque ||
		strings.ContainsAny(name, "<>[]") || strings.Contains(name, "__") || len(info.Fields) != 1 {
		return "", false
	}
	field := info.Fields[0]
	return field.Name, field.TypeName == "[]u8" && field.SlotCount == 2 && field.Offset == 0
}

func nominalOptionalNumberV4(expr frontend.Expr) (int32, bool) {
	if number, ok := expr.(*frontend.NumberExpr); ok {
		return number.Int32Value()
	}
	return 0, false
}

func nominalOptionalNameV4(expr frontend.Expr, want string) bool {
	name, ok := expr.(*frontend.IdentExpr)
	return ok && name.Name == want
}

func seedNominalOptionalCollectionV4(
	shape NominalOptionalCollectionV4, types map[string]*TypeInfo,
) error {
	if _, err := ensureTypeInfo(shape.OptionalType, types); err != nil {
		return err
	}
	guarded, err := collectionOptionalElementLayoutV4(shape.OptionalType, types)
	if err != nil || len(guarded.Leaves) != 1 || guarded.Leaves[0].Path != "value/"+shape.Member {
		return fmt.Errorf("nominal optional collection %q lacks its checked single member",
			shape.CollectionType)
	}
	root := makeSliceTypeInfo(shape.CollectionType, shape.OptionalType)
	root.CollectionElement = collectionOptionalValueLayoutV4(guarded)
	types[shape.CollectionType] = root
	return nil
}

func IsNominalOptionalCollectionV4(info *TypeInfo) bool {
	return info != nil && info.CollectionElement != nil &&
		info.CollectionElement.OptionalV4 != nil && len(info.CollectionElement.OptionalV4.Leaves) == 1 &&
		strings.HasPrefix(info.CollectionElement.OptionalV4.Leaves[0].Path, "value/")
}

func validateNominalOptionalCollectionScopesV4(program *CheckedProgram) error {
	nominal := map[string]bool{}
	for name, info := range program.Types {
		if IsNominalOptionalCollectionV4(info) {
			if info.Kind != TypeSlice || name != groupedCollectionTypeNameV4("[]", info.ElemType) {
				return errors.New(nominalOptionalScopeDiagnosticV4)
			}
			nominal[name] = true
		}
	}
	if len(nominal) == 0 {
		return nil
	}
	err := errors.New(nominalOptionalScopeDiagnosticV4)
	for _, info := range program.Types {
		if info == nil {
			continue
		}
		if nominal[info.ElemType] {
			return err
		}
		for _, field := range info.Fields {
			if nominal[field.TypeName] {
				return err
			}
		}
		for _, variant := range info.EnumCases {
			for _, name := range variant.PayloadTypes {
				if nominal[name] {
					return err
				}
			}
		}
	}
	for _, sig := range program.FuncSigs {
		if nominal[sig.ReturnType] || nominal[sig.ThrowsType] {
			return err
		}
		for _, name := range sig.ParamTypes {
			if nominal[name] {
				return err
			}
		}
	}
	for _, globals := range program.GlobalsByModule {
		for _, global := range globals {
			if nominal[global.TypeName] {
				return err
			}
		}
	}
	for _, fn := range program.Funcs {
		for name, local := range fn.Locals {
			if !nominal[local.TypeName] {
				continue
			}
			shape, ok := NominalOptionalCollectionSourceV4(fn.Decl, program.Types, fn.Module, fn.Imports)
			if !ok || name != shape.Root.Name || local.TypeName != shape.CollectionType {
				return err
			}
		}
	}
	return nil
}
