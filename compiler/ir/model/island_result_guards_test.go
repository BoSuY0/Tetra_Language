package ir

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestIslandResultGuardsCloneAndJSONV2(t *testing.T) {
	base := []IRIslandResultPlanV2{{Slot: 1, Plan: IRReleasePlanRefV1{PlanID: "owner"}}}
	before, err := json.Marshal(base)
	if err != nil || strings.Contains(string(before), "Guards") {
		t.Fatalf("absent guard changed serialization: %s, %v", before, err)
	}
	base[0].Guards = []IRIslandResultGuardV2{{Slot: 0, Kind: IRIslandResultEnumTagEqV2}}
	copy := CloneIslandResultPlansV2(base)
	if !EqualIslandResultPlansV2(base, copy) {
		t.Fatal("clone differs")
	}
	copy[0].Guards[0].ExpectedOrdinal = 1
	copy[0].Plan.PlanID = "other"
	if base[0].Guards[0].ExpectedOrdinal != 0 || base[0].Plan.PlanID != "owner" ||
		EqualIslandResultPlansV2(base, copy) {
		t.Fatal("copied authority changed its source")
	}
	after, err := json.Marshal(base)
	if err != nil || !strings.Contains(string(after), "Guards") || string(after) == string(before) {
		t.Fatalf("guard absent from serialization: %s, %v", after, err)
	}
}

func TestIslandResultGuardsShapeV2(t *testing.T) {
	for _, test := range []struct {
		name   string
		guard  IRIslandResultGuardV2
		status int
		want   bool
	}{
		{"enum-zero", IRIslandResultGuardV2{Kind: IRIslandResultEnumTagEqV2}, 0, true},
		{"optional", IRIslandResultGuardV2{Slot: 2, Kind: IRIslandResultOptionalPresentV2}, 0, true},
		{"negative-slot", IRIslandResultGuardV2{Slot: -1, Kind: IRIslandResultEnumTagEqV2}, 0, false},
		{"outside-result", IRIslandResultGuardV2{Slot: 3, Kind: IRIslandResultEnumTagEqV2}, 0, false},
		{"owner-slot", IRIslandResultGuardV2{Slot: 1, Kind: IRIslandResultEnumTagEqV2}, 0, false},
		{"status-slot", IRIslandResultGuardV2{Slot: 2, Kind: IRIslandResultEnumTagEqV2}, 2, false},
		{"unknown", IRIslandResultGuardV2{Kind: "unknown"}, 0, false},
		{"negative-case", IRIslandResultGuardV2{
			Kind: IRIslandResultEnumTagEqV2, ExpectedOrdinal: -1}, 0, false},
		{"optional-ordinal", IRIslandResultGuardV2{
			Kind: IRIslandResultOptionalPresentV2, ExpectedOrdinal: 1}, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := IRIslandResultPlanV2{Slot: 1, StatusSlot: test.status,
				Guards: []IRIslandResultGuardV2{test.guard}}
			if got := ValidIslandResultGuardsV2(result, 3); got != test.want {
				t.Fatalf("valid = %v, want %v", got, test.want)
			}
			result.Guards = append(result.Guards, test.guard)
			if ValidIslandResultGuardsV2(result, 3) {
				t.Fatal("repeated discriminator accepted")
			}
		})
	}
}

func TestIslandResultGuardsRequireRealCaseExclusionV2(t *testing.T) {
	left := []IRIslandResultGuardV2{{Slot: 0, Kind: IRIslandResultEnumTagEqV2}}
	right := []IRIslandResultGuardV2{{Slot: 0, Kind: IRIslandResultEnumTagEqV2, ExpectedOrdinal: 1}}
	if !IslandResultGuardsDisjointV2(left, right) {
		t.Fatal("different cases of the same tag overlap")
	}
	if IslandResultGuardsDisjointV2(left, left) || IslandResultGuardsDisjointV2(nil, right) {
		t.Fatal("unconditional or equal predicates claimed exclusion")
	}
	right[0].Slot = 2
	if IslandResultGuardsDisjointV2(left, right) {
		t.Fatal("different discriminants claimed exclusion")
	}
	right[0] = IRIslandResultGuardV2{Slot: 0, Kind: IRIslandResultOptionalPresentV2}
	if IslandResultGuardsDisjointV2(left, right) {
		t.Fatal("unrelated guard kinds claimed exclusion")
	}
}
