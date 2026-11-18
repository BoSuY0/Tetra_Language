package lower

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

// addThrowingOwnedErrorPropagatedSummaryV13 records the propagated error slot
// for an authenticated scalar frame or relay. The summary carries no new
// authority: the callee's CallABI v3 error token moves with the error value.
func addThrowingOwnedErrorPropagatedSummaryV13(
	checked *semantics.CheckedProgram,
	summaries map[string]ownedThrowSummary,
	fn semantics.CheckedFunc,
) bool {
	if _, exists := summaries[fn.Name]; exists {
		return false
	}
	errorSlot, supported := semantics.ThrowingOwnedErrorStorageSlotV12(
		fn.ThrowsType, checked.Types,
	)
	if !supported || errorSlot < 0 {
		return false
	}
	summaries[fn.Name] = ownedThrowSummary{
		errorSlot: errorSlot,
		layoutID: fmt.Sprintf(
			"layout:throw:%s:propagated-slot%d", fn.Name, errorSlot,
		),
		domain:      ir.IROwnershipDomainHeap,
		releaseKind: ir.IRReleaseKindLinuxMmap,
	}
	return true
}

// refineThrowingOwnedErrorRelaySummariesV13 adds relay frames in dependency
// order: a relay gains a summary only after the frame or relay it tries has one.
func refineThrowingOwnedErrorRelaySummariesV13(
	checked *semantics.CheckedProgram,
	summaries map[string]ownedThrowSummary,
	frameNames map[string]bool,
) map[string]ownedThrowSummary {
	if len(frameNames) == 0 {
		return summaries
	}
	callees := make(map[string]bool, len(frameNames))
	for name := range frameNames {
		callees[name] = true
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range checked.Funcs {
			if callees[fn.Name] || !semantics.CheckedThrowingOwnedErrorRelayV13(
				fn, checked.FuncSigs, checked.Types, callees,
			) {
				continue
			}
			if addThrowingOwnedErrorPropagatedSummaryV13(checked, summaries, fn) {
				callees[fn.Name] = true
				changed = true
			}
		}
	}
	return summaries
}
