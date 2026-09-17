package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestActorStaticABISendTyped(t *testing.T) {
	for _, call := range []string{"send_typed(target, value)", "send_typed<Int>(target, value)"} {
		checked, err := checkActorStaticABISource(t,
			"func transmit(target: ActorRef<Int>, value: Int) -> SendResult<Int> uses actors:\n"+
				"    return "+call+"\nfunc main() -> Int:\n    return 0\n")
		if err != nil {
			t.Fatal(err)
		}
		if checked.FuncSigs["transmit"].ReturnType != "SendResult<i32>" {
			t.Fatal("send erased the full-v1 result type")
		}
		var checkedCall *frontend.CallExpr
		for _, fn := range checked.Funcs {
			if fn.Name == "transmit" {
				checkedCall = fn.Decl.Body[0].(*frontend.ReturnStmt).Value.(*frontend.CallExpr)
			}
		}
		if checkedCall == nil || checkedCall.ActorOperationV1 != 5 ||
			!strings.HasPrefix(checkedCall.Name, actorSendSymbolPrefixV1) {
			t.Fatalf("missing full-v1 operation identity: %+v", checkedCall)
		}
		sig := checked.FuncSigs[checkedCall.Name]
		if sig.ParamSlots != 3 || sig.ReturnSlots != 4 || sig.ParamTypes[0] != "ActorRef<i32>" ||
			len(sig.ParamOwnership) != 2 || sig.ParamOwnership[1] != "consume" {
			t.Fatalf("wrong logical full-v1 send signature: %+v", sig)
		}
		if err := ValidateActorExecutableABIV1(checked); err == nil {
			t.Fatal("full-v1 send could enter the legacy ABI")
		}
	}
}

func TestActorStaticABISendInvariantMessage(t *testing.T) {
	for _, call := range []string{
		"send_typed(target, true)", "send_typed<Bool>(target, true)",
		"send_typed<Int,Bool>(target, 1)",
	} {
		_, err := checkActorStaticABISource(t,
			"func transmit(target: ActorRef<Int>) -> SendResult<Int> uses actors:\n"+
				"    return "+call+"\nfunc main() -> Int:\n    return 0\n")
		if err == nil {
			t.Fatalf("invariant message mismatch accepted: %s", call)
		}
	}
}

func TestActorStaticABISendGenericAndMatch(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
func transmit<M>(target: ActorRef<M>, value: consume M) -> SendResult<M> uses actors:
    return send_typed(target, value)
func main() -> Int:
    return 0
func send(target: ActorRef<Int>) -> Int uses actors:
    let message = 42
    let result = transmit(target, message)
    match result:
        case SendResult<Int>.sent:
            return 0
        case SendResult<Int>.not_sent(reason, detail, returned):
            return returned
        case SendResult<Int>.delivery_indeterminate(returned):
            return returned
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestActorStaticABISendConsumesIsland(t *testing.T) {
	source := `
func transmit(target: ActorRef<island>, value: consume island) -> SendResult<island>
uses actors, mem:
    let result = send_typed(target, value)
    return result
func main() -> Int:
    return 0
`
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
	misuse := strings.Replace(source, "    return result", "    drop(value)\n    return result", 1)
	if _, err := checkActorStaticABISource(t, misuse); err == nil ||
		!strings.Contains(err.Error(), "consumed") {
		t.Fatalf("send did not consume the original island: %v", err)
	}
}

func TestActorStaticABISendReturnedIslandIsOwned(t *testing.T) {
	source := `
func send(target: ActorRef<island>, value: consume island) -> Int uses actors, mem:
    let result = send_typed(target, value)
    match result:
        case SendResult<island>.sent:
            return 0
        case SendResult<island>.not_sent(reason, detail, returned):
            drop(returned)
            return detail
        case SendResult<island>.delivery_indeterminate(returned):
            drop(returned)
            return 1
func main() -> Int:
    return 0
`
	if _, err := checkActorStaticABISource(t, source); err != nil {
		t.Fatal(err)
	}
	doubleDrop := strings.Replace(source, "            drop(returned)",
		"            drop(returned)\n            drop(returned)", 1)
	if _, err := checkActorStaticABISource(t, doubleDrop); err == nil ||
		!strings.Contains(err.Error(), "dropped resource") {
		t.Fatalf("returned island was not tracked as an owned value: %v", err)
	}
}

func TestActorStaticABISendRejectsOpaqueAndPointerPayloads(t *testing.T) {
	for _, message := range []string{
		"ActorRef<Int>", "Instant", "ptr", "ActorEntry<Int,Int>", "actor",
	} {
		_, err := checkActorStaticABISource(t,
			"func send(target: ActorRef<"+message+">, value: "+message+") -> Int uses actors:\n"+
				"    send_typed(target, value)\n    return 0\nfunc main() -> Int:\n    return 0\n")
		if err == nil || !strings.Contains(err.Error(), "SendableV1") {
			t.Fatalf("unsafe message %s: %v", message, err)
		}
	}
}

func TestActorStaticABISendAcceptsLargeEnumPayload(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
enum Message:
    case data(Int, Int, Int, Int, Int, Int, Int, Int, Int)
func send(target: ActorRef<Message>, value: consume Message) -> SendResult<Message> uses actors:
    return send_typed(target, value)
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatalf("legacy eight-slot limit leaked into full-v1 source checking: %v", err)
	}
}

