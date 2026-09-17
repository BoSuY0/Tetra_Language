package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// Admission preserves the semantic ownership checks and only removes the
// aggregate quarantine for source forms whose complete lifecycle is represented
// by canonical PLIR. Lowering must still verify every generated release plan.
// Other lifecycle forms keep their authenticated unsupported marker.
func admitCanonicalAggregateReleaseV1(checked *CheckedProgram) error {
	candidates := map[string]*canonicalAggregateAdmissionV1{}
	for _, fn := range checked.Funcs {
		sig := checked.FuncSigs[fn.Name]
		if sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1 {
			continue
		}
		a := &canonicalAggregateAdmissionV1{
			checked: checked, fn: fn, aggregateLocals: map[string]int{},
			ownedSlices: map[string]bool{}, ownedAggregates: map[string]bool{},
			localDropped: map[string]bool{},
			reassigned:   map[string]bool{},
			nestedLocals: map[string]bool{},
		}
		if a.function(sig) {
			candidates[fn.Name] = a
		}
	}
	// A local caller cannot outrun a callee that still lacks executable cleanup.
	for changed := true; changed; {
		changed = false
		for name, candidate := range candidates {
			for _, callee := range candidate.callees {
				if checked.FuncSigs[callee].ReleaseLifecycleUnsupported != "" &&
					candidates[callee] == nil {
					delete(candidates, name)
					changed = true
					break
				}
			}
		}
	}
	for name := range candidates {
		sig := checked.FuncSigs[name]
		sig.ReleaseLifecycleUnsupported = ""
		checked.FuncSigs[name] = sig
	}
	var descriptors []releasecontract.ReleaseDescriptorV1
	for i := range checked.Funcs {
		fn := &checked.Funcs[i]
		candidate := candidates[fn.Name]
		if candidate == nil {
			continue
		}
		fn.LocalReleaseDescriptors = nil
		for local, uses := range candidate.aggregateLocals {
			if uses != 0 && !candidate.reassigned[local] {
				continue
			}
			derived, supported, err := aggregateAllocationReleaseV1(
				fn.Locals[local].TypeName, checked.Types)
			if err != nil {
				return err
			}
			if !supported || derived.Root == nil {
				return fmt.Errorf("semantics: local aggregate %q has no release descriptor", local)
			}
			if fn.LocalReleaseDescriptors == nil {
				fn.LocalReleaseDescriptors = map[string]*releasecontract.ReleaseDescriptorRefV1{}
			}
			fn.LocalReleaseDescriptors[local] = cloneSemanticReleaseRef(derived.Root)
			descriptors = append(descriptors, derived.Pool.Descriptors...)
		}
	}
	return mergeSemanticReleaseDescriptors(checked, descriptors)
}

type canonicalAggregateAdmissionV1 struct {
	checked         *CheckedProgram
	fn              CheckedFunc
	aggregateLocals map[string]int
	callees         []string
	ownedSlices     map[string]bool
	ownedAggregates map[string]bool
	localDropped    map[string]bool
	reassigned      map[string]bool
	nestedLocals    map[string]bool
	partialFields   map[string]map[string]bool
	stagedFields    map[string]bool
	restoredFields  map[string]map[string]bool
	islandLocals    map[string]bool
	regionViews     map[string]bool
}

func (a *canonicalAggregateAdmissionV1) scalar(typeName string) bool {
	info := a.checked.Types[typeName]
	if info == nil {
		return false
	}
	switch info.Kind {
	case TypeI32, TypeI64, TypeU8, TypeBool:
		return true
	}
	return false
}

func (a *canonicalAggregateAdmissionV1) aggregate(typeName string) bool {
	info := a.checked.Types[typeName]
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	_, supported, err := aggregateAllocationReleaseV1(typeName, a.checked.Types)
	return err == nil && supported
}

