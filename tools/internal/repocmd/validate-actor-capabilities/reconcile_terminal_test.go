package command

import (
	"strings"
	"testing"
)

func (fixture *reconcileFixture) terminalRule() map[string]any {
	return fixture.reports["terminal_rule"].(map[string]any)
}

func (fixture *reconcileFixture) setFullMaskTasks(ids ...string) {
	list := make([]any, 0, len(ids))
	for _, id := range ids {
		list = append(list, id)
	}
	fixture.terminalRule()["promotion_requires_matching_real_full_mask_tasks"] = list
}

// editGraphTask loads the newest graph and rewrites one implement step of a task.
func (fixture *reconcileFixture) editGraphTask(id string, edit func(string) string) {
	fixture.t.Helper()
	newest, err := newestRoadmapTaskGraph(fixture.root)
	if err != nil {
		fixture.t.Fatal(err)
	}
	fixture.graph = readJSONMap(fixture.t, newest)
	edited := false
	for _, entry := range fixture.graph["tasks"].([]any) {
		task := entry.(map[string]any)
		if task["id"] != id {
			continue
		}
		steps := task["authored_task_detail"].(map[string]any)["implement"].([]any)
		for index, step := range steps {
			if text := edit(step.(string)); text != step.(string) {
				steps[index] = text
				edited = true
			}
		}
	}
	if !edited {
		fixture.t.Fatalf("graph task %s text was not edited", id)
	}
}

func TestReconcileRejectsSubstitutedFullMaskTasks(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.setFullMaskTasks("V1-001")
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconTerminalPromotable,
		"full-mask task V1-001 is not named by graph task V1-085")
	for _, id := range []string{"V1-078", "V1-080", "V1-084H"} {
		requireReconcileIssue(t, summary, reconTerminalPromotable,
			"omits full-mask task "+id+" named by graph task V1-085")
	}
}

func TestReconcileRejectsOmittedFullMaskTasks(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.setFullMaskTasks("V1-078")
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconTerminalPromotable, "omits full-mask task V1-080")
	requireReconcileIssue(t, summary, reconTerminalPromotable, "omits full-mask task V1-084H")
}

func TestReconcileRejectsDuplicatedFullMaskTask(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.setFullMaskTasks("V1-078", "V1-080", "V1-080", "V1-084H")
	requireReconcileIssue(t, fixture.run(), reconTerminalPromotable,
		"full-mask task V1-080 is duplicated")
}

func TestReconcileRejectsUnknownFullMaskTask(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.setFullMaskTasks("V1-078", "V1-080", "V1-084H", "V1-999Z")
	requireReconcileIssue(t, fixture.run(), reconTerminalPromotable,
		"terminal_rule task V1-999Z is not in the graph")
}

func TestReconcileRejectsTerminalRuleOwnerDrift(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.terminalRule()["owner_task_id"] = "V1-068"
	requireReconcileIssue(t, fixture.run(), reconTerminalPromotable, `owned by "V1-068T"`)

	fixture = newReconcileFixture(t)
	fixture.terminalRule()["owner_task_id"] = "V1-068"
	fixture.row(8)["owner_task_id"] = "V1-068"
	requireReconcileIssue(t, fixture.run(), reconTerminalPromotable, `owned by "V1-068T"`)
}

func TestReconcileDerivesFullMaskTasksFromGraphText(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.editGraphTask("V1-085", func(text string) string {
		return strings.Replace(text, "V1-078, V1-080 and V1-084H", "V1-078 and V1-080", 1)
	})
	requireReconcileIssue(t, fixture.run(), reconTerminalPromotable,
		"full-mask task V1-084H is not named by graph task V1-085")
}

func TestReconcileRejectsMissingFullMaskGraphText(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.editGraphTask("V1-085", func(text string) string {
		return strings.Replace(text, "0x1f outcomes", "outcomes", 1)
	})
	requireReconcileIssue(t, fixture.run(), reconGraphAuthority,
		"0 tasks naming the terminal row full-mask promotion rule")
}

func TestReconcileRejectsInconsistentGraphTerminalText(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.editGraphTask("V1-085", func(text string) string {
		return strings.Replace(text, "row 9 is actor-terminal-proof.json",
			"row 10 is actor-terminal-proof.json", 1)
	})
	requireReconcileIssue(t, fixture.run(), reconGraphAuthority,
		"graph task V1-085 names terminal row 10")
}
