package semantics

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics/model"
)

// The guarded enum frame checks skip a walk over a function when no refusal
// of that walk can apply to it. The functions below are the same checks with
// no such skip. Each test requires the same answer from both.

func heapEnumFrameTypeUngatedV10c(name string, types map[string]*TypeInfo) bool {
	if heapEnumFrameTypeV12(name, types) {
		return true
	}
	info := types[name]
	if info == nil || info.Kind != TypeEnum {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if !(ownedAllocationSliceType(leaf.TypeName) || ownedStringLeafV7(leaf.TypeName, types)) ||
			len(leaf.Guards) != 1 || leaf.Guards[0].Path != "" || leaf.Guards[0].Offset != 0 {
			return false
		}
	}
	return true
}

func heapEnumFrameRootUngatedV10c(fn CheckedFunc, name string, types map[string]*TypeInfo) bool {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 || fn.Decl == nil ||
		fn.Async || fn.ThrowsType != "" || fn.Decl.Async || fn.Decl.HasThrows || fn.Decl.Closure {
		return false
	}
	root, _, _ := strings.Cut(name, "$overwrite")
	if strings.HasPrefix(root, "$enumFrameV10c_") {
		return heapEnumFrameTypeUngatedV10c(fn.Locals[root].TypeName, types)
	}
	return heapEnumFrameDeclarationsV10c(fn.Decl)[root] != nil &&
		heapEnumFrameTypeUngatedV10c(fn.Locals[root].TypeName, types)
}

func checkHeapEnumFrameConstructorsUngatedV10c(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) error {
	roots := map[string]string{}
	for name, decl := range heapEnumFrameDeclarationsV10c(fn) {
		typeName, _ := resolveTypeName(&decl.Type, module, imports)
		if heapEnumFrameTypeUngatedV10c(typeName, types) {
			roots[name] = typeName
		}
	}
	_, err := rewriteGlobalNodesV7(fn.Body, func(raw any) (any, error) {
		var name string
		var value frontend.Expr
		switch stmt := raw.(type) {
		case *frontend.LetStmt:
			name, value = stmt.Name, stmt.Value
		case *frontend.AssignStmt:
			if id, named := stmt.Target.(*frontend.IdentExpr); named {
				name, value = id.Name, stmt.Value
			}
		}
		typeName := roots[name]
		if typeName == "" || value == nil {
			return raw, nil
		}
		if id, named := value.(*frontend.IdentExpr); named &&
			(strings.HasPrefix(id.Name, "$enumFrameV10c_") || roots[id.Name] == typeName) {
			return raw, nil
		}
		call, direct := value.(*frontend.CallExpr)
		if field, constant := value.(*frontend.FieldAccessExpr); constant {
			path, _ := resourcePathForExpr(field)
			call, direct = &frontend.CallExpr{Name: path, At: field.At}, true
		}
		if !direct || !heapEnumCaseConstructorV10c(call, typeName, types, module, imports) {
			return nil, ownershipDiagnosticf(value.Pos(),
				"guarded enum frame requires a direct case constructor or another guarded frame; "+
					"producer and borrowed roots need a whole-generation proof")
		}
		return raw, nil
	})
	return err
}

func validateHeapEnumFrameMovesUngatedV10c(
	fn *frontend.FuncDecl, locals map[string]LocalInfo, types map[string]*TypeInfo,
	state *regionState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 || fn == nil {
		return nil
	}
	if facts := state.heapEnumFrameFactsV10c; facts != nil && facts.err != nil {
		return facts.err
	}
	checked := CheckedFunc{Decl: fn, Locals: locals, ExplicitMemoryRuntimeV2: true,
		CanonicalAggregateReleaseV1: state.canonicalAggregateReleaseV1,
		Async:                       fn.Async}
	if state.sumPayloadMovesV3 != nil {
		for arm, fact := range state.sumPayloadMovesV3.match {
			if fact.PartiallyConsumed &&
				heapEnumFrameRootUngatedV10c(checked, fact.Scrutinee, types) {
				return ownershipDiagnosticf(arm.At,
					"guarded enum frame payload move requires partial-root drop-state proof")
			}
		}
		for arm, fact := range state.sumPayloadMovesV3.ifLet {
			if fact.PartiallyConsumed &&
				heapEnumFrameRootUngatedV10c(checked, fact.Scrutinee, types) {
				return ownershipDiagnosticf(arm.At,
					"guarded enum frame payload move requires partial-root drop-state proof")
			}
		}
	}
	_, err := rewriteGlobalNodesV7(fn.Body, func(raw any) (any, error) {
		var value frontend.Expr
		switch stmt := raw.(type) {
		case *frontend.ReturnStmt:
			value = stmt.Value
		case *frontend.DropStmt:
			value = stmt.Value
		}
		if id, named := value.(*frontend.IdentExpr); named &&
			heapEnumFrameRootUngatedV10c(checked, id.Name, types) {
			return nil, ownershipDiagnosticf(value.Pos(),
				"guarded enum frame return or explicit drop requires its whole-root exit proof")
		}
		return raw, nil
	})
	return err
}

