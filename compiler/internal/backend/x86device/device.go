package x86device

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
)

// Emit uses integer registers on both x86 targets. Port numbers arrive in DX.
func Emit(instr ir.IRInstr, put func(...byte)) error {
	switch ir.DeviceOp(instr.Imm64) {
	case ir.DeviceFenceRead:
		put(0x0f, 0xae, 0xe8) // lfence
	case ir.DeviceFenceWrite:
		put(0x0f, 0xae, 0xf8) // sfence
	case ir.DeviceFenceFull:
		put(0x0f, 0xae, 0xf0) // mfence
	case ir.DeviceFenceCompiler:
		// The ordering in IR is the whole operation.
	case ir.DeviceRelax:
		put(0xf3, 0x90) // pause
	case ir.DevicePortIn:
		put(0x5a) // pop dx slot
		switch instr.Imm {
		case 1:
			put(0xec, 0x0f, 0xb6, 0xc0) // in al, dx; movzx eax, al
		case 2:
			put(0x66, 0xed, 0x0f, 0xb7, 0xc0) // in ax, dx; movzx eax, ax
		case 4:
			put(0xed) // in eax, dx
		default:
			return fmt.Errorf("invalid port input width %d", instr.Imm)
		}
		put(0x50) // push ax slot
	case ir.DevicePortOut:
		put(0x58, 0x5a) // pop ax slot; pop dx slot
		switch instr.Imm {
		case 1:
			put(0xee) // out dx, al
		case 2:
			put(0x66, 0xef) // out dx, ax
		case 4:
			put(0xef) // out dx, eax
		default:
			return fmt.Errorf("invalid port output width %d", instr.Imm)
		}
	default:
		return fmt.Errorf("invalid x86 device operation %d", instr.Imm64)
	}
	return nil
}
