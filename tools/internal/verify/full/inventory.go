package full

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/goshard"
	"tetra_language/tools/internal/verify/liveonly"
	"tetra_language/tools/internal/verify/skips"
)

type inventoryLeg struct {
	ID                      string       `json:"id"`
	Kind                    string       `json:"kind"`
	Owner                   string       `json:"owner"`
	CommandLines            []string     `json:"command_lines"`
	Cases                   []string     `json:"cases"`
	Validator               string       `json:"validator"`
	CPUSeconds              float64      `json:"cpu_seconds"`
	WallSeconds             float64      `json:"wall_seconds"`
	ExpectedCPUSeconds      float64      `json:"expected_cpu_seconds,omitempty"`
	ExpectedWallSeconds     float64      `json:"expected_wall_seconds,omitempty"`
	MemoryMiB               int          `json:"memory_mib"`
	CompilerWeight          int          `json:"compiler_weight,omitempty"`
	Patterns                []string     `json:"patterns"`
	ShardConfig             string       `json:"shard_config"`
	Durations               string       `json:"durations"`
	DeferredBasis           string       `json:"deferred_basis"`
	NativePlanDeferredCases []string     `json:"native_plan_deferred_cases"`
	NativePlanBasis         string       `json:"native_plan_basis"`
	Cost                    string       `json:"cost"`
	CostBasis               string       `json:"cost_basis"`
	ShardLimits             *shardLimits `json:"shard_limits"`
	Proof                   string       `json:"proof"`
	Class                   string       `json:"class"`

	LiveOnly       []liveonly.Entry `json:"-"`
	ApprovedSkips  []skips.Entry    `json:"-"`
	memoryEvidence *goshard.MemoryCapture
	// queueSeconds is the wait for a compiler slot that a leg may add to its own
	// wall ceiling when another lane runs beside it.
	queueSeconds float64
	exact        *ExactColdOptions
}

type shardLimits struct {
	WallSeconds       float64            `json:"wall_seconds"`
	DefaultCPUSeconds float64            `json:"default_cpu_seconds"`
	PackageCPUSeconds map[string]float64 `json:"package_cpu_seconds"`
	Basis             string             `json:"basis"`
	// MaxJobs bounds the shard jobs that run at once; zero means three.
	// CompilerSlots bounds the jobs that hold a compiler slot. A shard whose
	// package has a configured RSS below LightRSSMiB holds none.
	MaxJobs       int `json:"max_jobs,omitempty"`
	CompilerSlots int `json:"compiler_slots,omitempty"`
	LightRSSMiB   int `json:"light_rss_mib,omitempty"`
}

type tierInventory struct {
	Schema                 string            `json:"schema"`
	State                  string            `json:"state"`
	Script                 string            `json:"script"`
	ScriptSHA256           string            `json:"script_sha256"`
	QuickScript            string            `json:"quick_script"`
	QuickScriptSHA256      string            `json:"quick_script_sha256"`
	ColdEstimate           string            `json:"cold_estimate"`
	ColdOverheadSeconds    float64           `json:"cold_overhead_wall_seconds,omitempty"`
	DefaultCostEstimate    string            `json:"default_cost_estimate"`
	DefaultRequiredOutcome string            `json:"default_required_outcome"`
	ExcludedTiers          string            `json:"excluded_tiers"`
	BudgetBasis            string            `json:"budget_basis"`
	Environment            map[string]string `json:"environment"`
	ApprovedSkips          []skips.Entry     `json:"approved_skips"`
	LiveOnly               []liveonly.Entry  `json:"live_only"`
	Unresolved             []string          `json:"unresolved"`
	Legs                   []inventoryLeg    `json:"legs"`
}

var requiredLegs = []string{
	"merge.gofmt", "merge.line-length", "merge.knowledge-graph-regressions", "merge.todium-scope",
	"merge.knowledge-graph-baseline", "merge.cgo-refusals", "merge.linux-native-build",
	"merge.linux-native-targets", "merge.linux-native-reports", "merge.linux-native-validator",
	"cold.sharded-historical-soaks", "cold.cache-free-compiler",
	"cold.function-maps", "cold.live-only", "separate.test-all-quick",
	"separate.test-all-full",
}

// ceilingFactor is the ratio of each leg's ceiling to its expected cost. A leg
// that reaches its ceiling is a finding to fix; the ratio is not raised.
const ceilingFactor = 1.5

