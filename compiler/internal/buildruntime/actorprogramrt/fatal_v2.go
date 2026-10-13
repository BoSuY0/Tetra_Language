package actorprogramrt

import (
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/internal/actorprogram"
)

const FatalMessageV2 = "tetra: actor/task dispatch corruption\n"
const FatalCodeBytesV2 = 39
const FatalMessageLEADisplacementOffsetV2 = 14

type FatalCodeV2 struct {
	Code    []byte
	Message []byte
}

// BuildFatalV2 emits the successor's exact terminal role. It makes one raw
// write(2, message, 38), then exit_group(70) regardless of the write result.
// It reads no TLS, Memory binding, locator, heap or source state.
//
// The caller must bind the complete Code and exact read-only message through
// the provider manifest. Construction alone does not confer builtin provenance.
func BuildFatalV2(codeAddress, messageAddress uint64) (FatalCodeV2, error) {
	if codeAddress == 0 || codeAddress%16 != 0 ||
		codeAddress > math.MaxUint64-FatalCodeBytesV2 || messageAddress == 0 ||
		messageAddress > math.MaxUint64-uint64(len(FatalMessageV2)) {
		return FatalCodeV2{}, fmt.Errorf("P68 fatal: invalid or overflowing placement")
	}
	displacement, err := actorprogram.DirectRel32V2(
		codeAddress+FatalMessageLEADisplacementOffsetV2+4,
		messageAddress,
	)
	if err != nil {
		return FatalCodeV2{}, err
	}
	e := &nativeEmitterV2{}
	e.emit(0xfc) // cld
	e.imm32(regAX, 1)
	e.imm32(regDI, 2)
	e.emit(0x48, 0x8d, 0x35) // lea rsi,[rip+message]
	e.u32(uint32(displacement))
	e.imm32(regDX, uint32(len(FatalMessageV2)))
	e.emit(0x0f, 0x05) // one SYS_write, including failure or short write
	e.imm32(regAX, 231)
	e.imm32(regDI, 70)
	e.emit(0x0f, 0x05, 0x0f, 0x0b) // SYS_exit_group; unreachable UD2
	if len(e.code) != FatalCodeBytesV2 ||
		binary.LittleEndian.Uint32(e.code[14:18]) != uint32(displacement) {
		return FatalCodeV2{}, fmt.Errorf("P68 fatal: constructor geometry changed")
	}
	return FatalCodeV2{
		Code:    append([]byte(nil), e.code...),
		Message: []byte(FatalMessageV2),
	}, nil
}
