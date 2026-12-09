package buildreports

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/ir/callabi"

	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
)

func BuildBackendReport(target string, irProg *ir.IRProgram) BackendReport {
	report := BackendReport{
		ReportEnvelope: ReportEnvelope{
			SchemaVersion: 2,
			Kind:          "backend",
			Target:        target,
		},
		Backend: "stack",
		Mode:    "compatibility-with-proof-checked-index-loads",
	}
	if !targetSupportsMachineScalar(target) || irProg == nil {
		report.Functions = buildBackendFunctionPathReports(target, irProg, nil)
		report.Summary = summarizeBackendCoverage(report.Functions, nil)
		return report
	}
	machineReports := buildMachineBackendFunctionReports(target, irProg)
	report.Functions = buildBackendFunctionPathReports(target, irProg, machineReports)
	report.Summary = summarizeBackendCoverage(report.Functions, machineReports)
	if len(machineReports) == 0 {
		return report
	}
	report.Backend = "ssa+machine"
	report.Mode = "ssa-linear-scan"
	report.MachineFunctions = machineReports
	return report
}

func buildBackendFunctionPathReports(
	target string,
	irProg *ir.IRProgram,
	machineReports []MachineBackendFunctionReport,
) []BackendFunctionPathReport {
	if irProg == nil {
		return nil
	}
	machineByFunction := make(
		map[string]MachineBackendFunctionReport,
		len(machineReports),
	)
	for _, report := range machineReports {
		machineByFunction[report.Function] = report
	}
	rows := make([]BackendFunctionPathReport, 0, len(irProg.Funcs))
	for _, fn := range irProg.Funcs {
		if machineReport, ok := machineByFunction[fn.Name]; ok {
			row := BackendFunctionPathReport{
				Function:    fn.Name,
				BackendPath: "register",
				Category:    "register_path",
				ABI:         backendABIBoundaryForFunction(target, fn, "register"),
				Detail:      machineReport.Path,
				Reason:      "machine_ir_linear_scan",
			}
			applyBackendRuntimeFeatureEvidence(&row, fn)
			applyBackendHotness(&row)
			rows = append(rows, row)
			continue
		}
		classification := classifyBackendFallback(target, fn)
		row := BackendFunctionPathReport{
			Function:    fn.Name,
			BackendPath: "stack",
			Category:    classification.Category,
			ABI:         backendABIBoundaryForFunction(target, fn, "stack"),
			Detail:      classification.Detail,
			Reason:      classification.Reason,
		}
		applyBackendRuntimeFeatureEvidence(&row, fn)
		applyBackendHotness(&row)
		rows = append(rows, row)
	}
	return rows
}

type backendFallbackClassification struct {
	Category string
	Detail   string
	Reason   string
}

func classifyBackendFallback(
	target string,
	fn ir.IRFunc,
) backendFallbackClassification {
	if fn.ReturnSlots > 2 {
		return backendFallbackClassification{
			Category: "unsupported_aggregate_return",
			Detail:   fmt.Sprintf("return_slots=%d", fn.ReturnSlots),
			Reason:   "unsupported_aggregate_return_uses_stack_fallback",
		}
	}
	if fn.ReturnSlots == 2 {
		return backendFallbackClassification{
			Category: "unsupported_slice_string_return",
			Detail:   "return_slots=2",
			Reason:   "unsupported_slice_or_string_return_uses_stack_fallback",
		}
	}
	callABI := machineCallABIForTarget(target)
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRCall && backendCallABIUnsupported(instr, callABI) {
			return backendFallbackClassification{
				Category: "unsupported_call_abi",
				Detail: fmt.Sprintf(
					"call=%s arg_slots=%d ret_slots=%d max_arg_slots=%d max_ret_slots=%d",
					instr.Name,
					instr.ArgSlots,
					instr.RetSlots,
					callABI.MaxArgSlots,
					callABI.MaxRetSlots,
				),
				Reason: "unsupported_call_abi_uses_stack_fallback",
			}
		}
	}
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRCall && backendCallLooksRuntimeEffect(instr.Name) {
			return backendFallbackClassification{
				Category: "unsupported_effect_runtime_call",
				Detail:   fmt.Sprintf("runtime_call=%s", instr.Name),
				Reason:   "unsupported_effect_runtime_call_uses_stack_fallback",
			}
		}
		if backendIRKindIsIslandDomainPrimitive(instr.Kind) {
			return backendFallbackClassification{
				Category: "unsupported_island_domain_primitive",
				Detail:   fmt.Sprintf("ir_kind=%d", instr.Kind),
				Reason:   "unsupported_island_domain_primitive_uses_stack_fallback",
			}
		}
		if backendIRKindIsEffectRuntime(instr.Kind) {
			return backendFallbackClassification{
				Category: "unsupported_effect_runtime_call",
				Detail:   fmt.Sprintf("ir_kind=%d", instr.Kind),
				Reason:   "unsupported_effect_runtime_call_uses_stack_fallback",
			}
		}
	}
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel || instr.Kind == ir.IRJmp ||
			instr.Kind == ir.IRJmpIfZero {
			return backendFallbackClassification{
				Category: "unsupported_control_flow",
				Detail:   fmt.Sprintf("ir_kind=%d label=%d", instr.Kind, instr.Label),
				Reason:   "unsupported_control_flow_uses_stack_fallback",
			}
		}
	}
	return backendFallbackClassification{
		Category: "stack_fallback",
		Reason:   "unsupported_or_unproven_subset_uses_stack_fallback",
	}
}