func (a *canonicalAggregateAdmissionV1) function(sig FuncSig) bool {
	if a.fn.Decl == nil || sig.Generic || sig.Async || sig.ThrowsType != "" ||
		(!a.scalar(sig.ReturnType) &&
			!localAggregateResultHasReleaseContractV1(sig, a.checked.Types)) ||
		len(a.fn.Decl.TypeParams) != 0 {
		return false
	}
	for i, name := range sig.ParamTypes {
		if a.aggregate(name) {
			owner := releaseOwnershipAt(sig.ParamOwnership, i)
			if owner != "consume" && !(owner == "inout" &&
				i < len(sig.ParamReleaseDescriptors) && sig.ParamReleaseDescriptors[i] != nil) {
				return false
			}
		} else if releaseOwnershipAt(sig.ParamOwnership, i) == "inout" {
			return false
		} else if !a.scalar(name) && !ownedAllocationSliceType(name) {
			return false
		}
		if i < len(a.fn.Decl.Params) && ownedAllocationSliceType(name) &&
			releaseOwnershipAt(sig.ParamOwnership, i) == "consume" {
			a.ownedSlices[a.fn.Decl.Params[i].Name] = true
		}
	}
	body := canonicalAggregateStraightLineBodyV1(a.fn.Decl.Body)
	for index, stmt := range body {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			typeName := a.fn.Locals[s.Name].TypeName
			if typeName == "island" {
				if !a.localIslandConstructorV1(s) {
					return false
				}
				continue
			}
			if a.aggregate(typeName) {
				if call, ok := s.Value.(*frontend.CallExpr); ok {
					if !a.call(call, true) {
						return false
					}
					a.aggregateLocals[s.Name] = 0
					a.ownedAggregates[s.Name] = true
					continue
				}
				value, ok := s.Value.(*frontend.StructLitExpr)
				if !ok || !a.constructor(value) {
					return false
				}
				a.aggregateLocals[s.Name] = 0
				a.ownedAggregates[s.Name] = a.constructorHasAuthority(value)
			} else if !a.scalar(typeName) && !ownedAllocationSliceType(typeName) {
				return false
			}
			valid := false
			if call, ok := s.Value.(*frontend.CallExpr); ok && ownedAllocationSliceType(typeName) {
				if a.localRegionSliceConstructorV1(call, typeName) {
					valid = true // The island retains ownership of this borrowed header.
					if a.regionViews == nil {
						a.regionViews = map[string]bool{}
					}
					a.regionViews[s.Name] = true
				} else {
					valid = a.call(call, true)
					a.ownedSlices[s.Name] = valid
				}
			} else {
				valid = a.expr(s.Value)
			}
			if !valid {
				return false
			}
			if value, ok := s.Value.(*frontend.StructLitExpr); ok {
				a.recordConstructorInputs(value)
			}
		case *frontend.ReturnStmt:
			if index != len(body)-1 || !a.expr(s.Value) {
				return false
			}
			if a.aggregate(sig.ReturnType) && !a.namedOwnedResultV1(s.Value, sig) {
				return false
			}
		case *frontend.AssignStmt:
			if a.regionIndexAssignmentV1(s) {
				continue
			}
			if a.inoutAllocationAssignmentV1(s, sig) {
				continue
			}
			if s.AllocationFieldWriteV1 {
				if !a.pendingFieldReplacement(s) {
					return false
				}
				continue
			}
			root, named := s.Target.(*frontend.IdentExpr)
			value, constructed := s.Value.(*frontend.StructLitExpr)
			if !named || !constructed || !a.ownedAggregates[root.Name] ||
				a.stagedFields[root.Name] ||
				a.aggregateLocals[root.Name] > 1 || a.nestedLocals[root.Name] || !a.constructor(value) ||
				!a.constructorHasAuthority(value) || !a.expr(value) {
				return false
			}
			a.localDropped[root.Name] = false
			delete(a.partialFields, root.Name)
			a.reassigned[root.Name] = true
			a.aggregateLocals[root.Name] = 0
			a.recordConstructorInputs(value)
		case *frontend.ExprStmt:
			if !a.expr(s.Expr) {
				return false
			}
		case *frontend.DropStmt:
			if id, named := s.Value.(*frontend.IdentExpr); named && a.islandLocals[id.Name] {
				a.islandLocals[id.Name] = false
				continue
			}
			if !a.entryLeafDrop(s.Value) && !a.localLeafDrop(s.Value) && !a.wholeAggregateDrop(s.Value) {
				return false
			}
		default:
			// CFG, field reinitialization and exceptional exits require additional
			// source lifecycle planning.
			return false
		}
	}
	for local, count := range a.aggregateLocals {
		if a.localDropped[local] && count != 0 {
			return false // A partial local cannot escape through a call or constructor.
		}
		if count != 1 && (count != 0 || !a.ownedAggregates[local]) {
			return false
		}
	}
	return true
}

