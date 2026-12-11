package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
)

type aliasDefinition struct {
	decl    *frontend.TypeAliasDecl
	module  string
	imports map[string]string
	public  bool
}

type typeAliases struct {
	definitions map[string]aliasDefinition
	resolved    map[string]frontend.TypeRef
	resolving   map[string]bool
	bound       map[string]bool
}

func prepareTypeAliases(world *module.World) error {
	aliases := &typeAliases{definitions: make(map[string]aliasDefinition)}
	fileImports := make(map[*frontend.FileAST]map[string]string)
	for _, file := range world.Files {
		if len(file.TypeAliases) == 0 {
			continue
		}
		imports, err := collectImportAliases(file)
		if err != nil {
			return err
		}
		fileImports[file] = imports
		for _, decl := range file.TypeAliases {
			name := qualifyName(file.Module, decl.Name)
			if _, exists := aliases.definitions[name]; exists || isReservedTypeName(decl.Name) {
				return fmt.Errorf(
					"%s: invalid or duplicate type alias '%s'", frontend.FormatPos(decl.At), name,
				)
			}
			aliases.definitions[name] = aliasDefinition{
				decl: decl, module: file.Module, imports: imports,
				public: declarationIsPublic(file, decl.Public),
			}
		}
	}
	if len(aliases.definitions) == 0 {
		return nil
	}
	aliases.resolved = make(map[string]frontend.TypeRef)
	aliases.resolving = make(map[string]bool)
	for name := range aliases.definitions {
		if _, err := aliases.expand(name); err != nil {
			return err
		}
	}
	ctx := &genericStructContext{aliases: aliases}
	for _, file := range world.Files {
		imports := fileImports[file]
		if imports == nil {
			var err error
			imports, err = collectImportAliases(file)
			if err != nil {
				return err
			}
		}
		if err := ctx.rewriteAliasUses(file, imports); err != nil {
			return err
		}
	}
	return nil
}

func (a *typeAliases) lookup(
	ref *frontend.TypeRef, module string, imports map[string]string,
) (frontend.TypeRef, bool, error) {
	if ref.Kind != frontend.TypeRefNamed || ref.Name == "" || a.bound[ref.Name] {
		return frontend.TypeRef{}, false, nil
	}
	name, err := resolveImportedTypeNameV1(ref.Name, ref.At, module, imports)
	if err != nil {
		return frontend.TypeRef{}, false, err
	}
	def, ok := a.definitions[name]
	if !ok {
		return frontend.TypeRef{}, false, nil
	}
	if !def.public && def.module != module {
		return frontend.TypeRef{}, true, fmt.Errorf("%s: private type alias '%s'",
			frontend.FormatPos(ref.At), name)
	}
	if len(ref.TypeArgs) != 0 {
		return frontend.TypeRef{}, true, fmt.Errorf("%s: type alias '%s' takes no type arguments",
			frontend.FormatPos(ref.At), name)
	}
	value, err := a.expand(name)
	value = substituteTypeRef(value, nil)
	if len(ref.Where) > 0 {
		inherited := append([]frontend.IntegerBound(nil), value.Where...)
		value.Where = append(inherited, ref.Where...)
	}
	value.At = ref.At
	return value, true, err
}

func (a *typeAliases) expand(name string) (frontend.TypeRef, error) {
	if ref, ok := a.resolved[name]; ok {
		return ref, nil
	}
	def := a.definitions[name]
	if a.resolving[name] {
		return frontend.TypeRef{}, fmt.Errorf("%s: cyclic type alias '%s'",
			frontend.FormatPos(def.decl.At), name)
	}
	a.resolving[name] = true
	defer delete(a.resolving, name)
	ref := substituteTypeRef(def.decl.Type, nil)
	if err := a.qualify(&ref, def.module, def.imports); err != nil {
		return frontend.TypeRef{}, err
	}
	if len(ref.Where) > 0 {
		if _, err := whereDomain(ref.At, ref.Name, ref.Where, nil); err != nil {
			return frontend.TypeRef{}, err
		}
	}
	a.resolved[name] = ref
	return ref, nil
}

