package command

import (
	"path"
	"strings"
)

// checkReportRegistry compares the frozen report rows with the graph-derived
// row list, the terminal-proof rule and the task I/O producers.
func (ctx *reconcileContext) checkReportRegistry() {
	registry := ctx.reports
	want := ctx.expect.RowLocators
	if registry.Schema != actorReportRegistrySchemaV1 || registry.RegistryID == "" ||
		registry.Target != ctx.tasks.Target {
		ctx.issues.add(
			reconReportHeader,
			"report registry schema/id/target %q/%q/%q do not match %s/%s",
			registry.Schema,
			registry.RegistryID,
			registry.Target,
			actorReportRegistrySchemaV1,
			ctx.tasks.Target,
		)
	}
	if registry.RowCount != len(want) || len(registry.Rows) != len(want) {
		ctx.issues.add(
			reconReportHeader,
			"report registry row_count %d with %d rows, graph freezes exactly %d rows",
			registry.RowCount,
			len(registry.Rows),
			len(want),
		)
	}
	compat := registry.Compatibility
	if isNotFalse(compat.FourteenRowProjection) || isNotFalse(compat.HiddenSupportRegistry) ||
		isNotFalse(registry.RowSetAuthority.GeneratedRegistryIsAuthority) {
		ctx.issues.add(
			reconReportHeader,
			"fourteen-row projection, hidden support registry and generated authority "+
				"must all be explicitly false",
		)
	}
	locators := make([]string, 0, len(registry.Rows))
	for _, row := range registry.Rows {
		locators = append(locators, row.Locator)
	}
	ctx.classifyRows(locators, want)
	if registry.OrderDomain != actorReportOrderDomainV1 {
		ctx.issues.add(reconRowOrderDigest, "order_domain is %q", registry.OrderDomain)
	}
	if expected := actorReportOrderDigest(want); registry.OrderSHA256 != expected {
		ctx.issues.add(
			reconRowOrderDigest,
			"order_sha256 is %s, graph row order digests to %s",
			registry.OrderSHA256,
			expected,
		)
	}
	if listed := actorReportOrderDigest(locators); listed != registry.OrderSHA256 {
		ctx.issues.add(
			reconRowOrderDigest,
			"listed rows digest to %s, order_sha256 pins %s",
			listed,
			registry.OrderSHA256,
		)
	}
	ids := map[string]bool{}
	for index, row := range registry.Rows {
		ctx.checkReportSequence("report row", "ACTOR-REPORT-%02d", index, actorRegistryReport{
			ID:    row.ID,
			Index: row.Index,
		})
		if ids[row.ID] {
			ctx.issues.add(reconRowDuplicated, "report row id %s is duplicated", row.ID)
		}
		ids[row.ID] = true
		ctx.checkRowRole(index, row)
		if strings.TrimSpace(row.ContractEvidenceClass) == "" {
			ctx.issues.add(reconTaskFieldMissing, "report row %d has no contract evidence class",
				index+1)
		}
		ctx.checkReportProducer("report row "+row.Locator, actorRegistryReport{
			DAGConsumerTaskIDs: row.DAGConsumerTaskIDs,
			Locator:            row.Locator,
			OwnerTaskID:        row.OwnerTaskID,
			ProducerCommandID:  row.ProducerCommandID,
			SchemaID:           row.SchemaID,
			ValidatorCommandID: row.ValidatorCommandID,
		})
	}
	ctx.checkTerminalRule()
}

// classifyRows names omitted, duplicated, substituted and reordered rows.
func (ctx *reconcileContext) classifyRows(got, want []string) {
	wanted := map[string]bool{}
	for _, locator := range want {
		wanted[locator] = true
	}
	counts := map[string]int{}
	var common []string
	for index, locator := range got {
		counts[locator]++
		switch {
		case counts[locator] == 2:
			ctx.issues.add(reconRowDuplicated, "report row %s is listed more than once", locator)
		case counts[locator] > 2:
		case !wanted[locator]:
			ctx.issues.add(
				reconRowSubstituted,
				"report row %d %s is not a graph-frozen row",
				index+1,
				locator,
			)
		default:
			common = append(common, locator)
		}
	}
	var wantCommon []string
	for index, locator := range want {
		if counts[locator] == 0 {
			ctx.issues.add(reconRowOmitted, "graph row %d %s is omitted", index+1, locator)
			continue
		}
		wantCommon = append(wantCommon, locator)
	}
	if !equalStrings(common, wantCommon) {
		ctx.issues.add(
			reconRowReordered,
			"report rows are not in the graph-frozen order",
		)
	}
}

