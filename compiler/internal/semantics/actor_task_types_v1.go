package semantics

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics/model"
)

var actorTaskBuiltinGenericArityV1 = map[string]int{
	"ActorRef":               1,
	"ActorEntry":             2,
	"ActorSpawnResult":       2,
	"ReceiveResult":          1,
	"SendResult":             1,
	"Task":                   1,
	"Future":                 1,
	"FutureResult":           1,
	"TaskEntry":              2,
	"TaskScopeOpenResult":    0,
	"TaskPayloadSpawnResult": 2,
	"TaskResult":             1,
	"TaskJoinResult":         1,
	"TaskJoinUntilResult":    1,
	"TaskPollResult":         1,
}

func isActorTaskBuiltinGenericBaseV1(name string) bool {
	_, ok := actorTaskBuiltinGenericArityV1[name]
	return ok
}

func resolveActorTaskBuiltinTypeRefV1(
	ref *frontend.TypeRef,
	module string,
	imports map[string]string,
) (string, bool, error) {
	if ref == nil {
		return "", false, nil
	}
	base := strings.TrimSpace(ref.Name)
	if generic, _, ok := splitGenericTypeNameV1(base); ok && len(ref.TypeArgs) == 0 &&
		isActorTaskBuiltinGenericBaseV1(generic) {
		// Enum qualifiers carry their arguments in the name instead of TypeArgs.
		parsed := typeRefFromGenericTypeName(ref.At, base)
		ref = &parsed
		base = generic
	}
	arity, ok := actorTaskBuiltinGenericArityV1[base]
	if !ok {
		if base == "TaskScope" || base == "Instant" || base == ScopedThreadType {
			if len(ref.TypeArgs) != 0 {
				return "", true, fmt.Errorf(
					"%s: opaque type '%s' accepts no source type arguments",
					frontend.FormatPos(ref.At),
					base,
				)
			}
			return base, true, nil
		}
		return "", false, nil
	}
	if len(ref.TypeArgs) != arity {
		return "", true, fmt.Errorf(
			"%s: compiler-owned type '%s' expects %d type argument(s), got %d",
			frontend.FormatPos(ref.At),
			base,
			arity,
			len(ref.TypeArgs),
		)
	}
	args := make([]string, len(ref.TypeArgs))
	for i := range ref.TypeArgs {
		name, err := resolveTypeName(&ref.TypeArgs[i], module, imports)
		if err != nil {
			return "", true, err
		}
		args[i] = name
	}
	if len(args) == 0 {
		return base, true, nil
	}
	return base + "<" + strings.Join(args, ",") + ">", true, nil
}

func ensureBuiltinActorTaskTypeInfoV1(
	name string,
	types map[string]*TypeInfo,
	resolve func(string) (*TypeInfo, error),
) (*TypeInfo, bool, error) {
	base, args, ok := splitGenericTypeNameV1(name)
	if !ok {
		base = name
	}
	if base == "TaskScope" || base == "Instant" {
		info := opaqueActorTaskTypeInfoV1(name, base, nil)
		types[name] = info
		return info, true, nil
	}
	if _, known := actorTaskBuiltinGenericArityV1[base]; !known {
		return nil, false, nil
	}
	want := actorTaskBuiltinGenericArityV1[base]
	if len(args) != want {
		return nil, true, fmt.Errorf(
			"compiler-owned type '%s' expects %d type argument(s), got %d",
			base,
			want,
			len(args),
		)
	}
	for _, arg := range args {
		if _, err := resolve(arg); err != nil {
			return nil, true, err
		}
	}
	if base == "ActorRef" || base == "ActorEntry" || base == "Task" ||
		base == "TaskEntry" || base == "Future" {
		info := opaqueActorTaskTypeInfoV1(name, base, args)
		types[name] = info
		return info, true, nil
	}
	info, err := actorTaskResultTypeInfoV1(name, base, args, types, resolve)
	if err != nil {
		return nil, true, err
	}
	types[name] = info
	return info, true, nil
}

