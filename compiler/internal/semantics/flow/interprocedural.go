package flow

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/semantics/model"
)

const MaxInterproceduralSCCIterations = 64

type InterproceduralBodyKind string

const (
	InterproceduralBodySource    InterproceduralBodyKind = "source"
	InterproceduralBodyInterface InterproceduralBodyKind = "interface"
	InterproceduralBodyExternal  InterproceduralBodyKind = "external"
)

type InterproceduralOptions struct {
	MaxSCCIterations int
	// ContractDigests lets the caller share one build's contract digests with
	// its own convergence checks. A nil value gets a private memo.
	ContractDigests *model.FunctionContractDigestMemo
}

type InterproceduralNode struct {
	Name             string
	BodyKind         InterproceduralBodyKind
	ExplicitContract bool
	Signature        model.FuncSig

	DirectCalls   []string
	ReturnCalls   []InterproceduralCall
	ThrowCalls    []InterproceduralCall
	ScheduleAfter []string

	NeedsReturnRegion   bool
	NeedsReturnResource bool
	NeedsThrowResource  bool
	RequiredEffects     []string
}

type InterproceduralCall struct {
	Target                   string
	CalleeParamToCallerParam []int
}

type InterproceduralResult struct {
	Signatures       map[string]model.FuncSig
	SCCs             [][]string
	SCCIterations    map[string]int
	SourceChainDepth int
}

func ComputeInterproceduralFixedPoint(
	nodes []InterproceduralNode,
	opts InterproceduralOptions,
) (InterproceduralResult, error) {
	maxIterations := opts.MaxSCCIterations
	if maxIterations <= 0 {
		maxIterations = MaxInterproceduralSCCIterations
	}
	digests := opts.ContractDigests
	if digests == nil {
		digests = model.NewFunctionContractDigestMemo()
	}
	normalized, order, err := normalizeInterproceduralNodes(nodes)
	if err != nil {
		return InterproceduralResult{}, err
	}
	for _, name := range order {
		if err := validateRequiredDeclaredEffects(normalized[name]); err != nil {
			return InterproceduralResult{}, err
		}
	}
	graph := buildInterproceduralGraph(normalized, order)
	sccs, nodeSCC := deterministicInterproceduralSCCs(graph, order)
	signatures := make(map[string]model.FuncSig, len(normalized))
	for _, name := range order {
		signatures[name] = model.CloneFuncSig(normalized[name].Signature)
	}
	iterations := make(map[string]int, len(sccs))
	for _, scc := range sccs {
		key := interproceduralSCCKey(scc)
		stable := false
		for iter := 0; iter < maxIterations; iter++ {
			before, err := interproceduralDigestVector(scc, signatures, digests)
			if err != nil {
				return InterproceduralResult{}, err
			}
			for _, name := range scc {
				node := normalized[name]
				sig := signatures[name]
				if applyInterproceduralNodeFacts(
					&sig,
					node,
					signatures,
					normalized,
					nodeSCC,
					nodeSCC[name],
				) {
					signatures[name] = sig
				}
			}
			after, err := interproceduralDigestVector(scc, signatures, digests)
			if err != nil {
				return InterproceduralResult{}, err
			}
			if reflect.DeepEqual(before, after) {
				iterations[key] = iter + 1
				stable = true
				break
			}
		}
		if !stable {
			return InterproceduralResult{}, fmt.Errorf(
				"interprocedural SCC %s did not converge within %d iterations",
				strings.Join(scc, ","),
				maxIterations,
			)
		}
	}
	return InterproceduralResult{
		Signatures:    signatures,
		SCCs:          cloneStringMatrix(sccs),
		SCCIterations: iterations,
		SourceChainDepth: interproceduralSourceChainDepth(
			normalized,
			graph,
			sccs,
			nodeSCC,
		),
	}, nil
}