// An unclaimed local preserves its original sibling bindings. A partial local
// needs an exact restoration plan that replaces every retired leaf. Intermediate
// stages retain exact leaf-scoped cleanup obligations until completion or exit.
func (a *canonicalAggregateAdmissionV1) pendingFieldReplacement(s *frontend.AssignStmt) bool {
	var base frontend.Expr = s.Target
	for {
		field, ok := base.(*frontend.FieldAccessExpr)
		if !ok {
			break
		}
		base = field.Base
	}
	root, named := base.(*frontend.IdentExpr)
	replacement, direct := s.Value.(*frontend.IdentExpr)
	if !named || !direct || !a.ownedAggregates[root.Name] ||
		a.aggregateLocals[root.Name] != 0 ||
		a.nestedLocals[root.Name] || !a.ownedSlices[replacement.Name] {
		return false
	}
	if a.localDropped[root.Name] {
		path, known := resourcePathForExpr(s.Target)
		if !known || !a.partialFields[root.Name][path] {
			return false
		}
		delete(a.partialFields[root.Name], path)
		a.localDropped[root.Name] = len(a.partialFields[root.Name]) != 0
		if a.stagedFields == nil {
			a.stagedFields = map[string]bool{}
		}
		a.stagedFields[root.Name] = a.localDropped[root.Name]
		if a.restoredFields == nil {
			a.restoredFields = map[string]map[string]bool{}
		}
		if a.localDropped[root.Name] {
			if a.restoredFields[root.Name] == nil {
				a.restoredFields[root.Name] = map[string]bool{}
			}
			a.restoredFields[root.Name][path] = true
		} else {
			delete(a.restoredFields, root.Name)
		}
	}
	a.reassigned[root.Name] = true
	return true
}

func (a *canonicalAggregateAdmissionV1) localLeafDrop(expr frontend.Expr) bool {
	field, ok := expr.(*frontend.FieldAccessExpr)
	if !ok {
		return false
	}
	var fields []string
	var base frontend.Expr = field
	for {
		part, ok := base.(*frontend.FieldAccessExpr)
		if !ok {
			break
		}
		fields = append(fields, part.Field)
		base = part.Base
	}
	root, ok := base.(*frontend.IdentExpr)
	if !ok || !a.ownedAggregates[root.Name] {
		return false
	}
	typeName := a.fn.Locals[root.Name].TypeName
	for index := len(fields) - 1; index >= 0; index-- {
		info := a.checked.Types[typeName]
		if info == nil || info.Kind != TypeStruct {
			return false
		}
		typeName = ""
		for _, member := range info.Fields {
			if member.Name == fields[index] {
				typeName = member.TypeName
				break
			}
		}
	}
	if !ownedAllocationSliceType(typeName) {
		return false
	}
	a.localDropped[root.Name] = true
	if path, known := resourcePathForExpr(expr); known {
		if a.restoredFields[root.Name][path] {
			delete(a.restoredFields[root.Name], path)
			a.stagedFields[root.Name] = len(a.restoredFields[root.Name]) != 0
		}
		if a.partialFields == nil {
			a.partialFields = map[string]map[string]bool{}
		}
		if a.partialFields[root.Name] == nil {
			a.partialFields[root.Name] = map[string]bool{}
		}
		a.partialFields[root.Name][path] = true
	}
	return true
}

