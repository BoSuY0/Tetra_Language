package memoryfacts

import (
	"fmt"
	"strings"
)

func validateReleaseFact(f Fact) error {
	if err := validateReleaseGuardIDs(f); err != nil {
		return err
	}
	if f.EarlyReleaseSafe &&
		(f.ReleaseDescriptorID == "" || f.ReleaseAction == "") {
		return fmt.Errorf(
			"memoryfacts: early release fact %q lacks descriptor action",
			f.ID,
		)
	}
	switch f.Claim {
	case ClaimReleaseDescriptor:
		return requireReleaseDescriptorFields(f)
	case ClaimEarlyReleaseSafe:
		if !f.EarlyReleaseSafe {
			return fmt.Errorf(
				"memoryfacts: early release fact %q lacks safety proof bit",
				f.ID,
			)
		}
		return requireReleaseDescriptorFields(f)
	case ClaimReleaseBinding:
		return requireReleaseBindingFields(f)
	case ClaimReleaseTokenBinding:
		if err := requireReleaseBindingFields(f); err != nil {
			return err
		}
		return validateReleaseTokenFact(f)
	case ClaimReleaseDropFlagBinding:
		if err := requireReleaseBindingFields(f); err != nil {
			return err
		}
		return validateReleaseDropFlagFact(f)
	case ClaimReleaseUse:
		if err := requireReleaseBindingFields(f); err != nil {
			return err
		}
		return validateReleaseUseRole(f)
	case ClaimMayRelease:
		if f.ReleaseBindingID == "" && f.ReleaseDescriptorID == "" {
			return nil
		}
		if f.ReleaseBindingID == "" || f.ReleaseDescriptorID == "" ||
			f.ReleaseAction == "" {
			return fmt.Errorf(
				"memoryfacts: release operation fact %q has partial contract",
				f.ID,
			)
		}
	}
	return nil
}

func validateReleaseUseRole(f Fact) error {
	if f.ReleaseLeafPath != "" && f.ReleaseUseRole != "drop" {
		return fmt.Errorf("memoryfacts: leaf-scoped release use requires drop")
	}
	switch f.ReleaseUseRole {
	case "produce", "consume", "transfer", "drop":
		return nil
	default:
		return fmt.Errorf(
			"memoryfacts: release-use fact %q has unknown role %q",
			f.ID,
			f.ReleaseUseRole,
		)
	}
}

func validateReleaseGuardIDs(f Fact) error {
	seen := map[string]struct{}{}
	for _, guardID := range f.ReleaseGuardIDs {
		guardID = strings.TrimSpace(guardID)
		if guardID == "" {
			return fmt.Errorf(
				"memoryfacts: release fact %q has empty guard ID",
				f.ID,
			)
		}
		if _, duplicate := seen[guardID]; duplicate {
			return fmt.Errorf(
				"memoryfacts: release fact %q duplicates guard %q",
				f.ID,
				guardID,
			)
		}
		seen[guardID] = struct{}{}
	}
	return nil
}

func requireReleaseDescriptorFields(f Fact) error {
	if f.ReleaseDescriptorID == "" || f.ReleaseAction == "" {
		return fmt.Errorf(
			"memoryfacts: release descriptor fact %q lacks descriptor action",
			f.ID,
		)
	}
	if f.ReleaseBindingID != "" {
		return fmt.Errorf(
			"memoryfacts: descriptor-only fact %q names binding %q",
			f.ID,
			f.ReleaseBindingID,
		)
	}
	return validateReleaseAction(f)
}

func requireReleaseBindingFields(f Fact) error {
	if f.FunctionID == "" || f.ReleaseBindingID == "" ||
		f.ReleaseBindingDigest == "" || f.ReleaseDescriptorID == "" ||
		f.ReleaseValueID == "" || f.ReleaseBirthID == "" ||
		f.ReleaseAction == "" {
		return fmt.Errorf(
			"memoryfacts: release binding fact %q has incomplete identity",
			f.ID,
		)
	}
	return validateReleaseAction(f)
}

func validateReleaseAction(f Fact) error {
	switch f.ReleaseAction {
	case "children", "release_allocation", "release_island", "runtime_builtin":
		return nil
	default:
		return fmt.Errorf(
			"memoryfacts: release fact %q has unknown action %q",
			f.ID,
			f.ReleaseAction,
		)
	}
}

func validateReleaseTokenFact(f Fact) error {
	if f.ReleaseTokenOrdinal == nil || f.ReleaseTokenValueID == "" {
		return fmt.Errorf(
			"memoryfacts: release token fact %q lacks token identity",
			f.ID,
		)
	}
	switch f.ReleaseAllocationKind {
	case "alloc_intent":
		if f.ReleaseAllocationValueID == "" {
			return fmt.Errorf(
				"memoryfacts: release token fact %q lacks allocation value",
				f.ID,
			)
		}
	case "inherited_token":
		if f.ReleaseAllocationValueID != "" {
			return fmt.Errorf(
				"memoryfacts: inherited release token fact %q names allocation",
				f.ID,
			)
		}
	default:
		return fmt.Errorf(
			"memoryfacts: release token fact %q has unknown allocation kind %q",
			f.ID,
			f.ReleaseAllocationKind,
		)
	}
	return nil
}

func validateReleaseDropFlagFact(f Fact) error {
	if f.ReleaseDropFlagID == "" || f.ReleaseDropFlagMode == "" {
		return fmt.Errorf(
			"memoryfacts: release drop-flag fact %q lacks flag identity",
			f.ID,
		)
	}
	switch f.ReleaseDropFlagMode {
	case "bitset":
		if f.ReleaseDropFlagStateValueID == "" ||
			f.ReleaseDropFlagWordIndex == nil ||
			f.ReleaseDropFlagBitIndex == nil ||
			*f.ReleaseDropFlagBitIndex >= 64 {
			return fmt.Errorf(
				"memoryfacts: bitset release flag fact %q lacks valid state bit",
				f.ID,
			)
		}
	case "always_set", "always_clear":
		if f.ReleaseDropFlagStateValueID != "" ||
			f.ReleaseDropFlagWordIndex != nil ||
			f.ReleaseDropFlagBitIndex != nil {
			return fmt.Errorf(
				"memoryfacts: constant release flag fact %q carries bitset state",
				f.ID,
			)
		}
	default:
		return fmt.Errorf(
			"memoryfacts: release drop-flag fact %q has unknown mode %q",
			f.ID,
			f.ReleaseDropFlagMode,
		)
	}
	return nil
}
