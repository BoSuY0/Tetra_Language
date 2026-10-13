package x64obj

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"

	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/format/tobj"
)

// P68CodeWitnessV3 is a snapshot of one x64obj emission. It records boundaries
// and fixups that the ordinary TOBJ format does not retain for local calls.
// It is not source authority: an arbitrary caller can supply an EmitFunc and
// IRFunc values to the builder. A later consumer must re-emit the exact checked
// module and compare the complete final object and all patched image bytes.
type P68CodeWitnessV3 struct {
	emittedHash [32]byte
	functions   []P68FunctionExtentV3
	calls       []CallPatch
	imports     []ImportPatch
	dataLEAs    []LeaPatch
}

type P68FunctionExtentV3 struct {
	name     string
	start    int
	end      int
	codeHash [32]byte
}

// This inventory has no final-image authority. In particular, a RIP-memory
// CALL addresses a pointer slot; it does not disclose the slot's Code target.
type P68InstructionInventoryV3 struct {
	direct      []P68DirectSiteV3
	codeAddress []P68CodeAddressSiteV3
	indirect    []P68IndirectSiteV3
}

type P68DirectSiteV3 struct {
	at         int
	target     int64
	op         x64decode.Op
	unresolved bool
}

type P68IndirectSiteV3 struct {
	at          int
	op          x64decode.Op
	iatPatchAt  int
	addressSlot int64
	addressed   bool
}

// A Code-address LEA is not a control transfer. Its eventual use, including
// any register-indirect jump, remains a separate provenance obligation.
type P68CodeAddressSiteV3 struct {
	at         int
	target     int64
	unresolved bool
}

func (site P68DirectSiteV3) AtV3() int          { return site.at }
func (site P68DirectSiteV3) OpV3() x64decode.Op { return site.op }
func (site P68DirectSiteV3) TargetV3() (int64, bool) {
	return site.target, !site.unresolved
}

func (site P68IndirectSiteV3) AtV3() int          { return site.at }
func (site P68IndirectSiteV3) OpV3() x64decode.Op { return site.op }
func (site P68IndirectSiteV3) IATPatchAtV3() (int, bool) {
	return site.iatPatchAt, site.iatPatchAt >= 0
}
func (site P68IndirectSiteV3) SourceDataSlotV3() (int64, bool) {
	// An IAT disp32 is still a placeholder in the emitted object. Its final
	// slot address must be derived from the retained link transaction.
	return site.addressSlot, site.addressed && site.iatPatchAt < 0
}

func (site P68CodeAddressSiteV3) AtV3() int { return site.at }
func (site P68CodeAddressSiteV3) TargetV3() (int64, bool) {
	return site.target, !site.unresolved
}

func (inventory P68InstructionInventoryV3) DirectSitesV3() []P68DirectSiteV3 {
	return append([]P68DirectSiteV3(nil), inventory.direct...)
}

func (inventory P68InstructionInventoryV3) IndirectSitesV3() []P68IndirectSiteV3 {
	return append([]P68IndirectSiteV3(nil), inventory.indirect...)
}

func (inventory P68InstructionInventoryV3) CodeAddressSitesV3() []P68CodeAddressSiteV3 {
	return append([]P68CodeAddressSiteV3(nil), inventory.codeAddress...)
}

type p68EmittedInstructionV3 struct {
	start    int
	end      int
	function int
	decoded  x64decode.Inst
}

