package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"

	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// The two codegen-attestation strings are added after the full Memory object
// constructor returns. This pin covers every field consumed by the trusted
// unit constructor. The complete, unnormalized wire and effective selection
// still require the separate linker origin check before any V2 bundle is used.
var standaloneStaticFullProviderProjectionV2 = [32]byte{
	0xc5, 0x8c, 0x0d, 0xcf, 0xc4, 0x2b, 0xb3, 0xef,
	0x6d, 0x7c, 0x7f, 0x31, 0xd5, 0xd0, 0xd0, 0xd2,
	0x48, 0x1f, 0xae, 0x94, 0x3c, 0x31, 0x66, 0xbb,
	0x1f, 0x31, 0x53, 0xd1, 0x6e, 0xfb, 0x5b, 0x1a,
}

type standaloneStaticGateV2 struct {
	source int
	placed int
	bytes  int
}

// BuildRuntimeTrustedUnitsStandaloneStaticV2 is an unselected constructor.
// It leaves all V1 outputs unchanged and repairs only the sole constructor-
// proven, unrelocated PC-relative field displaced by V1 gate insertion.
// A returned TOBJ is not an origin permit or a selected trust root.
func BuildRuntimeTrustedUnitsStandaloneStaticV2(
	provider *tobj.Object,
) ([]RuntimeTrustedUnitV1, error) {
	return buildRuntimeTrustedUnitsStandaloneStaticV2(provider, standaloneStaticUnitsV2)
}

// buildRuntimeTrustedUnitsStandaloneStaticV2 builds the units, or copies the
// ones share keeps for a provider with the same wire. A nil share always builds.
func buildRuntimeTrustedUnitsStandaloneStaticV2(
	provider *tobj.Object,
	share *standaloneStaticUnitsShareV2,
) ([]RuntimeTrustedUnitV1, error) {
	if provider == nil {
		return nil, fmt.Errorf("standalone static V2: full Memory provider is absent")
	}
	wire, err := tobj.MarshalObject(provider)
	if err != nil {
		return nil, err
	}
	if units, ok := share.find(wire); ok {
		return units, nil
	}
	retained, err := tobj.ParseObject(wire)
	if err != nil {
		return nil, err
	}
	projection := *retained
	projection.CodegenCacheVariant = ""
	projection.EmittedISARequirement = ""
	projectedWire, err := tobj.MarshalObject(&projection)
	if err != nil || sha256.Sum256(projectedWire) != standaloneStaticFullProviderProjectionV2 {
		return nil, fmt.Errorf("standalone static V2: full provider constructor payload changed")
	}
	units, err := BuildRuntimeTrustedUnitsV1(retained)
	if err != nil {
		return nil, err
	}
	if len(units) != 4 || units[0].Role != RuntimeTrustedRoleProviderV1 ||
		units[0].Profile != RuntimeTrustedProfileStandaloneV1 || units[0].Object == nil {
		return nil, fmt.Errorf("standalone static V2: V1 role inventory changed")
	}
	field, target, err := standaloneStaticProviderPCFieldV2(retained, &units[0])
	if err != nil {
		return nil, err
	}
	code := units[0].Object.Code
	if field < 1 || field+4 > len(code) || code[field-1] != 0xe8 ||
		target < 0 || target >= len(code) {
		return nil, fmt.Errorf("standalone static V2: repair field or target is invalid")
	}
	delta := int64(target) - int64(field+4)
	if delta < -1<<31 || delta > 1<<31-1 {
		return nil, fmt.Errorf("standalone static V2: repaired CALL exceeds rel32")
	}
	binary.LittleEndian.PutUint32(code[field:field+4], uint32(int32(delta)))
	units[0].GeneratorVersion = 2
	units[0].Object.CompilerVersion = "tetra-runtime-trusted-unit-standalone-static-v2"
	if _, err := tobj.MarshalObject(units[0].Object); err != nil {
		return nil, err
	}
	share.keep(wire, units)
	return units, nil
}

