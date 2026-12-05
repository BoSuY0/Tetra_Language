package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	semanticsdeclarations "tetra_language/compiler/internal/semantics/declarations"
	semanticsstatements "tetra_language/compiler/internal/semantics/statements"
	semanticsworld "tetra_language/compiler/internal/semantics/world"
)

func validateCapsuleDecls(file *frontend.FileAST) error {
	return semanticsdeclarations.ValidateCapsuleDecls(file)
}

func collectCapsulePermissionsByModule(
	world *module.World,
) map[string]map[string]struct{} {
	out := map[string]map[string]struct{}{}
	if world == nil {
		return out
	}
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		moduleName := file.Module
		if _, ok := out[moduleName]; !ok {
			out[moduleName] = map[string]struct{}{}
		}
		for _, capsule := range file.Capsules {
			if capsule == nil {
				continue
			}
			for _, entry := range capsule.Entries {
				if granted, ok := capsulePermissionEntry(entry); ok && granted {
					out[moduleName][capsulePermissionFromEntryKey(entry.Key)] = struct{}{}
				}
			}
		}
	}
	return out
}

func capsulePermissionEntry(entry frontend.CapsuleEntryDecl) (bool, bool) {
	switch entry.Key {
	case "permissions.io", "permissions.mem":
		b, ok := entry.Value.(*frontend.BoolLitExpr)
		if !ok {
			return false, true
		}
		return b.Value, true
	default:
		return false, false
	}
}

func capsulePermissionFromEntryKey(key string) string {
	switch key {
	case "permissions.io":
		return "capsule.io"
	case "permissions.mem":
		return "capsule.mem"
	default:
		return ""
	}
}

func isCapsuleMetadataLiteral(expr frontend.Expr) bool {
	return semanticsdeclarations.IsCapsuleMetadataLiteral(expr)
}

func isCapsuleMetadataKey(key string) bool {
	return semanticsdeclarations.IsCapsuleMetadataKey(key)
}

func isCapsuleKeySegment(seg string) bool {
	return semanticsdeclarations.IsCapsuleKeySegment(seg)
}

func stmtListEndsWithReturn(stmts []frontend.Stmt) bool {
	return semanticsstatements.ListEndsWithReturn(stmts)
}

func injectActorStateLocals(
	fields map[string]ActorStateField,
	locals map[string]LocalInfo,
	scopes *scopeInfo,
) error {
	for name, field := range fields {
		if _, exists := locals[name]; exists {
			return fmt.Errorf("duplicate local '%s'", name)
		}
		locals[name] = LocalInfo{
			Base:                -1,
			SlotCount:           field.Slots,
			TypeName:            field.TypeName,
			Mutable:             field.Mutable,
			Const:               field.Const,
			ActorField:          true,
			ActorFieldSlot:      field.Slot,
			ActorFieldInit:      field.Init,
			ActorFieldInitSlots: append([]int32(nil), field.InitSlots...),
		}
		if scopes != nil && scopes.localScopes != nil {
			scopes.localScopes[name] = regionNone
		}
	}
	return nil
}

func normalizeExtensionMethodNames(world *module.World) error {
	for _, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return err
		}
		for _, fn := range file.Funcs {
			if fn.ExtensionOf == "" {
				continue
			}
			targetRef := frontend.TypeRef{
				At:   fn.Pos,
				Kind: frontend.TypeRefNamed,
				Name: fn.ExtensionOf,
			}
			resolvedTarget, err := resolveTypeName(&targetRef, file.Module, imports)
			if err != nil {
				return err
			}
			methodName := extensionMethodNamePart(fn.Name)
			if methodName == "" {
				return fmt.Errorf(
					"%s: invalid extension method name '%s'",
					frontend.FormatPos(fn.Pos),
					fn.Name,
				)
			}
			fn.ExtensionOf = resolvedTarget
			fn.Name = resolvedTarget + "." + methodName
		}
	}
	return nil
}

func extensionMethodNamePart(name string) string {
	if idx := strings.LastIndex(name, "."); idx >= 0 && idx+1 < len(name) {
		return name[idx+1:]
	}
	return name
}

