package plir

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/semantics"
)

func verifyInoutSliceOwnerSummary(fn Function) error {
	if fn.Summary == nil || len(fn.Summary.InoutSliceOwnerSummary) == 0 {
		return nil
	}
	paramCount := len(fn.Summary.ParamTypes)
	destinations := make([]int, 0, len(fn.Summary.InoutSliceOwnerSummary))
	for destination := range fn.Summary.InoutSliceOwnerSummary {
		destinations = append(destinations, destination)
	}
	sort.Ints(destinations)
	for _, destination := range destinations {
		if destination < 0 || destination >= paramCount {
			return fmt.Errorf(
				("plir verifier: %s inout_slice_owner_summary has invalid " +
					"destination parameter %d"),
				fn.Name,
				destination,
			)
		}
		if destination >= len(fn.Summary.ParamOwnership) ||
			fn.Summary.ParamOwnership[destination] != "inout" {
			return fmt.Errorf(
				("plir verifier: %s inout_slice_owner_summary destination " +
					"parameter %d is not inout"),
				fn.Name,
				destination,
			)
		}
		summary := fn.Summary.InoutSliceOwnerSummary[destination]
		paths := make([]string, 0, len(summary))
		for path := range summary {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			if err := verifySummaryPath(fn.Name, path); err != nil {
				return err
			}
			seen := map[ResourceProvenance]struct{}{}
			for _, provenance := range summary[path] {
				if !validInoutSourceParameter(provenance.ParamIndex, paramCount) {
					return fmt.Errorf(
						("plir verifier: %s inout_slice_owner_summary[%d][%q] " +
							"has invalid source parameter %d"),
						fn.Name,
						destination,
						path,
						provenance.ParamIndex,
					)
				}
				if provenance.ParamIndex < 0 && provenance.ParamPath != "" {
					return fmt.Errorf(
						("plir verifier: %s inout_slice_owner_summary[%d][%q] " +
							"marker source cannot have path %q"),
						fn.Name,
						destination,
						path,
						provenance.ParamPath,
					)
				}
				if err := verifySummaryPath(fn.Name, provenance.ParamPath); err != nil {
					return err
				}
				if _, duplicate := seen[provenance]; duplicate {
					return fmt.Errorf(
						("plir verifier: %s inout_slice_owner_summary[%d][%q] " +
							"contains duplicate provenance %#v"),
						fn.Name,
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

func validInoutSourceParameter(index, paramCount int) bool {
	return index == semantics.SummaryParamNone ||
		index == semantics.SummaryParamUnknown ||
		(index >= 0 && index < paramCount)
}

func verifySummaryPath(functionName, path string) error {
	return verifyOwnerSummaryPath(functionName, "inout_slice_owner_summary", path)
}

func verifyOwnerSummaryPath(functionName, summaryName, path string) error {
	if path == "" {
		return nil
	}
	if strings.HasPrefix(path, ".") ||
		strings.HasSuffix(path, ".") ||
		strings.Contains(path, "..") ||
		strings.Contains(path, " ") {
		return fmt.Errorf(
			"plir verifier: %s %s has non-canonical path %q",
			functionName,
			summaryName,
			path,
		)
	}
	return nil
}

func functionHasSummaryObligation(fn Function, values map[string]Value) bool {
	for _, op := range fn.Ops {
		switch op.Kind {
		case OpReturn:
			for _, input := range op.Inputs {
				for _, value := range summaryValuesForPath(input, values) {
					if memoryBearingSummaryType(value.Type) {
						return true
					}
				}
			}
		case OpGlobalStore, OpActorSend, OpClosure:
			if operationHasMemoryBearingInput(op, values) {
				return true
			}
		case OpCall:
			if isTaskSummaryOperation(op) || isUnknownExternalSummaryOperation(op) {
				if operationHasMemoryBearingInput(op, values) {
					return true
				}
			}
		}
	}
	for _, fact := range fn.Facts {
		value, ok := values[fact.ValueID]
		if !ok || !memoryBearingSummaryType(value.Type) {
			continue
		}
		switch fact.Kind {
		case FactMoved, FactBorrowedMut, FactNoAlias, FactProvenanceUnknown:
			return true
		}
	}
	return false
}

func verifySummaryParameterMetadata(fn Function, values map[string]Value) error {
	for _, value := range values {
		if value.Kind != ValueParam || !memoryBearingSummaryType(value.Type) {
			continue
		}
		name := summaryParamNameForValue(value)
		index := indexOfString(fn.Summary.ParamNames, name)
		if index < 0 {
			if root, inside := summaryParamFieldRootV1(name); inside {
				if rootIndex := indexOfString(
					fn.Summary.ParamNames,
					root,
				); rootIndex >= 0 {
					name = root
					index = rootIndex
				}
			}
		}
		if index < 0 {
			return fmt.Errorf(
				"plir verifier: %s summary completeness: param_names missing memory-bearing parameter %q",
				fn.Name,
				name,
			)
		}
		if index >= len(fn.Summary.ParamTypes) ||
			strings.TrimSpace(fn.Summary.ParamTypes[index]) == "" {
			return fmt.Errorf(
				"plir verifier: %s summary completeness: param_types missing memory-bearing parameter %q",
				fn.Name,
				name,
			)
		}
		if (value.Borrow == BorrowMut || value.Borrow == BorrowMove) &&
			(index >= len(
				fn.Summary.ParamOwnership,
			) || strings.TrimSpace(
				fn.Summary.ParamOwnership[index],
			) == "") {
			return fmt.Errorf(
				("plir verifier: %s summary completeness: param_ownership missing " +
					"borrowed/moved memory-bearing parameter %q"),
				fn.Name,
				name,
			)
		}
	}
	return nil
}

func verifySummaryReturnMetadata(fn Function, values map[string]Value) error {
	for position := range fn.Ops {
		if fn.Ops[position].Kind != OpReturn {
			continue
		}
		op := fn.Ops[position]
		for _, input := range op.Inputs {
			for _, value := range summaryValuesForPath(input, values) {
				if !borrowedRegionSummaryType(value.Type) ||
					!summaryReturnIsBorrowed(fn, op, value) {
					continue
				}
				if fn.Summary.ReturnOwnership != "borrow" {
					return fmt.Errorf(
						("plir verifier: %s summary completeness: borrowed memory return " +
							"%q requires return_ownership borrow"),
						fn.Name,
						value.ID,
					)
				}
				if len(fn.Summary.ReturnRegionSummary) == 0 &&
					!fn.Summary.ReturnRegionUnknown {
					return fmt.Errorf(
						("plir verifier: %s summary completeness: borrowed memory return " +
							"%q requires return_region_summary or return_region_unknown"),
						fn.Name,
						value.ID,
					)
				}
			}
		}
	}
	return nil
}

func operationHasMemoryBearingInput(op Operation, values map[string]Value) bool {
	for _, input := range op.Inputs {
		for _, value := range summaryValuesForPath(input, values) {
			if memoryBearingSummaryType(value.Type) {
				return true
			}
		}
	}
	return false
}

func summaryValuesForPath(path string, values map[string]Value) []Value {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if value, ok := values[path]; ok {
		return []Value{value}
	}
	// The candidates are the owner, the owner under each value-kind prefix,
	// and, for a path that is not its own owner, the path under each prefix.
	// The path itself is known to be absent here, so it is not looked up
	// again, and no other two candidates can be equal.
	owner := summaryOwnerPath(path)
	out := []Value(nil)
	if owner != "" {
		if value, ok := values[owner]; ok {
			out = append(out, value)
		}
	}
	out = appendSummaryPrefixedValuesV1(out, owner, values)
	if owner != path {
		out = appendSummaryPrefixedValuesV1(out, path, values)
	}
	return out
}

// summaryValuePrefixesV1 lists the value-kind prefixes a summary path is
// looked up under, in lookup order.
var summaryValuePrefixesV1 = [...]string{"view:", "alloc_intent:", "local:", "param:"}

// appendSummaryPrefixedValuesV1 appends the values named prefix+name for each
// summary prefix in order. It writes each prefix right in front of the name
// in one buffer, so no candidate string is built.
func appendSummaryPrefixedValuesV1(out []Value, name string, values map[string]Value) []Value {
	const longest = len("alloc_intent:")
	var buffer [longest + 83]byte
	key := append(buffer[:longest], name...)
	for _, prefix := range summaryValuePrefixesV1 {
		start := longest - len(prefix)
		copy(key[start:longest], prefix)
		if value, ok := values[string(key[start:])]; ok {
			out = append(out, value)
		}
	}
	return out
}

func summaryOwnerPath(path string) string {
	path = strings.TrimSpace(path)
	for _, prefix := range []string{"view:", "alloc_intent:", "local:", "param:"} {
		path = strings.TrimPrefix(path, prefix)
	}
	for strings.HasPrefix(path, "derived:") {
		path = strings.TrimPrefix(path, "derived:")
	}
	return path
}

// summaryParamFieldRootV1 names the parameter a field path stands inside.
//
// A consumed aggregate's owned field is a value of the frame -- the release
// plan binds it, so it has to exist -- but it is not a parameter of its own.
// The parameter is the aggregate the field lives in, and that is the entry
// the summary carries a type and an ownership under. So the field is checked
// against its root instead of being looked for under a name no signature ever
// declared.
func summaryParamFieldRootV1(name string) (string, bool) {
	root, _, inside := strings.Cut(name, ".")
	if !inside || root == "" {
		return "", false
	}
	return root, true
}

func summaryParamNameForValue(value Value) string {
	name := summaryOwnerPath(value.ID)
	if name == "" {
		name = summaryOwnerPath(value.Provenance.Root)
	}
	if name == "" {
		name = summaryOwnerPath(value.Lifetime.Owner)
	}
	return name
}

func summaryReturnIsBorrowed(fn Function, returnOp Operation, value Value) bool {
	bindings := make(map[string]releasecontract.ReleaseBindingV1, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	for _, use := range returnOp.ReleaseUses {
		binding, ok := bindings[use.BindingID]
		if use.Role == ReleaseUseTransfer && ok &&
			summaryOwnerPath(binding.ValueID) == summaryOwnerPath(value.ID) {
			return false
		}
	}
	for _, binding := range fn.ReleaseBindings {
		if summaryOwnerPath(binding.ValueID) == summaryOwnerPath(value.ID) {
			// Historical ownership is not authority for the current generation.
			// Without an exact return transfer, fail closed as borrowed/unknown.
			return true
		}
	}
	if value.Borrow != BorrowNone {
		return true
	}
	if value.Provenance.Kind == ProvenanceParam &&
		strings.TrimSpace(value.Provenance.Root) != "" {
		return true
	}
	return strings.Contains(summaryOwnerPath(value.Provenance.Root), ".")
}

func memoryBearingSummaryType(typeName string) bool {
	typeName = strings.TrimSpace(typeName)
	baseName := summaryTypeBaseName(typeName)
	return typeName == "ptr" ||
		typeName == "String" ||
		typeName == "island" ||
		strings.HasPrefix(typeName, "[]") ||
		strings.Contains(strings.ToLower(baseName), "resource")
}

func borrowedRegionSummaryType(typeName string) bool {
	typeName = strings.TrimSpace(typeName)
	baseName := summaryTypeBaseName(typeName)
	return typeName == "String" ||
		strings.HasPrefix(typeName, "[]") ||
		strings.Contains(strings.ToLower(baseName), "resource")
}

func summaryTypeBaseName(typeName string) string {
	typeName = strings.TrimSpace(typeName)
	if generic := strings.Index(typeName, "<"); generic >= 0 {
		typeName = typeName[:generic]
	}
	if dot := strings.LastIndex(typeName, "."); dot >= 0 {
		typeName = typeName[dot+1:]
	}
	return typeName
}

func isTaskSummaryOperation(op Operation) bool {
	note := strings.ToLower(strings.TrimSpace(op.Note))
	return strings.Contains(note, "task_spawn") || strings.Contains(note, "task_group")
}

func isUnknownExternalSummaryOperation(op Operation) bool {
	note := strings.ToLower(strings.TrimSpace(op.Note))
	return strings.Contains(note, "unknown external") ||
		strings.Contains(note, "external call") ||
		strings.HasPrefix(note, "ffi.") ||
		strings.Contains(note, " extern")
}

func indexOfString(values []string, want string) int {
	for index, value := range values {
		if value == want {
			return index
		}
	}
	return -1
}

func DominatorRows(fn Function) []DominatorRow {
	dominators := computeDominatorMatrix(fn)
	rows := make([]DominatorRow, 0, len(dominators.index))
	for _, block := range fn.Blocks {
		blockIndex, ok := dominators.index[block.ID]
		if !ok {
			continue
		}
		doms := make([]string, 0)
		for index, id := range dominators.ids {
			if dominators.contains(blockIndex, index) {
				doms = append(doms, id)
			}
		}
		sort.Strings(doms)
		rows = append(rows, DominatorRow{Block: block.ID, Dominators: doms})
	}
	return rows
}

func Dominates(fn Function, dominator string, block string) bool {
	if dominator == "" || block == "" {
		return false
	}
	return computeDominatorMatrix(fn).dominates(dominator, block)
}

type dominatorMatrix struct {
	ids   []string
	index map[string]int
	rows  [][]uint64
}

func computeDominatorMatrix(fn Function) dominatorMatrix {
	matrix := dominatorMatrix{index: make(map[string]int, len(fn.Blocks))}
	entry := ""
	for _, block := range fn.Blocks {
		if _, exists := matrix.index[block.ID]; !exists {
			matrix.index[block.ID] = len(matrix.ids)
			matrix.ids = append(matrix.ids, block.ID)
		}
		if block.Entry && entry == "" {
			entry = block.ID
		}
	}
	if entry == "" && len(fn.Blocks) > 0 {
		entry = fn.Blocks[0].ID
	}
	wordCount := (len(matrix.ids) + 63) / 64
	matrix.rows = make([][]uint64, len(matrix.ids))
	for index := range matrix.rows {
		matrix.rows[index] = make([]uint64, wordCount)
		for word := range matrix.rows[index] {
			matrix.rows[index][word] = ^uint64(0)
		}
		if remainder := len(matrix.ids) % 64; remainder != 0 && wordCount != 0 {
			matrix.rows[index][wordCount-1] = uint64(1)<<remainder - 1
		}
	}
	if entryIndex, ok := matrix.index[entry]; ok {
		zeroUint64s(matrix.rows[entryIndex])
		matrix.set(entryIndex, entryIndex)
	}
	next := make([]uint64, wordCount)
	changed := true
	for changed {
		changed = false
		for _, block := range fn.Blocks {
			if block.ID == entry {
				continue
			}
			blockIndex, ok := matrix.index[block.ID]
			if !ok {
				continue
			}
			if len(block.Preds) == 0 {
				zeroUint64s(next)
			} else {
				for word := range next {
					next[word] = ^uint64(0)
				}
				if remainder := len(matrix.ids) % 64; remainder != 0 && wordCount != 0 {
					next[wordCount-1] = uint64(1)<<remainder - 1
				}
			}
			for i, pred := range block.Preds {
				predIndex, ok := matrix.index[pred]
				if !ok {
					continue
				}
				if i == 0 {
					copy(next, matrix.rows[predIndex])
					continue
				}
				for word := range next {
					next[word] &= matrix.rows[predIndex][word]
				}
			}
			if wordCount != 0 {
				next[blockIndex/64] |= uint64(1) << uint(blockIndex%64)
			}
			if !equalUint64Slices(matrix.rows[blockIndex], next) {
				copy(matrix.rows[blockIndex], next)
				changed = true
			}
		}
	}
	return matrix
}

func (matrix dominatorMatrix) set(blockIndex int, dominatorIndex int) {
	if blockIndex < 0 || blockIndex >= len(matrix.rows) ||
		dominatorIndex < 0 || dominatorIndex >= len(matrix.ids) {
		return
	}
	matrix.rows[blockIndex][dominatorIndex/64] |= uint64(1) << uint(dominatorIndex%64)
}

func (matrix dominatorMatrix) contains(blockIndex int, dominatorIndex int) bool {
	if blockIndex < 0 || blockIndex >= len(matrix.rows) ||
		dominatorIndex < 0 || dominatorIndex >= len(matrix.ids) {
		return false
	}
	return matrix.rows[blockIndex][dominatorIndex/64]&
		(uint64(1)<<uint(dominatorIndex%64)) != 0
}

func (matrix dominatorMatrix) dominates(dominator string, block string) bool {
	dominatorIndex, dominatorOK := matrix.index[dominator]
	blockIndex, blockOK := matrix.index[block]
	if !dominatorOK || !blockOK {
		return false
	}
	return matrix.contains(blockIndex, dominatorIndex)
}

func equalUint64Slices(left []uint64, right []uint64) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func zeroUint64s(values []uint64) {
	for index := range values {
		values[index] = 0
	}
}
