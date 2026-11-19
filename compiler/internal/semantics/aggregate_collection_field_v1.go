package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// The canonical memory lane gives a collection that sits in a struct field or
// an enum payload no release binding of its own. The local that supplied the
// collection keeps the only release authority, and the aggregate reads the
// collection through that binding. These rules keep the aggregate the only
// name of the collection, and keep it inside the frame that owns the binding.
// They apply only when the build explicitly selected the V2 memory runtime
// (aggregateCollectionRulesV1); the default lane's auto route keeps its
// behavior.
const (
	aggregateCollectionSourceDiagnosticV1 = "collection field must be initialized " +
		"from a named local collection"
	aggregateCollectionBoundaryDiagnosticV1 = "aggregate with a collection field " +
		"cannot be returned, thrown or consumed"
	borrowedCollectionReturnDiagnosticV1 = "borrowed return of a collection " +
		"must borrow from a parameter"
	aggregateCollectionScopeDiagnosticV1 = "value holding a collection cannot " +
		"outlive the local that owns the collection"
	aggregateOptionalCollectionDiagnosticV1 = "optional collection field requires " +
		"a guarded collection release binding"
)

// aggregateCollectionRulesV1 reports whether the aggregate collection rules
// apply: the canonical release lane of an explicit V2 memory runtime build.
func aggregateCollectionRulesV1(state *regionState) bool {
	return state != nil && state.canonicalAggregateReleaseV1 &&
		state.explicitMemoryRuntimeV2
}

// consumeAggregateCollectionSourceV1 retires the local that an aggregate
// field or payload of typeName takes. The aggregate becomes the only name of
// the collection, so a later use of the local is a use after consume instead
// of a read through a binding that a take or drop already released. A borrowed
// or inout parameter is not owned by this frame and stays available; the
// aggregate only aliases it and cannot leave the frame.
//
// A collection field built from a call result has no owning local at all, so
// nothing could ever release it. core.collection_new is admitted only in a
// direct field of the struct literal that declares a local, where the field
// path itself owns the collection (aggregate_collection_birth_v1.go). An
// optional collection field is refused until it has a guarded collection
// release binding; 'none' carries no collection.
func consumeAggregateCollectionSourceV1(
	value frontend.Expr,
	typeName string,
	slot string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	state *regionState,
) error {
	if !aggregateCollectionRulesV1(state) || value == nil {
		return nil
	}
	if optionalCollectionTypeV1(typeName, types) {
		if _, none := value.(*frontend.NoneLitExpr); !none {
			return ownershipDiagnosticf(value.Pos(), "%s (%s)",
				aggregateOptionalCollectionDiagnosticV1, slot)
		}
	}
	direct := ownedCollectionTypeV1(typeName, types) ||
		optionalCollectionTypeV1(typeName, types)
	if !direct {
		if _, _, held := aggregateCollectionLeafV1(typeName, types, map[string]bool{}); !held {
			return nil
		}
	}
	if path, ok := resourcePathForExpr(value); ok && path != "" {
		root := aggregatePathRootV1(value)
		if _, local := locals[root]; !local || !aggregateSourceRootOwnedV1(root, state) {
			return nil
		}
		// The move takes the whole source, so no part of it may be gone.
		if err := state.checkNoConsumedDescendants(path, value.Pos()); err != nil {
			return err
		}
		// An optional field wraps its source, so the source is marked with
		// its own type: the whole local, not the optional's element.
		sourceType := typeName
		if id, ok := value.(*frontend.IdentExpr); ok && locals[id.Name].TypeName != "" {
			sourceType = locals[id.Name].TypeName
		}
		if !markConsumedResourceExpr(value, sourceType, locals, types, state) {
			return nil
		}
		if state.aggregateRetiredSourcesV1 == nil {
			state.aggregateRetiredSourcesV1 = map[frontend.Expr]bool{}
		}
		state.aggregateRetiredSourcesV1[value] = true
		return nil
	}
	if !direct {
		// A nested literal or constructor retires its own sources.
		return nil
	}
	if call, ok := value.(*frontend.CallExpr); ok && collectionNewBuiltinV1(call.Name) {
		if admittedAggregateCollectionBirthV1(call, typeName, types, state) {
			return nil
		}
		return ownershipDiagnosticf(
			value.Pos(),
			"%s (%s)",
			aggregateCollectionBirthDiagnosticV1,
			slot,
		)
	}
	if _, none := value.(*frontend.NoneLitExpr); none {
		return nil
	}
	return ownershipDiagnosticf(
		value.Pos(),
		"%s (%s)",
		aggregateCollectionSourceDiagnosticV1,
		slot,
	)
}

