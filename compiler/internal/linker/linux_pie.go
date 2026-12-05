package linker

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/linker/linkcore"
)

type linuxPositionFixup struct {
	base  int
	slots []struct{ at, dataOffset int }
}

// Move pointer addends in writable data from image offsets to process
// addresses before the original entry stub runs. Text stays read-only.
func appendLinuxPositionFixup(result *linkcore.Result) (linuxPositionFixup, error) {
	var fix linuxPositionFixup
	if len(result.DataFuncAbsRelocs)+len(result.DataDataAbsRelocs) == 0 {
		return fix, nil
	}
	e := &x64.Emitter{Buf: result.Text}
	entry := len(e.Buf)
	fix.base = e.LeaRaxRipDisp()
	seen := make(map[int]struct{})
	addSlot := func(dataOffset int) error {
		if _, duplicate := seen[dataOffset]; duplicate {
			return fmt.Errorf("multiple PIE fixups for data offset %d", dataOffset)
		}
		seen[dataOffset] = struct{}{}
		at := e.LeaRdxRipDisp()
		fix.slots = append(fix.slots, struct{ at, dataOffset int }{at, dataOffset})
		e.Emit(0x48, 0x01, 0x02) // add [rdx], rax
		return nil
	}
	for _, r := range result.DataFuncAbsRelocs {
		if err := addSlot(r.At); err != nil {
			return fix, err
		}
	}
	for _, r := range result.DataDataAbsRelocs {
		if err := addSlot(r.At); err != nil {
			return fix, err
		}
	}
	jump := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, jump, result.EntryOffset); err != nil {
		return fix, err
	}
	result.Text, result.EntryOffset = e.Buf, entry
	return fix, nil
}

func (fix linuxPositionFixup) apply(text []byte, codeOffset, dataStartRel int) error {
	if len(fix.slots) == 0 {
		return nil
	}
	if err := x64.PatchRel32(text, fix.base, -codeOffset); err != nil {
		return err
	}
	for _, slot := range fix.slots {
		if err := x64.PatchRel32(text, slot.at, dataStartRel+slot.dataOffset); err != nil {
			return err
		}
	}
	return nil
}
