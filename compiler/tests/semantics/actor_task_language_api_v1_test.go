package compiler_test

import (
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/testkit"
)

func TestTypeActorTaskLanguageContractIsExactAndDigestBound(t *testing.T) {
	t.Parallel()
	contract := semantics.ActorTaskLanguageContractV1()
	if contract.Schema != "tetra.actor.language.source-api.v1" {
		t.Fatalf("schema = %q", contract.Schema)
	}
	if contract.Digest != "fef7f0078340c658d53312ce1fbc96fe48bfb09e9e1fc390f6ca85d04cf41301" {
		t.Fatalf("source API digest = %q", contract.Digest)
	}
	for _, name := range []string{
		"ActorRef<M>",
		"ActorEntry<S,M>",
		"TaskScope<'scope>",
		"Task<'scope,E>",
		"TaskEntry<P,E>",
		"Instant",
	} {
		decl, ok := contract.OpaqueTypes[name]
		if !ok || !decl.Opaque || !decl.CompilerOwned {
			t.Fatalf("opaque declaration %q = %#v", name, decl)
		}
	}
	if !contract.OpaqueTypes["ActorRef<M>"].Invariant["M"] ||
		!contract.OpaqueTypes["Task<'scope,E>"].Invariant["E"] {
		t.Fatalf("phantom invariance missing: %#v", contract.OpaqueTypes)
	}
	if contract.OpaqueTypes["TaskScope<'scope>"].Sendable ||
		contract.OpaqueTypes["Task<'scope,E>"].Sendable ||
		!contract.OpaqueTypes["TaskScope<'scope>"].Affine ||
		!contract.OpaqueTypes["Task<'scope,E>"].Affine {
		t.Fatalf("Task/TaskScope ownership metadata = %#v", contract.OpaqueTypes)
	}
	if got := contract.Enums["SendResult<M>"].Cases[1].Payloads; len(got) != 3 ||
		got[0] != "SendFailure" || got[1] != "Int" || got[2] != "M" {
		t.Fatalf("SendResult.not_sent payload = %#v", got)
	}
	if got := contract.Enums["TaskJoinResult<'scope,E>"].Cases[1].Payloads; len(got) != 3 ||
		got[2] != "Task<'scope,E>" {
		t.Fatalf("TaskJoinResult.transfer_blocked payload = %#v", got)
	}
	if contract.TaskScopeErrorParameterized {
		t.Fatalf("TaskScope must not be parameterized by E")
	}
}

func TestTypeActorRefAndTaskPhantomsAreInvariant(t *testing.T) {
	t.Parallel()
	testkit.RequireCheckOK(t, `
struct Ping:
    value: Int

struct Pong:
    value: Int

func keep(ref: ActorRef<Ping>, task: Task<Ping>) -> Int:
    let same_ref: ActorRef<Ping> = ref
    let same_task: Task<Ping> = task
    return 0

func main() -> Int:
    return 0
`)
	testkit.RequireCheckErrorContains(t, `
struct Ping:
    value: Int

struct Pong:
    value: Int

func wrong(ref: ActorRef<Ping>) -> Int:
    let other: ActorRef<Pong> = ref
    return 0

func main() -> Int:
    return 0
`, "invariant ActorRef message type mismatch")
	testkit.RequireCheckErrorContains(t, `
struct Ping:
    value: Int

struct Pong:
    value: Int

func wrong(task: Task<Ping>) -> Int:
    let other: Task<Pong> = task
    return 0

func main() -> Int:
    return 0
`, "invariant Task error type mismatch")
}

