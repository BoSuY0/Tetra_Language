package semantics

import (
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// Work on a private AST graph. Rechecking the caller's world on the default
// lane must never see a V7 environment or a specialized signature.
func cloneClosureWorldV7(world *module.World) *module.World {
	memo := make(map[uintptr]reflect.Value)
	out := *world
	out.Files = make([]*frontend.FileAST, len(world.Files))
	files := make(map[*frontend.FileAST]*frontend.FileAST)
	for i, file := range world.Files {
		copy := cloneClosureASTValueV7(reflect.ValueOf(file), memo).Interface().(*frontend.FileAST)
		out.Files[i] = copy
		files[file] = copy
	}
	out.ByModule = make(map[string]*frontend.FileAST, len(world.ByModule))
	for name, file := range world.ByModule {
		out.ByModule[name] = files[file]
	}
	return &out
}

func cloneClosureASTValueV7(v reflect.Value, memo map[uintptr]reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		if copy, ok := memo[v.Pointer()]; ok {
			return copy
		}
		copy := reflect.New(v.Type().Elem())
		memo[v.Pointer()] = copy
		copy.Elem().Set(cloneClosureASTValueV7(v.Elem(), memo))
		return copy
	case reflect.Interface:
		copy := reflect.New(v.Type()).Elem()
		if !v.IsNil() {
			copy.Set(cloneClosureASTValueV7(v.Elem(), memo))
		}
		return copy
	case reflect.Struct:
		copy := reflect.New(v.Type()).Elem()
		for i := 0; i < v.NumField(); i++ {
			copy.Field(i).Set(cloneClosureASTValueV7(v.Field(i), memo))
		}
		return copy
	case reflect.Slice:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		copy := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			copy.Index(i).Set(cloneClosureASTValueV7(v.Index(i), memo))
		}
		return copy
	case reflect.Map:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		copy := reflect.MakeMapWithSize(v.Type(), v.Len())
		it := v.MapRange()
		for it.Next() {
			copy.SetMapIndex(it.Key(), cloneClosureASTValueV7(it.Value(), memo))
		}
		return copy
	default:
		return v
	}
}

// Visit expression interfaces only. Closure bodies are separate declarations;
// callers must explicitly select the body they are proving or rewriting.
func visitClosureExprsV7(
	value reflect.Value, visit func(frontend.Expr) (frontend.Expr, error),
) error {
	if !value.IsValid() {
		return nil
	}
	if value.Kind() == reflect.Interface && !value.IsNil() {
		if expr, ok := value.Interface().(frontend.Expr); ok {
			replacement, err := visit(expr)
			if err != nil {
				return err
			}
			if value.CanSet() {
				value.Set(reflect.ValueOf(replacement))
			}
			return nil
		}
		return visitClosureExprsV7(value.Elem(), visit)
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		if _, ok := value.Interface().(*frontend.FuncDecl); ok {
			return nil
		}
		return visitClosureExprsV7(value.Elem(), visit)
	}
	switch value.Kind() {
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if err := visitClosureExprsV7(value.Field(i), visit); err != nil {
				return err
			}
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			if err := visitClosureExprsV7(value.Index(i), visit); err != nil {
				return err
			}
		}
	}
	return nil
}

func refuseNestedClosureV7(expr frontend.Expr) (frontend.Expr, error) {
	if closure, ok := expr.(*frontend.ClosureExpr); ok {
		return nil, lifetimeDiagnosticf(closure.At, "nested managed closure environments are unsupported")
	}
	err := visitClosureExprsV7(
		reflect.ValueOf(expr), func(child frontend.Expr) (frontend.Expr, error) {
			return refuseNestedClosureV7(child)
		})
	return expr, err
}
