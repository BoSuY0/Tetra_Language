package semantics

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
	"tetra_language/compiler/internal/t4iface"
)

type semanticInterfaceContractSet struct {
	hasBlock           bool
	releaseABI         string
	releaseDescriptors []releasecontract.ReleaseDescriptorV1
	functions          map[string]semanticsmodel.FunctionContractV1
}

func decodeSemanticInterfaceContracts(
	world *module.World,
) (map[string]semanticInterfaceContractSet, error) {
	out := map[string]semanticInterfaceContractSet{}
	if world == nil {
		return out, nil
	}
	for _, file := range world.Files {
		if file == nil || !world.InterfaceModules[file.Module] {
			continue
		}
		report, err := t4iface.DecodeInterfaceContractBlock(file.Src)
		if err != nil {
			if errors.Is(err, t4iface.ErrContractBlockMissing) {
				return nil, fmt.Errorf(
					("%s: missing function-contract block with matching v4 " +
						"release ABI; regenerate the .t4i interface"),
					file.Path,
				)
			}
			return nil, fmt.Errorf("%s: %w", file.Path, err)
		}
		if err := t4iface.ValidateInterfaceContractBlock(report, file.Module); err != nil {
			return nil, fmt.Errorf("%s: %w", file.Path, err)
		}
		set := semanticInterfaceContractSet{
			hasBlock:   true,
			releaseABI: report.ReleaseABI,
			functions: make(
				map[string]semanticsmodel.FunctionContractV1,
				len(report.Functions),
			),
		}
		if report.ReleaseDescriptorPool != nil {
			set.releaseDescriptors = append(
				[]releasecontract.ReleaseDescriptorV1(nil),
				report.ReleaseDescriptorPool.Descriptors...,
			)
		}
		for _, fn := range report.Functions {
			set.functions[fn.Name] = fn.Contract
		}
		out[file.Module] = set
	}
	return out, nil
}

func applySemanticInterfaceContractOrLegacyPolicy(
	fn *frontend.FuncDecl,
	fullName string,
	sig FuncSig,
	set semanticInterfaceContractSet,
) (FuncSig, error) {
	var empty FuncSig
	if fn != nil && fn.Synthetic {
		return sig, nil
	}
	if set.hasBlock {
		contract, ok := set.functions[fullName]
		if !ok {
			if base, found := semanticInterfaceGenericBaseContract(
				fullName,
				set,
			); found {
				return applySemanticInterfaceGenericReleaseContract(sig, base), nil
			}
			return empty, fmt.Errorf(
				"interface function %q missing function-contract block entry",
				fullName,
			)
		}
		applied, err := semanticsmodel.ApplyFunctionContractV1ToFuncSig(
			fullName,
			sig,
			contract,
		)
		if err != nil {
			return empty, fmt.Errorf(
				"interface function %q contract: %w",
				fullName,
				err,
			)
		}
		return applied, nil
	}
	return empty, fmt.Errorf(
		"interface function %q has no matching v4 function contract",
		fullName,
	)
}

func semanticInterfaceContractExists(
	set semanticInterfaceContractSet,
	fullName string,
) bool {
	if !set.hasBlock {
		return false
	}
	_, ok := set.functions[fullName]
	return ok
}

func semanticInterfaceGenericBaseContract(
	fullName string,
	set semanticInterfaceContractSet,
) (semanticsmodel.FunctionContractV1, bool) {
	idx := strings.Index(fullName, "__T_")
	if idx <= 0 {
		return semanticsmodel.FunctionContractV1{}, false
	}
	base := fullName[:idx]
	contract, ok := set.functions[base]
	return contract, ok && contract.Generic
}

