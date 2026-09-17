package lower

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

type canonicalDropStateWordV1 struct {
	source   string
	constant uint64
}

// The physical ABI numbers bits by canonical (value path, flag ID) order.
// A source bitset word can be forwarded only when its bit meanings agree.
func canonicalDropStateWordsV1(
	flags []releasecontract.ReleaseDropFlagBindingV1,
) ([]canonicalDropStateWordV1, error) {
	flags = append([]releasecontract.ReleaseDropFlagBindingV1(nil), flags...)
	sort.Slice(flags, func(i, j int) bool {
		if flags[i].ValuePath != flags[j].ValuePath {
			return flags[i].ValuePath < flags[j].ValuePath
		}
		return flags[i].FlagID < flags[j].FlagID
	})
	words := make([]canonicalDropStateWordV1, (len(flags)+63)/64)
	modes := make([]releasecontract.ReleaseDropFlagMode, len(words))
	for index, flag := range flags {
		if flag.FlagID == "" || index > 0 && flag.ValuePath == flags[index-1].ValuePath &&
			flag.FlagID == flags[index-1].FlagID {
			return nil, fmt.Errorf("missing or duplicate canonical drop flag")
		}
		word, bit := index/64, uint8(index%64)
		switch flag.Mode {
		case releasecontract.ReleaseDropFlagBitset:
			if flag.StateValueID == "" || flag.WordIndex != uint32(word) || flag.BitIndex != bit {
				return nil, fmt.Errorf("drop-state bit layout differs from physical ABI")
			}
			if modes[word] != "" && modes[word] != releasecontract.ReleaseDropFlagBitset ||
				words[word].source != "" && words[word].source != flag.StateValueID {
				return nil, fmt.Errorf("drop-state word requires explicit repacking")
			}
			modes[word] = flag.Mode
			words[word].source = flag.StateValueID
		case releasecontract.ReleaseDropFlagAlwaysSet, releasecontract.ReleaseDropFlagAlwaysClear:
			if flag.StateValueID != "" || flag.WordIndex != 0 || flag.BitIndex != 0 {
				return nil, fmt.Errorf("constant drop flag carries dynamic state")
			}
			if modes[word] == releasecontract.ReleaseDropFlagBitset {
				return nil, fmt.Errorf("drop-state word requires explicit repacking")
			}
			modes[word] = releasecontract.ReleaseDropFlagAlwaysSet
			if flag.Mode == releasecontract.ReleaseDropFlagAlwaysSet {
				words[word].constant |= uint64(1) << bit
			}
		default:
			return nil, fmt.Errorf("unknown drop-flag mode %q", flag.Mode)
		}
	}
	return words, nil
}

type canonicalMetadataInputV1 struct {
	local    int
	constant bool
	value    uint64
}

func (l *lowerer) canonicalMetadataInputIRV1(
	input canonicalMetadataInputV1, pos frontend.Position,
) []ir.IRInstr {
	if !input.constant {
		return []ir.IRInstr{{Kind: ir.IRLoadLocal, Local: input.local, Pos: pos}}
	}
	if input.value <= uint64(^uint32(0)) {
		return []ir.IRInstr{{Kind: ir.IRConstI32, Imm: int32(input.value), Pos: pos}}
	}
	return []ir.IRInstr{{Kind: ir.IRConstU64, ImmU64: input.value, Pos: pos}}
}
