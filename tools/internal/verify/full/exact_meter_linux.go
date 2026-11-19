//go:build linux

package full

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"tetra_language/tools/internal/goshard"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

type ExactRunAuthority interface {
	// CheckReady verifies the admitted bootstrap, graph tooling and actual
	// compiler-hook coverage before fresh graph preparation or source capture.
	CheckReady(context.Context, string, verifyexec.Executor) error
	// ReconcileCompilers verifies transaction coverage independently of the
	// meter and binds the durable compiler ledger and executable inventory.
	ReconcileCompilers(context.Context, string) (peak int, ledger, inventory string, err error)
}

type ExactReplayAuthority interface {
	CheckReplayReady(context.Context, string) error
	RegisterReplay(admission.ExactReplayBinding, ExactReplayValidate) (
		ExactReplayRegistration, error)
}

type ExactReplayValidate func(admission.AuthenticatedReplayLifetime,
	func(context.Context, admission.ExactReplayProvenance) error) error

type ExactReplayRegistration interface {
	Retire(context.Context, verifyexec.Outcome) error
}

type ExactLedgerReader func(context.Context, string) (string, string, error)

type ExactMeterAdmission struct {
	meter       *admission.ExactMeter
	runKey      string
	spec        admission.ExactMeterSpec
	plan        goshard.SealedPlacement
	authority   ExactRunAuthority
	setupJobs   []string
	replay      ExactReplayAuthority
	replayJobs  map[string]admission.ExactReplayBinding
	readLedgers ExactLedgerReader
	mu          sync.Mutex
	closing     bool
	finalizing  bool
	outcomes    []verifyexec.Outcome
	closeOnce   sync.Once
	summary     admission.ExactMeterSummary
	closeErr    error
}

func AdoptExactMeterAdmission(ctx context.Context, plan goshard.SealedPlacement,
	spec admission.ExactMeterSpec, lease admission.ExactBootstrapLease,
	authority ExactRunAuthority, setupJobs []string, replay ExactReplayAuthority,
	replayJobs map[string]admission.ExactReplayBinding, readLedgers ExactLedgerReader,
) (*ExactMeterAdmission, error) {
	if authority == nil || replay == nil || len(replayJobs) == 0 || len(setupJobs) == 0 ||
		readLedgers == nil {
		return nil, errors.New("exact compiler, graph, replay or setup authority is not available")
	}
	for name, binding := range replayJobs {
		if name != binding.Job || binding.RunKey != lease.Expected.RunKey {
			return nil, errors.New("exact replay binding is not in the bootstrapped run")
		}
	}
	if err := checkExactLanePlan(&plan, len(plan.Exact.CPUs)); err != nil {
		return nil, err
	}
	if spec.MaxWeight < 3 || spec.TotalCPUBudgetSeconds <= 0 {
		return nil, errors.New("exact meter needs all original reservations and a run CPU budget")
	}
	lanes := meterLanes(&plan)
	if len(spec.Lanes) == 0 {
		spec.Lanes = lanes
	}
	if !reflect.DeepEqual(spec.Lanes, lanes) {
		return nil, errors.New("exact meter lanes differ from the sealed sharder placement")
	}
	if err := proveHostReservations(&plan, "/sys/devices/system/cpu"); err != nil {
		return nil, err
	}
	meter, boot, err := admission.AdoptExactMeter(ctx, spec, lease)
	if err != nil {
		return nil, err
	}
	result := &ExactMeterAdmission{meter: meter, runKey: lease.Expected.RunKey,
		spec: spec, plan: plan, authority: authority, replay: replay,
		readLedgers: readLedgers,
		replayJobs:  make(map[string]admission.ExactReplayBinding, len(replayJobs)),
		setupJobs:   append([]string{lease.Expected.Job}, setupJobs...),
		outcomes:    []verifyexec.Outcome{boot}}
	for name, binding := range replayJobs {
		result.replayJobs[name] = binding
	}
	return result, nil
}

