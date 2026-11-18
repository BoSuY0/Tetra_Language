package structuredcontractsv1

import (
	"strings"
)

// RejectedAlternativeV1 records one roadmap alternative and the stable code
// that rejects it.
type RejectedAlternativeV1 struct {
	Rule        string `json:"rule"`
	Alternative string `json:"alternative"`
	Code        string `json:"code"`
}

func rejectedAlternativesV1() []RejectedAlternativeV1 {
	return []RejectedAlternativeV1{
		{"1,2", "8,192-row process-global scope pool", "R2_GLOBAL_POOL"},
		{"2", "262,144 Kernel binding rows", "R2_BINDING_ROWS"},
		{"2", "33,280-entry descriptor index", "R2_INDEX_33280"},
		{"1,2", "generic SCOPE waiter", "R2_SCOPE_WAITER"},
		{"1,2", "TERMINAL_NOTIFIED single-axis terminal state", "R2_SINGLE_AXIS"},
		{"1,2", "adjacent state-owner sidecar record", "R2_STATE_OWNER_SIDECAR"},
		{"1,2", "local binding substitution", "R2_LOCAL_BINDING"},
		{"1,2", "per-scope ordinary TIMER deadline descriptor", "R2_TIMER_DEADLINE"},
		{"1", "second Actor waiter or ticket", "R1_SECOND_WAITER"},
		{"1", "layout inferred from aggregate digests", "R1_DIGEST_INFERRED_LAYOUT"},
		{"4", "TASK_JOIN with zero or mixed target identity", "R4_JOIN_IDENTITY"},
		{"4", "TASK_SCOPE with zero or mixed target identity", "R4_SCOPE_IDENTITY"},
		{"4", "MAILBOX with a nonzero target", "R4_MAILBOX"},
		{"4", "foreign join-payload access", "R4_FOREIGN_JOIN_PAYLOAD"},
		{"4", "scope-row physical Actor waiter", "R4_SCOPE_ROW_WAITER"},
	}
}

// selectedKernelRowsV1 returns the Kernel rows the structured contract consumes.
func selectedKernelRowsV1(rows []string) []string {
	var selected []string
	for _, row := range rows {
		if strings.HasPrefix(row, "KernelScopeBinding") ||
			strings.HasPrefix(row, "KernelScopeOperationBindingV1|") ||
			strings.HasPrefix(row, "KernelDeadline") || strings.HasPrefix(row, "ScopeRefV1|") ||
			strings.HasPrefix(row, "ScopeRefOwnerMajorInvariantV1|") {
			selected = append(selected, row)
		}
	}
	return selected
}

func isOrdinaryTimerV1(row string) bool {
	for _, marker := range []string{
		"TIMER=", "|TIMER|", "ordinary_TIMER", "Reactor_TIMER", "TIMER_descriptor",
	} {
		if strings.Contains(row, marker) {
			return true
		}
	}
	return strings.HasSuffix(row, "|TIMER")
}

func checkRejectedAlternativesV1(d *DerivedV1, _ BlocksV1, _ PinsV1) error {
	compat, err := uniqueRowV1(d.StructuredRows, "compatibility|global_8192_scope_pool=")
	if err != nil {
		return err
	}
	parts := strings.Split(compat, "|")
	if len(parts) != 4 {
		return rejectV1("R3_ROW", "compatibility row %q", compat)
	}
	if parts[1] != "global_8192_scope_pool=false" {
		return rejectV1("R2_GLOBAL_POOL", "compatibility row %q", compat)
	}
	if parts[2] != "scope_waiter=false" || parts[3] != "WAIT_SCOPE=false" {
		return rejectV1("R2_SCOPE_WAITER", "compatibility row %q", compat)
	}
	for _, row := range d.StructuredRows {
		if strings.Contains(row, "TERMINAL_NOTIFIED") {
			return rejectV1("R2_SINGLE_AXIS", "single-axis terminal row %q", row)
		}
		if isOrdinaryTimerV1(row) {
			return rejectV1("R2_TIMER_DEADLINE", "ordinary TIMER deadline row %q", row)
		}
	}
	for _, row := range selectedKernelRowsV1(d.KernelRows) {
		if isOrdinaryTimerV1(row) {
			return rejectV1("R2_TIMER_DEADLINE", "ordinary TIMER deadline row %q", row)
		}
	}
	required := []struct{ code, row string }{
		{"R1_SECOND_WAITER", "KernelDeadlineServiceOwnershipV1|no_scope_pointer|" +
			"no_public_descriptor|no_second_thread_reactor_waiter_ticket"},
		{"R1_SECOND_WAITER", "coordinator_wait_word|owner_IDLE_matching_generation_then_" +
			"clear_target|no_second_scheduler|substitution_fail_stop"},
		{"R2_LOCAL_BINDING", "scope_io_binding|descriptor_reuse_only_after_binding_" +
			"FREE_or_RETIRED"},
		{"R2_LOCAL_BINDING", "scope_io_binding|reserve_receipt_revalidate_BINDING_" +
			"fill_link_BOUND_then_submit"},
		{"R2_LOCAL_BINDING", "KernelScopeBindingOwnershipV1|auxiliary_Kernel_bytes_only|" +
			"CPU_consume_unlink_release_receipt_then_reuse"},
	}
	all := append(append([]string(nil), d.StructuredRows...), d.KernelRows...)
	for _, entry := range required {
		if err := requireExactV1(all, entry.code, entry.row); err != nil {
			return err
		}
	}
	return nil
}

