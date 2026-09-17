package semantics

import "tetra_language/compiler/internal/frontend"

// HasCanonicalRawTryReleaseV1 identifies source whose only exceptional edges
// are direct raw allocation attempts. Inactive freed constructors also use
// this closed lifecycle, including functions without an allocation attempt.
// PLIR must independently prove owner
// birth on success and complete cleanup on each failure before lowering.
// This does not admit raw code generation or replace the PLIR lifecycle proof.
func HasCanonicalRawTryReleaseV1(fn *frontend.FuncDecl, sig FuncSig) bool {
	return HasCanonicalRawTryReleaseWithCallsV3(fn, sig, nil)
}

func HasCanonicalRawTryReleaseWithCallsV3(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig,
) bool {
	if fn == nil || sig.Async || len(fn.TypeParams) != 0 ||
		(sig.ThrowsType != "" && sig.ThrowsType != memoryRawAllocateErrorType) ||
		sig.ReturnOwnership != "" ||
		sig.ReturnReleaseDescriptor != nil || sig.ThrowReleaseDescriptor != nil {
		return false
	}
	entryOwners := 0
	for index, ownership := range sig.ParamOwnership {
		ownedRaw := index < len(sig.ParamTypes) && ownership == "consume" &&
			(sig.ParamTypes[index] == "raw.Allocator" || sig.ParamTypes[index] == "raw.Allocation")
		if ownership != "" && ownership != "borrow" && !ownedRaw {
			return false
		}
		if ownedRaw {
			entryOwners++
		}
	}
	for index, ref := range sig.ParamReleaseDescriptors {
		if ref != nil && (index >= len(sig.ParamTypes) || index >= len(sig.ParamOwnership) ||
			sig.ParamOwnership[index] != "consume" ||
			!MemoryRawReleaseReferenceMatchesV1(sig.ParamTypes[index], ref)) {
			return false
		}
	}
	tries, freed, calls := 0, 0, 0
	var block func([]frontend.Stmt) (bool, bool)
	block = func(stmts []frontend.Stmt) (bool, bool) {
		returned := false
		for _, stmt := range stmts {
			if returned {
				return false, false
			}
			switch s := stmt.(type) {
			case *frontend.UnsafeStmt:
				valid, exits := block(s.Body)
				if !valid {
					return false, false
				}
				returned = exits
			case *frontend.LetStmt:
				value := s.Value
				if IsMemoryRawFreedConstructorV1(value) {
					freed++
				}
				if attempt, ok := value.(*frontend.TryExpr); ok {
					call, ok := attempt.X.(*frontend.CallExpr)
					if !ok || call.Name != memoryRawAllocateIntrinsic || len(call.Args) != 3 {
						return false, false
					}
					for _, arg := range call.Args {
						if !rawTryPlainExprV1(arg) {
							return false, false
						}
					}
					tries++
				} else if call, ok := value.(*frontend.CallExpr); ok {
					if call.Name != memoryRawAllocatorIntrinsic && call.Name != "core.cap_mem" &&
						call.Name != memoryRawFreeIntrinsic && call.Name != memoryRawBorrowIntrinsic &&
						!IsMemoryRawScalarAccessV1(call.Name) {
						if !IsMemoryRawOwnerCallV3(call, funcs) {
							return false, false
						}
						calls++
					}
					if call.Name == memoryRawFreeIntrinsic {
						if len(call.Args) != 2 {
							return false, false
						}
						if _, local := call.Args[0].(*frontend.IdentExpr); !local {
							return false, false
						}
					}
					if call.Name == memoryRawBorrowIntrinsic || IsMemoryRawScalarAccessV1(call.Name) {
						if len(call.Args) == 0 {
							return false, false
						}
						if _, named := call.Args[0].(*frontend.IdentExpr); !named {
							return false, false
						}
					}
					for _, arg := range call.Args {
						if !rawTryPlainExprV1(arg) {
							return false, false
						}
					}
				} else if !rawTryPlainExprV1(value) {
					return false, false
				}
			case *frontend.DropStmt:
				if _, ok := s.Value.(*frontend.IdentExpr); !ok {
					return false, false
				}
			case *frontend.MatchStmt:
				if _, _, ok := CanonicalRawFreeResultMatchV1(s); !ok {
					return false, false
				}
				for _, arm := range s.Cases {
					valid, exits := block(arm.Body)
					if !valid || !exits {
						return false, false
					}
				}
				returned = true
			case *frontend.ReturnStmt:
				if !rawTryPlainExprV1(s.Value) {
					return false, false
				}
				returned = true
			default:
				return false, false
			}
		}
		return true, returned
	}
	valid, returned := block(fn.Body)
	return valid && returned && (tries > 0 || freed > 0 || entryOwners > 0 || calls > 0)
}

