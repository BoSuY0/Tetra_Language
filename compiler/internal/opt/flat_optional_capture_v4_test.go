package opt_test

import (
	"fmt"
	"slices"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memoryfacts/fromoptimizer"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/opt"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
)

func TestFlatOptionalCaptureFinalIRV4(t *testing.T) {
	const source = `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func main() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(2)
    let some: []u8? = fill()
    xs[0] = some
    let empty: []u8? = none
    xs[1] = empty
    return xs.len - 2
`
	checkOptionalCaptureFinalIRV4(t, source, "main", 0)
}

func TestNominalOptionalBoundedTakeFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(17)
func take_slot(flag: Bool) -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(4)
    let left: Box? = Box(member: first())
    a[1] = left
    let right: Box? = Box(member: second())
    a[3] = right
    var selected: Int = 1
    if flag:
        selected = 3
    let picked: Int = selected
    let taken: Box? = a[picked]
    var length: Int = 2
    if let view = taken:
        length = view.member.len
    return length
func main() -> Int uses alloc, mem:
    return take_slot(true)
`
	state, program := checkOptionalCaptureFinalIRProgramV4(t, source, "take_slot", 2, 3)
	haveChoice := false
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "take_slot" {
			continue
		}
		if len(fn.Ops) != 20 || len(fn.ReleaseBindings) != 6 || len(fn.CleanupPlan) != 2 {
			t.Fatal("expected two put owners, one taken local, and a single cleanup pair")
		}
		take := fn.Ops[15]
		fact := take.CollectionOptionalMoveOutV4
		if fact == nil || !slices.Equal(take.Inputs, []string{"a", "picked"}) ||
			fact.Choice.GuardID != fn.Ops[12].ID || fact.Choice.IndexID != fn.Ops[14].ID ||
			fn.CleanupPlan[0].ReleaseBindingID != fact.TakenBindingID ||
			fn.CleanupPlan[1].ReleaseBindingID != fact.BackingBindingID {
			t.Fatal("take did not retain the verified selector and shared cleanup")
		}
		right, left := fact.Choice.Alternatives[0], fact.Choice.Alternatives[1]
		if left.Slot != 1 || left.PutID != fn.Ops[5].ID ||
			right.Slot != 3 || right.PutID != fn.Ops[10].ID ||
			left.MemberBindingID == right.MemberBindingID || left.MemberTokenID == right.MemberTokenID {
			t.Fatalf("take did not retain two different reaching owners: %v", fact.Choice)
		}
		haveChoice = true
	}
	if !haveChoice {
		t.Fatal("missing checked bounded take function")
	}
	for _, fn := range program.Funcs {
		if fn.Name != "take_slot" {
			continue
		}
		puts, takes := 0, 0
		for _, op := range fn.Instrs {
			switch op.Kind {
			case ir.IRCollectionLoadV1:
				t.Fatal("unexpected collection read after take")
			case ir.IRCollectionTakeV1:
				if puts != 2 || op.ProofID != "" {
					t.Fatal("expected the ordinary runtime-checked take after both puts")
				}
				takes++
			case ir.IRCollectionPutV1:
				if takes != 0 {
					t.Fatal("unexpected post-take put")
				}
				puts++
			}
		}
		if takes != 1 || puts != 2 {
			t.Fatalf("expected one shared take and two puts, got %d and %d", takes, puts)
		}
		return
	}
	t.Fatal("missing optimized bounded take")
}

func TestNominalOptionalBoundedRefillFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(17)
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(23)
func take_slot(flag: Bool) -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(4)
    let left: Box? = Box(member: first())
    a[1] = left
    let right: Box? = Box(member: second())
    a[3] = right
    var selected: Int = 1
    if flag:
        selected = 3
    let picked: Int = selected
    let taken: Box? = a[picked]
    let incoming: Box? = Box(member: fresh())
    a[picked] = incoming
    var length: Int = 2
    if let view = taken:
        length = view.member.len
    return length
func main() -> Int uses alloc, mem:
    return take_slot(true)
`
	state, program := checkOptionalCaptureFinalIRProgramV4(t, source, "take_slot", 3, 3)
	haveRefill := false
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "take_slot" {
			continue
		}
		if len(fn.Ops) != 25 || len(fn.ReleaseBindings) != 8 || len(fn.CleanupPlan) != 2 {
			t.Fatal("expected two puts, one take, one refill and the original cleanup pair")
		}
		take, put := fn.Ops[15], fn.Ops[20]
		moved, store := take.CollectionOptionalMoveOutV4, put.CollectionElementStoreV2
		if moved == nil || moved.Choice.GuardID != fn.Ops[12].ID ||
			moved.Choice.IndexID != fn.Ops[14].ID || store == nil || store.RetirementV4 != nil ||
			!slices.Equal(take.Inputs, []string{"a", "picked"}) ||
			len(put.Inputs) != 3 || !slices.Equal(put.Inputs[:2], take.Inputs) ||
			fn.CleanupPlan[0].ReleaseBindingID != moved.TakenBindingID ||
			fn.CleanupPlan[1].ReleaseBindingID != moved.BackingBindingID {
			t.Fatal("expected the same checked index generation and cleanup without retirement")
		}
		refill := store.RefillV4
		if refill == nil || refill.TakeID != take.ID {
			t.Fatal("expected the refill to consume this take's hole")
		}
		for _, alternative := range moved.Choice.Alternatives {
			if refill.MemberBindingID == alternative.MemberBindingID ||
				refill.MemberTokenID == alternative.MemberTokenID ||
				refill.ResidentBindingID == alternative.ResidentBindingID ||
				refill.ResidentTokenID == alternative.ResidentTokenID {
				t.Fatal("the refill must introduce a third independent owner")
			}
		}
		haveRefill = true
	}
	if !haveRefill {
		t.Fatal("missing checked bounded refill function")
	}
	for _, fn := range program.Funcs {
		if fn.Name != "take_slot" {
			continue
		}
		var transitions []ir.IRInstrKind
		for _, op := range fn.Instrs {
			switch op.Kind {
			case ir.IRCollectionLoadV1:
				t.Fatal("expected the guarded observation of the taken local, not an indexed load")
			case ir.IRCollectionTakeV1, ir.IRCollectionPutV1:
				refill := op.Kind == ir.IRCollectionPutV1 && len(transitions) == 3
				if op.CollectionPutEmptyOnly != refill || op.ProofID != "" {
					t.Fatal("expected normal bounds checks and only the refill in empty-only mode")
				}
				transitions = append(transitions, op.Kind)
			}
		}
		if !slices.Equal(transitions, []ir.IRInstrKind{
			ir.IRCollectionPutV1, ir.IRCollectionPutV1, ir.IRCollectionTakeV1, ir.IRCollectionPutV1,
		}) {
			t.Fatalf("unexpected collection transitions: %v", transitions)
		}
		return
	}
	t.Fatal("missing optimized bounded refill")
}

func TestNominalOptionalRefillFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(17)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(3)
    let present: Box? = Box(member: first())
    a[1] = present
    let taken: Box? = a[1]
    let incoming: Box? = Box(member: second())
    a[1] = incoming
    var length: Int = 3
    if let view = taken:
        length = view.member.len
    return length
`
	state, program := checkOptionalCaptureFinalIRProgramV4(t, source, "main", 2, 2)
	var moved *plir.CollectionOptionalMoveOutV4
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "main" {
			continue
		}
		if len(fn.Ops) != 16 || len(fn.ReleaseBindings) != 6 || len(fn.CleanupPlan) != 2 {
			t.Fatal("expected one taken local, one fresh refill, and the original cleanup pair")
		}
		take, put := fn.Ops[6], fn.Ops[11]
		moved = take.CollectionOptionalMoveOutV4
		if moved == nil || put.CollectionElementStoreV2 == nil ||
			put.CollectionElementStoreV2.RetirementV4 != nil {
			t.Fatal("expected a verified refill without resident retirement")
		}
		refill := put.CollectionElementStoreV2.RefillV4
		if refill == nil || refill.TakeID != take.ID ||
			refill.MemberBindingID == moved.MemberBindingID ||
			refill.MemberTokenID == moved.MemberTokenID ||
			fn.CleanupPlan[0].ReleaseBindingID != moved.TakenBindingID ||
			fn.CleanupPlan[1].ReleaseBindingID != moved.BackingBindingID {
			t.Fatalf("refill did not preserve distinct member lifetimes: %v", refill)
		}
	}
	if moved == nil {
		t.Fatal("missing verified refill")
	}
	for _, fn := range program.Funcs {
		if fn.Name != "main" {
			continue
		}
		var transitions []ir.IRInstrKind
		for _, op := range fn.Instrs {
			switch op.Kind {
			case ir.IRCollectionLoadV1:
				t.Fatal("observation loaded the backing slot rather than the taken local")
			case ir.IRCollectionPutV1:
				if op.CollectionPutEmptyOnly != (len(transitions) == 2) {
					t.Fatal("the refill alone must use the non-retiring put mode")
				}
				transitions = append(transitions, op.Kind)
			case ir.IRCollectionTakeV1:
				transitions = append(transitions, op.Kind)
			}
		}
		if !slices.Equal(transitions, []ir.IRInstrKind{
			ir.IRCollectionPutV1, ir.IRCollectionTakeV1, ir.IRCollectionPutV1,
		}) {
			t.Fatalf("unexpected collection transitions: %v", transitions)
		}
		return
	}
	t.Fatal("missing optimized refill")
}

func TestNominalOptionalTakenLocalObservationFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fetch() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(3)
    let present: Box? = Box(member: fetch())
    a[1] = present
    let taken: Box? = a[1]
    var length: Int = 3
    if let view = taken:
        length = view.member.len
    return length
`
	state, program := checkOptionalCaptureFinalIRProgramV4(t, source, "main", 1, 2)
	var moved *plir.CollectionOptionalMoveOutV4
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "main" {
			continue
		}
		if len(fn.ReleaseBindings) != 4 || len(fn.Ops) != 11 || len(fn.CleanupPlan) != 2 {
			t.Fatal("observation changed the take or its lexical owners")
		}
		moved = fn.Ops[6].CollectionOptionalMoveOutV4
		guard, project := fn.Ops[8], fn.Ops[9]
		if moved == nil || moved.ObservationGuardID != guard.ID ||
			moved.ObservationProjectID != project.ID ||
			!slices.Equal(guard.Inputs, []string{"taken"}) ||
			!slices.Equal(guard.Outputs, []string{"view"}) ||
			!slices.Equal(project.Inputs, []string{"view.member.len"}) ||
			fn.CleanupPlan[0].ReleaseBindingID != moved.TakenBindingID ||
			fn.CleanupPlan[1].ReleaseBindingID != moved.BackingBindingID {
			t.Fatalf("wrong taken-local guard, projection or lexical cleanup: %v", moved)
		}
	}
	if moved == nil {
		t.Fatal("missing taken-local observation")
	}
	for _, fn := range program.Funcs {
		if fn.Name != "main" {
			continue
		}
		for _, op := range fn.Instrs {
			if op.Kind == ir.IRCollectionLoadV1 {
				t.Fatal("observation reread the vacated collection slot")
			}
		}
		return
	}
	t.Fatal("missing optimized observation")
}

func TestNominalOptionalTakeFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fetch() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(3)
    let present: Box? = Box(member: fetch())
    a[1] = present
    let taken: Box? = a[1]
    return 7