func normalizeInterproceduralNodes(
	nodes []InterproceduralNode,
) (map[string]InterproceduralNode, []string, error) {
	out := make(map[string]InterproceduralNode, len(nodes))
	for _, node := range nodes {
		node.Name = strings.TrimSpace(node.Name)
		if node.Name == "" {
			return nil, nil, fmt.Errorf("interprocedural node name is required")
		}
		if _, exists := out[node.Name]; exists {
			return nil, nil, fmt.Errorf(
				"duplicate interprocedural node '%s'",
				node.Name,
			)
		}
		if node.BodyKind == "" {
			node.BodyKind = InterproceduralBodySource
		}
		node.Signature = normalizeInterproceduralSignature(node.Signature)
		node.DirectCalls = sortedUniqueStrings(node.DirectCalls)
		sortInterproceduralCalls(node.ReturnCalls)
		sortInterproceduralCalls(node.ThrowCalls)
		node.RequiredEffects = sortedUniqueStrings(node.RequiredEffects)
		out[node.Name] = node
	}
	for _, node := range nodes {
		for _, target := range interproceduralTargets(node) {
			if target == "" {
				continue
			}
			if _, exists := out[target]; exists {
				continue
			}
			var emptySig model.FuncSig
			out[target] = InterproceduralNode{
				Name:      target,
				BodyKind:  InterproceduralBodyExternal,
				Signature: normalizeInterproceduralSignature(emptySig),
			}
		}
	}
	order := make([]string, 0, len(out))
	for name := range out {
		order = append(order, name)
	}
	sort.Strings(order)
	return out, order, nil
}

func normalizeInterproceduralSignature(sig model.FuncSig) model.FuncSig {
	sig = model.CloneFuncSig(sig)
	if sig.ReturnRegionParam == 0 && len(sig.ParamTypes) == 0 &&
		len(sig.ReturnRegionSummary) == 0 {
		sig.ReturnRegionParam = model.SummaryParamNone
	}
	if sig.ReturnResourceParam == 0 && len(sig.ParamTypes) == 0 &&
		len(sig.ReturnResourceSummary) == 0 {
		sig.ReturnResourceParam = model.SummaryParamNone
	}
	return sig
}

func buildInterproceduralGraph(
	nodes map[string]InterproceduralNode,
	order []string,
) map[string][]string {
	graph := make(map[string][]string, len(nodes))
	for _, name := range order {
		graph[name] = sortedUniqueStrings(interproceduralTargets(nodes[name]))
	}
	return graph
}

func interproceduralTargets(node InterproceduralNode) []string {
	targets := append([]string(nil), node.DirectCalls...)
	targets = append(targets, node.ScheduleAfter...)
	for _, call := range node.ReturnCalls {
		if call.Target != "" {
			targets = append(targets, call.Target)
		}
	}
	for _, call := range node.ThrowCalls {
		if call.Target != "" {
			targets = append(targets, call.Target)
		}
	}
	return targets
}

func deterministicInterproceduralSCCs(
	graph map[string][]string,
	order []string,
) ([][]string, map[string]int) {
	index := 0
	stack := []string(nil)
	onStack := map[string]bool{}
	indices := map[string]int{}
	lowlink := map[string]int{}
	raw := [][]string(nil)
	var strongConnect func(string)
	strongConnect = func(name string) {
		indices[name] = index
		lowlink[name] = index
		index++
		stack = append(stack, name)
		onStack[name] = true
		for _, target := range graph[name] {
			if _, ok := indices[target]; !ok {
				strongConnect(target)
				if lowlink[target] < lowlink[name] {
					lowlink[name] = lowlink[target]
				}
			} else if onStack[target] && indices[target] < lowlink[name] {
				lowlink[name] = indices[target]
			}
		}
		if lowlink[name] != indices[name] {
			return
		}
		component := []string(nil)
		for {
			last := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[last] = false
			component = append(component, last)
			if last == name {
				break
			}
		}
		sort.Strings(component)
		raw = append(raw, component)
	}
	for _, name := range order {
		if _, ok := indices[name]; !ok {
			strongConnect(name)
		}
	}
	return sortInterproceduralSCCsCalleeFirst(raw, graph)
}

