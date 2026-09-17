package plir

import (
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const aggregateReleaseSourceV1 = `
struct Pair:
    first: []u8
    second: []u8
func dispose(value: consume Pair) -> Int uses mem:
    drop(value.first)
    drop(value.second)
    return 0
func main() -> Int uses alloc, mem:
    let first = core.make_u8(1)
    let second = core.make_u8(2)
    let pair = Pair(first: first, second: second)
    let before_consume = first.len + second.len
    return dispose(pair)
`

func rawAggregateBuilderV1(t *testing.T, sources ...string) (*builder, *semantics.CheckedProgram) {
	t.Helper()
	source := aggregateReleaseSourceV1
	if len(sources) > 0 {
		source = sources[0]
	}
	return rawAggregateFunctionBuilderV1(t, source, "main")
}

func rawAggregateFunctionBuilderV1(
	t *testing.T, source, function string,
) (*builder, *semantics.CheckedProgram) {
	t.Helper()
	checked := checkedProgram(t, source)
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(checked.ReleaseDescriptors)
	if err != nil {
		t.Fatal(err)
	}
	var fn semantics.CheckedFunc
	for _, candidate := range checked.Funcs {
		if candidate.Name == function {
			fn = candidate
		}
	}
	b := &builder{
		fn: fn, funcs: checked.FuncSigs, types: checked.Types, values: map[string]Value{},
		blockIndex: map[string]int{}, zeroLocals: map[string]bool{},
		constIntLocals: map[string]int64{}, lenBoundLocals: map[string]string{},
		externalLocals: map[string]bool{}, invalidLocals: map[string]bool{},
		rawExposedRoots: map[string]bool{}, noAliasInvalidatedRoots: map[string]string{},
		islandTokens: map[string]islandTokenState{}, rawPointerRoots: map[string]string{},
		rawPointerBytes: map[string]int64{}, rawPointerOffsets: map[string]int64{},
		releasePool: pool, releaseBindingByValue: map[string]string{},
		releaseBindingByID:  map[string]ReleaseBindingV1{},
		releaseBirthByOwner: map[string][]string{}, releaseExpectedByValue: map[string]string{},
	}
	if err := b.build(); err != nil {
		t.Fatal(err)
	}
	return b, checked
}

func verifyRawAggregateV1(b *builder, fn Function) error {
	bindings := map[string]ReleaseBindingV1{}
	ops := map[string]Operation{}
	for _, op := range fn.Ops {
		ops[op.ID] = op
	}
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
		if err := releasecontract.ValidateReleaseBindingV1(binding, b.releasePool); err != nil {
			return err
		}
		if err := verifyReleaseBindingValues(fn.Name, binding, b.values, ops); err != nil {
			return err
		}
		if err := verifyReleaseTokenBirthShape(fn.Name, binding, ops); err != nil {
			return err
		}
	}
	if err := verifyAggregateReleaseContinuityV1(fn, bindings,
		releaseDescriptorsInPool(b.releasePool)); err != nil {
		return err
	}
	return verifyStraightLineReleaseLifecycle(fn)
}

func TestAggregateReleaseClaimUsesOriginalTokensAtConsume(t *testing.T) {
	b, _ := rawAggregateBuilderV1(t)
	fn := Function{Name: "main", ReleaseBindings: b.releaseBindings, Ops: b.ops, Blocks: b.blocks}
	if err := verifyRawAggregateV1(b, fn); err != nil {
		t.Fatal(err)
	}
	claims := 0
	for i, op := range fn.Ops {
		if len(op.AggregateTransfers) == 0 {
			continue
		}
		claims++
		if len(op.AggregateTransfers) != 2 || i+1 >= len(fn.Ops) ||
			fn.Ops[i+1].CallTarget != "dispose" {
			t.Fatal("aggregate ownership was not claimed exactly before consume")
		}
	}
	if claims != 1 {
		t.Fatalf("aggregate claim count = %d, want 1", claims)
	}
}

