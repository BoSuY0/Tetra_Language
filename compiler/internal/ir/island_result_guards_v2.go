package ir

import "slices"

type IRIslandResultGuardKindV2 string

const (
	IRIslandResultEnumTagEqV2       IRIslandResultGuardKindV2 = "enum_tag_eq"
	IRIslandResultOptionalPresentV2 IRIslandResultGuardKindV2 = "optional_present"
)

// IRIslandResultGuardV2 addresses a discriminator in the physical result value.
// Enum guards require ExpectedOrdinal. Optional guards require a nonzero tag
// and use no ordinal. Nested predicates remain ordered outermost first.
type IRIslandResultGuardV2 struct {
	Slot            int
	Kind            IRIslandResultGuardKindV2
	ExpectedOrdinal int32
}

// CloneIslandResultPlansV2 separates emitted metadata from proof snapshots.
func CloneIslandResultPlansV2(plans []IRIslandResultPlanV2) []IRIslandResultPlanV2 {
	out := slices.Clone(plans)
	for i := range out {
		out[i].Guards = slices.Clone(plans[i].Guards)
	}
	return out
}

func EqualIslandResultPlansV2(left, right []IRIslandResultPlanV2) bool {
	return slices.EqualFunc(left, right, func(a, b IRIslandResultPlanV2) bool {
		return a.Slot == b.Slot && a.Plan == b.Plan && a.StatusSlot == b.StatusSlot &&
			slices.Equal(a.Guards, b.Guards)
	})
}

// ValidIslandResultGuardsV2 checks physical shape only. A well-formed predicate
// is not evidence that a checked producer or a lifetime proof authorizes it.
func ValidIslandResultGuardsV2(result IRIslandResultPlanV2, limit int) bool {
	seen := map[int]bool{}
	for _, guard := range result.Guards {
		if guard.Slot < 0 || guard.Slot >= limit || guard.Slot == result.Slot ||
			result.StatusSlot != 0 && guard.Slot >= result.StatusSlot || seen[guard.Slot] {
			return false
		}
		seen[guard.Slot] = true
		switch guard.Kind {
		case IRIslandResultEnumTagEqV2:
			if guard.ExpectedOrdinal < 0 {
				return false
			}
		case IRIslandResultOptionalPresentV2:
			if guard.ExpectedOrdinal != 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// IslandResultGuardsDisjointV2 proves only explicit enum-case exclusion.
// Different slots or optional-presence tests alone cannot establish exclusion.
func IslandResultGuardsDisjointV2(left, right []IRIslandResultGuardV2) bool {
	for _, a := range left {
		if a.Kind != IRIslandResultEnumTagEqV2 {
			continue
		}
		for _, b := range right {
			if b.Kind == a.Kind && a.Slot == b.Slot && a.ExpectedOrdinal != b.ExpectedOrdinal {
				return true
			}
		}
	}
	return false
}