func sortInterproceduralSCCsCalleeFirst(
	raw [][]string,
	graph map[string][]string,
) ([][]string, map[string]int) {
	sort.Slice(raw, func(i, j int) bool {
		return interproceduralSCCKey(raw[i]) < interproceduralSCCKey(raw[j])
	})
	nodeToRaw := map[string]int{}
	for i, scc := range raw {
		for _, name := range scc {
			nodeToRaw[name] = i
		}
	}
	dependencyCount := make([]int, len(raw))
	dependents := make([]map[int]struct{}, len(raw))
	dependencies := make([]map[int]struct{}, len(raw))
	for i := range raw {
		dependents[i] = map[int]struct{}{}
		dependencies[i] = map[int]struct{}{}
	}
	for caller, targets := range graph {
		callerSCC := nodeToRaw[caller]
		for _, target := range targets {
			targetSCC := nodeToRaw[target]
			if callerSCC == targetSCC {
				continue
			}
			if _, exists := dependencies[callerSCC][targetSCC]; exists {
				continue
			}
			dependencies[callerSCC][targetSCC] = struct{}{}
			dependents[targetSCC][callerSCC] = struct{}{}
			dependencyCount[callerSCC]++
		}
	}
	// raw is sorted by key and components share no function, so their keys
	// differ and a smaller index is a smaller key. The ready component with the
	// smallest key is then the one with the smallest index, and indexes
	// appended in rising order already form a min-heap.
	ready := interproceduralReadySCCs(nil)
	for i, count := range dependencyCount {
		if count == 0 {
			ready = append(ready, i)
		}
	}
	out := [][]string(nil)
	for len(ready) > 0 {
		current := ready.pop()
		out = append(out, append([]string(nil), raw[current]...))
		for dependent := range dependents[current] {
			dependencyCount[dependent]--
			if dependencyCount[dependent] == 0 {
				ready.push(dependent)
			}
		}
	}
	nodeSCC := map[string]int{}
	for i, scc := range out {
		for _, name := range scc {
			nodeSCC[name] = i
		}
	}
	return out, nodeSCC
}

// interproceduralReadySCCs is a min-heap of component indexes.
type interproceduralReadySCCs []int

func (h *interproceduralReadySCCs) push(index int) {
	heap := append(*h, index)
	for at := len(heap) - 1; at > 0; {
		parent := (at - 1) / 2
		if heap[parent] <= heap[at] {
			break
		}
		heap[parent], heap[at] = heap[at], heap[parent]
		at = parent
	}
	*h = heap
}

func (h *interproceduralReadySCCs) pop() int {
	heap := *h
	smallest := heap[0]
	last := len(heap) - 1
	heap[0] = heap[last]
	heap = heap[:last]
	for at := 0; ; {
		child := 2*at + 1
		if child >= last {
			break
		}
		if child+1 < last && heap[child+1] < heap[child] {
			child++
		}
		if heap[at] <= heap[child] {
			break
		}
		heap[at], heap[child] = heap[child], heap[at]
		at = child
	}
	*h = heap
	return smallest
}

func applyInterproceduralNodeFacts(
	sig *model.FuncSig,
	node InterproceduralNode,
	signatures map[string]model.FuncSig,
	nodes map[string]InterproceduralNode,
	nodeSCC map[string]int,
	currentSCC int,
) bool {
	before := model.CloneFuncSig(*sig)
	for _, targetName := range node.DirectCalls {
		targetNode := nodes[targetName]
		targetSig := signatures[targetName]
		if interproceduralImplicitBoundary(targetNode) ||
			targetSig.TouchesMutableGlobals {
			sig.TouchesMutableGlobals = true
		}
	}
	for _, call := range node.ReturnCalls {
		targetNode := nodes[call.Target]
		targetSig := signatures[call.Target]
		if interproceduralImplicitBoundary(targetNode) {
			markConservativeReturnUnknown(sig, node)
			continue
		}
		if nodeSCC[call.Target] == currentSCC &&
			interproceduralCallHasNoReturnFacts(targetSig) {
			markConservativeReturnUnknown(sig, node)
			continue
		}
		mergeReturnCallFacts(sig, node, targetSig, call)
	}
	for _, call := range node.ThrowCalls {
		targetNode := nodes[call.Target]
		targetSig := signatures[call.Target]
		if interproceduralImplicitBoundary(targetNode) {
			if node.NeedsThrowResource {
				sig.ThrowResourceSummary = nil
			}
			continue
		}
		mergeThrowCallFacts(sig, targetSig, call)
	}
	return !reflect.DeepEqual(before, *sig)
}