func standaloneStaticProviderPCFieldV2(
	source *tobj.Object,
	unit *RuntimeTrustedUnitV1,
) (int, int, error) {
	if unit == nil {
		return 0, 0, fmt.Errorf("standalone static V2: trusted unit is absent")
	}
	placed := unit.Object
	if source == nil || placed == nil || len(source.Code) != 261389 ||
		len(source.Code) < 94 || !bytes.Equal(source.Code[89:94], []byte{0xe8, 0x4d, 0x4d, 0x03, 0x00}) {
		return 0, 0, fmt.Errorf("standalone static V2: canonical source bridge changed")
	}
	gate, err := standaloneStaticGatesV2(source, placed)
	if err != nil {
		return 0, 0, err
	}
	fieldReloc := make(map[int]tobj.Reloc, len(source.Relocs))
	for _, reloc := range source.Relocs {
		at := int(reloc.At)
		if _, duplicate := fieldReloc[at]; duplicate {
			return 0, 0, fmt.Errorf("standalone static V2: duplicate source relocation field")
		}
		fieldReloc[at] = reloc
	}
	if len(fieldReloc) != 926 {
		return 0, 0, fmt.Errorf("standalone static V2: source relocation inventory changed")
	}
	seenReloc := make(map[int]bool, len(fieldReloc))
	seenInstruction := make(map[int]bool)
	byteOwner := make([]int, len(source.Code))
	for index := range byteOwner {
		byteOwner[index] = -1
	}
	work := make([]int, 0, len(source.Symbols))
	for _, symbol := range source.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			work = append(work, int(symbol.Offset))
		}
	}
	fields, relocated, changed := 0, 0, 0
	for len(work) != 0 {
		at := work[len(work)-1]
		work = work[:len(work)-1]
		if at < 0 || at >= len(source.Code) {
			return 0, 0, fmt.Errorf("standalone static V2: source control leaves Code")
		}
		if byteOwner[at] >= 0 && byteOwner[at] != at {
			return 0, 0, fmt.Errorf("standalone static V2: source control enters an instruction")
		}
		if seenInstruction[at] {
			continue
		}
		seenInstruction[at] = true
		inst, err := x64decode.Decode(source.Code[at:])
		if err != nil || inst.Len < 1 || inst.Len > 15 || at+inst.Len > len(source.Code) {
			return 0, 0, fmt.Errorf("standalone static V2: source instruction at %d changed: %v", at, err)
		}
		for position := at; position < at+inst.Len; position++ {
			if byteOwner[position] >= 0 && byteOwner[position] != at {
				return 0, 0, fmt.Errorf("standalone static V2: source instructions overlap")
			}
			byteOwner[position] = at
		}
		next := at + inst.Len
		if inst.PCRel != 0 {
			fields++
			field := at + inst.PCRelOff
			reloc, hasReloc := fieldReloc[field]
			if inst.PCRelOff < 0 || inst.PCRel < 1 || field+inst.PCRel > next {
				return 0, 0, fmt.Errorf("standalone static V2: malformed PC-relative field")
			}
			placedAt := standaloneStaticBodyOffsetV2(gate, at)
			if placedAt+inst.Len > len(placed.Code) {
				return 0, 0, fmt.Errorf("standalone static V2: placed source instruction is absent")
			}
			placedInst, err := x64decode.Decode(placed.Code[placedAt:])
			if err != nil || placedInst.Len != inst.Len ||
				placedInst.PCRel != inst.PCRel || placedInst.PCRelOff != inst.PCRelOff {
				return 0, 0, fmt.Errorf(
					"standalone static V2: placed source instruction at source %d placed %d changed: source=%x "+
						"placed=%x source-op=%s placed-op=%s decode=%v",
					at,
					placedAt,
					source.Code[at:next],
					placed.Code[placedAt:placedAt+inst.Len],
					inst.Name,
					placedInst.Name,
					err,
				)
			}
			if placedInst.Op != inst.Op &&
				!standaloneStaticRootLoadRewriteV2(
					source.Code,
					placed.Code,
					at,
					placedAt,
					reloc,
					hasReloc,
					inst,
					placedInst,
				) {
				return 0, 0, fmt.Errorf("standalone static V2: unexpected source instruction rewrite at %d", at)
			}
			if hasReloc {
				if inst.PCRel != 4 || seenReloc[field] {
					return 0, 0, fmt.Errorf("standalone static V2: relocation field is not exact")
				}
				seenReloc[field] = true
				relocated++
				if err := standaloneStaticCheckRelocV2(
					source,
					unit,
					gate,
					reloc,
					placedAt+inst.PCRelOff,
				); err != nil {
					return 0, 0, err
				}
			} else {
				target, direct, ok := standaloneStaticPCRelTargetV2(inst, next)
				if !ok || target < 0 || target >= len(source.Code) {
					return 0, 0, fmt.Errorf("standalone static V2: raw PC-relative target is unknown")
				}
				placedTarget, _, ok := standaloneStaticPCRelTargetV2(placedInst, placedAt+placedInst.Len)
				if !ok {
					return 0, 0, fmt.Errorf("standalone static V2: placed PC-relative target is unknown")
				}
				expected := standaloneStaticTargetOffsetV2(gate, target, direct)
				if placedTarget != expected {
					changed++
					if at != 89 || field != 90 || inst.Op != x64decode.OpCALL || !direct ||
						target != 216491 || placedAt != 89 || placedTarget != 216491 || expected != 219968 {
						return 0, 0, fmt.Errorf("standalone static V2: unknown raw PC-relative change at %d", at)
					}
				}
			}
		}
		follow := true
		if rel, direct := inst.Args[0].Relative(); direct {
			work = append(work, next+int(rel))
			if inst.Op == x64decode.OpJMP {
				follow = false
			}
		} else if inst.Op == x64decode.OpJMP {
			follow = false
		} else if inst.Op == x64decode.OpRET || inst.Op == x64decode.OpUD2 ||
			inst.Op == x64decode.OpHLT {
			follow = false
		}
		if follow && next < len(source.Code) {
			work = append(work, next)
		}
	}
	if len(seenInstruction) != 50051 || fields != 7967 || relocated != 926 ||
		len(seenReloc) != len(fieldReloc) || changed != 1 {
		return 0, 0, fmt.Errorf("standalone static V2: source PC-relative inventory changed")
	}
	return 90, standaloneStaticTargetOffsetV2(gate, 216491, true), nil
}

