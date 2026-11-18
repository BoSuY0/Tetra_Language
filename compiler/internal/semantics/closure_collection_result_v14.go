package semantics

import "tetra_language/compiler/internal/frontend"

// A returned enum whose cases carry function values directly is one whole
// result carrier: the caller receives the single erased closure owner that the
// callee built, exactly as for a returned function value. A case that nests
// closure storage inside a collection or record keeps the boundary refusal.
func (c *closureContextV7) closureWholeResultCarrierV14(ref frontend.TypeRef) bool {
	if c == nil || ref.Kind != frontend.TypeRefNamed || len(ref.TypeArgs) != 0 {
		return false
	}
	_, decl := c.closureEnumDeclV12(ref)
	if decl == nil {
		return false
	}
	direct := false
	for _, variant := range decl.Cases {
		for _, payload := range variant.Payload {
			if payload.Kind == frontend.TypeRefFunction {
				direct = true
				continue
			}
			if c.selectedClosureStorageV12(payload, true) {
				return false
			}
		}
	}
	return direct
}