func mergeReturnCallFacts(
	sig *model.FuncSig,
	node InterproceduralNode,
	target model.FuncSig,
	call InterproceduralCall,
) {
	if target.TouchesMutableGlobals {
		sig.TouchesMutableGlobals = true
	}
	if target.ReturnRegionParam == model.SummaryParamUnknown &&
		len(target.ReturnRegionSummary) == 0 {
		markReturnRegionUnknown(sig)
	} else if len(target.ReturnRegionSummary) > 0 {
		mergeReturnRegionSummary(sig, mapReturnRegionSummary(target.ReturnRegionSummary, call))
	} else if target.ReturnRegionParam >= 0 {
		mapped, ok := mapInterproceduralParam(target.ReturnRegionParam, call)
		if !ok {
			markReturnRegionUnknown(sig)
		} else {
			mergeReturnRegionParam(sig, mapped)
		}
	} else if node.NeedsReturnRegion && target.ReturnOwnership == "borrow" {
		markReturnRegionUnknown(sig)
	}
	if target.ReturnResourceParam == model.SummaryParamUnknown &&
		len(target.ReturnResourceSummary) == 0 {
		markReturnResourceUnknown(sig)
	} else if len(target.ReturnResourceSummary) > 0 {
		mergeReturnResourceSummary(sig, mapReturnResourceSummary(target.ReturnResourceSummary, call))
	} else if target.ReturnResourceParam >= 0 {
		mapped, ok := mapInterproceduralParam(target.ReturnResourceParam, call)
		if !ok {
			markReturnResourceUnknown(sig)
		} else {
			mergeReturnResourceParam(sig, mapped, target.ReturnResourcePath)
		}
	} else if node.NeedsReturnResource {
		markReturnResourceUnknown(sig)
	}
	if len(target.ReturnOwnerSummary) > 0 {
		mergeReturnOwnerSummary(
			sig,
			mapReturnOwnerSummary(target.ReturnOwnerSummary, call),
		)
	}
	mergeReturnCallableFacts(sig, target, call)
}

func mergeThrowCallFacts(
	sig *model.FuncSig,
	target model.FuncSig,
	call InterproceduralCall,
) {
	if len(target.ThrowResourceSummary) == 0 {
		return
	}
	mergeThrowResourceSummary(
		sig,
		mapReturnResourceSummary(target.ThrowResourceSummary, call),
	)
}

func mergeReturnRegionParam(sig *model.FuncSig, param int) {
	if sig.ReturnRegionParam == model.SummaryParamUnknown {
		return
	}
	if sig.ReturnRegionParam == model.SummaryParamNone ||
		sig.ReturnRegionParam == param {
		sig.ReturnRegionParam = param
		return
	}
	markReturnRegionUnknown(sig)
}

func mergeReturnRegionSummary(sig *model.FuncSig, summary model.ReturnRegionSummary) {
	if len(summary) == 0 || sig.ReturnRegionParam == model.SummaryParamUnknown {
		return
	}
	if sig.ReturnRegionSummary == nil {
		sig.ReturnRegionSummary = model.ReturnRegionSummary{}
	}
	for leaf, param := range summary {
		if existing, ok := sig.ReturnRegionSummary[leaf]; ok && existing != param {
			markReturnRegionUnknown(sig)
			return
		}
		sig.ReturnRegionSummary[leaf] = param
	}
	if len(sig.ReturnRegionSummary) == 1 {
		if param, ok := sig.ReturnRegionSummary[""]; ok {
			mergeReturnRegionParam(sig, param)
		}
	}
}

func mergeReturnResourceParam(sig *model.FuncSig, param int, path string) {
	if sig.ReturnResourceParam == model.SummaryParamUnknown {
		return
	}
	if sig.ReturnResourceParam == model.SummaryParamNone ||
		(sig.ReturnResourceParam == param && sig.ReturnResourcePath == path) {
		sig.ReturnResourceParam = param
		sig.ReturnResourcePath = path
		return
	}
	markReturnResourceUnknown(sig)
}