func meterLanes(plan *goshard.SealedPlacement) []admission.ExactLaneSpec {
	var specs []admission.ExactLaneSpec
	for _, group := range exactLaneGroups(plan) {
		for _, entry := range group {
			phase := admission.ExactWork
			if slices.ContainsFunc(plan.Quiet, func(lane goshard.SealedLane) bool {
				return lane.ID == entry.ID
			}) {
				phase = admission.ExactQuiet
			}
			specs = append(specs, admission.ExactLaneSpec{
				ID: entry.ID, CPUs: exactCPUs(entry.CPUs), Phase: phase,
			})
		}
	}
	return specs
}

func exactCPUs(cpus []int) string {
	parts := make([]string, 0, len(cpus))
	for _, cpu := range slices.Sorted(slices.Values(cpus)) {
		parts = append(parts, strconv.Itoa(cpu))
	}
	return strings.Join(parts, ",")
}

func proveHostReservations(plan *goshard.SealedPlacement, root string) error {
	siblings := func(cpu int) ([]int, error) {
		file := filepath.Join(root, fmt.Sprintf("cpu%d/topology/thread_siblings_list", cpu))
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var cpus []int
		for _, item := range strings.Split(strings.TrimSpace(string(raw)), ",") {
			lo, hi, ranged := strings.Cut(item, "-")
			a, err := strconv.ParseUint(lo, 10, 16)
			if err != nil {
				return nil, fmt.Errorf("invalid CPU topology %s", file)
			}
			b := a
			if ranged {
				b, err = strconv.ParseUint(hi, 10, 16)
				if err != nil || b < a {
					return nil, fmt.Errorf("invalid CPU topology %s", file)
				}
			}
			for n := a; n <= b; n++ {
				cpus = append(cpus, int(n))
			}
		}
		slices.Sort(cpus)
		return cpus, nil
	}
	for _, group := range exactLaneGroups(plan) {
		for _, lane := range group {
			reserved := map[int]bool{}
			for _, cpu := range lane.CPUs {
				cores, err := siblings(cpu)
				if err != nil || !slices.Contains(cores, cpu) {
					return errors.Join(err, fmt.Errorf("unknown physical core for CPU %d", cpu))
				}
				for _, sibling := range cores {
					reserved[sibling] = true
				}
			}
			if len(reserved) != len(lane.ReservedCPUs) {
				return fmt.Errorf("incomplete host reservation for lane %s", lane.ID)
			}
			for _, cpu := range lane.ReservedCPUs {
				if !reserved[cpu] {
					return fmt.Errorf("incomplete host reservation for lane %s", lane.ID)
				}
			}
			if slices.ContainsFunc(plan.Quiet, func(q goshard.SealedLane) bool {
				return q.ID == lane.ID
			}) {
				core, err := siblings(lane.CPUs[0])
				if err != nil || exactCPUs(core) != exactCPUs(lane.CPUs) {
					return errors.Join(err, fmt.Errorf("quiet lane %s is not one full core", lane.ID))
				}
			}
		}
	}
	return nil
}

func (e *ExactMeterAdmission) CheckExactHost(ctx context.Context, root string,
	plan *goshard.SealedPlacement,
) error {
	if plan == nil || !reflect.DeepEqual(*plan, e.plan) {
		return errors.New("exact placement differs from the metered plan")
	}
	if e.replay != nil {
		if err := e.replay.CheckReplayReady(ctx, root); err != nil {
			return err
		}
	}
	return e.authority.CheckReady(ctx, root, e)
}