func (ctx *reconcileContext) checkRowRole(index int, row actorReportRow) {
	terminal := ctx.expect.TerminalIndex
	position := index + 1
	isTerminalLocator := strings.Contains(path.Base(row.Locator), "terminal-proof")
	isTerminalRole := row.Role == ctx.expect.TerminalRole ||
		row.EvidenceClass == ctx.expect.TerminalClass
	if position != terminal {
		if isTerminalLocator || isTerminalRole {
			ctx.issues.add(
				reconTerminalMisplaced,
				"terminal proof %s (%s/%s) is at row %d, graph allows it only at row %d",
				row.Locator,
				row.Role,
				row.EvidenceClass,
				position,
				terminal,
			)
		} else if row.Role != ctx.expect.OtherRole || row.EvidenceClass != ctx.expect.OtherRole {
			ctx.issues.add(
				reconRowRole,
				"report row %d role/class %s/%s, want %s",
				position,
				row.Role,
				row.EvidenceClass,
				ctx.expect.OtherRole,
			)
		}
		return
	}
	if row.Role != ctx.expect.TerminalRole || row.EvidenceClass != ctx.expect.TerminalClass {
		ctx.issues.add(
			reconTerminalPromotable,
			"terminal row %d role/class %s/%s, graph requires %s/%s",
			position,
			row.Role,
			row.EvidenceClass,
			ctx.expect.TerminalRole,
			ctx.expect.TerminalClass,
		)
	}
}

func (ctx *reconcileContext) checkTerminalRule() {
	rule := ctx.reports.TerminalRule
	terminal := ctx.expect.TerminalIndex
	locator := ""
	if terminal >= 1 && terminal <= len(ctx.expect.RowLocators) {
		locator = ctx.expect.RowLocators[terminal-1]
	}
	owner := ""
	if terminal >= 1 && terminal <= len(ctx.reports.Rows) {
		owner = ctx.reports.Rows[terminal-1].OwnerTaskID
	}
	if rule.Index != terminal || rule.Locator != locator {
		ctx.issues.add(
			reconTerminalMisplaced,
			"terminal_rule names row %d %s, graph freezes row %d %s",
			rule.Index,
			rule.Locator,
			terminal,
			locator,
		)
	}
	if rule.Role != ctx.expect.TerminalRole || rule.EvidenceClass != ctx.expect.TerminalClass ||
		isNotFalse(rule.SyntheticFullMaskPromotes) || rule.OwnerTaskID != owner ||
		owner == "" || owner != ctx.expect.TerminalOwner {
		ctx.issues.add(
			reconTerminalPromotable,
			"terminal_rule must stay %s/%s owned by %q (row owner %q) with synthetic "+
				"promotion false",
			ctx.expect.TerminalRole,
			ctx.expect.TerminalClass,
			ctx.expect.TerminalOwner,
			owner,
		)
	}
	ctx.checkFullMaskTasks(rule.PromotionRequiresRealFullMask)
}

// checkFullMaskTasks requires the terminal rule to name exactly the real
// full-mask tasks that the graph's promotion text names, each once.
func (ctx *reconcileContext) checkFullMaskTasks(listed []string) {
	want := ctx.expect.FullMaskTasks
	if len(listed) == 0 {
		ctx.issues.add(reconTerminalPromotable, "terminal_rule names no real full-mask tasks")
	}
	wanted := map[string]bool{}
	for _, id := range want {
		wanted[id] = true
	}
	seen := map[string]bool{}
	for _, id := range listed {
		switch {
		case seen[id]:
			ctx.issues.add(reconTerminalPromotable, "terminal_rule full-mask task %s is duplicated",
				id)
		case ctx.graphByID[id] == nil:
			ctx.issues.add(reconTerminalPromotable, "terminal_rule task %s is not in the graph", id)
		case !wanted[id]:
			ctx.issues.add(
				reconTerminalPromotable,
				"terminal_rule full-mask task %s is not named by graph task %s",
				id,
				ctx.expect.TerminalRuleTaskID,
			)
		}
		seen[id] = true
	}
	for _, id := range want {
		if !seen[id] {
			ctx.issues.add(
				reconTerminalPromotable,
				"terminal_rule omits full-mask task %s named by graph task %s",
				id,
				ctx.expect.TerminalRuleTaskID,
			)
		}
	}
}

func isNotFalse(value *bool) bool {
	return value == nil || *value
}
