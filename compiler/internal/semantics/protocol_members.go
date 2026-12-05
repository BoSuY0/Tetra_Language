package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

type associatedTypesByImpl map[protocolConformanceKey]map[string]string

func protocolImplSubstitution(
	proto *frontend.ProtocolDecl, impl *frontend.ImplDecl,
	typeName, moduleName string, imports map[string]string,
) (map[string]string, error) {
	bindings := map[string]string{"Self": typeName}
	declared := make(map[string]bool, len(proto.AssociatedTypes))
	for _, assoc := range proto.AssociatedTypes {
		declared[assoc.Name] = true
	}
	for _, assoc := range impl.AssociatedTypes {
		key := "Self." + assoc.Name
		if !declared[assoc.Name] {
			return nil, fmt.Errorf("%s: protocol '%s' has no associated type '%s'",
				frontend.FormatPos(assoc.At), proto.Name, assoc.Name)
		}
		if bindings[key] != "" {
			return nil, fmt.Errorf("%s: duplicate associated type binding '%s'",
				frontend.FormatPos(assoc.At), assoc.Name)
		}
		ref := substituteTypeRef(assoc.Type, bindings)
		name, err := resolveTypeName(&ref, moduleName, imports)
		if err != nil {
			return nil, err
		}
		bindings[key] = name
	}
	for _, assoc := range proto.AssociatedTypes {
		if bindings["Self."+assoc.Name] == "" {
			return nil, fmt.Errorf("%s: impl '%s: %s' must bind associated type '%s'",
				frontend.FormatPos(impl.At), typeName, proto.Name, assoc.Name)
		}
	}
	return bindings, nil
}

func specializeProtocolRequirement(
	req frontend.FuncSigDecl, bindings map[string]string,
) frontend.FuncSigDecl {
	req.Params = cloneParams(req.Params, bindings)
	req.ReturnType = substituteTypeRef(req.ReturnType, bindings)
	req.Throws = substituteTypeRef(req.Throws, bindings)
	return req
}

func prepareProtocolInstances(
	world *module.World, imports map[*frontend.FileAST]map[string]string,
	ctx *genericStructContext, assoc associatedTypesByImpl,
) error {
	type declaration struct {
		*frontend.ProtocolDecl
		file *frontend.FileAST
	}
	protocols := make(map[string]declaration)
	methods := make(map[string]bool)
	for _, file := range world.Files {
		for _, proto := range file.Protocols {
			protocols[qualifyName(file.Module, proto.Name)] = declaration{proto, file}
		}
		for _, fn := range file.Funcs {
			methods[monomorphizeFuncDeclFullName(file.Module, fn)] = true
		}
	}
	for _, file := range world.Files {
		for _, impl := range file.Impls {
			if isParameterizedImpl(impl) {
				continue
			}
			protoName, err := resolveTypeName(&impl.Protocol, file.Module, imports[file])
			if err != nil {
				return err
			}
			proto, ok := protocols[protoName]
			if !ok {
				continue // The conformance check reports this with its source context.
			}
			typeName, err := resolveTypeName(&impl.Type, file.Module, imports[file])
			if err != nil {
				return err
			}
			if ctx != nil {
				for i := range impl.AssociatedTypes {
					ref := &impl.AssociatedTypes[i].Type
					if err := ctx.rewriteTypeRef(ref, file.Module, imports[file]); err != nil {
						return err
					}
				}
			}
			bindings, err := protocolImplSubstitution(
				proto.ProtocolDecl, impl, typeName, file.Module, imports[file],
			)
			if err != nil {
				return err
			}
			assoc[protocolConformanceKey{typeName: typeName, protocol: protoName}] = bindings
			for _, req := range proto.Requirements {
				name := typeName + "." + req.Name
				if !req.HasDefault || methods[name] {
					continue
				}
				instance := specializeProtocolRequirement(req, bindings)
				fn := &frontend.FuncDecl{
					Pos: req.At, Name: name, ExtensionOf: typeName, Public: proto.Public,
					TypeParams: append([]string(nil), req.TypeParams...), Params: instance.Params,
					ReturnType: instance.ReturnType, ReturnOwnership: req.ReturnOwnership,
					HasThrows: req.HasThrows, Throws: instance.Throws, Async: req.Async,
					Uses: append([]string(nil), req.Uses...), Body: cloneStmts(req.DefaultBody, bindings),
				}
				methods[name] = true
				proto.file.Funcs = append(proto.file.Funcs, fn)
				if ctx != nil {
					if len(fn.TypeParams) == 0 {
						origin := imports[proto.file]
						if err := rewriteGenericFuncStructRefs(ctx, fn, proto.file.Module, origin); err != nil {
							return err
						}
					}
					if ctx.generated != nil {
						ctx.generated(proto.file, fn)
					}
				}
			}
		}
	}
	return nil
}

func bindAssociatedTypes(generic genericDef, subst map[string]string) error {
	for _, bound := range generic.decl.TypeParamBounds {
		protocol, err := resolveTypeName(&bound.Bound, generic.module, generic.imports)
		if err != nil {
			return err
		}
		key := protocolConformanceKey{typeName: subst[bound.Name], protocol: protocol}
		for name, value := range generic.associated[key] {
			member, associated := strings.CutPrefix(name, "Self.")
			if !associated {
				continue
			}
			name = bound.Name + "." + member
			if prior := subst[name]; prior != "" && prior != value {
				return fmt.Errorf("associated type '%s' is ambiguous between protocol bounds", name)
			}
			subst[name] = value
		}
	}
	return nil
}