func backendCallABIUnsupported(instr ir.IRInstr, callABI machine.CallABIInfo) bool {
	return instr.ArgSlots < 0 || instr.RetSlots < 0 ||
		instr.ArgSlots > callABI.MaxArgSlots ||
		instr.RetSlots > 1
}

func backendCallLooksRuntimeEffect(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.HasPrefix(lower, "__tetra_") ||
		strings.HasPrefix(lower, "runtime.") ||
		strings.HasPrefix(lower, "core.")
}

func backendIRKindIsIslandDomainPrimitive(kind ir.IRInstrKind) bool {
	switch kind {
	case ir.IRRegionEnter,
		ir.IRRegionMakeSliceU8,
		ir.IRRegionMakeSliceU16,
		ir.IRRegionMakeSliceI32,
		ir.IRRegionReset,
		ir.IRIslandNew,
		ir.IRIslandMakeSliceU8,
		ir.IRIslandMakeSliceU16,
		ir.IRIslandMakeSliceI32,
		ir.IRIslandFree,
		ir.IRIslandReset:
		return true
	default:
		return false
	}
}

func backendIRKindIsEffectRuntime(kind ir.IRInstrKind) bool {
	// Stack slice IR is already-lowered local stack storage, not a runtime effect.
	// Checked indexed stores are local memory operations; bounds reports keep tracking
	// their checks.
	switch kind {
	case ir.IRWrite,
		ir.IRStrLit,
		ir.IRLoadGlobal,
		ir.IRStoreGlobal,
		ir.IRAllocBytes,
		ir.IRMakeSliceU8,
		ir.IRMakeSliceU16,
		ir.IRMakeSliceI32,
		ir.IRRawSliceFromParts,
		ir.IRSliceWindow,
		ir.IRSlicePrefix,
		ir.IRSliceSuffix,
		ir.IRCapIO,
		ir.IRCapMem,
		ir.IRMemReadI32,
		ir.IRMemWriteI32,
		ir.IRMemReadU8,
		ir.IRMemWriteU8,
		ir.IRMemReadPtr,
		ir.IRMemWritePtr,
		ir.IRMemWriteArchPtr,
		ir.IRMemReadI32Offset,
		ir.IRMemWriteI32Offset,
		ir.IRMemReadU8Offset,
		ir.IRMemWriteU8Offset,
		ir.IRMemReadPtrOffset,
		ir.IRMemWritePtrOffset,
		ir.IRMemWriteArchPtrOffset,
		ir.IRPtrAdd,
		ir.IRMmioReadI32,
		ir.IRMmioWriteI32,
		ir.IRSymAddr,
		ir.IRCtxSwitch,
		ir.IRShadowStackToken,
		ir.IRAtomicLoadPtr,
		ir.IRAtomicStorePtr,
		ir.IRAtomicExchangePtr,
		ir.IRAtomicFetchAddPtr,
		ir.IRAtomicFetchSubPtr,
		ir.IRAtomicFetchAndPtr,
		ir.IRAtomicFetchOrPtr,
		ir.IRAtomicFetchXorPtr,
		ir.IRAtomicCompareExchangePtr,
		ir.IRAtomicFenceSeqCst,
		ir.IRAtomicFenceRelaxed,
		ir.IRAtomicFenceAcquire,
		ir.IRAtomicFenceRelease,
		ir.IRAtomicFenceAcqRel,
		ir.IRAtomicLoadI32,
		ir.IRAtomicStoreI32,
		ir.IRAtomicExchangeI32,
		ir.IRAtomicCompareExchangeI32,
		ir.IRAtomicFetchAddI32,
		ir.IRAtomicFetchSubI32,
		ir.IRAtomicFetchAndI32,
		ir.IRAtomicFetchOrI32,
		ir.IRAtomicFetchXorI32,
		ir.IRAtomicLoadI64,
		ir.IRAtomicStoreI64,
		ir.IRAtomicExchangeI64,
		ir.IRAtomicCompareExchangeI64,
		ir.IRAtomicFetchAddI64,
		ir.IRAtomicFetchSubI64,
		ir.IRAtomicFetchAndI64,
		ir.IRAtomicFetchOrI64,
		ir.IRAtomicFetchXorI64,
		ir.IRAtomicLoadI8,
		ir.IRAtomicStoreI8,
		ir.IRAtomicExchangeI8,
		ir.IRAtomicCompareExchangeI8,
		ir.IRAtomicFetchAddI8,
		ir.IRAtomicFetchSubI8,
		ir.IRAtomicFetchAndI8,
		ir.IRAtomicFetchOrI8,
		ir.IRAtomicFetchXorI8,
		ir.IRAtomicLoadI16,
		ir.IRAtomicStoreI16,
		ir.IRAtomicExchangeI16,
		ir.IRAtomicCompareExchangeI16,
		ir.IRAtomicFetchAddI16,
		ir.IRAtomicFetchSubI16,
		ir.IRAtomicFetchAndI16,
		ir.IRAtomicFetchOrI16,
		ir.IRAtomicFetchXorI16:
		return true
	default:
		return false
	}
}

