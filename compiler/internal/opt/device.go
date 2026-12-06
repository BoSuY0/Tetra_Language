package opt

import (
	"fmt"
	"maps"
	"slices"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

type orderedDeviceSite struct {
	Kind   ir.IRInstrKind
	Width  int32
	Detail uint64
	At     frontend.Position
}

func collectOrderedDevice(prog *ir.IRProgram) map[string][]orderedDeviceSite {
	out := make(map[string][]orderedDeviceSite)
	for _, fn := range prog.Funcs {
		for i := range fn.Instrs {
			instr := &fn.Instrs[i]
			if instr.OrderedDeviceEffect() {
				out[fn.Name] = append(out[fn.Name], orderedDeviceSite{
					instr.Kind, instr.Imm, instr.Imm64, instr.Pos,
				})
			}
		}
	}
	return out
}

func verifyOrderedDevice(want map[string][]orderedDeviceSite, after *ir.IRProgram) error {
	if got := collectOrderedDevice(after); !maps.EqualFunc(want, got, slices.Equal) {
		return fmt.Errorf("optimization changed the order or count of volatile accesses or fences")
	}
	return nil
}