func applySemanticInterfaceGenericReleaseContract(
	sig FuncSig,
	contract semanticsmodel.FunctionContractV1,
) FuncSig {
	sig.ReleaseContractLocal = false
	sig.ReleaseLifecycleUnsupported = contract.ReleaseLifecycleUnsupported
	sig.ParamReleaseDescriptors = make(
		[]*releasecontract.ReleaseDescriptorRefV1,
		len(sig.ParamTypes),
	)
	for index := range sig.ParamReleaseDescriptors {
		if index >= len(contract.Params) {
			break
		}
		param := contract.Params[index]
		if !ownedAllocationValueTypeV1(sig.ParamTypes[index], true) ||
			param.Type != sig.ParamTypes[index] ||
			semanticNormalizeOwnership(param.Ownership) != "consume" ||
			semanticNormalizeOwnership(
				semanticStringAt(sig.ParamOwnership, index),
			) != "consume" {
			continue
		}
		ref := param.ReleaseDescriptor
		if ref != nil && ref.Kind == releasecontract.DescriptorRefConcrete {
			sig.ParamReleaseDescriptors[index] = cloneSemanticReleaseRef(ref)
		}
	}
	if ownedAllocationValueTypeV1(sig.ReturnType, true) &&
		contract.Result.Type == sig.ReturnType &&
		semanticNormalizeOwnership(contract.Result.Ownership) != "borrow" &&
		semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" {
		ref := contract.Result.ReleaseDescriptor
		if ref != nil &&
			ref.Kind == releasecontract.DescriptorRefConcrete {
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(ref)
		}
	}
	return sig
}

func relocateSemanticInterfaceContractSymbols(
	world *module.World,
	funcs map[string]FuncSig,
	contracts map[string]semanticInterfaceContractSet,
) error {
	if world == nil {
		return nil
	}
	for _, file := range world.Files {
		if file == nil || !world.InterfaceModules[file.Module] {
			continue
		}
		set := contracts[file.Module]
		if !set.hasBlock {
			continue
		}
		relocations := semanticInterfaceSyntheticRelocations(file.Module, funcs, set)
		if len(relocations) > 0 {
			for _, replacement := range relocations {
				sig := funcs[replacement]
				sig.Public = true
				funcs[replacement] = sig
			}
			for name, sig := range funcs {
				if !symbolBelongsToModule(name, file.Module) {
					continue
				}
				if relocateFuncSigCallableSymbols(&sig, relocations) {
					funcs[name] = sig
				}
			}
		}
		for _, sig := range funcs {
			markFuncSigSyntheticCallableTargetsPublic(sig, funcs, file.Module)
		}
	}
	return nil
}

func semanticInterfaceSyntheticRelocations(
	moduleName string,
	funcs map[string]FuncSig,
	set semanticInterfaceContractSet,
) map[string]string {
	out := map[string]string{}
	if len(set.functions) == 0 {
		return out
	}
	for sourceName, contract := range set.functions {
		if !semanticInterfaceSyntheticFunctionName(moduleName, sourceName) {
			continue
		}
		if _, ok := funcs[sourceName]; ok {
			continue
		}
		actualName, ok := findSemanticInterfaceSyntheticMatch(
			moduleName,
			funcs,
			set,
			sourceName,
			contract,
		)
		if ok {
			out[sourceName] = actualName
		}
	}
	return out
}

func findSemanticInterfaceSyntheticMatch(
	moduleName string,
	funcs map[string]FuncSig,
	set semanticInterfaceContractSet,
	sourceName string,
	contract semanticsmodel.FunctionContractV1,
) (string, bool) {
	matches := []string(nil)
	for name, sig := range funcs {
		if name == sourceName ||
			!semanticInterfaceSyntheticFunctionName(moduleName, name) {
			continue
		}
		if _, hasContract := set.functions[name]; hasContract {
			continue
		}
		if semanticInterfaceFuncSigMatchesContractShape(sig, contract) {
			matches = append(matches, name)
		}
	}
	sort.Strings(matches)
	if len(matches) == 0 {
		return "", false
	}
	return matches[0], true
}

func semanticInterfaceSyntheticFunctionName(moduleName, name string) bool {
	prefix := "__closure_"
	if moduleName != "" {
		prefix = moduleName + "." + prefix
	}
	return strings.HasPrefix(name, prefix)
}