func opaqueActorTaskTypeInfoV1(name, base string, args []string) *TypeInfo {
	slots := 1
	affine := false
	sendable := false
	hiddenLifetimeParams := 0
	scopeSubordinate := false
	switch base {
	case "ActorRef":
		slots = 2
	case "Task":
		slots = 2
		affine = true
		hiddenLifetimeParams = 1
		scopeSubordinate = true
	case "TaskScope":
		slots = 2
		affine = true
		hiddenLifetimeParams = 1
	case "Future":
		hiddenLifetimeParams = 1
		scopeSubordinate = true
	}
	return &TypeInfo{
		Name:                 name,
		Kind:                 TypeOpaque,
		Public:               true,
		SlotCount:            slots,
		RuntimeOwned:         true,
		UserConstructible:    false,
		UserAssignable:       false,
		ActorSendable:        sendable,
		Opaque:               true,
		CompilerOwned:        true,
		Affine:               affine,
		HiddenLifetimeParams: hiddenLifetimeParams,
		ScopeSubordinate:     scopeSubordinate,
		PhantomArgs:          append([]string(nil), args...),
		InvariantArgs:        append([]string(nil), args...),
	}
}

type actorTaskCaseSpecV1 struct {
	name     string
	payloads []string
	ordinal  int32
}

func actorTaskResultTypeInfoV1(
	name, base string,
	args []string,
	types map[string]*TypeInfo,
	resolve func(string) (*TypeInfo, error),
) (*TypeInfo, error) {
	var cases []actorTaskCaseSpecV1
	switch base {
	case "ActorSpawnResult":
		cases = []actorTaskCaseSpecV1{
			{name: "spawned", payloads: []string{"ActorRef<" + args[1] + ">"}},
			{name: "failed", payloads: []string{"ActorSpawnFailure", "i32", args[0]}},
		}
	case "SendResult":
		cases = []actorTaskCaseSpecV1{
			{name: "sent"},
			{name: "not_sent", payloads: []string{"SendFailure", "i32", args[0]}},
			{name: "delivery_indeterminate", payloads: []string{args[0]}},
		}
	case "ReceiveResult":
		cases = []actorTaskCaseSpecV1{
			{name: "received", payloads: []string{args[0]}},
			{name: "canceled"}, {name: "shutdown"}, {name: "timed_out"},
		}
	case "TaskScopeOpenResult":
		cases = []actorTaskCaseSpecV1{
			{name: "opened", payloads: []string{"TaskScope"}},
			{name: "failed", payloads: []string{"TaskScopeOpenFailure"}},
		}
	case "FutureResult":
		cases = []actorTaskCaseSpecV1{
			{name: "ready", payloads: []string{args[0]}},
			{name: "canceled"}, {name: "timed_out"}, {name: "unavailable"},
		}
	case "TaskPayloadSpawnResult":
		cases = []actorTaskCaseSpecV1{
			{name: "spawned", payloads: []string{"Task<" + args[1] + ">"}},
			{name: "failed", payloads: []string{"TaskSpawnFailure", "i32", args[0]}},
		}
	case "TaskResult":
		cases = []actorTaskCaseSpecV1{
			{name: "success", payloads: []string{"i32"}},
			{name: "error", payloads: []string{"i32", args[0]}},
			{name: "canceled", payloads: []string{"TaskCancelCause"}},
		}
	case "TaskJoinResult":
		result := "TaskResult<" + args[0] + ">"
		task := "Task<" + args[0] + ">"
		cases = []actorTaskCaseSpecV1{
			{name: "completed", payloads: []string{result}},
			{name: "transfer_blocked", payloads: []string{"TaskTransferFailure", "i32", task}},
		}
	case "TaskJoinUntilResult":
		result := "TaskResult<" + args[0] + ">"
		task := "Task<" + args[0] + ">"
		cases = []actorTaskCaseSpecV1{
			{name: "completed", payloads: []string{result}},
			{name: "timed_out", payloads: []string{task}},
			{name: "wait_resource_exhausted", payloads: []string{task}},
			{name: "transfer_blocked", payloads: []string{"TaskTransferFailure", "i32", task}},
		}
	case "TaskPollResult":
		result := "TaskResult<" + args[0] + ">"
		task := "Task<" + args[0] + ">"
		cases = []actorTaskCaseSpecV1{
			{name: "completed", payloads: []string{result}},
			{name: "pending", payloads: []string{task}},
			{name: "transfer_blocked", payloads: []string{"TaskTransferFailure", "i32", task}},
		}
	default:
		return nil, fmt.Errorf("full-v1 Actor/Task type %q is not materialized yet", base)
	}
	caseInfos := make([]EnumCaseInfo, 0, len(cases))
	caseMap := make(map[string]EnumCaseInfo, len(cases))
	maxPayload := 0
	for ordinal, spec := range cases {
		caseOrdinal := int32(ordinal)
		if spec.ordinal != 0 {
			caseOrdinal = spec.ordinal
		}
		entry := EnumCaseInfo{
			Name:         spec.name,
			Ordinal:      caseOrdinal,
			PayloadTypes: append([]string(nil), spec.payloads...),
		}
		for _, payload := range spec.payloads {
			payloadInfo, err := resolve(payload)
			if err != nil {
				return nil, err
			}
			entry.PayloadSlots = append(entry.PayloadSlots, payloadInfo.SlotCount)
			entry.SlotCount += payloadInfo.SlotCount
		}
		if entry.SlotCount > maxPayload {
			maxPayload = entry.SlotCount
		}
		caseInfos = append(caseInfos, entry)
		caseMap[entry.Name] = entry
	}
	return &TypeInfo{
		Name:              name,
		Kind:              TypeEnum,
		Public:            true,
		SlotCount:         1 + maxPayload,
		EnumCases:         caseInfos,
		CaseMap:           caseMap,
		UserConstructible: true,
		UserAssignable:    true,
		ActorSendable:     false,
		CompilerOwned:     true,
		PhantomArgs:       append([]string(nil), args...),
		InvariantArgs:     append([]string(nil), args...),
		OwnerReturnSum:    actorTaskOwnerReturnSumV1(base),
	}, nil
}

