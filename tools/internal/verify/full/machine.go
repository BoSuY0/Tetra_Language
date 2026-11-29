package full

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/goshard"
	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/liveonly"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/slot"
)

type legResult struct {
	ID                  string                      `json:"id"`
	Kind                string                      `json:"kind,omitempty"`
	Status              string                      `json:"status"`
	Detail              string                      `json:"detail,omitempty"`
	Seconds             float64                     `json:"seconds"`
	CPU                 float64                     `json:"cpu_seconds,omitempty"`
	Queue               float64                     `json:"queue_wait_seconds,omitempty"`
	Memory              int64                       `json:"memory_peak_bytes,omitempty"`
	Budget              bool                        `json:"cpu_budget_exceeded,omitempty"`
	ExitCode            int                         `json:"exit_code"`
	Tests               []ledger.Result             `json:"tests,omitempty"`
	Stdout              string                      `json:"stdout_log,omitempty"`
	Stderr              string                      `json:"stderr_log,omitempty"`
	OmittedPackages     []string                    `json:"omitted_packages,omitempty"`
	Shards              []shardTiming               `json:"shards,omitempty"`
	Environment         []string                    `json:"environment,omitempty"`
	MemoryEvidence      *goshard.MemoryEvidenceFile `json:"memory_evidence,omitempty"`
	MemoryEvidenceError string                      `json:"memory_evidence_error,omitempty"`
	ExpectedMeterJobs   []string                    `json:"expected_meter_jobs,omitempty"`
}

type shardTiming struct {
	Package    string  `json:"package"`
	Index      int     `json:"index"`
	Seconds    float64 `json:"seconds"`
	CPUSeconds float64 `json:"cpu_seconds"`
	MemoryPeak int64   `json:"memory_peak_bytes"`
	// Light is true for a shard that held no compiler slot.
	Light bool   `json:"light,omitempty"`
	CPUs  []int  `json:"cpus,omitempty"`
	Lane  string `json:"lane,omitempty"`
	Swap  *struct {
		InPages  uint64 `json:"in_pages"`
		OutPages uint64 `json:"out_pages"`
	} `json:"scope_swap,omitempty"`
}

// lightOverLimit names the light shards whose measured peak is above the leg's
// light limit. The peak includes page cache, so this is a warning to recheck the
// package's configured RSS, not a failure.
func lightOverLimit(leg inventoryLeg, shards []shardTiming) string {
	if leg.ShardLimits == nil || leg.ShardLimits.LightRSSMiB <= 0 {
		return ""
	}
	limit := int64(leg.ShardLimits.LightRSSMiB) << 20
	var over []string
	for _, shard := range shards {
		if shard.Light && shard.MemoryPeak > limit {
			over = append(over, fmt.Sprintf("%s:%d (%d MiB)", shard.Package, shard.Index,
				shard.MemoryPeak>>20))
		}
	}
	if len(over) == 0 {
		return ""
	}
	return fmt.Sprintf("%s: %d light shards used more than the %d MiB light limit: %s",
		leg.ID, len(over), leg.ShardLimits.LightRSSMiB, strings.Join(over, ", "))
}

type fullRecord struct {
	Schema        string                  `json:"schema"`
	Run           string                  `json:"run"`
	Anchor        string                  `json:"anchor,omitempty"`
	Slot          string                  `json:"slot,omitempty"`
	Legs          []legResult             `json:"legs"`
	Maps          string                  `json:"maps"`
	MapResults    []MapResult             `json:"map_results,omitempty"`
	Shadow        []ShadowLegDecision     `json:"shadow_decisions,omitempty"`
	Fresh         bool                    `json:"everything_ran_fresh"`
	Cold          bool                    `json:"cold"`
	Complete      bool                    `json:"complete"`
	AuditStore    string                  `json:"audit_store,omitempty"`
	AuditSeed     *uint64                 `json:"audit_seed,omitempty"`
	AuditTests    []AuditCandidate        `json:"audit_tests,omitempty"`
	Exact         *ExactAdmissionEvidence `json:"exact_admission,omitempty"`
	Profile       string                  `json:"exact_profile_sha256,omitempty"`
	FinalControls []string                `json:"exact_final_controls,omitempty"`
}

var errColdPending = errors.New("another cold run is pending")

