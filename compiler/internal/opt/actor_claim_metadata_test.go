package opt

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
)

// The move group mirrors native aggregate claims: two inherited authority
// loads, two destination stores, then the canonical state/token call lanes.
// These inert tokens are never dereferenced or freed by this optimizer probe.
func actorClaimProgram() *ir.IRProgram {
	ref := func(id, role string) ir.IRReleasePlanRefV1 {
		return ir.IRReleasePlanRefV1{PlanID: id, Role: role, BindingID: id + ":binding"}
	}
	return &ir.IRProgram{MainName: "claim", Funcs: []ir.IRFunc{
		{Name: "claim", ParamSlots: 2, LocalSlots: 4, ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0, HasOwnerToken: true, OwnerTokenLocal: 0,
					ReleaseTransferPlan: ref("first", "transfer")},
				{Kind: ir.IRStoreLocal, Local: 2, HasOwnerToken: true, OwnerTokenLocal: 2},
				{Kind: ir.IRLoadLocal, Local: 1, HasOwnerToken: true, OwnerTokenLocal: 1,
					ReleaseTransferPlan: ref("second", "transfer")},
				{Kind: ir.IRStoreLocal, Local: 3, HasOwnerToken: true, OwnerTokenLocal: 3,
					ReleaseProducePlan: ref("pair", "produce")},
				{Kind: ir.IRConstU64, ImmU64: 3},
				{Kind: ir.IRLoadLocal, Local: 2},
				{Kind: ir.IRLoadLocal, Local: 3},
				{Kind: ir.IRCall, Name: "sink", ArgSlots: 3, RetSlots: 1,
					ReleaseConsumePlan: ref("pair", "consume")},
				{Kind: ir.IRReturn},
			}},
		{Name: "sink", ParamSlots: 3, LocalSlots: 3, ReturnSlots: 1,
			Instrs: []ir.IRInstr{{Kind: ir.IRLoadLocal, Local: 1}, {Kind: ir.IRReturn}}},
	}}
}

func TestActorClaimMetadataSurvivesEachRegisteredPass(t *testing.T) {
	for _, pass := range RegisteredPasses() {
		t.Run(pass.Name, func(t *testing.T) {
			prog := actorClaimProgram()
			before := append([]ir.IRInstr(nil), prog.Funcs[0].Instrs...)
			if _, err := NewManager().Run(prog, pass); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, prog.Funcs[0].Instrs) {
				t.Fatalf("pass changed canonical claim/call group:\n%s", FormatProgram(prog))
			}
		})
	}
}

func TestActorClaimSingleLeafSurvivesMem2Reg(t *testing.T) {
	prog := actorClaimProgram()
	fn := &prog.Funcs[0]
	// A single-leaf claim makes the produce store and authority load adjacent.
	fn.Instrs = []ir.IRInstr{
		fn.Instrs[0], fn.Instrs[3], {Kind: ir.IRLoadLocal, Local: 3},
		{Kind: ir.IRReturn},
	}
	before := append([]ir.IRInstr(nil), fn.Instrs...)
	if _, err := NewManager().Run(prog, Mem2RegPass()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, fn.Instrs) {
		t.Fatal("mem2reg erased the single-leaf produce and its authority local")
	}
}

func TestActorClaimStillAllowsUnrelatedScalarOptimization(t *testing.T) {
	prog := actorClaimProgram()
	fn := &prog.Funcs[0]
	group := append([]ir.IRInstr(nil), fn.Instrs[:len(fn.Instrs)-1]...)
	fn.Instrs = append(group,
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 2},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 3},
		ir.IRInstr{Kind: ir.IRAddI32},
		ir.IRInstr{Kind: ir.IRAddI32},
		ir.IRInstr{Kind: ir.IRReturn})
	if _, err := NewManager().Run(prog, RegisteredPasses()...); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(group, fn.Instrs[:len(group)]) {
		t.Fatal("registered passes changed the ownership group")
	}
	if len(fn.Instrs) != len(group)+3 || fn.Instrs[len(group)].Kind != ir.IRConstI32 ||
		fn.Instrs[len(group)].Imm != 5 {
		t.Fatal("ownership protection disabled unrelated scalar optimization")
	}
}