`
	state, program := checkOptionalCaptureFinalIRProgramV4(t, source, "main", 1, 1)
	ids, _ := state.Plan.FlatOptionalCaptureBindingsV4("main")
	var fact *plir.CollectionOptionalMoveOutV4
	var takeID string
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "main" {
			continue
		}
		if len(ids) != 4 || len(fn.Ops) != 8 || len(fn.CleanupPlan) != 2 {
			t.Fatal("expected one backing, original member, reaching resident and taken local")
		}
		put, take := fn.Ops[5], fn.Ops[6]
		fact, takeID = take.CollectionOptionalMoveOutV4, take.ID
		if fact == nil || fact.Slot != 1 || fact.InitialPutID != put.ID ||
			fact.BackingBindingID != ids[0] || fact.MemberBindingID != ids[1] ||
			fact.ResidentBindingID != ids[2] || fact.TakenBindingID != ids[3] ||
			fact.LeafPath != "value/member" || take.Kind != plir.OpIndexLoad ||
			!slices.Equal(take.Outputs, []string{"local:taken"}) ||
			fn.CleanupPlan[0].ReleaseBindingID != ids[3] ||
			fn.CleanupPlan[1].ReleaseBindingID != ids[0] {
			t.Fatalf("wrong move-out proof or lexical cleanup: %v", fact)
		}
		tokens := map[string]string{}
		for _, binding := range fn.ReleaseBindings {
			tokens[binding.ID] = binding.Tokens[0].TokenValueID
		}
		if fact.BackingTokenID != tokens[ids[0]] || fact.MemberTokenID != tokens[ids[1]] ||
			fact.ResidentTokenID != tokens[ids[2]] || fact.TakenTokenID != tokens[ids[3]] {
			t.Fatalf("move-out generations do not match the four verified bindings: %v", fact)
		}
	}
	if fact == nil {
		t.Fatal("missing nominal take function")
	}
	for _, fn := range program.Funcs {
		if fn.Name != "main" {
			continue
		}
		var takes, puts, exits int
		var localToken, backingToken int
		for _, op := range fn.Instrs {
			switch op.Kind {
			case ir.IRCollectionPutV1:
				puts++
			case ir.IRCollectionTakeV1:
				takes++
				if op.ReleaseProducePlan.BindingID != fact.TakenBindingID ||
					op.ReleaseProducePlan.ActionID != takeID || len(op.CollectionTokenLocals) != 1 {
					t.Fatal("ordinary take did not produce the mapped local binding")
				}
				localToken = op.CollectionTokenLocals[0]
			case ir.IRDropOwned, ir.IRReleaseAllocation:
				want := []string{fact.TakenBindingID, fact.TakenBindingID,
					fact.BackingBindingID, fact.BackingBindingID}
				if takes != 1 || exits >= len(want) || op.ReleasePlan.BindingID != want[exits] ||
					!op.HasOwnerToken || (op.Kind == ir.IRDropOwned) != (exits%2 == 0) {
					t.Fatalf("unexpected cleanup %d after %d take(s): %v", exits, takes, op.ReleasePlan)
				}
				if exits < 2 {
					if op.OwnerTokenLocal != localToken || op.ReleaseLeafPath != fact.LeafPath ||
						op.ReleaseLeafDescriptor != fact.MemberDescriptor || op.CollectionOptionalV4 != nil {
						t.Fatal("taken local cleanup did not use its original member leaf and token")
					}
				} else if exits == 2 {
					backingToken = op.OwnerTokenLocal
					if backingToken == localToken || op.CollectionOptionalV4 == nil {
						t.Fatal("backing cleanup did not scan with its own token")
					}
				} else if op.OwnerTokenLocal != backingToken {
					t.Fatal("backing drop and release did not use the same token")
				}
				exits++
			}
		}
		if takes != 1 || puts != 1 || exits != 4 {
			t.Fatalf("expected one put, one take and two cleanup pairs: %d/%d/%d", puts, takes, exits)
		}
		return
	}
	t.Fatal("missing optimized nominal take function")
}

func TestNominalOptionalCaptureFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fetch() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func standalone() -> Int uses alloc, mem:
    let original: Box = Box(member: fetch())
    let alias: Box? = original
    return 0
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(2)
    let x: Box? = Box(member: fetch())
    a[0] = x
    let y: Box? = none
    a[1] = y
    return a.len - 2
`
	state := checkOptionalCaptureFinalIRV4(t, source, "main", 0)
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "standalone" {
			continue
		}
		if _, capture := state.Plan.FlatOptionalCaptureBindingsV4(fn.Name); capture ||
			len(fn.ReleaseBindings) != 1 || len(fn.CleanupPlan) != 1 ||
			fn.CleanupPlan[0].ReleaseBindingID != fn.ReleaseBindings[0].ID ||
			fn.CleanupPlan[0].OwnerPath != "original.member" {
			t.Fatal("standalone optional did not retain the original member owner")
		}
		return
	}
	t.Fatal("missing standalone optional control")
}

func TestNominalOptionalConditionalCaptureFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fetch() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func select_slot(flag: Bool) -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(1)
    if flag:
        let x: Box? = Box(member: fetch())
        a[0] = x
    else:
        let y: Box? = none
        a[0] = y
    return a.len - 1
func main() -> Int uses alloc, mem:
    return select_slot(true)
`
	checkOptionalCaptureFinalIRV4(t, source, "select_slot", 1)
}

func TestNominalOptionalRetirementFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fetch() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(1)
    let x: Box? = Box(member: fetch())
    a[0] = x
    let y: Box? = none
    a[0] = y
    return a.len - 1
`
	state := checkOptionalCaptureFinalIRV4(t, source, "main", 0)
	ids, _ := state.Plan.FlatOptionalCaptureBindingsV4("main")
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "main" {
			continue
		}
		if len(fn.CleanupPlan) != 1 || fn.CleanupPlan[0].ReleaseBindingID != ids[0] {
			t.Fatal("expected only the original backing cleanup")
		}
		bindings := map[string]plir.ReleaseBindingV1{}
		for _, binding := range fn.ReleaseBindings {
			bindings[binding.ID] = binding
		}
		member, resident := bindings[ids[1]], bindings[ids[2]]
		if len(member.Tokens) != 1 || len(resident.Tokens) != 1 {
			t.Fatal("expected one member and one guarded resident token")
		}
		firstPut := ""
		for _, op := range fn.Ops {
			if fact := op.CollectionElementStoreV2; fact != nil {
				if firstPut == "" {
					if fact.RetirementV4 != nil {
						t.Fatal("the initial put cannot retire a resident")
					}
					firstPut = op.ID
					continue
				}
				row := fact.RetirementV4
				if row == nil || row.InitialPutID != firstPut || row.BackingBindingID != ids[0] ||
					row.Slot != 0 || row.MemberBindingID != ids[1] ||
					row.ResidentBindingID != ids[2] || row.LeafPath != "value/member" ||
					row.MemberDescriptor != member.DescriptorID ||
					row.MemberTokenID != member.Tokens[0].TokenValueID ||
					row.ResidentTokenID != resident.Tokens[0].TokenValueID ||
					len(op.ReleaseUses) != 1 || op.ReleaseUses[0].BindingID != ids[3] ||
					op.ReleaseUses[0].Role != plir.ReleaseUseTransfer {
					t.Fatal("replacement did not retain the initial put's resident")
				}
				return
			}
		}
	}
	t.Fatal("missing nominal replacement")
}

func TestNominalOptionalPresentReplacementFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(1)
    let old: Box? = Box(member: first())
    a[0] = old
    let next: Box? = Box(member: second())
    a[0] = next
    return a.len - 1
`
	state := checkOptionalCaptureFinalIRV4(t, source, "main", 0)
	ids, _ := state.Plan.FlatOptionalCaptureBindingsV4("main")
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "main" {
			continue
		}
		if len(fn.CleanupPlan) != 1 || fn.CleanupPlan[0].ReleaseBindingID != ids[0] {
			t.Fatal("expected one terminal cleanup on the original backing")
		}
		values := map[string]plir.ReleaseBindingV1{}
		for _, binding := range fn.ReleaseBindings {
			values[binding.ID] = binding
		}
		member, incoming := values[ids[1]], values[ids[4]]
		old, next := values[ids[2]], values[ids[3]]
		if len(member.Tokens) != 1 || len(incoming.Tokens) != 1 ||
			len(old.Tokens) != 1 || len(next.Tokens) != 1 {
			t.Fatal("expected four verified token bindings for the two transfers")
		}
		firstPut := ""
		for _, op := range fn.Ops {
			if op.CollectionElementStoreV2 == nil {
				continue
			}
			if firstPut == "" {
				firstPut = op.ID
				continue
			}
			row := op.CollectionElementStoreV2.RetirementV4
			if row == nil || row.InitialPutID != firstPut || row.BackingBindingID != ids[0] ||
				row.Slot != 0 || row.MemberBindingID != member.ID ||
				row.IncomingBindingID != incoming.ID || row.IncomingBindingID == member.ID ||
				row.MemberTokenID != member.Tokens[0].TokenValueID ||
				row.IncomingTokenID != incoming.Tokens[0].TokenValueID ||
				row.IncomingTokenID == row.MemberTokenID ||
				row.ResidentTokenID != old.Tokens[0].TokenValueID ||
				row.NewResidentTokenID != next.Tokens[0].TokenValueID ||
				len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != plir.ReleaseUseTransfer ||
				op.ReleaseUses[0].BindingID != next.ID {
				t.Fatal("replacement lost the distinct resident retirement or incoming transfer")
			}
			return
		}
	}
	t.Fatal("missing verified replacement put")
}

func TestNominalOptionalTwoLiveSlotsFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(2)
    let left: Box? = Box(member: first())
    a[0] = left
    let right: Box? = Box(member: second())
    a[1] = right
    return a.len - 2
`
	state := checkOptionalCaptureFinalIRV4(t, source, "main", 0)
	ids, _ := state.Plan.FlatOptionalCaptureBindingsV4("main")
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "main" {
			continue
		}
		if len(fn.CleanupPlan) != 1 || fn.CleanupPlan[0].ReleaseBindingID != ids[0] {
			t.Fatal("expected only terminal cleanup of the original backing")
		}
		tokenIDs := map[string]bool{}
		for _, binding := range fn.ReleaseBindings {
			if len(binding.Tokens) != 1 || tokenIDs[binding.Tokens[0].TokenValueID] {
				t.Fatal("the backing, members and guarded binds must hold distinct tokens")
			}
			tokenIDs[binding.Tokens[0].TokenValueID] = true
		}
		slot := 0
		for _, op := range fn.Ops {
			store := op.CollectionElementStoreV2
			if store == nil {
				continue
			}
			if slot > 1 || op.Kind != plir.OpIndexStore || store.RetirementV4 != nil ||
				len(op.Inputs) != 3 || op.Inputs[0] != "a" ||
				op.Inputs[1] != [2]string{"0", "1"}[slot] ||
				len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != plir.ReleaseUseTransfer ||
				op.ReleaseUses[0].BindingID != ids[2+slot] {
				t.Fatal("each live slot must receive its own verified transfer without retirement")
			}
			slot++
		}
		if slot != 2 || len(tokenIDs) != 5 {
			t.Fatal("expected two present slots with independent members and one backing")
		}
		return
	}
	t.Fatal("missing two-live-slot capture")
}

func TestNominalOptionalInitializationFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(3)
    let left: Box? = Box(member: first())
    a[2] = left
    let gap: Box? = none
    a[0] = gap
    let right: Box? = Box(member: second())
    a[1] = right
    return a.len - 3