var inventoryTokens = map[string]bool{
	"cgo-pattern": true, "deferred-pattern": true, "new-empty-cache": true, "report-dir": true,
	"reports-and-pending": true, "run-dir": true, "suite": true, "target": true,
	"live-pattern": true,
}

var inventoryTokenPattern = regexp.MustCompile(`<([^<>\n]+)>`)

// resolveTokens operates on a single argument, not a shell command. Callers
// must supply arguments separately so a path cannot introduce shell syntax.
func resolveTokens(argument string, values map[string]string) (string, error) {
	var result strings.Builder
	last := 0
	for _, match := range inventoryTokenPattern.FindAllStringSubmatchIndex(argument, -1) {
		if strings.Contains(argument[last:match[0]], "<") {
			return "", errors.New("malformed inventory token")
		}
		name := argument[match[2]:match[3]]
		if !inventoryTokens[name] {
			return "", fmt.Errorf("unknown inventory token <%s>", name)
		}
		value, ok := values[name]
		if !ok || value == "" || inventoryTokenPattern.MatchString(value) {
			return "", fmt.Errorf("inventory token <%s> has no resolved value", name)
		}
		result.WriteString(argument[last:match[0]])
		result.WriteString(value)
		last = match[1]
	}
	if strings.Contains(argument[last:], "<") {
		return "", errors.New("malformed inventory token")
	}
	result.WriteString(argument[last:])
	return result.String(), nil
}

var requiredCases = map[string][]string{
	"merge.cgo-refusals": {
		"TestAutoIslandStandaloneRunsNatively", "TestAutoIslandClosedSourceRouteV2Native",
		"TestStandaloneStaticV2AutoClosedIslandCGO1PreWriteRefusal",
		"TestExplicitIslandStaticRouteV2CGO1PreWriteRefusal",
	},
	"merge.linux-native-reports": {
		"x86 --abi", "x86 --atomic-stress", "x86 --fuzz",
		"x64 --abi", "x64 --atomic-stress", "x64 --fuzz",
		"x32 --abi", "x32 --atomic-stress", "x32 --fuzz",
	},
	"merge.linux-native-validator": {
		"x86 island free executable smoke", "x86 actor-state self-host runtime smoke",
		"x32 island free executable smoke", "x32 actor-state self-host runtime smoke",
	},
	"separate.test-all-quick": {
		"go test all packages", "unsafe promotion blocker suite", "bounds proof blocker suite",
		"memory fuzz oracle artifact gate", "RAM contract fuzz oracle artifact gate",
		"host leak blocker suite", "bootstrap", "version preflight", "short alias version",
		"formatter check examples lib runtime", "flow-only source scan", "targets json report",
		"doctor json report", "tetra check flow hello", "json diagnostic shape",
		"smoke list json report", "tetra test examples", "host smoke linux-x64",
	},
}

// NativeValidatorCases are mandatory results, not permission to omit them.
func NativeValidatorCases() []string {
	return append([]string(nil), requiredCases["merge.linux-native-validator"]...)
}

func checkInventory(root string) error {
	_, _, err := loadInventory(root)
	return err
}

func loadInventory(root string) (tierInventory, []byte, error) {
	var inventory tierInventory
	data, err := os.ReadFile(filepath.Join(root, "scripts/ci/test-tiers.json"))
	if err != nil {
		return inventory, nil, fmt.Errorf("tier inventory unavailable: %w", err)
	}
	if err := strictjson.DecodeExtensible(data, &inventory, strictjson.UnlimitedLimits()); err != nil {
		return inventory, nil, fmt.Errorf("tier inventory invalid: %w", err)
	}
	if _, err := skips.Load(filepath.Join(root, "scripts/ci/test-tiers.json")); err != nil {
		return inventory, nil, fmt.Errorf("invalid approved skips: %w", err)
	}
	if err := validateInventory(root, inventory); err != nil {
		return inventory, nil, err
	}
	return inventory, data, nil
}

