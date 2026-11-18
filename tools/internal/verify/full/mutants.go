package full

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/mutate"
	"tetra_language/tools/internal/verify/slot"
)

// ExperimentInput binds the informational experiment to the published cold run.
type ExperimentInput struct {
	Lease           SlotLease
	Receipt         ledger.Receipt
	Previous        *Anchor
	PreviousProblem string
	Env             []string
}

// ColdExperiment returns its report and whether an uncertain scope needs the
// source image retained. Its result does not change the published cold receipt.
type ColdExperiment func(context.Context, ExperimentInput) (mutate.Report, bool, error)

// ExperimentConfig carries the requested cap and retention callback before the experiment starts.
type ExperimentConfig struct {
	Run                   ColdExperiment
	TimeLimit             time.Duration
	RetryMetadataHeadroom slot.MetadataHeadroomCheck
}

type heldProvider struct {
	inner SlotProvider
	held  *heldLease
	root  string
	retry slot.MetadataHeadroomCheck
}

type experimentMaps struct {
	inner MapCollector
	run   string
}

func (m *experimentMaps) BindMapExecutor(executor verifyexec.Executor) error {
	binder, ok := m.inner.(MapExecutorBinder)
	if !ok {
		return errors.New("map collector cannot enforce its aggregate CPU budget")
	}
	return binder.BindMapExecutor(executor)
}

func (m *experimentMaps) BindMapRun(ctx context.Context, lease SlotLease,
	run, dir string, env []string) error {
	m.run = run
	if binder, ok := m.inner.(interface {
		BindMapRun(context.Context, SlotLease, string, string, []string) error
	}); ok {
		return binder.BindMapRun(ctx, originalLease(lease), run, dir, env)
	}
	return nil
}

func (m *experimentMaps) Collect(ctx context.Context, lease SlotLease,
	tests []string) ([]MapResult, error) {
	return m.inner.Collect(ctx, originalLease(lease), tests)
}

type heldLease struct {
	inner    SlotLease
	released bool
	copy     *mutate.SourceCopy
	copyErr  error
	moduleID string
	copyWork string
	copyTime time.Duration
}

func (h *heldLease) Path() string             { return h.inner.Path() }
func (h *heldLease) Image() slot.Image        { return h.inner.Image() }
func (h *heldLease) originalLease() SlotLease { return h.inner }
func (h *heldLease) Release(ctx context.Context, keep bool) error {
	h.released = true
	return h.inner.Release(ctx, keep)
}

type heldPinned struct{ *heldLease }

func (h heldPinned) PinnedModuleCache() *os.File {
	return h.inner.(PinnedModuleLease).PinnedModuleCache()
}

type heldTree struct{ *heldLease }

func (h heldTree) SaveTreeManifest(ctx context.Context, dir string) error {
	return h.inner.(interface {
		SaveTreeManifest(context.Context, string) error
	}).
		SaveTreeManifest(ctx, dir)
}

type heldPinnedTree struct{ heldPinned }

func (h heldPinnedTree) SaveTreeManifest(ctx context.Context, dir string) error {
	return h.inner.(interface {
		SaveTreeManifest(context.Context, string) error
	}).
		SaveTreeManifest(ctx, dir)
}

func (p *heldProvider) Acquire(ctx context.Context, level slot.Level) (SlotLease, error) {
	lease, err := p.inner.Acquire(ctx, level)
	if err != nil || lease == nil {
		return lease, err
	}
	p.held = &heldLease{inner: lease}
	if p.root != "" {
		started := time.Now()
		p.held.copyErr = p.held.preserve(ctx, p.root, p.retry)
		p.held.copyTime = time.Since(started)
	}
	_, pinned := lease.(PinnedModuleLease)
	_, tree := lease.(interface {
		SaveTreeManifest(context.Context, string) error
	})
	switch {
	case pinned && tree:
		return heldPinnedTree{heldPinned{p.held}}, nil
	case pinned:
		return heldPinned{p.held}, nil
	case tree:
		return heldTree{p.held}, nil
	default:
		return p.held, nil
	}
}