// aggregateSourceRootOwnedV1 reports whether this frame owns root: a local, or
// a parameter passed with consume.
func aggregateSourceRootOwnedV1(root string, state *regionState) bool {
	for _, param := range state.inoutReleaseParams {
		if param.Name == root {
			return param.Ownership == "consume"
		}
	}
	return true
}

// consumeOptionalCollectionLocalSourceV1 retires an owned collection wrapped
// by a local optional. The frame keeps the source's release binding; only the
// optional may name its storage after this move. This does not admit a
// collection inside an optional aggregate field.
func consumeOptionalCollectionLocalSourceV1(
	value frontend.Expr,
	typeName string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	state *regionState,
) error {
	if !aggregateCollectionRulesV1(state) || !optionalCollectionTypeV1(typeName, types) {
		return nil
	}
	if _, named := resourcePathForExpr(value); !named {
		return nil
	}
	return consumeAggregateCollectionSourceV1(
		value, types[typeName].ElemType, "local optional collection", locals, types, state,
	)
}

// rejectAggregateCollectionConsumerV1 is the shared frame-boundary rule for
// builtin payloads and consume call arguments. send_typed's successor must
// keep this rule until aggregate collection release authority can travel
// with the payload. Structs, enums, optionals and fixed arrays are checked
// recursively, including a collection directly in an enum payload.
func rejectAggregateCollectionConsumerV1(
	value frontend.Expr,
	typeName string,
	consumer string,
	types map[string]*TypeInfo,
	module string,
	state *regionState,
) error {
	if value == nil || !aggregateCollectionRulesV1(state) {
		return nil
	}
	return refuseAggregateCollectionCrossingV1(
		frontend.TypeRef{At: value.Pos()}, value.Pos(), consumer, typeName, types, module,
	)
}

// validateAggregateCollectionBoundaryV1 refuses a signature that moves an
// aggregate holding a collection across the frame boundary: a return that is
// not a borrow, a thrown type, or a consume parameter. The collection would
// leave the frame whose local holds its release authority, so the callee or
// caller would read it after that frame released it, or nothing would release
// it at all.
func validateAggregateCollectionBoundaryV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	types map[string]*TypeInfo,
	module string,
	state *regionState,
	deferReturnProof bool,
) error {
	if fn == nil || !aggregateCollectionRulesV1(state) {
		return nil
	}
	if sig.ReturnOwnership != "borrow" && !deferReturnProof {
		if err := refuseAggregateCollectionCrossingV1(
			fn.ReturnType, fn.Pos, "return", sig.ReturnType, types, module,
		); err != nil {
			return err
		}
	}
	if sig.ThrowsType != "" {
		if err := refuseAggregateCollectionCrossingV1(
			fn.Throws, fn.Pos, "throw", sig.ThrowsType, types, module,
		); err != nil {
			return err
		}
	}
	for i, typeName := range sig.ParamTypes {
		if i >= len(sig.ParamOwnership) || sig.ParamOwnership[i] != "consume" {
			continue
		}
		name := ""
		if i < len(sig.ParamNames) {
			name = sig.ParamNames[i]
		}
		ref := frontend.TypeRef{At: fn.Pos}
		for _, param := range fn.Params {
			if param.Name == name {
				ref = param.Type
				ref.At = param.At
				break
			}
		}
		role := fmt.Sprintf("consume parameter '%s'", name)
		if err := refuseAggregateCollectionCrossingV1(
			ref, fn.Pos, role, typeName, types, module,
		); err != nil {
			return err
		}
	}
	return nil
}

