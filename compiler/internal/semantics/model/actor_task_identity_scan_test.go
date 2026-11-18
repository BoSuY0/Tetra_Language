package model

import (
	"strings"
	"testing"
)

// isActorTaskTypeIdentityReferenceV1 looks for every generic name in the type
// whether or not the type holds an angle bracket, as the lookup did before
// it checked for the bracket first.
func isActorTaskTypeIdentityReferenceV1(typeName string) bool {
	trimmed := strings.TrimSpace(typeName)
	for _, generic := range actorTaskGenericTypeNamesV1 {
		if strings.Contains(trimmed, generic) {
			return true
		}
	}
	return isActorTaskTypeIdentityV1(typeName)
}

// funcSigUsesActorTaskIdentityReferenceV1 is the lookup as it was written
// before it read the signature in place: every type name of the signature is
// gathered into one list first.
func funcSigUsesActorTaskIdentityReferenceV1(sig FuncSig) bool {
	if sig.ActorStateDescriptor != nil {
		return true
	}
	types := append([]string(nil), sig.ParamTypes...)
	types = append(types, sig.ReturnType, sig.ThrowsType)
	for _, row := range sig.ParamFunctionParams {
		types = append(types, row...)
	}
	types = append(types, sig.ParamFunctionReturns...)
	types = append(types, sig.ParamFunctionThrows...)
	types = append(types, sig.ReturnFunctionParams...)
	types = append(types, sig.ReturnFunctionReturn, sig.ReturnFunctionThrows)
	for _, fieldMap := range []map[string]FunctionFieldInfo{
		sig.ReturnFunctionFields,
		sig.ReturnEnumPayloadFunctions,
		sig.ReturnEnumPayloadFields,
	} {
		for _, field := range fieldMap {
			types = append(types, field.FunctionParamTypes...)
			types = append(types, field.FunctionReturnType, field.FunctionThrowsType)
		}
	}
	for _, typeName := range types {
		if isActorTaskTypeIdentityReferenceV1(typeName) {
			return true
		}
	}
	return false
}

func TestActorTaskTypeIdentityChecksTheBracketFirst(t *testing.T) {
	// The bracket check may skip the generic names only because each of them
	// holds a bracket.
	if len(actorTaskGenericTypeNamesV1) != 13 {
		t.Fatalf("%d generic Actor/Task names, want 13", len(actorTaskGenericTypeNamesV1))
	}
	for _, generic := range actorTaskGenericTypeNamesV1 {
		if strings.Count(generic, "<") != 1 || !strings.HasSuffix(generic, "<") ||
			len(generic) < 2 {
			t.Fatalf("generic name %q does not end in its one angle bracket", generic)
		}
		for _, typeName := range []string{
			generic + "i32>", "[]" + generic + "str>", generic + "i32>?", "  " + generic + "u8> ",
			"Box<" + generic + "i32>>", "(" + generic + "i32>) -> i32", generic,
			"<" + generic + "i32>",
		} {
			if !isActorTaskTypeIdentityV1(typeName) {
				t.Fatalf("%q is not an Actor/Task type", typeName)
			}
		}
		bare := strings.TrimSuffix(generic, "<")
		for _, typeName := range []string{bare, bare + ">", "[]" + bare, bare + " <i32>"} {
			if isActorTaskTypeIdentityV1(typeName) != isActorTaskTypeIdentityReferenceV1(typeName) {
				t.Fatalf("%q: the bracket check changes the answer", typeName)
			}
		}
	}
	for typeName, want := range map[string]bool{
		"TaskScope": true, " TaskScope\t": true, "Instant": true, "SendFailure": true,
		"TaskTransferFailure": true, "ActorSpawnFailure": true, "TaskCheckpoint": true,
		"Task<i32>": true, "[]Task<i32>": true, "ActorRef<Worker>?": true,
		"Task": false, "TaskScope?": false, "[]Instant": false, "Box<i32>": false,
		"<": false, "Task <i32>": false, "task<i32>": false, "i32": false, "": false,
		"Box<TaskScope>": false, "Result<i32, SendFailure>": false,
	} {
		if got := isActorTaskTypeIdentityV1(typeName); got != want {
			t.Fatalf("Actor/Task type %q = %v, want %v", typeName, got, want)
		}
		if isActorTaskTypeIdentityReferenceV1(typeName) != want {
			t.Fatalf("Actor/Task type %q: the reference does not give %v", typeName, want)
		}
	}
}

