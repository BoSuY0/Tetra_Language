package semantics

import (
	"fmt"
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics/model"
)

const dynamicTypePrefix = "dyn "

const dropProtocolName = "Drop"

func builtinDropProtocol() *frontend.ProtocolDecl {
	return &frontend.ProtocolDecl{
		Name: dropProtocolName, Public: true,
		Requirements: []frontend.FuncSigDecl{{
			Name: "drop", ReturnType: frontend.TypeRef{Name: "void"},
			Params: []frontend.ParamDecl{{
				Name: "self", Type: frontend.TypeRef{Name: "Self"}, Ownership: "inout",
			}},
		}},
	}
}

func installDynamicProtocol(
	name, module string, public bool, types map[string]*TypeInfo,
) *TypeInfo {
	name = dynamicTypePrefix + name
	info := &TypeInfo{
		Name: name, Kind: TypeStruct, Public: public, SlotCount: 2,
		Fields: []FieldInfo{
			{Name: "<data>", TypeName: "ptr", SlotCount: 1},
			{Name: "<vtable>", TypeName: "ptr", Offset: 1, SlotCount: 1},
		},
		Dynamic: &model.DynamicProtocol{Module: module},
	}
	types[name] = info
	return info
}

// DynamicCall identifies the checked, erased signature, including after the
// source receiver has been normalized to argument zero.
func DynamicCall(name string, types map[string]*TypeInfo) (
	*model.DynamicProtocol, model.DynamicMethod, bool,
) {
	if !strings.HasPrefix(name, dynamicTypePrefix) {
		return nil, model.DynamicMethod{}, false
	}
	receiver, method, ok := strings.Cut(name, "#")
	if !ok || types[receiver] == nil || types[receiver].Dynamic == nil {
		return nil, model.DynamicMethod{}, false
	}
	dynamic := types[receiver].Dynamic
	info, ok := dynamic.Methods[method]
	return dynamic, info, ok
}

func dynamicTypeUsesSelf(ref frontend.TypeRef) bool {
	if ref.Name == "Self" || strings.HasPrefix(ref.Name, "Self.") {
		return true
	}
	for _, arg := range ref.TypeArgs {
		if dynamicTypeUsesSelf(arg) {
			return true
		}
	}
	return ref.Elem != nil && dynamicTypeUsesSelf(*ref.Elem)
}

