package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/format/tobj"
)

// p68FinalRXOriginV3 is captured by the one-use RTM plan. It records the
// ordinary image before plan patches and the plan result before ELF-address
// relocations. A caller cannot create or replace this private origin record.
type p68FinalRXOriginV3 struct {
	plan     *RuntimeTrustPlanV1
	ordinary *Result
	// ordinaryMetaHash covers every exported field of the ordinary result but
	// the bytes of its three sections. ordinaryHeldInput reports that those
	// sections held the retained input bytes at capture.
	ordinaryMetaHash  [32]byte
	ordinaryHeldInput bool
	ordinaryCode      []byte
	ordinaryRData     []byte
	ordinaryData      []byte
	entryPatches      RuntimeTrustEntryStubPatchesV1
	postCode          []byte
	postRData         []byte
	postData          []byte
	postMetaHash      [32]byte
}

func captureP68FinalRXOriginV3(
	plan *RuntimeTrustPlanV1,
	input RuntimeTrustLinkInputV1,
) (*p68FinalRXOriginV3, error) {
	if plan == nil || input.OrdinaryResult == nil || input.EntryStubPatches == nil ||
		input.OrdinaryResult.p68OriginLedgerV3 == nil {
		return nil, nil // Old RTM call forms retain their existing behavior.
	}
	hash, err := p68OrdinaryMetadataHashV3(input.OrdinaryResult)
	if err != nil {
		return nil, fmt.Errorf("P68 final RX: ordinary result cannot be retained: %w", err)
	}
	return &p68FinalRXOriginV3{
		plan: plan, ordinary: input.OrdinaryResult, ordinaryMetaHash: hash,
		ordinaryHeldInput: bytes.Equal(input.OrdinaryResult.Text, input.Code) &&
			bytes.Equal(input.OrdinaryResult.RData, input.RData) &&
			bytes.Equal(input.OrdinaryResult.Data, input.Data),
		ordinaryCode: bytes.Clone(input.Code), ordinaryRData: bytes.Clone(input.RData),
		ordinaryData: bytes.Clone(input.Data), entryPatches: *input.EntryStubPatches,
	}, nil
}

// p68OrdinaryMetadataHashV3 hashes the JSON form of result with the bytes of
// its three sections left out. The JSON form of a section holds its bytes and
// whether the slice is nil. The hash keeps the second fact, and
// ordinaryUnchangedV3 compares the bytes directly, so megabytes of section data
// are neither encoded nor hashed. An error is the one json.Marshal(result)
// returns: a byte slice cannot fail to encode.
func p68OrdinaryMetadataHashV3(result *Result) ([32]byte, error) {
	metadata := *result
	metadata.Text = p68SectionPresenceV3(result.Text)
	metadata.RData = p68SectionPresenceV3(result.RData)
	metadata.Data = p68SectionPresenceV3(result.Data)
	wire, err := json.Marshal(&metadata)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(wire), nil
}

// p68SectionPresenceV3 returns a slice without bytes that is nil exactly when
// section is nil.
func p68SectionPresenceV3(section []byte) []byte {
	if section == nil {
		return nil
	}
	return []byte{}
}

// ordinaryUnchangedV3 reports whether json.Marshal(result) is what it was for
// the ordinary result at capture and the sections of result hold the retained
// input bytes.
//
// Two JSON forms of a result are equal exactly when every field has the same
// form in both. For the three sections that means the same bytes and the same
// nil state as at capture. The sections must also equal the retained input
// bytes, so they have the bytes they had at capture exactly when the ordinary
// result held the input bytes at capture.
func (origin *p68FinalRXOriginV3) ordinaryUnchangedV3(result *Result) bool {
	hash, err := p68OrdinaryMetadataHashV3(result)
	return err == nil && hash == origin.ordinaryMetaHash && origin.ordinaryHeldInput &&
		bytes.Equal(result.Text, origin.ordinaryCode) &&
		bytes.Equal(result.RData, origin.ordinaryRData) &&
		bytes.Equal(result.Data, origin.ordinaryData)
}

