package semantics

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"sort"
)

const (
	surfaceUpdateResultType  = "lib.core.scene.UpdateResult"
	surfaceWindowRuntimeType = "lib.core.scene.WindowRuntime"
	surfaceActionNamespace   = int32(1398100550)
)

// validateStaticSurfaceAppConvention records compiler-owned static dispatch
// metadata. It deliberately records symbol names and concrete types only: no
// closure, function pointer, vtable, or user FFI value enters the runtime path.
func validateStaticSurfaceAppConvention(checked *CheckedProgram, entryModule string) error {
	if checked == nil {
		return fmt.Errorf("surface app convention: missing checked program")
	}
	candidates := make(map[string]CheckedFunc, 3)
	for _, fn := range checked.Funcs {
		if fn.Module != entryModule || fn.Decl == nil {
			continue
		}
		switch fn.Decl.Name {
		case "init", "update", "view":
			candidates[fn.Decl.Name] = fn
		}
	}

	intent := len(candidates) >= 2
	if update, ok := candidates["update"]; ok {
		intent = intent || update.ReturnType == surfaceUpdateResultType
	}
	if view, ok := candidates["view"]; ok {
		sig := checked.FuncSigs[view.Name]
		for _, paramType := range sig.ParamTypes {
			intent = intent || paramType == surfaceWindowRuntimeType
		}
	}
	if !intent {
		return nil
	}
	for _, name := range []string{"init", "update", "view"} {
		if _, ok := candidates[name]; !ok {
			return fmt.Errorf("surface app convention: entry module is missing static %s", name)
		}
	}
	blockedModules := map[string]string{
		"lib.core.block":             "Block/Morph v1 authoring",
		"lib.core.widgets":           "compatibility widgets",
		"lib.core.surface.component": "ComponentTree",
		"lib.core.component":         "ComponentTree",
		"lib.core.surface.legacy":    "surface.legacy",
		"lib.core.draw":              "manual framebuffer drawing",
	}
	directLegacyModules := make(map[string]bool)
	for _, candidate := range candidates {
		for _, importedModule := range candidate.Imports {
			if _, blocked := blockedModules[importedModule]; blocked {
				directLegacyModules[importedModule] = true
			}
		}
	}
	legacyModules := make(map[string]bool)
	for _, fn := range checked.Funcs {
		if _, blocked := blockedModules[fn.Module]; blocked {
			legacyModules[fn.Module] = true
		}
		for _, importedModule := range fn.Imports {
			if _, blocked := blockedModules[importedModule]; blocked {
				legacyModules[importedModule] = true
			}
		}
	}
	for module := range checked.GlobalsByModule {
		if _, blocked := blockedModules[module]; blocked {
			legacyModules[module] = true
		}
	}
	if len(legacyModules) > 0 {
		reportedModules := legacyModules
		if len(directLegacyModules) > 0 {
			reportedModules = directLegacyModules
		}
		ordered := make([]string, 0, len(reportedModules))
		for module := range reportedModules {
			ordered = append(ordered, module)
		}
		sort.Strings(ordered)
		module := ordered[0]
		return fmt.Errorf("surface app convention: reachable module closure includes %s, which is unavailable to Surface 2 applications; migrate %s to lib.core.scene and Morph 2 recipes", module, blockedModules[module])
	}

	initFn := candidates["init"]
	updateFn := candidates["update"]
	viewFn := candidates["view"]
	initSig := checked.FuncSigs[initFn.Name]
	updateSig := checked.FuncSigs[updateFn.Name]
	viewSig := checked.FuncSigs[viewFn.Name]
	for _, entry := range []struct {
		name string
		sig  FuncSig
	}{{"init", initSig}, {"update", updateSig}, {"view", viewSig}} {
		name := entry.name
		sig := entry.sig
		if sig.Async || sig.ThrowsType != "" {
			return fmt.Errorf("surface app convention: %s must be synchronous and non-throwing", name)
		}
		if sig.ReturnFunctionType {
			return fmt.Errorf("surface app convention: %s cannot return a function value", name)
		}
		for _, functionParam := range sig.ParamFunctionTypes {
			if functionParam {
				return fmt.Errorf("surface app convention: %s cannot accept function values", name)
			}
		}
	}

	if len(initSig.ParamTypes) != 0 {
		return fmt.Errorf("surface app convention: init must not have parameters")
	}
	stateType := initSig.ReturnType
	stateInfo, ok := checked.Types[stateType]
	if !ok || stateInfo.Kind != TypeStruct {
		return fmt.Errorf("surface app convention: init must return a concrete state struct")
	}

	if len(updateSig.ParamTypes) != 2 || updateSig.ParamTypes[0] != stateType ||
		ownershipAt(updateSig.ParamOwnership, 0) != "inout" {
		return fmt.Errorf("surface app convention: update parameter 1 must be inout %s", stateType)
	}
	actionType := ""
	if len(updateSig.ParamTypes) == 2 {
		actionType = updateSig.ParamTypes[1]
	}
	actionInfo, ok := checked.Types[actionType]
	if !ok || (actionInfo.Kind != TypeStruct && actionInfo.Kind != TypeEnum) {
		return fmt.Errorf("surface app convention: update action must be a concrete struct or enum")
	}
	if ownershipAt(updateSig.ParamOwnership, 1) != "" {
		return fmt.Errorf("surface app convention: update action must be passed by value")
	}
	if updateSig.ReturnType != surfaceUpdateResultType {
		return fmt.Errorf("surface app convention: update must return %s", surfaceUpdateResultType)
	}
	actions, actionSchema := surfaceActionRegistry(actionType, actionInfo)

	if len(viewSig.ParamTypes) != 2 || viewSig.ParamTypes[0] != stateType ||
		ownershipAt(viewSig.ParamOwnership, 0) != "borrow" {
		return fmt.Errorf("surface app convention: view parameter 1 must be borrow %s", stateType)
	}
	if len(viewSig.ParamTypes) != 2 || viewSig.ParamTypes[1] != surfaceWindowRuntimeType ||
		ownershipAt(viewSig.ParamOwnership, 1) != "inout" {
		return fmt.Errorf("surface app convention: view parameter 2 must be inout %s", surfaceWindowRuntimeType)
	}
	if viewSig.ReturnType != "i32" {
		return fmt.Errorf("surface app convention: view must return Int")
	}

	checked.SurfaceApp = &StaticSurfaceAppConvention{
		InitName: initFn.Name, UpdateName: updateFn.Name, ViewName: viewFn.Name,
		StateType: stateType, ActionType: actionType, StateSlots: stateInfo.SlotCount,
		StateSchemaSHA256:  surfaceStateSchemaSHA256(checked.Types, stateType),
		ActionSchemaSHA256: actionSchema, Actions: actions,
	}
	return nil
}