func (a *canonicalAggregateAdmissionV1) wholeAggregateDrop(expr frontend.Expr) bool {
	root, ok := expr.(*frontend.IdentExpr)
	if !ok || a.localDropped[root.Name] {
		return false
	}
	if a.ownedAggregates[root.Name] {
		a.localDropped[root.Name] = true
		return true
	}
	sig := a.checked.FuncSigs[a.fn.Name]
	for index, param := range a.fn.Decl.Params {
		if param.Name == root.Name && releaseOwnershipAt(sig.ParamOwnership, index) == "consume" &&
			a.aggregate(sig.ParamTypes[index]) {
			a.localDropped[root.Name] = true
			return true
		}
	}
	return false
}

func (a *canonicalAggregateAdmissionV1) constructorHasAuthority(
	value *frontend.StructLitExpr,
) bool {
	for _, field := range value.Fields {
		switch v := field.Value.(type) {
		case *frontend.NumberExpr, *frontend.BoolLitExpr:
			continue
		case *frontend.IdentExpr:
			name := a.fn.Locals[v.Name].TypeName
			if !a.scalar(name) && !a.ownedSlices[v.Name] && !a.ownedAggregates[v.Name] {
				return false
			}
		case *frontend.StructLitExpr:
			if !a.constructorHasAuthority(v) {
				return false
			}
		case *frontend.CallExpr:
			if !a.inlineAllocation(v) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (a *canonicalAggregateAdmissionV1) constructor(value *frontend.StructLitExpr) bool {
	for _, field := range value.Fields {
		switch v := field.Value.(type) {
		case *frontend.NumberExpr, *frontend.BoolLitExpr:
			continue
		case *frontend.IdentExpr:
			if a.aggregate(a.fn.Locals[v.Name].TypeName) {
				if _, local := a.aggregateLocals[v.Name]; !local {
					return false
				}
			}
		case *frontend.StructLitExpr:
			if !a.constructor(v) {
				return false
			}
		case *frontend.CallExpr:
			if !a.inlineAllocation(v) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (a *canonicalAggregateAdmissionV1) inlineAllocation(call *frontend.CallExpr) bool {
	name, err := resolveCheckedCallName(call.Name, a.checked.FuncSigs,
		a.fn.Module, a.fn.Imports, call.At)
	return err == nil && ownedAllocationSliceBuiltin(name) && a.call(call, true)
}

func (a *canonicalAggregateAdmissionV1) recordConstructorInputs(value *frontend.StructLitExpr) {
	for _, field := range value.Fields {
		switch v := field.Value.(type) {
		case *frontend.IdentExpr:
			if _, local := a.aggregateLocals[v.Name]; local {
				a.aggregateLocals[v.Name]++
				a.nestedLocals[v.Name] = true
			}
		case *frontend.StructLitExpr:
			a.recordConstructorInputs(v)
		}
	}
}

func (a *canonicalAggregateAdmissionV1) entryLeafDrop(expr frontend.Expr) bool {
	field, ok := expr.(*frontend.FieldAccessExpr)
	if !ok {
		return false
	}
	var fields []string
	var base frontend.Expr = field
	for {
		part, ok := base.(*frontend.FieldAccessExpr)
		if !ok {
			break
		}
		fields = append(fields, part.Field)
		base = part.Base
	}
	root, ok := base.(*frontend.IdentExpr)
	if !ok {
		return false
	}
	sig := a.checked.FuncSigs[a.fn.Name]
	for i, param := range a.fn.Decl.Params {
		if param.Name != root.Name || releaseOwnershipAt(sig.ParamOwnership, i) != "consume" {
			continue
		}
		typeName := sig.ParamTypes[i]
		for j := len(fields) - 1; j >= 0; j-- {
			info := a.checked.Types[typeName]
			if info == nil || info.Kind != TypeStruct {
				return false
			}
			typeName = ""
			for _, member := range info.Fields {
				if member.Name == fields[j] {
					typeName = member.TypeName
					break
				}
			}
		}
		if ownedAllocationSliceType(typeName) {
			a.localDropped[root.Name] = true
			return true
		}
		return false
	}
	return false
}

func (a *canonicalAggregateAdmissionV1) expr(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case *frontend.NumberExpr, *frontend.BoolLitExpr, *frontend.IdentExpr:
		return true
	case *frontend.BinaryExpr:
		if e.Op == frontend.TokenAmpAmp || e.Op == frontend.TokenPipePipe {
			return false
		}
		return a.expr(e.Left) && a.expr(e.Right)
	case *frontend.UnaryExpr:
		return a.expr(e.X)
	case *frontend.FieldAccessExpr:
		return a.expr(e.Base)
	case *frontend.IndexExpr:
		return a.expr(e.Base) && a.expr(e.Index)
	case *frontend.StructLitExpr:
		return a.constructor(e)
	case *frontend.CallExpr:
		return a.call(e, false)
	}
	return false
}

func (a *canonicalAggregateAdmissionV1) call(call *frontend.CallExpr, allocation bool) bool {
	name, err := resolveCheckedCallName(call.Name, a.checked.FuncSigs,
		a.fn.Module, a.fn.Imports, call.At)
	if err != nil {
		return false
	}
	sig := a.checked.FuncSigs[name]
	if sig.Async || sig.ThrowsType != "" {
		return false
	}
	if !a.scalar(sig.ReturnType) && !(allocation && (ownedAllocationSliceBuiltin(name) ||
		localAggregateResultHasReleaseContractV1(sig, a.checked.Types))) {
		return false
	}
	for i, arg := range call.Args {
		if i >= len(sig.ParamTypes) {
			return false
		}
		owner := releaseOwnershipAt(sig.ParamOwnership, i)
		if a.aggregate(sig.ParamTypes[i]) {
			root, ok := arg.(*frontend.IdentExpr)
			inout := owner == "inout" && i < len(sig.ParamReleaseDescriptors) &&
				sig.ParamReleaseDescriptors[i] != nil
			if !ok || owner != "consume" && !inout {
				return false
			}
			if a.localDropped[root.Name] {
				return false // A later reinitialization cannot repair this earlier escape.
			}
			if _, local := a.aggregateLocals[root.Name]; local && !inout {
				a.aggregateLocals[root.Name]++
			}
			if _, local := a.aggregateLocals[root.Name]; local && inout {
				// The authenticated inout summary returns allocation authority.
				// PLIR separately proves inactive cleanup for incoming borrowed views.
				a.ownedAggregates[root.Name] = true
			}
		} else if owner == "inout" {
			return false
		}
		if !a.expr(arg) {
			return false
		}
	}
	a.callees = append(a.callees, name)
	return true
}

// Only a complete named root has a source-bound PLIR return transfer. Inline
// constructors, field results and control-flow joins retain their quarantine.
func (a *canonicalAggregateAdmissionV1) namedOwnedResultV1(
	expr frontend.Expr, sig FuncSig,
) bool {
	root, ok := expr.(*frontend.IdentExpr)
	if !ok || a.fn.Locals[root.Name].TypeName != sig.ReturnType ||
		a.localDropped[root.Name] || a.stagedFields[root.Name] || a.nestedLocals[root.Name] ||
		a.aggregateLocals[root.Name] != 0 {
		return false
	}
	if a.ownedAggregates[root.Name] {
		return true
	}
	for index, param := range a.fn.Decl.Params {
		if param.Name == root.Name && releaseOwnershipAt(sig.ParamOwnership, index) == "consume" {
			return true
		}
	}
	return false
}
