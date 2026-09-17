package memrt

import (
	"bytes"
	"testing"

	"encoding/binary"
	"tetra_language/compiler/internal/runtimeabi"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
)

// emitLifecycleExitCallForTest calls the generated standalone exit
// coordinator: final trim, quiesce CAS, freeze, coordinator, plan-driven
// shutdown and seal. rax holds the packed status afterwards.
func emitLifecycleExitCallForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	emitRuntimeCallForTest(e, relocs, linuxX64MemoryExitCoordinatorSymbol)
}

// emitLifecycleSealedCheckForTest requires the authority control to be
// SEALED_NONE1 after a completed exit. It reads the authority through the
// BSS probe because the process root is unmapped by then.
func emitLifecycleSealedCheckForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitRuntimeCallForTest(e, relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x48, 0x8b, 0x80) // mov rax, [rax+disp32]
	emitRootDisp32ForTest(e, linuxX64MemoryLifecycleAuthorityControlOffset)
	e.Emit(0x48, 0xb9) // movabs rcx, SEALED_NONE1
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], linuxX64MemoryLifecycleControlSealed)
	e.Emit(raw[:]...)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

// TestLinuxX64ExitCoordinatorIsInFullObject proves the generated standalone
// exit coordinator symbol is exported by the full provider object and that
// its MEMRT2019 fatal message bytes are present in the code section, so the
// exit path is linkable and diagnosable without running it.
func TestLinuxX64ExitCoordinatorIsInFullObject(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	var symbol *tobj.Symbol
	for index := range full.Symbols {
		if full.Symbols[index].Name == linuxX64MemoryExitCoordinatorSymbol {
			symbol = &full.Symbols[index]
			break
		}
	}
	if symbol == nil {
		t.Fatalf("exit coordinator symbol %q missing from full object",
			linuxX64MemoryExitCoordinatorSymbol)
	}
	if int(symbol.Offset) >= len(full.Code) {
		t.Fatalf("exit coordinator offset %d outside code of %d bytes",
			symbol.Offset, len(full.Code))
	}
	message := runtimeabi.MemoryRuntimeV2LifecycleExitFatalMessage
	if !bytes.Contains(full.Code, []byte(message)) &&
		!bytes.Contains(full.RData, []byte(message)) {
		t.Fatalf("exit coordinator fatal message %q not embedded", message)
	}
}