// actorTaskSignatureSlotsForTestV1 lists every place of a signature that
// holds a type name, as a function that writes one type name there.
func actorTaskSignatureSlotsForTestV1() map[string]func(*FuncSig, string) {
	field := func(pick func(*FuncSig) map[string]FunctionFieldInfo, key, part string) func(
		*FuncSig, string,
	) {
		return func(sig *FuncSig, typeName string) {
			info := pick(sig)[key]
			switch part {
			case "param":
				info.FunctionParamTypes[1] = typeName
			case "return":
				info.FunctionReturnType = typeName
			default:
				info.FunctionThrowsType = typeName
			}
			pick(sig)[key] = info
		}
	}
	slots := map[string]func(*FuncSig, string){
		"first param":           func(s *FuncSig, n string) { s.ParamTypes[0] = n },
		"last param":            func(s *FuncSig, n string) { s.ParamTypes[2] = n },
		"return":                func(s *FuncSig, n string) { s.ReturnType = n },
		"throws":                func(s *FuncSig, n string) { s.ThrowsType = n },
		"first callback param":  func(s *FuncSig, n string) { s.ParamFunctionParams[0][0] = n },
		"last callback param":   func(s *FuncSig, n string) { s.ParamFunctionParams[2][1] = n },
		"first callback return": func(s *FuncSig, n string) { s.ParamFunctionReturns[0] = n },
		"last callback return":  func(s *FuncSig, n string) { s.ParamFunctionReturns[2] = n },
		"first callback throws": func(s *FuncSig, n string) { s.ParamFunctionThrows[0] = n },
		"last callback throws":  func(s *FuncSig, n string) { s.ParamFunctionThrows[2] = n },
		"first returned param":  func(s *FuncSig, n string) { s.ReturnFunctionParams[0] = n },
		"last returned param":   func(s *FuncSig, n string) { s.ReturnFunctionParams[1] = n },
		"returned return":       func(s *FuncSig, n string) { s.ReturnFunctionReturn = n },
		"returned throws":       func(s *FuncSig, n string) { s.ReturnFunctionThrows = n },
	}
	type fieldMap = map[string]FunctionFieldInfo
	for mapName, pick := range map[string]func(*FuncSig) fieldMap{
		"function field":        func(s *FuncSig) fieldMap { return s.ReturnFunctionFields },
		"enum payload function": func(s *FuncSig) fieldMap { return s.ReturnEnumPayloadFunctions },
		"enum payload field":    func(s *FuncSig) fieldMap { return s.ReturnEnumPayloadFields },
	} {
		for _, key := range []string{"one", "two"} {
			for _, part := range []string{"param", "return", "throws"} {
				slots[mapName+" "+key+" "+part] = field(pick, key, part)
			}
		}
	}
	return slots
}

func plainActorTaskSignatureForTestV1() *FuncSig {
	fields := func() map[string]FunctionFieldInfo {
		return map[string]FunctionFieldInfo{
			"one": {FunctionParamTypes: []string{"i32", "str"}, FunctionReturnType: "bool"},
			"two": {FunctionParamTypes: []string{"u8", "i64"}, FunctionThrowsType: "Fault"},
		}
	}
	return &FuncSig{
		ParamTypes:                 []string{"i32", "str", "[]u8"},
		ReturnType:                 "bool",
		ThrowsType:                 "Fault",
		ParamFunctionParams:        [][]string{{"i32"}, nil, {"str", "u8"}},
		ParamFunctionReturns:       []string{"i32", "", "bool"},
		ParamFunctionThrows:        []string{"", "", "Fault"},
		ReturnFunctionParams:       []string{"i32", "str"},
		ReturnFunctionReturn:       "i32",
		ReturnFunctionThrows:       "Fault",
		ReturnFunctionFields:       fields(),
		ReturnEnumPayloadFunctions: fields(),
		ReturnEnumPayloadFields:    fields(),
	}
}

// Reading the signature in place answers like gathering its type names first.
// One Actor/Task type is written to one place at a time, at every place a
// signature holds a type name, so a lookup that skips a place answers
// differently.
func TestFuncSigUsesActorTaskIdentityReadsEveryTypeInPlace(t *testing.T) {
	plain := plainActorTaskSignatureForTestV1()
	if funcSigUsesActorTaskIdentityV1(plain) || funcSigUsesActorTaskIdentityReferenceV1(*plain) {
		t.Fatal("a signature of plain types uses the Actor/Task identity")
	}
	if funcSigUsesActorTaskIdentityV1(&FuncSig{}) {
		t.Fatal("an empty signature uses the Actor/Task identity")
	}
	slots := actorTaskSignatureSlotsForTestV1()
	if len(slots) != 14+3*2*3 {
		t.Fatalf("%d type name places, want %d", len(slots), 14+3*2*3)
	}
	for place, write := range slots {
		for typeName, want := range map[string]bool{
			"Task<i32>": true, "TaskScope": true, "[]ActorRef<Worker>": true,
			"Task": false, "Box<i32>": false, "": false,
		} {
			sig := plainActorTaskSignatureForTestV1()
			write(sig, typeName)
			got := funcSigUsesActorTaskIdentityV1(sig)
			if got != want || funcSigUsesActorTaskIdentityReferenceV1(*sig) != want {
				t.Fatalf("%s holding %q: uses the identity = %v, want %v",
					place, typeName, got, want)
			}

			// The two callers follow the same answer.
			BindFuncSigActorTaskIdentityV1(sig)
			if bound := sig.ActorTaskSourceAPISchema != ""; bound != want {
				t.Fatalf("%s holding %q: bound = %v, want %v", place, typeName, bound, want)
			}
			unbound := plainActorTaskSignatureForTestV1()
			write(unbound, typeName)
			err := validateFuncSigActorTaskIdentityV1("f", *unbound)
			if (err != nil) != want ||
				(err != nil && err.Error() != "f: Actor/Task source identity is required") {
				t.Fatalf("%s holding %q: validation = %v", place, typeName, err)
			}
		}
	}

	withState := plainActorTaskSignatureForTestV1()
	withState.ActorStateDescriptor = &ActorStateDescriptorV1{}
	if !funcSigUsesActorTaskIdentityV1(withState) ||
		!funcSigUsesActorTaskIdentityReferenceV1(*withState) {
		t.Fatal("a signature with an actor state descriptor does not use the identity")
	}
}
