//go:build linux && amd64

package auditfacts

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/testallplan"
)

const FactsFile = "audit-execution-facts.json"

const (
	schema         = "tetra.verify.audit-execution-facts.v1"
	executableName = "audit-validator.elf"
	documentName   = "audit-input.md"
	diagnosticName = "audit-diagnostic.log"
	limitDocument  = 1 << 20
	limitTool      = 32 << 20
)

type Request struct {
	Identity       answer.TestAllIdentity
	Repository     string
	PrivateScratch string
	AuditBinary    string
	AuditBinarySHA string
}

type Artifact struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

type Input struct {
	LogicalPath string   `json:"logical_path"`
	GitBlob     string   `json:"git_blob"`
	Read        string   `json:"read_observation"`
	Artifact    Artifact `json:"artifact"`
}

type Launch struct {
	Path       string   `json:"exec_path"`
	Argv       []string `json:"argv"`
	Env        []string `json:"env"`
	Executable Artifact `json:"executable"`
	Toolchain  string   `json:"toolchain"`
}

type Terminal struct {
	StartedAt           time.Time `json:"started_at"`
	EndedAt             time.Time `json:"ended_at"`
	MonotonicDurationNS int64     `json:"monotonic_duration_ns"`
	ExitCode            int       `json:"exit_code"`
}

type Facts struct {
	Schema string `json:"schema"`
	answer.TestAllIdentity
	Step       string    `json:"step"`
	ResultMode string    `json:"result_mode"`
	Target     string    `json:"target"`
	Status     string    `json:"status"`
	Reason     string    `json:"reason,omitempty"`
	Launch     *Launch   `json:"launch,omitempty"`
	Terminal   *Terminal `json:"terminal,omitempty"`
	Input      *Input    `json:"observed_input,omitempty"`
	Diagnostic *Artifact `json:"diagnostic,omitempty"`
}

type Observation struct {
	Directory string
	Facts     Facts
}

func Observe(ctx context.Context, req Request) (obs Observation, err error) {
	obs.Facts = Facts{Schema: schema, Step: answer.TestAllAuditStep,
		ResultMode: testallplan.ResultGate,
		Target:     answer.TestAllAuditTarget, Status: "incomplete", Reason: "invalid-context"}
	if !validRequest(req) {
		return obs, errors.New("invalid pinned audit context, source or scratch boundary")
	}
	obs.Facts.TestAllIdentity = req.Identity
	obs.Facts.Reason = "attempt-unavailable"
	dir := filepath.Join(req.PrivateScratch, "audit-"+digest([]byte(req.Identity.AttemptID)))
	if err := os.Mkdir(dir, 0o700); err != nil {
		return obs, errors.New("audit attempt already claimed or inaccessible")
	}
	obs.Directory = dir
	defer func() {
		if writeErr := retainFacts(dir, obs.Facts); writeErr != nil {
			obs.Facts.Status, obs.Facts.Reason = "incomplete", "receipt-unavailable"
			err = errors.Join(err, writeErr)
		}
	}()
	obs.Facts.Reason = "inputs-unavailable"
	binary, document, blob, err := bindAuditInputs(ctx, req)
	if err != nil {
		return obs, err
	}
	executable, err := retain(dir, executableName, binary)
	if err != nil {
		return obs, errors.New("cannot retain original audit executable")
	}
	input, err := retain(dir, documentName, document)
	if err != nil {
		return obs, errors.New("cannot retain original audit document")
	}
	obs.Facts.Reason = "execution-incomplete"
	output, err := runAudit(ctx, dir, binary, document, executable, &obs.Facts)
	if err != nil {
		return obs, err
	}
	if !retainedMatch(dir, executable, limitTool) || !retainedMatch(dir, input, limitDocument) {
		obs.Facts.Reason = "input-retention-changed"
		return obs, errors.New("retained audit inputs missing or changed")
	}
	obs.Facts.Input = &Input{LogicalPath: answer.TestAllAuditPath, GitBlob: blob,
		Read: "sealed-inode-open-access-close", Artifact: input}
	if obs.Facts.Terminal.ExitCode == 1 {
		obs.Facts.Status = "failed"
	}
	obs.Facts.Reason = "diagnostic-unavailable"
	if output.exceeded {
		return obs, errors.New("audit diagnostic exceeded its retention bound")
	}
	diagnostic, err := retain(dir, diagnosticName, output.Bytes())
	if err != nil || !retainedMatch(dir, diagnostic, limitDocument) {
		return obs, errors.New("cannot retain exact audit diagnostic")
	}
	obs.Facts.Diagnostic = &diagnostic
	obs.Facts.Reason = ""
	if obs.Facts.Terminal.ExitCode == 0 {
		obs.Facts.Status = "passed"
	}
	return obs, nil
}

func retainFacts(dir string, facts Facts) error {
	file, err := os.CreateTemp(dir, ".facts-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(facts)
	if err == nil {
		err = file.Chmod(0o400)
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Link(file.Name(), filepath.Join(dir, FactsFile))
}
