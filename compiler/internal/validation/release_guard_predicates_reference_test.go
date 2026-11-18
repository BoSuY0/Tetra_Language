package validation

import (
	"math/rand"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
)

// releaseGuardPredicatesForTestV1 reads the guards of every release, and
// looks through the whole function for a second use of each skip label.
func releaseGuardPredicatesForTestV1(fn ir.IRFunc) [][]releaseGuardPredicateV1 {
	var events [][]releaseGuardPredicateV1
	for index, instr := range fn.Instrs {
		if !instr.HasReleaseAuthorityV1() {
			continue
		}
		loads, after := 1, index+2
		switch instr.Kind {
		case ir.IRDropOwned:
		case ir.IRMemoryRawDropV1:
			loads, after = 5, index+1
		default:
			continue
		}
		var predicates []releaseGuardPredicateV1
		if index >= loads && after < len(fn.Instrs) && fn.Instrs[after].Kind == ir.IRLabel {
			skip := fn.Instrs[after].Label
			unique := true
			for i, op := range fn.Instrs {
				if i != after && op.Kind == ir.IRLabel && op.Label == skip {
					unique = false
					break
				}
			}
			for end := index - loads; unique && end >= 2; {
				jump := fn.Instrs[end-1]
				if jump.Kind != ir.IRJmpIfZero || jump.Label != skip {
					break
				}
				last := fn.Instrs[end-2]
				predicate := releaseGuardPredicateV1{kind: last.Kind}
				width := 0
				switch {
				case last.Kind == ir.IRLoadLocal:
					width, predicate.local = 2, last.Local
				case last.Kind == ir.IRTestBitI64 && end >= 3 &&
					fn.Instrs[end-3].Kind == ir.IRLoadLocal:
					width, predicate.local = 3, fn.Instrs[end-3].Local
					predicate.constant = last.Imm
				case last.Kind == ir.IRCmpEqI32 && end >= 4 &&
					fn.Instrs[end-3].Kind == ir.IRConstI32 &&
					fn.Instrs[end-4].Kind == ir.IRLoadLocal:
					width, predicate.local = 4, fn.Instrs[end-4].Local
					predicate.constant = fn.Instrs[end-3].Imm
				default:
					break
				}
				if width == 0 {
					break
				}
				predicates = append(predicates, predicate)
				end -= width
			}
		}
		events = append(events, predicates)
	}
	return events
}

// releaseAuthorityEventsForTestV1 lists the authority of every instruction
// that carries any.
func releaseAuthorityEventsForTestV1(fn ir.IRFunc) []releaseAuthorityEventV1 {
	var events []releaseAuthorityEventV1
	for _, instr := range fn.Instrs {
		if !instr.HasReleaseAuthorityV1() {
			continue
		}
		events = append(events, releaseAuthorityEventV1{
			kind:            instr.Kind,
			releaseKind:     instr.ReleaseKind,
			leafPath:        instr.ReleaseLeafPath,
			leafDescriptor:  instr.ReleaseLeafDescriptor,
			plan:            instr.ReleasePlan,
			producePlan:     instr.ReleaseProducePlan,
			transferPlan:    instr.ReleaseTransferPlan,
			consumePlan:     instr.ReleaseConsumePlan,
			islandResults:   instr.IslandResultPlansV2,
			ownerToken:      instr.HasOwnerToken,
			consumeToken:    instr.HasConsumeOwnerToken,
			ownershipDomain: instr.OwnershipDomain,
		})
	}
	return events
}