// refuseAggregateCollectionCrossingV1 refuses typeName when it holds a
// collection through an aggregate or an optional wrapper. ref is the type as
// the signature spells it, so a generic instance is named in source form
// rather than by its mangled instance name.
func refuseAggregateCollectionCrossingV1(
	ref frontend.TypeRef,
	fallback frontend.Position,
	role string,
	typeName string,
	types map[string]*TypeInfo,
	module string,
) error {
	if typeName == "" || ownedCollectionTypeV1(typeName, types) {
		return nil
	}
	path, collection, held := aggregateCollectionLeafV1(typeName, types, map[string]bool{})
	if !held && optionalCollectionTypeV1(typeName, types) {
		path, collection, held = "?", types[typeName].ElemType, true
	}
	if !held {
		return nil
	}
	pos := ref.At
	if pos.Line == 0 {
		pos = fallback
	}
	return ownershipDiagnosticf(
		pos,
		"%s (%s type '%s' holds '%s' at '%s')",
		aggregateCollectionBoundaryDiagnosticV1,
		role,
		aggregateTypeDisplayV1(typeName, types, module),
		collection,
		path,
	)
}

// aggregateTypeDisplayV1 names a generic struct instance in source form, so
// Box__T__5b__5d__5b__5d_u8 reads Box<[][]u8>. It decodes the instance name
// only when every argument decodes to a type the program knows; any other
// name is shown as checked.
func aggregateTypeDisplayV1(typeName string, types map[string]*TypeInfo, module string) string {
	base, rest, found := strings.Cut(typeName, "__")
	if !found || base == "" {
		return displayTypeName(typeName, module)
	}
	args, ok := decodeGenericInstanceArgsV1(rest, types, module)
	if !ok {
		return displayTypeName(typeName, module)
	}
	return displayTypeName(base, module) + "<" + strings.Join(args, ",") + ">"
}

// decodeGenericInstanceArgsV1 decodes the "P_<arg>(__P_<arg>)*" tail of a
// generic instance name. An argument may itself contain "__", so each split
// is tried and kept only when every argument is a known type.
func decodeGenericInstanceArgsV1(
	rest string,
	types map[string]*TypeInfo,
	module string,
) ([]string, bool) {
	under := strings.IndexByte(rest, '_')
	if under <= 0 {
		return nil, false
	}
	for _, r := range rest[:under] {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return nil, false
		}
	}
	body := rest[under+1:]
	for end := len(body); end > 0; end-- {
		tail := ""
		if end < len(body) {
			if !strings.HasPrefix(body[end:], "__") {
				continue
			}
			tail = body[end+2:]
		}
		arg, err := unsanitizeGenericType(body[:end])
		if err != nil {
			continue
		}
		if _, builtin := canonicalBuiltinType(arg); !builtin && types[arg] == nil {
			continue
		}
		args := []string{aggregateTypeDisplayV1(arg, types, module)}
		if tail == "" {
			return args, true
		}
		if more, ok := decodeGenericInstanceArgsV1(tail, types, module); ok {
			return append(args, more...), true
		}
	}
	return nil, false
}

// rejectBorrowedCollectionReturnV1 refuses a '-> borrow' return whose value
// holds a collection, directly or through an aggregate, unless the value
// names only caller storage. A value that does not borrow from a parameter
// can only hold a collection that a local of this frame owns, and the frame
// releases that local at its exit, so the caller would read released
// storage. borrowed is the borrowed-owner proof of the returned expression; a
// path rooted at a borrow or inout parameter names caller storage even where
// that proof does not reach a field. The proof of a local only covers its
// binding: a later field write can replace the borrowed collection with one
// this frame owns, so a value that names such a local is refused as well.
func rejectBorrowedCollectionReturnV1(
	value frontend.Expr,
	borrowed bool,
	returnType string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	module string,
	state *regionState,
	pos frontend.Position,
) error {
	if !aggregateCollectionRulesV1(state) {
		return nil
	}
	collection := carriedCollectionV1(returnType, types)
	if collection == "" {
		return nil
	}
	reason := "the returned value is owned by this frame"
	if local := borrowedReturnFrameLocalV1(value, locals, types, state); local != "" {
		reason = fmt.Sprintf("'%s' is a local of this frame", local)
	} else if borrowed || lendingParamPathV1(value, state) {
		return nil
	}
	return lifetimeDiagnosticf(
		pos,
		"%s (return type '%s' holds '%s'; %s)",
		borrowedCollectionReturnDiagnosticV1,
		aggregateTypeDisplayV1(returnType, types, module),
		collection,
		reason,
	)
}