func standaloneStaticRootLoadRewriteV2(
	source, placed []byte,
	sourceAt, placedAt int,
	reloc tobj.Reloc,
	hasReloc bool,
	before, after x64decode.Inst,
) bool {
	if !hasReloc || reloc.Kind != tobj.RelocDataDisp32 || reloc.Name != "" || reloc.Addend != 0 ||
		before.Op != x64decode.OpLEA || after.Op != x64decode.OpMOV ||
		before.Len != 7 || after.Len != 7 ||
		sourceAt+runtimeTrustedMemrtRootLoadBytesV1 > len(source) ||
		placedAt+runtimeTrustedMemrtRootLoadBytesV1 > len(placed) ||
		!bytes.Equal(
			source[sourceAt:sourceAt+runtimeTrustedMemrtRootLoadBytesV1],
			runtimeabi.MemoryRuntimePrivateProcessRootLoadV1(),
		) ||
		!bytes.Equal(placed[placedAt:placedAt+7], []byte{0x48, 0x8b, 0x3d, 0, 0, 0, 0}) {
		return false
	}
	for _, b := range placed[placedAt+7 : placedAt+runtimeTrustedMemrtRootLoadBytesV1] {
		if b != 0x90 {
			return false
		}
	}
	return true
}

func standaloneStaticGatesV2(source, placed *tobj.Object) ([]standaloneStaticGateV2, error) {
	var gates []standaloneStaticGateV2
	for _, contract := range runtimeabi.MemoryRuntimeV2SymbolContracts() {
		var sourceAt, placedAt int = -1, -1
		for _, symbol := range source.Symbols {
			if symbol.Name == contract.Name && symbol.Section == tobj.SymbolSectionCodeV1 {
				if sourceAt >= 0 {
					return nil, fmt.Errorf("standalone static V2: duplicate source gate")
				}
				sourceAt = int(symbol.Offset)
			}
		}
		for _, symbol := range placed.Symbols {
			if symbol.Name == contract.Name && symbol.Section == tobj.SymbolSectionCodeV1 {
				if placedAt >= 0 {
					return nil, fmt.Errorf("standalone static V2: duplicate placed gate")
				}
				placedAt = int(symbol.Offset)
			}
		}
		if sourceAt < 0 || placedAt < 0 {
			return nil, fmt.Errorf("standalone static V2: gate symbol is absent")
		}
		gateCode, _, _, _, err := buildRuntimeTrustedMemrtGateWithActorTaskV2(
			contract,
			RuntimeTrustedProfileStandaloneV1,
			false,
		)
		if err != nil {
			return nil, err
		}
		gates = append(
			gates,
			standaloneStaticGateV2{source: sourceAt, placed: placedAt, bytes: len(gateCode)},
		)
	}
	sort.Slice(gates, func(i, j int) bool { return gates[i].source < gates[j].source })
	shift := 0
	for index, gate := range gates {
		if gate.source < 0 || gate.source >= len(source.Code) || gate.placed != gate.source+shift ||
			gate.bytes == 0 || (index > 0 && gates[index-1].source == gate.source) {
			return nil, fmt.Errorf("standalone static V2: gate insertion map changed")
		}
		shift += gate.bytes
	}
	return gates, nil
}

