package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const heapSumFillV10c = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(65536)
    bytes[0] = 7
    bytes[65535] = 11
    return bytes
`

const heapSumPacketV10c = `enum Packet:
    case bytes([]u8)
    case empty
`

func heapSumFrameSourcesV10c() []struct{ name, source string } {
	return []struct{ name, source string }{
		{"consume_enum", heapSumPacketV10c + heapSumFillV10c + `
func count(p: consume Packet) -> Int:
    match p:
    case Packet.bytes(a):
        return a.len
    case Packet.empty:
        return 0
func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(fill())
    return count(p) - 65536
`},
		{"forward_enum", heapSumPacketV10c + heapSumFillV10c + `
func forward(value: consume Packet) -> Packet:
    return value
func main() -> Int uses alloc, mem:
    let first: Packet = Packet.bytes(fill())
    let second: Packet = forward(first)
    match second:
    case Packet.bytes(a):
        return a.len - 65536
    case Packet.empty:
        return 1
`},
		{"consume_optional", heapSumFillV10c + `
func count(value: consume []u8?) -> Int:
    if let a = value:
        return a.len
    return 0
func main() -> Int uses alloc, mem:
    let value: []u8? = fill()
    return count(value) - 65536
`},
		{"mixed_literal", `enum Mixed:
    case pair(String, []u8)
    case empty
` + heapSumFillV10c + `
func main() -> Int uses alloc, mem:
    let value: Mixed = Mixed.pair("hello".copy(), fill())
    match value:
    case Mixed.pair(text, bytes):
        return text.len + bytes.len - 65541
    case Mixed.empty:
        return 1
`},
		{"replace_empty", heapSumPacketV10c + heapSumFillV10c + `
func step(i: Int) -> Int uses alloc, mem:
    var packet: Packet = Packet.empty
    if i % 2 == 0:
        packet = Packet.bytes(fill())
    match packet:
    case Packet.bytes(a):
        return a.len - 65536
    case Packet.empty:
        return i % 2 - 1
func main() -> Int uses alloc, mem:
    return step(0)
`},
		{"replace_mixed", `enum Either:
    case bytes([]u8)
    case text(String)
` + heapSumFillV10c + `
func step(i: Int) -> Int uses alloc, mem:
    var value: Either = Either.text("hello".copy())
    if i % 2 == 0:
        value = Either.bytes(fill())
    match value:
    case Either.bytes(a):
        return a.len - 65536
    case Either.text(text):
        return text.len - 5
func main() -> Int uses alloc, mem:
    return step(0)
`},
	}
}

func TestHeapSumFrameResiduesV10c(t *testing.T) {
	for _, row := range heapSumFrameSourcesV10c() {
		t.Run(row.name, func(t *testing.T) {
			proof, fn := heapSumFrameIRV10c(t, row.source, "main")
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func heapSumFrameIRV10c(
	t *testing.T, source, name string,
) (*canonicalReleaseFunction, ir.IRFunc) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "sum-frame.tetra")
	if err != nil {
		t.Fatal("parse:", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal("check:", err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal("pipeline:", err)
	}
	schedule, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan)
	if err != nil {
		t.Fatal("schedule:", err)
	}
	result, err := lowerWithVerifiedPlan(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	}, schedule)
	if err != nil {
		t.Fatal("lower:", err)
	}
	for _, fn := range result.Program.Funcs {
		if fn.Name == name {
			return schedule.functions[name], fn
		}
	}
	t.Fatalf("function %s was not lowered", name)
	return nil, ir.IRFunc{}
}

const heapSumWholeTransportV10c = `enum Packet:
    case pair([]u8, []u8)
    case empty
func count(value: consume Packet) -> Int:
    match value:
    case Packet.pair(left, right):
        return left.len + right.len
    case Packet.empty:
        return 0
func forward(value: consume Packet) -> Packet:
    return value
func main() -> Int uses alloc, mem:
    var value: Packet = Packet.empty
    if true:
        value = Packet.pair(core.make_u8(8), core.make_u8(16))
    let moved: Packet = forward(value)
    return count(moved) - 24
`

func TestHeapSumWholeTransportMutationsV10c(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "second_token", "missing_token", "callee", "return_token",
	} {
		t.Run(mutation, func(t *testing.T) {
			name := "main"
			if mutation == "return_token" {
				name = "forward"
			}
			proof, fn := heapSumFrameIRV10c(t, heapSumWholeTransportV10c, name)
			changed := mutation == "unchanged"
			for i, instr := range fn.Instrs {
				if mutation == "return_token" && instr.Kind == ir.IRReturn {
					if i < 2 || fn.Instrs[i-1].Kind != ir.IRLoadLocal {
						t.Fatal("return did not transport a leaf token")
					}
					fn.Instrs[i-1].Local = 0
					changed = true
					break
				}
				if instr.Kind != ir.IRCall || instr.Name != "forward" {
					continue
				}
				whole, valid := proof.heapSumWholeCallTokensV10c(fn, i, instr.ReleaseConsumePlan)
				if !whole || !valid || i < 2 || fn.Instrs[i-1].Kind != ir.IRLoadLocal {
					t.Fatal("source call did not prove whole two-leaf transport")
				}
				switch mutation {
				case "second_token":
					fn.Instrs[i-1].Local = fn.Instrs[i-2].Local
				case "missing_token":
					fn.Instrs[i-1].Kind = ir.IRConstI32
					fn.Instrs[i-1].Imm = 0
				case "callee":
					fn.Instrs[i].Name = "count"
				default:
					continue
				}
				changed = true
				break
			}
			if !changed {
				t.Fatal("source-backed transport mutation did not run")
			}
			if err := proof.validateIR(fn); (err == nil) != (mutation == "unchanged") {
				t.Fatalf("whole transport validator = %v", err)
			}
		})
	}
}

func TestHeapEnumReplacementMutationsV10c(t *testing.T) {
	for _, mutation := range []string{"unchanged", "guard", "tag", "token", "header"} {
		t.Run(mutation, func(t *testing.T) {
			rows := heapSumFrameSourcesV10c()
			proof, fn := heapSumFrameIRV10c(t, rows[len(rows)-1].source, "step")
			changed := mutation == "unchanged"
			if len(proof.heapEnumReplacementsV10c) != 1 {
				t.Fatal("source lost its guarded replacement proof")
			}
			for i, instr := range fn.Instrs {
				p, found := proof.heapEnumReplacementsV10c[instr.ReleaseProducePlan.PlanID]
				if !found {
					continue
				}
				start, end := i-p.ProduceOffset, i-p.ProduceOffset+p.Count
				for j := start; j < end; j++ {
					v := &fn.Instrs[j]
					switch mutation {
					case "guard":
						if v.Kind == ir.IRJmpIfZero {
							v.Kind, changed = ir.IRJmp, true
						}
					case "tag":
						if v.Kind == ir.IRConstI32 {
							v.Imm, changed = v.Imm+1, true
						}
					case "token":
						if v.ReleaseTransferPlan.PlanID != "" {
							v.Local, changed = 0, true
						}
					case "header":
						if j > i && v.Kind == ir.IRStoreLocal {
							v.Local, changed = v.Local+1, true
						}
					}
					if changed {
						break
					}
				}
				break
			}
			if !changed {
				t.Fatal("source-backed replacement mutation did not run")
			}
			err := proof.validateIR(fn)
			if (err == nil) != (mutation == "unchanged") ||
				mutation != "unchanged" && !strings.Contains(err.Error(), "guarded enum replacement") {
				t.Fatalf("replacement validator = %v", err)
			}
		})
	}
}
