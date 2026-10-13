package lower

import (
	"strings"

	"tetra_language/compiler/internal/plir"
)

// Resolve the immediately preceding root from the checked release operation
// at this assignment's source. The transfer use identifies the scratch owner,
// so it cannot select the preceding root generation.
func (f *canonicalReleaseFunction) nestedIslandActivePriorRootV4(
	birth plir.Operation,
) (canonicalReleaseBinding, plir.Operation, string, bool) {
	if birth.Kind != plir.OpAssign || birth.Note != "local assignment" ||
		len(birth.ReleaseUses) != 2 ||
		birth.ReleaseUses[0].Role != plir.ReleaseUseTransfer ||
		birth.ReleaseUses[1].Role != plir.ReleaseUseProduce {
		return canonicalReleaseBinding{}, plir.Operation{}, "", false
	}
	var drop plir.Operation
	for _, op := range f.operations {
		if op.Kind != plir.OpRelease || op.Source != birth.Source ||
			op.Block != birth.Block ||
			len(op.ReleaseUses) != 1 ||
			op.ReleaseUses[0].Role != plir.ReleaseUseDrop {
			continue
		}
		if drop.ID != "" {
			return canonicalReleaseBinding{}, plir.Operation{}, "", false
		}
		drop = op
	}
	if drop.ID == "" {
		return canonicalReleaseBinding{}, plir.Operation{}, "", false
	}
	previous, found := f.bindings[drop.ReleaseUses[0].BindingID]
	if !found || previous.binding.BirthID == "" {
		return canonicalReleaseBinding{}, plir.Operation{}, "", false
	}
	previousBirthID := strings.TrimSuffix(previous.binding.BirthID, ":output:0")
	previousBirth, found := f.operations[previousBirthID]
	if !found || previousBirthID == previous.binding.BirthID ||
		previousBirth.ID == birth.ID || previousBirth.Source == birth.Source {
		return canonicalReleaseBinding{}, plir.Operation{}, "", false
	}
	return previous, previousBirth, drop.ID, true
}
