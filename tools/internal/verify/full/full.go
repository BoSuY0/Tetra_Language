// Package full provides a fail-closed entry point for complete verification.
package full

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/slot"
)

const (
	// coldRunWallLimit bounds a whole cold run without its requested extras.
	coldRunWallLimit = 75 * time.Minute
	// coldEstimateLimit is the largest estimate a cold run may start with. It is
	// the time of the old whole-suite gate on the reference machine.
	coldEstimateLimit = 55 * time.Minute
)

const coldCostUnavailable = "Cold run estimate unavailable; it holds the compiler slots."

// coldPlanCost is the expected wall time of a cold run. The sharded suite runs
// beside the other legs, so the run takes the longer of the two lanes. Map
// collection is counted apart: it runs only on request.
type coldPlanCost struct {
	run, overhead   float64
	maps, mapsLimit float64
	parallel        bool
	detail          string
}

func readColdInventory(root string) (tierInventory, bool) {
	var inventory tierInventory
	root, err := findRepositoryRoot(root)
	if err != nil {
		return inventory, false
	}
	err = strictjson.DecodeExtensibleFile(filepath.Join(root, "scripts/ci/test-tiers.json"),
		&inventory, strictjson.UnlimitedLimits())
	return inventory, err == nil
}

// coldEstimate reports empty for an inventory with no legs or no overhead, and
// not ok when a leg has no expected cost.
func coldEstimate(inventory tierInventory) (cost coldPlanCost, ok, empty bool) {
	cost.overhead = inventory.ColdOverheadSeconds
	var ordinary, live, maps []inventoryLeg
	whole := false
	for _, leg := range inventory.Legs {
		if leg.Class == "separate" {
			continue
		}
		whole = whole || leg.ID == "merge.go" || leg.ID == "cold.unsharded"
		switch leg.Kind {
		case "maps":
			maps = append(maps, leg)
		case "live":
			live = append(live, leg)
		default:
			ordinary = append(ordinary, leg)
		}
	}
	legs := append(append(ordinary, live...), maps...)
	if len(legs) == 0 || !positiveFinite(inventory.ColdOverheadSeconds) {
		return cost, false, true
	}
	var detail strings.Builder
	suite, others := 0.0, 0.0
	for _, leg := range legs {
		if leg.ID == "merge.go" && coldReplacesMerge(inventory) {
			fmt.Fprintln(&detail, "  merge.go: included in cold.unsharded and cold.live-only")
			continue
		}
		if !positiveFinite(leg.ExpectedCPUSeconds) || !positiveFinite(leg.ExpectedWallSeconds) {
			return cost, false, false
		}
		note := ""
		switch {
		case leg.Kind == "maps":
			cost.maps += leg.ExpectedWallSeconds
			cost.mapsLimit += leg.WallSeconds
			note = "only with --maps: "
		case leg.Kind == "sharded":
			suite += leg.ExpectedWallSeconds
		default:
			others += leg.ExpectedWallSeconds
		}
		fmt.Fprintf(&detail, "  %s: %s%.0f wall s, %.0f CPU s\n", leg.ID, note,
			leg.ExpectedWallSeconds, leg.ExpectedCPUSeconds)
	}
	cost.parallel = !whole && suite > 0 && others > 0
	if cost.parallel {
		cost.run = cost.overhead + max(suite, others)
	} else {
		cost.run = cost.overhead + suite + others
	}
	cost.detail = detail.String()
	return cost, true, false
}

func coldCost(root string) string {
	inventory, ok := readColdInventory(root)
	if !ok || strings.TrimSpace(inventory.ColdEstimate) == "" {
		return coldCostUnavailable
	}
	message := "Cold run estimate: " + strings.Join(strings.Fields(inventory.ColdEstimate), " ")
	cost, ok, empty := coldEstimate(inventory)
	if empty {
		return message + "; it holds the compiler slots."
	}
	if !ok {
		return coldCostUnavailable
	}
	lanes := "The legs run one after another."
	if cost.parallel {
		lanes = "The sharded suite runs beside the other legs, so the longer lane counts."
	}
	return fmt.Sprintf("%s; %.0f wall s (%.0f min) including %.0f s setup and cleanup.\n"+
		"%s%s\nThe run holds the compiler slots; map collection and mutation time are not included.",
		message, cost.run, cost.run/60, cost.overhead, cost.detail, lanes)
}

// SlotLease owns a single sealed image until Release completes. A provider must
// retain a lease when keep is true, including when scope emptiness is unknown.
type SlotLease interface {
	Path() string
	Image() slot.Image
	Release(ctx context.Context, keep bool) error
}

// PinnedModuleLease exposes the immutable module directory held for the lease.
// A returned file remains open until Release. Nil is an invalid pinned lease.
type PinnedModuleLease interface {
	PinnedModuleCache() *os.File
}