func (a *typeAliases) qualify(
	ref *frontend.TypeRef, module string, imports map[string]string,
) error {
	if ref == nil {
		return nil
	}
	if value, ok, err := a.lookup(ref, module, imports); ok || err != nil {
		*ref = value
		return err
	}
	for _, child := range []*frontend.TypeRef{ref.Elem, ref.Return, ref.Throws} {
		if err := a.qualify(child, module, imports); err != nil {
			return err
		}
	}
	for _, list := range [][]frontend.TypeRef{ref.TypeArgs, ref.Params} {
		for index := range list {
			if err := a.qualify(&list[index], module, imports); err != nil {
				return err
			}
		}
	}
	if ref.Kind == frontend.TypeRefNamed {
		name, err := resolveImportedTypeNameV1(ref.Name, ref.At, module, imports)
		if builtin, ok := canonicalBuiltinType(ref.Name); ok {
			name = builtin
		}
		ref.Name = name
		return err
	}
	return nil
}

func (ctx *genericStructContext) rewriteAliasUses(
	file *frontend.FileAST, imports map[string]string,
) error {
	module := file.Module
	ref := func(value *frontend.TypeRef) error { return ctx.rewriteTypeRef(value, module, imports) }
	setBounds := func(parameters []string) {
		ctx.aliases.bound = make(map[string]bool, len(parameters))
		for _, param := range parameters {
			ctx.aliases.bound[param] = true
		}
	}
	for _, decl := range file.Structs {
		setBounds(decl.TypeParams)
		for i := range decl.Fields {
			if err := ref(&decl.Fields[i].Type); err != nil {
				return err
			}
		}
	}
	for _, decl := range file.Enums {
		setBounds(decl.TypeParams)
		for _, variant := range decl.Cases {
			for i := range variant.Payload {
				if err := ref(&variant.Payload[i]); err != nil {
					return err
				}
			}
		}
	}
	for _, decl := range file.Impls {
		setBounds(decl.TypeParams)
		if err := ref(&decl.Type); err != nil {
			return err
		}
		for index := range decl.AssociatedTypes {
			if err := ref(&decl.AssociatedTypes[index].Type); err != nil {
				return err
			}
		}
	}
	for _, decl := range file.Extensions {
		setBounds(decl.TypeParams)
		if err := ref(&decl.Target); err != nil {
			return err
		}
	}
	for _, decl := range file.Protocols {
		for index := range decl.Requirements {
			req := &decl.Requirements[index]
			setBounds(append([]string{"Self"}, req.TypeParams...))
			for i := range req.Params {
				if err := ref(&req.Params[i].Type); err != nil {
					return err
				}
			}
			if err := ref(&req.ReturnType); err != nil {
				return err
			}
			if req.HasThrows {
				if err := ref(&req.Throws); err != nil {
					return err
				}
			}
			if err := ctx.rewriteStmts(req.DefaultBody, module, imports); err != nil {
				return err
			}
		}
	}
	for _, decl := range file.Globals {
		setBounds(nil)
		if err := ref(&decl.Type); err != nil {
			return err
		}
		if err := ctx.rewriteExpr(decl.Init, module, imports); err != nil {
			return err
		}
	}
	for _, decl := range file.Funcs {
		setBounds(decl.TypeParams)
		if err := rewriteGenericFuncStructRefs(ctx, decl, module, imports); err != nil {
			return err
		}
	}
	for _, decl := range file.Tests {
		setBounds(nil)
		if err := ctx.rewriteStmts(decl.Body, module, imports); err != nil {
			return err
		}
	}
	return nil
}

func (a *typeAliases) rewritePath(
	path string, at frontend.Position, module string, imports map[string]string,
) (string, error) {
	for end := len(path); end > 0; end = strings.LastIndexByte(path[:end], '.') {
		ref := frontend.TypeRef{At: at, Name: path[:end]}
		target, ok, err := a.lookup(&ref, module, imports)
		if err != nil {
			return "", err
		}
		if ok {
			return genericTypeName(target) + path[end:], nil
		}
	}
	return path, nil
}