// carriedCollectionV1 returns the collection that typeName is or holds
// through an optional, a struct field, an enum payload or a fixed array.
func carriedCollectionV1(typeName string, types map[string]*TypeInfo) string {
	if ownedCollectionTypeV1(typeName, types) {
		return typeName
	}
	if optionalCollectionTypeV1(typeName, types) {
		return types[typeName].ElemType
	}
	if _, leaf, held := aggregateCollectionLeafV1(typeName, types, map[string]bool{}); held {
		return leaf
	}
	return ""
}

// lendingParamPathV1 reports whether value is a path rooted at a borrow or
// inout parameter of this frame.
func lendingParamPathV1(value frontend.Expr, state *regionState) bool {
	root := aggregatePathRootV1(value)
	if root == "" {
		return false
	}
	for _, param := range state.inoutReleaseParams {
		if param.Name == root {
			return param.Ownership == "borrow" || param.Ownership == "inout"
		}
	}
	return false
}

// borrowedReturnFrameLocalV1 returns the root of a path in value, directly,
// as a call argument or as a literal field, that names a local or owned
// parameter of this frame whose type may hold a collection.
func borrowedReturnFrameLocalV1(
	value frontend.Expr,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	state *regionState,
) string {
	switch e := value.(type) {
	case *frontend.CallExpr:
		for _, arg := range e.Args {
			if local := borrowedReturnFrameLocalV1(arg, locals, types, state); local != "" {
				return local
			}
		}
		return ""
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if local := borrowedReturnFrameLocalV1(field.Value, locals, types, state); local != "" {
				return local
			}
		}
		return ""
	}
	if lendingParamPathV1(value, state) {
		return ""
	}
	root := aggregatePathRootV1(value)
	if root == "" {
		return ""
	}
	if local, ok := locals[root]; ok && carriedCollectionV1(local.TypeName, types) != "" {
		return root
	}
	return ""
}

// aggregatePathRootV1 returns the root binding of a resource path, or "".
func aggregatePathRootV1(value frontend.Expr) string {
	path, ok := resourcePathForExpr(value)
	if !ok || path == "" {
		return ""
	}
	root, _, _, split := splitFieldPath(value)
	if !split || root == "" {
		root = path
	}
	return root
}

// optionalCollectionTypeV1 reports whether typeName is an optional of a
// checked canonical collection.
func optionalCollectionTypeV1(typeName string, types map[string]*TypeInfo) bool {
	info := types[typeName]
	return info != nil && info.Kind == TypeOptional &&
		ownedCollectionTypeV1(info.ElemType, types)
}

// ownedCollectionTypeV1 reports whether typeName is a checked canonical
// collection: a slice other than a flat owned allocation slice.
func ownedCollectionTypeV1(typeName string, types map[string]*TypeInfo) bool {
	if !canonicalOwnedCollectionTypeV1(typeName, true) {
		return false
	}
	info := types[typeName]
	return info != nil && info.Kind == TypeSlice
}

// aggregateCollectionLeafV1 finds a collection reached through at least one
// struct field or enum payload of typeName, looking through optionals and
// fixed arrays. It returns the field path and the collection type.
func aggregateCollectionLeafV1(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) (string, string, bool) {
	info := types[typeName]
	if info == nil || visiting[typeName] {
		return "", "", false
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)
	switch info.Kind {
	case TypeStruct:
		for _, field := range info.Fields {
			if path, collection, ok := aggregateCollectionSlotV1(
				field.Name, field.TypeName, types, visiting,
			); ok {
				return path, collection, true
			}
		}
	case TypeEnum:
		for _, c := range info.EnumCases {
			for i, payload := range c.PayloadTypes {
				if i < len(c.PayloadFunctionTypes) && c.PayloadFunctionTypes[i] {
					continue
				}
				slot := fmt.Sprintf("%s.%d", c.Name, i)
				if path, collection, ok := aggregateCollectionSlotV1(
					slot, payload, types, visiting,
				); ok {
					return path, collection, true
				}
			}
		}
	case TypeOptional:
		return aggregateCollectionLeafV1(info.ElemType, types, visiting)
	case TypeArray:
		if ownedCollectionTypeV1(info.ElemType, types) {
			return "[]", info.ElemType, true
		}
		return aggregateCollectionLeafV1(info.ElemType, types, visiting)
	}
	return "", "", false
}