func checkedFuncFullName(module string, fn *frontend.FuncDecl) string {
	return semanticsworld.CheckedFuncFullName(module, fn)
}

func validateFunctionParamNames(fn *frontend.FuncDecl) error {
	seen := make(map[string]struct{}, len(fn.Params))
	for _, param := range fn.Params {
		if param.Name == "" {
			return fmt.Errorf(
				"%s: parameter name required",
				frontend.FormatPos(param.At),
			)
		}
		if _, exists := seen[param.Name]; exists {
			return fmt.Errorf(
				"%s: duplicate parameter '%s'",
				frontend.FormatPos(param.At),
				param.Name,
			)
		}
		seen[param.Name] = struct{}{}
	}
	return nil
}

func addPublicImportFunctionAliases(
	world *module.World,
	funcs map[string]FuncSig,
) error {
	for _, file := range world.Files {
		for _, imp := range file.Imports {
			if !imp.Public || len(imp.Items) == 0 {
				continue
			}
			for _, item := range imp.Items {
				target := qualifyName(imp.Path, item)
				sig, ok := funcs[target]
				if !ok {
					continue
				}
				if err := ensureFuncVisible(target, sig, file.Module, imp.At); err != nil {
					return err
				}
				alias := qualifyName(file.Module, item)
				if _, exists := funcs[alias]; exists && alias != target {
					return fmt.Errorf(
						"%s: re-export '%s' conflicts with function '%s'",
						frontend.FormatPos(imp.At),
						item,
						alias,
					)
				}
				sig.Public = true
				funcs[alias] = sig
			}
		}
	}
	return nil
}

func addImportedFunctionTypedGlobalAliases(
	world *module.World,
	globalsByModule map[string]map[string]GlobalInfo,
) error {
	if world == nil {
		return nil
	}
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		globals := globalsByModule[file.Module]
		if globals == nil {
			globals = make(map[string]GlobalInfo)
			globalsByModule[file.Module] = globals
		}
		imports, err := collectImportAliases(file)
		if err != nil {
			return err
		}
		for alias, target := range imports {
			if symbol, isSymbol := importSymbolTarget(target); isSymbol {
				dot := strings.LastIndex(symbol, ".")
				if dot < 0 || dot == 0 || dot == len(symbol)-1 {
					continue
				}
				moduleName := symbol[:dot]
				globalName := symbol[dot+1:]
				global, ok := globalsByModule[moduleName][globalName]
				if !ok || !global.Public || !global.FunctionTypeValue ||
					global.FunctionValue == "" {
					continue
				}
				if global.Mutable {
					global.FunctionValue = ""
				}
				globals[alias] = global
				globals[symbol] = global
				continue
			}
			importedGlobals := globalsByModule[target]
			for name, global := range importedGlobals {
				if !global.Public || !global.FunctionTypeValue ||
					global.FunctionValue == "" {
					continue
				}
				if global.Mutable {
					global.FunctionValue = ""
				}
				globals[alias+"."+name] = global
				globals[target+"."+name] = global
			}
		}
	}
	return nil
}

func fileUsesExplicitPublic(file *frontend.FileAST) bool {
	if file == nil {
		return false
	}
	for _, imp := range file.Imports {
		if imp.Public {
			return true
		}
	}
	for _, en := range file.Enums {
		if en.Public {
			return true
		}
	}
	for _, st := range file.Structs {
		if st.Public {
			return true
		}
	}
	for _, st := range file.States {
		if st.Public {
			return true
		}
	}
	for _, view := range file.Views {
		if view.Public {
			return true
		}
	}
	for _, proto := range file.Protocols {
		if proto.Public {
			return true
		}
	}
	for _, alias := range file.TypeAliases {
		if alias.Public {
			return true
		}
	}
	for _, glob := range file.Globals {
		if glob.Public {
			return true
		}
	}
	for _, fn := range file.Funcs {
		if fn.Public {
			return true
		}
	}
	return false
}

func declarationIsPublic(file *frontend.FileAST, public bool) bool {
	if !fileUsesExplicitPublic(file) {
		return true
	}
	return public
}