func (p *heldProvider) ReservationWarnings() []string {
	if source, ok := p.inner.(interface{ ReservationWarnings() []string }); ok {
		return source.ReservationWarnings()
	}
	return nil
}

type moduleCopy struct {
	source string
	id     string
	check  slot.MetadataHeadroomCheck
}

func (m *moduleCopy) Prepare(ctx context.Context, dest string) error {
	source := filepath.Join(m.source, ".cache/gomodcache")
	info, err := os.Lstat(source)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("source module cache is not a real directory")
	}
	sourceID, err := slot.Identity(ctx, source)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "btrfs", "property", "get", "-ts", source, "ro")
	value, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(value)) != "ro=true" {
		return errors.New("source module cache is not a read-only subvolume")
	}
	target := filepath.Join(dest, ".cache/gomodcache")
	if err := slot.CheckMetadataHeadroom(ctx, filepath.Dir(target), m.check); err != nil {
		return err
	}
	cmd = exec.CommandContext(ctx, "btrfs", "subvolume", "snapshot", "-r", source, target)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("copy module cache: %w: %s", err, strings.TrimSpace(string(output)))
	}
	if after, err := slot.Identity(ctx, source); err != nil || sourceID != after {
		return errors.Join(errors.New("source module cache identity changed during copy"), err)
	}
	m.id, err = slot.Identity(ctx, target)
	return err
}

func (h *heldLease) preserve(ctx context.Context, root string,
	retry slot.MetadataHeadroomCheck) error {
	base := filepath.Join(root, ".cache/verify/mutations")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(base, "cold-source-")
	if err != nil {
		return err
	}
	h.copyWork = work
	module := &moduleCopy{source: h.inner.Path(), check: retry}
	h.copy, err = mutate.CopySource(ctx, mutate.Source{Root: h.inner.Path(), Image: h.inner.Image()},
		root, work, filepath.Join(root, ".cache/v"), module, retry)
	h.moduleID = module.id
	return err
}

type copiedLease struct{ copy *mutate.SourceCopy }

func (l copiedLease) Path() string                        { return l.copy.Source.Root }
func (l copiedLease) Image() slot.Image                   { return l.copy.Source.Image }
func (l copiedLease) Release(context.Context, bool) error { return nil }

func (h *heldLease) discardCopy(ctx context.Context) error {
	if h.copy == nil || h.copyErr != nil {
		return nil
	}
	if err := h.copy.Validate(ctx); err != nil {
		return err
	}
	if h.moduleID != "" {
		module := filepath.Join(h.copy.Source.Root, ".cache/gomodcache")
		id, err := slot.Identity(ctx, module)
		if err != nil || id != h.moduleID {
			return errors.Join(errors.New("copied module cache identity changed; retained"), err)
		}
		cmd := exec.CommandContext(ctx, "btrfs", "property", "set", "-ts", module, "ro", "false")
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("unseal copied module cache: %w: %s", err, output)
		}
	}
	if err := h.copy.Discard(ctx); err != nil {
		return err
	}
	return os.Remove(h.copyWork)
}

func relocateEnvironment(env []string, source, copy string) ([]string, error) {
	result := make([]string, 0, len(env))
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, errors.New("invalid cold job environment")
		}
		value = strings.ReplaceAll(value, source, copy)
		if name == "GOCACHE" || name == "GOTMPDIR" {
			rel, err := filepath.Rel(filepath.Join(copy, ".cache"), value)
			if err != nil || !filepath.IsAbs(value) || rel == "." || !filepath.IsLocal(rel) {
				return nil, fmt.Errorf("invalid copied %s", name)
			}
			if err := os.MkdirAll(value, 0o700); err != nil {
				return nil, err
			}
		}
		result = append(result, name+"="+value)
	}
	return result, nil
}

func originalLease(lease SlotLease) SlotLease {
	if held, ok := lease.(interface{ originalLease() SlotLease }); ok {
		return held.originalLease()
	}
	return lease
}