// runPlan is the state machine. Its caller has checked the canonical inventory;
// it independently validates the executable plan before acquiring a lease.
func runPlan(ctx context.Context, opts Options, services verify.Services,
	inventory tierInventory, raw []byte,
) (code int, returnErr error) {
	exact := opts.ExactCold
	var admission ExactAdmission
	var exactScope verifyexec.Executor
	if exact != nil {
		var ok bool
		admission, ok = services.Executor.(ExactAdmission)
		if !ok || exact.Placement == nil {
			return refuse(opts.Output, errors.New("exact admission or typed placement unavailable"))
		}
		exactScope = exactNoSwap{admission}
		services.Executor = exactLane{exactScope, exact.Placement.Setup.ID}
		exact.quiet = &exactQuiet{begin: admission.BeginQuiet}
	}
	var decoded tierInventory
	if err := strictjson.DecodeExtensible(raw, &decoded, strictjson.UnlimitedLimits()); err != nil ||
		!reflect.DeepEqual(decoded, inventory) {
		return refuse(opts.Output, errors.New("execution plan differs from the inventory bytes"))
	}
	if err := validatePlan(inventory); err != nil {
		return refuse(opts.Output, err)
	}
	if opts.Mutants || opts.Matrix {
		return refuse(opts.Output, errors.New("experiments must use the cold run entry point"))
	}
	if opts.ColdLockDir == "" {
		opts.ColdLockDir = opts.AnchorDir
	}
	if opts.AuditDir == "" {
		opts.AuditDir = filepath.Join(filepath.Dir(opts.AnchorDir), "audit")
	}
	if opts.AuditBudget == 0 {
		opts.AuditBudget = 30 * time.Second
	}
	if !filepath.IsAbs(opts.AnchorDir) || !filepath.IsAbs(opts.RunDir) ||
		!filepath.IsAbs(opts.ColdLockDir) || !filepath.IsAbs(opts.AuditDir) {
		return refuse(opts.Output,
			errors.New("anchor, audit, run and cold lock directories must be absolute"))
	}
	var anchor anchorBody
	if !opts.Cold {
		var err error
		anchor, err = latestAnchor(opts.AnchorDir, opts.RunDir, planDigest(raw))
		if err == nil {
			err = verifyAnchorPlan(anchor, inventory)
		}
		if err != nil {
			_, writeErr := fmt.Fprintln(opts.Output,
				"No usable cold anchor. Run verify full --cold when available.", coldCost(opts.Root))
			return 4, writeErr
		}
	}
	if len(inventory.LiveOnly) != 0 {
		if err := liveonly.Validate(inventory.LiveOnly); err != nil {
			return refuse(opts.Output, fmt.Errorf("invalid live-only inventory: %w", err))
		}
		// One sharded pass may take the place of the two whole-package suites.
		whole, sharded := false, false
		for _, leg := range inventory.Legs {
			whole = whole || leg.ID == "merge.go" || leg.ID == "cold.unsharded"
			sharded = sharded || (leg.Kind == "sharded" && leg.Class != "separate")
		}
		if !coldReplacesMerge(inventory) && (whole || !sharded) {
			return refuse(opts.Output, errors.New(
				"live-only execution requires the matching cold and merge suites"))
		}
	}
	if opts.Slots == nil || opts.Maps == nil || opts.VerifyImage == nil || services.Executor == nil {
		return 2, errors.New("full verification needs a slot, live trust, maps and an executor")
	}
	if _, ok := opts.Maps.(MapExecutorBinder); !ok {
		return refuse(opts.Output, errors.New("map collector cannot enforce its aggregate CPU budget"))
	}
	var lock *os.File
	if opts.Cold {
		var err error
		lock, err = acquireColdLock(opts.ColdLockDir)
		if err != nil {
			if errors.Is(err, errColdPending) {
				return refuse(opts.Output, err)
			}
			return 2, err
		}
		defer lock.Close()
		if err := os.MkdirAll(opts.AnchorDir, 0o700); err != nil {
			return 2, fmt.Errorf("prepare cold anchor directory: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return 2, err
	}
	var requestedRun string
	if exact != nil {
		requestedRun = exact.RunKey
	}
	runID, runPath, err := createRun(opts.RunDir, requestedRun)
	if err != nil {
		return 2, err
	}
	owner, err := os.OpenFile(filepath.Join(runPath, "owner.lock"),
		os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return 2, err
	}
	defer owner.Close()
	if err := syscall.Flock(int(owner.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return 2, fmt.Errorf("lock full run owner: %w", err)
	}
	started := time.Now().UTC()
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: runID,
		Status: "incomplete", Started: started, Unchecked: "full plan did not complete"}
	record := fullRecord{Schema: "tetra.verify.full-result.v1", Run: runID,
		Fresh: true, Cold: opts.Cold, Maps: "not run", Legs: []legResult{}}
	if exact != nil {
		receipt.Started = exact.Started.UTC()
		receipt.SoakForm = "historical-exact"
		receipt.CheckClass = "cold-exact"
		record.Profile = fmt.Sprintf("%x", sha256.Sum256(exact.raw))
	}
	persisted := false
	if !opts.Cold {
		record.Anchor = strconv.FormatUint(anchor.Number, 10)
	}
	defer func() {
		if !persisted {
			var low *slot.MetadataHeadroomError
			if errors.As(returnErr, &low) {
				receipt.Warnings = append(receipt.Warnings, "full run incomplete: "+returnErr.Error())
			}
			receipt.Ended = time.Now().UTC()
			if err := writeRun(runPath, receipt, record); err != nil {
				code, returnErr = 2, errors.Join(returnErr, err)
			}
		}
	}()
	if len(inventory.LiveOnly) != 0 {
		const notice = "Live-only tests are always fresh by design."
		receipt.Warnings = append(receipt.Warnings, notice)
		if _, err := fmt.Fprintln(opts.Output, notice); err != nil {
			return 2, err
		}
	}
	var exactScratch ExactScratchFiles
	var exactGraph ExactGraphLease
	if exact != nil {
		graphProvider, ok := opts.Slots.(ExactGraphProvider)
		if !ok {
			return 2, errors.New("exact graph refresh has no admitted provider")
		}
		if err := graphProvider.PrepareExactGraph(ctx); err != nil {
			return 2, fmt.Errorf("prepare fresh exact graph: %w", err)
		}
	}
	lease, err := opts.Slots.Acquire(ctx, slot.Full)
	if source, ok := opts.Slots.(interface{ ReservationWarnings() []string }); ok {
		receipt.Warnings = append(receipt.Warnings, source.ReservationWarnings()...)
	}
	if err != nil {
		return 2, fmt.Errorf("acquire full slot: %w", err)
	}
	if lease == nil {
		return 2, errors.New("slot provider returned an empty lease")
	}
	keep := true
	released := false
	defer func() {
		if !released {
			cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := lease.Release(cleanup, keep); err != nil {
				code, returnErr = 2, errors.Join(returnErr, fmt.Errorf("release slot: %w", err))
			}
		}
	}()
	if exact != nil {
		var ok bool
		exactScratch, ok = lease.(ExactScratchFiles)
		if !ok {
			return 2, errors.New("exact Go file fingerprinting has no admitted lease worker")
		}
		exactGraph, ok = lease.(ExactGraphLease)
		if !ok {
			return 2, errors.New("exact graph copy has no admitted lease worker")
		}
	}
	image := lease.Image()
	if err := image.RequireFull(); err != nil || !filepath.IsAbs(lease.Path()) {
		return 2, errors.Join(errors.New("slot is not a full sealed image"), err)
	}
	if err := opts.VerifyImage(ctx, lease); err != nil {
		return 2, fmt.Errorf("verify live image before full run: %w", err)
	}
	if recorder, ok := lease.(interface {
		SaveTreeManifest(context.Context, string) error
	}); ok {
		if err := recorder.SaveTreeManifest(ctx, runPath); err != nil {
			return 2, fmt.Errorf("record image Git tree: %w", err)
		}
	}
	record.Slot = lease.Path()
	receipt.Image, receipt.GitTree, receipt.CaptureLevel = image.Digest, image.GitTree, image.Level
	receipt.Sealed, receipt.ImageKind = image.Sealed, "sealed"
	if _, warning := proof.ReadRuleSettings(lease.Path()); warning != "" {
		receipt.Warnings = append(receipt.Warnings, warning)
	}
	if len(image.Exceptions) != 0 {
		receipt.Exceptions = image.Exceptions
	}
	imageInventory, err := os.ReadFile(filepath.Join(lease.Path(), "scripts/ci/test-tiers.json"))
	if err != nil || !bytes.Equal(raw, imageInventory) {
		return 2, errors.Join(errors.New("sealed image inventory changed before capture"), err)
	}
	// The lease is exclusive. A stable path is necessary because these exact
	// paths are part of the process environment, not normalized proof inputs.
	scratch := filepath.Join(lease.Path(), ".cache/verify-full/work")
	if exact != nil {
		if err := exact.bindImage(lease.Path()); err != nil {
			return 2, err
		}
		scratch, err = os.MkdirTemp(filepath.Join(lease.Path(), ".cache"), "verify-exact-")
		if err != nil {
			return 2, err
		}
		inventory.Environment["TETRA_MEMORY_SOAK_TIER"] = "unset"
		inventory.Environment["TETRA_SURFACE2_EXHAUSTIVE_UNICODE"] = "1"
		inventory.Environment["TETRA_BIDI_CASE_START"] = "unset"
		inventory.Environment["TETRA_BIDI_CASE_END"] = "unset"
	}
	moduleCache := filepath.Join(lease.Path(), ".cache/gomodcache")
	if err := os.MkdirAll(moduleCache, 0o700); err != nil {
		return 2, err
	}
	for _, name := range []string{"gocache", "gotmp", "report", "fresh-cache"} {
		if err := os.MkdirAll(filepath.Join(scratch, name), 0o700); err != nil {
			return 2, err
		}
	}
	if exact != nil {
		for _, name := range []string{"xdg", "objects"} {
			if err := os.Mkdir(filepath.Join(scratch, name), 0o700); err != nil {
				return 2, err
			}
		}
	}
	base := opts.BaseEnvironment
	if base == nil {
		base = os.Environ()
	}
	env := jobEnvironmentFrom(base, inventory.Environment, scratch, moduleCache)
	if opts.LeaseEnvironment != nil {
		env, err = opts.LeaseEnvironment(lease, env)
		if err != nil {
			return 2, fmt.Errorf("bind full job environment: %w", err)
		}
	}
	if exact != nil {
		env = exactEnvironment(env, scratch)
	}
	envHash, err := DigestEnvironment(env)
	if err != nil {
		return 2, err
	}
	receipt.EnvironmentDigest = envHash
	if opts.EnvironmentDigest != nil {
		bound, bindErr := opts.EnvironmentDigest(lease, append([]string(nil), env...))
		if bindErr != nil || bound != receipt.EnvironmentDigest {
			return 2, errors.Join(errors.New("full environment digest does not match the job"), bindErr)
		}
	}
	if collector, ok := opts.Maps.(interface {
		BindMapRun(context.Context, SlotLease, string, string, []string) error
	}); ok {
		if err := collector.BindMapRun(ctx, lease, runID, runPath, env); err != nil {
			return 2, fmt.Errorf("bind full map collection: %w", err)
		}
	}
	versions, err := toolVersions(ctx, services.Executor, runID, lease.Path(), env)
	if err != nil {
		return 2, err
	}
	var scratchID scratchIdentity
	var pinnedModule *os.File
	if pinned, ok := lease.(PinnedModuleLease); ok {
		pinnedModule = pinned.PinnedModuleCache()
		if pinnedModule == nil {
			return 2, errors.New("full lease lost its pinned module cache")
		}
	}
	if opts.Cold || opts.Proofs != nil {
		scratchID, err = scratchDigestsWith(ctx, services.Executor, runID, lease.Path(),
			moduleCache, pinnedModule, env, exactScratch, false)
		if err != nil {
			return 2, fmt.Errorf("identify Go scratch inputs: %w", err)
		}
	}
	if !opts.Cold {
		commits, err := anchorCommitAge(ctx, services.Executor, runID, lease.Path(), env,
			anchor.ToolVersions["git-head"], versions["git-head"])
		if err != nil {
			return 2, fmt.Errorf("measure anchor age: %w", err)
		}
		days := max(0, int(time.Since(anchor.Started)/(24*time.Hour)))
		notice := fmt.Sprintf("cold run %d on tree %s: %d days, %s commits since its recorded HEAD",
			anchor.Number, anchor.Receipt.GitTree, days, commits)
		receipt.Warnings = append(receipt.Warnings, notice)
		if _, err := fmt.Fprintln(opts.Output, "Notice:", notice); err != nil {
			return 2, err
		}
	}
	store := AuditStore{Dir: opts.AuditDir}
	var plans map[string]legProofs
	var candidates []AuditCandidate
	if !opts.Cold && opts.Proofs != nil {
		_, mapsAware := opts.Maps.(FreshMapCollector)
		if !mapsAware {
			receipt.Warnings = append(receipt.Warnings,
				"Proofs refused: the map collector cannot restrict collection to fresh tests.")
		} else if opts.EnvironmentDigest == nil ||
			anchor.Receipt.EnvironmentDigest != receipt.EnvironmentDigest ||
			anchor.ModuleCache == "" || anchor.Toolchain == "" ||
			anchor.ModuleCache != scratchID.ModuleCache || anchor.Toolchain != scratchID.Toolchain {
			receipt.Warnings = append(receipt.Warnings,
				"Proofs refused: environment or Go scratch inputs do not match the cold anchor.")
		} else {
			clear, err := proofFlagsClear(ctx, services.Executor, runID, lease.Path(), env)
			if err != nil {
				return 2, err
			}
			if !clear {
				receipt.Warnings = append(receipt.Warnings,
					"Proofs refused: GOFLAGS may change the discovered source files.")
			} else {
				plans, candidates, err = planProofs(ctx, opts, services.Executor, runID, lease,
					anchor, inventory, env, store)
				if err != nil {
					return 2, err
				}
				if len(candidates) != 0 {
					if err := store.RegisterUse(runID, []proof.Rule{proof.EqualOutput}); err != nil {
						return 2, err
					}
					record.Fresh, record.AuditStore = false, store.Dir
					receipt.EnforcedRules = []string{string(proof.EqualOutput)}
				}
			}
		}
	}
	if err := appendResults(runPath, bytes.NewReader(nil)); err != nil {
		return 2, err
	}
	tests := make(map[string]ledger.Result)
	var omitted []ledger.Result
	legTests := make(map[string][]ledger.Result)
	failed := false
	incomplete := false
	mapLeg := inventoryLeg{}
	liveLeg := inventoryLeg{}
	replaceMerge := opts.Cold && coldReplacesMerge(inventory)
	mergeIndex := -1
	prepared := func(leg inventoryLeg) inventoryLeg {
		leg.ApprovedSkips = inventory.ApprovedSkips
		leg.exact = exact
		if len(inventory.LiveOnly) != 0 &&
			(leg.ID == "merge.go" || leg.ID == "cold.unsharded" || leg.Kind == "sharded") {
			leg.LiveOnly = inventory.LiveOnly
		}
		return leg
	}
	runOne := func(ctx context.Context, leg inventoryLeg) legOutcome {
		var outcome legOutcome
		if opts.RetainMemoryEvidence && leg.ID == "cold.sharded-historical-soaks" {
			leg.memoryEvidence = &goshard.MemoryCapture{
				Directory: filepath.Join(runPath, "memory-evidence"),
				Required:  leg.Cases,
				Binding: goshard.MemoryBinding{
					Run: runID, ImagePath: lease.Path(), Image: image.Digest, Tree: image.GitTree,
					InventorySHA256: planDigest(raw), BaseEnvironmentDigest: envHash,
					ModuleCacheDigest: scratchID.ModuleCache, ToolchainDigest: scratchID.Toolchain,
				},
			}
		}
		if leg.Kind == "live" {
			outcome.result, outcome.results, outcome.err = runLiveOnly(ctx, services.Executor,
				runID, opts.Root, lease.Path(), scratch, runPath, env, inventory.LiveOnly, leg)
		} else {
			executor := services.Executor
			legEnv := env
			if exact != nil && leg.Kind == "sharded" {
				executor = exactScope
			}
			const graphBaseline = "merge.knowledge-graph-baseline"
			if exact != nil && leg.ID == graphBaseline {
				legEnv = slices.DeleteFunc(slices.Clone(env), func(value string) bool {
					return strings.HasPrefix(value, "TETRA_VERIFY_CODEGRAPH_COPY=") ||
						strings.HasPrefix(value, "GRAPHIFY_BIN=")
				})
				legEnv = append(legEnv, "TETRA_VERIFY_CODEGRAPH_COPY="+exact.graphCopy,
					"GRAPHIFY_BIN="+exact.graphify)
			}
			outcome.result, outcome.results, outcome.err = runLeg(ctx, executor, runID,
				lease.Path(), scratch, runPath, legEnv, leg, plans[leg.ID])
			if exact != nil && leg.ID == graphBaseline {
				outcome.result.Environment = append(outcome.result.Environment,
					"TETRA_VERIFY_CODEGRAPH_COPY="+exact.graphCopy,
					"codegraph_copy_digest="+exact.graphDigest)
			}
		}
		return outcome
	}
	// The sharded suite and the other legs are independent, so they run in two
	// lanes at once. A whole-package suite holds every cold compiler slot and
	// keeps the legs in one line.
	var suite, others []inventoryLeg
	whole := false
	requiredJobs := []string{"tool versions", "go toolchain path", "go launcher path"}
	if exact != nil {
		capture, ok := lease.(ExactCaptureRoster)
		if !ok {
			return 2, errors.New("exact capture has no declared stage roster")
		}
		captureJobs, err := exactCaptureJobs(capture.ExactTrustPasses())
		if err != nil {
			return 2, err
		}
		requiredJobs = append(requiredJobs, captureJobs...)
		requiredJobs = append(requiredJobs, ExactGraphRefreshJob, ExactCodeGraphCopyJob,
			ExactSetupTreeHashes, ExactSetupLauncherHash,
			ExactFinalTreeHashes, ExactFinalLauncherHash, ExactFinalCompilerLedgers)
		graphPath, graphDigest, graphify, err := exactGraph.CopyExactCodeGraph(ctx)
		if err != nil || !filepath.IsAbs(graphPath) || !exactSHA256(graphDigest) ||
			!filepath.IsAbs(graphify) || filepath.Clean(graphify) != graphify {
			return 2, errors.Join(errors.New("exact CodeGraph copy has no verified digest"), err)
		}
		exact.graphCopy, exact.graphDigest, exact.graphify = graphPath, graphDigest, graphify
	}
	for _, leg := range inventory.Legs {
		if leg.Class == "separate" || leg.Kind == "maps" || leg.Kind == "live" {
			continue
		}
		whole = whole || leg.ID == "merge.go" || leg.ID == "cold.unsharded"
		if leg.Kind == "sharded" {
			suite = append(suite, prepared(leg))
		} else {
			others = append(others, prepared(leg))
		}
	}
	if len(inventory.LiveOnly) != 0 {
		for _, leg := range inventory.Legs {
			if leg.Class != "separate" && leg.Kind == "live" {
				others = append(others, prepared(leg))
			}
		}
	}
	var lanes *legLanes
	if exact == nil && !whole && len(suite) != 0 && len(others) != 0 {
		// A leg beside the suite may wait for a compiler slot for as long as the
		// suite may run.
		queue := 0.0
		for _, leg := range suite {
			queue += leg.WallSeconds
		}
		for i := range others {
			others[i].queueSeconds = queue
		}
		lanes = startLanes(ctx, [][]inventoryLeg{suite, others}, runOne)
		defer lanes.stop()
	}
	fetch := func(leg inventoryLeg) (legResult, []ledger.Result, error) {
		outcome := legOutcome{}
		if lanes != nil {
			outcome = lanes.take(leg.ID)
		} else {
			outcome = runOne(ctx, leg)
		}
		return outcome.result, outcome.results, outcome.err
	}
	for _, leg := range executionLegs(inventory.Legs, exact != nil) {
		if leg.Class == "separate" {
			continue
		}
		leg = prepared(leg)
		if leg.Kind == "maps" {
			mapLeg = leg
			continue
		}
		if leg.Kind == "live" {
			liveLeg = leg
			if exact != nil {
				result, results, err := fetch(leg)
				result.Tests = results
				legTests[result.ID] = results
				record.Legs = append(record.Legs, result)
				if err != nil || result.Status != "passed" {
					return 2, errors.Join(err, fmt.Errorf("exact live leg did not pass: %s", result.Detail))
				}
				if err := requireExactLive(inventory.LiveOnly, results); err != nil {
					return 2, err
				}
				for _, test := range results {
					mergeTestResult(tests, test)
				}
				requiredJobs = append(requiredJobs, leg.ID)
			}
			continue
		}
		if replaceMerge && leg.ID == "merge.go" {
			mergeIndex = len(record.Legs)
			record.Legs = append(record.Legs, legResult{ID: leg.ID, Kind: leg.Kind,
				Status: "incomplete", Detail: "awaiting cold.unsharded"})
			continue
		}
		result, results, runErr := fetch(leg)
		result.Tests = results
		legTests[leg.ID] = results
		record.Legs = append(record.Legs, result)
		if leg.Kind == "sharded" {
			receipt.Warnings = append(receipt.Warnings, fmt.Sprintf(
				"%s: shard CPU %.3f seconds; maximum shard memory %d bytes",
				leg.ID, result.CPU, result.Memory))
			if warning := lightOverLimit(leg, result.Shards); warning != "" {
				receipt.Warnings = append(receipt.Warnings, warning)
			}
		}
		for _, test := range results {
			if test.Status == "skipped" && test.Proof != "" {
				omitted = append(omitted, test)
			}
			if test.Status == "approved-skip" {
				receipt.Warnings = append(receipt.Warnings,
					fmt.Sprintf("%s: approved skip %s: %s", result.ID, test.ID, test.Detail))
			}
			mergeTestResult(tests, test)
		}
		if runErr != nil {
			return 2, runErr
		}
		if replaceMerge && leg.ID == "cold.unsharded" && mergeIndex >= 0 {
			merge := &record.Legs[mergeIndex]
			merge.Tests = append([]ledger.Result(nil), results...)
			merge.Stdout, merge.Stderr = result.Stdout, result.Stderr
			legTests[merge.ID] = merge.Tests
			merge.Status, merge.ExitCode = "failed", 1
			if result.Status != "passed" {
				merge.Detail = "cold.unsharded did not pass: " + result.Detail
			} else {
				file, err := os.Open(filepath.Join(runPath, result.Stdout))
				if err == nil {
					err = checkMergeTimeout(file)
					err = errors.Join(err, file.Close())
				}
				if err != nil {
					merge.Detail = "cannot prove the 45-minute package timeout: " + err.Error()
				} else {
					merge.Status, merge.ExitCode = "passed", 0
					merge.Detail = "derived from cold.unsharded; all package deadlines passed"
				}
			}
			if merge.Status != "passed" {
				failed = true
			}
		}
		if result.Status != "passed" {
			failed = true
			if exact != nil {
				return 2, fmt.Errorf("exact leg %s did not pass: %s", leg.ID, result.Detail)
			}
		}
		if exact != nil && result.Status == "passed" {
			if leg.Kind == "sharded" {
				requiredJobs = append(requiredJobs, result.ExpectedMeterJobs...)
			} else {
				requiredJobs = append(requiredJobs, leg.ID)
			}
		}
		if result.Status == "incomplete" {
			incomplete = true
			receipt.Warnings = append(receipt.Warnings, result.ID+": "+result.Detail)
		}
	}
	if exact == nil && len(inventory.LiveOnly) != 0 {
		result, results, runErr := fetch(liveLeg)
		result.Tests = results
		legTests[result.ID] = results
		record.Legs = append(record.Legs, result)
		if len(result.Environment) != 0 {
			receipt.Warnings = append(receipt.Warnings,
				"live-only environment: "+strings.Join(result.Environment, ", "))
		}
		for _, test := range results {
			if test.Status == "approved-skip" {
				receipt.Warnings = append(receipt.Warnings,
					fmt.Sprintf("%s: approved skip %s: %s", result.ID, test.ID, test.Detail))
			}
			mergeTestResult(tests, test)
		}
		if mergeIndex >= 0 && record.Legs[mergeIndex].Status == "passed" {
			merge := &record.Legs[mergeIndex]
			if result.Status != "passed" {
				merge.Status, merge.ExitCode = "incomplete", 1
				merge.Detail = "live-only tests did not establish the 45-minute deadline"
			} else if err := checkCombinedLiveTimeout(runPath, merge.Stdout, result.Stdout,
				inventory.LiveOnly[0].Package); err != nil {
				merge.Status, merge.ExitCode, merge.Detail = "failed", 1, err.Error()
			}
			if merge.Status != "passed" {
				failed = true
			}
		}
		if result.Status == "incomplete" {
			incomplete = true
			receipt.Warnings = append(receipt.Warnings, result.ID+": "+result.Detail)
		} else if result.Status != "passed" {
			failed = true
		}
		if runErr != nil {
			return 2, runErr
		}
	}
	mapIndex := len(record.Legs)
	record.Legs = append(record.Legs, legResult{ID: mapLeg.ID, Kind: mapLeg.Kind,
		Status: "incomplete", Detail: "not run: the suite has not passed"})
	for _, plan := range plans {
		if finisher, ok := plan.shadow.(interface {
			FinishShadow(map[string][]ledger.Result) ([]ShadowLegDecision, error)
		}); ok {
			record.Shadow, err = finisher.FinishShadow(legTests)
			if err != nil {
				return 2, fmt.Errorf("finish full shadow comparisons: %w", err)
			}
			if len(record.Shadow) != 0 {
				first := record.Shadow[0]
				notice := fmt.Sprintf("Shadow: %d leg/test decisions; %s: %s",
					len(record.Shadow), first.Test, first.Decisions[0].Detail)
				receipt.Warnings = append(receipt.Warnings, notice)
				if _, err := fmt.Fprintln(opts.Output, notice); err != nil {
					return 2, err
				}
			}
			break
		}
	}
	ids := make([]string, 0, len(tests))
	for id := range tests {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if tests[id].Status != "skipped" || tests[id].Proof == "" {
			result := tests[id]
			if result.Status == "skipped" {
				result.Status = "incomplete"
				result.Detail = "observed skip; approval was not evaluated"
			}
			receipt.Results = append(receipt.Results, result)
		}
	}
	receipt.Results = append(receipt.Results, omitted...)
	if err := ctx.Err(); err != nil {
		return 2, err
	}
	if len(candidates) != 0 {
		sample, auditErr := RunAudit(ctx, AuditOptions{RunID: runID, AnchorID: record.Anchor,
			ImageDir: lease.Path(), Candidates: candidates, Weights: opts.AuditWeights,
			Budget: opts.AuditBudget, Executor: services.Executor, Environment: env, Store: store})
		record.AuditSeed, record.AuditTests = &sample.Seed, sample.Tests
		receipt.Warnings = append(receipt.Warnings, fmt.Sprintf("proof audit seed: %d", sample.Seed))
		receipt.Warnings = append(receipt.Warnings, fmt.Sprintf(
			"passed or proven unchanged since cold run %s on tree %s", record.Anchor,
			anchor.Receipt.GitTree))
		if auditErr != nil {
			receipt.Unchecked = "proof audit did not pass: " + auditErr.Error()
			return 2, auditErr
		}
	}
	if incomplete {
		receipt.Unchecked = "one or more legs were incomplete; see warnings"
		return 2, nil
	}
	if failed {
		receipt.Status = "failed"
		return 1, nil
	}
	var proofInventory map[string]legProofs
	if len(candidates) != 0 {
		proofInventory = plans
	}
	if err := compareGoInventories(inventory, legTests, proofInventory); err != nil {
		return 2, err
	}
	if len(tests) == 0 {
		return 2, errors.New("full plan did not record any Go tests")
	}
	freshIDs, err := freshTopLevel(tests)
	if err != nil {
		return 2, err
	}
	var mapIDs []string
	for _, id := range freshIDs {
		if !isLiveOnly(inventory.LiveOnly, id) {
			mapIDs = append(mapIDs, id)
		}
	}
	freshIDs = mapIDs
	if !opts.Cold {
		for _, id := range freshIDs {
			result := coldMap(anchor, id)
			if !result.Complete {
				warning := fmt.Sprintf("%s ran fresh: cold map incomplete: %s", id, result.Reason)
				receipt.Warnings = append(receipt.Warnings, warning)
				if _, err := fmt.Fprintln(opts.Output, warning); err != nil {
					return 2, err
				}
			}
		}
	}
	var maps []MapResult
	mapStarted := time.Now()
	if opts.SkipMaps {
		// Map collection reruns the long tests under a tracer and costs about as
		// much CPU as the suite, so it is a separate request.
		for _, id := range freshIDs {
			maps = append(maps, MapResult{Test: id, Reason: mapsNotCollected})
		}
	} else {
		mapExecutor := &mapBudgetExecutor{inner: services.Executor, ceiling: mapLeg.CPUSeconds}
		if err := opts.Maps.(MapExecutorBinder).BindMapExecutor(mapExecutor); err != nil {
			record.Legs[mapIndex].Detail = "map budget setup failed: " + err.Error()
			return 2, err
		}
		if collector, ok := opts.Maps.(interface {
			SetFreshResults(map[string]ledger.Result)
		}); ok {
			collector.SetFreshResults(tests)
		}
		mapContext, stopMaps := context.WithTimeout(ctx,
			time.Duration(mapLeg.WallSeconds*float64(time.Second)))
		if opts.Cold || len(candidates) == 0 {
			maps, err = opts.Maps.Collect(mapContext, lease, freshIDs)
		} else {
			maps, err = opts.Maps.(FreshMapCollector).CollectFresh(mapContext, lease, freshIDs)
		}
		mapContextErr := mapContext.Err()
		stopMaps()
		mapCPU, budgetErr := mapExecutor.state()
		record.Legs[mapIndex].CPU = mapCPU
		if budgetErr != nil || mapContextErr != nil {
			record.Maps = "incomplete"
			record.Legs[mapIndex].Detail = errors.Join(budgetErr, mapContextErr).Error()
			record.Legs[mapIndex].Seconds = time.Since(mapStarted).Seconds()
			receipt.Warnings = append(receipt.Warnings, mapLeg.ID+": "+record.Legs[mapIndex].Detail)
			return 2, nil
		}
		if err != nil {
			record.Maps = "failed"
			record.Legs[mapIndex].Detail = "map collection failed: " + err.Error()
			record.Legs[mapIndex].Seconds = time.Since(mapStarted).Seconds()
			return 2, fmt.Errorf("collect maps: %w", err)
		}
	}
	record.MapResults, err = normalizeMaps(freshIDs, maps)
	if err != nil {
		record.Maps = "failed"
		record.Legs[mapIndex].Detail = "invalid map results: " + err.Error()
		record.Legs[mapIndex].Seconds = time.Since(mapStarted).Seconds()
		return 2, fmt.Errorf("collect maps: %w", err)
	}
	record.Maps = mapSummary(record.MapResults)
	record.Legs[mapIndex].Status = "passed"
	record.Legs[mapIndex].Detail = record.Maps
	record.Legs[mapIndex].Seconds = time.Since(mapStarted).Seconds()
	warnings := []string{"maps: " + record.Maps}
	if opts.SkipMaps {
		record.Legs[mapIndex].Detail = "not collected: " + mapsNotCollected
		warnings[0] = "maps: " + mapsNotCollected
	}
	for _, result := range record.MapResults {
		if opts.SkipMaps {
			break
		}
		if !result.Complete {
			warnings = append(warnings, fmt.Sprintf("map %s incomplete: %s", result.Test, result.Reason))
		}
		if result.LedgerReason != "" {
			warnings = append(warnings, fmt.Sprintf("entry ledger %s: %s", result.Test, result.LedgerReason))
		}
	}
	for _, warning := range warnings {
		receipt.Warnings = append(receipt.Warnings, warning)
		if _, err := fmt.Fprintln(opts.Output, warning); err != nil {
			return 2, err
		}
	}
	if err := ctx.Err(); err != nil {
		return 2, err
	}
	if opts.Cold || len(candidates) != 0 {
		executor := services.Executor
		var finalJobs *exactFinalJobs
		if exact != nil {
			finalJobs = &exactFinalJobs{Executor: exactLane{exactScope, exact.Placement.Quiet[0].ID}}
			executor = finalJobs
		}
		finalScratch, err := scratchDigestsWith(ctx, executor, runID, lease.Path(),
			moduleCache, pinnedModule, env, exactScratch, exact != nil)
		if err != nil || finalScratch != scratchID {
			return 2, errors.Join(errors.New("Go scratch inputs changed during the run"), err)
		}
		if exact != nil {
			if !slices.Equal(finalJobs.done, ExactFinalControlIDs()) {
				return 2, errors.New("exact finalization did not produce the two identity controls")
			}
			record.FinalControls = finalJobs.done
			requiredJobs = append(requiredJobs, finalJobs.done...)
		}
	}
	if len(candidates) != 0 {
		affected, err := store.Affected(runID)
		if err != nil || len(affected) != 0 {
			return 2, errors.Join(fmt.Errorf("proof receipt affected by disabled rules: %v", affected), err)
		}
	}
	if err := opts.VerifyImage(ctx, lease); err != nil {
		return 2, fmt.Errorf("verify live image after full run: %w", err)
	}
	cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	err = lease.Release(cleanup, opts.KeepArtifacts || exact != nil)
	cancel()
	released = true
	if err != nil {
		return 2, fmt.Errorf("release slot: %w", err)
	}
	if exact != nil {
		evidence, err := admission.ExactEvidence(ctx, runPath, requiredJobs)
		record.Exact = &evidence
		if err != nil {
			return 2, err
		}
		if err := evidence.validate(); err != nil {
			return 2, err
		}
	}
	receipt.Status, receipt.FullCheckEligible, receipt.Unchecked = "passed", exact == nil, ""
	requireReceipt := receipt.RequireFullCheck
	if exact != nil {
		requireReceipt = receipt.RequireFullImage
	}
	if err := requireReceipt(); err != nil {
		receipt.Status, receipt.FullCheckEligible = "incomplete", false
		return 2, err
	}
	if err := ctx.Err(); err != nil {
		receipt.Status, receipt.FullCheckEligible = "incomplete", false
		return 2, err
	}
	var number uint64
	if opts.Cold && exact == nil {
		number, err = nextAnchorNumber(opts.AnchorDir)
		if err != nil {
			receipt.Status, receipt.FullCheckEligible = "incomplete", false
			return 2, err
		}
		record.Anchor = strconv.FormatUint(number, 10)
	}
	record.Complete = true
	receipt.Ended = time.Now().UTC()
	if err := writeRun(runPath, receipt, record); err != nil {
		receipt.Status, receipt.FullCheckEligible = "incomplete", false
		return 2, err
	}
	persisted = true
	if err := validateMatchingReceipt(opts.RunDir, receipt, exact != nil); err != nil {
		persisted = false
		receipt.Status, receipt.FullCheckEligible, record.Complete = "incomplete", false, false
		return 2, fmt.Errorf("validate completed full receipt: %w", err)
	}
	if opts.Cold && exact == nil {
		if err := ctx.Err(); err != nil {
			persisted = false
			receipt.Status, receipt.FullCheckEligible, record.Complete = "incomplete", false, false
			return 2, err
		}
		anchorTests := make(map[string]proof.AnchorTest, len(tests))
		for id, result := range tests {
			status := "passed"
			if result.Status == "approved-skip" {
				status = "skipped"
			}
			anchorTests[id] = proof.AnchorTest{Status: status}
		}
		for id, result := range tests {
			if result.Status == "approved-skip" {
				top := topLevelID(id)
				if _, ok := anchorTests[top]; ok {
					anchorTests[top] = proof.AnchorTest{Status: "skipped"}
				}
			}
		}
		body := anchorBody{Schema: anchorSchema, Number: number, PlanDigest: planDigest(raw),
			Started: started, ToolVersions: versions, Receipt: receipt, Tests: anchorTests,
			Legs: record.Legs, Maps: record.Maps, MapResults: record.MapResults,
			ModuleCache: scratchID.ModuleCache, Toolchain: scratchID.Toolchain}
		if err := verifyAnchorPlan(body, inventory); err != nil {
			persisted = false
			receipt.Status, receipt.FullCheckEligible, record.Complete = "incomplete", false, false
			return 2, err
		}
		if err := writeAnchor(opts.AnchorDir, opts.RunDir, body); err != nil {
			persisted = false
			receipt.Status, receipt.FullCheckEligible, record.Complete = "incomplete", false, false
			return 2, fmt.Errorf("publish anchor: %w", err)
		}
		if err := ctx.Err(); err != nil {
			persisted = false
			receipt.Status, receipt.FullCheckEligible, record.Complete = "incomplete", false, false
			removeErr := os.Remove(filepath.Join(opts.AnchorDir, fmt.Sprintf("%d.json", number)))
			return 2, errors.Join(err, removeErr)
		}
	}
	message := "Full check passed; everything ran fresh."
	if exact != nil {
		message = "Exact cold plan passed; no light anchor created."
	}
	if len(candidates) != 0 {
		affected, checkErr := store.Affected(runID)
		if checkErr != nil || len(affected) != 0 {
			return 2, errors.Join(
				fmt.Errorf("proof receipt affected by disabled rules: %v", affected), checkErr)
		}
		message = fmt.Sprintf("Full check passed or proven unchanged since cold run %s on tree %s.",
			record.Anchor, anchor.Receipt.GitTree)
	}
	if _, err := fmt.Fprintf(opts.Output, "%s Receipt: %s\n", message, runPath); err != nil {
		persisted = false
		receipt.Status, receipt.FullCheckEligible, record.Complete = "incomplete", false, false
		if opts.Cold && exact == nil {
			removeErr := os.Remove(filepath.Join(opts.AnchorDir, fmt.Sprintf("%d.json", number)))
			return 2, errors.Join(err, removeErr)
		}
		return 2, err
	}
	if exact != nil && ctx.Err() != nil {
		persisted = false
		receipt.Status, receipt.FullCheckEligible, record.Complete = "incomplete", false, false
		return 2, ctx.Err()
	}
	if exact != nil && exact.ResultPath != "" {
		if err := os.WriteFile(exact.ResultPath, []byte(runPath+"\n"), 0o600); err != nil {
			persisted = false
			receipt.Status, record.Complete = "incomplete", false
			return 2, err
		}
	}
	return 0, nil
}

// Compare top-level Go tests with the independently enumerated shard plan.
func mergeTestResult(tests map[string]ledger.Result, test ledger.Result) {
	priority := func(result ledger.Result) int {
		switch result.Status {
		case "failed":
			return 4
		case "approved-skip":
			return 3
		case "skipped":
			if result.Proof == "" {
				return 3
			}
			return 1
		case "passed":
			return 2
		default:
			return 4
		}
	}
	if prior, ok := tests[test.ID]; !ok || priority(test) > priority(prior) {
		tests[test.ID] = test
	}
}

// This catches a successful package process that never called its tests.
func compareGoInventories(inventory tierInventory, results map[string][]ledger.Result,
	proofPlans ...map[string]legProofs,
) error {
	top := func(id string) (string, error) { return topLevelID(id), nil }
	if len(proofPlans) != 0 && len(proofPlans[0]) != 0 {
		index := proofTestIndex(proofPlans[0])
		top = func(id string) (string, error) { return indexedTopLevel(id, index) }
	}
	sharded := map[string]bool{}
	for _, leg := range inventory.Legs {
		if leg.Class != "separate" && leg.Kind == "sharded" {
			for _, test := range results[leg.ID] {
				id, err := top(test.ID)
				if err != nil {
					return err
				}
				sharded[id] = true
			}
		}
	}
	for _, leg := range inventory.Legs {
		if leg.Class == "separate" || leg.Kind != "go" || len(leg.Cases) != 0 {
			continue
		}
		actual := map[string]bool{}
		for _, test := range results[leg.ID] {
			id, err := top(test.ID)
			if err != nil {
				return err
			}
			actual[id] = true
		}
		if len(actual) != len(sharded) {
			return fmt.Errorf("leg %s test inventory differs from the shard inventory", leg.ID)
		}
		for id := range sharded {
			if id == "" || !actual[id] {
				return fmt.Errorf("leg %s did not run the planned test %s", leg.ID, id)
			}
		}
	}
	return nil
}

func topLevelID(id string) string {
	parts := strings.Split(id, "/")
	for i, part := range parts {
		if i > 0 && (strings.HasPrefix(part, "Test") || strings.HasPrefix(part, "Fuzz") ||
			strings.HasPrefix(part, "Example")) {
			return strings.Join(parts[:i+1], "/")
		}
	}
	return ""
}

func acquireColdLock(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(dir, ".cold.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		holder, _ := io.ReadAll(io.LimitReader(file, 1024))
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w: %s", errColdPending, strings.TrimSpace(string(holder)))
		}
		return nil, err
	}
	if err := file.Truncate(0); err != nil {
		file.Close()
		return nil, err
	}
	if _, err := file.WriteString(fmt.Sprintf("pid %d since %s\n", os.Getpid(),
		time.Now().UTC().Format(time.RFC3339))); err != nil {
		file.Close()
		return nil, err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func createRun(dir, id string) (string, string, error) {
	if id != "" {
		date, random, split := strings.Cut(id, "-")
		_, err := time.Parse("20060102T150405", date)
		if !split || err != nil || len(random) != 16 ||
			strings.Trim(random, "0123456789abcdef") != "" {
			return "", "", errors.New("invalid exact run key")
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	if id == "" {
		var random [8]byte
		if _, err := rand.Read(random[:]); err != nil {
			return "", "", err
		}
		id = time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(random[:])
	}
	path := filepath.Join(dir, id)
	return id, path, os.Mkdir(path, 0o700)
}

func writeRun(dir string, receipt ledger.Receipt, record fullRecord) error {
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "full.json"), append(data, '\n'), 0o600); err != nil {
		return err
	}
	writer, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		return err
	}
	err = writer.Append(ledger.Event{Time: time.Now().UTC(), Kind: "end", Status: receipt.Status})
	if closeErr := writer.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return ledger.WriteReceipt(dir, receipt)
}
