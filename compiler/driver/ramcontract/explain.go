package ramcontract

import (
	"fmt"
	"sort"
	"strings"
)

// FormatExplanation renders developer-facing text from an already validated
// RAM contract report. The JSON report remains the canonical artifact.
func FormatExplanation(report Report) (string, error) {
	if err := ValidateReport(report); err != nil {
		return "", fmt.Errorf("validate RAM contract report before explanation: %w", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "RAM contract explanation\n")
	fmt.Fprintf(&b, "JSON reports remain canonical; this text summarizes validated RAM evidence for developer action.\n")
	fmt.Fprintf(&b, "target=%s artifact_grade=%s rows=%d heap_rows=%d copy_rows=%d unbounded_rows=%d budget_bytes=%d\n",
		report.Target,
		report.Summary.ArtifactGrade,
		report.Summary.RowCount,
		report.Summary.HeapRows,
		report.Summary.CopyRows,
		report.Summary.UnboundedRows,
		report.Summary.BudgetBytes,
	)

	writeFunctionGrades(&b, report)
	writeRAMRows(&b, "RAM rows", report.Rows)
	writeFilteredRows(&b, "Heap blockers", report.Rows, func(row Row) bool {
		return isHeapPlacement(row.Placement)
	})
	writeFilteredRows(&b, "Copy blockers", report.Rows, func(row Row) bool {
		return isCopyIntent(row.Intent)
	})
	writeMemoryStatusRows(&b, report.Rows)
	return b.String(), nil
}

func writeFunctionGrades(b *strings.Builder, report Report) {
	b.WriteString("\nFunction grades\n")
	functions := append([]FunctionRow(nil), report.Functions...)
	if len(functions) == 0 {
		functions = SummarizeFunctions(report.Rows)
	}
	sort.Slice(functions, func(i, j int) bool {
		return functions[i].Function < functions[j].Function
	})
	if len(functions) == 0 {
		b.WriteString("- none\n")
		return
	}
	for _, fn := range functions {
		fmt.Fprintf(b, "- function=%s grade=%s rows=%d heap_rows=%d copy_rows=%d budget_bytes=%d\n",
			defaultString(fn.Function, "<unknown>"),
			fn.Grade,
			fn.RowCount,
			fn.HeapRows,
			fn.CopyRows,
			fn.BudgetBytes,
		)
	}
}

func writeRAMRows(b *strings.Builder, title string, rows []Row) {
	b.WriteString("\n" + title + "\n")
	if len(rows) == 0 {
		b.WriteString("- none\n")
		return
	}
	for _, row := range rows {
		writeActionableRow(b, row)
	}
}

func writeFilteredRows(b *strings.Builder, title string, rows []Row, keep func(Row) bool) {
	b.WriteString("\n" + title + "\n")
	wrote := false
	for _, row := range rows {
		if !keep(row) {
			continue
		}
		writeActionableRow(b, row)
		wrote = true
	}
	if !wrote {
		b.WriteString("- none\n")
	}
}

func writeMemoryStatusRows(b *strings.Builder, rows []Row) {
	b.WriteString("\nMemory status\n")
	wrote := false
	for _, row := range rows {
		status := memoryStatus(row)
		if status != "unknown_evidence" && status != "unsafe_exposure" {
			continue
		}
		writeActionableRow(b, row)
		wrote = true
	}
	if !wrote {
		b.WriteString("- no unknown or unsafe rows\n")
	}
}

func writeActionableRow(b *strings.Builder, row Row) {
	fmt.Fprintf(b, "- function=%s site=%s intent=%s placement=%s grade=%s validation=%s memory_status=%s proof_ids=%s blockers=%s",
		defaultString(row.Function, "<unknown>"),
		defaultString(row.SiteID, "<unknown>"),
		row.Intent,
		row.Placement,
		row.ContractGrade,
		row.ValidationStatus,
		memoryStatus(row),
		joinOrNone(row.ProofIDs),
		joinOrNone(row.Blockers),
	)
	if strings.TrimSpace(row.CopyReason) != "" {
		fmt.Fprintf(b, " copy_reason=%s", strings.TrimSpace(row.CopyReason))
	}
	fmt.Fprintf(b, " next_fix=%s\n", nextFix(row))
}

func joinOrNone(values []string) string {
	if len(values) == 0 {
		return "<none>"
	}
	return strings.Join(values, ",")
}

func memoryStatus(row Row) string {
	if row.EscapeStatus == EscapeUnsafe || hasBlocker(row.Blockers, "unsafe_exposure") || row.Placement == PlacementExternal {
		return "unsafe_exposure"
	}
	if row.EscapeStatus == EscapeUnknown || row.ValidationStatus == ValidationUnknown || hasUnknownBlocker(row.Blockers) {
		return "unknown_evidence"
	}
	if row.ValidationStatus == ValidationRejected || row.Placement == PlacementRejected {
		return "rejected"
	}
	if row.ValidationStatus == ValidationConservative {
		return "conservative_evidence"
	}
	return "validated"
}

func hasUnknownBlocker(blockers []string) bool {
	for _, blocker := range blockers {
		if strings.Contains(strings.ToLower(blocker), "unknown") {
			return true
		}
	}
	return false
}

func hasBlocker(blockers []string, want string) bool {
	for _, blocker := range blockers {
		if strings.EqualFold(strings.TrimSpace(blocker), want) {
			return true
		}
	}
	return false
}

func nextFix(row Row) string {
	switch {
	case memoryStatus(row) == "unsafe_exposure":
		return "remove unsafe exposure or add a narrow external-pointer contract with compiler-owned evidence"
	case memoryStatus(row) == "unknown_evidence":
		return "add bounded-size and escape evidence, or keep the conservative RAM blocker"
	case row.ValidationStatus == ValidationRejected || row.Placement == PlacementRejected:
		return "fix rejected allocation or copy evidence before enforcing this RAM contract"
	case isCopyIntent(row.Intent):
		return "use borrow/window where ownership permits, copy_into a caller-owned destination, or keep the copy reason documented"
	case isHeapPlacement(row.Placement):
		return "keep the allocation owned in the function, move ownership into a region/island, or keep the heap blocker documented"
	case row.ValidationStatus == ValidationConservative:
		return "add compiler-owned placement proof or keep the conservative blocker"
	default:
		return "no RAM action required; keep source fact and proof evidence current"
	}
}