func rejectEmptyGuardedStringReadUngatedV10(expr frontend.Expr, empty map[string]bool) error {
	_, err := rewriteGlobalNodesV7(expr, func(node any) (any, error) {
		if id, named := node.(*frontend.IdentExpr); named && empty[id.Name] {
			return nil, ownershipDiagnosticf(id.At,
				"guarded String aggregate read after none requires a multi-slot "+
					"empty-generation alias proof; use none as the final frame operation")
		}
		return node, nil
	})
	return err
}

const heapEnumFrameGatePacketV10c = `enum Packet:
    case bytes([]u8)
    case empty
`

// heapEnumFrameGateSourcesV10c are checked programs: with frame roots, with an
// enum that is no frame type, and with no enum at all.
var heapEnumFrameGateSourcesV10c = map[string]string{
	"nested frames":     heapEnumNestedFrameV12,
	"collection frames": heapEnumRecursiveCollectionFrameV12,
	"packet root": heapEnumFrameGatePacketV10c + `func main() -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(8))
    if true:
        value = Packet.empty
    return 0
`,
	"plain enum": `enum Color:
    case red
    case code(Int)
func pick(flag: Bool) -> Int:
    var color: Color = Color.red
    if flag:
        color = Color.code(3)
    match color:
    case Color.red:
        return 0
    case Color.code(value):
        return value
func main() -> Int:
    return pick(false)
`,
	"no enum": `struct Box:
    text: String
func size(xs: borrow []u8) -> Int:
    return xs.len
func main() -> Int uses alloc, mem:
    var total: Int = 0
    let bytes: []u8 = core.make_u8(8)
    let box: Box = Box(text: "abc".copy())
    var i: Int = 0
    while i < 3:
        total = total + size(bytes)
        i = i + 1
    return total - 24 + box.text.len - 3
`,
}

func heapEnumFrameGateProgramsV10c(t *testing.T) map[string]*CheckedProgram {
	t.Helper()
	programs := map[string]*CheckedProgram{}
	for name, source := range heapEnumFrameGateSourcesV10c {
		programs[name] = checkHeapEnumFrameSourceV12(t, source)
	}
	return programs
}

// heapEnumFrameGateEmptyNameTypesV10c returns the types of the program with no
// enum plus a frame enum under the empty name: the type name of a local that
// does not exist.
func heapEnumFrameGateEmptyNameTypesV10c(programs map[string]*CheckedProgram) map[string]*TypeInfo {
	types := maps.Clone(programs["no enum"].Types)
	types[""] = programs["packet root"].Types["Packet"]
	return types
}

func heapEnumFrameGateSameErrorV10c(t *testing.T, what string, got, want error) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: %v, want %v", what, got, want)
	}
}