func (origin *p68FinalRXOriginV3) sealPostPlanV3(output RuntimeTrustLinkOutputV1) error {
	if origin == nil {
		return nil
	}
	if len(origin.postCode) != 0 || !output.OriginRegistryClosed {
		return fmt.Errorf("P68 final RX: post-plan origin was reused or left open")
	}
	origin.postCode = bytes.Clone(output.Code)
	origin.postRData = bytes.Clone(output.RData)
	origin.postData = bytes.Clone(output.Data)
	hash, err := p68FinalRXMetadataHashV3(output)
	if err != nil {
		return err
	}
	origin.postMetaHash = hash
	return nil
}

func p68FinalRXMetadataHashV3(output RuntimeTrustLinkOutputV1) ([32]byte, error) {
	output.Code, output.RData, output.Data = nil, nil, nil
	output.p68FinalRXOriginV3 = nil
	wire, err := json.Marshal(output)
	if err != nil {
		return [32]byte{}, fmt.Errorf("P68 final RX: plan metadata cannot be retained: %w", err)
	}
	return sha256.Sum256(wire), nil
}

// P68FinalRXStaticV3 is a byte/partition observation, never a P68 permit.
// Its nonempty unresolved set (returns, indirect targets, syscalls, and
// cross-role CallABI) must be discharged by separate source/runtime proof.
type P68FinalRXStaticV3 struct {
	code       []byte
	codeVAddr  uint64
	unresolved int
}

func (proof *P68FinalRXStaticV3) MatchesCodeV3(code []byte, vaddr uint64) bool {
	return proof != nil && proof.codeVAddr == vaddr && bytes.Equal(proof.code, code)
}

func (proof *P68FinalRXStaticV3) UnresolvedCountV3() int {
	if proof == nil {
		return 0
	}
	return proof.unresolved
}

// ObserveP68FinalRXStaticV3 verifies the complete final section bytes and
// executable Code partition for the current source-bound Standalone RTM path.
// The entry bytes/patch site must be passed by the linker's actual emitter call
// edge. No returned fact is an admission credential.
func ObserveP68FinalRXStaticV3(
	result *Result,
	linked *RuntimeTrustLinkOutputV1,
	source ClosedIslandLinkOriginV1,
	entry []byte,
	mainName string,
	mainCallAt int,
	codeVAddr, rdataVAddr, dataVAddr uint64,
) (*P68FinalRXStaticV3, error) {
	if result == nil || linked == nil || linked.p68FinalRXOriginV3 == nil ||
		len(entry) == 0 || mainName == "" || result.EntryOffset != 0 {
		return nil, fmt.Errorf("P68 final RX: actual source/entry/plan origin is absent")
	}
	origin := linked.p68FinalRXOriginV3
	if origin.ordinary != result || origin.plan == nil ||
		origin.plan.state.Load() != runtimeTrustPlanLinkedV1 ||
		origin.plan.provider == nil || origin.plan.coordinator == nil ||
		result.p68OriginLedgerV3 == nil {
		return nil, fmt.Errorf("P68 final RX: private plan origin changed")
	}
	if !origin.ordinaryUnchangedV3(result) {
		return nil, fmt.Errorf("P68 final RX: retained ordinary result changed")
	}
	if hash, err := p68FinalRXMetadataHashV3(*linked); err != nil || hash != origin.postMetaHash {
		return nil, fmt.Errorf("P68 final RX: trusted plan metadata changed: %v", err)
	}
	if err := result.p68OriginLedgerV3.validateCurrentV3(); err != nil {
		return nil, err
	}
	if err := p68CheckEntryPreimageV3(
		entry,
		origin.ordinaryCode,
		mainCallAt,
		result.Symbols[mainName],
	); err != nil {
		return nil, err
	}
	if err := ObserveClosedIslandSourceFinalV1(
		result,
		linked,
		source,
		codeVAddr,
		rdataVAddr,
		dataVAddr,
	); err != nil {
		return nil, err
	}
	expectedCode, expectedData := bytes.Clone(origin.postCode), bytes.Clone(origin.postData)
	if len(expectedCode) != len(linked.Code) || len(origin.postRData) != len(linked.RData) ||
		len(expectedData) != len(linked.Data) || !bytes.Equal(origin.postRData, linked.RData) {
		return nil, fmt.Errorf("P68 final RX: final section extent changed")
	}
	if err := p68ReplayFinalRelocationsV3(
		expectedCode,
		expectedData,
		result,
		codeVAddr,
		rdataVAddr,
		dataVAddr,
	); err != nil {
		return nil, err
	}
	if !bytes.Equal(expectedCode, linked.Code) || !bytes.Equal(expectedData, linked.Data) {
		return nil, fmt.Errorf("P68 final RX: post-plan byte or relocation changed")
	}
	partition, err := p68FinalRXPartitionV3(result, linked, origin, len(entry), codeVAddr)
	if err != nil {
		return nil, err
	}
	return &P68FinalRXStaticV3{
		code:       bytes.Clone(linked.Code),
		codeVAddr:  codeVAddr,
		unresolved: partition,
	}, nil
}

