package linkcore

import (
	"crypto/sha256"
	"fmt"
	"math"
	"sort"

	"tetra_language/compiler/internal/backend/x64decode"
)

// p68FinalCodeExtentV3 is decoded-byte evidence only. A caller must still
// authenticate the source constructor, final placement, every patch, and the
// complete set of RX extents before it can use these instruction boundaries.
type p68FinalCodeExtentV3 struct {
	base      uint64
	end       uint64
	codeHash  [32]byte
	starts    []uint64
	transfers []p68FinalCodeTransferV3
	indirect  []p68FinalCodeIndirectV3
}

type p68FinalCodeTransferV3 struct {
	at     uint64
	target uint64
	op     x64decode.Op
}

// A RIP-relative indirect CALL/JMP names a data slot, not a Code target.
// The slot's contents and lifetime remain unproved by instruction decoding.
type p68FinalCodeIndirectV3 struct {
	at          uint64
	op          x64decode.Op
	dataSlot    uint64
	hasDataSlot bool
}

type p68FinalImageCodeV3 struct {
	base uint64
	code []byte
}

// decodeP68FinalImageCodeV3 inventories direct edges across the supplied Code
// extents. It does not prove that these extents cover all executable bytes or
// that their constructors are authentic. A final-image caller must establish
// both facts before it can use this inventory for admission.
func decodeP68FinalImageCodeV3(sources []p68FinalImageCodeV3) ([]p68FinalCodeExtentV3, error) {
	if len(sources) == 0 {
		return nil, fmt.Errorf("P68 final Code inventory is empty")
	}
	extents := make([]p68FinalCodeExtentV3, 0, len(sources))
	for _, source := range sources {
		extent, err := decodeP68FinalCodeExtentV3(source.code, source.base)
		if err != nil {
			return nil, err
		}
		extents = append(extents, extent)
	}
	sort.Slice(extents, func(i, j int) bool { return extents[i].base < extents[j].base })
	for i := 1; i < len(extents); i++ {
		if extents[i-1].end > extents[i].base {
			return nil, fmt.Errorf("P68 final Code extents overlap")
		}
	}
	for _, source := range extents {
		for _, transfer := range source.transfers {
			index := sort.Search(len(extents), func(i int) bool {
				return extents[i].end > transfer.target
			})
			if index == len(extents) || transfer.target < extents[index].base {
				continue // Unresolved outside this inventory; final closure must deny or justify it.
			}
			starts := extents[index].starts
			at := sort.Search(len(starts), func(i int) bool { return starts[i] >= transfer.target })
			if at == len(starts) || starts[at] != transfer.target {
				return nil, fmt.Errorf(
					"P68 Code branch at %#x enters another instruction interior",
					transfer.at,
				)
			}
		}
	}
	return extents, nil
}

// decodeP68FinalCodeExtentV3 decodes one complete, already-patched x86-64 Code
// extent. It refuses indirect CALL/JMP until a source-origin target witness
// exists. RET remains a separate CallABI/stack-return obligation. A direct
// target in this extent must land on an instruction start; cross-extent
// targets remain unresolved for the final image join.
func decodeP68FinalCodeExtentV3(code []byte, base uint64) (p68FinalCodeExtentV3, error) {
	result, err := inventoryP68FinalCodeExtentV3(code, base)
	if err != nil {
		return p68FinalCodeExtentV3{}, err
	}
	if len(result.indirect) != 0 {
		return p68FinalCodeExtentV3{}, fmt.Errorf(
			"P68 Code has %d unproved indirect control sites", len(result.indirect),
		)
	}
	return result, nil
}