func TestHeapEnumFrameTypeMatchesUngatedV10c(t *testing.T) {
	programs := heapEnumFrameGateProgramsV10c(t)
	frames, otherEnums, others := 0, 0, 0
	check := func(where, name string, types map[string]*TypeInfo) {
		want := heapEnumFrameTypeUngatedV10c(name, types)
		if got := heapEnumFrameTypeV10c(name, types); got != want {
			t.Fatalf("%s: frame type %q = %v, want %v", where, name, got, want)
		}
		enum := heapEnumFrameCandidateTypeV10c(name, types)
		if want && !enum {
			t.Fatalf("%s: frame type %q is no candidate", where, name)
		}
		if info := types[name]; enum != (info != nil && info.Kind == TypeEnum) {
			t.Fatalf("%s: candidate %q = %v", where, name, enum)
		}
		switch {
		case want:
			frames++
		case enum:
			otherEnums++
		default:
			others++
		}
	}
	extra := []string{"", "str", "String", "[]u8", "str?", "island", "Int", "missing", "[]Packet"}
	for where, program := range programs {
		for name := range program.Types {
			check(where, name, program.Types)
		}
		for _, name := range extra {
			check(where, name, program.Types)
		}
		for _, fn := range program.Funcs {
			for _, local := range fn.Locals {
				check(where, local.TypeName, program.Types)
			}
		}
	}
	emptyName := heapEnumFrameGateEmptyNameTypesV10c(programs)
	if !heapEnumFrameTypeUngatedV10c("", emptyName) {
		t.Fatal("the frame enum under the empty name is no frame type")
	}
	check("empty name", "", emptyName)
	// A struct that holds only a frame enum has the leaves and the guard of
	// that enum. It is still no frame type: the root of a frame is an enum.
	wrapped := maps.Clone(programs["packet root"].Types)
	wrapped["Wrap"] = &TypeInfo{Kind: TypeStruct, Fields: []FieldInfo{{TypeName: "Packet"}}}
	enumLeaves, _ := OwnedReleaseGuardedLeavesV2("Packet", wrapped)
	structLeaves, supported := OwnedReleaseGuardedLeavesV2("Wrap", wrapped)
	if !supported || len(structLeaves) == 0 || !reflect.DeepEqual(structLeaves, enumLeaves) {
		t.Fatalf("leaves of the struct %+v, of its enum %+v", structLeaves, enumLeaves)
	}
	if !heapEnumFrameTypeUngatedV10c("Packet", wrapped) ||
		heapEnumFrameTypeUngatedV10c("Wrap", wrapped) {
		t.Fatal("the enum is no frame type, or the struct around it is one")
	}
	check("wrapped", "Packet", wrapped)
	check("wrapped", "Wrap", wrapped)
	if frames < 5 || otherEnums < 1 || others < 20 {
		t.Fatalf("%d frame types, %d other enums, %d other names", frames, otherEnums, others)
	}
}

// heapEnumFrameGateLanesV10c returns fn and every change to it that takes it
// out of the lane of guarded enum frames, one condition at a time.
func heapEnumFrameGateLanesV10c(fn CheckedFunc) []CheckedFunc {
	lanes := []CheckedFunc{fn}
	change := func(apply func(*CheckedFunc)) {
		changed := fn
		apply(&changed)
		lanes = append(lanes, changed)
	}
	change(func(fn *CheckedFunc) { fn.ExplicitMemoryRuntimeV2 = false })
	change(func(fn *CheckedFunc) { fn.CanonicalAggregateReleaseV1 = false })
	change(func(fn *CheckedFunc) { fn.Async = true })
	change(func(fn *CheckedFunc) { fn.ThrowsType = "Failure" })
	change(func(fn *CheckedFunc) { fn.Decl = nil })
	if fn.Decl != nil {
		decl := func(apply func(*frontend.FuncDecl)) {
			change(func(fn *CheckedFunc) {
				changed := *fn.Decl
				apply(&changed)
				fn.Decl = &changed
			})
		}
		decl(func(decl *frontend.FuncDecl) { decl.Async = true })
		decl(func(decl *frontend.FuncDecl) { decl.HasThrows = true })
		decl(func(decl *frontend.FuncDecl) { decl.Closure = true })
	}
	return lanes
}

func heapEnumFrameGateNamesV10c(fn CheckedFunc) []string {
	names := []string{"", "missing", "$enumFrameV10c_missing", "$enumFrameV10c_missing$overwrite"}
	for name := range fn.Locals {
		names = append(names, name, name+"$overwrite", name+"$overwrite$overwrite")
	}
	slices.Sort(names)
	return names
}

