package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
)

func (ctx *genericStructContext) instantiateEnum(
	generic genericAggregateDef, subst map[string]string,
) (string, error) {
	template := generic.enumeration
	name := mangleGenericName(template.Name, template.TypeParams, subst)
	fullName := qualifyName(generic.module, name)
	if _, ok := ctx.createdEnums[fullName]; ok {
		return name, nil
	}
	enum := *template
	enum.Name = name
	enum.TypeParams = nil
	enum.Cases = make([]frontend.EnumCaseDecl, len(template.Cases))
	ctx.createdEnums[fullName] = &enum
	if ctx.enumIndex != nil {
		ctx.enumIndex[fullName] = &enum
	}
	if ctx.enumFiles[generic.file] == nil {
		ctx.enumFiles[generic.file] = make(map[string]*frontend.EnumDecl)
	}
	ctx.enumFiles[generic.file][name] = &enum
	for i, c := range template.Cases {
		enum.Cases[i] = c
		payload := make([]frontend.TypeRef, len(c.Payload))
		for j, ref := range c.Payload {
			payload[j] = substituteTypeRef(ref, subst)
			imports := ctx.fileImports[generic.file]
			if err := ctx.rewriteTypeRef(&payload[j], generic.module, imports); err != nil {
				return "", err
			}
		}
		enum.Cases[i].Payload = payload
	}
	if err := ctx.specializeMembers(generic, template.Name, fullName, subst); err != nil {
		return "", err
	}
	return name, nil
}

func (ctx *genericStructContext) rewriteTypeMember(
	e *frontend.CallExpr, module string, imports map[string]string,
) error {
	path := strings.TrimPrefix(e.Name, frontend.TypeMemberCall)
	dot := strings.LastIndexByte(path, '.')
	if dot < 0 {
		return fmt.Errorf("%s: expected a member on the generic type", frontend.FormatPos(e.At))
	}
	ref := frontend.TypeRef{
		At: e.At, Kind: frontend.TypeRefNamed, Name: path[:dot], TypeArgs: e.TypeArgs,
	}
	if err := ctx.rewriteTypeRef(&ref, module, imports); err != nil {
		return err
	}
	e.Name = ref.Name + path[dot:]
	e.TypeArgs = nil
	if ctx.createdEnums[ref.Name] != nil {
		e.ResolvedType = ref.Name
	}
	return nil
}

func (ctx *genericStructContext) rewriteEnumPatternType(
	name *string, at frontend.Position, module string, imports map[string]string,
) error {
	if !strings.Contains(*name, "<") {
		return nil
	}
	ref := typeRefFromGenericTypeName(at, *name)
	if err := ctx.rewriteTypeRef(&ref, module, imports); err != nil {
		return err
	}
	if resolved, handled, err := resolveActorTaskBuiltinTypeRefV1(&ref, module, imports); handled {
		*name = resolved
		return err
	}
	*name = ref.Name
	return nil
}