func aggregateCollectionSlotV1(
	slot string,
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) (string, string, bool) {
	if ownedCollectionTypeV1(typeName, types) {
		return slot, typeName, true
	}
	if optionalCollectionTypeV1(typeName, types) {
		return slot, types[typeName].ElemType, true
	}
	path, collection, ok := aggregateCollectionLeafV1(typeName, types, visiting)
	if !ok {
		return "", "", false
	}
	return slot + "." + path, collection, true
}

// rejectAggregateCollectionScopeEscapeV1 refuses an assignment that stores a
// value holding a collection in a binding that outlives a local the value
// names. An aggregate gives the collection no release binding of its own: the
// local that supplied it keeps the release authority and releases it at the
// end of its scope. A target declared in an outer scope, or one that outlives
// the frame (an inout parameter, a global or an actor field), would read the
// collection after that release. Enum payload constructors reach the lowering
// as calls the release verifier cannot see through, so the check is made here
// for every carrier.
//
// A plain move of one owned collection local into a collection target stays
// with the release lowering, which transfers or refuses it.
func rejectAggregateCollectionScopeEscapeV1(
	target assignTargetInfo,
	targetType string,
	value frontend.Expr,
	locals map[string]LocalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	pos frontend.Position,
) error {
	if !aggregateCollectionRulesV1(state) || value == nil || target.Name == "" {
		return nil
	}
	if carriedCollectionV1(targetType, types) == "" {
		return nil
	}
	if collectionEnumScopeTransferV8(target, targetType, value, locals, types, state) {
		return nil
	}
	if heapEnumFrameScopeTransferV12(target, targetType, value, locals, types, state) {
		return nil
	}
	directTarget := ownedCollectionTypeV1(targetType, types)
	frameExit := ""
	switch {
	case target.Global:
		frameExit = "a global"
	case target.ActorField:
		frameExit = "an actor field"
	case scopeEscapeParamOwnershipV1(target.Name, state) == "inout":
		frameExit = "an inout parameter"
	}
	targetScope, targetKnown := visibleLocalScopeV1(target.Name, state)
	mentions := collectionMentionsV1(value, locals, funcs, types, module, imports, nil)
	for _, root := range mentions {
		if root == target.Name {
			continue
		}
		if directTarget && ownedCollectionTypeV1(locals[root].TypeName, types) {
			continue
		}
		if frameExit != "" {
			return lifetimeDiagnosticf(
				pos,
				"%s ('%s' is %s that outlives this frame and cannot hold the "+
					"collection of '%s')",
				aggregateCollectionScopeDiagnosticV1,
				target.Name,
				frameExit,
				root,
			)
		}
		if scopeEscapeParamOwnershipV1(root, state) != "" {
			// A parameter outlives every scope of this frame.
			continue
		}
		rootScope, rootKnown := visibleLocalScopeV1(root, state)
		if targetKnown && rootKnown && state.isScopeWithin(targetScope, rootScope) {
			continue
		}
		return lifetimeDiagnosticf(
			pos,
			"%s ('%s' outlives '%s', which is released at the end of its inner scope)",
			aggregateCollectionScopeDiagnosticV1,
			target.Name,
			root,
		)
	}
	return nil
}

// scopeEscapeParamOwnershipV1 returns the ownership of the parameter name of
// this frame ("borrow" when it is unannotated), or "" for a local.
func scopeEscapeParamOwnershipV1(name string, state *regionState) string {
	for _, param := range state.inoutReleaseParams {
		if param.Name == name {
			if param.Ownership == "" {
				return "borrow"
			}
			return param.Ownership
		}
	}
	return ""
}

