package frontend

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

type remoteShapeFieldV1 struct {
	Name   string `json:"name"`
	GoType string `json:"go_type"`
}

type remoteShapeRowV1 struct {
	TypeID    uint16               `json:"type_id"`
	Interface string               `json:"interface"`
	GoType    string               `json:"go_type"`
	Fields    []remoteShapeFieldV1 `json:"fields"`
}

type remoteProgramsV1 struct {
	FrontendASTProjection []struct {
		TypeID      uint16   `json:"type_id"`
		GoType      string   `json:"go_type"`
		Interface   string   `json:"interface"`
		ProgramRefs []string `json:"program_refs"`
	} `json:"frontend_ast_projection"`
	FrontendASTShape struct {
		Rows   []remoteShapeRowV1 `json:"rows"`
		SHA256 string             `json:"sha256"`
	} `json:"frontend_ast_shape_v1"`
	FrontendPrograms map[string]struct {
		ASTType   string `json:"ast_type"`
		ProgramID uint16 `json:"program_id"`
		Token     string `json:"token"`
	} `json:"frontend_programs"`
}

type remoteGoldensV1 struct {
	Frontend []struct {
		ProgramID  uint16   `json:"program_id"`
		ProgramRef string   `json:"program_ref"`
		ASTType    string   `json:"ast_type"`
		Chunks     []string `json:"encoded_hex_chunks"`
		Bytes      uint64   `json:"encoded_bytes"`
		SHA256     string   `json:"sha256"`
	} `json:"frontend_lowering_golden_vectors"`
}

func remoteASTTypesV1() []reflect.Type {
	return []reflect.Type{
		reflect.TypeOf(PrintStmt{}), reflect.TypeOf(ReturnStmt{}), reflect.TypeOf(ThrowStmt{}),
		reflect.TypeOf(DeferStmt{}), reflect.TypeOf(LetStmt{}), reflect.TypeOf(AssignStmt{}),
		reflect.TypeOf(IfStmt{}), reflect.TypeOf(IfLetStmt{}), reflect.TypeOf(WhileStmt{}),
		reflect.TypeOf(BreakStmt{}), reflect.TypeOf(ContinueStmt{}), reflect.TypeOf(ForRangeStmt{}),
		reflect.TypeOf(MatchStmt{}), reflect.TypeOf(DropStmt{}), reflect.TypeOf(FreeStmt{}),
		reflect.TypeOf(UnsafeStmt{}), reflect.TypeOf(IslandStmt{}), reflect.TypeOf(ExpectStmt{}),
		reflect.TypeOf(ExprStmt{}), reflect.TypeOf(MatchExpr{}), reflect.TypeOf(CatchExpr{}),
		reflect.TypeOf(NumberExpr{}), reflect.TypeOf(BoolLitExpr{}), reflect.TypeOf(NoneLitExpr{}),
		reflect.TypeOf(SomePatternExpr{}), reflect.TypeOf(EnumCasePatternExpr{}),
		reflect.TypeOf(IdentExpr{}), reflect.TypeOf(BinaryExpr{}), reflect.TypeOf(UnaryExpr{}),
		reflect.TypeOf(TryExpr{}), reflect.TypeOf(AwaitExpr{}), reflect.TypeOf(CallExpr{}),
		reflect.TypeOf(ClosureExpr{}), reflect.TypeOf(StructLitExpr{}),
		reflect.TypeOf(StringLitExpr{}), reflect.TypeOf(FieldAccessExpr{}), reflect.TypeOf(IndexExpr{}),
	}
}

func remoteTypeNameV1(value reflect.Type) string {
	if value.Kind() == reflect.Uint8 && value.Name() == "uint8" {
		return "byte"
	}
	switch value.Kind() {
	case reflect.Pointer:
		return "*" + remoteTypeNameV1(value.Elem())
	case reflect.Slice:
		return "[]" + remoteTypeNameV1(value.Elem())
	case reflect.Interface:
		return value.Name()
	default:
		if value.Name() != "" {
			return value.Name()
		}
		return value.String()
	}
}