func TestHeapEnumFrameRootMatchesUngatedV10c(t *testing.T) {
	programs := heapEnumFrameGateProgramsV10c(t)
	roots, impossible, possibleWithoutRoot, outOfLane, emptyNameRoots := 0, 0, 0, 0, 0
	check := func(where string, fn CheckedFunc, types map[string]*TypeInfo) {
		for index, lane := range heapEnumFrameGateLanesV10c(fn) {
			possible := heapEnumFrameRootPossibleV10c(lane, types)
			any := false
			for _, name := range heapEnumFrameGateNamesV10c(fn) {
				want := heapEnumFrameRootUngatedV10c(lane, name, types)
				if got := HeapEnumFrameRootV10c(lane, name, types); got != want {
					t.Fatalf("%s: %s lane %d: root %q = %v, want %v",
						where, fn.Name, index, name, got, want)
				}
				if want && !possible {
					t.Fatalf("%s: %s lane %d: root %q in a function that can have none",
						where, fn.Name, index, name)
				}
				if want && fn.Locals[strings.TrimSuffix(name, "$overwrite")].TypeName == "" {
					emptyNameRoots++
				}
				any = any || want
			}
			switch {
			case any && index != 0:
				t.Fatalf("%s: %s lane %d: a root outside the lane", where, fn.Name, index)
			case any:
				roots++
			case index != 0:
				if possible {
					t.Fatalf("%s: %s lane %d: possible outside the lane", where, fn.Name, index)
				}
				outOfLane++
			case possible:
				possibleWithoutRoot++
			default:
				impossible++
			}
		}
	}
	for where, program := range programs {
		for _, fn := range program.Funcs {
			check(where, fn, program.Types)
		}
	}
	emptyName := heapEnumFrameGateEmptyNameTypesV10c(programs)
	for _, fn := range programs["no enum"].Funcs {
		check("empty name", fn, emptyName)
	}
	if roots < 4 || impossible < 3 || possibleWithoutRoot < 1 || outOfLane < 50 ||
		emptyNameRoots < 2 {
		t.Fatalf("%d with roots, %d impossible, %d possible without a root, %d out of lane, "+
			"%d roots of the empty type name",
			roots, impossible, possibleWithoutRoot, outOfLane, emptyNameRoots)
	}
}

// heapEnumFrameGateRefusedWritesV10c write something other than a case
// constructor to a guarded root.
var heapEnumFrameGateRefusedWritesV10c = map[string]string{
	"arity": `func main() -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(8))
    if true:
        value = Packet.bytes(core.make_u8(8), 1)
    return 0
`,
	"unknown case": `func main() -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(8))
    if true:
        value = Packet.missing
    return 0
`,
	"shadowing let": `func main() -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(8))
    if true:
        value = Packet.empty
    if true:
        let value: Int = 3
    return 0
`,
	"shadowing let of a call": `func three() -> Int:
    return 3
func main() -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(8))
    if true:
        value = Packet.empty
    while false:
        let value: Int = three()
    return 0
`,
}

const heapEnumFrameGateNoneReadV10c = `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1000:
        var text: Box? = Box(text: "abc".copy())
        text = Box(text: "defg".copy())
        text = none
        if let value = text:
            return 1
        i = i + 1
    return 0
`

func TestHeapEnumFrameWalkRefusalsV10c(t *testing.T) {
	rows := map[string][2]string{
		"none read": {heapEnumFrameGateNoneReadV10c,
			"guarded String aggregate read after none requires a multi-slot " +
				"empty-generation alias proof; use none as the final frame operation"},
	}
	for name, source := range heapEnumFrameGateRefusedWritesV10c {
		rows[name] = [2]string{heapEnumFrameGatePacketV10c + source,
			"guarded enum frame requires a direct case constructor or another guarded frame; " +
				"producer and borrowed roots need a whole-generation proof"}
	}
	for name, row := range rows {
		t.Run(name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(row[0]), "enum-frame-gate.tetra")
			if err != nil {
				t.Fatal(err)
			}
			_, err = CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err == nil || !strings.Contains(err.Error(), row[1]) {
				t.Fatalf("check-time refusal = %v, want %q", err, row[1])
			}
		})
	}
}

