package semantics

import "tetra_language/compiler/internal/frontend"

// closureCollectionBirthV18 proves a fresh owner birth for a local collection
// whose elements own storage ([]String, []Record): its value is a direct
// core.collection_new call. A closure that captures such a local moves the
// whole collection into its environment, exactly like an owned []u8 capture:
// the environment record owns the collection, the local becomes unavailable,
// and the environment release releases the collection and every element.
// Every predecessor gate stays in force: a source ended by drop, reassignment
// or consume, a root born outside the loop that creates the closure, a nested
// environment and a mixed capture keep their typed refusals.
func (c *closureContextV7) closureCollectionBirthV18(
	expr frontend.Expr, typ frontend.TypeRef,
) bool {
	if !closureOwnedElementCollectionV18(typ) {
		return false
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.TypeArgs) != 1 || len(call.Args) != 1 ||
		!collectionNewBuiltinV1(call.Name) || c.program.lookup(c.file, call.Name) != nil {
		return false
	}
	return true
}

// closureOwnedElementCollectionV18 reports a slice whose element is not plain
// closure data, such as []String or []Named.
func closureOwnedElementCollectionV18(ref frontend.TypeRef) bool {
	return ref.Kind == frontend.TypeRefSlice && ref.Elem != nil && !closureCaptureDataTypeV7(ref)
}

// closureDefaultBorrowParamV18 returns parameter i of fn. A function-typed
// parameter with no ownership marker reads as borrow when the callee body only
// calls it directly: no alias, return, store, reassignment, method access or
// forwarding exists, so the caller keeps the environment and its release. Every
// other unmarked parameter keeps the explicit-marker refusal.
func closureDefaultBorrowParamV18(fn *frontend.FuncDecl, i int) frontend.ParamDecl {
	param := fn.Params[i]
	if param.Ownership == "" && param.Type.Kind == frontend.TypeRefFunction &&
		closureNestedCaptureCallsOnlyV12(fn.Body, param.Name) {
		param.Ownership = "borrow"
	}
	return param
}

// closureDefaultBorrowErasedParamsV18 applies the same calls-only borrow
// reading to the parameters of fn that receive a managed environment through
// the erased carrier ABI. The erased path checks fn itself, not a specialized
// copy, so the reading is recorded on fn; it is deterministic, so a caller and
// the callee walk reach the same marker in either order.
func closureDefaultBorrowErasedParamsV18(
	fn *frontend.FuncDecl, envs map[int]*closureEnvironmentV7,
) {
	for i, env := range envs {
		if env != nil && i < len(fn.Params) {
			fn.Params[i].Ownership = closureDefaultBorrowParamV18(fn, i).Ownership
		}
	}
}

// closureCollectionCaptureGatesV18 applies the owned-element collection
// environment gates after the capture walk: the throwing gate, then the
// mixed-resource gate.
func (c *closureContextV7) closureCollectionCaptureGatesV18(
	closure *frontend.ClosureExpr, captures []frontend.ClosureCapture,
) error {
	if err := c.closureThrowingCollectionCaptureV18(closure, captures); err != nil {
		return err
	}
	return c.closureMixedCollectionCaptureV18(captures)
}

// closureThrowingCollectionCaptureV18 refuses an environment that owns a
// collection with owned elements when the creating function or the closure
// itself throws. The v2 release plan has no unwind release for such an
// environment: a throwing creator fails in lowering at the next call, and a
// throwing invoke fails the checker on its generated name. The refusal is
// typed here instead. Borrowed captures and environments without such a
// collection keep their existing paths.
func (c *closureContextV7) closureThrowingCollectionCaptureV18(
	closure *frontend.ClosureExpr, captures []frontend.ClosureCapture,
) error {
	creator := c.fn != nil && c.fn.HasThrows
	invoke := closure != nil && closure.Decl != nil && closure.Decl.HasThrows
	if !creator && !invoke {
		return nil
	}
	for _, capture := range captures {
		if c.locals[capture.Name].unavailable && closureOwnedElementCollectionV18(capture.Type) {
			return lifetimeDiagnosticf(capture.At,
				"managed closure capture '%s' with owned elements in a throwing function "+
					"or closure requires an unwind release proof", capture.Name)
		}
	}
	return nil
}

// closureMixedCollectionCaptureV18 refuses an environment that owns a
// collection with owned elements next to an owned String or primitive-slice
// resource. The canonical release plan has no aggregate-transfer lifecycle for
// such a record, so the refusal is typed here instead of failing in lowering.
// An owned capture is the one the capture walk made unavailable. Environments
// of only owned-element collections, of one such collection and plain data, or
// with borrowed captures keep their existing paths.
func (c *closureContextV7) closureMixedCollectionCaptureV18(
	captures []frontend.ClosureCapture,
) error {
	collection, resource := "", ""
	var at frontend.Position
	for _, capture := range captures {
		if !c.locals[capture.Name].unavailable {
			continue
		}
		switch {
		case closureOwnedElementCollectionV18(capture.Type):
			collection, at = capture.Name, capture.At
		case closureResourceTypeV7(capture.Type) && resource == "":
			resource = capture.Name
		}
	}
	if collection == "" || resource == "" {
		return nil
	}
	return lifetimeDiagnosticf(at,
		"managed closure capture '%s' with owned elements cannot share an environment "+
			"with resource capture '%s' without an aggregate-transfer release proof",
		collection, resource)
}
