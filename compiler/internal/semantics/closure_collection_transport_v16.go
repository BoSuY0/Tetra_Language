package semantics

import "tetra_language/compiler/internal/frontend"

// closureCollectionTransportRootV16 reports a canonical owned closure
// collection `[]E` that may cross a function boundary as one whole root. E is
// a closure element with the checked collection element proof: an erased
// carrier, a struct record of carriers and capture data, or an enum of them.
// The collection root is then an ordinary owned collection allocation: a
// borrow parameter only reads it, a consume parameter receives the root and
// its exact element walk, and a returned root moves to the caller. Nested,
// optional and fixed-array roots keep the boundary refusal.
func (c *closureContextV7) closureCollectionTransportRootV16(ref frontend.TypeRef) bool {
	if c == nil || ref.Kind != frontend.TypeRefSlice || ref.Elem == nil {
		return false
	}
	elem := *ref.Elem
	switch elem.Kind {
	case frontend.TypeRefSlice, frontend.TypeRefArray, frontend.TypeRefOptional:
		return false
	case frontend.TypeRefNamed:
		if len(elem.TypeArgs) != 0 {
			return false
		}
	}
	if !c.selectedClosureStorageV12(elem, true) {
		return false
	}
	if elem.Kind == frontend.TypeRefFunction {
		return c.closureCollectionElementProofV12(elem)
	}
	if _, decl := c.closureEnumDeclV12(elem); decl != nil {
		return c.closureCollectionEnumElementV16(decl)
	}
	return c.closureCollectionElementProofV12(elem) &&
		!c.closureCollectionFieldNestsStorageV16(elem)
}

// An enum element qualifies when every closure-bearing payload is a direct
// function value; a payload that nests closure storage keeps the refusal.
func (c *closureContextV7) closureCollectionEnumElementV16(decl *frontend.EnumDecl) bool {
	direct := false
	for _, variant := range decl.Cases {
		for _, payload := range variant.Payload {
			if payload.Kind == frontend.TypeRefFunction {
				direct = direct || c.closureStorageSignatureUsedV12(payload)
				continue
			}
			if c.selectedClosureStorageV12(payload, true) {
				return false
			}
		}
	}
	return direct
}

// A record field that holds a collection, an optional or another record of
// closure storage needs its own boundary proof.
func (c *closureContextV7) closureCollectionFieldNestsStorageV16(ref frontend.TypeRef) bool {
	for _, field := range c.erasedStructFieldsV8(ref) {
		if field.Kind == frontend.TypeRefFunction || closureCaptureDataTypeV7(field) {
			continue
		}
		if c.selectedClosureStorageV12(field, true) {
			return true
		}
	}
	return false
}

// closureCollectionTransportParamV16 admits a borrow (explicit or default) or
// consume parameter whose type is a whole closure collection root. An inout
// parameter keeps the refusal: restoring every element on every exit needs a
// separate proof.
func (c *closureContextV7) closureCollectionTransportParamV16(param frontend.ParamDecl) bool {
	switch param.Ownership {
	case "", "borrow", "consume":
		return c.closureCollectionTransportRootV16(param.Type)
	}
	return false
}

// normalizeClosureCollectionSignaturesV16 rewrites admitted boundary types to
// their erased carrier form, so a `[]fn() -> Int` parameter or result names
// the same collection type as the local root built by collection_new.
func (p *closureProgramV7) normalizeClosureCollectionSignaturesV16() {
	for _, file := range p.world.Files {
		c := &closureContextV7{program: p, file: file}
		for _, fn := range file.Funcs {
			borrowed := map[string]bool{}
			for i := range fn.Params {
				if c.closureCollectionTransportParamV16(fn.Params[i]) {
					fn.Params[i].Type = c.normalizeClosureStorageRefV12(fn.Params[i].Type, false)
					borrowed[fn.Params[i].Name] = fn.Params[i].Ownership == "borrow"
				}
			}
			p.restoreClosureCollectionBorrowsV18(fn, borrowed)
			if c.closureCollectionTransportRootV16(fn.ReturnType) {
				fn.ReturnType = c.normalizeClosureStorageRefV12(fn.ReturnType, false)
			}
		}
	}
}