func mergeReturnResourceSummary(
	sig *model.FuncSig,
	summary model.ReturnResourceSummary,
) {
	if len(summary) == 0 || sig.ReturnResourceParam == model.SummaryParamUnknown {
		return
	}
	if sig.ReturnResourceSummary == nil {
		sig.ReturnResourceSummary = model.ReturnResourceSummary{}
	}
	for leaf, provenances := range summary {
		for _, provenance := range provenances {
			existing := sig.ReturnResourceSummary[leaf]
			if len(existing) == 0 {
				sig.ReturnResourceSummary[leaf] = []model.ResourceProvenance{provenance}
				continue
			}
			if len(existing) == 1 && existing[0] == provenance {
				continue
			}
			markReturnResourceUnknown(sig)
			return
		}
	}
	if provenances := sig.ReturnResourceSummary[""]; len(provenances) == 1 {
		mergeReturnResourceParam(
			sig,
			provenances[0].ParamIndex,
			provenances[0].ParamPath,
		)
	}
}

func mergeReturnOwnerSummary(
	sig *model.FuncSig,
	summary model.ReturnResourceSummary,
) {
	if len(summary) == 0 {
		return
	}
	if sig.ReturnOwnerSummary == nil {
		sig.ReturnOwnerSummary = model.ReturnResourceSummary{}
	}
	for leaf, provenances := range summary {
		for _, provenance := range provenances {
			duplicate := false
			for _, existing := range sig.ReturnOwnerSummary[leaf] {
				if existing == provenance {
					duplicate = true
					break
				}
			}
			if !duplicate {
				sig.ReturnOwnerSummary[leaf] = append(
					sig.ReturnOwnerSummary[leaf],
					provenance,
				)
			}
		}
		sort.Slice(sig.ReturnOwnerSummary[leaf], func(i, j int) bool {
			left := sig.ReturnOwnerSummary[leaf][i]
			right := sig.ReturnOwnerSummary[leaf][j]
			if left.ParamIndex != right.ParamIndex {
				return left.ParamIndex < right.ParamIndex
			}
			return left.ParamPath < right.ParamPath
		})
	}
}

func mergeThrowResourceSummary(
	sig *model.FuncSig,
	summary model.ReturnResourceSummary,
) {
	if len(summary) == 0 {
		return
	}
	if sig.ThrowResourceSummary == nil {
		sig.ThrowResourceSummary = model.ReturnResourceSummary{}
	}
	for leaf, provenances := range summary {
		for _, provenance := range provenances {
			existing := sig.ThrowResourceSummary[leaf]
			if len(existing) == 0 {
				sig.ThrowResourceSummary[leaf] = []model.ResourceProvenance{provenance}
				continue
			}
			if len(existing) == 1 && existing[0] == provenance {
				continue
			}
			sig.ThrowResourceSummary = nil
			return
		}
	}
}

func mergeReturnCallableFacts(
	sig *model.FuncSig,
	target model.FuncSig,
	call InterproceduralCall,
) {
	if !targetHasReturnCallableFacts(target) {
		return
	}
	cloned := model.CloneFuncSig(target)
	sig.ReturnFunctionSymbol = cloned.ReturnFunctionSymbol
	sig.ReturnFunctionParamName = mapReturnFunctionParamName(
		cloned.ReturnFunctionParamName,
		cloned.ParamNames,
		sig.ParamNames,
		call,
	)
	sig.ReturnFunctionCaptures = cloned.ReturnFunctionCaptures
	sig.ReturnFunctionTouchesMutableGlobals = cloned.ReturnFunctionTouchesMutableGlobals
	sig.ReturnFunctionEscapeKind = cloned.ReturnFunctionEscapeKind
	sig.ReturnFunctionHandleValue = cloned.ReturnFunctionHandleValue
	if cloned.ReturnFunctionHandleValue {
		sig.ReturnSlots = model.CallableHandleSlotCount
	}
	sig.ReturnFunctionFields = cloned.ReturnFunctionFields
	sig.ReturnEnumPayloadFunctions = cloned.ReturnEnumPayloadFunctions
	sig.ReturnEnumPayloadFields = cloned.ReturnEnumPayloadFields
}

