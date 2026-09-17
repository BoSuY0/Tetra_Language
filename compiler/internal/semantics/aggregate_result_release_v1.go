package semantics

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/releasecontract"
)

// A local record result can promise its complete allocation tree. This promise
// is seeded before SCC checking, then every return must prove unique owned
// leaves. It does not remove the source lifecycle or physical ABI quarantine.
func localAggregateResultShapeV1(sig FuncSig, types map[string]*TypeInfo) bool {
	info := types[sig.ReturnType]
	return sig.ReleaseContractLocal && !sig.Generic && !sig.Async && sig.ThrowsType == "" &&
		(sig.ReturnOwnership == "" || sig.ReturnOwnership == "owned") &&
		info != nil && info.Kind == TypeStruct && info.ActorResultName == ""
}

func localAggregateResultHasReleaseContractV1(sig FuncSig, types map[string]*TypeInfo) bool {
	return localAggregateResultShapeV1(sig, types) &&
		AggregateAllocationReleaseReferenceMatchesV1(
			sig.ReturnType, types, sig.ReturnReleaseDescriptor,
		)
}

func allocationResultHasReleaseContractV1(sig FuncSig, types map[string]*TypeInfo) bool {
	return actorResultHasReleaseContractV1(sig, types) ||
		localAggregateResultHasReleaseContractV1(sig, types)
}

func seedLocalAggregateResultReleaseV1(
	funcs map[string]FuncSig, contexts map[string]semanticInterproceduralFunction,
	types map[string]*TypeInfo,
) error {
	names := make([]string, 0, len(contexts))
	for name := range contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		context, sig := contexts[name], funcs[name]
		if context.interfaceModule || context.fn == nil || len(context.fn.Body) == 0 ||
			!localAggregateResultShapeV1(sig, types) {
			continue
		}
		derived, supported, err := aggregateAllocationReleaseV1(sig.ReturnType, types)
		if err != nil {
			return err
		}
		if supported {
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(derived.Root)
			funcs[name] = sig
		}
	}
	return nil
}

func populateLocalAggregateResultReleaseV1(checked *CheckedProgram) error {
	var descriptors []releasecontract.ReleaseDescriptorV1
	for _, fn := range checked.Funcs {
		sig := checked.FuncSigs[fn.Name]
		if sig.ReturnReleaseDescriptor == nil || !localAggregateResultShapeV1(sig, checked.Types) {
			continue
		}
		if !localAggregateResultHasReleaseContractV1(sig, checked.Types) {
			return fmt.Errorf("%s has a noncanonical aggregate result release contract", fn.Name)
		}
		derived, _, err := aggregateAllocationReleaseV1(sig.ReturnType, checked.Types)
		if err != nil {
			return err
		}
		descriptors = append(descriptors, derived.Pool.Descriptors...)
	}
	return mergeSemanticReleaseDescriptors(checked, descriptors)
}
