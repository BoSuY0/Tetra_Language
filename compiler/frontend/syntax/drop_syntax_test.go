package frontend

import "testing"

func TestParseDropStatementUsesContextualKeyword(t *testing.T) {
	file, err := ParseFile([]byte(`func main() -> Int:
    let value: Int = 1
    drop(value)
    return 0
`), "drop_statement.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if len(file.Funcs) != 1 || len(file.Funcs[0].Body) != 3 {
		t.Fatalf("parsed functions/body = %d/%d, want 1/3", len(file.Funcs), len(file.Funcs[0].Body))
	}
	drop, ok := file.Funcs[0].Body[1].(*DropStmt)
	if !ok {
		t.Fatalf("body[1] = %T, want *DropStmt", file.Funcs[0].Body[1])
	}
	value, ok := drop.Value.(*IdentExpr)
	if !ok || value.Name != "value" {
		t.Fatalf("drop value = %#v, want identifier value", drop.Value)
	}
}

func TestDropIdentifierRemainsValidEnumCase(t *testing.T) {
	file, err := ParseFile([]byte(`enum Route:
    case drop

func main() -> Int:
    let route: Route = Route.drop
    return 0
`), "drop_enum_case.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if len(file.Enums) != 1 || len(file.Enums[0].Cases) != 1 {
		t.Fatalf("parsed enums/cases = %d/%d, want 1/1", len(file.Enums), len(file.Enums[0].Cases))
	}
	if file.Enums[0].Cases[0].Name != "drop" {
		t.Fatalf("enum case = %q, want drop", file.Enums[0].Cases[0].Name)
	}
}