func mapReturnFunctionParamName(
	targetParamName string,
	targetParamNames []string,
	callerParamNames []string,
	call InterproceduralCall,
) string {
	if targetParamName == "" {
		return ""
	}
	for i, name := range targetParamNames {
		if name != targetParamName {
			continue
		}
		mapped, ok := mapInterproceduralParam(i, call)
		if !ok || mapped < 0 || mapped >= len(callerParamNames) {
			return targetParamName
		}
		return callerParamNames[mapped]
	}
	return targetParamName
}

func mapReturnRegionSummary(
	in model.ReturnRegionSummary,
	call InterproceduralCall,
) model.ReturnRegionSummary {
	if len(in) == 0 {
		return nil
	}
	out := model.ReturnRegionSummary{}
	for leaf, param := range in {
		mapped, ok := mapInterproceduralParam(param, call)
		if !ok {
			out[leaf] = model.SummaryParamUnknown
			continue
		}
		out[leaf] = mapped
	}
	return out
}

func mapReturnResourceSummary(
	in model.ReturnResourceSummary,
	call InterproceduralCall,
) model.ReturnResourceSummary {
	if len(in) == 0 {
		return nil
	}
	out := model.ReturnResourceSummary{}
	for leaf, provenances := range in {
		for _, provenance := range provenances {
			mapped, ok := mapInterproceduralParam(provenance.ParamIndex, call)
			if !ok {
				mapped = model.SummaryParamUnknown
			}
			out[leaf] = append(out[leaf], model.ResourceProvenance{
				ParamIndex: mapped,
				ParamPath:  provenance.ParamPath,
			})
		}
	}
	return out
}

func mapReturnOwnerSummary(
	in model.ReturnResourceSummary,
	call InterproceduralCall,
) model.ReturnResourceSummary {
	if len(in) == 0 {
		return nil
	}
	out := model.ReturnResourceSummary{}
	for leaf, provenances := range in {
		for _, provenance := range provenances {
			mapped, ok := mapInterproceduralParam(provenance.ParamIndex, call)
			if !ok {
				continue
			}
			out[leaf] = append(out[leaf], model.ResourceProvenance{
				ParamIndex: mapped,
				ParamPath:  provenance.ParamPath,
			})
		}
	}
	return out
}

func mapInterproceduralParam(param int, call InterproceduralCall) (int, bool) {
	if param < 0 || param >= len(call.CalleeParamToCallerParam) {
		return model.SummaryParamUnknown, false
	}
	mapped := call.CalleeParamToCallerParam[param]
	if mapped < 0 {
		return model.SummaryParamUnknown, false
	}
	return mapped, true
}

func markConservativeReturnUnknown(sig *model.FuncSig, node InterproceduralNode) {
	if node.NeedsReturnRegion {
		markReturnRegionUnknown(sig)
	}
	if node.NeedsReturnResource {
		markReturnResourceUnknown(sig)
	}
}

func markReturnRegionUnknown(sig *model.FuncSig) {
	sig.ReturnRegionParam = model.SummaryParamUnknown
	sig.ReturnRegionSummary = nil
}

func markReturnResourceUnknown(sig *model.FuncSig) {
	sig.ReturnResourceParam = model.SummaryParamUnknown
	sig.ReturnResourcePath = ""
	sig.ReturnResourceSummary = nil
}

func interproceduralImplicitBoundary(node InterproceduralNode) bool {
	return (node.BodyKind == InterproceduralBodyExternal ||
		node.BodyKind == InterproceduralBodyInterface) &&
		!node.ExplicitContract
}

func interproceduralCallHasNoReturnFacts(sig model.FuncSig) bool {
	return sig.ReturnRegionParam == model.SummaryParamNone &&
		len(sig.ReturnRegionSummary) == 0 &&
		len(sig.ReturnOwnerSummary) == 0 &&
		sig.ReturnResourceParam == model.SummaryParamNone &&
		len(sig.ReturnResourceSummary) == 0 &&
		!targetHasReturnCallableFacts(sig)
}

