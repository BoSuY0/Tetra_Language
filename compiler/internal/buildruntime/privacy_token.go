package buildruntime

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	privacyCurrentGrant = "__tetra_privacy_current_grant"
	privacyReadGrant    = "tetra_privacy_gate_read_abi"
	privacyConsumeGrant = "tetra_privacy_gate_consume_abi"
	privacySlotStorage  = "tetra_privacy_gate_storage_abi"
)

func RejectPrivatePrivacyGrantSymbols(objects []*tobj.Object) error {
	private := func(name string) bool {
		return name == privacyCurrentGrant || name == privacyReadGrant ||
			name == privacyConsumeGrant || name == privacySlotStorage
	}
	for _, object := range objects {
		if object == nil {
			return fmt.Errorf("missing input object for privacy token gate")
		}
		for _, reloc := range object.Relocs {
			if private(reloc.Name) {
				return fmt.Errorf("module %q refers to private privacy broker symbol %q",
					object.Module, reloc.Name)
			}
		}
		for _, symbol := range object.Symbols {
			if private(symbol.Name) {
				return fmt.Errorf("module %q defines private privacy broker symbol %q",
					object.Module, symbol.Name)
			}
		}
	}
	return nil
}

// BindLinuxX64PrivacyTokenGate keeps the broker ABI private after validation. User calls
// resolve to the Tetra token gate. Only the gate can reach the original provider.
func BindLinuxX64PrivacyTokenGate(provider, gate *tobj.Object) error {
	replace := func(name string) string {
		switch name {
		case runtimeabi.PrivacyTokenCurrentSymbolV1:
			return privacyCurrentGrant
		case runtimeabi.PrivacyTokenConsumeSymbolV1:
			return privacyConsumeGrant
		default:
			return name
		}
	}
	for i := range provider.Symbols {
		symbol := &provider.Symbols[i]
		if name := replace(symbol.Name); name != symbol.Name {
			symbol.Name = name
			symbol.NativeExport = false
		}
	}
	for i := range provider.Relocs {
		provider.Relocs[i].Name = replace(provider.Relocs[i].Name)
	}
	for i := range gate.Relocs {
		reloc := &gate.Relocs[i]
		if reloc.Name != privacyReadGrant && reloc.Name != privacyConsumeGrant &&
			reloc.Name != privacySlotStorage {
			continue
		}
		if reloc.Kind != tobj.RelocCCallRel32 {
			return fmt.Errorf("unexpected privacy gate relocation for %q", reloc.Name)
		}
		// Both calls pass scalar arguments in the same registers as the Tetra ABI.
		reloc.Kind = tobj.RelocCallRel32
	}
	gate.Module = "__privacy_token_gate"
	appendPrivacyReadGrantAdapter(gate)
	appendPrivacySlotStorage(gate)
	return nil
}

func appendPrivacySlotStorage(gate *tobj.Object) {
	// One lock/scratch line and 4096 aligned ConsentSlot rows in the Tetra gate.
	const line, rows = 64, 4096
	base := (gate.BSSBytes + line - 1) &^ uint32(line-1)
	gate.BSSBytes = base + (1+rows)*line
	gate.BSSAlign = max(gate.BSSAlign, line)
	var e x64.Emitter
	address := e.LeaRaxRipDisp()
	e.Ret()
	offset := uint32(len(gate.Code))
	gate.Code = append(gate.Code, e.Buf...)
	gate.Symbols = append(gate.Symbols, tobj.Symbol{
		Name: privacySlotStorage, Section: tobj.SymbolSectionCodeV1, Offset: offset,
		HasSignature: true, ReturnSlots: 1,
	})
	gate.Relocs = append(gate.Relocs, tobj.Reloc{
		Kind: tobj.RelocBSSDisp32, At: offset + uint32(address), Addend: base,
	})
}

func appendPrivacyReadGrantAdapter(gate *tobj.Object) {
	var e x64.Emitter
	// The Tetra broker returns four words in eax, edx, r8d and r9d. Store them at
	// the C caller's out pointer. The push preserves the pointer and aligns rsp.
	e.PushRdi()
	call := e.CallSymbol()
	e.PopRdi()
	e.MovMem32RdiDispEax(0)
	e.Emit(0x89, 0x57, 4) // mov [rdi + 4], edx
	e.MovMem32RdiDispR8d(8)
	e.Emit(0x44, 0x89, 0x4f, 12) // mov [rdi + 12], r9d
	e.Ret()

	offset := uint32(len(gate.Code))
	gate.Code = append(gate.Code, e.Buf...)
	gate.Symbols = append(gate.Symbols, tobj.Symbol{
		Name: privacyReadGrant, Section: tobj.SymbolSectionCodeV1, Offset: offset,
		HasSignature: true, ParamSlots: 1, ReturnSlots: 0,
	})
	gate.Relocs = append(gate.Relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: offset + uint32(call), Name: privacyCurrentGrant,
	})
}
