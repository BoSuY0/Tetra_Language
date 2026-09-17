package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func checkActorStaticABISource(t *testing.T, source string) (*CheckedProgram, error) {
	t.Helper()
	program, err := frontend.Parse([]byte(source))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return Check(program)
}

func TestActorStaticABIOpaquePrelude(t *testing.T) {
	for _, tc := range []struct {
		typeName string
		slots    int
	}{
		{"ActorRef<Int>", 2}, {"ActorEntry<Int, Bool>", 1},
		{"TaskEntry<Int, Bool>", 1}, {"Instant", 1},
	} {
		t.Run(tc.typeName, func(t *testing.T) {
			source := "func echo(value: " + tc.typeName + ") -> " + tc.typeName + ":\n" +
				"    return value\nfunc main() -> Int:\n    return 0\n"
			checked, err := checkActorStaticABISource(t, source)
			if err != nil {
				t.Fatal(err)
			}
			sig := checked.FuncSigs["echo"]
			info := checked.Types[sig.ReturnType]
			if info == nil || !info.RuntimeOwned || info.UserConstructible ||
				info.ActorSendable || info.SlotCount != tc.slots || len(info.Fields) != 0 {
				t.Fatalf("not an opaque full-width type: %+v", info)
			}
			if sig.ParamSlots != tc.slots || sig.ReturnSlots != tc.slots {
				t.Fatalf("wrong opaque slot count: %+v", sig)
			}
		})
	}
}

func TestActorStaticABIPhantomInvariance(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
enum Ping:
    case value(Int)
enum Pong:
    case value(Int)
func wrong(value: ActorRef<Ping>) -> ActorRef<Pong>:
    return value
func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "ActorRef<Ping>") ||
		!strings.Contains(err.Error(), "ActorRef<Pong>") {
		t.Fatalf("phantom mismatch was not diagnosed: %v", err)
	}
}

func TestActorStaticABIPreludeArity(t *testing.T) {
	for _, name := range []string{"ActorRef", "ActorRef<Int, Int>", "ActorEntry<Int>",
		"TaskEntry", "Instant<Int>"} {
		_, err := checkActorStaticABISource(t,
			"func f(value: "+name+") -> Int:\n    return 0\n"+
				"func main() -> Int:\n    return 0\n")
		if err == nil || !strings.Contains(err.Error(), "ACTV1001") {
			t.Fatalf("arity %s: %v", name, err)
		}
	}
}

func TestActorStaticABIPreludeCannotBeRedeclared(t *testing.T) {
	for _, declaration := range []string{
		"struct ActorRef<M>:\n    value: M\n",
		"struct Instant:\n    value: Int\n",
		"enum TaskEntry:\n    case fake\n",
		"struct ActorEntry<S, M>:\n    value: S\n",
		"struct Box<ActorRef>:\n    value: ActorRef\n",
		"func f<Instant>(value: Instant) -> Instant:\n    return value\n",
	} {
		_, err := checkActorStaticABISource(t, declaration+"func main() -> Int:\n    return 0\n")
		if err == nil || !strings.Contains(err.Error(), "ACTV1002") {
			t.Fatalf("prelude redeclaration accepted: %s: %v", declaration, err)
		}
	}
}

func TestActorStaticABIOpaquePreludeWithGenericStruct(t *testing.T) {
	checked, err := checkActorStaticABISource(t, `
struct Box<T>:
    value: T
func echo(value: ActorRef<Box<Int>>) -> ActorRef<Box<Int>>:
    return value
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(checked.FuncSigs["echo"].ReturnType, "ActorRef<") {
		t.Fatal("generic rewrite erased the opaque type")
	}
}

func TestActorStaticABIOpaqueNestedAndGenericFunction(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
struct Box<T>:
    value: T
func identity<T>(value: T) -> T:
    return value
func wrap(value: ActorRef<Int>) -> Box<ActorRef<Int>>:
    return Box<ActorRef<Int>>{value: identity(value)}
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIOpaqueCannotForgeOrInspect(t *testing.T) {
	for _, body := range []string{
		"let fake: Instant = Instant{value: 1}",
		"let fake: ActorRef<Int> = ActorRef<Int>{value: 1}",
		"let raw: Int = value",
		"let raw: Int = value.generation",
	} {
		_, err := checkActorStaticABISource(t,
			"func f(value: ActorRef<Int>) -> Int:\n    "+body+
				"\n    return 0\nfunc main() -> Int:\n    return 0\n")
		if err == nil {
			t.Fatalf("opaque construction or projection accepted: %s", body)
		}
	}
}

func TestActorStaticABIOpaqueRejectsUnknownPhantom(t *testing.T) {
	_, err := checkActorStaticABISource(t,
		"func f(value: ActorRef<Missing>) -> Int:\n    return 0\n"+
			"func main() -> Int:\n    return 0\n")
	if err == nil || !strings.Contains(err.Error(), "Missing") {
		t.Fatalf("unknown phantom accepted: %v", err)
	}
}

func TestActorStaticABIInfersInvariantMessage(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
func relay<M>(value: ActorRef<M>) -> ActorRef<M>:
    return value
func echo(value: ActorRef<Int>) -> ActorRef<Int>:
    return relay(value)
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABIOpaquePayloadIsNotSendable(t *testing.T) {
	checked, err := checkActorStaticABISource(t, `
enum Envelope:
    case target(ActorRef<Int>)
struct Holder:
    value: ActorRef<Int>?
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ActorRef<i32>", "Envelope", "Holder"} {
		if typeActorTaskSendable(name, checked.Types, map[string]bool{}) {
			t.Fatalf("opaque ownership escaped through %s", name)
		}
	}
}

func TestActorStaticABIModuleQualifiedPhantoms(t *testing.T) {
	files := map[string]string{
		"left": `module left
pub enum Message:
    case value(Int)
pub func keep(value: ActorRef<Message>) -> ActorRef<Message>:
    return value
`,
		"right": `module right
pub enum Message:
    case value(Int)
`,
		"app": `module app
import left as l
import right as r
func left_ref(value: ActorRef<l.Message>) -> ActorRef<l.Message>:
    return l.keep(value)
func right_ref(value: ActorRef<r.Message>) -> ActorRef<r.Message>:
    return value
func main() -> Int:
    return 0
`,
	}
	world := &module.World{EntryModule: "app", ByModule: map[string]*frontend.FileAST{}}
	for _, name := range []string{"left", "right", "app"} {
		file, err := frontend.ParseFile([]byte(files[name]), name+".tetra")
		if err != nil {
			t.Fatal(err)
		}
		world.Files = append(world.Files, file)
		world.ByModule[name] = file
	}
	checked, err := CheckWorld(world)
	if err != nil {
		t.Fatal(err)
	}
	left := checked.FuncSigs["app.left_ref"].ReturnType
	right := checked.FuncSigs["app.right_ref"].ReturnType
	if left != "ActorRef<left.Message>" || right != "ActorRef<right.Message>" || left == right {
		t.Fatalf("module identity erased: %s, %s", left, right)
	}
}

func TestActorStaticABIPhantomDoesNotCreateStorageCycle(t *testing.T) {
	checked, err := checkActorStaticABISource(t, `
struct Message:
    reply: ActorRef<Message>
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	if checked.Types["Message"].SlotCount != 2 {
		t.Fatal("phantom argument incorrectly expanded into storage")
	}
	if typeActorTaskSendable("Message", checked.Types, map[string]bool{}) {
		t.Fatal("opaque reference escaped via recursive phantom")
	}
}
