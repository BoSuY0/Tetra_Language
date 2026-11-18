package plir

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

// A nested collection-enum transfer can rebase its outer storage path. The
// staged view still binds the source claim to every case and payload segment
// below that root. The proof must keep that complete source-bound path.
func verifyCollectionEnumSourceBoundPathsV12(
	fn Function,
	op Operation,
	sources map[string]releasecontract.ReleaseBindingV1,
) error {
	fact := op.CollectionEnumBirthV8
	if fact == nil || fact.ActiveLeavesV12 == nil {
		return nil
	}
	active := make(map[string]bool, len(*fact.ActiveLeavesV12))
	for _, path := range *fact.ActiveLeavesV12 {
		active[path] = true
	}
	for _, payload := range fact.Payloads {
		source, found := sources[payload.LeafPath]
		if !found {
			return fmt.Errorf(
				"plir verifier: %s operation %s nested enum birth payload %q "+
					"has no transfer binding",
				fn.Name,
				op.ID,
				payload.LeafPath,
			)
		}
		expected, exact := collectionEnumSourceBoundPathV12(fn, op, source)
		if !exact {
			return fmt.Errorf(
				"plir verifier: %s operation %s nested enum birth transfer %q "+
					"has no source-bound payload path",
				fn.Name,
				op.ID,
				source.ID,
			)
		}
		if payload.LeafPath != expected {
			return fmt.Errorf(
				"plir verifier: %s operation %s nested enum birth payload path %q "+
					"differs from source-bound path %q",
				fn.Name,
				op.ID,
				payload.LeafPath,
				expected,
			)
		}
		if !active[expected] {
			return fmt.Errorf(
				"plir verifier: %s operation %s nested enum birth active leaves omit "+
					"source-bound path %q",
				fn.Name,
				op.ID,
				expected,
			)
		}
	}
	return nil
}

func collectionEnumSourceBoundPathV12(
	fn Function,
	op Operation,
	source releasecontract.ReleaseBindingV1,
) (string, bool) {
	if len(op.Outputs) != 1 || source.ID == "" || source.ValueID == "" {
		return "", false
	}
	paths := map[string]bool{}
	if path, exact := collectionEnumStagedLeafPathV12(
		op.ID,
		op.Outputs[0],
		source.ValueID,
	); exact {
		paths[path] = true
	}
	for _, value := range fn.Values {
		if value.Kind != ValueView || value.Type != source.TypeName ||
			value.Borrow != BorrowImm || value.Escape != EscapeNoEscape ||
			value.Lifetime.Owner != source.ValueID ||
			value.Provenance.Kind != ProvenanceStack ||
			value.Provenance.Root != source.ValueID {
			continue
		}
		path, exact := collectionEnumStagedLeafPathV12(
			op.ID,
			op.Outputs[0],
			value.ID,
		)
		if !exact || !collectionEnumStagedAliasV12(fn, op, value.ID, source.ValueID) {
			continue
		}
		paths[path] = true
	}
	if len(paths) != 1 {
		return "", false
	}
	for path := range paths {
		return path, true
	}
	return "", false
}

func collectionEnumStagedLeafPathV12(
	operationID string,
	root string,
	valueID string,
) (string, bool) {
	_, path, typed := strings.Cut(valueID, ":")
	staged, leaf, nested := strings.Cut(path, ".")
	prefix := root + "$overwrite"
	if !typed || !nested || leaf == "" || !strings.HasPrefix(staged, prefix) {
		return "", false
	}
	stageOrdinal, err := strconv.Atoi(strings.TrimPrefix(staged, prefix))
	if err != nil || stageOrdinal < 0 {
		return "", false
	}
	if strings.HasPrefix(operationID, "op") {
		operationOrdinal, err := strconv.Atoi(strings.TrimPrefix(operationID, "op"))
		if err != nil || stageOrdinal >= operationOrdinal {
			return "", false
		}
	}
	return leaf, true
}

func collectionEnumStagedAliasV12(
	fn Function,
	target Operation,
	viewID string,
	sourceValueID string,
) bool {
	found := 0
	for _, op := range fn.Ops {
		if op.ID == target.ID {
			break
		}
		if op.Kind != OpAssign || len(op.Outputs) != 1 ||
			!releaseOperationValueMatches(viewID, op.Outputs[0]) {
			continue
		}
		readsSource := false
		for _, input := range op.Inputs {
			readsSource = readsSource || collectionEnumInputReadsSourceV12(
				fn,
				input,
				sourceValueID,
			)
		}
		if !readsSource {
			continue
		}
		found++
	}
	return found == 1
}

func collectionEnumInputReadsSourceV12(
	fn Function,
	input string,
	sourceValueID string,
) bool {
	if releaseOperationValueMatches(sourceValueID, input) {
		return true
	}
	for _, value := range fn.Values {
		if value.Kind == ValueView && value.Borrow == BorrowImm &&
			value.Escape == EscapeNoEscape &&
			value.Lifetime.Owner == sourceValueID &&
			value.Provenance.Kind == ProvenanceStack &&
			value.Provenance.Root == sourceValueID &&
			releaseOperationValueMatches(value.ID, input) {
			return true
		}
	}
	return false
}