func deriveRemoteShapeV1(types []reflect.Type) []remoteShapeRowV1 {
	rows := make([]remoteShapeRowV1, 0, len(types))
	for index, astType := range types {
		row := remoteShapeRowV1{TypeID: uint16(index + 1), GoType: astType.Name()}
		if index < 19 {
			row.Interface = "Stmt"
		} else {
			row.Interface = "Expr"
		}
		for fieldIndex := 0; fieldIndex < astType.NumField(); fieldIndex++ {
			field := astType.Field(fieldIndex)
			// Only shader lowering uses Comptime. Remote v1 represents runtime branches.
			if astType == reflect.TypeOf(IfStmt{}) && field.Name == "Comptime" &&
				field.Type == reflect.TypeOf(false) && field.Tag.Get("json") == ",omitempty" {
				continue
			}
			row.Fields = append(row.Fields, remoteShapeFieldV1{
				Name: field.Name, GoType: remoteTypeNameV1(field.Type),
			})
		}
		if astType == reflect.TypeOf(NumberExpr{}) {
			row.Fields = []remoteShapeFieldV1{{Name: "At", GoType: "Position"},
				{Name: "Value", GoType: "int32"}}
		}
		rows = append(rows, row)
	}
	return rows
}

func readRemoteJSONV1(t *testing.T, name string, target any) {
	t.Helper()
	root := filepath.Join("..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "docs", "contracts", "actors", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatal(err)
	}
}

func TestRemoteEntryProjectionCurrentASTAndGoldens(t *testing.T) {
	if field, ok := reflect.TypeOf(IfStmt{}).FieldByName("Comptime"); !ok || field.Index[0] != 4 {
		t.Fatal("shader-only IfStmt.Comptime field changed")
	}
	var programs remoteProgramsV1
	readRemoteJSONV1(t, "remote-semantic-ir-validator-programs.v1.json", &programs)
	derived := deriveRemoteShapeV1(remoteASTTypesV1())
	if !reflect.DeepEqual(derived, programs.FrontendASTShape.Rows) {
		derivedJSON, _ := json.Marshal(derived)
		frozenJSON, _ := json.Marshal(programs.FrontendASTShape.Rows)
		t.Fatalf("current AST shape differs from frozen remote projection:\ncurrent=%s\nfrozen=%s",
			derivedJSON, frozenJSON)
	}
	if len(derived) != 37 || len(programs.FrontendPrograms) != 68 ||
		len(programs.FrontendASTProjection) != 37 {
		t.Fatalf("projection closure rows=%d programs=%d projection=%d", len(derived),
			len(programs.FrontendPrograms), len(programs.FrontendASTProjection))
	}
	var goldens remoteGoldensV1
	readRemoteJSONV1(t, "remote-semantic-ir-goldens.v1.json", &goldens)
	if len(goldens.Frontend) != 68 {
		t.Fatalf("frontend golden count=%d", len(goldens.Frontend))
	}
	seen := make([]string, 0, len(goldens.Frontend))
	for _, golden := range goldens.Frontend {
		program, ok := programs.FrontendPrograms[golden.ProgramRef]
		if !ok || program.Token != golden.ProgramRef || program.ProgramID != golden.ProgramID ||
			program.ASTType != golden.ASTType {
			t.Fatalf("golden/program mismatch: %s", golden.ProgramRef)
		}
		var encoded []byte
		for _, chunk := range golden.Chunks {
			decoded, err := hex.DecodeString(chunk)
			if err != nil {
				t.Fatal(err)
			}
			encoded = append(encoded, decoded...)
		}
		if uint64(len(encoded)) != golden.Bytes || fmtDigestV1(encoded) != golden.SHA256 {
			t.Fatalf("golden reencode mismatch: %s", golden.ProgramRef)
		}
		seen = append(seen, golden.ProgramRef)
	}
	sort.Strings(seen)
	if len(seen) != len(programs.FrontendPrograms) {
		t.Fatal("frontend selector coverage mismatch")
	}
}

func fmtDigestV1(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