// SlotProvider acquires one image at the requested capture level.
type SlotProvider interface {
	Acquire(ctx context.Context, level slot.Level) (SlotLease, error)
}

// ImageVerifier checks live trust and the source binding before and after the run.
type ImageVerifier func(context.Context, SlotLease) error

// MapResult describes the input map for one freshly passed top-level test.
// An incomplete map must name its reason and can never authorize an omission.
type MapResult struct {
	Test         string `json:"test"`
	Recorded     bool   `json:"recorded,omitempty"`
	Partial      bool   `json:"partial,omitempty"`
	Complete     bool   `json:"complete"`
	Reason       string `json:"reason,omitempty"`
	LedgerReason string `json:"ledger_reason,omitempty"`
}

// MapCollector reports maps on the same leased image as the passing tests.
// Missing or incomplete maps are results, not collector errors. Errors mean
// the collector itself failed. Tests contains only fresh top-level passes.
type MapCollector interface {
	Collect(ctx context.Context, lease SlotLease, tests []string) ([]MapResult, error)
}

// MapExecutorBinder routes every map job through the full leg's aggregate budget.
// It must be called before Collect or CollectFresh starts any map job.
// The collector must wait for all submitted jobs before it returns.
type MapExecutorBinder interface {
	BindMapExecutor(verifyexec.Executor) error
}

// FreshMapCollector collects maps for the listed freshly passed top-level
// tests only. It must not build or run a package absent from that list.
// Existing cold maps remain the baseline for tests omitted by proof.
type FreshMapCollector interface {
	CollectFresh(ctx context.Context, lease SlotLease, tests []string) ([]MapResult, error)
}

// ProofBinder constructs decisions for this exact image and cold anchor.
// Evidence must also cover the named leg's environment and test configuration.
type ProofBinder interface {
	Bind(ctx context.Context, lease SlotLease, anchor Anchor, tests []string,
		environment string) (BoundProofs, error)
}

// DigestEnvironment binds the exact names and values given to a launcher.
// Duplicate names are refused because their effective value is ambiguous.
func DigestEnvironment(env []string) (string, error) {
	ordered := append([]string(nil), env...)
	seen := make(map[string]bool, len(env))
	for _, entry := range ordered {
		name, _, ok := strings.Cut(entry, "=")
		if !ok || name == "" || seen[name] || strings.ContainsRune(entry, '\x00') {
			return "", fmt.Errorf("invalid or duplicate environment entry")
		}
		seen[name] = true
	}
	sort.Strings(ordered)
	digest, err := checksum(ordered)
	if err != nil {
		return "", err
	}
	return "sha256:" + digest, nil
}

// BoundProofs exposes the identities and classification behind each decision.
// An incomplete change list or unknown native classification cannot omit a native test.
type BoundProofs interface {
	Image() string
	AnchorID() string
	AnchorImage() string
	Changes() ([]string, bool)
	Native(testID string) (native, known bool)
	Decide(ctx context.Context, legID, testID string) (proof.Decision, string, error)
}

// ShadowLegDecision reports all shadow rules for a test in one full-run leg.
type ShadowLegDecision struct {
	Leg       string           `json:"leg"`
	Test      string           `json:"test"`
	Decisions []proof.Decision `json:"decisions"`
}

// Options describes a complete check. RunDir and AnchorDir default to paths
// under Root/.cache/verify. A shared ColdLockDir is required across checkouts.
type Options struct {
	Cold        bool
	ExactCold   *ExactColdOptions
	Mutants     bool
	Matrix      bool
	Experiment  *ExperimentConfig
	Release     bool
	Output      io.Writer
	Root        string
	AnchorDir   string
	ColdLockDir string
	RunDir      string
	Slots       SlotProvider
	VerifyImage ImageVerifier
	Maps        MapCollector
	Proofs      ProofBinder
	// BaseEnvironment is the sanitized launcher environment supplied by the caller.
	BaseEnvironment []string
	// LeaseEnvironment binds tool paths after the immutable slot is acquired.
	// Its result is included in the job environment digest.
	LeaseEnvironment func(SlotLease, []string) ([]string, error)
	// EnvironmentDigest is evaluated after lease-specific paths have been bound.
	// It must equal the digest of the actual launcher environment. A nil callback
	// prevents proof reuse, even though the receipt still records that digest.
	EnvironmentDigest    func(SlotLease, []string) (string, error)
	AuditDir             string
	AuditWeights         ReachWeights
	AuditBudget          time.Duration
	KeepArtifacts        bool
	RetainMemoryEvidence bool
	// SkipMaps leaves map collection out of the run. Every fresh test then has
	// an incomplete map that names this reason.
	SkipMaps bool
	// AllowLong starts a cold run whose estimate is above coldEstimateLimit.
	AllowLong bool
}