func summarizeBackendCoverage(
	rows []BackendFunctionPathReport,
	machineReports []MachineBackendFunctionReport,
) BackendCoverageSummary {
	summary := BackendCoverageSummary{
		FunctionCount:                len(rows),
		Categories:                   map[string]int{},
		HotnessSource:                "benchmark-corpus-static-map",
		RuntimeFeatureEvidenceClass:  backendRuntimeFeatureEvidenceClass,
		RuntimeFeatureEvidenceMethod: backendRuntimeFeatureEvidenceMethod,
	}
	runtimeFeatures := newBackendRuntimeFeatureSet()
	machineByFunction := make(
		map[string]MachineBackendFunctionReport,
		len(machineReports),
	)
	for _, report := range machineReports {
		machineByFunction[report.Function] = report
		if report.Validation.StackChurnOps == 0 &&
			report.Validation.MachineVerifier == "pass" &&
			report.Validation.AllocationVerifier == "pass" {
			summary.MachineRegisterNoStackChurn++
			continue
		}
		if report.Validation.StackChurnOps > 0 {
			summary.MachineRegisterWithStackChurn++
		}
	}
	for _, row := range rows {
		if row.BackendPath == "register" {
			summary.RegisterPath++
		}
		if row.BackendPath == "stack" {
			summary.StackFallback++
		}
		if row.Category != "" {
			summary.Categories[row.Category]++
		}
		runtimeFeatures.addRequired(row.RuntimeFeaturesRequired...)
		runtimeFeatures.addLinked(row.RuntimeFeaturesLinked...)
		runtimeFeatures.addInitialized(row.RuntimeFeaturesInitialized...)
		runtimeFeatures.addBlockers(row.RuntimeLazyInitBlockers...)
	}
	summary.OrdinaryCorpus = summarizeBackendOrdinaryCorpus(rows, machineByFunction)
	summary.ABIBoundaries = summarizeBackendABIBoundaries(rows)
	summary.RuntimeFeaturesRequired = runtimeFeatures.requiredSlice()
	summary.RuntimeFeaturesLinked = runtimeFeatures.linkedSlice()
	summary.RuntimeFeaturesInitialized = runtimeFeatures.initializedSlice()
	summary.RuntimeLazyInitBlockers = runtimeFeatures.blockerSlice()
	return summary
}

const (
	backendRuntimeFeatureEvidenceClass  = "lowered_ir_static_plan"
	backendRuntimeFeatureEvidenceMethod = "backend_report_lowered_ir_scan_v1"
)

type backendRuntimeFeatureSet struct {
	required    map[string]struct{}
	linked      map[string]struct{}
	initialized map[string]struct{}
	blockers    map[string]struct{}
}

func newBackendRuntimeFeatureSet() backendRuntimeFeatureSet {
	return backendRuntimeFeatureSet{
		required:    map[string]struct{}{},
		linked:      map[string]struct{}{},
		initialized: map[string]struct{}{},
		blockers:    map[string]struct{}{},
	}
}

func applyBackendRuntimeFeatureEvidence(row *BackendFunctionPathReport, fn ir.IRFunc) {
	features := collectBackendRuntimeFeatures(fn)
	row.RuntimeFeaturesRequired = features.requiredSlice()
	row.RuntimeFeaturesLinked = features.linkedSlice()
	row.RuntimeFeaturesInitialized = features.initializedSlice()
	row.RuntimeLazyInitBlockers = features.blockerSlice()
	row.RuntimeFeatureEvidenceClass = backendRuntimeFeatureEvidenceClass
	row.RuntimeFeatureEvidenceMethod = backendRuntimeFeatureEvidenceMethod
}