func runColdExperiment(ctx context.Context, opts Options, services verify.Services) (int, error) {
	return runColdExperimentWith(ctx, opts, services, Run)
}

func runColdExperimentWith(ctx context.Context, opts Options, services verify.Services,
	coldSuite func(context.Context, Options, verify.Services) (int, error)) (int, error) {
	if !opts.Cold {
		return refuse(opts.Output, errors.New("mutation experiments require --cold"))
	}
	if opts.Experiment == nil || opts.Experiment.Run == nil || opts.Slots == nil ||
		opts.VerifyImage == nil {
		if _, err := fmt.Fprintln(opts.Output, coldCost(opts.Root)); err != nil {
			return 2, err
		}
		return refuse(opts.Output, errors.New("cold mutation experiment is not configured"))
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
	lockDir := opts.ColdLockDir
	if lockDir == "" {
		lockDir = opts.AnchorDir
	}
	lock, err := acquireColdLock(lockDir)
	if err != nil {
		return refuse(opts.Output, err)
	}
	defer lock.Close()
	previousBody, previousErr := latestAnyAnchor(opts.AnchorDir, opts.RunDir)
	var previous *Anchor
	previousProblem := ""
	if previousErr == nil {
		value := publicAnchor(previousBody)
		previous = &value
	} else if !errors.Is(previousErr, errNoPreviousAnchor) {
		previousProblem = "previous anchor is unavailable or damaged"
	}
	base := filepath.Join(root, ".cache/verify")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return 2, err
	}
	privateLock, err := os.MkdirTemp(base, "experiment-lock-")
	if err != nil {
		return 2, err
	}
	defer func() {
		_ = os.Remove(filepath.Join(privateLock, ".cold.lock"))
		_ = os.Remove(privateLock)
	}()
	configured := opts.Experiment
	provider := &heldProvider{inner: opts.Slots, root: root, retry: configured.RetryMetadataHeadroom}
	opts.Slots, opts.ColdLockDir = provider, privateLock
	var maps *experimentMaps
	if opts.Maps != nil {
		maps = &experimentMaps{inner: opts.Maps}
		opts.Maps = maps
	}
	verifyImage := opts.VerifyImage
	opts.VerifyImage = func(ctx context.Context, lease SlotLease) error {
		return verifyImage(ctx, originalLease(lease))
	}
	var environment []string
	bind := opts.LeaseEnvironment
	opts.LeaseEnvironment = func(lease SlotLease, env []string) ([]string, error) {
		if bind != nil {
			var bindErr error
			env, bindErr = bind(originalLease(lease), env)
			if bindErr != nil {
				return nil, bindErr
			}
		}
		environment = append([]string(nil), env...)
		return env, nil
	}
	if digest := opts.EnvironmentDigest; digest != nil {
		opts.EnvironmentDigest = func(lease SlotLease, env []string) (string, error) {
			return digest(originalLease(lease), env)
		}
	}
	experiment, matrix := configured.Run, opts.Matrix
	opts.Mutants, opts.Matrix, opts.Experiment = false, false, nil
	code, runErr := coldSuite(ctx, opts, services)
	var report mutate.Report
	if configured.TimeLimit > 0 {
		report.Timing = &mutate.Timing{CapSeconds: configured.TimeLimit.Seconds(), CapKnown: true}
	}
	if matrix {
		report.UniqueScope = "unknown: the experiment did not run"
		report.Budget = "unknown: the experiment did not run"
		if previous == nil {
			reason := previousProblem
			if reason == "" {
				reason = "no previous anchor"
			}
			report.Budget = "unknown: " + reason
		}
	}
	var expErr error
	keep := false
	var current anchorBody
	if code == 0 && provider.held != nil && provider.held.released {
		current, expErr = latestAnyAnchor(opts.AnchorDir, opts.RunDir)
		if expErr == nil && current.Receipt.Image != provider.held.Image().Digest {
			expErr = errors.New("published anchor does not match the captured image")
		}
		if expErr == nil && provider.held.copyErr != nil {
			expErr = fmt.Errorf("preserve cold image for experiment: %w", provider.held.copyErr)
			if provider.held.copy != nil {
				expErr = errors.Join(expErr, fmt.Errorf("partial image retained: %s",
					provider.held.copy.Source.Root))
			}
		}
		if expErr == nil && provider.held.copy == nil {
			expErr = errors.New("the preserved cold image is unavailable")
		}
		var copyEnv []string
		if expErr == nil {
			copyEnv, expErr = relocateEnvironment(environment, provider.held.inner.Path(),
				provider.held.copy.Source.Root)
		}
		if expErr == nil {
			report, keep, expErr = experiment(ctx, ExperimentInput{Lease: copiedLease{
				copy: provider.held.copy}, Receipt: current.Receipt, Previous: previous,
				PreviousProblem: previousProblem, Env: copyEnv})
			if expErr == nil {
				switch {
				case report.TimedOut:
					expErr = context.DeadlineExceeded
				case report.Abandoned:
					expErr = mutate.ErrPreempted
				case ctx.Err() != nil:
					expErr = ctx.Err()
				}
			}
		}
	}
	var cleanupTime time.Duration
	if provider.held != nil {
		if keep && provider.held.copy != nil {
			expErr = errors.Join(expErr, fmt.Errorf("source image retained: %s",
				provider.held.copy.Source.Root))
		} else {
			started := time.Now()
			cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			cleanupErr := provider.held.discardCopy(cleanup)
			cancel()
			cleanupTime = time.Since(started)
			if code == 0 {
				expErr = errors.Join(expErr, cleanupErr)
			}
		}
	}
	if provider.held != nil && (report.Timing != nil || provider.held.copyTime > 0) {
		if report.Timing == nil {
			report.Timing = &mutate.Timing{}
		}
		report.Timing.SetupSeconds += provider.held.copyTime.Seconds()
		report.Timing.CleanupSeconds += cleanupTime.Seconds()
		report.Elapsed += provider.held.copyTime + cleanupTime
	}
	if configured.TimeLimit > 0 {
		if report.Timing == nil {
			report.Timing = &mutate.Timing{}
		}
		report.Timing.CapSeconds, report.Timing.CapKnown = configured.TimeLimit.Seconds(), true
	}
	if report.Timing != nil && report.Timing.CapKnown && report.Timing.CapSeconds > 0 {
		report.Timing.OverrunSeconds = 0
		if report.Elapsed.Seconds() > report.Timing.CapSeconds {
			report.Timing.OverrunSeconds = report.Elapsed.Seconds() - report.Timing.CapSeconds
		}
	}
	if code == 0 {
		mode := "mutants"
		if matrix {
			mode = "detection-matrix"
		}
		if current.Receipt.Run != "" {
			body := MutationReport{Schema: mutationReportSchema, Run: current.Receipt.Run,
				Image: current.Receipt.Image, Mode: mode, Report: report}
			if expErr != nil {
				body.Error = expErr.Error()
			}
			if err := WriteMutationReport(filepath.Join(opts.RunDir, body.Run), body); err != nil {
				expErr = errors.Join(expErr, err)
			}
		}
		summary := report.Strength()
		if expErr != nil {
			summary += "; experiment incomplete: " + expErr.Error()
		}
		_, _ = fmt.Fprintln(opts.Output, "Mutation experiment:", summary)
	} else if maps != nil && maps.run != "" {
		dir := filepath.Join(opts.RunDir, maps.run)
		if receipt, err := ledger.ReadReceipt(dir); err == nil && receipt.Image != "" {
			mode := "mutants"
			if matrix {
				mode = "detection-matrix"
				report.Budget = "unknown: the cold run did not pass"
				report.UniqueScope = "unknown: the experiment did not run"
			}
			body := MutationReport{Schema: mutationReportSchema, Run: maps.run,
				Image: receipt.Image, Mode: mode, Report: report,
				Error: "the cold run did not pass; the experiment did not run"}
			if err := WriteMutationReport(dir, body); err != nil {
				_, _ = fmt.Fprintln(opts.Output, "Mutation report unavailable:", err)
			} else {
				_, _ = fmt.Fprintln(opts.Output, "Mutation experiment: not run; cold run did not pass")
			}
		}
	}
	if code == 0 && expErr != nil {
		return 2, expErr
	}
	return code, runErr
}