// visibleLocalScopeV1 returns the scope that declares the visible binding of
// name: the innermost active scope among its declarations when the name is
// shadowed. A function-level local or a parameter has regionNone.
func visibleLocalScopeV1(name string, state *regionState) (int, bool) {
	ids := state.localScopeSets[name]
	if len(ids) == 0 {
		id := localScopeID(name, state)
		return id, id == regionNone || state.isScopeActive(id)
	}
	best, bestIndex := regionNone, -1
	for id := range ids {
		if index, ok := state.scopeIndex(id); ok && index > bestIndex {
			best, bestIndex = id, index
		}
	}
	return best, bestIndex >= 0
}

// collectionMentionsV1 appends the roots of the local paths in value whose
// type holds a collection and whose storage the value can carry. A call
// returning by value hands out a fresh owner or nothing that holds a
// collection, so its arguments are not followed; a constructor, a borrowed
// return and a call that does not resolve are.
func collectionMentionsV1(
	value frontend.Expr,
	locals map[string]LocalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	out []string,
) []string {
	if value == nil {
		return out
	}
	if root, typeName, ok := collectionMentionPathV1(value, locals, types); ok {
		if carriedCollectionV1(typeName, types) != "" {
			out = append(out, root)
		}
		return out
	}
	walk := func(expr frontend.Expr) {
		out = collectionMentionsV1(expr, locals, funcs, types, module, imports, out)
	}
	switch e := value.(type) {
	case *frontend.CallExpr:
		if e.ResolvedType != "" {
			if carriedCollectionV1(e.ResolvedType, types) == "" {
				return out
			}
		} else if sig, err := resolveCallSigForInference(e, funcs, module, imports); err == nil &&
			(sig.ReturnOwnership != "borrow" || carriedCollectionV1(sig.ReturnType, types) == "") {
			return out
		}
		if dot := strings.IndexByte(e.Name, '.'); dot > 0 {
			receiver := e.Name[:dot]
			if info, ok := locals[receiver]; ok && carriedCollectionV1(info.TypeName, types) != "" {
				out = append(out, receiver)
			}
		}
		for _, arg := range e.Args {
			walk(arg)
		}
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			walk(field.Value)
		}
	case *frontend.MatchExpr:
		walk(e.Value)
		for _, c := range e.Cases {
			walk(c.Value)
		}
	case *frontend.CatchExpr:
		walk(e.Call)
		for _, c := range e.Cases {
			walk(c.Value)
		}
	case *frontend.UnaryExpr:
		walk(e.X)
	case *frontend.BinaryExpr:
		walk(e.Left)
		walk(e.Right)
	case *frontend.TryExpr:
		walk(e.X)
	case *frontend.AwaitExpr:
		walk(e.X)
	case *frontend.FieldAccessExpr:
		walk(e.Base)
	case *frontend.IndexExpr:
		walk(e.Base)
	}
	return out
}

// collectionMentionPathV1 resolves a path rooted at a local to its root and
// the type of the whole path. A step it cannot type keeps the type of the
// step before it, which holds at least as much.
func collectionMentionPathV1(
	value frontend.Expr,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
) (string, string, bool) {
	switch e := value.(type) {
	case *frontend.IdentExpr:
		info, ok := locals[e.Name]
		return e.Name, info.TypeName, ok
	case *frontend.FieldAccessExpr:
		root, typeName, ok := collectionMentionPathV1(e.Base, locals, types)
		if !ok {
			return "", "", false
		}
		info := types[typeName]
		if info == nil {
			return root, typeName, true
		}
		if field, found := info.FieldMap[e.Field]; found && info.Kind == TypeStruct {
			return root, field.TypeName, true
		}
		for _, field := range info.Fields {
			if field.Name == e.Field && info.Kind == TypeStruct {
				return root, field.TypeName, true
			}
		}
		if e.Field == "len" &&
			(info.Kind == TypeSlice || info.Kind == TypeArray || info.Kind == TypeStr) {
			return root, "i32", true
		}
		return root, typeName, true
	case *frontend.IndexExpr:
		root, typeName, ok := collectionMentionPathV1(e.Base, locals, types)
		if !ok {
			return "", "", false
		}
		if info := types[typeName]; info != nil &&
			(info.Kind == TypeSlice || info.Kind == TypeArray) {
			return root, info.ElemType, true
		}
		return root, typeName, true
	}
	return "", "", false
}