func collectBackendRuntimeFeatures(fn ir.IRFunc) backendRuntimeFeatureSet {
	features := newBackendRuntimeFeatureSet()
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRCall {
			features.addCall(instr.Name)
			continue
		}
		for _, feature := range backendRuntimeFeaturesForIRKind(instr.Kind) {
			features.addKnown(feature)
		}
	}
	return features
}

func (s backendRuntimeFeatureSet) addKnown(feature string) {
	if feature == "" {
		return
	}
	s.required[feature] = struct{}{}
	s.linked[feature] = struct{}{}
	s.initialized[feature] = struct{}{}
}

func (s backendRuntimeFeatureSet) addRequired(features ...string) {
	for _, feature := range features {
		if feature != "" {
			s.required[feature] = struct{}{}
		}
	}
}

func (s backendRuntimeFeatureSet) addLinked(features ...string) {
	for _, feature := range features {
		if feature != "" {
			s.linked[feature] = struct{}{}
		}
	}
}

func (s backendRuntimeFeatureSet) addInitialized(features ...string) {
	for _, feature := range features {
		if feature != "" {
			s.initialized[feature] = struct{}{}
		}
	}
}

func (s backendRuntimeFeatureSet) addBlockers(blockers ...string) {
	for _, blocker := range blockers {
		if blocker != "" {
			s.blockers[blocker] = struct{}{}
		}
	}
}

func (s backendRuntimeFeatureSet) addUnknownRuntimeCall(name string) {
	s.required["unknown_runtime"] = struct{}{}
	s.blockers["unknown_runtime_call:"+name] = struct{}{}
}

func (s backendRuntimeFeatureSet) addCall(name string) {
	feature, ok := backendRuntimeFeatureForCall(name)
	if ok {
		s.addKnown(feature)
		return
	}
	if backendCallLooksRuntimeEffect(name) {
		s.addUnknownRuntimeCall(strings.TrimSpace(name))
	}
}

func (s backendRuntimeFeatureSet) requiredSlice() []string {
	return sortedBackendRuntimeSet(s.required)
}

func (s backendRuntimeFeatureSet) linkedSlice() []string {
	return sortedBackendRuntimeSet(s.linked)
}

func (s backendRuntimeFeatureSet) initializedSlice() []string {
	return sortedBackendRuntimeSet(s.initialized)
}

func (s backendRuntimeFeatureSet) blockerSlice() []string {
	return sortedBackendRuntimeSet(s.blockers)
}