func (e *ExactMeterAdmission) Run(ctx context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	if job.RunKey != e.runKey {
		return verifyexec.Outcome{}, errors.New("exact job does not use the adopted run key")
	}
	e.mu.Lock()
	closing := e.closing
	e.mu.Unlock()
	if closing {
		return verifyexec.Outcome{}, errors.New("exact meter is closing")
	}
	var lane string
	switch job.Name {
	case ExactGraphRefreshJob, ExactCodeGraphCopyJob, ExactSetupTreeHashes, ExactSetupLauncherHash:
		lane = e.plan.Setup.ID
	case ExactFinalTreeHashes, ExactFinalLauncherHash, ExactFinalCompilerLedgers,
		"exact.final.verify-final-image":
		lane = e.plan.Quiet[0].ID
	}
	if lane != "" && job.ExactLane != lane {
		return verifyexec.Outcome{}, fmt.Errorf("exact job %s is outside its declared lane", job.Name)
	}
	binding, matched := e.replayJobs[job.Name]
	var registration ExactReplayRegistration
	if matched {
		var err error
		ctx, err = admission.WithExactReplayController(ctx, binding,
			func(leaf *admission.ActiveExactLeaf) error {
				token, err := e.replay.RegisterReplay(binding, leaf.ValidateReplay)
				if err != nil || token == nil {
					return errors.Join(errors.New("exact replay has no live registration token"), err)
				}
				registration = token
				return nil
			})
		if err != nil {
			return verifyexec.Outcome{}, err
		}
	}
	out, err := e.meter.Run(ctx, job)
	if registration != nil {
		err = errors.Join(err, registration.Retire(ctx, out))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.outcomes = append(e.outcomes, out)
	return out, err
}

func (e *ExactMeterAdmission) BeginQuiet(ctx context.Context) error {
	return e.meter.BeginQuiet(ctx)
}

func (e *ExactMeterAdmission) Close() error {
	e.closeOnce.Do(func() {
		e.mu.Lock()
		e.closing = true
		e.mu.Unlock()
		e.summary, e.closeErr = e.meter.Close()
	})
	return e.closeErr
}

func (e *ExactMeterAdmission) SaveRawScopes(path string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.closing {
		return errors.New("raw exact scopes require meter closure")
	}
	data, err := json.Marshal(struct {
		Summary admission.ExactMeterSummary `json:"summary"`
		Jobs    []verifyexec.Outcome        `json:"jobs"`
	}{e.summary, e.outcomes})
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func (e *ExactMeterAdmission) ExactEvidence(ctx context.Context, dir string,
	required []string,
) (ExactAdmissionEvidence, error) {
	e.mu.Lock()
	if e.closing || e.finalizing {
		e.mu.Unlock()
		return ExactAdmissionEvidence{}, errors.New("exact finalization already started or closed")
	}
	e.finalizing = true
	e.mu.Unlock()
	peak, compilerLedger, compilerInventory, proofErr := e.authority.ReconcileCompilers(ctx, dir)
	if proofErr == nil {
		ledger, inventory, err := e.readLedgers(ctx, dir)
		if err != nil || ledger != compilerLedger || inventory != compilerInventory {
			proofErr = errors.Join(errors.New("metered compiler ledger bytes differ"), err)
		}
	}
	closeErr := e.Close()
	e.mu.Lock()
	outcomes := slices.Clone(e.outcomes)
	e.mu.Unlock()
	expected := append(slices.Clone(e.setupJobs), required...)
	data, marshalErr := json.Marshal(struct {
		Expected          []string                    `json:"expected_jobs"`
		Summary           admission.ExactMeterSummary `json:"summary"`
		Jobs              []verifyexec.Outcome        `json:"jobs"`
		CompilerLedger    string                      `json:"compiler_ledger_sha256"`
		CompilerInventory string                      `json:"compiler_inventory_sha256"`
	}{expected, e.summary, outcomes, compilerLedger, compilerInventory})
	if marshalErr != nil {
		return ExactAdmissionEvidence{}, errors.Join(marshalErr, proofErr, closeErr)
	}
	writeErr := os.WriteFile(filepath.Join(dir, "exact-scopes.json"), data, 0o600)
	if err := errors.Join(writeErr, proofErr, closeErr, ctx.Err()); err != nil {
		return ExactAdmissionEvidence{}, err
	}
	if err := admission.VerifyExactMeter(e.spec, e.summary, outcomes); err != nil {
		return ExactAdmissionEvidence{}, err
	}
	for _, group := range exactLaneGroups(&e.plan) {
		for _, lane := range group {
			if e.summary.ReservedCPUs[lane.ID] != exactCPUs(lane.ReservedCPUs) {
				return ExactAdmissionEvidence{}, fmt.Errorf("physical reservation changed for lane %s",
					lane.ID)
			}
		}
	}
	if err := reconcileExactJobs(expected, outcomes); err != nil {
		return ExactAdmissionEvidence{}, err
	}
	for name := range e.replayJobs {
		if !slices.Contains(expected, name) {
			return ExactAdmissionEvidence{}, fmt.Errorf("replay job %s was omitted from the census",
				name)
		}
	}
	proof := ExactAdmissionEvidence{Complete: true, CompilerPeak: peak,
		ScopeLedgerSHA256:    fmt.Sprintf("%x", sha256.Sum256(data)),
		CompilerLedgerSHA256: compilerLedger, CompilerInventorySHA256: compilerInventory}
	return proof, proof.validate()
}

func ReadExactCompilerLedgers(dir string) (string, string, error) {
	var digests [2]string
	for i, name := range []string{"exact-compiler-ledger.jsonl", "exact-compiler-inventory.json"} {
		fileName := filepath.Join(dir, name)
		info, err := os.Lstat(fileName)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return "", "", errors.Join(err, fmt.Errorf("missing exact compiler evidence %s", name))
		}
		file, err := os.Open(fileName)
		if err != nil {
			return "", "", err
		}
		opened, statErr := file.Stat()
		hash := sha256.New()
		size, readErr := io.Copy(hash, file)
		if err := errors.Join(statErr, readErr, file.Close()); err != nil {
			return "", "", err
		}
		after, statErr := os.Lstat(fileName)
		if statErr != nil || !os.SameFile(info, opened) || !os.SameFile(info, after) ||
			size != info.Size() || after.Size() != size || after.ModTime() != info.ModTime() {
			return "", "", errors.Join(fmt.Errorf("exact compiler evidence changed: %s", name), statErr)
		}
		digests[i] = fmt.Sprintf("%x", hash.Sum(nil))
	}
	return digests[0], digests[1], nil
}

func reconcileExactJobs(required []string, outcomes []verifyexec.Outcome) error {
	want, seen := map[string]bool{}, map[string]bool{}
	for _, name := range required {
		if name == "" || want[name] {
			return fmt.Errorf("duplicate or empty required exact job %q", name)
		}
		want[name] = true
	}
	sharedVetPassed := false
	for _, outcome := range outcomes {
		record := outcome.ExactMeter
		if record == nil || seen[record.Job] {
			return errors.New("missing or duplicate exact job result")
		}
		name := record.Job
		seen[name] = true
		if name == "vet all" {
			sharedVetPassed = outcome.ExitCode == 0
		}
		if !want[name] && name != "vet all" {
			kind, pkg, ok := strings.Cut(name, " ")
			if !ok || (kind != "vet" && kind != "list") || !want["build "+pkg] {
				return fmt.Errorf("unplanned exact job %s", name)
			}
		}
		if outcome.ExitCode != 0 && name != "vet all" {
			return fmt.Errorf("required exact job %s exited %d", name, outcome.ExitCode)
		}
		if strings.HasPrefix(name, "exact.final.") && record.Phase != string(admission.ExactQuiet) {
			return fmt.Errorf("exact final control %s was not admitted after work drained", name)
		}
	}
	for name := range want {
		if !seen[name] {
			return fmt.Errorf("required metered job did not run: %s", name)
		}
		if pkg, build := strings.CutPrefix(name, "build "); build &&
			pkg != "tetra_language/compiler/tests/memory" && !sharedVetPassed && !seen["vet "+pkg] {
			return fmt.Errorf("no passing shared or package vet for %s", pkg)
		}
	}
	return nil
}