func p68CheckEntryPreimageV3(entry, ordinary []byte, mainAt, target int) error {
	if len(entry) > len(ordinary) || mainAt < 1 || mainAt > len(entry)-4 ||
		entry[mainAt-1] != 0xe8 || target < len(entry) || target >= len(ordinary) {
		return fmt.Errorf("P68 final RX: emitted entry or main edge is invalid")
	}
	expected := bytes.Clone(entry)
	delta := int64(target) - int64(mainAt+4)
	if delta < math.MinInt32 || delta > math.MaxInt32 {
		return fmt.Errorf("P68 final RX: main edge exceeds rel32")
	}
	binary.LittleEndian.PutUint32(expected[mainAt:mainAt+4], uint32(int32(delta)))
	if !bytes.Equal(expected, ordinary[:len(entry)]) {
		return fmt.Errorf("P68 final RX: emitted entry differs outside exact main patch")
	}
	return nil
}

type p68FinalRXFieldV3 struct{ at, end int }

func p68ReplayFinalRelocationsV3(
	code, data []byte,
	result *Result,
	codeBase, rdataBase, dataBase uint64,
) error {
	if result == nil || len(result.IATRelocs) != 0 || len(result.ImportCalls) != 0 ||
		len(result.BSSRelocs) != 0 || result.BSSSize != 0 || result.BSSAlign != 0 {
		return fmt.Errorf("P68 final RX: unproved import or NOBITS relocation")
	}
	var codeFields, dataFields []p68FinalRXFieldV3
	add := func(base uint64, offset int) (uint64, error) {
		if offset < 0 || uint64(offset) > math.MaxUint64-base {
			return 0, fmt.Errorf("P68 final RX: relocation target address overflows")
		}
		return base + uint64(offset), nil
	}
	put32 := func(dst []byte, fields *[]p68FinalRXFieldV3, at int, value uint64) error {
		if at < 0 || at > len(dst)-4 || value > math.MaxUint32 {
			return fmt.Errorf("P68 final RX: 32-bit relocation field is invalid")
		}
		*fields = append(*fields, p68FinalRXFieldV3{at, at + 4})
		binary.LittleEndian.PutUint32(dst[at:at+4], uint32(value))
		return nil
	}
	put64 := func(dst []byte, fields *[]p68FinalRXFieldV3, at int, value uint64) error {
		if at < 0 || at > len(dst)-8 {
			return fmt.Errorf("P68 final RX: 64-bit relocation field is invalid")
		}
		*fields = append(*fields, p68FinalRXFieldV3{at, at + 8})
		binary.LittleEndian.PutUint64(dst[at:at+8], value)
		return nil
	}
	disp := func(at int, source, target uint64) (uint64, error) {
		if source > math.MaxInt64 || target > math.MaxInt64 || uint64(at) > math.MaxInt64-source-4 {
			return 0, fmt.Errorf("P68 final RX: relocation address overflows")
		}
		delta := int64(target) - int64(source) - int64(at) - 4
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			return 0, fmt.Errorf("P68 final RX: displacement exceeds rel32")
		}
		return uint64(uint32(int32(delta))), nil
	}
	for _, reloc := range result.RDataRelocs {
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(result.RData) {
			return fmt.Errorf("P68 final RX: RData target is absent")
		}
		target, err := add(rdataBase, reloc.TargetOff)
		if err != nil {
			return err
		}
		value, err := disp(reloc.At, codeBase, target)
		if err != nil {
			return err
		}
		if err := put32(code, &codeFields, reloc.At, value); err != nil {
			return err
		}
	}
	for _, reloc := range result.DataRelocs {
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Data) {
			return fmt.Errorf("P68 final RX: Data target is absent")
		}
		target, err := add(dataBase, reloc.TargetOff)
		if err != nil {
			return err
		}
		value, err := disp(reloc.At, codeBase, target)
		if err != nil {
			return err
		}
		if err := put32(code, &codeFields, reloc.At, value); err != nil {
			return err
		}
	}
	for _, reloc := range result.FuncAbsRelocs {
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Text) {
			return fmt.Errorf("P68 final RX: function target is absent")
		}
		target, err := add(codeBase, reloc.TargetOff)
		if err != nil {
			return err
		}
		if err := put32(code, &codeFields, reloc.At, target); err != nil {
			return err
		}
	}
	for _, reloc := range result.DataAbsRelocs {
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Data) {
			return fmt.Errorf("P68 final RX: absolute Data target is absent")
		}
		target, err := add(dataBase, reloc.TargetOff)
		if err != nil {
			return err
		}
		if err := put32(code, &codeFields, reloc.At, target); err != nil {
			return err
		}
	}
	for _, reloc := range result.DataFuncDispRelocs {
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Text) {
			return fmt.Errorf("P68 final RX: Data function target is absent")
		}
		target, err := add(codeBase, reloc.TargetOff)
		if err != nil {
			return err
		}
		value, err := disp(reloc.At, dataBase, target)
		if err != nil {
			return err
		}
		if err := put32(data, &dataFields, reloc.At, value); err != nil {
			return err
		}
	}
	for _, reloc := range result.DataFuncAbsRelocs {
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Text) {
			return fmt.Errorf("P68 final RX: absolute Data function target is absent")
		}
		target, err := add(codeBase, reloc.TargetOff)
		if err != nil {
			return err
		}
		if err := put64(data, &dataFields, reloc.At, target); err != nil {
			return err
		}
	}
	for _, reloc := range result.DataDataAbsRelocs {
		if reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Data) {
			return fmt.Errorf("P68 final RX: Data-to-Data target is absent")
		}
		target, err := add(dataBase, reloc.TargetOff)
		if err != nil {
			return err
		}
		if err := put64(data, &dataFields, reloc.At, target); err != nil {
			return err
		}
	}
	for _, fields := range [][]p68FinalRXFieldV3{codeFields, dataFields} {
		sort.Slice(fields, func(i, j int) bool { return fields[i].at < fields[j].at })
		for index := 1; index < len(fields); index++ {
			if fields[index].at < fields[index-1].end {
				return fmt.Errorf("P68 final RX: relocation fields overlap")
			}
		}
	}
	return nil
}