func TestHeapEnumFrameConstructorWalkMatchesUngatedV10c(t *testing.T) {
	programs := heapEnumFrameGateProgramsV10c(t)
	accepted, withRoots := 0, 0
	for where, program := range programs {
		for _, fn := range program.Funcs {
			if fn.Decl == nil {
				continue
			}
			for _, types := range []map[string]*TypeInfo{program.Types, nil} {
				want := checkHeapEnumFrameConstructorsUngatedV10c(
					fn.Decl, types, fn.Module, fn.Imports)
				got := checkHeapEnumFrameConstructorsV10c(fn.Decl, types, fn.Module, fn.Imports)
				heapEnumFrameGateSameErrorV10c(t, where+": "+fn.Name, got, want)
				if want != nil {
					t.Fatalf("%s: %s: a checked function is refused: %v", where, fn.Name, want)
				}
				accepted++
			}
			for name := range heapEnumFrameDeclarationsV10c(fn.Decl) {
				if heapEnumFrameRootUngatedV10c(fn, name, program.Types) {
					withRoots++
				}
			}
		}
	}
	types := programs["packet root"].Types
	refused := 0
	for name, source := range heapEnumFrameGateRefusedWritesV10c {
		file, err := frontend.ParseFile([]byte(heapEnumFrameGatePacketV10c+source), name)
		if err != nil {
			t.Fatal(err)
		}
		for _, fn := range file.Funcs {
			for _, known := range []map[string]*TypeInfo{types, nil} {
				want := checkHeapEnumFrameConstructorsUngatedV10c(fn, known, file.Module, nil)
				got := checkHeapEnumFrameConstructorsV10c(fn, known, file.Module, nil)
				heapEnumFrameGateSameErrorV10c(t, name+": "+fn.Name, got, want)
				if want == nil {
					continue
				}
				if !strings.Contains(want.Error(), "requires a direct case constructor") {
					t.Fatalf("%s: refusal %v", name, want)
				}
				refused++
			}
		}
	}
	if accepted < 10 || withRoots < 3 || refused != len(heapEnumFrameGateRefusedWritesV10c) {
		t.Fatalf("%d accepted, %d roots, %d refused", accepted, withRoots, refused)
	}
}