// InspectInstructionSitesV3 verifies the exact emitted instruction fields and
// source patch inventory before module metadata is applied. Local helper CALLs
// are valid when they land on a checked instruction boundary. Indirect sites
// remain unresolved; this method does not prove their targets or final bytes.
func (w *P68CodeWitnessV3) InspectInstructionSitesV3(
	obj *tobj.Object,
) (P68InstructionInventoryV3, error) {
	var zero P68InstructionInventoryV3
	if err := w.MatchesEmittedObjectV3(obj); err != nil {
		return zero, err
	}
	code := obj.Code
	instructions := make([]p68EmittedInstructionV3, 0, len(code)/4)
	starts := make(map[int]int, len(code)/4)
	for functionIndex, function := range w.functions {
		for at := function.start; at < function.end; {
			inst, err := x64decode.Decode(code[at:function.end])
			if err != nil || inst.Len <= 0 || inst.Len > 15 ||
				inst.Len > function.end-at || inst.Op == x64decode.OpInvalid {
				return zero, fmt.Errorf("P68 emitted function %q has undecodable Code at %d: %v",
					function.name, at, err)
			}
			starts[at] = functionIndex
			instructions = append(instructions, p68EmittedInstructionV3{
				start: at, end: at + inst.Len, function: functionIndex, decoded: inst,
			})
			at += inst.Len
		}
	}
	fields := make(map[int]p68EmittedInstructionV3)
	for _, instruction := range instructions {
		inst := instruction.decoded
		if inst.PCRel == 4 && inst.PCRelOff >= 0 &&
			inst.PCRelOff+4 <= inst.Len {
			fields[instruction.start+inst.PCRelOff] = instruction
		}
	}
	occupied := make([]bool, len(code))
	claim := func(at int, op x64decode.Op, ripMemory bool) (p68EmittedInstructionV3, error) {
		instruction, ok := fields[at]
		if !ok || at < 0 || at+4 > len(code) || instruction.decoded.Op != op {
			return p68EmittedInstructionV3{}, fmt.Errorf(
				"P68 source patch at %d is not an exact %s disp32 field",
				at,
				op,
			)
		}
		if ripMemory {
			arg := 0
			if op == x64decode.OpLEA {
				arg = 1
			}
			if _, ok := instruction.decoded.Args[arg].RIPMemory(); !ok {
				return p68EmittedInstructionV3{}, fmt.Errorf(
					"P68 source patch at %d is not RIP-relative memory",
					at,
				)
			}
		} else if _, ok := instruction.decoded.Args[0].Relative(); !ok {
			return p68EmittedInstructionV3{}, fmt.Errorf("P68 source CALL patch at %d is indirect", at)
		}
		for index := at; index < at+4; index++ {
			if occupied[index] {
				return p68EmittedInstructionV3{}, fmt.Errorf("P68 source patch fields overlap at %d", index)
			}
			occupied[index] = true
		}
		return instruction, nil
	}
	relocations := make(map[uint32][]tobj.Reloc, len(obj.Relocs))
	for _, relocation := range obj.Relocs {
		relocations[relocation.At] = append(relocations[relocation.At], relocation)
	}
	seenRelocations := make(map[uint32]bool)
	checkRelocation := func(at int, kind tobj.RelocKind, name string) error {
		rows := relocations[uint32(at)]
		if len(rows) != 1 || rows[0].Kind != kind || rows[0].Name != name ||
			rows[0].Addend != 0 {
			return fmt.Errorf("P68 source patch at %d has wrong relocation", at)
		}
		seenRelocations[uint32(at)] = true
		return nil
	}
	codeSymbols := make(map[string]int)
	for _, symbol := range obj.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			codeSymbols[symbol.Name] = int(symbol.Offset)
		}
	}
	for _, patch := range w.calls {
		op, memory := x64decode.OpCALL, false
		kind := tobj.RelocCallRel32
		switch patch.Kind {
		case PatchCallRel32:
		case PatchFuncAddrRel32:
			op, memory, kind = x64decode.OpLEA, true, tobj.RelocFuncAddrDisp32
		default:
			return zero, fmt.Errorf("P68 source has unknown call patch kind %d", patch.Kind)
		}
		instruction, err := claim(patch.At, op, memory)
		if err != nil {
			return zero, err
		}
		if patch.Name == "" {
			return zero, fmt.Errorf("P68 source patch has no target name")
		}
		if target, local := codeSymbols[patch.Name]; local {
			if len(relocations[uint32(patch.At)]) != 0 {
				return zero, fmt.Errorf("P68 local patch %q has foreign relocation", patch.Name)
			}
			if _, boundary := starts[target]; !boundary {
				return zero, fmt.Errorf("P68 local patch %q has no instruction boundary", patch.Name)
			}
			var displacement int64
			if memory {
				displacement = instruction.decoded.Args[1].Disp
			} else {
				displacement = int64(instruction.decoded.Args[0].Rel)
			}
			if int64(instruction.end)+displacement != int64(target) {
				return zero, fmt.Errorf("P68 local patch %q targets another instruction", patch.Name)
			}
		} else if err := checkRelocation(patch.At, kind, patch.Name); err != nil {
			return zero, err
		}
	}
	for _, patch := range w.imports {
		if _, err := claim(patch.At, x64decode.OpCALL, true); err != nil {
			return zero, err
		}
		if err := checkRelocation(patch.At, tobj.RelocIATDisp32, patch.Name); err != nil {
			return zero, err
		}
	}
	for _, patch := range w.dataLEAs {
		if _, err := claim(patch.At, x64decode.OpLEA, true); err != nil {
			return zero, err
		}
		rows := relocations[uint32(patch.At)]
		if len(rows) != 1 || rows[0].Name != "" ||
			(rows[0].Kind != tobj.RelocDataDisp32 && rows[0].Kind != tobj.RelocRDataDisp32) {
			return zero, fmt.Errorf("P68 source data LEA at %d has wrong relocation", patch.At)
		}
		limit := len(obj.Data)
		if rows[0].Kind == tobj.RelocRDataDisp32 {
			limit = len(obj.RData)
		}
		if uint64(rows[0].Addend) >= uint64(limit) {
			return zero, fmt.Errorf("P68 source data LEA at %d has out-of-range addend", patch.At)
		}
		seenRelocations[uint32(patch.At)] = true
	}
	for _, relocation := range obj.Relocs {
		switch relocation.Kind {
		case tobj.RelocCallRel32, tobj.RelocFuncAddrDisp32,
			tobj.RelocIATDisp32, tobj.RelocDataDisp32, tobj.RelocRDataDisp32:
			if !seenRelocations[relocation.At] {
				return zero, fmt.Errorf("P68 source has unrecorded Code patch at %d", relocation.At)
			}
		}
	}
	var inventory P68InstructionInventoryV3
	for _, instruction := range instructions {
		inst := instruction.decoded
		switch inst.Op {
		case x64decode.OpLCALL, x64decode.OpLJMP, x64decode.OpLRET,
			x64decode.OpIRET, x64decode.OpIRETD, x64decode.OpIRETQ,
			x64decode.OpSYSENTER, x64decode.OpSYSEXIT, x64decode.OpSYSRET:
			return zero, fmt.Errorf("P68 emitted unsupported control at %d", instruction.start)
		}
		if inst.Op == x64decode.OpLEA {
			if disp, rip := inst.Args[1].RIPMemory(); rip {
				fieldAt := instruction.start + inst.PCRelOff
				if inst.PCRel != 4 || inst.PCRelOff < 0 ||
					inst.PCRelOff+4 > inst.Len {
					return zero, fmt.Errorf("P68 Code-address LEA at %d has no exact disp32", instruction.start)
				}
				dataPatch := false
				for _, patch := range w.dataLEAs {
					if patch.At == fieldAt {
						dataPatch = true
						break
					}
				}
				if dataPatch {
					continue // Already checked as a Data/RData relocation.
				}
				unresolved := false
				for _, patch := range w.calls {
					if patch.Kind == PatchFuncAddrRel32 && patch.At == fieldAt {
						_, local := codeSymbols[patch.Name]
						unresolved = !local
						break
					}
				}
				if unresolved {
					inventory.codeAddress = append(inventory.codeAddress, P68CodeAddressSiteV3{
						at: instruction.start, target: -1, unresolved: true,
					})
					continue
				}
				target := int64(instruction.end) + disp
				if target < 0 || target >= int64(len(code)) {
					return zero, fmt.Errorf(
						"P68 raw Code-address LEA at %d leaves its source object",
						instruction.start,
					)
				}
				targetFunction, boundary := starts[int(target)]
				if !boundary ||
					(targetFunction != instruction.function &&
						w.functions[targetFunction].start != int(target)) {
					return zero, fmt.Errorf(
						"P68 Code-address LEA at %d enters a non-entry boundary",
						instruction.start,
					)
				}
				inventory.codeAddress = append(inventory.codeAddress, P68CodeAddressSiteV3{
					at: instruction.start, target: target,
				})
				continue
			}
		}
		if inst.Op == x64decode.OpCALL || inst.Op == x64decode.OpJMP {
			if inst.Args[0].Memory() {
				site := P68IndirectSiteV3{at: instruction.start, op: inst.Op, iatPatchAt: -1}
				if disp, rip := inst.Args[0].RIPMemory(); rip {
					slot := int64(instruction.end) + disp
					if slot < 0 || slot > math.MaxInt32 {
						return zero, fmt.Errorf("P68 indirect data slot overflows")
					}
					site.addressSlot, site.addressed = slot, true
					at := instruction.start + inst.PCRelOff
					for _, patch := range w.imports {
						if patch.At == at {
							site.iatPatchAt = at
						}
					}
				}
				inventory.indirect = append(inventory.indirect, site)
				continue
			}
			if _, direct := inst.Args[0].Relative(); !direct {
				inventory.indirect = append(inventory.indirect, P68IndirectSiteV3{
					at: instruction.start, op: inst.Op, iatPatchAt: -1,
				})
				continue
			}
		}
		var rel int32
		found := false
		for _, arg := range inst.Args {
			if value, ok := arg.Relative(); ok {
				rel, found = value, true
				break
			}
		}
		if !found {
			continue
		}
		target := int64(instruction.end) + int64(rel)
		unresolved := false
		if inst.Op == x64decode.OpCALL {
			for _, patch := range w.calls {
				if patch.Kind == PatchCallRel32 && patch.At == instruction.start+inst.PCRelOff {
					_, local := codeSymbols[patch.Name]
					unresolved = !local
				}
			}
		}
		if unresolved {
			inventory.direct = append(inventory.direct, P68DirectSiteV3{
				at: instruction.start, target: -1, op: inst.Op, unresolved: true,
			})
			continue
		}
		if target < 0 || target >= int64(len(code)) {
			return zero, fmt.Errorf(
				"P68 emitted direct control leaves its source object at %d",
				instruction.start,
			)
		}
		targetFunction, boundary := starts[int(target)]
		if !boundary ||
			(targetFunction != instruction.function &&
				w.functions[targetFunction].start != int(target)) {
			return zero, fmt.Errorf(
				"P68 emitted direct control enters a non-entry boundary at %d",
				instruction.start,
			)
		}
		inventory.direct = append(inventory.direct, P68DirectSiteV3{
			at: instruction.start, target: target, op: inst.Op, unresolved: unresolved,
		})
	}
	return inventory, nil
}