func actorTaskOwnerReturnSumV1(base string) bool {
	switch base {
	case "ActorSpawnResult", "SendResult", "TaskPayloadSpawnResult",
		"TaskJoinResult", "TaskJoinUntilResult", "TaskPollResult":
		return true
	default:
		return false
	}
}

func installActorTaskBuiltinEnumsV1(types map[string]*TypeInfo) error {
	rows := []struct {
		name  string
		cases []actorTaskCaseSpecV1
	}{
		{name: "ActorSpawnFailure", cases: namedActorTaskCasesV1(
			"actor_limit", "state_too_large", "invalid", "resource_exhausted", "runtime_error",
		)},
		{name: "SendFailure", cases: namedActorTaskCasesV1(
			"mailbox_full", "message_too_large", "target_exited", "invalid", "stale",
			"protocol_mismatch", "resource_exhausted", "runtime_error", "canceled", "shutdown",
		)},
		{name: "TaskScopeOpenFailure", cases: namedActorTaskCasesV1(
			"owner_scope_limit", "scope_closed", "tree_descendant_limit", "depth_limit", "deadline_elapsed",
		)},
		{name: "TaskCancelCause", cases: []actorTaskCaseSpecV1{
			{name: "requested", ordinal: 1},
			{name: "deadline", ordinal: 2},
			{name: "handle_dropped", ordinal: 3},
			{name: "parent_unwind", ordinal: 4},
			{name: "parent_canceled", ordinal: 5},
			{name: "parent_exit", ordinal: 6},
			{name: "runtime_shutdown", ordinal: 7},
		}},
		{name: "TaskCancelRequestResult", cases: []actorTaskCaseSpecV1{
			{name: "requested"},
			{name: "already_requested", payloads: []string{"TaskCancelCause"}},
			{name: "already_drained"},
		}},
		{name: "TaskCheckpoint", cases: []actorTaskCaseSpecV1{
			{name: "active"},
			{name: "canceled", payloads: []string{"TaskCancelCause"}},
		}},
		{name: "TaskScopeExit", cases: []actorTaskCaseSpecV1{
			{name: "drained"},
			{name: "canceled", payloads: []string{"TaskCancelCause"}},
		}},
		{name: "TaskSpawnFailure", cases: namedActorTaskCasesV1(
			"task_limit", "payload_too_large", "result_too_large", "scope_closed",
			"scope_child_limit", "scope_tree_limit", "scope_depth_limit",
			"resource_exhausted", "runtime_error",
		)},
		{name: "TaskTransferFailure", cases: namedActorTaskCasesV1(
			"destination_budget", "destination_busy",
		)},
	}
	for _, row := range rows {
		info, err := makeActorTaskBuiltinEnumTypeInfoV1(row.name, row.cases, types)
		if err != nil {
			return err
		}
		types[row.name] = info
	}
	return nil
}

func namedActorTaskCasesV1(names ...string) []actorTaskCaseSpecV1 {
	cases := make([]actorTaskCaseSpecV1, len(names))
	for i, name := range names {
		cases[i] = actorTaskCaseSpecV1{name: name}
	}
	return cases
}