func TestActorStaticABISendRejectsBorrowedMessage(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
func send(target: ActorRef<island>, value: borrow island) -> Int uses actors:
    send_typed(target, value)
    return 0
func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "borrow") {
		t.Fatalf("borrowed message crossed the send boundary: %v", err)
	}
}

func TestActorStaticABISendCheckedASTCanBeCheckedAgain(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func transmit(target: ActorRef<Int>, value: Int) -> SendResult<Int> uses actors:
    return send_typed(target, value)
func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := Check(program); err != nil {
			t.Fatalf("check %d lost the logical intrinsic: %v", i, err)
		}
	}
}

func TestActorStaticABISendRejectsForgedSymbol(t *testing.T) {
	name := actorSendSymbolPrefixV1 + "fake"
	_, err := checkActorStaticABISource(t,
		"func main() -> Int:\n    return "+name+"()\n")
	if err == nil || !strings.Contains(err.Error(), "ACTV1010") {
		t.Fatalf("forged compiler send symbol: %v", err)
	}
	_, err = checkActorStaticABISource(t,
		"func "+name+"() -> Int:\n    return 0\nfunc main() -> Int:\n    return 0\n")
	if err == nil || !strings.Contains(err.Error(), "ACTV1002") {
		t.Fatalf("compiler send namespace redeclared: %v", err)
	}
}

func TestActorStaticABISendLocalCallableShadow(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
func identity<T>(value: T) -> T:
    return value
func invoke(send_typed: fn(ActorRef<Int>, Int) -> Bool, target: ActorRef<Int>) -> Bool:
    return send_typed(target, 1)
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatalf("ordinary callback incorrectly became a full-v1 send: %v", err)
	}
}

func TestActorStaticABISendOwnedStringAndSlice(t *testing.T) {
	for _, message := range []string{"String", "[]u8", "Int?", "[4]Int"} {
		checked, err := checkActorStaticABISource(t,
			"func transmit(target: ActorRef<"+message+">, value: consume "+message+") -> "+
				"SendResult<"+message+"> uses actors:\n    return send_typed(target, value)\n"+
				"func main() -> Int:\n    return 0\n")
		if err != nil {
			t.Fatalf("owned message %s rejected: %v", message, err)
		}
		if message != "[]u8" {
			continue
		}
		found := false
		for name, sig := range checked.FuncSigs {
			if !strings.HasPrefix(name, actorSendSymbolPrefixV1) {
				continue
			}
			if len(sig.ParamReleaseDescriptors) != 2 || sig.ParamReleaseDescriptors[1] == nil {
				t.Fatal("owned slice send lacks an authenticated release descriptor")
			}
			for _, descriptor := range checked.ReleaseDescriptors {
				if descriptor.ID == sig.ParamReleaseDescriptors[1].DescriptorID {
					found = true
				}
			}
		}
		if !found {
			t.Fatal("owned slice send release descriptor is absent from the checked program")
		}
	}
}

