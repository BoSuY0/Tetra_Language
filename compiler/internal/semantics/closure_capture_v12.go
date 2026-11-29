package semantics

import (
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// closureCaptureLayoutV12 admits one closed record layout. Every field must be
// either plain closure data or another admitted record, and the record must own
// at least one release-bearing value. Function, optional, sum, and recursive
// fields retain their predecessor refusals.
func (c *closureContextV7) closureCaptureLayoutV12(
	ref frontend.TypeRef, active map[string]bool,
) (bool, bool) {
	name, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
	if err != nil || active[name] {
		return false, false
	}
	fields, found := c.program.erased.fields[name]
	if !found || len(fields) == 0 {
		return false, false
	}
	active[name] = true
	defer delete(active, name)
	resource := false
	for _, field := range fields {
		if field.Kind == frontend.TypeRefFunction || field.Kind == frontend.TypeRefOptional ||
			field.Kind == frontend.TypeRefArray {
			return false, false
		}
		if closureCaptureDataTypeV7(field) {
			resource = resource || closureResourceTypeV7(field)
			continue
		}
		if field.Kind == frontend.TypeRefNamed && field.Name == "island" {
			resource = true
			continue
		}
		nestedResource, supported := c.closureCaptureLayoutV12(field, active)
		if !supported {
			return false, false
		}
		resource = resource || nestedResource
	}
	return resource, resource
}

func (c *closureContextV7) closureAggregateCaptureV12(ref frontend.TypeRef) bool {
	resource, supported := c.closureCaptureLayoutV12(ref, map[string]bool{})
	return resource && supported
}

func (c *closureContextV7) closureManagedCaptureV12(ref frontend.TypeRef) bool {
	return closureResourceTypeV7(ref) || ref.Kind == frontend.TypeRefNamed && ref.Name == "island" ||
		c.closureAggregateCaptureV12(ref)
}

func (c *closureContextV7) closureCaptureContainsIslandV12(
	ref frontend.TypeRef, active map[string]bool,
) bool {
	if ref.Kind == frontend.TypeRefNamed && ref.Name == "island" {
		return true
	}
	name, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
	if err != nil || active[name] {
		return false
	}
	fields, found := c.program.erased.fields[name]
	if !found {
		return false
	}
	active[name] = true
	defer delete(active, name)
	for _, field := range fields {
		if c.closureCaptureContainsIslandV12(field, active) {
			return true
		}
	}
	return false
}

func (c *closureContextV7) closureEnvironmentContainsIslandV12(
	env *closureEnvironmentV7,
) bool {
	if env == nil {
		return false
	}
	if env.islandCapture {
		return true
	}
	for _, capture := range env.captures {
		if c.closureCaptureContainsIslandV12(capture.Type, map[string]bool{}) {
			return true
		}
	}
	return false
}

func (c *closureContextV7) closureOwnedSourceV12(
	expr frontend.Expr, ref frontend.TypeRef,
) (bool, bool) {
	if ref.Kind == frontend.TypeRefNamed && ref.Name == "island" {
		call, ok := expr.(*frontend.CallExpr)
		return ok && call.Name == "core.island_new", true
	}
	if !c.closureAggregateCaptureV12(ref) {
		return false, false
	}
	literal, ok := expr.(*frontend.StructLitExpr)
	if !ok {
		return false, true
	}
	want, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
	if err != nil {
		return false, true
	}
	got, err := resolveTypeName(&literal.Type, c.file.Module, closureImportsV7(c.file))
	if err != nil || got != want {
		return false, true
	}
	fields := c.program.erased.fields[want]
	seen := make(map[string]bool, len(literal.Fields))
	for _, init := range literal.Fields {
		field, found := fields[init.Name]
		if !found || seen[init.Name] {
			return false, true
		}
		seen[init.Name] = true
		if closureResourceTypeV7(field) ||
			field.Kind == frontend.TypeRefNamed && field.Name == "island" ||
			c.closureAggregateCaptureV12(field) {
			if !c.ownedSource(init.Value, field) {
				return false, true
			}
		}
	}
	return len(seen) == len(fields), true
}

// A direct immutable alias is a resource view. It shares the source generation
// and cannot outlive, replace, or consume that source while a closure borrows it.
func (c *closureContextV7) closureDirectResourceViewV12(
	expr frontend.Expr, ref frontend.TypeRef, mutable bool,
) (bool, []*closureSourceV7, bool) {
	if mutable || !closureResourceTypeV7(ref) {
		return false, nil, false
	}
	id, ok := expr.(*frontend.IdentExpr)
	if !ok {
		return false, nil, false
	}
	source, found := c.locals[id.Name]
	if !found || !closureResourceTypeV7(source.typ) || source.source == nil ||
		(!source.owned && !source.borrowed) {
		return false, nil, true
	}
	want, wantErr := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
	got, gotErr := resolveTypeName(&source.typ, c.file.Module, closureImportsV7(c.file))
	if wantErr != nil || gotErr != nil || want != got {
		return false, nil, true
	}
	return true, append([]*closureSourceV7(nil), source.roots...), true
}

func (c *closureContextV7) closureIslandViewSourceV12(
	expr frontend.Expr,
) (bool, []*closureSourceV7) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) == 0 || !strings.HasPrefix(call.Name, "core.island_make_") {
		return false, nil
	}
	id, ok := call.Args[0].(*frontend.IdentExpr)
	if !ok {
		return false, nil
	}
	owner, found := c.locals[id.Name]
	if !found || owner.typ.Kind != frontend.TypeRefNamed || owner.typ.Name != "island" ||
		owner.source == nil {
		return false, nil
	}
	return true, append([]*closureSourceV7(nil), owner.roots...)
}