func semanticInterfaceFuncSigMatchesContractShape(
	sig FuncSig,
	contract semanticsmodel.FunctionContractV1,
) bool {
	if sig.Generic != contract.Generic ||
		sig.GenericArity != contract.GenericArity ||
		sig.ReturnType != contract.Result.Type ||
		semanticNormalizeOwnership(sig.ReturnOwnership) !=
			semanticNormalizeOwnership(contract.Result.Ownership) ||
		sig.Async != contract.Async ||
		!stringSlicesEqual(
			semanticSortedEffectsCopy(sig.Effects),
			semanticSortedEffectsCopy(contract.Effects),
		) {
		return false
	}
	throwsType := ""
	if contract.Throws != nil {
		throwsType = contract.Throws.Type
	}
	if sig.ThrowsType != throwsType ||
		len(sig.ParamTypes) == 0 && len(contract.Params) > 0 ||
		len(sig.ParamTypes) > len(contract.Params) {
		return false
	}
	for i := range sig.ParamTypes {
		param := contract.Params[i]
		if semanticStringAt(sig.ParamNames, i) != param.Name ||
			sig.ParamTypes[i] != param.Type ||
			semanticNormalizeOwnership(semanticStringAt(sig.ParamOwnership, i)) !=
				semanticNormalizeOwnership(param.Ownership) {
			return false
		}
	}
	return true
}

func semanticNormalizeOwnership(ownership string) string {
	if ownership == "owned" {
		return ""
	}
	return ownership
}

func semanticSortedEffectsCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func semanticStringAt(in []string, i int) string {
	if i < 0 || i >= len(in) {
		return ""
	}
	return in[i]
}

func relocateFuncSigCallableSymbols(sig *FuncSig, relocations map[string]string) bool {
	if sig == nil {
		return false
	}
	changed := false
	if replacement := relocations[sig.ReturnFunctionSymbol]; replacement != "" {
		sig.ReturnFunctionSymbol = replacement
		changed = true
	}
	if relocateFunctionFieldInfoMap(sig.ReturnFunctionFields, relocations) {
		changed = true
	}
	if relocateFunctionFieldInfoMap(sig.ReturnEnumPayloadFunctions, relocations) {
		changed = true
	}
	if relocateFunctionFieldInfoMap(sig.ReturnEnumPayloadFields, relocations) {
		changed = true
	}
	return changed
}

func relocateFunctionFieldInfoMap(
	fields map[string]FunctionFieldInfo,
	relocations map[string]string,
) bool {
	changed := false
	for key, field := range fields {
		if replacement := relocations[field.FunctionValue]; replacement != "" {
			field.FunctionValue = replacement
			fields[key] = field
			changed = true
		}
	}
	return changed
}

func markFuncSigSyntheticCallableTargetsPublic(
	sig FuncSig,
	funcs map[string]FuncSig,
	moduleName string,
) {
	markSyntheticCallableTargetPublic(sig.ReturnFunctionSymbol, funcs, moduleName)
	markFunctionFieldMapSyntheticTargetsPublic(
		sig.ReturnFunctionFields,
		funcs,
		moduleName,
	)
	markFunctionFieldMapSyntheticTargetsPublic(
		sig.ReturnEnumPayloadFunctions,
		funcs,
		moduleName,
	)
	markFunctionFieldMapSyntheticTargetsPublic(
		sig.ReturnEnumPayloadFields,
		funcs,
		moduleName,
	)
}

func markFunctionFieldMapSyntheticTargetsPublic(
	fields map[string]FunctionFieldInfo,
	funcs map[string]FuncSig,
	moduleName string,
) {
	for _, field := range fields {
		markSyntheticCallableTargetPublic(field.FunctionValue, funcs, moduleName)
	}
}

func markSyntheticCallableTargetPublic(
	name string,
	funcs map[string]FuncSig,
	moduleName string,
) {
	if !semanticInterfaceSyntheticFunctionName(moduleName, name) {
		return
	}
	sig, ok := funcs[name]
	if !ok {
		return
	}
	sig.Public = true
	funcs[name] = sig
}

func markPublicSyntheticCallableTargets(
	world *module.World,
	funcs map[string]FuncSig,
) {
	if world == nil || len(funcs) == 0 {
		return
	}
	for iteration := 0; iteration < len(funcs); iteration++ {
		before := 0
		for _, sig := range funcs {
			if sig.Public {
				before++
			}
		}
		for _, file := range world.Files {
			if file == nil {
				continue
			}
			for _, sig := range funcs {
				if sig.Public {
					markFuncSigSyntheticCallableTargetsPublic(
						sig,
						funcs,
						file.Module,
					)
				}
			}
		}
		after := 0
		for _, sig := range funcs {
			if sig.Public {
				after++
			}
		}
		if after == before {
			return
		}
	}
}
