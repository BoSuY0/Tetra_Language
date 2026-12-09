package model

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
)

func validateResourceSummary(
	name string,
	summary ReturnResourceSummary,
	paramCount int,
) error {
	for path, provenances := range summary {
		if err := validateSummaryPath(name, path); err != nil {
			return err
		}
		seen := map[ResourceProvenance]struct{}{}
		for _, provenance := range provenances {
			if provenance.ParamIndex < 0 || provenance.ParamIndex >= paramCount {
				return fmt.Errorf(
					"%s[%q] has invalid parameter index %d",
					name,
					path,
					provenance.ParamIndex,
				)
			}
			if err := validateSummaryPath(name, provenance.ParamPath); err != nil {
				return err
			}
			if _, ok := seen[provenance]; ok {
				return fmt.Errorf(
					"%s[%q] contains duplicate provenance %#v",
					name,
					path,
					provenance,
				)
			}
			seen[provenance] = struct{}{}
		}
	}
	return nil
}

func validateInoutSliceOwnerSummary(
	name string,
	summaries map[int]ReturnResourceSummary,
	ownership []string,
	paramCount int,
) error {
	for destination, summary := range summaries {
		if destination < 0 || destination >= paramCount {
			return fmt.Errorf("%s has invalid destination parameter %d", name, destination)
		}
		if destination >= len(ownership) || ownership[destination] != "inout" {
			return fmt.Errorf("%s destination parameter %d is not inout", name, destination)
		}
		for path, provenances := range summary {
			if err := validateSummaryPath(name, path); err != nil {
				return err
			}
			seen := map[ResourceProvenance]struct{}{}
			for _, provenance := range provenances {
				if provenance.ParamIndex != SummaryParamNone &&
					provenance.ParamIndex != SummaryParamUnknown &&
					(provenance.ParamIndex < 0 || provenance.ParamIndex >= paramCount) {
					return fmt.Errorf(
						"%s[%d][%q] has invalid source parameter %d",
						name,
						destination,
						path,
						provenance.ParamIndex,
					)
				}
				if provenance.ParamIndex < 0 && provenance.ParamPath != "" {
					return fmt.Errorf(
						"%s[%d][%q] marker source cannot have path %q",
						name,
						destination,
						path,
						provenance.ParamPath,
					)
				}
				if err := validateSummaryPath(name, provenance.ParamPath); err != nil {
					return err
				}
				if _, duplicate := seen[provenance]; duplicate {
					return fmt.Errorf(
						"%s[%d][%q] contains duplicate provenance %#v",
						name,
						destination,
						path,
						provenance,
					)
				}
				seen[provenance] = struct{}{}
			}
		}
	}
	return nil
}

func validateSummaryPath(name, path string) error {
	if path == "" {
		return nil
	}
	if strings.HasPrefix(path, ".") ||
		strings.HasSuffix(path, ".") ||
		strings.Contains(path, "..") ||
		strings.Contains(path, " ") {
		return fmt.Errorf("%s has non-canonical path %q", name, path)
	}
	return nil
}

func validateCallableType(name string, callable CallableTypeContractV1) error {
	paramCount := len(callable.ParamTypes)
	if len(callable.ParamOwnership) != 0 && len(callable.ParamOwnership) != paramCount {
		return fmt.Errorf(
			"%s ParamOwnership length = %d, want 0 or %d",
			name,
			len(callable.ParamOwnership),
			paramCount,
		)
	}
	for i, ownership := range callable.ParamOwnership {
		if err := validateOwnership(name+".ParamOwnership", i, ownership); err != nil {
			return err
		}
	}
	if err := validateOwnershipValue(name+".ReturnOwnership", callable.ReturnOwnership); err != nil {
		return err
	}
	if err := validateEffects(name+".Effects", callable.Effects); err != nil {
		return err
	}
	return nil
}

func validateCallableEscape(name string, kind CallableEscapeKind, handle bool) error {
	if kind == "" && !handle {
		return nil
	}
	switch kind {
	case CallableEscapeLocalSnapshot,
		CallableEscapeHeap,
		CallableEscapeGlobal,
		CallableEscapeThread:
		return nil
	default:
		return fmt.Errorf("%s has unsupported callable escape kind %q", name, kind)
	}
}