var errNoPreviousAnchor = errors.New("no previous anchor")

// latestAnyAnchor validates the newest anchor against its own saved plan. It
// allows a changed inventory to be compared with the previous cold run.
func latestAnyAnchor(dir, runDir string) (anchorBody, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return anchorBody{}, errNoPreviousAnchor
	}
	if err != nil {
		return anchorBody{}, err
	}
	var newest uint64
	for _, entry := range entries {
		stem := strings.TrimSuffix(entry.Name(), ".json")
		value, err := strconv.ParseUint(stem, 10, 64)
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") && err == nil &&
			strconv.FormatUint(value, 10) == stem && value > newest {
			newest = value
		}
	}
	if newest == 0 {
		return anchorBody{}, errNoPreviousAnchor
	}
	var peek struct {
		Body struct {
			PlanDigest string `json:"plan_digest"`
		} `json:"body"`
	}
	err = strictjson.DecodeExtensibleFile(filepath.Join(dir, fmt.Sprintf("%d.json", newest)),
		&peek, strictjson.Limits{MaxInputBytes: 128 << 20})
	if err != nil || peek.Body.PlanDigest == "" {
		return anchorBody{}, errors.New("invalid previous anchor")
	}
	return latestAnchor(dir, runDir, peek.Body.PlanDigest)
}