func TestTypeActorTaskResultSumsReturnEveryOwner(t *testing.T) {
	t.Parallel()
	prog, err := compiler.Parse([]byte(`
struct Message:
    value: Int

func inspect_send(result: SendResult<Message>) -> Int:
    return 0

func inspect_join(result: TaskJoinResult<Message>) -> Int:
    return 0

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := compiler.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	send := checked.Types["SendResult<Message>"]
	if send == nil || !send.OwnerReturnSum || len(send.EnumCases) != 3 {
		t.Fatalf("SendResult<Message> = %#v", send)
	}
	if payloads := send.CaseMap["not_sent"].PayloadTypes; len(payloads) != 3 ||
		payloads[2] != "Message" {
		t.Fatalf("not_sent payloads = %#v", payloads)
	}
	if payloads := send.CaseMap["delivery_indeterminate"].PayloadTypes; len(payloads) != 1 ||
		payloads[0] != "Message" {
		t.Fatalf("delivery_indeterminate payloads = %#v", payloads)
	}
	join := checked.Types["TaskJoinResult<Message>"]
	if join == nil || !join.OwnerReturnSum {
		t.Fatalf("TaskJoinResult<Message> = %#v", join)
	}
	if payloads := join.CaseMap["transfer_blocked"].PayloadTypes; len(payloads) != 3 ||
		payloads[2] != "Task<Message>" {
		t.Fatalf("transfer_blocked payloads = %#v", payloads)
	}
}

func TestTypeActorTaskAllFrozenResultSumsAreMaterialized(t *testing.T) {
	t.Parallel()
	prog, err := compiler.Parse([]byte(`
struct State:
    value: Int

struct Message:
    value: Int

struct Payload:
    value: Int

struct TaskError:
    value: Int

func inspect(
    actor_spawn: ActorSpawnResult<State, Message>,
    receive: ReceiveResult<Message>,
    scope_open: TaskScopeOpenResult,
    task_spawn: TaskPayloadSpawnResult<Payload, TaskError>,
    task_result: TaskResult<TaskError>,
    join: TaskJoinResult<TaskError>,
    join_until: TaskJoinUntilResult<TaskError>,
    poll: TaskPollResult<TaskError>,
    cancel_request: TaskCancelRequestResult,
    checkpoint: TaskCheckpoint,
    scope_exit: TaskScopeExit
) -> Int:
    return 0

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := compiler.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	assertCases := func(typeName string, want map[string][]string) {
		t.Helper()
		info := checked.Types[typeName]
		if info == nil {
			t.Fatalf("missing %s", typeName)
		}
		if !info.CompilerOwned {
			t.Fatalf("%s is not compiler-owned: %#v", typeName, info)
		}
		if len(info.CaseMap) != len(want) {
			t.Fatalf(
				"%s case count = %d, want %d: %#v",
				typeName,
				len(info.CaseMap),
				len(want),
				info.CaseMap,
			)
		}
		for name, payloads := range want {
			got, ok := info.CaseMap[name]
			if !ok {
				t.Fatalf("%s missing case %s", typeName, name)
			}
			if len(got.PayloadTypes) != len(payloads) {
				t.Fatalf(
					"%s.%s payloads = %#v, want %#v",
					typeName,
					name,
					got.PayloadTypes,
					payloads,
				)
			}
			for i := range payloads {
				if got.PayloadTypes[i] != payloads[i] {
					t.Fatalf(
						"%s.%s payloads = %#v, want %#v",
						typeName,
						name,
						got.PayloadTypes,
						payloads,
					)
				}
			}
		}
	}
	assertCases("ActorSpawnResult<State,Message>", map[string][]string{
		"spawned": {"ActorRef<Message>"},
		"failed":  {"ActorSpawnFailure", "i32", "State"},
	})
	assertCases("ReceiveResult<Message>", map[string][]string{
		"received": {"Message"}, "canceled": nil, "shutdown": nil, "timed_out": nil,
	})
	assertCases("TaskScopeOpenResult", map[string][]string{
		"opened": {"TaskScope"}, "failed": {"TaskScopeOpenFailure"},
	})
	assertCases("TaskPayloadSpawnResult<Payload,TaskError>", map[string][]string{
		"spawned": {"Task<TaskError>"},
		"failed":  {"TaskSpawnFailure", "i32", "Payload"},
	})
	assertCases("TaskResult<TaskError>", map[string][]string{
		"success": {"i32"}, "error": {"i32", "TaskError"}, "canceled": {"TaskCancelCause"},
	})
	assertCases("TaskJoinUntilResult<TaskError>", map[string][]string{
		"completed":               {"TaskResult<TaskError>"},
		"timed_out":               {"Task<TaskError>"},
		"wait_resource_exhausted": {"Task<TaskError>"},
		"transfer_blocked":        {"TaskTransferFailure", "i32", "Task<TaskError>"},
	})
	assertCases("TaskPollResult<TaskError>", map[string][]string{
		"completed":        {"TaskResult<TaskError>"},
		"pending":          {"Task<TaskError>"},
		"transfer_blocked": {"TaskTransferFailure", "i32", "Task<TaskError>"},
	})
	assertCases("TaskCancelRequestResult", map[string][]string{
		"requested": nil, "already_requested": {"TaskCancelCause"}, "already_drained": nil,
	})
	assertCases("TaskCheckpoint", map[string][]string{
		"active": nil, "canceled": {"TaskCancelCause"},
	})
	assertCases("TaskScopeExit", map[string][]string{
		"drained": nil, "canceled": {"TaskCancelCause"},
	})
	causes := checked.Types["TaskCancelCause"]
	if causes == nil || causes.CaseMap["requested"].Ordinal != 1 ||
		causes.CaseMap["runtime_shutdown"].Ordinal != 7 {
		t.Fatalf("TaskCancelCause ordinals = %#v", causes)
	}
}

func TestTypeActorStateDescriptorIsTypedAndNotEightSlotCapped(t *testing.T) {
	t.Parallel()
	prog, err := compiler.Parse([]byte(`
actor Worker:
    var s0: Int = 0
    var s1: Int = 1
    var s2: Int = 2
    var s3: Int = 3
    var s4: Int = 4
    var s5: Int = 5
    var s6: Int = 6
    var s7: Int = 7
    var s8: Int = 8
    var s9: Int = 9
    var s10: Int = 10
    var s11: Int = 11
    func run() -> Int:
        return s11

func main() -> Int
uses actors:
    let _peer: actor = core.spawn("Worker.run")
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := compiler.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	var found bool
	for _, fn := range checked.Funcs {
		if fn.Name != "Worker.run" {
			continue
		}
		found = true
		if fn.ActorStateDescriptor == nil || len(fn.ActorStateDescriptor.Fields) != 12 ||
			fn.ActorStateDescriptor.Digest == "" {
			t.Fatalf("actor state descriptor = %#v", fn.ActorStateDescriptor)
		}
		sig := checked.FuncSigs[fn.Name]
		contract, err := semantics.ProjectFunctionContractV1(fn.Name, sig)
		if err != nil {
			t.Fatalf("ProjectFunctionContractV1: %v", err)
		}
		if contract.ActorTask == nil || contract.ActorTask.StateDescriptor == nil ||
			contract.ActorTask.StateDescriptor.Digest != fn.ActorStateDescriptor.Digest ||
			contract.ActorTask.SourceAPIDigest != semantics.ActorTaskSourceAPIDigestV1 {
			t.Fatalf("function Actor/Task identity = %#v", contract.ActorTask)
		}
	}
	if !found {
		t.Fatalf("missing Worker.run")
	}
}

func TestTypeActorTaskFullV1RejectsLegacyAliasMixing(t *testing.T) {
	t.Parallel()
	testkit.RequireCheckErrorContains(t, `
struct Message:
    value: Int

func mixed(new_ref: ActorRef<Message>, old_ref: actor) -> Int:
    return 0

func main() -> Int:
    return 0
`, "legacy actor/task alias is not available in a full-v1 Actor/Task type graph")
}