func sortedBackendRuntimeSet(values map[string]struct{}) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func backendRuntimeFeaturesForIRKind(kind ir.IRInstrKind) []string {
	switch kind {
	case ir.IRAllocBytes, ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32:
		return []string{"heap_runtime"}
	case ir.IRRegionEnter,
		ir.IRRegionMakeSliceU8,
		ir.IRRegionMakeSliceU16,
		ir.IRRegionMakeSliceI32,
		ir.IRRegionReset:
		return []string{"region_allocator"}
	case ir.IRIslandNew,
		ir.IRIslandMakeSliceU8,
		ir.IRIslandMakeSliceU16,
		ir.IRIslandMakeSliceI32,
		ir.IRIslandFree,
		ir.IRIslandReset:
		return []string{"island_allocator"}
	case ir.IRWrite, ir.IRCapIO:
		return []string{"io_runtime"}
	case ir.IRCapMem,
		ir.IRMemReadI32,
		ir.IRMemWriteI32,
		ir.IRMemReadU8,
		ir.IRMemWriteU8,
		ir.IRMemReadPtr,
		ir.IRMemWritePtr,
		ir.IRMemWriteArchPtr,
		ir.IRMemReadI32Offset,
		ir.IRMemWriteI32Offset,
		ir.IRMemReadU8Offset,
		ir.IRMemWriteU8Offset,
		ir.IRMemReadPtrOffset,
		ir.IRMemWritePtrOffset,
		ir.IRMemWriteArchPtrOffset,
		ir.IRPtrAdd,
		ir.IRMmioReadI32,
		ir.IRMmioWriteI32,
		ir.IRSymAddr,
		ir.IRCtxSwitch,
		ir.IRShadowStackToken,
		ir.IRAtomicLoadPtr,
		ir.IRAtomicStorePtr,
		ir.IRAtomicExchangePtr,
		ir.IRAtomicFetchAddPtr,
		ir.IRAtomicFetchSubPtr,
		ir.IRAtomicFetchAndPtr,
		ir.IRAtomicFetchOrPtr,
		ir.IRAtomicFetchXorPtr,
		ir.IRAtomicCompareExchangePtr,
		ir.IRAtomicFenceSeqCst,
		ir.IRAtomicFenceRelaxed,
		ir.IRAtomicFenceAcquire,
		ir.IRAtomicFenceRelease,
		ir.IRAtomicFenceAcqRel,
		ir.IRAtomicLoadI32,
		ir.IRAtomicStoreI32,
		ir.IRAtomicExchangeI32,
		ir.IRAtomicCompareExchangeI32,
		ir.IRAtomicFetchAddI32,
		ir.IRAtomicFetchSubI32,
		ir.IRAtomicFetchAndI32,
		ir.IRAtomicFetchOrI32,
		ir.IRAtomicFetchXorI32,
		ir.IRAtomicLoadI64,
		ir.IRAtomicStoreI64,
		ir.IRAtomicExchangeI64,
		ir.IRAtomicCompareExchangeI64,
		ir.IRAtomicFetchAddI64,
		ir.IRAtomicFetchSubI64,
		ir.IRAtomicFetchAndI64,
		ir.IRAtomicFetchOrI64,
		ir.IRAtomicFetchXorI64,
		ir.IRAtomicLoadI8,
		ir.IRAtomicStoreI8,
		ir.IRAtomicExchangeI8,
		ir.IRAtomicCompareExchangeI8,
		ir.IRAtomicFetchAddI8,
		ir.IRAtomicFetchSubI8,
		ir.IRAtomicFetchAndI8,
		ir.IRAtomicFetchOrI8,
		ir.IRAtomicFetchXorI8,
		ir.IRAtomicLoadI16,
		ir.IRAtomicStoreI16,
		ir.IRAtomicExchangeI16,
		ir.IRAtomicCompareExchangeI16,
		ir.IRAtomicFetchAddI16,
		ir.IRAtomicFetchSubI16,
		ir.IRAtomicFetchAndI16,
		ir.IRAtomicFetchOrI16,
		ir.IRAtomicFetchXorI16:
		return []string{"memory_capability_runtime"}
	default:
		return nil
	}
}

func backendRuntimeFeatureForCall(name string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case lower == "":
		return "", false
	case strings.HasPrefix(lower, "__tetra_actor_state"):
		return "actor_state_runtime", true
	case strings.Contains(lower, "actor_node") || strings.Contains(lower, "spawn_remote"):
		return "distributed_actor_runtime", true
	case strings.HasPrefix(lower, "__tetra_actor"):
		return "actor_runtime", true
	case strings.HasPrefix(lower, "__tetra_task_group"):
		return "task_group_runtime", true
	case strings.HasPrefix(
		lower,
		"__tetra_task_typed",
	) || strings.Contains(
		lower,
		"__tetra_task_join_typed_",
	) || strings.Contains(
		lower,
		"typed_task",
	):
		return "typed_task_runtime", true
	case strings.HasPrefix(lower, "__tetra_task"):
		return "task_runtime", true
	case strings.HasPrefix(
		lower,
		"__tetra_time",
	) || strings.Contains(
		lower,
		"timer",
	) || strings.Contains(
		lower,
		"sleep",
	) || strings.Contains(
		lower,
		"deadline",
	):
		return "time_runtime", true
	case strings.HasPrefix(lower, "__tetra_fs"):
		return "filesystem_runtime", true
	case strings.HasPrefix(lower, "__tetra_net"):
		return "net_runtime", true
	case strings.HasPrefix(lower, "__tetra_surface"):
		return "surface_runtime", true
	case strings.HasPrefix(lower, "__tetra_heap") || strings.Contains(lower, "alloc"):
		return "heap_runtime", true
	case strings.HasPrefix(lower, "core.task_"):
		return "task_runtime", true
	case strings.HasPrefix(lower, "core.actor_") || lower == "core.spawn" || lower == "core.send":
		return "actor_runtime", true
	case strings.HasPrefix(lower, "core.net_"):
		return "net_runtime", true
	case strings.HasPrefix(lower, "core.fs_"):
		return "filesystem_runtime", true
	case strings.HasPrefix(lower, "core.time_"):
		return "time_runtime", true
	case strings.HasPrefix(lower, "core.surface_"):
		return "surface_runtime", true
	case strings.Contains(lower, "alloc"):
		return "heap_runtime", true
	default:
		return "", false
	}
}

