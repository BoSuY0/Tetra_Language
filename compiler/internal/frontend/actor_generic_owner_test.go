package frontend

import "testing"

func TestActorGenericOwnerCallAndValue(t *testing.T) {
	for _, source := range []string{
		"ReceiveResult<Int>.received(42)",
		"SendResult<ActorRef<messages.Message>>.sent",
		"lib.Results<Int>.map<Bool>(true)",
	} {
		program, err := Parse([]byte("func main() -> Int:\n    return " + source + "\n"))
		if err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		value := program.Funcs[0].Body[0].(*ReturnStmt).Value
		var owner *TypeRef
		switch value := value.(type) {
		case *CallExpr:
			owner = value.TypeOwner
			if source == "lib.Results<Int>.map<Bool>(true)" &&
				(len(value.TypeArgs) != 1 || value.TypeArgs[0].Name != "Bool") {
				t.Fatal("call type arguments were confused with owner type arguments")
			}
		case *FieldAccessExpr:
			owner = value.TypeOwner
		default:
			t.Fatalf("generic static member became %T", value)
		}
		if owner == nil || len(owner.TypeArgs) != 1 || owner.Kind != TypeRefNamed {
			t.Fatalf("generic owner was lost: %+v", owner)
		}
	}
}

func TestActorGenericOwnerMatchPatterns(t *testing.T) {
	program, err := Parse([]byte(`
func inspect(value: ReceiveResult<Int>) -> Int:
    match value:
        case ReceiveResult<Int>.received(message):
            return message
        case ReceiveResult<Int>.canceled:
            return 0
    return 1
`))
	if err != nil {
		t.Fatal(err)
	}
	match := program.Funcs[0].Body[0].(*MatchStmt)
	payload := match.Cases[0].Pattern.(*EnumCasePatternExpr)
	empty := match.Cases[1].Pattern.(*FieldAccessExpr)
	if payload.TypeOwner == nil || empty.TypeOwner == nil ||
		payload.TypeOwner.Name != "ReceiveResult" || empty.TypeOwner.Name != "ReceiveResult" ||
		len(payload.Bindings) != 1 || payload.Bindings[0] != "message" {
		t.Fatalf("generic pattern identity lost: %+v, %+v", payload, empty)
	}
}

func TestActorGenericOwnerDoesNotConsumeRelationalOperators(t *testing.T) {
	program, err := Parse([]byte(`
func less(a: Int, b: Int) -> Bool:
    return a < b
`))
	if err != nil {
		t.Fatal(err)
	}
	value := program.Funcs[0].Body[0].(*ReturnStmt).Value
	if binary, ok := value.(*BinaryExpr); !ok || binary.Op != TokenLess {
		t.Fatalf("ordinary comparison changed: %T", value)
	}
}
