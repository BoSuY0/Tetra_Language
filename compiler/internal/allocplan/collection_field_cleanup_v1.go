package allocplan

import (
	"errors"
	"fmt"
	"slices"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

var ErrCollectionFieldCleanupV1 = errors.New("collection field result cleanup")

type CollectionFieldCleanupLocalsV1 struct {
	Function, BindingID, TokenValueID string
	Pointer, Length, Token            int
}

type collectionFieldCleanupV1 struct {
	function, callee, logicalABI, tokenValueID string
	produce, drop                              ir.IRReleasePlanRefV1
	stride                                     uint32
	slots                                      [2]uint32
	value, token, live                         uint32
	locals                                     CollectionFieldCleanupLocalsV1
	mapped                                     bool
}

func (p *Plan) HasCollectionFieldCleanupsV1() bool {
	return p != nil && len(p.collectionFieldCleanupsV1) != 0
}

func (p *Plan) BindCollectionFieldCleanupsV1(
	checked *semantics.CheckedProgram, prog *plir.Program,
) error {
	layouts, err := plir.CheckedCollectionFieldCleanupLayoutsV1(checked, prog)
	if err != nil || len(layouts) == 0 {
		return err
	}
	var rows []collectionFieldCleanupV1
	for _, fn := range prog.Funcs {
		if len(fn.ReleaseBindings) != 1 {
			continue
		}
		binding := fn.ReleaseBindings[0]
		layout, found := layouts[binding.ID]
		if !found {
			continue
		}
		call := fn.Ops[0]
		row := collectionFieldCleanupV1{
			function: fn.Name, callee: call.CallTarget, logicalABI: call.LogicalCallABIDigest,
			tokenValueID: binding.Tokens[0].TokenValueID,
			stride:       layout.Stride,
			slots:        [2]uint32{layout.ValueSlotOffsets[0], layout.ValueSlotOffsets[1]},
			value:        layout.OwnedLeaves[0].ValueOffset, token: layout.OwnedLeaves[0].TokenOffset,
			live: layout.OwnedLeaves[0].LiveOffset,
		}
		for _, planned := range p.Functions {
			if planned.Name != fn.Name {
				continue
			}
			for _, release := range planned.Releases {
				if release.BindingID != binding.ID {
					continue
				}
				if release.DescriptorID != binding.DescriptorID ||
					release.DescriptorAction.Kind != releasecontract.ReleaseActionAllocation ||
					len(release.Tokens) != 1 || release.Tokens[0].TokenValueID != row.tokenValueID {
					return collectionFieldCleanupErrorV1(fn.Name, "release plan disagrees with PLIR")
				}
				switch {
				case release.Role == plir.ReleaseUseProduce && row.produce.PlanID == "":
					row.produce = release.IRRefV1()
				case release.Role == plir.ReleaseUseDrop && row.drop.PlanID == "":
					row.drop = release.IRRefV1()
				default:
					return collectionFieldCleanupErrorV1(fn.Name, "unexpected field release action")
				}
			}
		}
		if row.produce.PlanID == "" || row.drop.PlanID == "" {
			return collectionFieldCleanupErrorV1(fn.Name, "missing field birth or drop plan")
		}
		rows = append(rows, row)
	}
	if len(rows) != len(layouts) {
		return collectionFieldCleanupErrorV1("", "missing checked field binding")
	}
	p.collectionFieldCleanupsV1 = rows
	return nil
}

func (p *Plan) BindCollectionFieldCleanupLocalsV1(locals []CollectionFieldCleanupLocalsV1) error {
	if len(p.collectionFieldCleanupsV1) != len(locals) {
		return collectionFieldCleanupErrorV1("", "missing or extra lowered field bindings")
	}
	for i := range p.collectionFieldCleanupsV1 {
		row := &p.collectionFieldCleanupsV1[i]
		for _, item := range locals {
			if item.BindingID != row.drop.BindingID {
				continue
			}
			if row.mapped || item.Function != row.function || item.TokenValueID != row.tokenValueID ||
				item.Pointer < 0 || item.Length != item.Pointer+1 || item.Token < 0 ||
				item.Token == item.Pointer || item.Token == item.Length {
				return collectionFieldCleanupErrorV1(row.function, "invalid lowered field locals")
			}
			row.locals, row.mapped = item, true
		}
		if !row.mapped {
			return collectionFieldCleanupErrorV1(row.function, "missing lowered field locals")
		}
	}
	return nil
}

func VerifyCollectionFieldCleanupIRV1(p *Plan, prog *ir.IRProgram) error {
	if !p.HasCollectionFieldCleanupsV1() {
		return nil
	}
	for _, row := range p.collectionFieldCleanupsV1 {
		matched := false
		if prog != nil {
			for i := range prog.Funcs {
				if prog.Funcs[i].Name != row.function {
					continue
				}
				if matched || !row.mapped || !row.matches(&prog.Funcs[i]) {
					return collectionFieldCleanupErrorV1(row.function, "IR disagrees with proved cleanup")
				}
				matched = true
			}
		}
		if !matched {
			return collectionFieldCleanupErrorV1(row.function, "missing caller IR")
		}
	}
	return nil
}

func (row collectionFieldCleanupV1) matches(fn *ir.IRFunc) bool {
	locals := row.locals
	if locals.Length >= fn.LocalSlots || locals.Token >= fn.LocalSlots {
		return false
	}
	call, drop, release := -1, -1, -1
	for i := range fn.Instrs {
		op := &fn.Instrs[i]
		switch op.Kind {
		case ir.IRCall:
			if call != -1 || op.Name != row.callee || op.LogicalCallABIDigest != row.logicalABI ||
				op.RetSlots != len(row.slots)+1 || op.ReleaseProducePlan != row.produce ||
				!op.HasOwnerToken || op.OwnerTokenLocal != locals.Token {
				return false
			}
			call = i
		case ir.IRDropOwned, ir.IRReleaseAllocation:
			if op.ReleasePlan != row.drop || !op.HasOwnerToken || op.OwnerTokenLocal != locals.Token ||
				op.OwnershipDomain != ir.IROwnershipDomainHeap ||
				op.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
				!op.RequiresMemDomain || op.MemoryDomainLocal != fn.MemoryDomainLocal ||
				op.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal {
				return false
			}
			if op.Kind == ir.IRReleaseAllocation {
				if release != -1 {
					return false
				}
				release = i
				continue
			}
			if drop != -1 || op.CollectionLengthLocal != locals.Length ||
				op.ArgSlots != len(row.slots) || op.CollectionStride != row.stride ||
				!slices.Equal(op.CollectionSlotOffsets, row.slots[:]) ||
				!slices.Equal(op.CollectionValueOffsets, []uint32{row.value}) ||
				!slices.Equal(op.CollectionTokenOffsets, []uint32{row.token}) ||
				!slices.Equal(op.CollectionLiveOffsets, []uint32{row.live}) ||
				len(op.CollectionIslandLeavesV12) != 0 || op.CollectionOptionalV4 != nil ||
				op.CollectionEnumV7 != nil || op.CollectionNestedV7 != nil {
				return false
			}
			base := op.CollectionBaseLocal
			if base < fn.ParamSlots || base >= fn.LocalSlots-2 ||
				op.CollectionIndexLocal != base+1 || op.CollectionAddressLocal != base+2 {
				return false
			}
			for _, local := range [3]int{locals.Pointer, locals.Length, locals.Token} {
				if local >= base && local <= base+2 {
					return false
				}
			}
			drop = i
		case ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero:
			return false
		case ir.IRReturn:
			if i != len(fn.Instrs)-1 || op.HasReleaseAuthorityV1() {
				return false
			}
		default:
			if op.HasReleaseAuthorityV1() {
				return false
			}
		}
	}
	if call < 0 || drop <= call+3 || release != drop+1 || release != len(fn.Instrs)-2 ||
		fn.Instrs[release+1].Kind != ir.IRReturn {
		return false
	}
	for ordinal, local := range [3]int{locals.Token, locals.Length, locals.Pointer} {
		store := &fn.Instrs[call+1+ordinal]
		if store.Kind != ir.IRStoreLocal || store.Local != local {
			return false
		}
	}
	beforeDrop := &fn.Instrs[drop-1]
	if beforeDrop.Kind != ir.IRLoadLocal || beforeDrop.Local != locals.Pointer {
		return false
	}
	for i := call + 4; i < drop; i++ {
		op := &fn.Instrs[i]
		if op.Kind != ir.IRStoreLocal {
			continue
		}
		if op.Local == locals.Pointer || op.Local == locals.Length ||
			op.Local == locals.Token && (fn.Instrs[i-1].Kind != ir.IRLoadLocal ||
				fn.Instrs[i-1].Local != locals.Token) {
			return false
		}
	}
	return true
}

func collectionFieldCleanupErrorV1(function, reason string) error {
	return fmt.Errorf("%w %q: %s", ErrCollectionFieldCleanupV1, function, reason)
}