// Run validates the inventory before starting any work. Until an inventory
// provides every executable leg and resource limit it is refused, not treated
// as a complete check. Release remains with the existing fresh release gate.
func Run(ctx context.Context, opts Options, services verify.Services) (int, error) {
	if opts.Output == nil {
		opts.Output = os.Stdout
	}
	if err := ctx.Err(); err != nil {
		return 2, err
	}
	if opts.Release {
		_, err := fmt.Fprintln(opts.Output, "Release checks require the existing fresh release gate.")
		return 4, err
	}
	if opts.RetainMemoryEvidence &&
		(!opts.Cold || opts.Mutants || opts.Matrix || opts.ExactCold != nil) {
		return 4, fmt.Errorf("Memory evidence retention requires an ordinary cold run")
	}
	exact := opts.ExactCold
	if exact != nil {
		if !opts.Cold || !opts.SkipMaps || opts.AllowLong || opts.Mutants || opts.Matrix ||
			exact.Started.IsZero() || time.Since(exact.Started) < 0 ||
			exact.Slots < 1 || exact.Slots > 8 {
			return refuse(opts.Output, errors.New("invalid exact cold launch contract"))
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, exact.Started.Add(ExactColdLimit))
		defer cancel()
		if err := ctx.Err(); err != nil {
			return 2, err
		}
	}
	var cost coldPlanCost
	costKnown := false
	if opts.Cold && opts.ExactCold == nil {
		if inventory, ok := readColdInventory(opts.Root); ok {
			cost, costKnown, _ = coldEstimate(inventory)
		}
		// The whole run has one wall limit. Requested extras add their own
		// limits; an allowed long run gets the same 1.5x ratio as a leg.
		limit := coldRunWallLimit
		if estimate := time.Duration(ceilingFactor * cost.run * float64(time.Second)); costKnown &&
			opts.AllowLong && estimate > limit {
			limit = estimate
		}
		if costKnown && !opts.SkipMaps {
			limit += time.Duration(cost.mapsLimit * float64(time.Second))
		}
		if (opts.Mutants || opts.Matrix) && opts.Experiment != nil {
			limit += opts.Experiment.TimeLimit
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	tooLong := opts.Cold && costKnown && cost.run > coldEstimateLimit.Seconds() && !opts.AllowLong
	if (opts.Mutants || opts.Matrix) && !tooLong {
		return runColdExperiment(ctx, opts, services)
	}
	if opts.Cold && opts.ExactCold == nil {
		if _, err := fmt.Fprintln(opts.Output, coldCost(opts.Root)); err != nil {
			return 2, err
		}
		if tooLong {
			return refuse(opts.Output, fmt.Errorf(
				"the cold run estimate of %.0f min is above the %.0f min limit; "+
					"shorten the plan, or pass --allow-long with the owner's consent",
				cost.run/60, coldEstimateLimit.Minutes()))
		}
	}
	root, err := findRepositoryRoot(opts.Root)
	if err != nil {
		return refuse(opts.Output, err)
	}
	opts.Root = root
	if opts.AnchorDir == "" {
		opts.AnchorDir = filepath.Join(root, ".cache/verify/anchors")
	}
	if opts.RunDir == "" {
		opts.RunDir = filepath.Join(root, ".cache/verify/runs")
	}
	inventory, raw, err := loadInventory(root)
	if err != nil {
		if !opts.Cold {
			message := "No usable cold anchor. Run verify full --cold when available."
			if _, writeErr := fmt.Fprintln(opts.Output, message, coldCost(root)); writeErr != nil {
				return 2, writeErr
			}
		}
		return refuse(opts.Output, err)
	}
	if exact != nil {
		exact.profile, exact.raw, err = loadExactProfile(root, inventory)
		if err != nil {
			return refuse(opts.Output, err)
		}
		if err := checkExactPrerequisites(root, exact.profile); err != nil {
			return refuse(opts.Output, err)
		}
		admission, ok := services.Executor.(ExactAdmission)
		if !ok || exact.Placement == nil {
			return refuse(opts.Output, errors.New("exact admission or typed placement unavailable"))
		}
		if err := checkExactLanePlan(exact.Placement, exact.Slots); err != nil {
			return refuse(opts.Output, err)
		}
		if err := admission.CheckExactHost(ctx, root, exact.Placement); err != nil {
			return refuse(opts.Output, err)
		}
	}
	return runPlan(ctx, opts, services, inventory, raw)
}

func refuse(output io.Writer, reason error) (int, error) {
	_, err := fmt.Fprintln(output, "Incomplete:", reason)
	return 4, err
}
