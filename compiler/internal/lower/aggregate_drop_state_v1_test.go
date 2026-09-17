package lower

import (
	"fmt"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func constantDropFlagsV1(count int) []releasecontract.ReleaseDropFlagBindingV1 {
	flags := make([]releasecontract.ReleaseDropFlagBindingV1, count)
	for index := range flags {
		flags[index] = releasecontract.ReleaseDropFlagBindingV1{
			ValuePath: fmt.Sprintf("field%03d", index), FlagID: "live",
			Mode: releasecontract.ReleaseDropFlagAlwaysSet,
		}
	}
	return flags
}

func TestAggregateDropStatePacksCanonicalWordsWithoutPaddingBits(t *testing.T) {
	for _, count := range []int{0, 1, 31, 32, 33, 63, 64, 65, 127, 128, 129} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			flags := constantDropFlagsV1(count)
			for left, right := 0, len(flags)-1; left < right; left, right = left+1, right-1 {
				flags[left], flags[right] = flags[right], flags[left]
			}
			before := append([]releasecontract.ReleaseDropFlagBindingV1{}, flags...)
			words, err := canonicalDropStateWordsV1(flags)
			if err != nil || len(words) != (count+63)/64 {
				t.Fatalf("words=%v error=%v", words, err)
			}
			if !reflect.DeepEqual(flags, before) {
				t.Fatal("packing changed the caller's flag order")
			}
			for index, word := range words {
				bits := count - index*64
				if bits > 64 {
					bits = 64
				}
				want := uint64(1)<<bits - 1
				if word.source != "" || word.constant != want {
					t.Fatalf("word %d=%#v, want %#x", index, word, want)
				}
			}
		})
	}
}

func TestAggregateDropStatePreservesInactiveLeaves(t *testing.T) {
	flags := constantDropFlagsV1(130)
	for _, index := range []int{31, 63, 64, 129} {
		flags[index].Mode = releasecontract.ReleaseDropFlagAlwaysClear
	}
	words, err := canonicalDropStateWordsV1(flags)
	if err != nil {
		t.Fatal(err)
	}
	want := []uint64{^uint64(0) &^ (1<<31 | 1<<63), ^uint64(1), 1}
	for index, word := range words {
		if word.constant != want[index] {
			t.Fatalf("word %d=%#x, want %#x", index, word.constant, want[index])
		}
	}
}

func TestAggregateDropStateRejectsAmbiguousPhysicalMappings(t *testing.T) {
	for _, kind := range []string{"duplicate", "unknown", "mixed", "bit", "word", "state"} {
		t.Run(kind, func(t *testing.T) {
			flags := constantDropFlagsV1(2)
			for index := range flags {
				flags[index].Mode = releasecontract.ReleaseDropFlagBitset
				flags[index].BitIndex = uint8(index)
				flags[index].StateValueID = "live"
			}
			switch kind {
			case "duplicate":
				flags[1] = flags[0]
			case "unknown":
				flags[0].Mode = "unknown"
			case "mixed":
				flags[0].Mode, flags[0].StateValueID = releasecontract.ReleaseDropFlagAlwaysSet, ""
			case "bit":
				flags[0].BitIndex, flags[1].BitIndex = 1, 0
			case "word":
				flags[0].WordIndex = 1
			case "state":
				flags[1].StateValueID = "other"
			}
			if _, err := canonicalDropStateWordsV1(flags); err == nil {
				t.Fatal("ambiguous physical state was accepted")
			}
		})
	}
}

func TestAggregateCallMetadataEmitsProvenConstantDropState(t *testing.T) {
	l, call, _ := compositeForwardingFixtureV1(t)
	for id, binding := range l.canonicalRelease.bindings {
		for index := range binding.binding.DropFlags {
			flag := &binding.binding.DropFlags[index]
			flag.Mode, flag.StateValueID = releasecontract.ReleaseDropFlagAlwaysSet, ""
			flag.WordIndex, flag.BitIndex = 0, 0
		}
		binding.binding.DropFlags[1].Mode = releasecontract.ReleaseDropFlagAlwaysClear
		l.canonicalRelease.bindings[id] = binding
	}
	if _, err := l.lowerExpr(call); err != nil {
		t.Fatal(err)
	}
	f := l.canonicalRelease
	callIndex := len(l.instrs) - 1
	planID := l.instrs[callIndex].ReleaseConsumePlan.PlanID
	fn := ir.IRFunc{Instrs: l.instrs}
	if !f.validCompositeCallMetadataV1(fn, callIndex, planID) {
		t.Fatal("exact constant state was rejected")
	}
	stateIndex := -1
	for index, instr := range fn.Instrs[:callIndex] {
		if instr.Kind == ir.IRConstI32 && instr.Imm == 1 {
			stateIndex = index
		}
	}
	if stateIndex == -1 {
		t.Fatal("missing constant state with only the first leaf alive")
	}
	fn.Instrs[stateIndex].Imm = 3
	if f.validCompositeCallMetadataV1(fn, callIndex, planID) {
		t.Fatal("substitution with an all-live mask was accepted")
	}
}
