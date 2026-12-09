package semantics

import (
	"reflect"
	"strconv"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
)

// checkOwnedStringConcatV12 admits one closed allocation shape. Each input
// is a direct String owner, a String parameter or a String literal, and two
// named inputs are distinct. The expression only reads them and creates a new
// owner, so every release remains independent.
func checkOwnedStringConcatV12(
	expr *frontend.BinaryExpr,
	leftType string,
	rightType string,
	effects *effectContext,
	state *regionState,
) (bool, error) {
	if expr == nil || state == nil || !state.explicitMemoryRuntimeV2 ||
		expr.Op != frontend.TokenPlus || leftType != "str" || rightType != "str" {
		return false, nil
	}
	leftName, leftReadable := ownedStringConcatOperandV15(expr.Left, state)
	rightName, rightReadable := ownedStringConcatOperandV15(expr.Right, state)
	if !leftReadable || !rightReadable || leftName != "" && leftName == rightName {
		return false, nil
	}
	if err := effects.requireAll(expr.At, []string{"alloc", "mem"}); err != nil {
		return true, err
	}
	if state.stringConcatExprsV12 == nil {
		state.stringConcatExprsV12 = make(map[*frontend.BinaryExpr]bool)
	}
	state.stringConcatExprsV12[expr] = true
	return true, nil
}

// ownedStringConcatTempPrefixV15 names the private String locals that hold a
// call result or an inner concatenation of a String `+` chain.
const ownedStringConcatTempPrefixV15 = "__tetra_concat_v15_"

// prepareOwnedStringConcatOperandsV15 names each call operand and each inner
// concatenation of a String `+` tree by a private String let placed just
// before the statement, in evaluation order. The tree root is a String let
// initializer or a return in a String-returning function. Every node of such
// a tree is then a checked two-operand concatenation, and each temporary is
// an ordinary owned local with its own release. Identifier and literal leaves
// stay in place. A tree is left unchanged when a leaf name occurs inside a
// moved call or is captured mutably by a closure, so no read changes order
// against a write. No previously admitted program has such a tree: every
// lane refused a String `+` with a call or nested operand before this pass.
func prepareOwnedStringConcatOperandsV15(world *module.World) {
	if world == nil {
		return
	}
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		pass := &ownedStringConcatSplitV15{}
		for _, fn := range file.Funcs {
			pass.visit(reflect.ValueOf(fn))
		}
		for _, impl := range file.Impls {
			pass.visit(reflect.ValueOf(impl))
		}
		for _, ext := range file.Extensions {
			pass.visit(reflect.ValueOf(ext))
		}
		for _, actor := range file.Actors {
			pass.visit(reflect.ValueOf(actor))
		}
		for _, test := range file.Tests {
			pass.visit(reflect.ValueOf(test))
		}
	}
}

type ownedStringConcatSplitV15 struct {
	seen ownedStringConcatPointerSetV15
	// returnsString is true while the visitor is inside a function whose
	// result is a String.
	returnsString bool
	// scopes holds the functions the visitor is inside, outermost first.
	scopes []ownedStringConcatScopeV15
}

// ownedStringConcatScopeV15 is one function the visitor is inside.
type ownedStringConcatScopeV15 struct {
	// body is the function's statement list as it was when the visitor
	// entered the function.
	body []frontend.Stmt
	// mutableCaptures holds the names a closure in body captures mutably. It
	// is nil until mutableCapturesV15 reads body.
	mutableCaptures map[string]bool
}

var (
	ownedStringConcatStmtListTypeV15 = reflect.TypeOf([]frontend.Stmt(nil))
	ownedStringConcatFuncDeclTypeV15 = reflect.TypeOf(frontend.FuncDecl{})
)

