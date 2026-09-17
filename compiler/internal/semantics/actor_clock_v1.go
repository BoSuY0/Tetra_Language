package semantics

func actorClockBuiltinV1(name string) (string, bool) {
	switch name {
	case "monotonic_now", "core.monotonic_now":
		return "core.monotonic_now", true
	case "instant_after_ms", "core.instant_after_ms":
		return "core.instant_after_ms", true
	}
	return "", false
}

// Register only a used intrinsic. Unused static-only types must not enter the
// legacy module-cache ABI. Executable use still requires full-v1 lowering.
func ensureActorClockBuiltinV1(
	name string, locals map[string]LocalInfo, globals map[string]GlobalInfo,
	funcs map[string]FuncSig, types map[string]*TypeInfo,
) error {
	if _, shadowed := locals[name]; shadowed {
		return nil
	}
	if _, shadowed := globals[name]; shadowed {
		return nil
	}
	resolved, known := actorClockBuiltinV1(name)
	if !known {
		return nil
	}
	if _, present := funcs[resolved]; present {
		return nil
	}
	spec := funcSigSpec{
		Public: true, ReturnType: "Instant", ReturnSlots: 1,
		ReturnRegionParam: regionNone, ReturnResourceParam: regionNone,
		Effects: []string{"runtime"},
	}
	if resolved == "core.instant_after_ms" {
		spec.ParamNames = []string{"delay"}
		spec.ParamTypes = []string{"i32"}
		spec.ParamSlots = 1
		spec.ReturnType = "Instant?"
		spec.ReturnSlots = 2
	}
	if _, err := ensureTypeInfo(spec.ReturnType, types); err != nil {
		return err
	}
	sig, err := buildBuiltinFuncSig(resolved, spec, types)
	if err != nil {
		return err
	}
	funcs[resolved] = sig
	return nil
}