type p68FinalRXExtentV3 struct{ start, end int }

func p68FinalRXPartitionV3(
	result *Result,
	linked *RuntimeTrustLinkOutputV1,
	origin *p68FinalRXOriginV3,
	entryBytes int,
	codeBase uint64,
) (int, error) {
	extents := []p68FinalRXExtentV3{{0, entryBytes}}
	for _, item := range result.p68OriginLedgerV3.entries {
		if len(item.object.Code) != 0 {
			extents = append(
				extents,
				p68FinalRXExtentV3{item.placement.codeBase, item.placement.codeBase + len(item.object.Code)},
			)
		}
	}
	for _, unit := range []struct{ base, size int }{
		{linked.Layout.ProviderCodeOffset, len(origin.plan.provider.Code)},
		{linked.Layout.CoordinatorCodeOffset, len(origin.plan.coordinator.Code)},
	} {
		if unit.size == 0 {
			return 0, fmt.Errorf("P68 final RX: injected Code is empty")
		}
		extents = append(extents, p68FinalRXExtentV3{unit.base, unit.base + unit.size})
	}
	sort.Slice(extents, func(i, j int) bool { return extents[i].start < extents[j].start })
	previous := 0
	for _, extent := range extents {
		if extent.start < previous || extent.end <= extent.start || extent.end > len(linked.Code) ||
			!p68AllZeroV3(linked.Code[previous:extent.start]) {
			return 0, fmt.Errorf("P68 final RX: Code extent overlaps or gap changed")
		}
		previous = extent.end
	}
	if previous != len(linked.Code) && !p68AllZeroV3(linked.Code[previous:]) {
		return 0, fmt.Errorf("P68 final RX: Code tail changed")
	}
	seeds := []int{0}
	for _, entry := range result.p68OriginLedgerV3.entries {
		for _, symbol := range entry.object.Symbols {
			if symbol.Section == tobj.SymbolSectionCodeV1 {
				seeds = append(seeds, entry.placement.codeBase+int(symbol.Offset))
			}
		}
	}
	for _, unit := range []struct {
		base    int
		symbols []tobj.Symbol
	}{
		{linked.Layout.ProviderCodeOffset, origin.plan.provider.symbols},
		{linked.Layout.CoordinatorCodeOffset, origin.plan.coordinator.symbols},
	} {
		for _, symbol := range unit.symbols {
			if symbol.Section == tobj.SymbolSectionCodeV1 {
				seeds = append(seeds, unit.base+int(symbol.Offset))
			}
		}
	}
	return p68ReachableFinalCodeV3(linked.Code, extents, seeds, codeBase)
}