// inventoryP68FinalCodeExtentV3 retains unresolved indirect sites for a later
// source/CallABI join. It does not authorize them. The strict decoder above
// continues to refuse them until that join exists.
func inventoryP68FinalCodeExtentV3(code []byte, base uint64) (p68FinalCodeExtentV3, error) {
	var zero p68FinalCodeExtentV3
	if len(code) == 0 || base > math.MaxInt64 ||
		uint64(len(code)) > uint64(math.MaxInt64)-base {
		return zero, fmt.Errorf("P68 Code extent is empty or overflows its address")
	}
	result := p68FinalCodeExtentV3{
		base: base, end: base + uint64(len(code)), codeHash: sha256.Sum256(code),
	}
	starts := make(map[uint64]struct{}, len(code))
	for offset := 0; offset < len(code); {
		inst, err := x64decode.Decode(code[offset:])
		if err != nil || inst.Len <= 0 || inst.Len > 15 || inst.Len > len(code)-offset ||
			inst.Op == x64decode.OpInvalid {
			return zero, fmt.Errorf(
				"P68 Code has undecodable instruction at %#x: %v",
				base+uint64(offset),
				err,
			)
		}
		at := base + uint64(offset)
		result.starts = append(result.starts, at)
		starts[at] = struct{}{}
		if p68IsDirectControlV3(inst.Op) {
			rel, ok := inst.Args[0].Relative()
			if !ok && (inst.Op == x64decode.OpCALL || inst.Op == x64decode.OpJMP) {
				indirect := p68FinalCodeIndirectV3{at: at, op: inst.Op}
				if disp, ripMemory := inst.Args[0].RIPMemory(); ripMemory {
					next := int64(at) + int64(inst.Len)
					if disp < -next || disp > math.MaxInt64-next {
						return zero, fmt.Errorf("P68 Code indirect data slot at %#x overflows", at)
					}
					slot := next + disp
					indirect.dataSlot, indirect.hasDataSlot = uint64(slot), true
				}
				result.indirect = append(result.indirect, indirect)
			} else if !ok || (inst.PCRel != 1 && inst.PCRel != 2 && inst.PCRel != 4) ||
				inst.PCRelOff < 0 || inst.PCRelOff+inst.PCRel > inst.Len {
				return zero, fmt.Errorf("P68 Code has unproved indirect control at %#x", at)
			} else {
				target := int64(at) + int64(inst.Len) + int64(rel)
				if target < 0 {
					return zero, fmt.Errorf("P68 Code branch at %#x has negative target", at)
				}
				result.transfers = append(result.transfers, p68FinalCodeTransferV3{
					at: at, target: uint64(target), op: inst.Op,
				})
			}
		} else if p68IsUnsupportedControlV3(inst.Op) || p68HasRelativeArgumentV3(inst) {
			return zero, fmt.Errorf("P68 Code has unproved control at %#x (%s)", at, inst.Name)
		}
		offset += inst.Len
	}
	for _, transfer := range result.transfers {
		if transfer.target >= result.base && transfer.target < result.end {
			if _, ok := starts[transfer.target]; !ok {
				return zero, fmt.Errorf("P68 Code branch at %#x enters an instruction interior", transfer.at)
			}
		}
	}
	return result, nil
}

func p68IsDirectControlV3(op x64decode.Op) bool {
	switch op {
	case x64decode.OpCALL, x64decode.OpJMP,
		x64decode.OpJA, x64decode.OpJAE, x64decode.OpJB, x64decode.OpJBE,
		x64decode.OpJCXZ, x64decode.OpJE, x64decode.OpJECXZ, x64decode.OpJG,
		x64decode.OpJGE, x64decode.OpJL, x64decode.OpJLE, x64decode.OpJNE,
		x64decode.OpJNO, x64decode.OpJNP, x64decode.OpJNS, x64decode.OpJO,
		x64decode.OpJP, x64decode.OpJRCXZ, x64decode.OpJS,
		x64decode.OpLOOP, x64decode.OpLOOPE, x64decode.OpLOOPNE:
		return true
	default:
		return false
	}
}

func p68IsUnsupportedControlV3(op x64decode.Op) bool {
	switch op {
	case x64decode.OpLCALL, x64decode.OpLJMP, x64decode.OpLRET,
		x64decode.OpIRET, x64decode.OpIRETD, x64decode.OpIRETQ,
		x64decode.OpSYSENTER, x64decode.OpSYSEXIT, x64decode.OpSYSRET,
		x64decode.OpINT, x64decode.OpINTO, x64decode.OpICEBP, x64decode.OpBOUND,
		x64decode.OpRSM, x64decode.OpXBEGIN, x64decode.OpXABORT, x64decode.OpXEND:
		return true
	default:
		return false
	}
}

func p68HasRelativeArgumentV3(inst x64decode.Inst) bool {
	return inst.HasRelative()
}
