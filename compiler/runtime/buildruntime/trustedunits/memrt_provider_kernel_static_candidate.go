package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
	"tetra_language/compiler/codegen/backend/x64decode"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	kernelStaticTrimSourceV5 = 211073
	kernelStaticTrimPlacedV5 = 230386
)

// These are the four pre-injection TOBJ identities in the frozen V1 manifest,
// in BuildRuntimeTrustedUnitsV1 order. A change to the predecessor producer
// needs a distinct candidate rather than reusing generator version 5.
var kernelStaticPredecessorWireSHA256V5 = [4]string{
	"6edd0fbfb3a098c405b370413a5d55da6212590fa0b395d13440c6fa88f9becd",
	"e5dd268448f286cd476567eac40ce4da276c5bc53c8e915bb8f1a98ae00b2641",
	"1abcc267c8b5f0ca8b86a60856640965df601a7f16d1b947d1991e56cef818de",
	"14eeb338b393a58b1e757786261c9c850ddec5012d5af8e55906fde18ef66803",
}

// BuildRuntimeTrustedUnitsKernelStaticCandidateV5 is an unselected correction
// candidate for the original KernelCombined provider. It does not combine the
// normal-stack, Actor/Task, or any other successor and grants no linker origin.
// The candidate changes only the constructor-proven trim CALL displacement in
// the KernelCombined provider; the other three V1 units retain their bytes.
func BuildRuntimeTrustedUnitsKernelStaticCandidateV5(
	provider *tobj.Object,
) ([]RuntimeTrustedUnitV1, error) {
	if provider == nil {
		return nil, fmt.Errorf("kernel static candidate V5: full Memory provider is absent")
	}
	wire, err := tobj.MarshalObject(provider)
	if err != nil {
		return nil, err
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
		return nil, fmt.Errorf("kernel static candidate V5: full provider constructor payload changed")
	}
	units, err := BuildRuntimeTrustedUnitsV1(retained)
	if err != nil {
		return nil, err
	}
	if len(units) != len(kernelStaticPredecessorWireSHA256V5) {
		return nil, fmt.Errorf("kernel static candidate V5: predecessor role inventory changed")
	}
	for index, unit := range units {
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil ||
			fmt.Sprintf("%x", sha256.Sum256(wire)) != kernelStaticPredecessorWireSHA256V5[index] {
			return nil, fmt.Errorf(
				"kernel static candidate V5: predecessor unit %d differs from frozen V1 wire",
				index,
			)
		}
	}
	if len(units) != 4 || units[1].Role != RuntimeTrustedRoleProviderV1 ||
		units[1].Profile != RuntimeTrustedProfileKernelCombinedV1 ||
		units[1].GeneratorVersion != 1 || units[1].Object == nil {
		return nil, fmt.Errorf("kernel static candidate V5: original KernelCombined provider is absent")
	}
	field, target, err := kernelStaticProviderPCFieldV5(retained, &units[1])
	if err != nil {
		return nil, err
	}
	code := units[1].Object.Code
	if field != 90 || field+4 > len(code) || code[field-1] != 0xe8 ||
		target < 0 || target >= len(code) {
		return nil, fmt.Errorf("kernel static candidate V5: repair field or target is invalid")
	}
	delta := int64(target) - int64(field+4)
	if delta < -1<<31 || delta > 1<<31-1 {
		return nil, fmt.Errorf("kernel static candidate V5: corrected CALL exceeds rel32")
	}
	binary.LittleEndian.PutUint32(code[field:field+4], uint32(int32(delta)))
	units[1].GeneratorVersion = 5
	units[1].Object.CompilerVersion = "tetra-runtime-trusted-unit-kernel-static-candidate-v5"
	if _, err := tobj.MarshalObject(units[1].Object); err != nil {
		return nil, err
	}
	return units, nil
}

