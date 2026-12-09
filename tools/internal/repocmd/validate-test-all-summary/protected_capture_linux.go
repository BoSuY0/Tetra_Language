//go:build linux

package command

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/tools/internal/verify/testallplan"
)

type capturedWrapperReport struct {
	protected    protectedAttemptReport
	localFailure *shadowFailure
	unavailable  map[string]string
}

func (p protectedExpected) reconcileLocalCapture(
	reportDir string, providerContext *protectedIdentity,
) (capturedWrapperReport, error) {
	result := capturedWrapperReport{protected: protectedAttemptReport{Status: "incomplete"}}
	if providerContext == nil || *providerContext != p.identity || len(p.units) == 0 {
		return result, fmt.Errorf("missing or mismatching independent provider context")
	}
	dir := filepath.Join(reportDir, captureDir)
	for _, path := range []string{reportDir, dir} {
		if info, err := os.Lstat(path); err != nil || !info.IsDir() {
			return result, fmt.Errorf("capture has no regular report directory")
		}
	}
	id := captureIdentity{Identity: p.identity.shadowIdentity, PlanSHA: p.identity.PlanSHA256}
	state, err := readCaptureState(reportDir)
	if err != nil || state.identity() != id || state.Plan.Schema != testallplan.SchemaV2 ||
		state.Plan.Platform != p.identity.Target ||
		state.Plan.ContractSHA256 != p.identity.ContractSHA256 || !state.Plan.HasFullStepIDs() {
		return result, fmt.Errorf("capture plan does not match the independently pinned wrapper")
	}
	obligations := make(map[string]testallplan.Obligation)
	for _, unit := range testallplan.FullObligations() {
		obligations[unit.ID] = unit
	}
	validFailure := func(f *shadowFailure) bool {
		return f != nil && p.units[f.Step].ID != "" &&
			obligations[f.Step].Disposition == testallplan.Required &&
			f.ExitCode > 0 && f.ExitCode <= 255
	}
	var sticky captureFailure
	_, err = readShadowJSON(filepath.Join(dir, "primary-failure.json"), &sticky)
	if err == nil {
		if sticky.captureIdentity != id || !validFailure(&sticky.shadowFailure) {
			return result, fmt.Errorf("retained local failure does not match the planned attempt")
		}
		result.localFailure = &sticky.shadowFailure
	} else if !os.IsNotExist(err) {
		return result, fmt.Errorf("read retained local failure: %w", err)
	}
	var obs shadowObservation
	_, err = readShadowJSON(filepath.Join(reportDir, captureObservation), &obs)
	if err == nil {
		if obs.Schema != shadowObservationSchema || obs.shadowIdentity != id.Identity ||
			obs.PlanSHA256 != id.PlanSHA {
			return result, fmt.Errorf("capture observation does not match the planned attempt")
		}
	} else if !os.IsNotExist(err) {
		return result, fmt.Errorf("read capture observation: %w", err)
	}
	if result.localFailure == nil && validFailure(obs.RequiredFailure) {
		result.localFailure = obs.RequiredFailure
	}

	result.unavailable = make(map[string]string)
	files, err := os.ReadDir(dir)
	if err != nil {
		return result, err
	}
	var events []protectedEvent
	attempt := shadowAttempt{observation: obs}
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), "-terminal.json") {
			continue
		}
		var row struct {
			captureStep
			TerminalExit *int `json:"exit_code"`
		}
		if _, err := readShadowJSON(filepath.Join(dir, file.Name()), &row); err != nil {
			result.unavailable[file.Name()] = "terminal bytes missing or invalid"
			continue
		}
		u := p.units[row.Step]
		switch {
		case u.ID == "" || row.Schema != captureTerminalSchema || row.captureIdentity != id:
			result.unavailable[file.Name()] = "terminal does not match the planned attempt"
		case row.ResultMode != u.Kind || row.Disposition != obligations[u.ID].Disposition ||
			row.Target != obligations[u.ID].Target:
			result.unavailable[file.Name()] = "terminal mode, target, or disposition missing or wrong"
		case row.TerminalExit == nil || *row.TerminalExit < 0 || *row.TerminalExit > 255:
			result.unavailable[file.Name()] = "terminal exit missing or invalid"
		case !boundCaptureTerminal(reportDir, file.Name(), row.captureStep, u, attempt):
			result.unavailable[file.Name()] = "terminal log or smoke evidence missing or invalid"
		default:
			outcome := "passed"
			if *row.TerminalExit != u.ExitCode {
				outcome = "failed"
			}
			events = append(events, protectedEvent{ID: row.Step, Kind: row.ResultMode,
				Target: u.Target, Outcome: outcome, HasExit: true, ExitCode: *row.TerminalExit,
				ArtifactSHA256: row.Log.SHA256})
		}
	}
	result.protected = p.reconcile(*providerContext, events, nil, nil)
	return result, nil
}

func boundCaptureTerminal(reportDir, record string, step captureStep, unit protectedUnit,
	attempt shadowAttempt,
) bool {
	if len(record) < 2 || step.Log.Status != "bound" || ordinal(record) < 1 ||
		validateLogOrdinal(step.Log.Path, ordinal(record)) != nil ||
		checkShadowLogPath(reportDir, step.Log.Path) != nil ||
		step.Log.SHA256 != attempt.observation.Artifacts[step.Log.Path] ||
		attempt.readArtifact(step.Log.Path, filepath.Join(reportDir, step.Log.Path), io.Discard) != nil {
		return false
	}
	if unit.ArtifactName == "" {
		return step.Smoke == nil && step.ExpectedRuntime == nil
	}
	runtime := unit.Kind == testallplan.ResultRun
	if step.Smoke == nil || step.Smoke.Status != "bound" || step.Smoke.Path != unit.ArtifactName ||
		step.ExpectedRuntime == nil || *step.ExpectedRuntime != runtime ||
		step.Smoke.SHA256 != attempt.observation.Artifacts[unit.ArtifactName] {
		return false
	}
	var raw bytes.Buffer
	return attempt.readArtifact(unit.ArtifactName,
		filepath.Join(reportDir, unit.ArtifactName), &raw) == nil &&
		diagnosticSmokeMatches(raw.Bytes(), smokeEvidence{
			target: unit.Target, file: unit.ArtifactName, runtime: runtime,
		})
}
