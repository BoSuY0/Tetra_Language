package main

import (
	"fmt"
	"strings"
)

func validateIslandsDebugTrapEvidence(cases []smokeCaseReport) error {
	const trapName = "islands_overflow"
	for _, c := range cases {
		if c.Name != trapName {
			continue
		}
		if c.SrcPath != "examples/memory/islands/islands_overflow.tetra" {
			return fmt.Errorf(
				("islands_debug trap case %s src_path = %q, want " +
					"examples/memory/islands/islands_overflow.tetra"),
				trapName,
				c.SrcPath,
			)
		}
		if c.ExpectedExit == 0 {
			return fmt.Errorf("islands_debug trap case %s expected_exit must be non-zero", trapName)
		}
		if !c.Ran {
			return fmt.Errorf("islands_debug trap case %s did not run", trapName)
		}
		if c.ActualExit == nil {
			return fmt.Errorf("islands_debug trap case %s missing actual_exit", trapName)
		}
		if !c.Pass {
			return fmt.Errorf("islands_debug trap case %s did not pass", trapName)
		}
		if *c.ActualExit != c.ExpectedExit {
			return fmt.Errorf(
				"islands_debug trap case %s actual_exit = %d, want %d",
				trapName,
				*c.ActualExit,
				c.ExpectedExit,
			)
		}
		return nil
	}
	return fmt.Errorf("islands_debug smoke report missing runtime trap case %s", trapName)
}

type requiredIslandsDebugScope struct {
	status   string
	caseName string
	srcPath  string
}

var requiredIslandsDebugScopes = map[string]requiredIslandsDebugScope{
	"double_free":    {status: "static_only_nonclaim"},
	"use_after_free": {status: "static_only_nonclaim"},
	"stale_epoch":    {status: "static_only_nonclaim"},
	"wrong_island":   {status: "static_only_nonclaim"},
	"overflow_trap": {
		status:   "live_trap",
		caseName: "islands_overflow",
		srcPath:  "examples/memory/islands/islands_overflow.tetra",
	},
}

var requiredIslandsDebugScopeOrder = []string{
	"double_free",
	"use_after_free",
	"stale_epoch",
	"wrong_island",
	"overflow_trap",
}

func validateIslandsDebugScopeEvidence(cases []smokeCaseReport, rows []islandsDebugScopeRow) error {
	byCase := make(map[string]smokeCaseReport, len(cases))
	for _, c := range cases {
		byCase[c.Name] = c
	}
	seen := make(map[string]islandsDebugScopeRow, len(rows))
	for _, row := range rows {
		if err := validateIslandsDebugScopeRow(row, byCase, seen); err != nil {
			return err
		}
		seen[row.Name] = row
	}
	for _, name := range requiredIslandsDebugScopeOrder {
		if _, ok := seen[name]; !ok {
			return fmt.Errorf("islands_debug scope missing %s evidence row", name)
		}
	}
	return nil
}

func validateIslandsDebugScopeRow(
	row islandsDebugScopeRow,
	byCase map[string]smokeCaseReport,
	seen map[string]islandsDebugScopeRow,
) error {
	if strings.TrimSpace(row.Name) == "" {
		return fmt.Errorf("islands_debug scope row missing name")
	}
	spec, ok := requiredIslandsDebugScopes[row.Name]
	if !ok {
		return fmt.Errorf(
			"islands_debug scope row %q is not a supported scoped sanitizer evidence row",
			row.Name,
		)
	}
	if _, exists := seen[row.Name]; exists {
		return fmt.Errorf("duplicate islands_debug scope row %s", row.Name)
	}
	if row.Status != spec.status {
		return fmt.Errorf(
			"islands_debug scope row %s status = %q, want %q",
			row.Name,
			row.Status,
			spec.status,
		)
	}
	if strings.TrimSpace(row.Evidence) == "" {
		return fmt.Errorf("islands_debug scope row %s missing evidence", row.Name)
	}
	if strings.TrimSpace(row.Reason) == "" {
		return fmt.Errorf("islands_debug scope row %s missing reason", row.Name)
	}
	switch spec.status {
	case "live_trap":
		return validateLiveIslandsDebugScopeRow(row, spec, byCase)
	case "static_only_nonclaim":
		return validateStaticOnlyIslandsDebugScopeRow(row)
	default:
		return nil
	}
}

func validateLiveIslandsDebugScopeRow(
	row islandsDebugScopeRow,
	spec requiredIslandsDebugScope,
	byCase map[string]smokeCaseReport,
) error {
	if row.CaseName != spec.caseName || row.SrcPath != spec.srcPath {
		return fmt.Errorf(
			"islands_debug live scope row %s must reference %s at %s",
			row.Name,
			spec.caseName,
			spec.srcPath,
		)
	}
	c, ok := byCase[spec.caseName]
	if !ok {
		return fmt.Errorf(
			"islands_debug live scope row %s references missing case %s",
			row.Name,
			spec.caseName,
		)
	}
	if !c.Ran || c.ActualExit == nil || !c.Pass || *c.ActualExit == 0 {
		return fmt.Errorf(
			"islands_debug live scope row %s requires ran/pass/non-zero trap evidence from %s",
			row.Name,
			spec.caseName,
		)
	}
	return nil
}

func validateStaticOnlyIslandsDebugScopeRow(row islandsDebugScopeRow) error {
	reason := strings.ToLower(row.Reason)
	if !strings.Contains(reason, "static") || !strings.Contains(reason, "no live") ||
		!strings.Contains(reason, "claimed") {
		return fmt.Errorf(
			"islands_debug static-only scope row %s must explain static-only nonclaim status",
			row.Name,
		)
	}
	return nil
}