`
	state := checkOptionalCaptureFinalIRWithTagsV4(t, source, "main", 3, 0)
	ids, _ := state.Plan.FlatOptionalCaptureBindingsV4("main")
	if len(ids) != 6 {
		t.Fatalf("expected one backing, two members and three guarded births: %v", ids)
	}
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "main" {
			continue
		}
		if len(fn.CleanupPlan) != 1 || fn.CleanupPlan[0].ReleaseBindingID != ids[0] {
			t.Fatal("expected only terminal cleanup of the original backing")
		}
		var indices, bindings []string
		tokens := map[string]bool{}
		for _, binding := range fn.ReleaseBindings {
			if len(binding.Tokens) != 1 || tokens[binding.Tokens[0].TokenValueID] {
				t.Fatal("the backing, fresh members and guarded births must have distinct tokens")
			}
			tokens[binding.Tokens[0].TokenValueID] = true
		}
		for _, op := range fn.Ops {
			if fact := op.CollectionElementStoreV2; fact != nil {
				if fact.RetirementV4 != nil || len(op.ReleaseUses) != 1 ||
					op.ReleaseUses[0].Role != plir.ReleaseUseTransfer {
					t.Fatal("initialization must transfer exactly one guarded binding without retirement")
				}
				indices = append(indices, op.Inputs[1])
				bindings = append(bindings, op.ReleaseUses[0].BindingID)
			}
		}
		if !slices.Equal(indices, []string{"2", "0", "1"}) ||
			!slices.Equal(bindings, []string{ids[2], ids[3], ids[5]}) || len(tokens) != len(ids) {
			t.Fatalf("wrong initialization transfers: slots=%v bindings=%v", indices, bindings)
		}
		return
	}
	t.Fatal("missing nominal initialization capture")
}

func TestNominalOptionalAllNoneInitializationFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(1)
    let empty: Box? = none
    a[0] = empty
    return a.len - 1
`
	checkOptionalCaptureFinalIRWithTagsV4(t, source, "main", 1, 0)
}

func TestNominalOptionalRepeatedProducerInitializationFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(4)
    let empty: Box? = none
    a[2] = empty
    let first: Box? = Box(member: fresh())
    a[3] = first
    let second: Box? = Box(member: fresh())
    a[1] = second
    let third: Box? = Box(member: fresh())
    a[0] = third
    return a.len - 4
`
	checkOptionalCaptureFinalIRWithTagsV4(t, source, "main", 4, 0)
}

func TestNominalOptionalLegacyPartialCaptureFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(4)
    let first: Box? = Box(member: fresh())
    a[1] = first
    let empty: Box? = none
    a[3] = empty
    return a.len - 4
`
	checkOptionalCaptureFinalIRV4(t, source, "main", 0)
}

func TestNominalOptionalStructuralPartialInitializationFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(6)
    let left: Box? = Box(member: first())
    a[4] = left
    let empty: Box? = none
    a[1] = empty
    let right: Box? = Box(member: second())
    a[3] = right
    return a.len - 6
`
	state := checkOptionalCaptureFinalIRWithTagsV4(t, source, "main", 3, 0)
	ids, _ := state.Plan.FlatOptionalCaptureBindingsV4("main")
	if len(ids) != 6 {
		t.Fatalf("expected one backing, two members and three initialized slots: %v", ids)
	}
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "main" {
			continue
		}
		if len(fn.CleanupPlan) != 1 || fn.CleanupPlan[0].ReleaseBindingID != ids[0] {
			t.Fatal("expected only terminal cleanup of the original backing")
		}
		var slots, stores, emptyBirths []string
		for _, op := range fn.Ops {
			if _, absent, marked := plir.OptionalRootSlotOperationV2(op); marked && absent {
				if len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != plir.ReleaseUseProduce {
					t.Fatal("explicit none must have a guarded birth but no member move")
				}
				emptyBirths = append(emptyBirths, op.ReleaseUses[0].BindingID)
			}
			if fact := op.CollectionElementStoreV2; fact != nil {
				if fact.RetirementV4 != nil || len(op.Inputs) != 3 || op.Inputs[0] != "a" ||
					len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != plir.ReleaseUseTransfer {
					t.Fatal("expected an ordinary guarded transfer to the backing")
				}
				slots = append(slots, op.Inputs[1])
				stores = append(stores, op.ReleaseUses[0].BindingID)
			}
		}
		if !slices.Equal(slots, []string{"4", "1", "3"}) ||
			!slices.Equal(stores, []string{ids[2], ids[3], ids[5]}) ||
			!slices.Equal(emptyBirths, []string{ids[3]}) {
			t.Fatalf("wrong sparse state: puts=%v transfers=%v none=%v", slots, stores, emptyBirths)
		}
		return
	}
	t.Fatal("missing nominal partial initialization")
}

func TestNominalOptionalMemberObservationFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(4)
    let present: Box? = Box(member: fresh())
    a[2] = present
    var length: Int = 0
    if let view = a[2]:
        length = view.member.len
    return length
`
	state := checkOptionalCaptureFinalIRWithTagsV4(t, source, "main", 1, 1)
	ids, _ := state.Plan.FlatOptionalCaptureBindingsV4("main")
	if len(ids) != 3 {
		t.Fatalf("expected the backing, member and guarded birth only: %v", ids)
	}
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "main" {
			continue
		}
		if len(fn.ReleaseBindings) != 3 || len(fn.CleanupPlan) != 1 ||
			fn.CleanupPlan[0].ReleaseBindingID != ids[0] {
			t.Fatal("observation must not add a releasable owner or change backing cleanup")
		}
		reads := 0
		for _, op := range fn.Ops {
			if op.CollectionElementReadV2 != nil {
				if op.Kind != plir.OpIndexLoad || !slices.Equal(op.Inputs, []string{"a", "2"}) ||
					len(op.Outputs) != 0 || len(op.ReleaseUses) != 0 {
					t.Fatal("expected a non-owning read of the exact initialized slot")
				}
				reads++
			}
		}
		if reads != 1 {
			t.Fatalf("expected one ordinary observation, got %d", reads)
		}
		return
	}
	t.Fatal("missing nominal optional observation")
}

func TestNominalOptionalConditionalRefillFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func original() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func take_slot(flag: Bool) -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(1)
    if flag:
        let present: Box? = Box(member: original())
        a[0] = present
    else:
        let empty: Box? = none
        a[0] = empty
    let taken: Box? = a[0]
    let incoming: Box? = Box(member: fresh())
    a[0] = incoming
    var length: Int = 3
    if let view = taken:
        length = view.member.len
    return length
