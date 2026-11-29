package plir

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func dumpL2Program(t *testing.T, source, fnSuffix string) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "main.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("plir: %v", err)
	}
	var fn *Function
	for index := range prog.Funcs {
		if strings.HasSuffix(prog.Funcs[index].Name, fnSuffix) {
			fn = &prog.Funcs[index]
		}
	}
	if fn == nil {
		t.Fatalf("fn %q not found", fnSuffix)
	}
	fmt.Printf("=== FUNCTION %s ===\n", fn.Name)
	fmt.Printf("ReleaseUnsupported=%v\n", fn.ReleaseUnsupported)
	fmt.Println("--- ReleaseBindings ---")
	for _, b := range fn.ReleaseBindings {
		fmt.Printf("  id=%s value=%s type=%s desc=%s birth=%s drops=%d tokens=%d\n",
			b.ID, b.ValueID, b.TypeName, short(b.DescriptorID), b.BirthID, len(b.DropFlags), len(b.Tokens))
	}
	fmt.Println("--- Blocks ---")
	for _, bl := range fn.Blocks {
		fmt.Printf("  %s entry=%v succ=%v ops=%v\n", bl.ID, bl.Entry, bl.Succs, bl.Ops)
	}
	fmt.Println("--- Ops ---")
	for _, op := range fn.Ops {
		uses := ""
		for _, u := range op.ReleaseUses {
			uses += fmt.Sprintf("[%s bind=%s g=%d]", u.Role, u.BindingID, len(u.GuardIDs))
		}
		note := ""
		if op.Note != "" {
			note = " note=" + op.Note
		}
		fmt.Printf("  %s %s in=%v out=%v %s%s\n", op.ID, op.Kind, op.Inputs, op.Outputs, uses, note)
	}
	fmt.Println("--- CleanupPlan ---")
	for _, a := range fn.CleanupPlan {
		fmt.Printf("  kind=%s owner=%s bind=%s block=%s after=%s guards=%d src=%s\n",
			a.Kind, a.OwnerPath, a.ReleaseBindingID, a.Block, a.AfterOp, len(a.GuardIDs), a.Source)
	}
	err = verifyCanonicalReleaseLifecycleV1(*fn)
	fmt.Printf("--- verify err: %v ---\n", err)
}

func short(s string) string {
	if len(s) > 24 {
		return s[:24]
	}
	return s
}

const l2SourceT = `struct Box:
    data: []u8
enum Tri:
    case bytes([]u8)
    case text(String)
    case boxed(Box)
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
func fill2() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(2048)
    bytes[0] = 9
    return bytes
func make(k: Int) -> Tri uses alloc, mem:
    if k == 0:
        return Tri.bytes(fill())
    if k == 1:
        return Tri.text("abc".copy())
    return Tri.boxed(Box(data: fill2()))
func score(t: borrow Tri) -> Int:
    match t:
    case Tri.bytes(b):
        return b[0] - 7
    case Tri.text(s):
        return s.len - 3
    case Tri.boxed(x):
        return x.data[0] - 9
func step(i: Int) -> Int uses alloc, mem:
    var o: Tri = make(1)
    if i % 2 == 0:
        o = Tri.bytes(fill())
    return score(o)
func main() -> Int uses alloc, mem:
    return step(1)
`

const l2SourceSE = `struct Named:
    name: String
    id: Int
enum Msg:
    case named(Named)
    case empty
func nlen(m: borrow Msg) -> Int:
    match m:
    case Msg.named(n):
        return n.name.len + n.id
    case Msg.empty:
        return 0
func step(i: Int) -> Int uses alloc, mem:
    let m: Msg = Msg.named(Named(name: "abc".copy(), id: 1))
    var out: String = "".copy()
    match m:
    case Msg.named(n):
        out = n.name.copy()
    case Msg.empty:
        out = "x".copy()
    return out.len - 3
func main() -> Int uses alloc, mem:
    return step(1)
`

func TestDumpL2T(t *testing.T)  { dumpL2Program(t, l2SourceT, "step") }
func TestDumpL2SE(t *testing.T) { dumpL2Program(t, l2SourceSE, "step") }

const l2SourceUncond = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(16)
    return bytes
func step(i: Int) -> Int uses alloc, mem:
    var out: String = "".copy()
    out = "abc".copy()
    return out.len - 3
func main() -> Int uses alloc, mem:
    return step(1)
`

const l2SourceJ = `struct Box:
    data: []u8
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(16)
    return bytes
func fill2() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(8)
    return bytes
func step(i: Int) -> Int uses alloc, mem:
    var b: Box = Box(data: fill())
    if i % 2 == 0:
        b = Box(data: fill2())
    return b.data[0] - b.data[0]
func main() -> Int uses alloc, mem:
    return step(1)
`

func TestDumpL2Uncond(t *testing.T) { dumpL2Program(t, l2SourceUncond, "step") }
func TestDumpL2J(t *testing.T)      { dumpL2Program(t, l2SourceJ, "step") }