func (extent P68FunctionExtentV3) NameV3() string { return extent.name }
func (extent P68FunctionExtentV3) StartV3() int   { return extent.start }
func (extent P68FunctionExtentV3) EndV3() int     { return extent.end }
func (extent P68FunctionExtentV3) CodeHashV3() [32]byte {
	return extent.codeHash
}

func p68FunctionExtentV3(name string, start int, code []byte) P68FunctionExtentV3 {
	return P68FunctionExtentV3{name: name, start: start, end: len(code)}
}

func (w *P68CodeWitnessV3) FunctionExtentsV3() []P68FunctionExtentV3 {
	if w == nil {
		return nil
	}
	return append([]P68FunctionExtentV3(nil), w.functions...)
}

func (w *P68CodeWitnessV3) CallPatchesV3() []CallPatch {
	if w == nil {
		return nil
	}
	return append([]CallPatch(nil), w.calls...)
}

func (w *P68CodeWitnessV3) ImportPatchesV3() []ImportPatch {
	if w == nil {
		return nil
	}
	return append([]ImportPatch(nil), w.imports...)
}

func (w *P68CodeWitnessV3) DataLEAPatchesV3() []LeaPatch {
	if w == nil {
		return nil
	}
	return append([]LeaPatch(nil), w.dataLEAs...)
}