// releaseGuardStreamForTestV1 strings guarded and bare releases together
// with noise. Labels come from a small range, so some skip labels have a
// second use and some jumps aim at the label of another release.
func releaseGuardStreamForTestV1(random *rand.Rand, blocks, labels int) []ir.IRInstr {
	var instrs []ir.IRInstr
	label := func() int { return random.Intn(labels) }
	noise := func() ir.IRInstr {
		switch random.Intn(9) {
		case 0:
			return ir.IRInstr{Kind: ir.IRLabel, Label: label()}
		case 1:
			return ir.IRInstr{Kind: ir.IRJmpIfZero, Label: label()}
		case 2:
			return ir.IRInstr{Kind: ir.IRLoadLocal, Local: random.Intn(6)}
		case 3:
			return ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(random.Intn(4))}
		case 4:
			return ir.IRInstr{Kind: ir.IRCmpEqI32}
		case 5:
			return ir.IRInstr{Kind: ir.IRTestBitI64, Imm: int32(random.Intn(64))}
		case 6:
			return ir.IRInstr{Kind: ir.IRStoreLocal, Local: random.Intn(6), HasOwnerToken: true}
		case 7:
			if random.Intn(2) == 0 {
				return ir.IRInstr{Kind: ir.IRCall, Name: "callee", ReleaseLeafPath: "leaf"}
			}
			return ir.IRInstr{Kind: ir.IRCall, IslandResultPlansV2: []ir.IRIslandResultPlanV2{
				{Slot: random.Intn(3), Guards: make([]ir.IRIslandResultGuardV2, random.Intn(2))},
			}}
		default:
			return ir.IRInstr{Kind: ir.IRAddI32}
		}
	}
	for block := 0; block < blocks; block++ {
		for count := random.Intn(4); count > 0; count-- {
			instrs = append(instrs, noise())
		}
		if random.Intn(8) == 0 {
			continue
		}
		skip := label()
		for guards := random.Intn(4); guards > 0; guards-- {
			local := random.Intn(6)
			switch random.Intn(4) {
			case 0:
				instrs = append(instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: local})
			case 1:
				instrs = append(instrs,
					ir.IRInstr{Kind: ir.IRLoadLocal, Local: local},
					ir.IRInstr{Kind: ir.IRTestBitI64, Imm: int32(random.Intn(64))},
				)
			case 2:
				instrs = append(instrs,
					ir.IRInstr{Kind: ir.IRLoadLocal, Local: local},
					ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(random.Intn(9))},
					ir.IRInstr{Kind: ir.IRCmpEqI32},
				)
			default:
				instrs = append(instrs, noise())
			}
			target := skip
			if random.Intn(10) == 0 {
				target = label()
			}
			instrs = append(instrs, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: target})
		}
		closing := ir.IRInstr{Kind: ir.IRLabel, Label: skip}
		if random.Intn(10) == 0 {
			closing = noise()
		}
		if random.Intn(2) == 0 {
			drop := ir.IRInstr{Kind: ir.IRDropOwned, Local: random.Intn(6)}
			if random.Intn(3) == 0 {
				drop.ReleaseLeafPath = "leaf"
			}
			instrs = append(instrs,
				ir.IRInstr{Kind: ir.IRLoadLocal, Local: random.Intn(6)},
				drop,
				noise(),
				closing,
			)
			continue
		}
		for load := 0; load < 5; load++ {
			instrs = append(instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: load})
		}
		raw := ir.IRInstr{Kind: ir.IRMemoryRawDropV1}
		// A raw drop carries authority by its plan, not by its kind.
		if random.Intn(6) != 0 {
			raw.ReleaseKind = "raw"
		}
		instrs = append(instrs, raw, closing)
	}
	return instrs
}

func TestReleaseGuardPredicatesMatchTheWholeFunctionSearch(t *testing.T) {
	random := rand.New(rand.NewSource(20261112))
	guarded, ambiguous, events := 0, 0, 0
	for round := 0; round < 3000; round++ {
		blocks := random.Intn(14)
		// Few labels make second uses common, many make them rare.
		labels := []int{1, 2, 4, 40, 4000}[random.Intn(5)]
		fn := ir.IRFunc{Name: "fn", Instrs: releaseGuardStreamForTestV1(random, blocks, labels)}
		before := append([]ir.IRInstr(nil), fn.Instrs...)

		got, want := releaseGuardPredicatesV1(fn), releaseGuardPredicatesForTestV1(fn)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("round %d: guards = %v, want %v", round, got, want)
		}
		gotEvents, wantEvents := releaseAuthorityEventsV1(fn), releaseAuthorityEventsForTestV1(fn)
		if !reflect.DeepEqual(gotEvents, wantEvents) {
			t.Fatalf("round %d: events = %v, want %v", round, gotEvents, wantEvents)
		}
		if !reflect.DeepEqual(fn.Instrs, before) {
			t.Fatalf("round %d: the function was changed", round)
		}
		events += len(gotEvents)
		for _, predicates := range got {
			if len(predicates) != 0 {
				guarded++
			}
		}
		uses := releaseGuardLabelUsesV1(fn.Instrs)
		for _, count := range uses {
			if count > 1 {
				ambiguous++
				break
			}
		}
	}
	// The streams must reach both rulings, or the comparison proves little.
	if guarded < 500 || ambiguous < 500 || events < 5000 {
		t.Fatalf("the streams gave %d guarded releases, %d functions with a repeated "+
			"label and %d events", guarded, ambiguous, events)
	}

	for _, fn := range []ir.IRFunc{
		{},
		{Instrs: []ir.IRInstr{}},
		{Instrs: []ir.IRInstr{{Kind: ir.IRDropOwned}}},
		{Instrs: []ir.IRInstr{{Kind: ir.IRLabel, Label: 3}, {Kind: ir.IRLabel, Label: 3}}},
	} {
		got, want := releaseGuardPredicatesV1(fn), releaseGuardPredicatesForTestV1(fn)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("guards of %d instructions = %v, want %v", len(fn.Instrs), got, want)
		}
		gotEvents, wantEvents := releaseAuthorityEventsV1(fn), releaseAuthorityEventsForTestV1(fn)
		if !reflect.DeepEqual(gotEvents, wantEvents) {
			t.Fatalf("events of %d instructions = %v", len(fn.Instrs), gotEvents)
		}
	}
}

func TestReleaseGuardLabelUsesCountsLabelInstructionsOnly(t *testing.T) {
	uses := releaseGuardLabelUsesV1([]ir.IRInstr{
		{Kind: ir.IRLabel, Label: 1},
		{Kind: ir.IRJmpIfZero, Label: 1},
		{Kind: ir.IRLabel, Label: 2},
		{Kind: ir.IRJmp, Label: 2},
		{Kind: ir.IRLabel, Label: 2},
		{Kind: ir.IRLabel},
	})
	if want := map[int]int{0: 1, 1: 1, 2: 2}; !reflect.DeepEqual(uses, want) {
		t.Fatalf("label uses = %v, want %v", uses, want)
	}
}
