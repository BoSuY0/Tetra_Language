package semantics

import (
	"fmt"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

type genericMemberTemplate struct {
	file      *frontend.FileAST
	extension *frontend.ExtensionDecl
	impl      *frontend.ImplDecl
	target    frontend.TypeRef
	params    []string
	bounds    []frontend.TypeParamBound
}

func isParameterizedExtension(ext *frontend.ExtensionDecl) bool {
	return len(ext.TypeParams) != 0 || len(ext.Target.TypeArgs) != 0
}

func isParameterizedImpl(impl *frontend.ImplDecl) bool {
	return len(impl.TypeParams) != 0 || len(impl.Type.TypeArgs) != 0
}

func (ctx *genericStructContext) collectGenericMembers(world *module.World) error {
	ctx.world = world
	ctx.genericMembers = make(map[string][]genericMemberTemplate)
	ctx.protocolInfo = collectGenericProtocolInfos(world)
	if ctx.conformances == nil {
		var err error
		ctx.conformances, err = collectProtocolConformances(world, ctx.fileImports)
		if err != nil {
			return err
		}
	}
	add := func(member genericMemberTemplate) error {
		base := member.target
		base.TypeArgs = nil
		name, err := resolveTypeName(&base, member.file.Module, ctx.fileImports[member.file])
		if err != nil {
			return err
		}
		generic, ok := ctx.templates[name]
		if !ok || len(member.target.TypeArgs) != len(generic.typeParams()) {
			return fmt.Errorf("%s: extension or impl requires a generic aggregate with matching arity",
				frontend.FormatPos(member.target.At))
		}
		for _, bound := range member.bounds {
			protocol, err := resolveTypeName(&bound.Bound, member.file.Module, ctx.fileImports[member.file])
			if err != nil {
				return err
			}
			if _, ok := ctx.protocolInfo[protocol]; !ok {
				return fmt.Errorf("%s: unknown protocol '%s'", frontend.FormatPos(bound.At), protocol)
			}
		}
		ctx.genericMembers[name] = append(ctx.genericMembers[name], member)
		return nil
	}
	// Register conformance before specializing an extension that uses it.
	for _, file := range world.Files {
		for _, impl := range file.Impls {
			if isParameterizedImpl(impl) {
				member := genericMemberTemplate{
					file: file, impl: impl, target: impl.Type,
					params: impl.TypeParams, bounds: impl.TypeParamBounds,
				}
				if err := add(member); err != nil {
					return err
				}
			}
		}
	}
	for _, file := range world.Files {
		for _, ext := range file.Extensions {
			if isParameterizedExtension(ext) {
				member := genericMemberTemplate{
					file: file, extension: ext, target: ext.Target,
					params: ext.TypeParams, bounds: ext.TypeParamBounds,
				}
				if err := add(member); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (ctx *genericStructContext) specializeMembers(
	generic genericAggregateDef, base, concrete string, arguments map[string]string,
) error {
	members := ctx.genericMembers[qualifyName(generic.module, base)]
	instancesChanged := false
	for _, member := range members {
		subst := make(map[string]string)
		matched := true
		for i, name := range generic.typeParams() {
			formal := member.target.TypeArgs[i]
			if err := bindGenericType(formal, arguments[name], member.params, subst); err != nil {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		for _, name := range member.params {
			if subst[name] == "" {
				return fmt.Errorf("%s: cannot infer member type parameter '%s'",
					frontend.FormatPos(member.target.At), name)
			}
		}
		if !ctx.memberBoundsSatisfied(member, subst) {
			continue
		}
		if err := ctx.addSpecializedMember(member, concrete, subst); err != nil {
			return err
		}
		instancesChanged = instancesChanged || member.impl != nil
	}
	if instancesChanged && ctx.generated != nil {
		return prepareProtocolInstances(ctx.world, ctx.fileImports, ctx, ctx.associated)
	}
	return nil
}

func (ctx *genericStructContext) memberBoundsSatisfied(
	member genericMemberTemplate, subst map[string]string,
) bool {
	for _, bound := range member.bounds {
		protocol, _ := resolveTypeName(&bound.Bound, member.file.Module, ctx.fileImports[member.file])
		key := protocolConformanceKey{typeName: subst[bound.Name], protocol: protocol}
		if _, ok := ctx.conformances[key]; !ok {
			return false
		}
	}
	return true
}

func (ctx *genericStructContext) addSpecializedMember(
	member genericMemberTemplate, concrete string, subst map[string]string,
) error {
	file := member.file
	imports := ctx.fileImports[file]
	ref := frontend.TypeRef{At: member.target.At, Kind: frontend.TypeRefNamed, Name: concrete}
	if template := member.impl; template != nil {
		protocol, err := resolveTypeName(&template.Protocol, file.Module, imports)
		if err != nil {
			return err
		}
		impl := &frontend.ImplDecl{At: template.At, Type: ref, Protocol: template.Protocol}
		for _, binding := range template.AssociatedTypes {
			binding.Type = substituteTypeRef(binding.Type, subst)
			impl.AssociatedTypes = append(impl.AssociatedTypes, binding)
		}
		file.Impls = append(file.Impls, impl)
		ctx.conformances[protocolConformanceKey{typeName: concrete, protocol: protocol}] = impl.At
		return nil
	}
	template := member.extension
	ext := &frontend.ExtensionDecl{At: template.At, Public: template.Public, Target: ref}
	for _, method := range template.Methods {
		fn := cloneGenericFunc(method, concrete+"."+extensionMethodNamePart(method.Name), subst)
		fn.ExtensionOf = concrete
		fn.TypeParams = append([]string(nil), method.TypeParams...)
		for _, bound := range method.TypeParamBounds {
			bound.Bound = substituteTypeRef(bound.Bound, subst)
			fn.TypeParamBounds = append(fn.TypeParamBounds, bound)
		}
		if len(fn.TypeParams) == 0 {
			if err := rewriteGenericFuncStructRefs(ctx, fn, file.Module, imports); err != nil {
				return err
			}
		}
		ext.Methods = append(ext.Methods, fn)
		file.Funcs = append(file.Funcs, fn)
		if ctx.generated != nil {
			ctx.generated(file, fn)
		}
	}
	file.Extensions = append(file.Extensions, ext)
	return nil
}