func main() -> Int uses alloc, mem:
    let present: Int = take_slot(true)
    let absent: Int = take_slot(false)
    return present + absent
`
	state, optimized := checkOptionalCaptureFinalIRProgramV4(t, source, "take_slot", 3, 3)
	var takeID, refillID string
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "take_slot" {
			continue
		}
		if len(fn.Ops) != 19 || len(fn.ReleaseBindings) != 7 || len(fn.CleanupPlan) != 2 {
			t.Fatal("expected two filled predecessors, one take, one refill and one cleanup pair")
		}
		present, empty, take, put := fn.Ops[6], fn.Ops[8], fn.Ops[9], fn.Ops[14]
		moved, store := take.CollectionOptionalMoveOutV4, put.CollectionElementStoreV2
		if moved == nil || moved.InitialPutID != present.ID || present.Block == empty.Block ||
			put.Block != take.Block || store == nil || store.RetirementV4 != nil ||
			len(put.Inputs) != 3 || !slices.Equal(put.Inputs[:2], take.Inputs) ||
			fn.CleanupPlan[0].ReleaseBindingID != moved.TakenBindingID ||
			fn.CleanupPlan[1].ReleaseBindingID != moved.BackingBindingID {
			t.Fatal("expected the same take and backing, with no replacement release")
		}
		ref := store.RefillV4
		if ref == nil || ref.TakeID != take.ID || ref.MemberBindingID == moved.MemberBindingID ||
			ref.MemberTokenID == moved.MemberTokenID || ref.ResidentBindingID == moved.ResidentBindingID {
			t.Fatal("expected the take's exact hole and a separate fresh member")
		}
		takeID, refillID = take.ID, put.ID
	}
	if takeID == "" {
		t.Fatal("missing checked conditional refill")
	}
	for _, fn := range optimized.Funcs {
		if fn.Name != "take_slot" {
			continue
		}
		var transitions []ir.IRInstrKind
		for _, op := range fn.Instrs {
			switch op.Kind {
			case ir.IRCollectionLoadV1:
				t.Fatal("the projection must read the old taken local, not the refill")
			case ir.IRCollectionPutV1:
				refill := op.ReleaseTransferPlan.ActionID == refillID
				if op.CollectionPutEmptyOnly != refill || refill && (len(transitions) != 3 ||
					op.ProofID != "") {
					t.Fatal("only the post-take refill may use ordinary bounds-checked empty-only put")
				}
				transitions = append(transitions, op.Kind)
			case ir.IRCollectionTakeV1:
				if op.ReleaseProducePlan.ActionID != takeID || op.ProofID != "" {
					t.Fatal("missing the ordinary bounds-checked take")
				}
				transitions = append(transitions, op.Kind)
			}
		}
		if !slices.Equal(transitions, []ir.IRInstrKind{
			ir.IRCollectionPutV1, ir.IRCollectionPutV1, ir.IRCollectionTakeV1, ir.IRCollectionPutV1,
		}) {
			t.Fatalf("unexpected collection transitions: %v", transitions)
		}
		return
	}
	t.Fatal("missing optimized conditional refill")
}

func TestNominalOptionalConditionalTakeFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func take_slot(flag: Bool) -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(1)
    if flag:
        let present: Box? = Box(member: fresh())
        a[0] = present
    else:
        let empty: Box? = none
        a[0] = empty
    let taken: Box? = a[0]
    var length: Int = 3
    if let view = taken:
        length = view.member.len
    return length
func main() -> Int uses alloc, mem:
    let present: Int = take_slot(true)
    let absent: Int = take_slot(false)
    return present + absent
`
	state, optimized := checkOptionalCaptureFinalIRProgramV4(t, source, "take_slot", 2, 3)
	var takeID string
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "take_slot" {
			continue
		}
		if len(fn.Ops) != 14 || len(fn.ReleaseBindings) != 5 || len(fn.CleanupPlan) != 2 {
			t.Fatal("expected guarded slots on both predecessors and one taken-local cleanup")
		}
		present, birth, none, take := fn.Ops[6], fn.Ops[7], fn.Ops[8], fn.Ops[9]
		_, absent, guarded := plir.OptionalRootSlotOperationV2(birth)
		fact := take.CollectionOptionalMoveOutV4
		if fact == nil || fact.InitialPutID != present.ID || !guarded || !absent ||
			len(birth.ReleaseUses) != 1 || birth.ReleaseUses[0].Role != plir.ReleaseUseProduce ||
			present.Block == none.Block || take.Block == present.Block || take.Block == none.Block ||
			none.CollectionElementStoreV2 == nil || none.CollectionElementStoreV2.RetirementV4 != nil ||
			len(none.Inputs) != 3 || !slices.Equal(none.Inputs[:2], []string{"a", "0"}) ||
			!slices.Equal(take.Inputs, none.Inputs[:2]) ||
			fn.CleanupPlan[0].ReleaseBindingID != fact.TakenBindingID ||
			len(fn.CleanupPlan[0].GuardIDs) != 1 ||
			fn.CleanupPlan[1].ReleaseBindingID != fact.BackingBindingID {
			t.Fatal("missing exact filled predecessors, common take or guarded cleanup")
		}
		takeID = take.ID
	}
	if takeID == "" {
		t.Fatal("missing checked conditional take")
	}
	for _, fn := range optimized.Funcs {
		if fn.Name != "take_slot" {
			continue
		}
		puts, takes := 0, 0
		for _, op := range fn.Instrs {
			switch op.Kind {
			case ir.IRCollectionLoadV1:
				t.Fatal("the observation must use the taken local")
			case ir.IRCollectionPutV1:
				puts++
			case ir.IRCollectionTakeV1:
				if puts != 2 || op.ProofID != "" || op.ReleaseProducePlan.ActionID != takeID {
					t.Fatal("expected one ordinary bounds-checked take after both put arms")
				}
				takes++
			}
		}
		if puts != 2 || takes != 1 {
			t.Fatalf("got %d puts and %d takes", puts, takes)
		}
		return
	}
	t.Fatal("missing optimized conditional take")
}

func TestNominalOptionalConditionalObservationFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func read_slot(flag: Bool) -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(1)
    if flag:
        let present: Box? = Box(member: fresh())
        a[0] = present
    else:
        let empty: Box? = none
        a[0] = empty
    var length: Int = 3
    if let view = a[0]:
        length = view.member.len
    return length
func main() -> Int uses alloc, mem:
    let present: Int = read_slot(true)
    let absent: Int = read_slot(false)
    return present + absent
`
	state := checkOptionalCaptureFinalIRWithTagsV4(t, source, "read_slot", 2, 2)
	ids, _ := state.Plan.FlatOptionalCaptureBindingsV4("read_slot")
	if len(ids) != 5 || ids[4] != "" {
		t.Fatalf("expected the backing, one member and two guarded claims: %v", ids)
	}
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "read_slot" {
			continue
		}
		if len(fn.ReleaseBindings) != 4 || len(fn.CleanupPlan) != 1 ||
			fn.CleanupPlan[0].ReleaseBindingID != ids[0] {
			t.Fatal("expected only original backing cleanup, with no read owner")
		}
		var transfers []string
		read := false
		for _, op := range fn.Ops {
			if op.CollectionElementStoreV2 != nil {
				if read || len(op.Inputs) != 3 || !slices.Equal(op.Inputs[:2], []string{"a", "0"}) ||
					op.CollectionElementStoreV2.RetirementV4 != nil ||
					len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != plir.ReleaseUseTransfer {
					t.Fatal("expected one initialization to the same slot from each arm")
				}
				transfers = append(transfers, op.ReleaseUses[0].BindingID)
			}
			if op.CollectionElementReadV2 != nil {
				if read || !slices.Equal(transfers, []string{ids[2], ids[3]}) ||
					op.Kind != plir.OpIndexLoad || !slices.Equal(op.Inputs, []string{"a", "0"}) ||
					len(op.Outputs) != 0 || len(op.ReleaseUses) != 0 {
					t.Fatal("expected one non-owning read after both verified predecessors")
				}
				read = true
			}
		}
		if !read {
			t.Fatal("missing joined observation")
		}
		return
	}
	t.Fatal("missing conditional nominal observation capture")
}

func TestNominalOptionalStructuralObservationFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(6)
    let left: Box? = Box(member: first())
    a[4] = left
    let empty: Box? = none
    a[1] = empty
    let right: Box? = Box(member: second())
    a[3] = right
    var length: Int = 3
    if let view = a[%s]:
        length = view.member.len
    return length
`
	for _, site := range []struct{ name, slot string }{{"present", "3"}, {"none", "1"}} {
		t.Run(site.name, func(t *testing.T) {
			state := checkOptionalCaptureFinalIRWithTagsV4(
				t, fmt.Sprintf(source, site.slot), "main", 3, 1,
			)
			ids, _ := state.Plan.FlatOptionalCaptureBindingsV4("main")
			if len(ids) != 6 {
				t.Fatalf("expected backing, two members and three guarded claims: %v", ids)
			}
			for _, fn := range state.PLIR.Funcs {
				if fn.Name != "main" {
					continue
				}
				if len(fn.ReleaseBindings) != len(ids) || len(fn.CleanupPlan) != 1 ||
					fn.CleanupPlan[0].ReleaseBindingID != ids[0] {
					t.Fatal("observation must leave exactly the original backing cleanup")
				}
				var slots, transfers []string
				read := false
				for _, op := range fn.Ops {
					if store := op.CollectionElementStoreV2; store != nil {
						if read || len(op.Inputs) != 3 || op.Inputs[0] != "a" ||
							store.RetirementV4 != nil || len(op.ReleaseUses) != 1 ||
							op.ReleaseUses[0].Role != plir.ReleaseUseTransfer {
							t.Fatal("expected only ordinary puts before observation")
						}
						slots = append(slots, op.Inputs[1])
						transfers = append(transfers, op.ReleaseUses[0].BindingID)
					}
					if op.CollectionElementReadV2 != nil {
						if read || !slices.Equal(slots, []string{"4", "1", "3"}) ||
							!slices.Equal(transfers, []string{ids[2], ids[3], ids[5]}) ||
							!slices.Equal(op.Inputs, []string{"a", site.slot}) ||
							op.Kind != plir.OpIndexLoad ||
							len(op.Outputs) != 0 || len(op.ReleaseUses) != 0 {
							t.Fatal("expected one non-owning read of the selected written slot")
						}
						read = true
					}
				}
				if !read {
					t.Fatal("missing selected observation")
				}
				return
			}
			t.Fatal("missing nominal structural observation")
		})
	}
}

func TestNominalOptionalBoundedReadIndexFinalIRV4(t *testing.T) {
	const source = `struct Box:
    member: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func read_slot(flag: Bool) -> Int uses alloc, mem:
    var a: [](Box?) = core.collection_new<Box?>(6)
    let left: Box? = Box(member: first())
    a[4] = left
    let empty: Box? = none
    a[1] = empty
    let right: Box? = Box(member: second())
    a[3] = right
    var selected: Int = 1
    if flag:
        selected = 3
    var length: Int = 2
    if let view = a[selected]:
        length = view.member.len
    return length
func main() -> Int uses alloc, mem:
    let present: Int = read_slot(true)
    let absent: Int = read_slot(false)
    return present + absent
`
	state := checkOptionalCaptureFinalIRWithTagsV4(t, source, "read_slot", 3, 2)
	ids, _ := state.Plan.FlatOptionalCaptureBindingsV4("read_slot")
	if len(ids) != 6 {
		t.Fatalf("expected the backing, two members and three guarded claims: %v", ids)
	}
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "read_slot" {
			continue
		}
		if len(fn.ReleaseBindings) != len(ids) || len(fn.CleanupPlan) != 1 ||
			fn.CleanupPlan[0].ReleaseBindingID != ids[0] {
			t.Fatal("expected only original backing cleanup, with no read owner")
		}
		var slots []string
		read := false
		for _, op := range fn.Ops {
			if store := op.CollectionElementStoreV2; store != nil {
				if read || len(op.Inputs) != 3 || op.Inputs[0] != "a" || store.RetirementV4 != nil {
					t.Fatal("expected only ordinary initialization before the read")
				}
				slots = append(slots, op.Inputs[1])
			}
			if op.CollectionElementReadV2 != nil {
				if read || !slices.Equal(slots, []string{"4", "1", "3"}) ||
					!slices.Equal(op.Inputs, []string{"a", "selected"}) ||
					op.Kind != plir.OpIndexLoad || len(op.Outputs) != 0 || len(op.ReleaseUses) != 0 {
					t.Fatal("expected one non-owning read through the selected index")
				}
				read = true
			}
		}
		if !read {
			t.Fatal("missing bounded-index observation")
		}
		return
	}
	t.Fatal("missing bounded nominal optional read")
}