func validateFunctionFieldMap(name string, fields map[string]FunctionFieldInfo) error {
	for key, field := range fields {
		if key == "" || strings.Contains(key, "..") || strings.Contains(key, " ") {
			return fmt.Errorf("%s has non-canonical key %q", name, key)
		}
		callable := CallableTypeContractV1{
			ParamTypes:      field.FunctionParamTypes,
			ParamOwnership:  field.FunctionParamOwnership,
			ReturnType:      field.FunctionReturnType,
			ReturnOwnership: field.FunctionReturnOwnership,
			ThrowsType:      field.FunctionThrowsType,
			Effects:         field.FunctionEffects,
		}
		if err := validateCallableType(name+"["+key+"]", callable); err != nil {
			return err
		}
		if field.FunctionHandleValue {
			if err := validateCallableEscape(name+"["+key+"]", field.FunctionEscapeKind, true); err != nil {
				return err
			}
		} else if field.FunctionEscapeKind != "" {
			if err := validateCallableEscape(name+"["+key+"]", field.FunctionEscapeKind, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func paramFunctionTypeAt(sig FuncSig, i int) bool {
	return boolAt(sig.ParamFunctionTypes, i)
}

func boolAt(in []bool, i int) bool {
	if i < 0 || i >= len(in) {
		return false
	}
	return in[i]
}

func stringAt(in []string, i int) string {
	if i < 0 || i >= len(in) {
		return ""
	}
	return in[i]
}

func stringSliceAt(in [][]string, i int) []string {
	if i < 0 || i >= len(in) {
		return nil
	}
	return in[i]
}

func captureTypeName(ref frontend.TypeRef) string {
	if ref.Name != "" {
		return ref.Name
	}
	if ref.Kind == frontend.TypeRefFunction {
		return "fn"
	}
	return ""
}

func cloneStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return append([]string(nil), in...)
}

func cloneBools(in []bool) []bool {
	if len(in) == 0 {
		return nil
	}
	return append([]bool(nil), in...)
}

func cloneStringSlices(in [][]string) [][]string {
	if len(in) == 0 {
		return nil
	}
	out := make([][]string, len(in))
	for i := range in {
		out[i] = cloneStrings(in[i])
	}
	return out
}

func cloneClosureCaptures(in []frontend.ClosureCapture) []frontend.ClosureCapture {
	if len(in) == 0 {
		return nil
	}
	return append([]frontend.ClosureCapture(nil), in...)
}

func cloneFunctionFieldMap(
	in map[string]FunctionFieldInfo,
) map[string]FunctionFieldInfo {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]FunctionFieldInfo, len(in))
	for key, info := range in {
		out[key] = cloneFunctionFieldInfo(info)
	}
	return out
}

func cloneFunctionFieldInfo(info FunctionFieldInfo) FunctionFieldInfo {
	out := info
	out.FunctionCaptures = cloneClosureCaptures(info.FunctionCaptures)
	out.FunctionEscapeCaptures = cloneClosureCaptures(info.FunctionEscapeCaptures)
	out.FunctionParamTypes = cloneStrings(info.FunctionParamTypes)
	out.FunctionParamOwnership = cloneStrings(info.FunctionParamOwnership)
	out.FunctionEffects = cloneStrings(info.FunctionEffects)
	out.CallableContract = cloneCallableValueContractPtr(info.CallableContract)
	return out
}

func cloneCallableValueContractPtr(
	in *CallableValueContractV1,
) *CallableValueContractV1 {
	if in == nil {
		return nil
	}
	out := *in
	out.ParamTypes = cloneStrings(in.ParamTypes)
	out.ParamOwnership = cloneStrings(in.ParamOwnership)
	out.Effects = cloneStrings(in.Effects)
	out.Captures = cloneClosureCaptureContracts(in.Captures)
	out.EscapeCaptures = cloneClosureCaptureContracts(in.EscapeCaptures)
	out.Fields = cloneFunctionFieldContractMap(in.Fields)
	out.EnumPayloadFunctions = cloneFunctionFieldContractMap(in.EnumPayloadFunctions)
	out.EnumPayloadFields = cloneFunctionFieldContractMap(in.EnumPayloadFields)
	return &out
}

func cloneClosureCaptureContracts(
	in []ClosureCaptureContractV1,
) []ClosureCaptureContractV1 {
	if len(in) == 0 {
		return nil
	}
	return append([]ClosureCaptureContractV1(nil), in...)
}

func cloneFunctionFieldContractMap(
	in map[string]FunctionFieldContractV1,
) map[string]FunctionFieldContractV1 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]FunctionFieldContractV1, len(in))
	for key, value := range in {
		clone := value
		clone.ParamTypes = cloneStrings(value.ParamTypes)
		clone.ParamOwnership = cloneStrings(value.ParamOwnership)
		clone.Effects = cloneStrings(value.Effects)
		clone.Captures = cloneClosureCaptureContracts(value.Captures)
		clone.EscapeCaptures = cloneClosureCaptureContracts(value.EscapeCaptures)
		out[key] = clone
	}
	return out
}

func cloneRegionSummary(in ReturnRegionSummary) ReturnRegionSummary {
	if len(in) == 0 {
		return nil
	}
	out := make(ReturnRegionSummary, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func cloneResourceSummary(in ReturnResourceSummary) ReturnResourceSummary {
	if len(in) == 0 {
		return nil
	}
	out := make(ReturnResourceSummary, len(in))
	for key, provenances := range in {
		out[key] = append([]ResourceProvenance(nil), provenances...)
	}
	return out
}

func cloneInoutSliceOwnerSummary(
	in map[int]ReturnResourceSummary,
) map[int]ReturnResourceSummary {
	if len(in) == 0 {
		return nil
	}
	out := make(map[int]ReturnResourceSummary, len(in))
	for destination, summary := range in {
		out[destination] = cloneSortedResourceSummary(summary)
	}
	return out
}

func sortedIntMap(in map[string]int) map[string]int {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]int, len(in))
	keys := make([]string, 0, len(in))
	for key := range in {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		out[key] = in[key]
	}
	return out
}

func cloneSortedResourceSummary(
	in ReturnResourceSummary,
) map[string][]ResourceProvenance {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]ResourceProvenance, len(in))
	keys := make([]string, 0, len(in))
	for key := range in {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		provenances := append([]ResourceProvenance(nil), in[key]...)
		sort.Slice(provenances, func(i, j int) bool {
			if provenances[i].ParamIndex != provenances[j].ParamIndex {
				return provenances[i].ParamIndex < provenances[j].ParamIndex
			}
			return provenances[i].ParamPath < provenances[j].ParamPath
		})
		out[key] = provenances
	}
	return out
}

var canonicalContractEffects = map[string]struct{}{
	"actors":      {},
	"alloc":       {},
	"budget":      {},
	"capability":  {},
	"capsule.io":  {},
	"capsule.mem": {},
	"control":     {},
	"io":          {},
	"islands":     {},
	"link":        {},
	"mem":         {},
	"mmio":        {},
	"privacy":     {},
	"runtime":     {},
	"surface":     {},
	"tasks":       {},
}