func (s *ownedStringConcatSplitV15) visit(value reflect.Value) {
	switch value.Kind() {
	case reflect.Interface:
		if !value.IsNil() {
			s.visit(value.Elem())
		}
	case reflect.Pointer:
		if value.IsNil() || !s.seen.add(value.Pointer()) {
			return
		}
		s.visit(value.Elem())
	case reflect.Struct:
		if value.Type() == ownedStringConcatFuncDeclTypeV15 {
			s.visitFunc(value)
			return
		}
		s.visitFields(value)
	case reflect.Slice:
		switch value.Type().Elem().Kind() {
		case reflect.Interface, reflect.Pointer, reflect.Struct, reflect.Slice:
		default:
			return
		}
		for i := 0; i < value.Len(); i++ {
			s.visit(value.Index(i))
		}
		if value.Type() == ownedStringConcatStmtListTypeV15 && value.CanSet() {
			value.Set(reflect.ValueOf(s.split(value.Interface().([]frontend.Stmt))))
		}
	}
}

func (s *ownedStringConcatSplitV15) visitFields(value reflect.Value) {
	for _, i := range ownedStringConcatWalkFieldsV15(value.Type()) {
		s.visit(value.Field(i))
	}
}

func (s *ownedStringConcatSplitV15) visitFunc(value reflect.Value) {
	decl, ok := value.Addr().Interface().(*frontend.FuncDecl)
	if !ok || decl == nil {
		return
	}
	savedReturns := s.returnsString
	s.returnsString = ownedStringConcatTypeV15(decl.ReturnType)
	s.scopes = append(s.scopes, ownedStringConcatScopeV15{body: decl.Body})
	s.visitFields(value)
	s.scopes = s.scopes[:len(s.scopes)-1]
	s.returnsString = savedReturns
}

// mutableCapturesV15 returns the names a closure in the current function
// captures mutably: the names its body held when the visitor entered it.
// Outside a function there are none.
//
// Few functions have a String `+` tree to ask about, so a body is read on the
// first question and not on entry. The names are the same either way. Only
// hoistOperands changes the syntax, and it runs only after hoistableTreeV15
// has asked here. Each question reads the body of every function the visitor
// is inside whose body is still unread. So a body is never read after a
// change made since the visitor entered its function.
func (s *ownedStringConcatSplitV15) mutableCapturesV15() map[string]bool {
	if len(s.scopes) == 0 {
		return nil
	}
	for i := range s.scopes {
		scope := &s.scopes[i]
		if scope.mutableCaptures != nil {
			continue
		}
		scope.mutableCaptures = map[string]bool{}
		collectMutableCapturesV15(
			reflect.ValueOf(scope.body), scope.mutableCaptures, &ownedStringConcatPointerSetV15{},
		)
	}
	return s.scopes[len(s.scopes)-1].mutableCaptures
}

func ownedStringConcatTypeV15(ref frontend.TypeRef) bool {
	return ref.Kind == frontend.TypeRefNamed && (ref.Name == "str" || ref.Name == "String") &&
		len(ref.TypeArgs) == 0
}

func collectMutableCapturesV15(
	value reflect.Value, out map[string]bool, seen *ownedStringConcatPointerSetV15,
) {
	switch value.Kind() {
	case reflect.Interface:
		if !value.IsNil() {
			collectMutableCapturesV15(value.Elem(), out, seen)
		}
	case reflect.Pointer:
		if value.IsNil() || !seen.add(value.Pointer()) {
			return
		}
		collectMutableCapturesV15(value.Elem(), out, seen)
	case reflect.Struct:
		// Compare the type first: boxing every struct to test it allocates.
		if value.Type() == ownedStringConcatClosureCaptureTypeV15 {
			if capture := value.Interface().(frontend.ClosureCapture); capture.Mutable {
				out[capture.Name] = true
			}
			return
		}
		for _, i := range ownedStringConcatWalkFieldsV15(value.Type()) {
			collectMutableCapturesV15(value.Field(i), out, seen)
		}
	case reflect.Slice:
		switch value.Type().Elem().Kind() {
		case reflect.Interface, reflect.Pointer, reflect.Struct, reflect.Slice:
		default:
			return
		}
		for i := 0; i < value.Len(); i++ {
			collectMutableCapturesV15(value.Index(i), out, seen)
		}
	}
}