func checkOptionalCaptureFinalIRV4(
	t *testing.T, source, function string, runtimeBranches int,
) *memorypipeline.State {
	t.Helper()
	return checkOptionalCaptureFinalIRWithTagsV4(t, source, function, 2, runtimeBranches)
}

func checkOptionalCaptureFinalIRWithTagsV4(
	t *testing.T, source, function string, tagBranches, runtimeBranches int,
) *memorypipeline.State {
	t.Helper()
	state, _ := checkOptionalCaptureFinalIRProgramV4(t, source, function, tagBranches, runtimeBranches)
	return state
}

func checkOptionalCaptureFinalIRProgramV4(
	t *testing.T, source, function string, tagBranches, runtimeBranches int,
) (*memorypipeline.State, *ir.IRProgram) {
	t.Helper()
	checked := checkFlatOptionalCaptureSourceV4(t, source)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if _, captured := state.Plan.FlatOptionalCaptureBindingsV4(function); !captured {
		t.Fatalf("no V4 capture in the release plan for %s", function)
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	if err := validation.ValidateAllocationLowering(state.Plan, result.Program); err != nil {
		t.Fatal(err)
	}
	branches := func() int {
		count := 0
		for _, fn := range result.Program.Funcs {
			if fn.Name != function {
				continue
			}
			for _, instr := range fn.Instrs {
				if instr.Kind == ir.IRJmpIfZero {
					count++
				}
			}
		}
		return count
	}
	if got := branches(); got != tagBranches+runtimeBranches {
		t.Fatalf("expected %d lowered tag branches and %d runtime branches, got %d",
			tagBranches, runtimeBranches, got)
	}
	snapshot, err := state.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	report, err := opt.NewManager().RunWithOptions(result.Program,
		opt.Options{MemoryFacts: snapshot, OmitDumps: true}, opt.RegisteredPasses()...)
	if err != nil {
		t.Fatal(err)
	}
	delta, err := fromoptimizer.Delta(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyOptimization(delta); err != nil {
		t.Fatal(err)
	}
	if got := branches(); got != runtimeBranches {
		t.Fatalf("expected only %d runtime branches after tag folding, got %d", runtimeBranches, got)
	}
	if err := state.CheckFlatOptionalCapturePlanV4(); err != nil {
		t.Fatal(err)
	}
	if err := validation.ValidateAllocationLowering(state.Plan, result.Program); err != nil {
		t.Fatal(err)
	}
	if _, err := validation.CheckBoundsProofsWithPLIR(result.Program, state.PLIR); err != nil {
		t.Fatal(err)
	}
	return state, result.Program
}

func TestFlatOptionalCaptureLeavesCombinedABIV4(t *testing.T) {
	const source = `func fetch() -> []u8
uses alloc, mem, privacy
privacy:
    return core.make_u8(4)
func main() -> Int
uses alloc, mem, privacy
privacy:
    var a: []([]u8?) = core.collection_new<[]u8?>(2)
    let x: []u8? = fetch()
    a[0] = x
    let y: []u8? = none
    a[1] = y
    return a.len - 2
`
	checked := checkFlatOptionalCaptureSourceV4(t, source)
	wantSlots := callabi.LinuxX64MemoryBindingSlotCountV3 + callabi.LinuxX64PrivacyContextSlotCountV3
	for _, name := range []string{"main", "fetch"} {
		abi, err := physicalabi.DeriveLinuxX64FunctionV3WithReleaseDescriptors(
			name, checked.FuncSigs[name], checked.Types, checked.ReleaseDescriptors,
		)
		if err != nil {
			t.Fatal(err)
		}
		if abi == nil || !abi.RequiresMemDomain || !abi.RequiresPrivacyContext ||
			abi.PhysicalParamSlots != wantSlots {
			t.Fatalf("%s did not select the combined checked ABI: %+v", name, abi)
		}
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if state.Plan.HasFlatOptionalCapturesV4() {
		t.Fatal("the Memory-only capture obligation attached to a combined ABI")
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	frames, directCalls := 0, 0
	for _, fn := range result.Program.Funcs {
		if fn.Name != "main" && fn.Name != "fetch" {
			continue
		}
		frames++
		if fn.ParamSlots != wantSlots {
			t.Fatalf("%s lowered with %d parameters, want %d", fn.Name, fn.ParamSlots, wantSlots)
		}
		for _, instr := range fn.Instrs {
			if fn.Name == "main" && instr.Kind == ir.IRCall && instr.Name == "fetch" {
				directCalls++
				if instr.ArgSlots != wantSlots {
					t.Fatalf("direct call lowered with %d arguments, want %d", instr.ArgSlots, wantSlots)
				}
			}
		}
	}
	if frames != 2 || directCalls != 1 {
		t.Fatalf("combined ABI lowering produced %d frames and %d direct calls", frames, directCalls)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	if err := validation.ValidateAllocationLowering(state.Plan, result.Program); err != nil {
		t.Fatal(err)
	}
}

func checkFlatOptionalCaptureSourceV4(t *testing.T, source string) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "optional.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}
