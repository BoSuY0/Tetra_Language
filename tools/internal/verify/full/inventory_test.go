package full

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/slot"
)

func readTestInventory(t *testing.T) (string, tierInventory) {
	t.Helper()
	root, err := findRepositoryRoot("")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "scripts/ci/test-tiers.json"))
	if err != nil {
		t.Fatal(err)
	}
	var inventory tierInventory
	if err := json.Unmarshal(data, &inventory); err != nil {
		t.Fatal(err)
	}
	return root, inventory
}

func TestTierInventoryNamesEveryMissingLegAndCase(t *testing.T) {
	root, inventory := readTestInventory(t)
	for _, id := range requiredLegs {
		t.Run(id, func(t *testing.T) {
			changed := inventory
			changed.Legs = nil
			for _, leg := range inventory.Legs {
				if leg.ID != id {
					changed.Legs = append(changed.Legs, leg)
				}
			}
			if err := validateInventory(root, changed); err == nil || !strings.Contains(err.Error(), id) {
				t.Fatalf("missing leg %s was not named: %v", id, err)
			}
		})
	}
	for id, names := range requiredCases {
		for _, name := range names {
			t.Run(name, func(t *testing.T) {
				changed := inventory
				changed.Legs = append([]inventoryLeg(nil), inventory.Legs...)
				for i := range changed.Legs {
					if changed.Legs[i].ID != id {
						continue
					}
					changed.Legs[i].Cases = nil
					for _, item := range inventory.Legs[i].Cases {
						if item != name {
							changed.Legs[i].Cases = append(changed.Legs[i].Cases, item)
						}
					}
				}
				if err := validateInventory(root, changed); err == nil ||
					!strings.Contains(err.Error(), name) {
					t.Fatalf("missing case %s was not named: %v", name, err)
				}
			})
		}
	}
}

func TestTierInventoryRejectsDriftAndUnresolvedWork(t *testing.T) {
	root, inventory := readTestInventory(t)
	if err := validateInventory(root, inventory); err != nil {
		t.Fatalf("complete inventory was refused: %v", err)
	}
	incomplete := inventory
	incomplete.State = "incomplete"
	incomplete.Unresolved = []string{"unfinished leg"}
	if err := validateInventory(root, incomplete); err == nil ||
		!strings.Contains(err.Error(), "unfinished leg") {
		t.Fatalf("incomplete inventory was accepted: %v", err)
	}
	inventory.ScriptSHA256 = strings.Repeat("0", 64)
	if err := validateInventory(root, inventory); err == nil ||
		!strings.Contains(err.Error(), "does not match scripts/ci/test.sh") {
		t.Fatalf("script drift was accepted: %v", err)
	}
	_, inventory = readTestInventory(t)
	inventory.QuickScriptSHA256 = strings.Repeat("0", 64)
	if err := validateInventory(root, inventory); err == nil ||
		!strings.Contains(err.Error(), "does not match scripts/ci/test-all.sh") {
		t.Fatalf("quick-tier script drift was accepted: %v", err)
	}
}

func TestCompleteInventoryIsExecutable(t *testing.T) {
	root, inventory := readTestInventory(t)
	if err := validateInventory(root, inventory); err != nil {
		t.Fatal(err)
	}
	if err := validatePlan(inventory); err != nil {
		t.Fatal(err)
	}
	if inventory.ExcludedTiers == "" || !strings.Contains(inventory.BudgetBasis, "measured") {
		t.Fatal("separate tiers or the basis of the budgets are not disclosed")
	}
}

func TestColdInventoryIncludesEveryWorkspaceModule(t *testing.T) {
	root, inventory := readTestInventory(t)
	raw, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := modfile.ParseWork("go.work", raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, module := range workspace.Use {
		want = append(want, "./"+strings.TrimPrefix(module.Path, "./")+"/...")
		if module.Path == "." {
			want[len(want)-1] = "./..."
		}
	}
	sort.Strings(want)
	for _, leg := range inventory.Legs {
		if leg.ID != "cold.sharded-historical-soaks" {
			continue
		}
		got := append([]string{}, leg.Patterns...)
		sort.Strings(got)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("cold suite patterns = %v, workspace modules require %v", got, want)
		}
		return
	}
	t.Fatal("cold sharded suite is missing")
}