const mutationReportSchema = "tetra.verify.mutation-report.v1"
const mutationReportName = "mutants.json"

// MutationReport is independent of the cold receipt and anchor.
type MutationReport struct {
	Schema string        `json:"schema"`
	Run    string        `json:"run"`
	Image  string        `json:"image"`
	Mode   string        `json:"mode"`
	Report mutate.Report `json:"report"`
	Error  string        `json:"error,omitempty"`
}

type mutationReportFile struct {
	Body   MutationReport `json:"body"`
	SHA256 string         `json:"sha256"`
}

// WriteMutationReport publishes once by an atomic link in the run directory.
func WriteMutationReport(dir string, report MutationReport) error {
	if err := validateMutationReport(dir, report); err != nil {
		return err
	}
	digest, err := checksum(report)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(mutationReportFile{Body: report, SHA256: digest}, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".mutants-")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err := file.Write(append(raw, '\n')); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Link(name, filepath.Join(dir, mutationReportName)); err != nil {
		return fmt.Errorf("publish mutation report: %w", err)
	}
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

// ReadMutationReport detects corruption without changing the cold receipt.
func ReadMutationReport(dir string) (MutationReport, error) {
	var stored mutationReportFile
	if err := strictjson.DecodeFile(filepath.Join(dir, mutationReportName), &stored,
		strictjson.Limits{MaxInputBytes: 64 << 20}); err != nil {
		return MutationReport{}, fmt.Errorf("damaged mutation report: %w", err)
	}
	digest, err := checksum(stored.Body)
	if err != nil || digest != stored.SHA256 {
		return MutationReport{}, errors.New("damaged mutation report: checksum mismatch")
	}
	if err := validateMutationReport(dir, stored.Body); err != nil {
		return MutationReport{}, fmt.Errorf("damaged mutation report: %w", err)
	}
	return stored.Body, nil
}

func validateMutationReport(dir string, report MutationReport) error {
	if !filepath.IsAbs(dir) || report.Schema != mutationReportSchema ||
		report.Run == "" || filepath.Base(dir) != report.Run || report.Image == "" ||
		(report.Mode != "mutants" && report.Mode != "detection-matrix") {
		return errors.New("invalid mutation report identity")
	}
	receipt, err := ledger.ReadReceipt(dir)
	if err != nil || receipt.Run != report.Run || receipt.Image != report.Image {
		return errors.Join(errors.New("mutation report does not match the cold receipt"), err)
	}
	return nil
}