func (s *ownedStringConcatSplitV15) split(body []frontend.Stmt) []frontend.Stmt {
	var out []frontend.Stmt
	for index, raw := range body {
		lets := s.hoist(raw)
		if len(lets) == 0 {
			if out != nil {
				out = append(out, raw)
			}
			continue
		}
		if out == nil {
			out = append(make([]frontend.Stmt, 0, len(body)+len(lets)), body[:index]...)
		}
		out = append(out, lets...)
		out = append(out, raw)
	}
	if out == nil {
		return body
	}
	return out
}

// hoist rewrites the String `+` tree of stmt in place and returns the lets
// that must run before it.
func (s *ownedStringConcatSplitV15) hoist(stmt frontend.Stmt) []frontend.Stmt {
	var root *frontend.BinaryExpr
	switch typed := stmt.(type) {
	case *frontend.LetStmt:
		if typed.Const || !ownedStringConcatTypeV15(typed.Type) {
			return nil
		}
		root, _ = typed.Value.(*frontend.BinaryExpr)
	case *frontend.ReturnStmt:
		if !s.returnsString {
			return nil
		}
		root, _ = typed.Value.(*frontend.BinaryExpr)
	}
	if root == nil || root.Op != frontend.TokenPlus || !s.hoistableTreeV15(root) {
		return nil
	}
	var lets []frontend.Stmt
	s.hoistOperands(root, &lets)
	return lets
}

// hoistableTreeV15 reports whether the tree has an operand to name and no
// leaf whose read could move past a write. A leaf named twice stays refused,
// as the checked two-operand form refuses the same owner on both sides.
func (s *ownedStringConcatSplitV15) hoistableTreeV15(root *frontend.BinaryExpr) bool {
	leaves := map[string]bool{}
	var calls []*frontend.CallExpr
	var walk func(frontend.Expr, bool)
	nested, repeated := false, false
	walk = func(expr frontend.Expr, top bool) {
		switch typed := expr.(type) {
		case *frontend.BinaryExpr:
			if typed.Op == frontend.TokenPlus {
				if !top {
					nested = true
				}
				walk(typed.Left, false)
				walk(typed.Right, false)
			}
		case *frontend.IdentExpr:
			if leaves[typed.Name] {
				repeated = true
			}
			leaves[typed.Name] = true
		case *frontend.CallExpr:
			calls = append(calls, typed)
		}
	}
	walk(root, true)
	if len(calls) == 0 && !nested || repeated {
		return false
	}
	mutableCaptures := s.mutableCapturesV15()
	for name := range leaves {
		if mutableCaptures[name] {
			return false
		}
	}
	for _, call := range calls {
		if ownedStringConcatMentionsAnyV15(
			reflect.ValueOf(call), leaves, &ownedStringConcatPointerSetV15{},
		) {
			return false
		}
	}
	return true
}

func ownedStringConcatMentionsAnyV15(
	value reflect.Value, names map[string]bool, seen *ownedStringConcatPointerSetV15,
) bool {
	switch value.Kind() {
	case reflect.Interface:
		return !value.IsNil() && ownedStringConcatMentionsAnyV15(value.Elem(), names, seen)
	case reflect.Pointer:
		if value.IsNil() || !seen.add(value.Pointer()) {
			return false
		}
		return ownedStringConcatMentionsAnyV15(value.Elem(), names, seen)
	case reflect.Struct:
		// Compare the type first: boxing every struct to test it allocates.
		switch value.Type() {
		case ownedStringConcatIdentExprTypeV15:
			return names[value.Interface().(frontend.IdentExpr).Name]
		case ownedStringConcatClosureCaptureTypeV15:
			return names[value.Interface().(frontend.ClosureCapture).Name]
		}
		for _, i := range ownedStringConcatWalkFieldsV15(value.Type()) {
			if ownedStringConcatMentionsAnyV15(value.Field(i), names, seen) {
				return true
			}
		}
	case reflect.Slice:
		switch value.Type().Elem().Kind() {
		case reflect.Interface, reflect.Pointer, reflect.Struct, reflect.Slice:
		default:
			return false
		}
		for i := 0; i < value.Len(); i++ {
			if ownedStringConcatMentionsAnyV15(value.Index(i), names, seen) {
				return true
			}
		}
	}
	return false
}