func TestColdInventoryKeepsCeilingsAndTheEstimateLimit(t *testing.T) {
	root, inventory := readTestInventory(t)
	if err := validateInventory(root, inventory); err != nil {
		t.Fatal(err)
	}
	var suite, others float64
	for _, leg := range inventory.Legs {
		if leg.Class == "separate" {
			continue
		}
		if leg.CPUSeconds != ceilingFactor*leg.ExpectedCPUSeconds ||
			leg.WallSeconds != ceilingFactor*leg.ExpectedWallSeconds {
			t.Fatalf("leg %s does not have %.1f-times ceilings", leg.ID, ceilingFactor)
		}
		switch leg.Kind {
		case "maps": // Collected only on request; not part of the estimate.
		case "sharded":
			suite += leg.ExpectedWallSeconds
		default:
			others += leg.ExpectedWallSeconds
		}
	}
	// The suite runs beside the other legs, so the longer lane sets the estimate.
	total := inventory.ColdOverheadSeconds + max(suite, others)
	if suite == 0 || others == 0 || total > coldEstimateLimit.Seconds() ||
		!strings.Contains(coldCost(root), fmt.Sprintf("%.0f wall s", total)) {
		t.Fatalf("cold estimate=%v, printed=%q", total, coldCost(root))
	}
	inventory.Legs = append([]inventoryLeg(nil), inventory.Legs...)
	inventory.Legs[0].WallSeconds++
	if err := validateInventory(root, inventory); err == nil ||
		!strings.Contains(err.Error(), "inconsistent cost ceilings") {
		t.Fatalf("inconsistent cost was accepted: %v", err)
	}
}

func TestColdGraphBaselineHasFullImageToolInputs(t *testing.T) {
	root, inventory := readTestInventory(t)
	manifest, err := slot.ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{".codegraph", ".codegraph-tool", "graphify-out/graph.json"} {
		if !slices.Contains(manifest.FullIgnoredInputs, path) {
			t.Fatalf("full image lacks graph input %s: %+v", path, manifest)
		}
		if slices.Contains(manifest.IgnoredInputs, path) {
			t.Fatalf("quick image captures graph input by default: %s", path)
		}
	}
	for _, leg := range inventory.Legs {
		if leg.ID == "merge.knowledge-graph-baseline" &&
			strings.Contains(strings.Join(leg.CommandLines, "\n"),
				"tools/knowledge_graph/verify_baseline.py") {
			return
		}
	}
	t.Fatal("knowledge-graph baseline is missing from the full plan")
}

func TestInventoryTokensAreCheckedAndResolved(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
		values            map[string]string
		fail              bool
	}{
		{"path", "<report-dir>/result.json", "/tmp/a b/result.json",
			map[string]string{"report-dir": "/tmp/a b"}, false},
		{"unknown", "<surprise>", "", nil, true},
		{"missing", "<target>", "", nil, true},
		{"malformed", "<target", "", nil, true},
		{"nested", "<target>", "", map[string]string{"target": "<suite>"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveTokens(tc.input, tc.values)
			if (err != nil) != tc.fail || got != tc.want {
				t.Fatalf("got=%q err=%v", got, err)
			}
		})
	}
	root, inventory := readTestInventory(t)
	inventory.Legs = append([]inventoryLeg(nil), inventory.Legs...)
	inventory.Legs[0].CommandLines = []string{"run <surprise>"}
	if err := validateInventory(root, inventory); err == nil ||
		!strings.Contains(err.Error(), "unknown token <surprise>") {
		t.Fatalf("unknown token was accepted: %v", err)
	}
}