// MatchesEmittedObjectV3 detects mutation of emitted sections, symbols,
// relocations, or ISA before the compiler applies module metadata. It does not
// authenticate a cached object, a final image, or the checked-IR input.
func (w *P68CodeWitnessV3) MatchesEmittedObjectV3(obj *tobj.Object) error {
	if w == nil || obj == nil || len(w.functions) == 0 {
		return fmt.Errorf("P68 emitted Code witness is absent")
	}
	hash, err := p68EmittedObjectHashV3(obj)
	if err != nil {
		return err
	}
	if hash != w.emittedHash {
		return fmt.Errorf("P68 emitted object changed after witness capture")
	}
	for _, function := range w.functions {
		if function.start < 0 || function.end <= function.start ||
			function.end > len(obj.Code) ||
			sha256.Sum256(obj.Code[function.start:function.end]) != function.codeHash {
			return fmt.Errorf("P68 function Code changed after witness capture")
		}
	}
	return nil
}

func (w *P68CodeWitnessV3) captureV3(
	obj *tobj.Object,
	functions []P68FunctionExtentV3,
	calls []CallPatch,
	imports []ImportPatch,
	dataLEAs []LeaPatch,
) error {
	if w == nil || obj == nil || len(functions) == 0 {
		return fmt.Errorf("P68 emitted Code witness is absent")
	}
	for i := range functions {
		function := &functions[i]
		if function.name == "" || function.start < 0 ||
			function.end <= function.start || function.end > len(obj.Code) ||
			(i == 0 && function.start != 0) ||
			(i > 0 && function.start != functions[i-1].end) {
			return fmt.Errorf("P68 emitted function extent is incomplete")
		}
		function.codeHash = sha256.Sum256(obj.Code[function.start:function.end])
	}
	if functions[len(functions)-1].end != len(obj.Code) {
		return fmt.Errorf("P68 emitted Code has an unowned tail")
	}
	hash, err := p68EmittedObjectHashV3(obj)
	if err != nil {
		return err
	}
	w.emittedHash = hash
	w.functions = append([]P68FunctionExtentV3(nil), functions...)
	w.calls = append([]CallPatch(nil), calls...)
	w.imports = append([]ImportPatch(nil), imports...)
	w.dataLEAs = append([]LeaPatch(nil), dataLEAs...)
	return nil
}

func p68EmittedObjectHashV3(obj *tobj.Object) ([32]byte, error) {
	var zero [32]byte
	if obj == nil {
		return zero, fmt.Errorf("P68 emitted object is absent")
	}
	// Metadata applied later is excluded deliberately. The final compiler
	// handoff must compare the complete marshaled TOBJ after that step.
	wire, err := json.Marshal(struct {
		Code                  []byte
		RData                 []byte
		Data                  []byte
		Symbols               []tobj.Symbol
		Relocs                []tobj.Reloc
		EmittedISARequirement string
	}{obj.Code, obj.RData, obj.Data, obj.Symbols, obj.Relocs,
		obj.EmittedISARequirement})
	if err != nil {
		return zero, fmt.Errorf("P68 emitted object hash: %w", err)
	}
	return sha256.Sum256(wire), nil
}
