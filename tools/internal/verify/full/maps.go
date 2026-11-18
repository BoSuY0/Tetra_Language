package full

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/tools/internal/verify/ledger"
)

// normalizeMaps treats a missing record as incomplete, never as a proof.
// mapsNotCollected is the reason given for every test of a run that did not
// ask for map collection.
const mapsNotCollected = "input maps are collected only on request; use verify full --maps"

func normalizeMaps(tests []string, results []MapResult) ([]MapResult, error) {
	expected := make(map[string]bool, len(tests))
	for _, id := range tests {
		if id == "" || expected[id] {
			return nil, fmt.Errorf("invalid map test inventory: %q", id)
		}
		expected[id] = true
	}
	byID := make(map[string]MapResult, len(results))
	for _, result := range results {
		if !expected[result.Test] || byID[result.Test].Test != "" ||
			(result.Partial && (!result.Recorded || result.Complete)) ||
			(result.Complete && result.Reason != "") ||
			(!result.Complete && strings.TrimSpace(result.Reason) == "") {
			return nil, fmt.Errorf("invalid map result for %q", result.Test)
		}
		byID[result.Test] = result
	}
	ordered := append([]string(nil), tests...)
	sort.Strings(ordered)
	normalized := make([]MapResult, 0, len(ordered))
	for _, id := range ordered {
		result, ok := byID[id]
		if !ok {
			result = MapResult{Test: id, Reason: "collector did not report a map"}
		}
		normalized = append(normalized, result)
	}
	return normalized, nil
}

func freshTopLevel(tests map[string]ledger.Result) ([]string, error) {
	ids := make(map[string]bool)
	for id, result := range tests {
		if result.Status != "passed" {
			continue
		}
		top := topLevelID(id)
		if top == "" {
			return nil, fmt.Errorf("cannot identify top-level test %q", id)
		}
		ids[top] = true
	}
	ordered := make([]string, 0, len(ids))
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	return ordered, nil
}

func mapSummary(results []MapResult) string {
	complete := 0
	for _, result := range results {
		if result.Complete {
			complete++
		}
	}
	return fmt.Sprintf("%d of %d complete", complete, len(results))
}

func coldMap(anchor anchorBody, id string) MapResult {
	for _, result := range anchor.MapResults {
		if result.Test == id {
			return result
		}
	}
	return MapResult{Test: id, Reason: "no cold map was recorded"}
}
