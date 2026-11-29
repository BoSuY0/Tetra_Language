package plir

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// Payload paths bind each active source claim to one leaf of the whole sum.
// Sources can be named owners; they need not occupy the new enum's storage.
type CollectionEnumBirthV8 struct {
	Payloads        []CollectionEnumPayloadV8 `json:"payloads"`
	ActiveLeavesV12 *[]string                 `json:"active_leaves_v12,omitempty"`
}

type CollectionEnumPayloadV8 struct {
	LeafPath, BindingID string
}

func collectionEnumBirthContinuityV8(
	fn Function, op Operation, bindings map[string]releasecontract.ReleaseBindingV1,
) bool {
	if !fn.ExplicitMemoryRuntimeV2 || !CollectionEnumBirthV7(op) ||
		op.CollectionEnumBirthV8 == nil || len(op.Outputs) != 1 ||
		op.Outputs[0] == "" || strings.Contains(op.Outputs[0], ".") {
		return false
	}
	ordinal, err := strconv.Atoi(strings.TrimPrefix(op.Note, collectionEnumBirthNoteV7))
	if err != nil || ordinal < 0 || ordinal > 63 {
		return false
	}
	payloads := op.CollectionEnumBirthV8.Payloads
	if len(op.ReleaseUses) != len(payloads)+1 {
		return false
	}
	produce := op.ReleaseUses[len(payloads)]
	target := bindings[produce.BindingID]
	if produce.Role != ReleaseUseProduce || target.ID == "" ||
		target.ValueID != valueID(ValueLocal, op.Outputs[0]) ||
		target.BirthID != op.ID+":output:0" || len(target.Tokens) == 0 ||
		len(target.DropFlags) != 0 || produce.DescriptorID != target.DescriptorID {
		return false
	}
	sources := map[string]releasecontract.ReleaseBindingV1{}
	used := map[string]bool{}
	for i, payload := range payloads {
		use := op.ReleaseUses[i]
		source := bindings[payload.BindingID]
		if payload.LeafPath == "" || use.Role != ReleaseUseTransfer ||
			use.BindingID != payload.BindingID || source.ID == "" || used[source.ID] ||
			use.DescriptorID != source.DescriptorID || len(source.Tokens) != 1 ||
			source.Tokens[0].LeafPath != "" || len(source.DropFlags) != 0 ||
			len(use.GuardIDs) != 0 || !releaseOperationValuesContain(source.ValueID, op.Inputs) {
			return false
		}
		if _, duplicate := sources[payload.LeafPath]; duplicate {
			return false
		}
		used[source.ID], sources[payload.LeafPath] = true, source
	}
	for _, token := range target.Tokens {
		if token.LeafPath == "" {
			return false
		}
		path := strings.ReplaceAll(token.LeafPath, "/", ".")
		if source, active := sources[path]; active {
			if token.Allocation != source.Tokens[0].Allocation ||
				token.TokenValueID == source.Tokens[0].TokenValueID {
				return false
			}
			delete(sources, path)
		} else if token.Allocation != (releasecontract.ReleaseAllocationRefV1{
			Kind: releasecontract.ReleaseAllocationInherited,
		}) {
			return false
		}
	}
	return len(sources) == 0
}

func (b *builder) walkCollectionEnumPayloadsV8(
	expr frontend.Expr, temporary string, variant semantics.EnumCaseInfo,
) {
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return
	}
	for i, arg := range call.Args {
		path := fmt.Sprintf("%s.%s.%d", temporary, variant.Name, i)
		leaves, _ := semantics.OwnedReleaseGuardedLeavesV2(variant.PayloadTypes[i], b.types)
		if len(leaves) == 0 {
			b.walkExpr(arg, "")
			continue
		}
		if _, named := arg.(*frontend.IdentExpr); named {
			b.walkExpr(arg, "")
			b.bindAggregateReleaseAliasV1(path, exprPath(arg))
			for _, leaf := range leaves {
				if leaf.Path != "" {
					b.bindAggregateReleaseAliasV1(path+"."+leaf.Path, exprPath(arg)+"."+leaf.Path)
				}
			}
		} else {
			b.walkExpr(arg, path)
		}
	}
}