func summarizeBackendOrdinaryCorpus(
	rows []BackendFunctionPathReport,
	machineByFunction map[string]MachineBackendFunctionReport,
) BackendOrdinaryCorpusSummary {
	summary := BackendOrdinaryCorpusSummary{
		StackFallbackReasons: map[string]int{},
		EvidenceSource:       "benchmark-corpus-static-map/non-runtime-hotness",
	}
	for _, row := range rows {
		if !backendRowInOrdinaryCorpus(row) {
			continue
		}
		summary.FunctionCount++
		switch row.BackendPath {
		case "register":
			summary.RegisterPath++
			machineReport := machineByFunction[row.Function]
			if machineReport.Validation.StackChurnOps == 0 &&
				machineReport.Validation.MachineVerifier == "pass" &&
				machineReport.Validation.AllocationVerifier == "pass" {
				summary.RegisterNoStackChurn++
			} else {
				summary.RegisterWithStackChurn++
			}
		case "stack":
			summary.StackFallback++
			if row.Category != "" {
				summary.StackFallbackReasons[row.Category]++
			}
		}
	}
	summary.RegisterNoStackChurnMajority = summary.FunctionCount > 0 &&
		summary.RegisterNoStackChurn*2 > summary.FunctionCount
	return summary
}

func backendRowInOrdinaryCorpus(row BackendFunctionPathReport) bool {
	if row.HotnessRank <= 0 {
		return false
	}
	if backendHotnessSourceIsRuntimeHeavy(row.HotnessSource) {
		return false
	}
	return row.Category != "unsupported_effect_runtime_call"
}

func backendHotnessSourceIsRuntimeHeavy(source string) bool {
	lower := strings.ToLower(source)
	return strings.Contains(lower, "compiler/runtime/webrt/") ||
		strings.Contains(lower, "runtime")
}

func summarizeBackendABIBoundaries(
	rows []BackendFunctionPathReport,
) BackendABIBoundarySummary {
	summary := BackendABIBoundarySummary{
		ValueClasses: map[string]int{},
	}
	for _, row := range rows {
		switch row.ABI.MultiSlotReturnPolicy {
		case "single_slot_register_return":
			summary.SingleSlotRegisterReturn++
		case "single_slot_stack_fallback":
			summary.SingleSlotStackFallback++
		case "unsupported_multi_slot_return_stack_fallback":
			summary.MultiSlotReturnStackFallback++
		case "unsupported_call_multi_slot_return_stack_fallback":
			summary.CallMultiSlotReturnStackFallback++
		}
		if row.ABI.ValueClass != "" {
			summary.ValueClasses[row.ABI.ValueClass]++
		}
	}
	return summary
}

type backendHotness struct {
	Rank   int
	Source string
}

func applyBackendHotness(row *BackendFunctionPathReport) {
	hotness := backendHotnessForFunction(row.Function)
	row.HotnessRank = hotness.Rank
	row.HotnessSource = hotness.Source
}

func backendHotnessForFunction(name string) backendHotness {
	normalized := normalizeBackendHotnessName(name)
	if hotness, ok := backendBenchmarkHotnessByFunction[normalized]; ok {
		return hotness
	}
	return backendHotness{Rank: 0, Source: "not_in_benchmark_corpus"}
}

func normalizeBackendHotnessName(name string) string {
	out := strings.ToLower(strings.TrimSpace(name))
	out = strings.ReplaceAll(out, "-", "_")
	out = strings.ReplaceAll(out, ".", "_")
	out = strings.ReplaceAll(out, ":", "_")
	return out
}