// The authenticated native constructors contain inline fatal strings after
// UD2. Reachable decoding marks instructions; every other retained byte is an
// exact, forbidden-entry Code literal. It cannot be treated as an instruction
// merely because the registered decoder can decode its first byte.
func p68ReachableFinalCodeV3(
	code []byte,
	extents []p68FinalRXExtentV3,
	seeds []int,
	base uint64,
) (int, error) {
	owner := make([]int, len(code))
	for index := range owner {
		owner[index] = -1
	}
	seedSet := make(map[int]bool, len(seeds))
	for _, seed := range seeds {
		seedSet[seed] = true
	}
	type predecessor struct {
		from int
		kind string
	}
	// The last control edge found into each Code offset, for the diagnostic
	// below: (from<<1 | direct) + 1, and zero while no edge is recorded. Every
	// offset written or read here is inside Code.
	const predDirect = 1
	predPacked := make([]int, len(code))
	pred := func(at int) (predecessor, bool) {
		packed := predPacked[at]
		if packed == 0 {
			return predecessor{}, false
		}
		packed--
		if packed&predDirect != 0 {
			return predecessor{packed >> 1, "direct"}, true
		}
		return predecessor{packed >> 1, "fallthrough"}, true
	}
	work := append([]int(nil), seeds...)
	unresolved := 0
	for len(work) != 0 {
		at := work[len(work)-1]
		work = work[:len(work)-1]
		if at < 0 || at >= len(code) {
			return 0, fmt.Errorf("P68 final RX: control target leaves Code")
		}
		index := sort.Search(len(extents), func(i int) bool { return extents[i].end > at })
		if index == len(extents) || at < extents[index].start {
			return 0, fmt.Errorf("P68 final RX: control enters an alignment gap")
		}
		if owner[at] >= 0 {
			if owner[at] != at {
				root := owner[at]
				steps := 0
				for steps < 10000 {
					prior, ok := pred(root)
					if !ok || prior.kind == "direct" || seedSet[root] || prior.from == root {
						break
					}
					root, steps = prior.from, steps+1
				}
				atPredecessor, _ := pred(at)
				rootPredecessor, _ := pred(root)
				return 0, fmt.Errorf(
					"P68 final RX: control at %#x enters instruction interior at %#x in extent [%d,%d), seed=%v "+
						"predecessor=%+v owner-root=%d root-predecessor=%+v steps=%d",
					base+uint64(at),
					base+uint64(owner[at]),
					extents[index].start,
					extents[index].end,
					seedSet[at],
					atPredecessor,
					root,
					rootPredecessor,
					steps,
				)
			}
			continue
		}
		extent := extents[index]
		inst, err := x64decode.Decode(code[at:extent.end])
		if err != nil || inst.Len <= 0 || inst.Len > 15 || inst.Len > extent.end-at ||
			inst.Op == x64decode.OpInvalid {
			return 0, fmt.Errorf(
				"P68 final RX: reachable instruction at %#x is invalid: %v",
				base+uint64(at),
				err,
			)
		}
		for byteAt := at; byteAt < at+inst.Len; byteAt++ {
			if owner[byteAt] >= 0 && owner[byteAt] != at {
				return 0, fmt.Errorf("P68 final RX: decoded instructions overlap")
			}
			owner[byteAt] = at
		}
		next := at + inst.Len
		hasFallthrough := true
		if p68IsDirectControlV3(inst.Op) {
			rel, direct := inst.Args[0].Relative()
			if direct {
				target := int64(next) + int64(rel)
				if target < 0 || target >= int64(len(code)) {
					return 0, fmt.Errorf("P68 final RX: direct control leaves Code")
				}
				work = append(work, int(target))
				predPacked[int(target)] = (at<<1 | predDirect) + 1
				if target < int64(extent.start) || target >= int64(extent.end) {
					unresolved++
				} // Cross-origin CallABI.
			} else if inst.Op == x64decode.OpCALL || inst.Op == x64decode.OpJMP {
				unresolved++ // Indirect target and lifetime are not proved.
			} else {
				return 0, fmt.Errorf("P68 final RX: conditional control lacks rel32")
			}
			hasFallthrough = inst.Op != x64decode.OpJMP
		} else if p68IsUnsupportedControlV3(inst.Op) || p68HasRelativeArgumentV3(inst) {
			return 0, fmt.Errorf("P68 final RX: unsupported control at %#x", base+uint64(at))
		} else if inst.Op == x64decode.OpRET || inst.Op == x64decode.OpUD2 ||
			inst.Op == x64decode.OpHLT {
			hasFallthrough = false
			// RET needs stack provenance. UD2 and HLT need a no-resuming-
			// handler premise; neither is an ordinary proven exit.
			unresolved++
		} else if inst.Op == x64decode.OpSYSCALL {
			unresolved++ // Syscall allowlist, arguments and phase are separate.
			if index == 0 && next == extent.end && at >= 5 &&
				bytes.Equal(code[at-5:next], []byte{0xb8, 60, 0, 0, 0, 0x0f, 0x05}) {
				hasFallthrough = false // Exact closed entry tail invokes Linux exit(2).
			}
		}
		if hasFallthrough {
			if next >= extent.end {
				return 0, fmt.Errorf("P68 final RX: reachable control falls into a gap or another origin")
			}
			work = append(work, next)
			predPacked[next] = at<<1 + 1
		}
	}
	return unresolved, nil
}

func p68AllZeroV3(code []byte) bool {
	for _, b := range code {
		if b != 0 {
			return false
		}
	}
	return true
}