const (
	waitShapeV1  = "same_ActorWaitTargetV1_32_byte_shape"
	waitKindsV1  = "NONE0_TASK_JOIN2_TASK_SCOPE3"
	joinTargetV1 = "Task_slot_plus_one_full_Task_generation_full_u64_join_generation_" +
		"completion_epoch"
	scopeTargetV1 = "owner_major_scope_row_ordinal_plus_one_full_scope_generation_" +
		"next_wait_word_generation_scope_epoch"
)

func checkWaitTargetsV1(d *DerivedV1, _ BlocksV1, _ PinsV1) error {
	kinds, err := uniqueRowV1(d.StructuredRows, "coordinator_wait_target|same_")
	if err != nil {
		return rejectV1("R1_SECOND_WAITER", "wait target shape row: %v", err)
	}
	parts := strings.Split(kinds, "|")
	if len(parts) != 4 || parts[1] != waitShapeV1 {
		return rejectV1("R1_SECOND_WAITER", "wait target shape %q", kinds)
	}
	if parts[2] != waitKindsV1 {
		return rejectV1("R2_SCOPE_WAITER", "wait target kinds %q", parts[2])
	}
	if parts[3] != "MAILBOX1_invalid" {
		return rejectV1("R4_MAILBOX", "MAILBOX target %q is not invalid/zero", parts[3])
	}
	join, err := uniqueRowV1(d.StructuredRows, "coordinator_wait_target|TASK_JOIN=")
	if err != nil {
		return rejectV1("R4_JOIN_IDENTITY", "TASK_JOIN target: %v", err)
	}
	joinValue := strings.TrimPrefix(join, "coordinator_wait_target|TASK_JOIN=")
	if joinValue != joinTargetV1 {
		return rejectV1("R4_JOIN_IDENTITY", "TASK_JOIN target %q is zero, mixed or "+
			"substituted", joinValue)
	}
	scope, err := uniqueRowV1(d.StructuredRows, "coordinator_wait_target|TASK_SCOPE=")
	if err != nil {
		return rejectV1("R4_SCOPE_IDENTITY", "TASK_SCOPE target: %v", err)
	}
	scopeValue := strings.TrimPrefix(scope, "coordinator_wait_target|TASK_SCOPE=")
	if scopeValue != scopeTargetV1 {
		return rejectV1("R4_SCOPE_IDENTITY", "TASK_SCOPE target %q is zero, mixed or "+
			"substituted", scopeValue)
	}
	foreign := "task_terminal|foreign_publisher_never_reads_TaskJoinWaiter_or_releases_receipt"
	if err := requireExactV1(d.StructuredRows, "R4_FOREIGN_JOIN_PAYLOAD", foreign); err != nil {
		return err
	}
	for _, row := range d.StructuredRows {
		if strings.Contains(row, "TaskJoinWaiter") && strings.Contains(row, "foreign") &&
			row != foreign {
			return rejectV1("R4_FOREIGN_JOIN_PAYLOAD", "foreign join-payload row %q", row)
		}
	}
	return nil
}

// checkStateCodesV1 requires every selected state row family to number its
// states 0,1,2,... and every kind family 1,2,3,... without gaps or swaps.
func checkStateCodesV1(d *DerivedV1, _ BlocksV1, _ PinsV1) error {
	rows := append(append([]string(nil), d.StructuredRows...),
		selectedKernelRowsV1(d.KernelRows)...)
	next := map[string]uint64{}
	names := map[string][]string{}
	for _, row := range rows {
		prefix, rest, ok := strings.Cut(row, "|")
		if !ok {
			continue
		}
		lower := strings.ToLower(prefix)
		isState := strings.HasSuffix(lower, "_state") || strings.HasSuffix(lower, "statev1")
		isKind := strings.HasSuffix(lower, "_kind")
		if !isState && !isKind {
			continue
		}
		if _, seen := next[prefix]; !seen {
			next[prefix] = 0
			if isKind {
				next[prefix] = 1
			}
		}
		code := "R3_STATE"
		if isKind {
			code = "R3_OPERATION_KIND"
		}
		for _, part := range strings.Split(rest, "|") {
			match := codePatternV1.FindStringSubmatch(part)
			if match == nil {
				continue
			}
			if parseUintV1(match[2]) != next[prefix] {
				return rejectV1(code, "%s code %s, want %d", prefix, part, next[prefix])
			}
			next[prefix]++
			names[prefix] = append(names[prefix], match[1])
		}
	}
	if strings.Join(names["KernelScopeBindingStateV1"], ",") !=
		strings.Join(selectedBindingStatesV1, ",") {
		return rejectV1("R3_STATE", "binding states %v, selected %v",
			names["KernelScopeBindingStateV1"], selectedBindingStatesV1)
	}
	if strings.Join(names["scope_owner_kind"], ",") != "ACTOR,TASK,COORDINATOR" {
		return rejectV1("R3_OPERATION_KIND", "owner kinds %v", names["scope_owner_kind"])
	}
	return nil
}