var backendBenchmarkHotnessByFunction = map[string]backendHotness{
	"response_cost": {
		Rank:   1,
		Source: "examples/cli/benchmarks/systems/techempower_plaintext_kernel.tetra",
	},
	"jsonmessagehandler": {
		Rank:   2,
		Source: "compiler/runtime/webrt/techempower.go:/json",
	},
	"dbhandler": {
		Rank:   3,
		Source: "compiler/runtime/webrt/techempower.go:/db",
	},
	"querieshandler": {
		Rank:   4,
		Source: "compiler/runtime/webrt/techempower.go:/queries",
	},
	"updateshandler": {
		Rank:   5,
		Source: "compiler/runtime/webrt/techempower.go:/updates",
	},
	"fortuneshandler": {
		Rank:   6,
		Source: "compiler/runtime/webrt/techempower.go:/fortunes",
	},
	"queryworld": {
		Rank:   7,
		Source: "compiler/runtime/webrt/techempower.go:queryWorld",
	},
	"updateworld": {
		Rank:   8,
		Source: "compiler/runtime/webrt/techempower.go:updateWorld",
	},
	"fetchworld": {
		Rank:   9,
		Source: "compiler/runtime/webrt/techempower.go:fetchWorld",
	},
	"fetchfortunes": {
		Rank:   10,
		Source: "compiler/runtime/webrt/techempower.go:fetchFortunes",
	},
	"flip_count": {
		Rank:   20,
		Source: "examples/cli/benchmarks/classic/clbg_fannkuch_redux.tetra",
	},
	"escape_iters": {
		Rank:   21,
		Source: "examples/cli/benchmarks/classic/clbg_integer_mandelbrot.tetra",
	},
	"mix": {
		Rank:   22,
		Source: "examples/cli/benchmarks/classic/energy_languages_checksum.tetra",
	},
	"transform": {
		Rank:   23,
		Source: "examples/cli/benchmarks/systems/spec_cpu_branch_mix.tetra",
	},
	"safe_pair": {Rank: 24, Source: "examples/cli/benchmarks/parallel/plb2_nqueen.tetra"},
	"safe_6":    {Rank: 25, Source: "examples/cli/benchmarks/parallel/plb2_nqueen.tetra"},
	"abs_i32":   {Rank: 26, Source: "examples/cli/benchmarks/parallel/plb2_nqueen.tetra"},
	"cell": {
		Rank:   27,
		Source: "examples/cli/benchmarks/parallel/plb2_sudoku_checksum.tetra",
	},
	"branch": {
		Rank:   28,
		Source: "examples/cli/benchmarks/classic/rustc_perf_frontend_mix.tetra",
	},
	"apply": {
		Rank:   29,
		Source: "examples/cli/benchmarks/classic/awfy_closure_dispatch.tetra",
	},
	"f0": {
		Rank:   30,
		Source: "examples/cli/benchmarks/classic/pyperformance_call_mix.tetra",
	},
	"f1": {
		Rank:   31,
		Source: "examples/cli/benchmarks/classic/pyperformance_call_mix.tetra",
	},
	"f2": {
		Rank:   32,
		Source: "examples/cli/benchmarks/classic/pyperformance_call_mix.tetra",
	},
	"score": {
		Rank:   33,
		Source: "examples/cli/benchmarks/jvm/jvm_dacapo_object_kernel.tetra",
	},
}

func backendABIBoundaryForFunction(
	target string,
	fn ir.IRFunc,
	backendPath string,
) BackendABIBoundaryReport {
	if backendPath == "register" {
		maxSlots := callabi.LinuxX64RegisterReturnSlotLimitV2
		policy, valueClass := "register_return", "scalar_or_tuple"
		if fn.ReturnSlots > maxSlots {
			policy, valueClass = "caller_return_buffer", "aggregate"
		}
		return BackendABIBoundaryReport{
			ReturnSlots: fn.ReturnSlots, MaxRegisterReturnSlots: maxSlots,
			MultiSlotReturnPolicy: policy, ValueClass: valueClass, BoundaryStatus: "private_slot_abi",
		}
	}
	maxRegisterReturns := machineCallABIForTarget(target).MaxRetSlots
	hasMultiSlotCall := hasMultiSlotCallReturn(fn, maxRegisterReturns)
	policy := "single_slot_stack_fallback"
	switch {
	case hasMultiSlotCall:
		policy = "unsupported_call_multi_slot_return_stack_fallback"
	case fn.ReturnSlots > 1:
		policy = "unsupported_multi_slot_return_stack_fallback"
	case backendPath == "register":
		policy = "single_slot_register_return"
	}
	return BackendABIBoundaryReport{
		ReturnSlots:            fn.ReturnSlots,
		MaxRegisterReturnSlots: maxRegisterReturns,
		MultiSlotReturnPolicy:  policy,
		ValueClass: backendABIValueClass(
			fn.ReturnSlots,
			maxRegisterReturns,
			hasMultiSlotCall,
		),
		BoundaryStatus: backendABIBoundaryStatus(policy),
	}
}

func backendABIValueClass(
	returnSlots int,
	maxRegisterReturns int,
	hasMultiSlotCall bool,
) string {
	switch {
	case hasMultiSlotCall:
		return "callee_multi_slot_return_unverified"
	case returnSlots == 0:
		return "void_or_no_return"
	case returnSlots == 2:
		return "unverified_header_or_pair"
	case returnSlots <= maxRegisterReturns:
		return "single_register_slot"
	default:
		return "unverified_aggregate"
	}
}

func backendABIBoundaryStatus(policy string) string {
	switch policy {
	case "single_slot_register_return":
		return "register_return_verified"
	case "unsupported_multi_slot_return_stack_fallback",
		"unsupported_call_multi_slot_return_stack_fallback":
		return "stack_fallback_until_multi_slot_abi_verified"
	default:
		return "stack_fallback_for_unpromoted_single_slot"
	}
}