func TestAggregateReleaseContinuityRejectsForgedMappings(t *testing.T) {
	b, _ := rawAggregateBuilderV1(t)
	original := Function{
		Name: "main", ReleaseBindings: b.releaseBindings, Ops: b.ops, Blocks: b.blocks,
	}
	for _, kind := range []string{"missing", "token", "path", "duplicate", "input", "role", "origin"} {
		t.Run(kind, func(t *testing.T) {
			raw, err := json.Marshal(original)
			if err != nil {
				t.Fatal(err)
			}
			var fn Function
			if err := json.Unmarshal(raw, &fn); err != nil {
				t.Fatal(err)
			}
			for i := range fn.Ops {
				op := &fn.Ops[i]
				if len(op.AggregateTransfers) == 0 {
					continue
				}
				switch kind {
				case "missing":
					op.AggregateTransfers = nil
				case "token":
					op.AggregateTransfers[0].SourceTokenValueID = "forged"
				case "path":
					op.AggregateTransfers[0].TargetLeafPath = "forged"
				case "duplicate":
					op.AggregateTransfers[1].SourceBindingID = op.AggregateTransfers[0].SourceBindingID
				case "input":
					op.Inputs[0] = op.Inputs[1]
				case "role":
					op.ReleaseUses[0].Role = ReleaseUseConsume
				case "origin":
					op.AggregateOrigin = "forged"
				}
			}
			if err := verifyRawAggregateV1(b, fn); err == nil {
				t.Fatal("forged aggregate continuity was accepted")
			}
		})
	}
}

func TestAggregateReleasePipelineRetainsAuthenticatedQuarantine(t *testing.T) {
	_, checked := rawAggregateBuilderV1(t)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatal(err)
	}
	for _, fn := range prog.Funcs {
		if fn.Name != "main" {
			continue
		}
		if fn.ReleaseUnsupported == nil || len(fn.ReleaseBindings) != 0 {
			t.Fatal("incomplete native aggregate lifecycle escaped quarantine")
		}
		for _, op := range fn.Ops {
			if len(op.AggregateTransfers) != 0 || len(op.AggregateConstructor) != 0 ||
				op.AggregateOrigin != "" {
				t.Fatal("quarantined output retained unauthenticated token claims")
			}
		}
		return
	}
	t.Fatal("missing main")
}

func TestAggregateReleaseNestedConstructorProvenance(t *testing.T) {
	for _, constructor := range []string{
		"let inner = Box(bytes: first)\n    let pair = Pair(first: inner, second: second)",
		"let pair = Pair(first: Box(bytes: first), second: second)",
	} {
		t.Run(constructor, func(t *testing.T) {
			source := "struct Box:\n    bytes: []u8\n" + aggregateReleaseSourceV1
			source = strings.Replace(source, "first: []u8", "first: Box", 1)
			source = strings.Replace(source, "drop(value.first)", "drop(value.first.bytes)", 1)
			source = strings.Replace(source, "let pair = Pair(first: first, second: second)",
				constructor, 1)
			b, _ := rawAggregateBuilderV1(t, source)
			fn := Function{Name: "main", ReleaseBindings: b.releaseBindings, Ops: b.ops, Blocks: b.blocks}
			if err := verifyRawAggregateV1(b, fn); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAggregateReleaseCandidateCannotUseReplacementBinding(t *testing.T) {
	b, _ := rawAggregateBuilderV1(t)
	candidate := aggregateReleaseCandidateV1{typeName: "Pair", leaves: map[string]ReleaseBindingV1{}}
	var descriptor string
	for _, op := range b.ops {
		if len(op.AggregateTransfers) == 0 {
			continue
		}
		for _, row := range op.AggregateTransfers {
			source := b.releaseBindingByID[row.SourceBindingID]
			candidate.leaves[row.TargetLeafPath] = source
			// Reusing the same source name is insufficient. It is a new birth.
			replacement := source
			replacement.ID += ":replacement"
			b.releaseBindingByID[replacement.ID] = replacement
			b.releaseBindingByValue[source.ValueID] = replacement.ID
		}
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				descriptor = use.DescriptorID
			}
		}
	}
	count := len(b.ops)
	if err := b.materializeStructReleaseCandidateV1(
		"pair", candidate, descriptor, b.fn.Decl.Pos,
	); err == nil {
		t.Fatal("a new birth under the old source name supplied stale constructor authority")
	}
	if len(b.ops) != count {
		t.Fatal("rejected stale claim partially emitted ownership operations")
	}
}