func TestHeapEnumFrameMoveWalkMatchesUngatedV10c(t *testing.T) {
	programs := heapEnumFrameGateProgramsV10c(t)
	refusals := map[string]int{}
	skipped, walked := 0, 0
	recorded := errors.New("recorded frame error")
	check := func(
		where string, fn *frontend.FuncDecl, locals map[string]LocalInfo,
		types map[string]*TypeInfo, moves *sumPayloadMoveFactsV3,
	) {
		states := []*regionState{
			nil,
			{},
			{explicitMemoryRuntimeV2: true},
			{explicitMemoryRuntimeV2: true, canonicalAggregateReleaseV1: true},
			{explicitMemoryRuntimeV2: true, canonicalAggregateReleaseV1: true,
				heapEnumFrameFactsV10c: &heapEnumFrameFactsV10c{}},
			{explicitMemoryRuntimeV2: true, canonicalAggregateReleaseV1: true,
				heapEnumFrameFactsV10c: &heapEnumFrameFactsV10c{err: recorded}},
		}
		for index, state := range states {
			if state != nil {
				state.sumPayloadMovesV3 = moves
			}
			want := validateHeapEnumFrameMovesUngatedV10c(fn, locals, types, state)
			got := validateHeapEnumFrameMovesV10c(fn, locals, types, state)
			heapEnumFrameGateSameErrorV10c(t, where, got, want)
			if want != nil {
				refusals[want.Error()[strings.LastIndex(want.Error(), "requires")+1:]]++
			}
			if index != 3 {
				continue
			}
			lane := CheckedFunc{Decl: fn, Locals: locals, ExplicitMemoryRuntimeV2: true,
				CanonicalAggregateReleaseV1: true}
			if fn != nil {
				lane.Async = fn.Async
			}
			if heapEnumFrameRootPossibleV10c(lane, types) {
				walked++
			} else {
				skipped++
			}
		}
	}
	for where, program := range programs {
		for _, fn := range program.Funcs {
			if fn.Decl == nil {
				continue
			}
			typeSets := []map[string]*TypeInfo{program.Types}
			if where == "no enum" {
				typeSets = append(typeSets, heapEnumFrameGateEmptyNameTypesV10c(programs))
			}
			for _, types := range typeSets {
				check(where, nil, fn.Locals, types, nil)
				check(where, fn.Decl, fn.Locals, types, nil)
				check(where, fn.Decl, fn.Locals, types, &sumPayloadMoveFactsV3{})
				for _, name := range heapEnumFrameGateNamesV10c(fn) {
					ident := &frontend.IdentExpr{At: frontend.Position{Line: 7, Col: 3}, Name: name}
					for _, exit := range []frontend.Stmt{
						&frontend.ReturnStmt{Value: ident}, &frontend.DropStmt{Value: ident},
					} {
						decl := *fn.Decl
						decl.Body = append(slices.Clone(fn.Decl.Body), exit)
						check(where, &decl, fn.Locals, types, nil)
						nested := *fn.Decl
						nested.Body = append([]frontend.Stmt{
							&frontend.WhileStmt{Body: []frontend.Stmt{exit}},
						}, fn.Decl.Body...)
						check(where, &nested, fn.Locals, types, nil)
					}
					for _, partial := range []bool{false, true} {
						fact := &model.OwnedSumPayloadArmV3{
							Scrutinee: name, PartiallyConsumed: partial}
						check(where, fn.Decl, fn.Locals, types, &sumPayloadMoveFactsV3{
							match: map[*frontend.MatchCase]*model.OwnedSumPayloadArmV3{
								{At: frontend.Position{Line: 5}}: fact,
							},
						})
						check(where, fn.Decl, fn.Locals, types, &sumPayloadMoveFactsV3{
							ifLet: map[*frontend.IfLetStmt]*model.OwnedSumPayloadArmV3{
								{At: frontend.Position{Line: 6}}: fact,
							},
						})
					}
				}
			}
		}
	}
	t.Logf("%d skipped, %d walked, refusals %v", skipped, walked, refusals)
	if skipped < 100 || walked < 100 || len(refusals) != 3 {
		t.Fatalf("%d skipped, %d walked, refusals %v", skipped, walked, refusals)
	}
	for text, count := range refusals {
		if count < 4 {
			t.Fatalf("refusal %q only %d times", text, count)
		}
	}
}

func TestEmptyGuardedStringReadMatchesUngatedV10(t *testing.T) {
	programs := heapEnumFrameGateProgramsV10c(t)
	file, err := frontend.ParseFile([]byte(heapEnumFrameGateNoneReadV10c), "none-read.tetra")
	if err != nil {
		t.Fatal(err)
	}
	decls := slices.Clone(file.Funcs)
	for _, program := range programs {
		for _, fn := range program.Funcs {
			if fn.Decl != nil {
				decls = append(decls, fn.Decl)
			}
		}
	}
	var reads []frontend.Expr
	var gather func([]frontend.Stmt)
	gather = func(body []frontend.Stmt) {
		for _, stmt := range body {
			reads = append(reads, ownedStringStatementReadsV10(stmt)...)
			switch typed := stmt.(type) {
			case *frontend.IfStmt:
				gather(typed.Then)
				gather(typed.Else)
			case *frontend.IfLetStmt:
				gather(typed.Then)
				gather(typed.Else)
			case *frontend.WhileStmt:
				gather(typed.Body)
			}
		}
	}
	for _, decl := range decls {
		gather(decl.Body)
	}
	reads = append(reads, nil)
	empties := []map[string]bool{
		nil, {}, {"missing": true}, {"text": true}, {"text": false}, {"value": true},
		{"text": false, "value": false}, {"frame": true, "i": true, "total": true, "bytes": true},
	}
	refused, quiet := 0, 0
	for _, read := range reads {
		for _, empty := range empties {
			want := rejectEmptyGuardedStringReadUngatedV10(read, empty)
			got := rejectEmptyGuardedStringReadV10(read, empty)
			heapEnumFrameGateSameErrorV10c(t, "empty read", got, want)
			if want != nil {
				refused++
			} else {
				quiet++
			}
		}
	}
	if len(reads) < 40 || refused < 10 || quiet < 100 {
		t.Fatalf("%d reads, %d refused, %d quiet", len(reads), refused, quiet)
	}
}