// kernelStaticProviderPCFieldV5 replays the entire reachable original Memory
// instruction and relocation inventory against the original KernelCombined
// gate layout. A byte match at field 90 alone is insufficient: an unknown raw
// PC-relative field or a changed gate, symbol, relocation, or site refuses the
// candidate before any correction is applied.
func kernelStaticProviderPCFieldV5(
	source *tobj.Object,
	unit *RuntimeTrustedUnitV1,
) (int, int, error) {
	if source == nil {
		return 0, 0, fmt.Errorf("kernel static candidate V5: full Memory source is absent")
	}
	if unit == nil || unit.Object == nil || unit.Role != RuntimeTrustedRoleProviderV1 ||
		unit.Profile != RuntimeTrustedProfileKernelCombinedV1 || unit.GeneratorVersion != 1 {
		return 0, 0, fmt.Errorf("kernel static candidate V5: original provider identity changed")
	}
	expectedUnit, err := buildRuntimeTrustedUnitV1(
		RuntimeTrustedRoleProviderV1,
		RuntimeTrustedProfileKernelCombinedV1,
		source,
	)
	if err != nil || !slices.Equal(unit.Sites, expectedUnit.Sites) ||
		!slices.Equal(unit.ClosedTargets, expectedUnit.ClosedTargets) ||
		!slices.Equal(unit.Object.Relocs, expectedUnit.Object.Relocs) ||
		!slices.Equal(unit.Object.Symbols, expectedUnit.Object.Symbols) ||
		unit.EvidenceStopSyscallOffset != expectedUnit.EvidenceStopSyscallOffset ||
		unit.FreezeHelperCodeOffset != expectedUnit.FreezeHelperCodeOffset {
		return 0, 0, fmt.Errorf(
			"kernel static candidate V5: original provider metadata or privileged sites changed",
		)
	}
	placed := unit.Object
	if source == nil || len(source.Code) != 253687 || len(source.Code) < 94 ||
		!bytes.Equal(source.Code[89:94], []byte{0xe8, 0x23, 0x38, 0x03, 0x00}) ||
		len(placed.Code) < 94 || !bytes.Equal(placed.Code[89:94], source.Code[89:94]) {
		return 0, 0, fmt.Errorf("kernel static candidate V5: canonical source bridge changed")
	}
	gates, err := kernelStaticGatesV5(source, placed)
	if err != nil {
		return 0, 0, err
	}
	fieldReloc := make(map[int]tobj.Reloc, len(source.Relocs))
	for _, reloc := range source.Relocs {
		at := int(reloc.At)
		if _, duplicate := fieldReloc[at]; duplicate {
			return 0, 0, fmt.Errorf("kernel static candidate V5: duplicate source relocation field")
		}
		fieldReloc[at] = reloc
	}
	if len(fieldReloc) != 913 {
		return 0, 0, fmt.Errorf("kernel static candidate V5: source relocation inventory changed")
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
			return 0, 0, fmt.Errorf("kernel static candidate V5: source control leaves Code")
		}
		if byteOwner[at] >= 0 && byteOwner[at] != at {
			return 0, 0, fmt.Errorf("kernel static candidate V5: source control enters an instruction")
		}
		if seenInstruction[at] {
			continue
		}
		seenInstruction[at] = true
		inst, err := x64decode.Decode(source.Code[at:])
		if err != nil || inst.Len < 1 || inst.Len > 15 || at+inst.Len > len(source.Code) {
			return 0, 0, fmt.Errorf(
				"kernel static candidate V5: source instruction at %d changed: %v",
				at,
				err,
			)
		}
		for position := at; position < at+inst.Len; position++ {
			if byteOwner[position] >= 0 && byteOwner[position] != at {
				return 0, 0, fmt.Errorf("kernel static candidate V5: source instructions overlap")
			}
			byteOwner[position] = at
		}
		next := at + inst.Len
		if inst.PCRel != 0 {
			fields++
			field := at + inst.PCRelOff
			reloc, hasReloc := fieldReloc[field]
			if inst.PCRelOff < 0 || inst.PCRel < 1 || field+inst.PCRel > next {
				return 0, 0, fmt.Errorf("kernel static candidate V5: malformed PC-relative field")
			}
			placedAt := standaloneStaticBodyOffsetV2(gates, at)
			if placedAt+inst.Len > len(placed.Code) {
				return 0, 0, fmt.Errorf("kernel static candidate V5: placed source instruction is absent")
			}
			placedInst, err := x64decode.Decode(placed.Code[placedAt:])
			if err != nil || placedInst.Len != inst.Len ||
				placedInst.PCRel != inst.PCRel || placedInst.PCRelOff != inst.PCRelOff {
				return 0, 0, fmt.Errorf(
					"kernel static candidate V5: placed instruction at source %d changed: %v",
					at,
					err,
				)
			}
			rootRewrite := standaloneStaticRootLoadRewriteV2(
				source.Code,
				placed.Code,
				at,
				placedAt,
				reloc,
				hasReloc,
				inst,
				placedInst,
			)
			if placedInst.Op != inst.Op && !rootRewrite {
				return 0, 0, fmt.Errorf("kernel static candidate V5: unexpected instruction rewrite at %d", at)
			}
			placedField := placedAt + inst.PCRelOff
			if !rootRewrite && (!bytes.Equal(source.Code[at:field], placed.Code[placedAt:placedField]) ||
				!bytes.Equal(
					source.Code[field+inst.PCRel:next],
					placed.Code[placedField+inst.PCRel:placedAt+inst.Len],
				)) {
				return 0, 0, fmt.Errorf(
					"kernel static candidate V5: PC-relative instruction bytes changed at %d",
					at,
				)
			}
			if hasReloc {
				if inst.PCRel != 4 || seenReloc[field] {
					return 0, 0, fmt.Errorf("kernel static candidate V5: relocation field is not exact")
				}
				seenReloc[field] = true
				relocated++
				if err := standaloneStaticCheckRelocV2(source, unit, gates, reloc, placedField); err != nil {
					return 0, 0, err
				}
			} else {
				target, direct, ok := standaloneStaticPCRelTargetV2(inst, next)
				if !ok || target < 0 || target >= len(source.Code) {
					return 0, 0, fmt.Errorf("kernel static candidate V5: raw PC-relative target is unknown")
				}
				placedTarget, _, ok := standaloneStaticPCRelTargetV2(placedInst, placedAt+placedInst.Len)
				if !ok {
					return 0, 0, fmt.Errorf("kernel static candidate V5: placed PC-relative target is unknown")
				}
				expected := standaloneStaticTargetOffsetV2(gates, target, direct)
				if placedTarget != expected {
					changed++
					if at != 89 || field != 90 || inst.Op != x64decode.OpCALL || !direct ||
						target != kernelStaticTrimSourceV5 ||
						placedAt != 89 ||
						placedTarget != kernelStaticTrimSourceV5 {
						return 0, 0, fmt.Errorf(
							"kernel static candidate V5: unknown raw PC-relative change at %d",
							at,
						)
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
	if len(seenInstruction) != 48763 || fields != 7387 || relocated != 913 ||
		len(seenReloc) != len(fieldReloc) || changed != 1 {
		return 0, 0, fmt.Errorf(
			"kernel static candidate V5: source PC-relative inventory changed: instructions=%d fields=%d "+
				"relocated=%d changed=%d",
			len(seenInstruction),
			fields,
			relocated,
			changed,
		)
	}
	expected := standaloneStaticTargetOffsetV2(gates, kernelStaticTrimSourceV5, true)
	var trimMatches, sourceTrimMatches int
	for _, symbol := range source.Symbols {
		if symbol.Name == "__tetra_memory_trim_v2" && symbol.Section == tobj.SymbolSectionCodeV1 &&
			int(symbol.Offset) == kernelStaticTrimSourceV5 {
			sourceTrimMatches++
		}
	}
	for _, symbol := range placed.Symbols {
		if symbol.Name == "__tetra_memory_trim_v2" && symbol.Section == tobj.SymbolSectionCodeV1 &&
			int(symbol.Offset) == expected {
			trimMatches++
		}
	}
	if sourceTrimMatches != 1 || trimMatches != 1 || expected != kernelStaticTrimPlacedV5 ||
		expected < 0 || expected >= len(placed.Code) {
		return 0, 0, fmt.Errorf(
			"kernel static candidate V5: corrected trim target is not the unique placed symbol",
		)
	}
	return 90, expected, nil
}

func kernelStaticGatesV5(source, placed *tobj.Object) ([]standaloneStaticGateV2, error) {
	var gates []standaloneStaticGateV2
	for _, contract := range runtimeabi.MemoryRuntimeV2SymbolContracts() {
		sourceAt, placedAt := -1, -1
		for _, symbol := range source.Symbols {
			if symbol.Name == contract.Name && symbol.Section == tobj.SymbolSectionCodeV1 {
				if sourceAt >= 0 {
					return nil, fmt.Errorf("kernel static candidate V5: duplicate source gate")
				}
				sourceAt = int(symbol.Offset)
			}
		}
		for _, symbol := range placed.Symbols {
			if symbol.Name == contract.Name && symbol.Section == tobj.SymbolSectionCodeV1 {
				if placedAt >= 0 {
					return nil, fmt.Errorf("kernel static candidate V5: duplicate placed gate")
				}
				placedAt = int(symbol.Offset)
			}
		}
		if sourceAt < 0 || placedAt < 0 {
			return nil, fmt.Errorf("kernel static candidate V5: gate symbol is absent")
		}
		gateCode, _, _, _, err := buildRuntimeTrustedMemrtGateWithActorTaskV2(
			contract,
			RuntimeTrustedProfileKernelCombinedV1,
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
			return nil, fmt.Errorf("kernel static candidate V5: gate insertion map changed")
		}
		shift += gate.bytes
	}
	return gates, nil
}

const (
	kernelStaticTrimSourceV7 = 216491
	kernelStaticTrimPlacedV7 = 235804
)

var kernelStaticFullProviderProjectionV7 = [32]byte{
	0xc5, 0x8c, 0x0d, 0xcf, 0xc4, 0x2b, 0xb3, 0xef,
	0x6d, 0x7c, 0x7f, 0x31, 0xd5, 0xd0, 0xd0, 0xd2,
	0x48, 0x1f, 0xae, 0x94, 0x3c, 0x31, 0x66, 0xbb,
	0x1f, 0x31, 0x53, 0xd1, 0x6e, 0xfb, 0x5b, 0x1a,
}

// These are the four pre-injection TOBJ identities from the current V1 producer,
// in BuildRuntimeTrustedUnitsV1 order. A change to the predecessor producer
// needs a distinct candidate rather than reusing generator version 7.
var kernelStaticPredecessorWireSHA256V7 = [4]string{
	"ba33a36de9b28398a9b8c62382ba0a8eddb0802b2d0c9e88fa4d18885a8585c7",
	"1f2fcdc70e33dac2d388fa448527e3647e31631f546274bde7a5aef7944ca8a9",
	"1abcc267c8b5f0ca8b86a60856640965df601a7f16d1b947d1991e56cef818de",
	"14eeb338b393a58b1e757786261c9c850ddec5012d5af8e55906fde18ef66803",
}

// BuildRuntimeTrustedUnitsKernelStaticCandidateV7 is an unselected correction
// candidate for the original KernelCombined provider. It does not combine the
// normal-stack, Actor/Task, or any other successor and grants no linker origin.
// The candidate changes only the constructor-proven trim CALL displacement in
// the KernelCombined provider; the other three V1 units retain their bytes.
func BuildRuntimeTrustedUnitsKernelStaticCandidateV7(
	provider *tobj.Object,
) ([]RuntimeTrustedUnitV1, error) {
	if provider == nil {
		return nil, fmt.Errorf("kernel static candidate V7: full Memory provider is absent")
	}
	wire, err := tobj.MarshalObject(provider)
	if err != nil {
		return nil, err
	}
	retained, err := tobj.ParseObject(wire)
	if err != nil {
		return nil, err
	}
	projection := *retained
	projection.CodegenCacheVariant = ""
	projection.EmittedISARequirement = ""
	projectedWire, err := tobj.MarshalObject(&projection)
	if err != nil || sha256.Sum256(projectedWire) != kernelStaticFullProviderProjectionV7 {
		return nil, fmt.Errorf("kernel static candidate V7: full provider constructor payload changed")
	}
	units, err := BuildRuntimeTrustedUnitsV1(retained)
	if err != nil {
		return nil, err
	}
	if len(units) != len(kernelStaticPredecessorWireSHA256V7) {
		return nil, fmt.Errorf("kernel static candidate V7: predecessor role inventory changed")
	}
	for index, unit := range units {
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil ||
			fmt.Sprintf("%x", sha256.Sum256(wire)) != kernelStaticPredecessorWireSHA256V7[index] {
			return nil, fmt.Errorf(
				"kernel static candidate V7: predecessor unit %d differs from frozen V1 wire",
				index,
			)
		}
	}
	if len(units) != 4 || units[1].Role != RuntimeTrustedRoleProviderV1 ||
		units[1].Profile != RuntimeTrustedProfileKernelCombinedV1 ||
		units[1].GeneratorVersion != 1 || units[1].Object == nil {
		return nil, fmt.Errorf("kernel static candidate V7: original KernelCombined provider is absent")
	}
	field, target, err := kernelStaticProviderPCFieldV7(retained, &units[1])
	if err != nil {
		return nil, err
	}
	code := units[1].Object.Code
	if field != 90 || field+4 > len(code) || code[field-1] != 0xe8 ||
		target < 0 || target >= len(code) {
		return nil, fmt.Errorf("kernel static candidate V7: repair field or target is invalid")
	}
	delta := int64(target) - int64(field+4)
	if delta < -1<<31 || delta > 1<<31-1 {
		return nil, fmt.Errorf("kernel static candidate V7: corrected CALL exceeds rel32")
	}
	binary.LittleEndian.PutUint32(code[field:field+4], uint32(int32(delta)))
	units[1].GeneratorVersion = 7
	units[1].Object.CompilerVersion = "tetra-runtime-trusted-unit-kernel-static-candidate-v7"
	if _, err := tobj.MarshalObject(units[1].Object); err != nil {
		return nil, err
	}
	return units, nil
}

// kernelStaticProviderPCFieldV7 replays the entire reachable original Memory
// instruction and relocation inventory against the original KernelCombined
// gate layout. A byte match at field 90 alone is insufficient: an unknown raw
// PC-relative field or a changed gate, symbol, relocation, or site refuses the
// candidate before any correction is applied.
func kernelStaticProviderPCFieldV7(
	source *tobj.Object,
	unit *RuntimeTrustedUnitV1,
) (int, int, error) {
	if source == nil {
		return 0, 0, fmt.Errorf("kernel static candidate V7: full Memory source is absent")
	}
	if unit == nil || unit.Object == nil || unit.Role != RuntimeTrustedRoleProviderV1 ||
		unit.Profile != RuntimeTrustedProfileKernelCombinedV1 || unit.GeneratorVersion != 1 {
		return 0, 0, fmt.Errorf("kernel static candidate V7: original provider identity changed")
	}
	expectedUnit, err := buildRuntimeTrustedUnitV1(
		RuntimeTrustedRoleProviderV1,
		RuntimeTrustedProfileKernelCombinedV1,
		source,
	)
	if err != nil || !slices.Equal(unit.Sites, expectedUnit.Sites) ||
		!slices.Equal(unit.ClosedTargets, expectedUnit.ClosedTargets) ||
		!slices.Equal(unit.Object.Relocs, expectedUnit.Object.Relocs) ||
		!slices.Equal(unit.Object.Symbols, expectedUnit.Object.Symbols) ||
		unit.EvidenceStopSyscallOffset != expectedUnit.EvidenceStopSyscallOffset ||
		unit.FreezeHelperCodeOffset != expectedUnit.FreezeHelperCodeOffset {
		return 0, 0, fmt.Errorf(
			"kernel static candidate V7: original provider metadata or privileged sites changed",
		)
	}
	placed := unit.Object
	if source == nil || len(source.Code) != 261389 || len(source.Code) < 94 ||
		!bytes.Equal(source.Code[89:94], []byte{0xe8, 0x4d, 0x4d, 0x03, 0x00}) ||
		len(placed.Code) < 94 || !bytes.Equal(placed.Code[89:94], source.Code[89:94]) {
		return 0, 0, fmt.Errorf("kernel static candidate V7: canonical source bridge changed")
	}
	gates, err := kernelStaticGatesV5(source, placed)
	if err != nil {
		return 0, 0, err
	}
	fieldReloc := make(map[int]tobj.Reloc, len(source.Relocs))
	for _, reloc := range source.Relocs {
		at := int(reloc.At)
		if _, duplicate := fieldReloc[at]; duplicate {
			return 0, 0, fmt.Errorf("kernel static candidate V7: duplicate source relocation field")
		}
		fieldReloc[at] = reloc
	}
	if len(fieldReloc) != 926 {
		return 0, 0, fmt.Errorf("kernel static candidate V7: source relocation inventory changed")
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
			return 0, 0, fmt.Errorf("kernel static candidate V7: source control leaves Code")
		}
		if byteOwner[at] >= 0 && byteOwner[at] != at {
			return 0, 0, fmt.Errorf("kernel static candidate V7: source control enters an instruction")
		}
		if seenInstruction[at] {
			continue
		}
		seenInstruction[at] = true
		inst, err := x64decode.Decode(source.Code[at:])
		if err != nil || inst.Len < 1 || inst.Len > 15 || at+inst.Len > len(source.Code) {
			return 0, 0, fmt.Errorf(
				"kernel static candidate V7: source instruction at %d changed: %v",
				at,
				err,
			)
		}
		for position := at; position < at+inst.Len; position++ {
			if byteOwner[position] >= 0 && byteOwner[position] != at {
				return 0, 0, fmt.Errorf("kernel static candidate V7: source instructions overlap")
			}
			byteOwner[position] = at
		}
		next := at + inst.Len
		if inst.PCRel != 0 {
			fields++
			field := at + inst.PCRelOff
			reloc, hasReloc := fieldReloc[field]
			if inst.PCRelOff < 0 || inst.PCRel < 1 || field+inst.PCRel > next {
				return 0, 0, fmt.Errorf("kernel static candidate V7: malformed PC-relative field")
			}
			placedAt := standaloneStaticBodyOffsetV2(gates, at)
			if placedAt+inst.Len > len(placed.Code) {
				return 0, 0, fmt.Errorf("kernel static candidate V7: placed source instruction is absent")
			}
			placedInst, err := x64decode.Decode(placed.Code[placedAt:])
			if err != nil || placedInst.Len != inst.Len ||
				placedInst.PCRel != inst.PCRel || placedInst.PCRelOff != inst.PCRelOff {
				return 0, 0, fmt.Errorf(
					"kernel static candidate V7: placed instruction at source %d changed: %v",
					at,
					err,
				)
			}
			rootRewrite := standaloneStaticRootLoadRewriteV2(
				source.Code,
				placed.Code,
				at,
				placedAt,
				reloc,
				hasReloc,
				inst,
				placedInst,
			)
			if placedInst.Op != inst.Op && !rootRewrite {
				return 0, 0, fmt.Errorf("kernel static candidate V7: unexpected instruction rewrite at %d", at)
			}
			placedField := placedAt + inst.PCRelOff
			if !rootRewrite && (!bytes.Equal(source.Code[at:field], placed.Code[placedAt:placedField]) ||
				!bytes.Equal(
					source.Code[field+inst.PCRel:next],
					placed.Code[placedField+inst.PCRel:placedAt+inst.Len],
				)) {
				return 0, 0, fmt.Errorf(
					"kernel static candidate V7: PC-relative instruction bytes changed at %d",
					at,
				)
			}
			if hasReloc {
				if inst.PCRel != 4 || seenReloc[field] {
					return 0, 0, fmt.Errorf("kernel static candidate V7: relocation field is not exact")
				}
				seenReloc[field] = true
				relocated++
				if err := standaloneStaticCheckRelocV2(source, unit, gates, reloc, placedField); err != nil {
					return 0, 0, err
				}
			} else {
				target, direct, ok := standaloneStaticPCRelTargetV2(inst, next)
				if !ok || target < 0 || target >= len(source.Code) {
					return 0, 0, fmt.Errorf("kernel static candidate V7: raw PC-relative target is unknown")
				}
				placedTarget, _, ok := standaloneStaticPCRelTargetV2(placedInst, placedAt+placedInst.Len)
				if !ok {
					return 0, 0, fmt.Errorf("kernel static candidate V7: placed PC-relative target is unknown")
				}
				expected := standaloneStaticTargetOffsetV2(gates, target, direct)
				if placedTarget != expected {
					changed++
					if at != 89 || field != 90 || inst.Op != x64decode.OpCALL || !direct ||
						target != kernelStaticTrimSourceV7 ||
						placedAt != 89 ||
						placedTarget != kernelStaticTrimSourceV7 {
						return 0, 0, fmt.Errorf(
							"kernel static candidate V7: unknown raw PC-relative change at %d",
							at,
						)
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
		return 0, 0, fmt.Errorf(
			"kernel static candidate V7: source PC-relative inventory changed: instructions=%d fields=%d "+
				"relocated=%d changed=%d",
			len(seenInstruction),
			fields,
			relocated,
			changed,
		)
	}
	expected := standaloneStaticTargetOffsetV2(gates, kernelStaticTrimSourceV7, true)
	var trimMatches, sourceTrimMatches int
	for _, symbol := range source.Symbols {
		if symbol.Name == "__tetra_memory_trim_v2" && symbol.Section == tobj.SymbolSectionCodeV1 &&
			int(symbol.Offset) == kernelStaticTrimSourceV7 {
			sourceTrimMatches++
		}
	}
	for _, symbol := range placed.Symbols {
		if symbol.Name == "__tetra_memory_trim_v2" && symbol.Section == tobj.SymbolSectionCodeV1 &&
			int(symbol.Offset) == expected {
			trimMatches++
		}
	}
	if sourceTrimMatches != 1 || trimMatches != 1 || expected != kernelStaticTrimPlacedV7 ||
		expected < 0 || expected >= len(placed.Code) {
		return 0, 0, fmt.Errorf(
			"kernel static candidate V7: corrected trim target is not the unique placed symbol",
		)
	}
	return 90, expected, nil
}