func TestQuickTierListsEveryScriptStep(t *testing.T) {
	root, inventory := readTestInventory(t)
	data, err := os.ReadFile(filepath.Join(root, inventory.QuickScript))
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	startMarker := "\nif [[ \"$mode\" == \"quick\" ]]; then\n"
	endMarker := "\nif [[ \"$mode\" == \"full\" || \"$mode\" == \"stabilization\" ]]; then\n"
	start := strings.Index(script, startMarker)
	if start < 0 {
		t.Fatal("quick-tier section is missing")
	}
	end := strings.Index(script[start:], endMarker)
	if end < 0 || !strings.Contains(script, "\nrun_step \"host smoke linux-x64\" check_host_smoke\n") {
		t.Fatal("quick-tier boundary or host smoke is missing")
	}
	quick := script[start : start+end]
	otherwise := strings.Index(quick, "\nelse\n  run_step \"repo test script\"")
	if otherwise < 0 {
		t.Fatal("non-quick branch is missing")
	}
	otherwiseEnd := strings.Index(quick[otherwise:], "\nfi\n")
	if otherwiseEnd < 0 {
		t.Fatal("non-quick branch is incomplete")
	}
	quick = quick[:otherwise] + quick[otherwise+otherwiseEnd+len("\nfi\n"):]
	steps := map[string]bool{"host smoke linux-x64": true}
	pattern := regexp.MustCompile(`run_step "([^"]+)"`)
	for _, match := range pattern.FindAllStringSubmatch(quick, -1) {
		steps[match[1]] = true
	}
	var got []string
	for step := range steps {
		got = append(got, step)
	}
	want := append([]string(nil), requiredCases["separate.test-all-quick"]...)
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("quick steps = %v; inventory = %v", got, want)
	}
}

func TestUnmeasuredInventoryCostsDoNotBlock(t *testing.T) {
	root, inventory := readTestInventory(t)
	inventory.State = "complete"
	inventory.Unresolved = nil
	inventory.DefaultCostEstimate = "unmeasured"
	inventory.Legs = append([]inventoryLeg(nil), inventory.Legs...)
	for i := range inventory.Legs {
		inventory.Legs[i].Cost = "unmeasured"
		inventory.Legs[i].CostBasis = "no measurement of this leg"
		for j, line := range inventory.Legs[i].CommandLines {
			if strings.HasPrefix(line, "not implemented:") {
				inventory.Legs[i].CommandLines = append([]string(nil), inventory.Legs[i].CommandLines...)
				inventory.Legs[i].CommandLines[j] = "/bin/true"
			}
		}
	}
	if err := validateInventory(root, inventory); err != nil {
		t.Fatalf("unmeasured costs blocked the plan: %v", err)
	}
	inventory.Legs[0].CostBasis = ""
	if err := validateInventory(root, inventory); err == nil ||
		!strings.Contains(err.Error(), "cost") {
		t.Fatalf("missing cost basis was accepted: %v", err)
	}
}

func TestFullRefusesMissingInventoryLegBeforeExecution(t *testing.T) {
	repo, inventory := readTestInventory(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts/ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(repo, inventory.Script))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, inventory.Script), script, 0o600); err != nil {
		t.Fatal(err)
	}
	inventory.Legs = inventory.Legs[1:]
	data, err := json.Marshal(inventory)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "scripts/ci/test-tiers.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, cold := range []bool{false, true} {
		var output bytes.Buffer
		code, err := Run(context.Background(), Options{Root: root, Cold: cold, Output: &output},
			verify.Services{Executor: forbiddenExecutor{}, Narrower: forbiddenProof{}})
		if err != nil || code != 4 || !strings.Contains(output.String(), "merge.gofmt") {
			t.Fatalf("cold=%t code=%d err=%v output=%q", cold, code, err, output.String())
		}
		if cold && !strings.HasPrefix(output.String(), coldCost(root)) {
			t.Fatalf("cold cost was not stated first: %q", output.String())
		}
	}
}
