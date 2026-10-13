package linkcore

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func (plan *RuntimeTrustPlanV1) patchStandaloneIslandEntryV1(
	input RuntimeTrustLinkInputV1, layout RuntimeTrustSectionLayoutV1, code []byte,
) error {
	p := input.EntryStubPatches
	const required = tobj.ObjectRequirementIslandBackingV1
	if plan.profile != runtimeobjecttrust.ProfileStandalone || input.OrdinaryResult == nil ||
		!input.OrdinaryResult.ObjectContractProfile.HasRequirement(required) {
		return fmt.Errorf("RTM1015 standalone Island entry lacks its authenticated closure")
	}
	for _, at := range []int{p.KernelInitAt, p.KernelShutdownAt, p.ProfileAddressAt,
		p.ConfigurationAddressAt, p.RuntimeGlobalAt, p.DomainOpenAt, p.DomainCloseAt,
		p.TypedOwnerBindAt[0], p.TypedOwnerBindAt[2], p.TypedOwnerDigestAt[0],
		p.TypedOwnerDigestAt[2], p.TypedOwnerDigestAt[4]} {
		if at != 0 {
			return fmt.Errorf("RTM1007 standalone Island entry contains a Kernel patch")
		}
	}
	seen := make(map[int]bool)
	for _, at := range []int{p.EnterAt, p.ShutdownAt, p.WorkerAttachAt, p.WorkerDetachAt,
		p.TypedOwnerBindAt[1], p.TypedOwnerDigestAt[1], p.TypedOwnerDigestAt[3]} {
		if at <= 0 || at > len(input.Code)-4 {
			return fmt.Errorf("RTM1007 incomplete standalone Island patch set")
		}
		for offset := at; offset < at+4; offset++ {
			if seen[offset] {
				return fmt.Errorf("RTM1007 overlapping standalone Island patches")
			}
			seen[offset] = true
		}
	}
	patchCall := func(at int, target int) error {
		if input.Code[at-1] != 0xe8 || target < 0 || target >= len(code) {
			return fmt.Errorf("RTM1007 invalid standalone Island call or target")
		}
		return patchRuntimeTrustDeferredDisp32V1(code, at, input.CodeVAddr,
			input.CodeVAddr, uint64(target))
	}
	// Ordinary-object validation permits this definition only in the exact
	// bootstrap executable and forbids every ordinary relocation importing it.
	binder, ok := input.OrdinaryResult.Symbols[runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol]
	binding := plan.ordinaryBinding
	if !ok || binding == nil || input.OrdinaryResult.runtimeTrustOrdinary != binding ||
		!binding.hasIslandBootstrap || binder != binding.islandBootstrapAt ||
		binder < 0 || binder >= len(input.Code) {
		return runtimeTrustClosedTargetViolationV1("standalone Island bootstrap is absent")
	}
	if err := patchCall(p.TypedOwnerBindAt[1], binder); err != nil {
		return err
	}
	for _, target := range []struct {
		at   int
		name string
	}{
		{p.WorkerAttachAt, runtimeabi.MemoryRuntimeWorkerAttachV2Symbol},
		{p.WorkerDetachAt, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol},
	} {
		offset := -1
		for _, symbol := range plan.provider.symbols {
			if symbol.Name == target.name && symbol.Section == tobj.SymbolSectionCodeV1 &&
				uint64(symbol.Offset) < uint64(len(plan.provider.Code)) {
				offset = layout.ProviderCodeOffset + int(symbol.Offset)
				break
			}
		}
		if err := patchCall(target.at, offset); err != nil {
			return err
		}
	}
	if len(input.RData) < 16 {
		return runtimeTrustClosedTargetViolationV1("standalone Island union table is absent")
	}
	count := int(binary.LittleEndian.Uint32(input.RData))
	if count > 64 || count > (len(input.RData)-16)/40 {
		return runtimeTrustClosedTargetViolationV1("standalone Island union table extent")
	}
	tableBytes := 16 + count*40
	union, err := tobj.ParseObjectContractTableBytesV1("linux-x64", input.RData[:tableBytes])
	if err != nil {
		return err
	}
	for _, target := range []struct {
		at   int
		kind tobj.ObjectContractKindV1
	}{
		{p.TypedOwnerDigestAt[1], tobj.ObjectContractIslandLayoutV1},
		{p.TypedOwnerDigestAt[3], tobj.ObjectContractIslandOwnerLayoutV1},
	} {
		if target.at < 3 || !bytes.Equal(input.Code[target.at-3:target.at], []byte{0x48, 0x8d, 0x05}) {
			return fmt.Errorf("RTM1007 invalid standalone Island layout address")
		}
		rowOffset := -1
		for index, row := range union.Rows {
			if row.Kind == target.kind {
				rowOffset = 16 + index*40 + 8
				break
			}
		}
		symbol, ok := input.OrdinaryResult.RDataSymbols[tobj.ObjectContractKindSymbolV1(target.kind)]
		if rowOffset < 0 || !ok || symbol != rowOffset || rowOffset+32 > tableBytes {
			return runtimeTrustClosedTargetViolationV1("standalone Island layout is not a sealed union row")
		}
		if err := patchRuntimeTrustDeferredDisp32V1(code, target.at, input.CodeVAddr,
			input.RDataVAddr, uint64(rowOffset)); err != nil {
			return err
		}
	}
	return nil
}
