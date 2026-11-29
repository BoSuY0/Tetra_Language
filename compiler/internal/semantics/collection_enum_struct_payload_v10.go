package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

func (p *collectionEnumSourceV8) enumProducerV10(expr frontend.Expr, info *TypeInfo) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || info == nil || !p.ownerBirth(expr) {
		return false
	}
	name, err := resolveKnownCallName(call.Name, p.flow.funcs,
		p.flow.module, p.flow.imports, call.At)
	sig, found := p.flow.funcs[name]
	return err == nil && found && !sig.Generic && sig.ReleaseLifecycleUnsupported == "" &&
		sig.ReturnType == info.Name && sig.ReturnReleaseDescriptor != nil &&
		sig.ReturnReleaseDescriptor.Kind == releasecontract.DescriptorRefConcrete
}

func (p *collectionEnumSourceV8) enumBorrowArgumentV10(
	call *frontend.CallExpr, index int, info *TypeInfo,
) bool {
	name, err := resolveKnownCallName(call.Name, p.flow.funcs,
		p.flow.module, p.flow.imports, call.At)
	sig := p.flow.funcs[name]
	if err != nil || sig.Async || sig.ThrowsType != "" || index >= len(sig.ParamOwnership) ||
		sig.ParamOwnership[index] != "borrow" ||
		!p.enumProducerV10(call, info) && !p.flow.scalarFieldTypeV1(sig.ReturnType) {
		return false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "consume" || ownership == "inout" {
			return false
		}
	}
	return true
}

func (p *collectionEnumSourceV8) caseBirthV10(expr frontend.Expr, info *TypeInfo) bool {
	if info == nil || info.Kind != TypeEnum {
		return false
	}
	if call, direct := expr.(*frontend.CallExpr); direct {
		name, _, found, err := resolveEnumCaseConstructorCall(
			call, p.flow.types, p.flow.module, p.flow.imports,
		)
		return err == nil && found && name == info.Name
	}
	if field, empty := expr.(*frontend.FieldAccessExpr); empty {
		base, named := field.Base.(*frontend.IdentExpr)
		if !named {
			return false
		}
		name, err := resolveTypeName(&frontend.TypeRef{Name: base.Name},
			p.flow.module, p.flow.imports)
		variant, found := info.CaseMap[field.Field]
		return err == nil && name == info.Name && found && len(variant.PayloadTypes) == 0
	}
	return false
}

func (p *collectionEnumSourceV8) structBirthV10(expr frontend.Expr) bool {
	_, literal := expr.(*frontend.StructLitExpr)
	return literal
}

func (p *collectionEnumSourceV8) structPayloadV10(
	expr frontend.Expr, name string, supported bool,
) error {
	leaves, flat := OwnedReleaseLeavesV2(name, p.flow.types)
	if !supported || !flat || len(leaves) == 0 {
		return ownershipDiagnosticf(expr.Pos(),
			"enum collection struct payload requires unguarded owned field claims")
	}
	for _, leaf := range leaves {
		switch {
		case ownedAllocationSliceType(leaf.TypeName) ||
			ownedCollectionReleaseV7(leaf.TypeName, p.flow.types):
			// An owned slice or nested enum-collection leaf keeps its prior claim.
		case ownedStringLeafV7(leaf.TypeName, p.flow.types) && !strings.Contains(leaf.Path, "."):
			// A direct owned String field gets its own release leaf. A nested
			// String (a struct field of a struct field) stays refused this wave.
		default:
			return ownershipDiagnosticf(expr.Pos(),
				"enum collection struct payload field '%s' lacks an independent owner claim", leaf.Path)
		}
	}
	if source, named := expr.(*frontend.IdentExpr); named && p.structs[source.Name] {
		if p.consumed[source.Name] {
			return ownershipDiagnosticf(expr.Pos(),
				"enum collection payload source '%s' is used after consume", source.Name)
		}
		p.consumed[source.Name] = true
		return nil
	}
	if p.structBirthV10(expr) {
		// read already checked and retired each literal field source.
		return nil
	}
	return ownershipDiagnosticf(expr.Pos(),
		"enum collection struct payload requires a local struct literal owner")
}