func TestActorReleaseCallAndCalleeAreNotInlined(t *testing.T) {
	ref := ir.IRReleasePlanRefV1{PlanID: "release", BindingID: "owner"}
	for _, location := range []string{"call", "callee_load", "callee_return", "owned_param"} {
		t.Run(location, func(t *testing.T) {
			prog := &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{
				{Name: "main", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
					Instrs: []ir.IRInstr{{Kind: ir.IRLoadLocal},
						{Kind: ir.IRCall, Name: "callee", ArgSlots: 1, RetSlots: 1},
						{Kind: ir.IRReturn}}},
				{Name: "callee", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
					Instrs: []ir.IRInstr{{Kind: ir.IRLoadLocal}, {Kind: ir.IRReturn}}},
			}}
			switch location {
			case "call":
				prog.Funcs[0].Instrs[1].ReleaseConsumePlan = ref
			case "callee_load":
				prog.Funcs[1].Instrs[0].ReleaseTransferPlan = ref
			case "callee_return":
				prog.Funcs[1].Instrs[1].ReleaseTransferPlan = ref
			case "owned_param":
				prog.Funcs[1].OwnedParams = []ir.IROwnedParam{{Local: 0, LayoutID: "leaf",
					OwnershipDomain: ir.IROwnershipDomainHeap, ReleaseKind: "allocation"}}
			}
			before := cloneProgram(prog)
			if _, err := NewManager().Run(prog, InlineSmallPurePass()); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, prog) {
				t.Fatal("inlining removed lifecycle authority without a release-plan rewrite")
			}
		})
	}
}

func TestActorClaimTokenLocalIsAnImplicitUse(t *testing.T) {
	prog := &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{{
		Name: "main", ParamSlots: 1, LocalSlots: 2, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRConstI32, Imm: 5, HasOwnerToken: true, OwnerTokenLocal: 1},
			{Kind: ir.IRReturn},
		},
	}}}
	before := cloneProgram(prog)
	if _, err := NewManager().Run(prog, BasicScalarPass()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, prog) {
		t.Fatal("dead-store elimination removed an implicitly referenced authority local")
	}
}

func TestActorClaimManagerRejectsMetadataOnlyMutation(t *testing.T) {
	for _, field := range []string{"transfer", "produce", "consume", "token"} {
		t.Run(field, func(t *testing.T) {
			prog := actorClaimProgram()
			pass := BasicScalarPass()
			pass.Run = func(ctx *PassContext) error {
				instrs := ctx.Program.Funcs[0].Instrs
				switch field {
				case "transfer":
					instrs[0].ReleaseTransferPlan.PlanDigest = "forged"
				case "produce":
					instrs[3].ReleaseProducePlan = ir.IRReleasePlanRefV1{}
				case "consume":
					instrs[7].ReleaseConsumePlan.BindingID = "wrong-owner"
				case "token":
					instrs[0].OwnerTokenLocal = 1
				}
				return nil
			}
			if _, err := NewManager().Run(prog, pass); err == nil {
				t.Fatal("scalar translation accepted changed lifecycle authority")
			}
		})
	}
}

func TestActorClaimManagerSnapshotsEntryAuthority(t *testing.T) {
	prog := actorClaimProgram()
	prog.Funcs[0].OwnedParams = []ir.IROwnedParam{{Local: 0, LayoutID: "leaf",
		OwnershipDomain: ir.IROwnershipDomainHeap, ReleaseKind: "allocation"}}
	pass := BasicScalarPass()
	pass.Run = func(ctx *PassContext) error {
		ctx.Program.Funcs[0].OwnedParams[0].LayoutID = "forged"
		return nil
	}
	if _, err := NewManager().Run(prog, pass); err == nil {
		t.Fatal("pass mutated entry authority through the optimizer's shared snapshot")
	}
}
