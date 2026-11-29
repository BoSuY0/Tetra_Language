package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const heapEnumNestedLowerV12 = `enum Inner:
    case bytes([]u8)
    case empty
enum Frame:
    case nested(Inner)
    case empty
func main() -> Int uses alloc, mem:
    var frame: Frame = Frame.empty
    if true:
        let inner: Inner = Inner.bytes(core.make_u8(8))
        frame = Frame.nested(inner)
    return 0
`

const heapEnumCollectionLowerV12 = `enum Packet:
    case bytes([]u8)
    case empty
enum Group:
    case children([]Packet)
    case empty
enum Frame:
    case groups([]Group)
    case empty
func main() -> Int uses alloc, mem:
    var frame: Frame = Frame.empty
    if true:
        var groups: []Group = core.collection_new<Group>(2)
        var packets: []Packet = core.collection_new<Packet>(2)
        let packet: Packet = Packet.bytes(core.make_u8(8))
        packets[0] = packet
        let group: Group = Group.children(packets)
        groups[0] = group
        frame = Frame.groups(groups)
    return 0
`

const heapEnumGuardedCollectionLowerV12 = `enum Inner:
    case bytes([]u8)
    case empty
enum Packet:
    case nested(Inner)
    case empty
enum Frame:
    case packets([]Packet)
    case empty
func main() -> Int uses alloc, mem:
    var frame: Frame = Frame.empty
    if true:
        var packets: []Packet = core.collection_new<Packet>(2)
        let packet: Packet = Packet.nested(Inner.bytes(core.make_u8(8)))
        packets[0] = packet
        frame = Frame.packets(packets)
    return 0
`

func TestHeapEnumFrameSuccessorIRV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{"nested_guard", heapEnumNestedLowerV12},
		{"collection_holding_collection", heapEnumCollectionLowerV12},
		{"collection_holding_enum", heapEnumGuardedCollectionLowerV12},
	} {
		t.Run(row.name, func(t *testing.T) {
			proof, fn := heapSumFrameIRV10c(t, row.source, "main")
			if len(proof.heapEnumReplacementsV10c) == 0 {
				t.Fatal("source lost its guarded replacement sequence")
			}
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestHeapEnumNestedReplacementMutationV12(t *testing.T) {
	for _, mutation := range []string{"unchanged", "tag", "token"} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := heapSumFrameIRV10c(t, heapEnumNestedLowerV12, "main")
			changed := mutation == "unchanged"
			for i, instr := range fn.Instrs {
				sequence, found := proof.heapEnumReplacementsV10c[instr.ReleaseProducePlan.PlanID]
				if !found {
					continue
				}
				start := i - sequence.ProduceOffset
				end := start + sequence.Count
				for j := start; j < end; j++ {
					candidate := &fn.Instrs[j]
					switch mutation {
					case "tag":
						if candidate.Kind == ir.IRConstI32 {
							candidate.Imm++
							changed = true
						}
					case "token":
						if candidate.ReleaseTransferPlan.PlanID != "" {
							candidate.Local++
							changed = true
						}
					}
					if changed {
						break
					}
				}
				break
			}
			if !changed {
				t.Fatal("source-backed successor mutation did not run")
			}
			if err := proof.validateIR(fn); (err == nil) != (mutation == "unchanged") {
				t.Fatalf("replacement validator = %v", err)
			}
		})
	}
}

func TestCollectionEnumActiveLeavesBoundToSourceV12(t *testing.T) {
	const source = `enum Inner:
    case bytes([]u8)
    case empty
enum Packet:
    case nested(Inner)
    case empty
func main() -> Int uses alloc, mem:
    var packets: []Packet = core.collection_new<Packet>(2)
    let packet: Packet = Packet.nested(Inner.bytes(core.make_u8(8)))
    packets[0] = packet
    return 0
`
	file, err := frontend.ParseFile([]byte(source), "nested-source-fact-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan)
	if err != nil {
		t.Fatal(err)
	}
	function := schedule.functions["main"]
	if function == nil {
		t.Fatal("main release function is absent")
	}
	var stmt *frontend.LetStmt
	for _, raw := range checked.Funcs[0].Decl.Body {
		if candidate, ok := raw.(*frontend.LetStmt); ok && candidate.Name == "packet" {
			stmt = candidate
			break
		}
	}
	if stmt == nil {
		t.Fatal("packet source declaration is absent")
	}
	var operationID string
	for id, operation := range function.operations {
		if operation.CollectionEnumBirthV8 != nil &&
			operation.CollectionEnumBirthV8.ActiveLeavesV12 != nil {
			operationID = id
			break
		}
	}
	if operationID == "" {
		t.Fatal("nested active-leaf fact is absent")
	}
	operation := function.operations[operationID]
	fact := *operation.CollectionEnumBirthV8
	wrong := []string{"nested.0.missing"}
	fact.ActiveLeavesV12 = &wrong
	operation.CollectionEnumBirthV8 = &fact
	_, handled, err := function.collectionEnumActiveLeavesV12(
		stmt, function.types["Packet"], operation,
	)
	if !handled || err == nil {
		t.Fatalf("changed source active leaves were accepted: handled=%t err=%v", handled, err)
	}
}