func (c *closureContextV7) closureGroupAnyV12(
	ref frontend.TypeRef,
) *closureErasedGroupV8 {
	if c.program.erased == nil || ref.Kind != frontend.TypeRefFunction {
		return nil
	}
	key, err := c.erasedKeyV8(ref)
	if err != nil {
		return nil
	}
	return c.program.erased.groups[key]
}

func (c *closureContextV7) blockNestedClosureGroupsV12(
	closure *frontend.ClosureExpr, group *closureErasedGroupV8,
) {
	if closure == nil || group == nil {
		return
	}
	for name := range c.capturePositions(closure) {
		local := c.locals[name]
		if local.typ.Kind != frontend.TypeRefFunction {
			continue
		}
		group.blocked = true
		if captured := c.closureGroupAnyV12(local.typ); captured != nil {
			captured.blocked = true
			group.env.islandCapture = group.env.islandCapture || captured.env.islandCapture
		}
	}
}

func closureNestedCaptureUseV12(value reflect.Value, name string) bool {
	if !value.IsValid() {
		return true
	}
	if value.Kind() == reflect.Interface {
		if value.IsNil() {
			return true
		}
		if expr, ok := value.Interface().(frontend.Expr); ok {
			switch node := expr.(type) {
			case *frontend.ClosureExpr:
				return true
			case *frontend.IdentExpr:
				return node.Name != name
			case *frontend.CallExpr:
				if strings.SplitN(node.Name, ".", 2)[0] == name && node.Name != name {
					return false
				}
				direct := node.Name == name
				for _, arg := range node.Args {
					if !closureNestedCaptureUseV12(reflect.ValueOf(arg), name) {
						return false
					}
				}
				return direct || closureNestedCaptureUseV12(value.Elem(), name)
			}
		}
		return closureNestedCaptureUseV12(value.Elem(), name)
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return true
		}
		return closureNestedCaptureUseV12(value.Elem(), name)
	}
	switch value.Kind() {
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if !closureNestedCaptureUseV12(value.Field(i), name) {
				return false
			}
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			if !closureNestedCaptureUseV12(value.Index(i), name) {
				return false
			}
		}
	}
	return true
}

func closureNestedCaptureCallsOnlyV12(stmts []frontend.Stmt, name string) bool {
	return closureNestedCaptureUseV12(reflect.ValueOf(stmts), name)
}

func rewriteNestedClosureCallsV12(
	stmts []frontend.Stmt, receiver string, nested map[string]*closureEnvironmentV7,
) error {
	var rewrite func(frontend.Expr) (frontend.Expr, error)
	rewrite = func(expr frontend.Expr) (frontend.Expr, error) {
		if closure, ok := expr.(*frontend.ClosureExpr); ok {
			return nil, lifetimeDiagnosticf(closure.At,
				"nested managed closure environments are unsupported")
		}
		if call, ok := expr.(*frontend.CallExpr); ok {
			capture := call.Name
			if env := nested[capture]; env != nil {
				call.Name = closureEnvironmentInvokeV8(env)
				call.Args = append([]frontend.Expr{&frontend.FieldAccessExpr{
					At: call.At, Base: &frontend.IdentExpr{At: call.At, Name: receiver},
					Field: capture,
				}}, call.Args...)
			}
		}
		return expr, visitClosureExprsV7(reflect.ValueOf(expr), rewrite)
	}
	return visitClosureExprsV7(reflect.ValueOf(stmts), rewrite)
}

func rewriteClosureCaptureFieldsV12(
	stmts []frontend.Stmt, receiver string, fields map[string]bool,
) error {
	var rewrite func(frontend.Expr) (frontend.Expr, error)
	rewrite = func(expr frontend.Expr) (frontend.Expr, error) {
		if _, nested := expr.(*frontend.ClosureExpr); nested {
			return expr, nil
		}
		if id, ok := expr.(*frontend.IdentExpr); ok && fields[id.Name] {
			return &frontend.FieldAccessExpr{At: id.At,
				Base: &frontend.IdentExpr{At: id.At, Name: receiver}, Field: id.Name}, nil
		}
		return expr, visitClosureExprsV7(reflect.ValueOf(expr), rewrite)
	}
	return visitClosureExprsV7(reflect.ValueOf(stmts), rewrite)
}