func hasMultiSlotCallReturn(fn ir.IRFunc, maxRegisterReturns int) bool {
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRCall && instr.RetSlots > 1 {
			return true
		}
	}
	return false
}

func BuildMachineBackendFunctionReport(
	fn machine.Function,
	path string,
	callerSaved []machine.PhysReg,
	ssaVerified bool,
) (MachineBackendFunctionReport, bool) {
	live, err := machine.AnalyzeLiveness(fn)
	if err != nil {
		return MachineBackendFunctionReport{}, false
	}
	intervals, err := machine.BuildIntervals(fn)
	if err != nil {
		return MachineBackendFunctionReport{}, false
	}
	alloc, err := machine.LinearScan(intervals, callerSaved)
	if err != nil {
		return MachineBackendFunctionReport{}, false
	}
	spillSlots := len(alloc.Spills)
	if alloc.Assignments == nil {
		alloc.Assignments = map[machine.VReg]machine.PhysReg{}
	}
	if alloc.Spills == nil {
		alloc.Spills = map[machine.VReg]int{}
	}
	if err := machine.VerifyAllocation(fn, alloc, callerSaved, spillSlots); err != nil {
		return MachineBackendFunctionReport{}, false
	}
	validation := MachineValidationReport{
		MachineVerifier:    "pass",
		AllocationVerifier: "pass",
		SpillReload:        machineSpillReloadValidationStatus(fn, spillSlots),
		CallClobbers:       machineCallClobberValidationStatus(fn),
		StackChurnOps:      machineStackChurnOps(fn),
	}
	return MachineBackendFunctionReport{
		Function:             fn.Name,
		Path:                 path,
		SSAPath:              "value-ssa-v1",
		SSAVerified:          ssaVerified,
		InstructionSelection: machineInstructionSelection(fn),
		Validation:           validation,
		Dump:                 machine.FormatFunction(fn),
		Liveness:             live,
		Intervals:            intervals,
		Allocation: MachineAllocationReport{
			Assignments: alloc.Assignments,
			Spills:      alloc.Spills,
		},
		SpillSlots: spillSlots,
	}, true
}

func machineInstructionSelection(fn machine.Function) []string {
	seen := map[string]bool{}
	for _, block := range fn.Blocks {
		for _, instr := range block.Instrs {
			if instr.Op != "" {
				seen[string(instr.Op)] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for op := range seen {
		out = append(out, op)
	}
	sort.Strings(out)
	return out
}

func machineSpillReloadValidationStatus(fn machine.Function, spillSlots int) string {
	hasSpillReloadOps := false
	for _, block := range fn.Blocks {
		for _, instr := range block.Instrs {
			if instr.Op == machine.OpSpill || instr.Op == machine.OpReload {
				hasSpillReloadOps = true
			}
		}
	}
	switch {
	case hasSpillReloadOps:
		return "validated_spill_reload_ops"
	case spillSlots > 0:
		return "validated_spills_reported"
	default:
		return "validated_no_spills"
	}
}

func machineCallClobberValidationStatus(fn machine.Function) string {
	hasCall := false
	for _, block := range fn.Blocks {
		for _, instr := range block.Instrs {
			if instr.Op != machine.OpCall {
				continue
			}
			hasCall = true
			if instr.ABI == "" || len(instr.Clobbers) == 0 {
				return "missing_call_clobber_metadata"
			}
		}
	}
	if !hasCall {
		return "not_applicable"
	}
	return "validated"
}

func machineStackChurnOps(fn machine.Function) int {
	count := 0
	for _, block := range fn.Blocks {
		for _, instr := range block.Instrs {
			if instr.Op == machine.OpPush || instr.Op == machine.OpPop {
				count++
			}
		}
	}
	return count
}

func machineFunctionHasOp(fn machine.Function, op machine.Opcode) bool {
	for _, block := range fn.Blocks {
		for _, instr := range block.Instrs {
			if instr.Op == op {
				return true
			}
		}
	}
	return false
}

func machineCallABIForTarget(target string) machine.CallABIInfo {
	if target == "windows-x64" {
		return machine.Win64CallABIInfo()
	}
	return machine.SysVCallABIInfo()
}

func machineCallerSavedForTarget(target string) []machine.PhysReg {
	if target == "windows-x64" {
		return machine.Win64CallerSaved()
	}
	return machine.LinuxX64CallerSaved()
}

func targetSupportsMachineScalar(target string) bool {
	switch target {
	case "linux-x64", "linux-x32", "macos-x64", "windows-x64", "x86_64-freestanding":
		return true
	default:
		return false
	}
}
