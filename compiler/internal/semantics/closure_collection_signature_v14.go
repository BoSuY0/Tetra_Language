package semantics

import (
	"crypto/sha256"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
)

// closureCollectionStructV14 keeps a struct declaration with the file whose
// module and imports resolve its field types.
type closureCollectionStructV14 struct {
	file *frontend.FileAST
	decl *frontend.StructDecl
}

// discoverClosureCollectionSignaturesV14 selects the erased carrier for every
// function signature that a collection element can hold, directly or through
// struct fields. A capturing closure without an owned capture otherwise keeps
// the inline fnptr ABI, whose type name carries no signature and no release
// proof, so its collection element is refused. The erased carrier is a
// signature-specific enum: its tag selects both invocation and release, so the
// existing closure collection proofs apply unchanged. Signatures that already
// have a carrier are left untouched.
func (p *closureProgramV7) discoverClosureCollectionSignaturesV14() {
	if p == nil || p.erased == nil || p.world == nil {
		return
	}
	structs := map[string]closureCollectionStructV14{}
	for _, file := range p.world.Files {
		for _, decl := range file.Structs {
			structs[qualifyName(file.Module, decl.Name)] = closureCollectionStructV14{file, decl}
		}
	}
	for _, file := range p.world.Files {
		visit := func(ref frontend.TypeRef, element bool) {
			if element {
				p.closureCollectionElementSignaturesV14(file, ref, structs, map[string]bool{})
				return
			}
			if (ref.Kind == frontend.TypeRefSlice || ref.Kind == frontend.TypeRefArray) &&
				ref.Elem != nil {
				p.closureCollectionElementSignaturesV14(file, *ref.Elem, structs, map[string]bool{})
			}
		}
		walkClosureCollectionTypeRefsV14(reflect.ValueOf(file), visit, map[uintptr]bool{})
	}
}

// walkClosureCollectionTypeRefsV14 visits every type reference of a file. The
// type argument of core.collection_new is an element type, not a collection.
func walkClosureCollectionTypeRefsV14(
	value reflect.Value, visit func(frontend.TypeRef, bool), seen map[uintptr]bool,
) {
	if !value.IsValid() {
		return
	}
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() || seen[value.Pointer()] {
			return
		}
		seen[value.Pointer()] = true
		if call, ok := value.Interface().(*frontend.CallExpr); ok &&
			collectionNewBuiltinV1(call.Name) {
			for _, arg := range call.TypeArgs {
				visit(arg, true)
			}
		}
		walkClosureCollectionTypeRefsV14(value.Elem(), visit, seen)
	case reflect.Interface:
		if !value.IsNil() {
			walkClosureCollectionTypeRefsV14(value.Elem(), visit, seen)
		}
	case reflect.Struct:
		if value.CanInterface() {
			if ref, ok := value.Interface().(frontend.TypeRef); ok {
				visit(ref, false)
			}
		}
		for i := 0; i < value.NumField(); i++ {
			if value.Type().Field(i).IsExported() {
				walkClosureCollectionTypeRefsV14(value.Field(i), visit, seen)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < value.Len(); i++ {
			walkClosureCollectionTypeRefsV14(value.Index(i), visit, seen)
		}
	}
}

func (p *closureProgramV7) closureCollectionElementSignaturesV14(
	file *frontend.FileAST,
	ref frontend.TypeRef,
	structs map[string]closureCollectionStructV14,
	active map[string]bool,
) {
	switch ref.Kind {
	case frontend.TypeRefFunction:
		p.ensureClosureCollectionGroupV14(file, ref)
	case frontend.TypeRefNamed:
		if len(ref.TypeArgs) != 0 {
			return
		}
		name, err := resolveTypeName(&ref, file.Module, closureImportsV7(file))
		owner, found := structs[name]
		if err != nil || !found || active[name] {
			return
		}
		active[name] = true
		defer delete(active, name)
		for _, field := range owner.decl.Fields {
			p.closureCollectionElementSignaturesV14(owner.file, field.Type, structs, active)
		}
	}
}

func (p *closureProgramV7) ensureClosureCollectionGroupV14(
	file *frontend.FileAST, signature frontend.TypeRef,
) {
	if signature.Return == nil {
		return
	}
	c := &closureContextV7{program: p, file: file}
	key, err := c.erasedKeyV8(signature)
	if err != nil || p.erased.groups[key] != nil {
		return
	}
	name := fmt.Sprintf("%serased_%x", closureNamespaceV7, sha256.Sum256([]byte(key)))
	name = name[:len(closureNamespaceV7)+7+24]
	group := &closureErasedGroupV8{
		env: &closureEnvironmentV7{file: file, typeName: name,
			invoke: name + "_dispatch", signature: signature},
		decl: &frontend.EnumDecl{At: signature.At, Name: name, Public: true},
	}
	p.erased.groups[key] = group
	placeholder := &frontend.FuncDecl{Name: group.env.invoke,
		ReturnType: *signature.Return, ReturnOwnership: signature.ReturnOwnership,
		Public: true, Synthetic: true,
	}
	p.functions[closureEnvironmentInvokeV8(group.env)] = placeholder
	p.files[placeholder] = file
}