func targetHasReturnCallableFacts(sig model.FuncSig) bool {
	return sig.ReturnFunctionType ||
		sig.ReturnFunctionSymbol != "" ||
		sig.ReturnFunctionParamName != "" ||
		len(sig.ReturnFunctionCaptures) > 0 ||
		sig.ReturnFunctionTouchesMutableGlobals ||
		sig.ReturnFunctionEscapeKind != "" ||
		sig.ReturnFunctionHandleValue ||
		len(sig.ReturnFunctionFields) > 0 ||
		len(sig.ReturnEnumPayloadFunctions) > 0 ||
		len(sig.ReturnEnumPayloadFields) > 0
}

func validateRequiredDeclaredEffects(node InterproceduralNode) error {
	if len(node.RequiredEffects) == 0 {
		return nil
	}
	declared := map[string]struct{}{}
	for _, effect := range node.Signature.Effects {
		declared[effect] = struct{}{}
	}
	for _, effect := range node.RequiredEffects {
		if _, ok := declared[effect]; !ok {
			return fmt.Errorf(
				"function '%s' requires declared effect '%s'",
				node.Name,
				effect,
			)
		}
	}
	return nil
}

func interproceduralDigestVector(
	scc []string,
	signatures map[string]model.FuncSig,
	digests *model.FunctionContractDigestMemo,
) ([]string, error) {
	out := make([]string, 0, len(scc))
	for _, name := range scc {
		digest, err := digests.Digest(name, signatures[name])
		if err != nil {
			return nil, err
		}
		out = append(out, digest)
	}
	return out, nil
}

func interproceduralSourceChainDepth(
	nodes map[string]InterproceduralNode,
	graph map[string][]string,
	sccs [][]string,
	nodeSCC map[string]int,
) int {
	if len(sccs) == 0 {
		return 0
	}
	sccWeights := make([]int, len(sccs))
	sccEdges := make([]map[int]struct{}, len(sccs))
	for i, scc := range sccs {
		sccEdges[i] = map[int]struct{}{}
		for _, name := range scc {
			if nodes[name].BodyKind == InterproceduralBodySource {
				sccWeights[i]++
			}
			for _, target := range graph[name] {
				targetSCC := nodeSCC[target]
				if targetSCC != i {
					sccEdges[i][targetSCC] = struct{}{}
				}
			}
		}
	}
	memo := map[int]int{}
	var depth func(int) int
	depth = func(i int) int {
		if value, ok := memo[i]; ok {
			return value
		}
		bestChild := 0
		children := make([]int, 0, len(sccEdges[i]))
		for child := range sccEdges[i] {
			children = append(children, child)
		}
		sort.Ints(children)
		for _, child := range children {
			if childDepth := depth(child); childDepth > bestChild {
				bestChild = childDepth
			}
		}
		total := sccWeights[i] + bestChild
		memo[i] = total
		return total
	}
	best := 0
	for i := range sccs {
		if candidate := depth(i); candidate > best {
			best = candidate
		}
	}
	return best
}

func interproceduralSCCKey(scc []string) string {
	return strings.Join(scc, "\x00")
}

func sortInterproceduralCalls(calls []InterproceduralCall) {
	sort.Slice(calls, func(i, j int) bool {
		if calls[i].Target != calls[j].Target {
			return calls[i].Target < calls[j].Target
		}
		return intSliceKey(calls[i].CalleeParamToCallerParam) <
			intSliceKey(calls[j].CalleeParamToCallerParam)
	})
}

func sortedUniqueStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	n := 0
	for _, value := range out {
		if value == "" {
			continue
		}
		if n > 0 && out[n-1] == value {
			continue
		}
		out[n] = value
		n++
	}
	return out[:n]
}

func cloneStringMatrix(in [][]string) [][]string {
	if len(in) == 0 {
		return nil
	}
	out := make([][]string, len(in))
	for i := range in {
		out[i] = append([]string(nil), in[i]...)
	}
	return out
}

func intSliceKey(in []int) string {
	if len(in) == 0 {
		return ""
	}
	parts := make([]string, len(in))
	for i, value := range in {
		parts[i] = fmt.Sprintf("%d", value)
	}
	return strings.Join(parts, ",")
}