func surfaceActionRegistry(actionType string, info *TypeInfo) ([]SurfaceActionConvention, string) {
	actions := make([]SurfaceActionConvention, 0, len(info.EnumCases))
	schema := sha256.New()
	fmt.Fprintf(schema, "surface-actions-v2:%d:%s;", len(actionType), actionType)
	for _, enumCase := range info.EnumCases {
		payloadSlots := 0
		for _, slots := range enumCase.PayloadSlots {
			payloadSlots += slots
		}
		fmt.Fprintf(schema, "case:%d:%s:%d:%d;", len(enumCase.Name), enumCase.Name, enumCase.Ordinal, payloadSlots)
		for _, payloadType := range enumCase.PayloadTypes {
			fmt.Fprintf(schema, "payload:%d:%s;", len(payloadType), payloadType)
		}
		actions = append(actions, SurfaceActionConvention{
			Name: enumCase.Name, Ordinal: enumCase.Ordinal, PayloadSlots: payloadSlots,
			IDHi: surfaceActionNamespace,
			IDLo: enumCase.Ordinal + 1,
		})
	}
	return actions, hex.EncodeToString(schema.Sum(nil))
}

func surfaceStateSchemaSHA256(types map[string]*TypeInfo, root string) string {
	digest := sha256.New()
	visited := make(map[string]bool)
	writeSurfaceSchemaType(digest, types, root, visited)
	return hex.EncodeToString(digest.Sum(nil))
}

func writeSurfaceSchemaType(out hash.Hash, types map[string]*TypeInfo, name string, visited map[string]bool) {
	fmt.Fprintf(out, "type:%d:%s;", len(name), name)
	if visited[name] {
		fmt.Fprint(out, "ref;")
		return
	}
	visited[name] = true
	info, ok := types[name]
	if !ok || info == nil {
		fmt.Fprint(out, "primitive;")
		return
	}
	fmt.Fprintf(out, "kind:%d;slots:%d;repr:%d:%s;", info.Kind, info.SlotCount, len(info.Repr), info.Repr)
	for _, field := range info.Fields {
		fmt.Fprintf(out, "field:%d:%s:%d:%d;", len(field.Name), field.Name, field.Offset, field.SlotCount)
		writeSurfaceSchemaType(out, types, field.TypeName, visited)
	}
	if info.ElemType != "" {
		fmt.Fprintf(out, "array:%d;", info.ArrayLen)
		writeSurfaceSchemaType(out, types, info.ElemType, visited)
	}
	for _, enumCase := range info.EnumCases {
		fmt.Fprintf(out, "case:%d:%s:%d:%d;", len(enumCase.Name), enumCase.Name, enumCase.Ordinal, enumCase.SlotCount)
		for _, payload := range enumCase.PayloadTypes {
			writeSurfaceSchemaType(out, types, payload, visited)
		}
	}
}
