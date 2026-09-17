package semantics

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestActorResultPreludeConstructors(t *testing.T) {
	for _, tc := range []struct{ typ, value string }{
		{"ReceiveResult<Int>", "ReceiveResult<Int>.received(42)"},
		{"SendResult<Int>", "SendResult<Int>.sent"},
		{"SendResult<Int>", "SendResult<Int>.not_sent(SendFailure.mailbox_full, 0, 42)"},
		{"ActorSpawnResult<Int,Bool>",
			"ActorSpawnResult<Int,Bool>.failed(ActorSpawnFailure.invalid, 0, 42)"},
		{"TaskResult<Int>", "TaskResult<Int>.error(-1, 42)"},
		{"TaskResult<Int>", "TaskResult<Int>.canceled(TaskCancelCause.requested)"},
		{"TaskCheckpoint", "TaskCheckpoint.canceled(TaskCancelCause.deadline)"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			_, err := checkActorStaticABISource(t,
				"func make() -> "+tc.typ+":\n    return "+tc.value+
					"\nfunc main() -> Int:\n    return 0\n")
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestActorResultPreludeExhaustiveReceive(t *testing.T) {
	source := `
func unwrap(value: ReceiveResult<Int>) -> Int:
    match value:
        case ReceiveResult<Int>.received(message):
            return message
        case ReceiveResult<Int>.canceled:
            return 1
        case ReceiveResult<Int>.shutdown:
            return 2
        case ReceiveResult<Int>.timed_out:
            return 3
func main() -> Int:
    return 0
`
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
	missing := strings.Replace(source,
		"        case ReceiveResult<Int>.timed_out:\n            return 3\n", "", 1)
	missing = strings.Replace(missing, "func main()", "    return 4\nfunc main()", 1)
	if _, err := checkActorStaticABISource(t, missing); err == nil {
		t.Fatal("missing timed_out case was accepted")
	}
}

func TestActorResultPreludeGenericConstructor(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
func wrap<M>(value: M) -> ReceiveResult<M>:
    return ReceiveResult<M>.received(value)
func make() -> ReceiveResult<Int>:
    return wrap(42)
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestActorResultOwnerArgumentsCannotBeErased(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
enum Fake:
    case value(Int)
func make() -> Fake:
    return Fake<Int>.value(42)
func main() -> Int:
    return 0
`)
	if err == nil {
		t.Fatal("generic owner arguments were erased from a nongeneric enum")
	}
}

func TestActorResultPreludeRejectsInvalidApplications(t *testing.T) {
	for _, tc := range []struct{ typ, value string }{
		{"ReceiveResult<Int>", "ReceiveResult<Bool>.received(true)"},
		{"ReceiveResult<Int>", "ReceiveResult<Int>.received(true)"},
		{"ReceiveResult<Int>", "ReceiveResult<Int>.received()"},
		{"ReceiveResult<Int>", "ReceiveResult<Int>.received<Bool>(42)"},
		{"ReceiveResult<Int>", "ReceiveResult<Int>.missing"},
		{"SendResult<Int>", "SendResult<Int>.not_sent(SendFailure.stale, 0, true)"},
		{"TaskResult<Int>", "TaskResult<Int>.error(0, true)"},
		{"TaskResult<Int>", "TaskResult<Int>.success(true)"},
		{"ActorSpawnResult<Int,Bool>",
			"ActorSpawnResult<Int,Bool>.failed(ActorSpawnFailure.invalid, 0, true)"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			_, err := checkActorStaticABISource(t,
				"func make() -> "+tc.typ+":\n    return "+tc.value+
					"\nfunc main() -> Int:\n    return 0\n")
			if err == nil {
				t.Fatal("invalid result application accepted")
			}
		})
	}
	for _, name := range []string{"ReceiveResult", "ReceiveResult<Int, Bool>",
		"ActorSpawnResult<Int>", "TaskResult", "SendFailure<Int>"} {
		_, err := checkActorStaticABISource(t,
			"func echo(value: "+name+") -> Int:\n    return 0\n"+
				"func main() -> Int:\n    return 0\n")
		if err == nil || !strings.Contains(err.Error(), "ACTV1001") {
			t.Fatalf("arity %s: %v", name, err)
		}
	}
}

func TestActorResultPreludeReservedNames(t *testing.T) {
	for _, name := range []string{"ReceiveResult", "SendFailure", "TaskResult", "TaskJoinResult"} {
		for _, declaration := range []string{
			"enum " + name + ":\n    case fake\n",
			"struct " + name + "<T>:\n    value: T\n",
			"func unused<" + name + ">(value: " + name + ") -> " + name + ":\n    return value\n",
		} {
			_, err := checkActorStaticABISource(t,
				declaration+"func main() -> Int:\n    return 0\n")
			if err == nil || !strings.Contains(err.Error(), "ACTV1002") {
				t.Fatalf("reserved name %s: %v", name, err)
			}
		}
	}
}

func TestActorResultPreludeGenericInferenceAndIndependentOwners(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
struct Box<T>:
    value: T
func identity<T>(value: T) -> T:
    return value
func wrap<M>(value: M) -> ReceiveResult<M>:
    return ReceiveResult<M>.received(value)
func integer() -> ReceiveResult<Int>:
    return wrap(42)
func boolean() -> ReceiveResult<Bool>:
    return wrap(true)
func inferred() -> ReceiveResult<Int>:
    return identity(ReceiveResult<Int>.received(42))
func nested(value: Box<Int>) -> ReceiveResult<Box<Int>>:
    return ReceiveResult<Box<Int>>.received(value)
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestActorResultPreludeGuardIsNotExhaustive(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
func read(value: TaskCheckpoint, enabled: Bool) -> Int:
    match value:
        case TaskCheckpoint.active if enabled:
            return 0
        case TaskCheckpoint.canceled(cause):
            return 1
    return 2
func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "exhaustive") {
		t.Fatalf("guarded match was treated as exhaustive: %v", err)
	}
}

// Keep the expected case sets separate from the implementation table. The
// source contract is actor_language_api_v1.md section 4, including payload order.
func TestActorResultPreludeCaseContracts(t *testing.T) {
	for _, tc := range []struct {
		name, cases string
		payloads    map[string][]string
	}{
		{"ActorSpawnFailure", "actor_limit,state_too_large,invalid," +
			"resource_exhausted,runtime_error", nil},
		{"ActorSpawnResult<Int,Bool>", "spawned,failed", map[string][]string{
			"spawned": {"ActorRef<bool>"}, "failed": {"ActorSpawnFailure", "i32", "i32"}}},
		{"ReceiveResult<Int>", "received,canceled,shutdown,timed_out", map[string][]string{
			"received": {"i32"}}},
		{"SendFailure", "mailbox_full,message_too_large,target_exited,invalid,stale," +
			"protocol_mismatch,resource_exhausted,runtime_error,canceled,shutdown", nil},
		{"SendResult<Int>", "sent,not_sent,delivery_indeterminate", map[string][]string{
			"not_sent": {"SendFailure", "i32", "i32"}, "delivery_indeterminate": {"i32"}}},
		{"TaskScopeOpenFailure", "owner_scope_limit,scope_closed,tree_descendant_limit," +
			"depth_limit,deadline_elapsed", nil},
		{"TaskCancelCause", "requested,deadline,handle_dropped,parent_unwind," +
			"parent_canceled,parent_exit,runtime_shutdown", nil},
		{"TaskCancelRequestResult", "requested,already_requested,already_drained",
			map[string][]string{"already_requested": {"TaskCancelCause"}}},
		{"TaskCheckpoint", "active,canceled", map[string][]string{"canceled": {"TaskCancelCause"}}},
		{"TaskScopeExit", "drained,canceled", map[string][]string{"canceled": {"TaskCancelCause"}}},
		{"TaskSpawnFailure", "task_limit,payload_too_large,result_too_large,scope_closed," +
			"scope_child_limit,scope_tree_limit,scope_depth_limit," +
			"resource_exhausted,runtime_error", nil},
		{"TaskResult<Int>", "success,error,canceled", map[string][]string{
			"success": {"i32"}, "error": {"i32", "i32"}, "canceled": {"TaskCancelCause"}}},
		{"TaskTransferFailure", "destination_budget,destination_busy", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checked, err := checkActorStaticABISource(t,
				"func echo(value: "+tc.name+") -> "+tc.name+":\n    return value\n"+
					"func main() -> Int:\n    return 0\n")
			if err != nil {
				t.Fatal(err)
			}
			info := checked.Types[checked.FuncSigs["echo"].ReturnType]
			var names []string
			for index, row := range info.EnumCases {
				names = append(names, row.Name)
				wantOrdinal := int32(index)
				if tc.name == "TaskCancelCause" {
					wantOrdinal++
				}
				if row.Ordinal != wantOrdinal || info.CaseMap[row.Name].Ordinal != wantOrdinal {
					t.Fatalf("%s ordinal: %d, want %d", row.Name, row.Ordinal, wantOrdinal)
				}
				if !reflect.DeepEqual(row.PayloadTypes, tc.payloads[row.Name]) {
					t.Fatalf("%s payload: %v, want %v",
						row.Name, row.PayloadTypes, tc.payloads[row.Name])
				}
			}
			if strings.Join(names, ",") != tc.cases || info.ActorResultName == "" {
				t.Fatalf("wrong result cases: %v", names)
			}
		})
	}
}

func TestActorResultPreludeModulePayloadIdentity(t *testing.T) {
	files := []string{`module messages
pub enum Message:
    case value(Int)
pub func received(value: Message) -> ReceiveResult<Message>:
    return ReceiveResult<Message>.received(value)
`, `module app
import messages as m
func make(value: m.Message) -> ReceiveResult<m.Message>:
    return m.received(value)
func direct(value: m.Message) -> ReceiveResult<m.Message>:
    return ReceiveResult<m.Message>.received(value)
func main() -> Int:
    return 0
`}
	world := &module.World{EntryModule: "app", ByModule: map[string]*frontend.FileAST{}}
	for _, source := range files {
		file, err := frontend.ParseFile([]byte(source), "module.tetra")
		if err != nil {
			t.Fatal(err)
		}
		world.Files = append(world.Files, file)
		world.ByModule[file.Module] = file
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range []string{"messages.received", "app.make", "app.direct"} {
		if got := checked.FuncSigs[fn].ReturnType; got != "ReceiveResult<messages.Message>" {
			t.Fatalf("%s erased module identity: %s", fn, got)
		}
	}
	info := checked.Types["ReceiveResult<messages.Message>"]
	if info.SlotCount != 3 || info.CaseMap["received"].SlotCount != 2 {
		t.Fatalf("user enum payload layout was not refreshed: %+v", info)
	}
}

func TestActorResultPreludeMatchExpressions(t *testing.T) {
	source := `
func unwrap(value: ReceiveResult<Int>) -> Int:
    return match value:
    case ReceiveResult<Int>.received(message):
        message
    case ReceiveResult<Int>.canceled:
        1
    case ReceiveResult<Int>.shutdown:
        2
    case ReceiveResult<Int>.timed_out:
        3
func main() -> Int:
    return 0
`
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
	missing := strings.Replace(source, "    case ReceiveResult<Int>.timed_out:\n        3\n", "", 1)
	if _, err := checkActorStaticABISource(t, missing); err == nil ||
		!strings.Contains(err.Error(), "exhaustive") {
		t.Fatalf("incomplete result match expression: %v", err)
	}
}

func TestActorResultOwnerCannotApplyToVariable(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
struct Box:
    value: Int
func read(box: Box) -> Int:
    return box<Int>.value
func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "ACTV1004") {
		t.Fatalf("variable accepted generic owner arguments: %v", err)
	}
}

func TestActorResultPreludeScopedNamesFailClosed(t *testing.T) {
	for _, name := range []string{
		"TaskScopeOpenResult", "TaskPayloadSpawnResult<Int,Int>",
		"TaskJoinResult<Int>", "TaskJoinUntilResult<Int>", "TaskPollResult<Int>",
	} {
		_, err := checkActorStaticABISource(t,
			"func use(value: "+name+") -> Int:\n    return 0\n"+
				"func main() -> Int:\n    return 0\n")
		if err == nil || !strings.Contains(err.Error(), "ACTV1003") {
			t.Fatalf("scoped result lost its hidden lifetime: %s: %v", name, err)
		}
	}
}