func makeActorTaskBuiltinEnumTypeInfoV1(
	name string,
	cases []actorTaskCaseSpecV1,
	types map[string]*TypeInfo,
) (*TypeInfo, error) {
	caseInfos := make([]EnumCaseInfo, 0, len(cases))
	caseMap := make(map[string]EnumCaseInfo, len(cases))
	maxPayload := 0
	for index, spec := range cases {
		ordinal := int32(index)
		if spec.ordinal != 0 {
			ordinal = spec.ordinal
		}
		entry := EnumCaseInfo{
			Name: spec.name, Ordinal: ordinal,
			PayloadTypes: append([]string(nil), spec.payloads...),
		}
		for _, payload := range spec.payloads {
			payloadInfo := types[payload]
			if payloadInfo == nil {
				return nil, fmt.Errorf(
					"compiler-owned enum %s.%s references unavailable payload type %s",
					name,
					spec.name,
					payload,
				)
			}
			entry.PayloadSlots = append(entry.PayloadSlots, payloadInfo.SlotCount)
			entry.SlotCount += payloadInfo.SlotCount
		}
		if entry.SlotCount > maxPayload {
			maxPayload = entry.SlotCount
		}
		caseInfos = append(caseInfos, entry)
		caseMap[entry.Name] = entry
	}
	return &TypeInfo{
		Name: name, Kind: TypeEnum, Public: true, SlotCount: 1 + maxPayload,
		EnumCases: caseInfos, CaseMap: caseMap,
		UserConstructible: true, UserAssignable: true,
		CompilerOwned: true,
	}, nil
}

func splitGenericTypeNameV1(name string) (string, []string, bool) {
	open := strings.IndexByte(name, '<')
	if open <= 0 || !strings.HasSuffix(name, ">") {
		return "", nil, false
	}
	base := name[:open]
	body := name[open+1 : len(name)-1]
	depth := 0
	start := 0
	var args []string
	for i, r := range body {
		switch r {
		case '<':
			depth++
		case '>':
			depth--
		case ',':
			if depth == 0 {
				args = append(args, strings.TrimSpace(body[start:i]))
				start = i + 1
			}
		}
		if depth < 0 {
			return "", nil, false
		}
	}
	if depth != 0 {
		return "", nil, false
	}
	args = append(args, strings.TrimSpace(body[start:]))
	return base, args, true
}

func buildActorStateDescriptorV1(
	actor string,
	fields map[string]ActorStateField,
	types map[string]*TypeInfo,
) (ActorStateDescriptorV1, error) {
	ordered := make([]ActorStateField, 0, len(fields))
	for _, field := range fields {
		ordered = append(ordered, field)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Slot < ordered[j].Slot })
	descriptorFields := make([]ActorStateDescriptorFieldV1, 0, len(ordered))
	for _, field := range ordered {
		typeDigest, err := model.ActorStateTypeDigestV1(field.TypeName, types)
		if err != nil {
			return ActorStateDescriptorV1{}, err
		}
		descriptorFields = append(descriptorFields, ActorStateDescriptorFieldV1{
			Name: field.Name, TypeName: field.TypeName, TypeDigest: typeDigest,
			Slot: field.Slot, Slots: field.Slots,
			Mutable: field.Mutable, Const: field.Const,
		})
	}
	return model.NewActorStateDescriptorV1(actor, descriptorFields)
}

func cloneActorStateDescriptorV1(
	descriptor *ActorStateDescriptorV1,
) *ActorStateDescriptorV1 {
	if descriptor == nil {
		return nil
	}
	return model.CloneActorStateDescriptorV1(descriptor)
}

func validateNoActorTaskLegacyMixV1(funcs map[string]FuncSig) error {
	for name, sig := range funcs {
		types := append([]string(nil), sig.ParamTypes...)
		types = append(types, sig.ReturnType, sig.ThrowsType)
		full := false
		legacy := false
		for _, typeName := range types {
			if strings.HasPrefix(typeName, "ActorRef<") || strings.HasPrefix(typeName, "Task<") ||
				strings.HasPrefix(typeName, "TaskScope") || strings.HasPrefix(typeName, "SendResult<") ||
				strings.HasPrefix(typeName, "TaskJoinResult<") {
				full = true
			}
			if typeName == "actor" || typeName == "task.i32" || typeName == "task.group" {
				legacy = true
			}
		}
		if full && legacy {
			return fmt.Errorf(
				"function '%s': legacy actor/task alias is not available in a full-v1 Actor/Task type graph",
				name,
			)
		}
	}
	return nil
}