func IsMemoryRawScalarAccessV1(name string) bool {
	switch name {
	case "core.load_i32", "core.store_i32", "core.load_u8", "core.store_u8":
		return true
	default:
		return false
	}
}

// IsMemoryRawFreedConstructorV1 requires the resolved payload-free variant.
func IsMemoryRawFreedConstructorV1(expr frontend.Expr) bool {
	field, ok := expr.(*frontend.FieldAccessExpr)
	return ok && field.EnumType == "raw.FreeResult" && field.EnumOrdinal == 0 && field.Field == "freed"
}

// CanonicalRawFreeResultMatchV1 identifies the resolved, exhaustive two-case
// source shape. It does not prove payload ownership or terminal case bodies.
func CanonicalRawFreeResultMatchV1(stmt *frontend.MatchStmt) (int, int, bool) {
	if stmt == nil || len(stmt.Cases) != 2 {
		return 0, 0, false
	}
	if owner, ok := stmt.Value.(*frontend.IdentExpr); !ok || owner.Name == "" {
		return 0, 0, false
	}
	freed, rejected := -1, -1
	for i, arm := range stmt.Cases {
		if arm.Default || arm.Guard != nil {
			return 0, 0, false
		}
		switch pattern := arm.Pattern.(type) {
		case *frontend.FieldAccessExpr:
			if freed >= 0 || pattern.EnumType != "raw.FreeResult" ||
				pattern.EnumOrdinal != 0 || arm.RequiresPayload || arm.PayloadArity != 0 {
				return 0, 0, false
			}
			freed = i
		case *frontend.EnumCasePatternExpr:
			if rejected >= 0 || pattern.EnumType != "raw.FreeResult" || pattern.EnumOrdinal != 1 ||
				!pattern.HasPayload || len(pattern.Bindings) != 2 || len(pattern.PayloadSlots) != 2 ||
				pattern.PayloadSlots[0] != 5 || pattern.PayloadSlots[1] != 1 ||
				pattern.Bindings[0] == "" || pattern.Bindings[0] == "_" ||
				pattern.Bindings[1] == "" || pattern.Bindings[1] == "_" ||
				pattern.Bindings[0] == pattern.Bindings[1] {
				return 0, 0, false
			}
			rejected = i
		default:
			return 0, 0, false
		}
	}
	return freed, rejected, freed >= 0 && rejected >= 0
}

func rawTryPlainExprV1(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case *frontend.NumberExpr, *frontend.BoolLitExpr, *frontend.IdentExpr:
		return true
	case *frontend.UnaryExpr:
		return rawTryPlainExprV1(e.X)
	case *frontend.BinaryExpr:
		return e.Op != frontend.TokenAmpAmp && e.Op != frontend.TokenPipePipe &&
			rawTryPlainExprV1(e.Left) && rawTryPlainExprV1(e.Right)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if !rawTryPlainExprV1(field.Value) {
				return false
			}
		}
		return true
	case *frontend.FieldAccessExpr:
		return rawTryPlainExprV1(e.Base)
	default:
		return false
	}
}