func TestActorStaticABISendOwnershipCannotBeReused(t *testing.T) {
	for _, message := range []string{"String", "[]u8", "island"} {
		for _, body := range []string{
			"    let result = send_typed(target, value)\n" +
				"    send_typed(target, value)\n    return 0\n",
			"    while repeat:\n        send_typed(target, value)\n    return 0\n",
		} {
			_, err := checkActorStaticABISource(t,
				"func transmit(target: ActorRef<"+message+">, value: consume "+message+
					", repeat: Bool) -> Int uses actors:\n"+body+
					"func main() -> Int:\n    return 0\n")
			if err == nil || !strings.Contains(err.Error(), "consum") {
				t.Fatalf("reused %s owner was not rejected: %v", message, err)
			}
		}
	}
}

func TestActorStaticABISendBorrowedValuesCannotEscape(t *testing.T) {
	for _, message := range []string{"String", "[]u8", "Box"} {
		_, err := checkActorStaticABISource(t,
			"struct Box:\n    bytes: []u8\n"+
				"func transmit(target: ActorRef<"+message+">, value: borrow "+message+
				") -> SendResult<"+message+"> uses actors:\n"+
				"    return send_typed(target, value)\nfunc main() -> Int:\n    return 0\n")
		if err == nil || !strings.Contains(err.Error(), "borrow") {
			t.Fatalf("borrowed %s escaped through owning send result: %v", message, err)
		}
	}
}

func TestActorStaticABISendNestedBorrowedViewCannotEscape(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
struct Box:
    bytes: []u8
func transmit(target: ActorRef<Box>, source: borrow []u8) -> SendResult<Box> uses actors:
    let box = Box(bytes: source.borrow())
    return send_typed(target, box)
func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(), "borrow") {
		t.Fatalf("nested borrowed view escaped through owning send result: %v", err)
	}
}

func TestActorStaticABISendQualifiedMessageIdentity(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		files := map[string]string{
			"left":  "module left\npub struct Message<T>:\n    data: T\n",
			"right": "module right\npub struct Message<T>:\n    data: T\n",
			"app": `module app
import left as l
import right as r
func send_left(target: ActorRef<l.Message<Int>>, value: consume l.Message<Int>) ->
SendResult<l.Message<Int>> uses actors:
    return core.send_typed<l.Message<Int>>(target, value)
func send_right(target: ActorRef<r.Message<Int>>, value: consume r.Message<Int>) ->
SendResult<r.Message<Int>> uses actors:
    return send_typed(target, value)
func main() -> Int:
    return 0
`,
		}
		if wrong {
			files["app"] = strings.Replace(files["app"],
				"value: consume l.Message<Int>", "value: consume r.Message<Int>", 1)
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
		if wrong {
			if err == nil || !strings.Contains(err.Error(), "type mismatch") {
				t.Fatalf("distinct module message types became interchangeable: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		messages := map[string]bool{}
		for name, sig := range checked.FuncSigs {
			if strings.HasPrefix(name, actorSendSymbolPrefixV1) {
				messages[sig.ParamTypes[1]] = true
			}
		}
		if len(messages) != 2 || !messages["left.Message__T_i32"] ||
			!messages["right.Message__T_i32"] {
			t.Fatalf("qualified send identity was lost: %v", messages)
		}
	}
}

func TestActorStaticABISendRejectsSecretTaint(t *testing.T) {
	_, err := checkActorStaticABISource(t, `
func transmit(target: ActorRef<Int>, seed: Int) -> Int
uses actors, privacy
privacy:
    let token: consent.token = core.consent_token()
    let secret: secret.i32 = core.secret_seal_i32(seed, token)
    let raw: Int = core.secret_unseal_i32(secret, token)
    let result = send_typed(target, raw)
    return 0
func main() -> Int:
    return 0
`)
	if err == nil || !strings.Contains(err.Error(),
		"secret-tainted value cannot be sent through actor mailbox") {
		t.Fatalf("full-v1 intrinsic bypassed the actor privacy boundary: %v", err)
	}
}