func validateInventory(root string, inventory tierInventory) error {
	if err := skips.Validate(inventory.ApprovedSkips); err != nil {
		return err
	}
	if inventory.Schema != "tetra.verify.test-tiers.v1" ||
		inventory.Script != "scripts/ci/test.sh" ||
		inventory.QuickScript != "scripts/ci/test-all.sh" || inventory.ColdEstimate == "" ||
		inventory.DefaultCostEstimate == "" || inventory.DefaultRequiredOutcome == "" {
		return fmt.Errorf("tier inventory has an invalid schema or missing contract metadata")
	}
	legs := make(map[string]inventoryLeg, len(inventory.Legs))
	for _, leg := range inventory.Legs {
		if leg.ID == "" || legs[leg.ID].ID != "" {
			return fmt.Errorf("tier inventory contains an empty or duplicate leg %q", leg.ID)
		}
		legs[leg.ID] = leg
	}
	for _, id := range requiredLegs {
		leg, ok := legs[id]
		if !ok {
			return fmt.Errorf("tier inventory is missing leg %s", id)
		}
		if leg.Owner == "" || len(leg.CommandLines) == 0 || leg.Proof == "" || leg.Class == "" {
			return fmt.Errorf("tier inventory leg %s is missing required details", id)
		}
		cases := make(map[string]bool, len(leg.Cases))
		for _, name := range leg.Cases {
			if name == "" || cases[name] {
				return fmt.Errorf("tier inventory leg %s has an empty or duplicate case", id)
			}
			cases[name] = true
		}
		for _, name := range requiredCases[id] {
			if !cases[name] {
				return fmt.Errorf("tier inventory leg %s is missing case %s", id, name)
			}
		}
	}
	for _, script := range []struct{ path, digest string }{
		{inventory.Script, inventory.ScriptSHA256},
		{inventory.QuickScript, inventory.QuickScriptSHA256},
	} {
		data, err := os.ReadFile(filepath.Join(root, script.path))
		if err != nil {
			return fmt.Errorf("tier inventory source script unavailable: %w", err)
		}
		hash := sha256.Sum256(data)
		if script.digest != hex.EncodeToString(hash[:]) {
			return fmt.Errorf("tier inventory does not match %s", script.path)
		}
	}
	for _, leg := range inventory.Legs {
		for _, line := range leg.CommandLines {
			if strings.Contains(inventoryTokenPattern.ReplaceAllString(line, ""), "<") {
				return fmt.Errorf("tier inventory leg %s has a malformed token", leg.ID)
			}
			for _, match := range inventoryTokenPattern.FindAllStringSubmatch(line, -1) {
				if !inventoryTokens[match[1]] {
					return fmt.Errorf("tier inventory leg %s has unknown token <%s>", leg.ID, match[1])
				}
			}
		}
	}
	if inventory.State != "complete" || len(inventory.Unresolved) != 0 {
		return fmt.Errorf("tier inventory incomplete: %s", strings.Join(inventory.Unresolved, ", "))
	}
	for _, id := range requiredLegs {
		if legs[id].Cost == "" || legs[id].CostBasis == "" {
			return fmt.Errorf("tier inventory leg %s has no cost or cost basis", id)
		}
		leg := legs[id]
		if leg.Class != "separate" && (!positiveFinite(leg.ExpectedCPUSeconds) ||
			!positiveFinite(leg.ExpectedWallSeconds) ||
			leg.CPUSeconds != ceilingFactor*leg.ExpectedCPUSeconds ||
			leg.WallSeconds != ceilingFactor*leg.ExpectedWallSeconds) {
			return fmt.Errorf("tier inventory leg %s has inconsistent cost ceilings", id)
		}
		for _, line := range legs[id].CommandLines {
			if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "not implemented:") {
				return fmt.Errorf("tier inventory leg %s has no executable command", id)
			}
		}
	}
	if !positiveFinite(inventory.ColdOverheadSeconds) {
		return errors.New("tier inventory has no cold setup and cleanup estimate")
	}
	limits := legs["cold.sharded-historical-soaks"].ShardLimits
	if limits == nil || !positiveFinite(limits.WallSeconds) ||
		!positiveFinite(limits.DefaultCPUSeconds) || limits.Basis == "" ||
		limits.PackageCPUSeconds == nil {
		return fmt.Errorf("tier inventory has missing or invalid shard limits")
	}
	for pkg, budget := range limits.PackageCPUSeconds {
		if pkg == "" || !positiveFinite(budget) {
			return fmt.Errorf("tier inventory has an invalid CPU budget for %s", pkg)
		}
	}
	return nil
}

func positiveFinite(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func findRepositoryRoot(root string) (string, error) {
	if root != "" {
		return filepath.Abs(root)
	}
	current, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(current, "go.work")); err == nil {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("repository root was not supplied and go.work was not found")
		}
		current = parent
	}
}