func bindDynamicMethods(
	info *TypeInfo, protocol *frontend.ProtocolDecl, imports map[string]string,
	funcs map[string]FuncSig, types map[string]*TypeInfo, buildType func(string) (*TypeInfo, error),
) error {
	dynamic := info.Dynamic
	slices.Sort(dynamic.Implementations)
	if len(protocol.AssociatedTypes) != 0 {
		return nil
	}
	methods := make(map[string]model.DynamicMethod)
	signatures := make(map[string]FuncSig)
	mutable := false
	for ordinal, req := range protocol.Requirements {
		if req.Async || req.HasThrows || len(req.TypeParams) != 0 || len(req.Params) == 0 ||
			req.Params[0].Ownership == "consume" || req.ReturnOwnership != "" ||
			req.ReturnType.Kind == frontend.TypeRefFunction || dynamicTypeUsesSelf(req.ReturnType) {
			return nil // These requirements need specialization before a call.
		}
		for _, param := range req.Params[1:] {
			if param.Type.Kind == frontend.TypeRefFunction || dynamicTypeUsesSelf(param.Type) ||
				param.Ownership == "consume" || param.Ownership == "inout" {
				return nil
			}
		}
		method := model.DynamicMethod{
			Name: req.Name, Ordinal: ordinal, InoutSelf: req.Params[0].Ownership == "inout",
		}
		var err error
		method.Effects, err = normalizeEffects(req.Uses, req.At)
		if err != nil {
			return err
		}
		method.ReturnType, err = resolveTypeName(&req.ReturnType, dynamic.Module, imports)
		if err != nil {
			return err
		}
		ret, err := buildType(method.ReturnType)
		if err != nil || typeMayContainRegion(method.ReturnType, types) {
			// Erased returns cannot require a specialized type or a borrowed lifetime.
			return nil
		}
		spec := funcSigSpec{
			Public: true, ParamSlots: info.SlotCount, ReturnSlots: ret.SlotCount,
			ReturnType: method.ReturnType, ReturnRegionParam: regionNone,
			ReturnResourceParam: regionNone, Effects: method.Effects,
			TouchesMutableGlobals: true,
			ParamNames:            []string{"self"}, ParamTypes: []string{info.Name},
			ParamOwnership: []string{"borrow"},
		}
		for _, param := range req.Params[1:] {
			name, err := resolveTypeName(&param.Type, dynamic.Module, imports)
			if err != nil {
				return err
			}
			typ, err := buildType(name)
			if err != nil {
				return nil
			}
			method.ParamTypes = append(method.ParamTypes, name)
			method.ParamNames = append(method.ParamNames, param.Name)
			spec.ParamNames = append(spec.ParamNames, param.Name)
			spec.ParamTypes = append(spec.ParamTypes, name)
			spec.ParamOwnership = append(spec.ParamOwnership, param.Ownership)
			spec.ParamSlots += typ.SlotCount
		}
		name := info.Name + "#" + req.Name
		sig, err := buildDynamicMethodFuncSig(name, spec, types)
		if err != nil {
			return err
		}
		methods[req.Name] = method
		mutable = mutable || method.InoutSelf
		signatures[name] = sig
	}
	dynamic.Mutable = mutable
	dynamic.Methods = methods
	dynamic.ObjectSafe = true
	dynamic.Implementations = slices.DeleteFunc(dynamic.Implementations, func(concrete string) bool {
		for name, method := range methods {
			sig := funcs[concrete+"."+name]
			if len(missingRequiredEffects(sig.Effects, method.Effects)) != 0 {
				return true
			}
		}
		return false
	})
	for name, sig := range signatures {
		funcs[name] = sig
	}
	return nil
}

func checkDynamicCast(
	source string, target *TypeInfo, at frontend.Position, types map[string]*TypeInfo,
) error {
	if !target.Dynamic.ObjectSafe {
		return fmt.Errorf("%s: %s has requirements that cannot be erased",
			frontend.FormatPos(at), target.Name)
	}
	concrete, mutable, ok := RawPointerElement(source)
	if !ok {
		return fmt.Errorf("%s: a dyn cast requires a typed raw pointer", frontend.FormatPos(at))
	}
	if target.Dynamic.Mutable && !mutable {
		return fmt.Errorf("%s: %s has an inout method and requires *mut",
			frontend.FormatPos(at), target.Name)
	}
	if !slices.Contains(target.Dynamic.Implementations, concrete) {
		return fmt.Errorf("%s: %s does not implement %s", frontend.FormatPos(at), concrete, target.Name)
	}
	if _, err := LayoutOf(concrete, types); err != nil {
		return fmt.Errorf("%s: cannot erase %s: %w", frontend.FormatPos(at), concrete, err)
	}
	return nil
}

func rewriteDynamicReceiverCall(
	e *frontend.CallExpr, locals map[string]LocalInfo, globals map[string]GlobalInfo,
	types map[string]*TypeInfo, infer func(frontend.Expr) (string, error),
) {
	name, receiver, prepend := receiverCall(e, func(root string) bool {
		_, local := locals[root]
		_, global := globals[root]
		return local || global
	})
	if receiver == nil {
		return
	}
	typ, err := infer(receiver)
	if err != nil || types[typ] == nil || types[typ].Dynamic == nil {
		return
	}
	if _, ok := types[typ].Dynamic.Methods[name]; ok {
		applyReceiverCall(e, typ+"#"+name, receiver, prepend)
	}
}
