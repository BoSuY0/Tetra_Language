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
	// CheckReady verifies the admitted bootstrap, current graph and actual
	// compiler-hook coverage before source capture or required workloads.
	CheckReady(context.Context, string, verifyexec.Executor) error
	// ReconcileCompilers verifies transaction coverage independently of the
	// meter and binds the durable compiler ledger and executable inventory.
	ReconcileCompilers(context.Context, string) (peak int, ledger, inventory string, err error)
}

type ExactReplayAuthority interface {
	CheckReplayReady(context.Context, string) error
	RegisterReplay(admission.ExactReplayBinding, *admission.ActiveExactLeaf) error
	DrainReplay(admission.ExactReplayBinding) error
}

type ExactMeterAdmission struct {
	meter      *admission.ExactMeter
	runKey     string
	spec       admission.ExactMeterSpec
	plan       goshard.SealedPlacement
	authority  ExactRunAuthority
	setupJobs  []string
	replay     ExactReplayAuthority
	replayJobs map[string]admission.ExactReplayBinding
	mu         sync.Mutex
	outcomes   []verifyexec.Outcome
	closeOnce  sync.Once
	summary    admission.ExactMeterSummary
	closeErr   error
}

func AdoptExactMeterAdmission(ctx context.Context, plan goshard.SealedPlacement,
	spec admission.ExactMeterSpec, lease admission.ExactBootstrapLease,
	authority ExactRunAuthority, setupJobs []string, replay ExactReplayAuthority,
	replayJobs map[string]admission.ExactReplayBinding,
) (*ExactMeterAdmission, error) {
	if authority == nil || replay == nil || len(replayJobs) == 0 || len(setupJobs) == 0 {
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
		replayJobs: make(map[string]admission.ExactReplayBinding, len(replayJobs)),
		setupJobs:  append([]string{lease.Expected.Job}, setupJobs...),
		outcomes:   []verifyexec.Outcome{boot}}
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
	binding, matched := e.replayJobs[job.Name]
	if matched {
		var err error
		ctx, err = admission.WithExactReplayController(ctx, binding,
			func(leaf *admission.ActiveExactLeaf) error {
				return e.replay.RegisterReplay(binding, leaf)
			})
		if err != nil {
			return verifyexec.Outcome{}, err
		}
	}
	out, err := e.meter.Run(ctx, job)
	if matched {
		err = errors.Join(err, e.replay.DrainReplay(binding))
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
	e.closeOnce.Do(func() { e.summary, e.closeErr = e.meter.Close() })
	return e.closeErr
}

func (e *ExactMeterAdmission) ExactEvidence(ctx context.Context, dir string,
	required []string,
) (ExactAdmissionEvidence, error) {
	if err := e.Close(); err != nil {
		return ExactAdmissionEvidence{}, err
	}
	e.mu.Lock()
	outcomes := slices.Clone(e.outcomes)
	e.mu.Unlock()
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
	expected := append(slices.Clone(e.setupJobs), required...)
	if err := reconcileExactJobs(expected, outcomes); err != nil {
		return ExactAdmissionEvidence{}, err
	}
	for name := range e.replayJobs {
		if !slices.Contains(expected, name) {
			return ExactAdmissionEvidence{}, fmt.Errorf("replay job %s was omitted from the census",
				name)
		}
	}
	data, err := json.Marshal(struct {
		Expected []string                    `json:"expected_jobs"`
		Summary  admission.ExactMeterSummary `json:"summary"`
		Jobs     []verifyexec.Outcome        `json:"jobs"`
	}{expected, e.summary, outcomes})
	if err != nil {
		return ExactAdmissionEvidence{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "exact-scopes.json"), data, 0o600); err != nil {
		return ExactAdmissionEvidence{}, err
	}
	peak, compilerLedger, compilerInventory, err := e.authority.ReconcileCompilers(ctx, dir)
	if err != nil {
		return ExactAdmissionEvidence{}, err
	}
	for _, evidence := range []struct{ name, digest string }{
		{"exact-compiler-ledger.jsonl", compilerLedger},
		{"exact-compiler-inventory.json", compilerInventory},
	} {
		fileName := filepath.Join(dir, evidence.name)
		info, err := os.Lstat(fileName)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return ExactAdmissionEvidence{}, errors.Join(err,
				fmt.Errorf("missing or invalid exact compiler evidence %s", evidence.name))
		}
		file, err := os.Open(fileName)
		if err != nil {
			return ExactAdmissionEvidence{}, err
		}
		hash := sha256.New()
		_, readErr := io.Copy(hash, file)
		if err := errors.Join(readErr, file.Close()); err != nil {
			return ExactAdmissionEvidence{}, err
		}
		if evidence.digest != fmt.Sprintf("%x", hash.Sum(nil)) {
			return ExactAdmissionEvidence{}, fmt.Errorf("exact compiler evidence changed: %s",
				evidence.name)
		}
	}
	proof := ExactAdmissionEvidence{Complete: true, CompilerPeak: peak,
		ScopeLedgerSHA256:    fmt.Sprintf("%x", sha256.Sum256(data)),
		CompilerLedgerSHA256: compilerLedger, CompilerInventorySHA256: compilerInventory}
	return proof, proof.validate()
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