// hoistOperands names the call and inner concatenation operands of node in
// evaluation order: the whole left operand first, then the right one.
func (s *ownedStringConcatSplitV15) hoistOperands(
	node *frontend.BinaryExpr, lets *[]frontend.Stmt,
) {
	node.Left = s.hoistOperand(node.Left, lets)
	node.Right = s.hoistOperand(node.Right, lets)
}

func (s *ownedStringConcatSplitV15) hoistOperand(
	expr frontend.Expr, lets *[]frontend.Stmt,
) frontend.Expr {
	switch typed := expr.(type) {
	case *frontend.BinaryExpr:
		if typed.Op != frontend.TokenPlus {
			return expr
		}
		s.hoistOperands(typed, lets)
	case *frontend.CallExpr:
	default:
		return expr
	}
	at := expr.Pos()
	name := ownedStringConcatTempPrefixV15 + strconv.Itoa(at.Line) + "_" + strconv.Itoa(at.Col)
	// Release plans are keyed by source position: the temporary takes its
	// value's position, so its birth keeps the operand's authority site.
	*lets = append(*lets, &frontend.LetStmt{
		At:    at,
		Name:  name,
		Type:  frontend.TypeRef{At: at, Kind: frontend.TypeRefNamed, Name: "str"},
		Value: expr,
	})
	return &frontend.IdentExpr{At: at, Name: name}
}

// ownedStringConcatOperandV15 reports whether expr is an input the checked
// concatenation may read, and the local it names. A String owner local is
// the V12 form. A borrowed String parameter and a String literal stay valid
// for the caller's whole call and are only read. A consume parameter counts
// only while it still owns its value, and an inout parameter is refused.
func ownedStringConcatOperandV15(expr frontend.Expr, state *regionState) (string, bool) {
	switch typed := expr.(type) {
	case *frontend.StringLitExpr:
		return "", true
	case *frontend.IdentExpr:
		if state.ownedAllocationSlices[typed.Name] {
			return typed.Name, true
		}
		for index, name := range state.paramNames {
			if name != typed.Name || index >= len(state.paramOwnership) {
				continue
			}
			switch semanticNormalizeOwnership(state.paramOwnership[index]) {
			case "", "borrow":
				return typed.Name, true
			}
			return "", false
		}
	}
	return "", false
}

// rejectUnboundBinaryOperandsV15 scans both operands of a binary expression for
// an owned allocation or String rvalue that has no ownership target.
func rejectUnboundBinaryOperandsV15(
	e *frontend.BinaryExpr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	for _, operand := range []frontend.Expr{e.Left, e.Right} {
		if err := rejectUnboundOwnedAllocationSliceRvalue(
			operand, funcs, module, imports, state,
		); err != nil {
			return err
		}
	}
	return nil
}

// OwnedStringProvenFreshReturnV16 reports whether a String result of sig is a
// fresh owner that no non-consuming argument can still hold. A local function
// keeps its String return descriptor only when the checker proved every return
// an owned String birth: a copy, a checked concatenation, or an owned local. A
// borrowed or by-value String parameter is never that authority, so the
// result cannot alias the caller's arguments.
func OwnedStringProvenFreshReturnV16(sig FuncSig, leaf OwnedAllocationLeafV1) bool {
	return leaf.Path == "" && leaf.TypeName == "str" && sig.ReturnType == "str" &&
		sig.ReleaseContractLocal && !sig.Generic && !sig.Async &&
		semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
		sig.ReturnReleaseDescriptor != nil
}
