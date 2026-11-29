package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestGlobalOwnedImageStringV12Check(t *testing.T) {
	source := strings.Replace(
		globalWritebackSourceV10("string", true),
		"var storage: String = fresh(65536)",
		`var storage: String = "initial"`,
		1,
	)
	checked, world, err := checkGlobalRootsSourceV7(t, source, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(world.ByModule[world.EntryModule].Globals) != 1 {
		t.Fatal("construction changed the source image global")
	}
	found := false
	for _, fn := range checked.Funcs {
		if !strings.HasSuffix(fn.Name, ".main") && fn.Name != "main" {
			continue
		}
		for _, statement := range fn.Decl.Body {
			stmt, direct := statement.(*frontend.LetStmt)
			if !direct || !fn.GlobalOwnedRootsV10[stmt.Name] ||
				fn.Locals[stmt.Name].TypeName != "str" {
				continue
			}
			literal, image := stmt.Value.(*frontend.StringLitExpr)
			if image && string(literal.Value) == "initial" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("checked entry has no exact image String process-root let")
	}
}