func standaloneStaticBodyOffsetV2(gates []standaloneStaticGateV2, sourceAt int) int {
	shift := 0
	for _, gate := range gates {
		if gate.source > sourceAt {
			break
		}
		shift += gate.bytes
	}
	return sourceAt + shift
}

func standaloneStaticTargetOffsetV2(gates []standaloneStaticGateV2, sourceAt int, direct bool) int {
	if direct {
		for _, gate := range gates {
			if gate.source == sourceAt {
				return gate.placed
			}
		}
	}
	return standaloneStaticBodyOffsetV2(gates, sourceAt)
}

func standaloneStaticPCRelTargetV2(inst x64decode.Inst, next int) (int, bool, bool) {
	for _, arg := range inst.Args {
		if rel, ok := arg.Relative(); ok {
			return next + int(rel), true, true
		}
		if disp, ok := arg.RIPMemory(); ok {
			return next + int(disp), false, true
		}
	}
	return 0, false, false
}

func standaloneStaticCheckRelocV2(
	source *tobj.Object,
	unit *RuntimeTrustedUnitV1,
	gates []standaloneStaticGateV2,
	reloc tobj.Reloc,
	field int,
) error {
	placed := unit.Object
	for _, retained := range placed.Relocs {
		if int(retained.At) == field && retained.Kind == reloc.Kind {
			return nil
		}
	}
	if reloc.Kind == tobj.RelocBSSDisp32 || reloc.Kind == tobj.RelocRDataDisp32 {
		for _, site := range unit.Sites {
			if int(site.PatchOffset) == field && site.PatchWidth == 4 &&
				site.PatchKind == RuntimeTrustedPatchLEAR11V1 {
				return nil
			}
		}
	}
	if reloc.Kind == tobj.RelocCallRel32 && reloc.Name != "" {
		for _, symbol := range source.Symbols {
			if symbol.Name == reloc.Name && symbol.Section == tobj.SymbolSectionCodeV1 {
				if field < 1 || placed.Code[field-1] != 0xe8 || field+4 > len(placed.Code) {
					return fmt.Errorf("standalone static V2: internal call opcode changed")
				}
				got := field + 4 + int(int32(binary.LittleEndian.Uint32(placed.Code[field:field+4])))
				if got == standaloneStaticBodyOffsetV2(gates, int(symbol.Offset)) {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("standalone static V2: source relocation at %d has no retained patch", reloc.At)
}
