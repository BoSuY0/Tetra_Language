package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const enumInoutLowerPreludeV13 = `enum Packet:
    case bytes([]u8)
    case empty
struct Outer:
    packet: Packet
    marks: []i32
func replace(value: inout Packet) -> Int uses alloc, mem:
    value = Packet.bytes(core.make_u8(32))
    return 0
func measure(value: consume Outer) -> Int:
    return value.marks.len
func main() -> Int:
    return 0
`

func lowerEnumInoutV13(t *testing.T, src string) map[string]ir.IRFunc {
	t.Helper()
	file, err := frontend.ParseFile([]byte(src), "enum_inout_v13.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", AllowIsolatedLegacyIslandLowering: true,
		PhysicalOwnerTokenABI: true, CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	funcs := map[string]ir.IRFunc{}
	for _, fn := range result.Program.Funcs {
		funcs[fn.Name] = fn
	}
	return funcs
}

// The callee releases the lent payload behind its tag check, through the
// entry token lane, then installs the fresh payload's token in that same
// slot, which the writeback returns.
func TestEnumInoutAggregateTransferV13LowersWriteback(t *testing.T) {
	funcs := lowerEnumInoutV13(t, enumInoutLowerPreludeV13+
		`func step(i: Int) -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(64))
    return replace(value)
`)
	replace := funcs["replace"]
	const root = "binding:replace:param:0"
	drops, guarded, produced, entry := 0, false, -1, -1
	for index, instr := range replace.Instrs {
		if instr.Kind == ir.IRDropOwned && instr.ReleasePlan.BindingID == root {
			drops++
			entry = instr.OwnerTokenLocal
			if instr.ReleaseLeafPath != "bytes.0" || !instr.HasOwnerToken {
				t.Fatalf("lent payload drop %d has leaf %q token %v",
					index, instr.ReleaseLeafPath, instr.HasOwnerToken)
			}
			for back := index - 1; back >= 0 && back >= index-3; back-- {
				guarded = guarded || replace.Instrs[back].Kind == ir.IRJmpIfZero
			}
		}
		if instr.Kind == ir.IRStoreLocal && instr.ReleaseProducePlan.PlanID != "" {
			produced = instr.OwnerTokenLocal
		}
	}
	if drops != 1 || !guarded {
		t.Fatalf("lent payload drops = %d, tag guarded = %v", drops, guarded)
	}
	last := replace.Instrs[len(replace.Instrs)-1]
	if produced != entry || last.Kind != ir.IRReturn || !last.HasOwnerToken ||
		last.OwnerTokenLocal != entry {
		t.Fatalf("writeback return %+v, fresh token local %d, want entry slot %d",
			last, produced, entry)
	}
}

// A consumed struct with a guarded enum field lowers in both the caller and
// the proved callee, which releases every leaf it received.
func TestEnumInoutAggregateTransferV13LowersGuardedStructConsume(t *testing.T) {
	funcs := lowerEnumInoutV13(t, enumInoutLowerPreludeV13+
		`func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 4
`)
	leaves := map[string]bool{}
	for _, instr := range funcs["measure"].Instrs {
		if instr.Kind == ir.IRDropOwned {
			leaves[instr.ReleaseLeafPath] = true
		}
	}
	if len(leaves) != 2 {
		t.Fatalf("consumed struct releases leaves %v, want both owners", leaves)
	}
}

// The entry predicates hold only for a checker proof of the same function.
func TestEnumInoutAggregateTransferV13EntryNeedsProof(t *testing.T) {
	checked := semantics.CheckedFunc{Name: "replace", ExplicitMemoryRuntimeV2: true}
	binding := releasecontract.ReleaseBindingV1{FunctionID: "replace"}
	descriptor := releasecontract.ReleaseDescriptorV1{}
	if checkedInoutGuardedEnumEntryV13(checked, binding, descriptor, nil) ||
		checkedGuardedStructConsumeEntryV13(checked, binding, descriptor, nil) {
		t.Fatal("entry predicate held without a checked program")
	}
	source := &semantics.CheckedProgram{}
	if checkedInoutGuardedEnumEntryV13(checked, binding, descriptor, source) ||
		checkedGuardedStructConsumeEntryV13(checked, binding, descriptor, source) {
		t.Fatal("entry predicate held without a declaration")
	}
}
