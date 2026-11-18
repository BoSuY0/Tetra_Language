package semantics

import (
	"maps"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// A closure enum collection root that this function did not build with
// collection_new crosses a function boundary as one whole owner: a borrow or
// consume parameter, or a local bound to a call result. Its slot facts are not
// known here, so a take or a match view relies on the runtime filled check of
// the guarded slot (an empty slot traps before any payload word is loaded). A
// slot taken in this function is known empty until a put restores it, and a
// put into such a root is admitted only into a slot this function emptied.
const (
	collectionEnumBoundaryBorrowV18  = "borrow"
	collectionEnumBoundaryConsumeV18 = "consume"
	collectionEnumBoundaryResultV18  = "result"
)

// collectionEnumClosureRootV18 reports a `[]E` root whose element E is a
// closure carrier, a record with a direct closure carrier field, or an enum
// with a direct closure carrier payload. Other enum collections keep their
// local-only proof.
func collectionEnumClosureRootV18(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeSlice || info.CollectionElement == nil ||
		info.CollectionElement.EnumV7 == nil {
		return false
	}
	element := types[info.ElemType]
	if closureCarrierTypeV12(info.ElemType) {
		return true
	}
	if element == nil {
		return false
	}
	switch element.Kind {
	case TypeStruct:
		for _, field := range element.Fields {
			if closureCarrierTypeV12(field.TypeName) {
				return true
			}
		}
	case TypeEnum:
		for _, variant := range element.EnumCases {
			for _, payload := range variant.PayloadTypes {
				if closureCarrierTypeV12(payload) {
					return true
				}
			}
		}
	}
	return false
}

func (p *collectionEnumSourceV8) seedBoundaryRootsV18(fn *frontend.FuncDecl) {
	p.boundaryV18, p.emptiedV18 = map[string]string{}, map[string]map[string]bool{}
	p.takenV18 = map[string]bool{}
	for _, param := range fn.Params {
		local, found := p.flow.locals[param.Name]
		if !found || !collectionEnumClosureRootV18(local.TypeName, p.flow.types) {
			continue
		}
		switch param.Ownership {
		case collectionEnumBoundaryBorrowV18:
			// A throw past an empty borrowed slot would leave the caller a hole.
			if fn.HasThrows {
				continue
			}
			fallthrough
		case collectionEnumBoundaryConsumeV18:
			p.roots[param.Name] = map[string]bool{}
			p.boundaryV18[param.Name] = param.Ownership
		}
	}
}

// slotReadableV18 is the slot fact a take or a match view needs.
func (p *collectionEnumSourceV8) slotReadableV18(root, key string) bool {
	if key == "" {
		return false
	}
	if p.roots[root][key] {
		return true
	}
	return p.boundaryV18[root] != "" && !p.emptiedV18[root][key]
}

func (p *collectionEnumSourceV8) markTakenV18(root, key string) {
	if p.boundaryV18[root] == "" || key == "" {
		return
	}
	if p.emptiedV18[root] == nil {
		p.emptiedV18[root] = map[string]bool{}
	}
	p.emptiedV18[root][key] = true
	p.takenV18[root] = true
}

// handBorrowedHolesV18 runs after the enum walk proved that every exit puts
// each slot taken from a borrowed root back and that the function cannot
// throw. The collection hole walker then treats the root like a consumed one:
// a hole needs no restore of its own, and a call that cannot name the root may
// run while the observed element is out. The enum walk keeps the borrow
// limits: the root is never moved, returned or replaced.
func (p *collectionEnumSourceV8) handBorrowedHolesV18() {
	for name := range p.takenV18 {
		if p.boundaryV18[name] == collectionEnumBoundaryBorrowV18 &&
			p.flow.owners[name] == collectionEnumBoundaryBorrowV18 {
			p.flow.owners[name] = collectionEnumBoundaryConsumeV18
		}
	}
}

// putBoundaryV18 checks a put into a boundary root and records it. It reports
// false for a local root, whose put keeps the local proof.
func (p *collectionEnumSourceV8) putBoundaryV18(
	stmt *frontend.AssignStmt, root, key string,
) (bool, error) {
	if p.boundaryV18[root] == "" {
		return false, nil
	}
	if key == "" || !p.emptiedV18[root][key] {
		return true, ownershipDiagnosticf(stmt.At,
			"enum collection put into a boundary root requires a slot emptied by a local take")
	}
	delete(p.emptiedV18[root], key)
	return true, nil
}

// wholeRootCallMoveV18 reports a whole local or consumed closure collection
// root passed to a consume parameter of a checked nonthrowing callee.
func (p *collectionEnumSourceV8) wholeRootCallMoveV18(
	call *frontend.CallExpr, index int,
) (string, bool) {
	arg, named := call.Args[index].(*frontend.IdentExpr)
	if !named || p.roots[arg.Name] == nil || p.consumed[arg.Name] ||
		p.boundaryV18[arg.Name] == collectionEnumBoundaryBorrowV18 ||
		!collectionEnumClosureRootV18(p.flow.locals[arg.Name].TypeName, p.flow.types) {
		return "", false
	}
	name, err := resolveKnownCallName(call.Name, p.flow.funcs,
		p.flow.module, p.flow.imports, call.At)
	sig, found := p.flow.funcs[name]
	if err != nil || !found || sig.Generic || sig.Async || sig.ThrowsType != "" ||
		index >= len(sig.ParamOwnership) || sig.ParamOwnership[index] != "consume" ||
		index >= len(sig.ParamTypes) || sig.ParamTypes[index] != p.flow.locals[arg.Name].TypeName {
		return "", false
	}
	return arg.Name, true
}

// wholeRootReturnV18 reports `return root` that moves a whole local or
// consumed closure collection root to the caller as the function result.
func (p *collectionEnumSourceV8) wholeRootReturnV18(stmt *frontend.ReturnStmt) (string, bool) {
	root, named := stmt.Value.(*frontend.IdentExpr)
	if !named || p.roots[root.Name] == nil || p.consumed[root.Name] ||
		p.boundaryV18[root.Name] == collectionEnumBoundaryBorrowV18 ||
		p.flow.returnType == "" || p.flow.locals[root.Name].TypeName != p.flow.returnType ||
		!collectionEnumClosureRootV18(p.flow.returnType, p.flow.types) {
		return "", false
	}
	return root.Name, true
}

// resultRootBirthV18 reports a local bound to the whole closure collection
// result of a checked nonthrowing owned producer.
func (p *collectionEnumSourceV8) resultRootBirthV18(stmt *frontend.LetStmt) bool {
	call, direct := stmt.Value.(*frontend.CallExpr)
	typeName := p.flow.locals[stmt.Name].TypeName
	if !direct || !collectionEnumClosureRootV18(typeName, p.flow.types) {
		return false
	}
	name, err := resolveKnownCallName(call.Name, p.flow.funcs,
		p.flow.module, p.flow.imports, call.At)
	sig, found := p.flow.funcs[name]
	if err != nil || !found || sig.Generic || sig.Async || sig.ThrowsType != "" ||
		sig.ReturnType != typeName || sig.ReturnOwnership != "" ||
		sig.ReturnReleaseDescriptor == nil ||
		sig.ReturnReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete {
		return false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "inout" {
			return false
		}
	}
	return true
}

func (p *collectionEnumSourceV8) cloneBoundaryV18(copy *collectionEnumSourceV8) {
	copy.boundaryV18 = maps.Clone(p.boundaryV18)
	copy.emptiedV18 = map[string]map[string]bool{}
	for name, slots := range p.emptiedV18 {
		copy.emptiedV18[name] = maps.Clone(slots)
	}
}

// A slot emptied on either path may be empty after the join.
func (p *collectionEnumSourceV8) joinBoundaryV18(other collectionEnumSourceV8) {
	for name, slots := range other.emptiedV18 {
		for key, emptied := range slots {
			if !emptied {
				continue
			}
			if p.emptiedV18[name] == nil {
				p.emptiedV18[name] = map[string]bool{}
			}
			p.emptiedV18[name][key] = true
		}
	}
	for name, kind := range other.boundaryV18 {
		if p.boundaryV18[name] == "" {
			p.boundaryV18[name] = kind
		}
	}
}

// borrowRestoredV18 refuses an exit that leaves a slot of a borrowed root
// empty: the caller still owns that slot and expects its value back.
func (p *collectionEnumSourceV8) borrowRestoredV18(at frontend.Position) error {
	for name, kind := range p.boundaryV18 {
		if kind != collectionEnumBoundaryBorrowV18 {
			continue
		}
		for _, emptied := range p.emptiedV18[name] {
			if emptied {
				return ownershipDiagnosticf(at,
					"enum collection borrow root must restore every taken slot before exit")
			}
		}
	}
	return nil
}
