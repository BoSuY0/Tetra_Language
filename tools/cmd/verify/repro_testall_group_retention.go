package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

const auditRetentionDir = "retained"

type auditRetainedFile struct {
	Name   string `json:"name"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
}

type auditRetainedInputs struct {
	Schema            string              `json:"schema"`
	OriginalAttemptID string              `json:"original_attempt_id"`
	DiagnosticID      string              `json:"diagnostic_id"`
	Claim             auditRetainedFile   `json:"claim"`
	Files             []auditRetainedFile `json:"files"`
}

type auditRetainedDiagnostic struct {
	Schema           string             `json:"schema"`
	Inputs           auditRetainedFile  `json:"inputs"`
	Replay           auditReplay        `json:"replay"`
	ObservedExitCode *int               `json:"observed_exit_code,omitempty"`
	ExitStatus       string             `json:"exit_status"`
	TerminalStatus   string             `json:"terminal_status"`
	Ledger           *auditRetainedFile `json:"ledger,omitempty"`
	StreamKind       string             `json:"stream_kind"`
	StreamStatus     string             `json:"stream_status"`
	Stream           *auditRetainedFile `json:"stream,omitempty"`
}

type auditReplayCapture struct {
	binding  auditBinding
	stream   bytes.Buffer
	exitCode *int
	complete bool
}

func (capture *auditReplayCapture) Run(
	ctx context.Context, job verifyexec.Job,
) (verifyexec.Outcome, error) {
	output, ok := job.Stdout.(*auditOutput)
	if !ok || job.Stderr != output ||
		!slices.Equal(job.Argv, capture.binding.Argv) || !slices.Equal(job.Env, capture.binding.Env) {
		return verifyexec.Outcome{}, errors.New("diagnostic invocation differs from retained binding")
	}
	output.Writer = io.MultiWriter(output.Writer, &capture.stream)
	result, err := (verifyexec.Direct{}).Run(ctx, job)
	capture.recordOutcome(result, err, output.exceeded)
	return result, err
}

func (capture *auditReplayCapture) recordOutcome(
	result verifyexec.Outcome, err error, exceeded bool,
) {
	if result.ExitCode >= 0 && (err == nil || result.ExitCode > 0) {
		capture.exitCode = &result.ExitCode
	}
	capture.complete = err == nil && !exceeded
}

func runRetainedAuditReplay(
	ctx context.Context, dir string, claim auditGroupClaim, original auditOriginalEvidence,
	source, executable []byte, result *auditGroupResult, diagnostic io.Writer,
) int {
	inputs, err := retainAuditInputs(dir, claim, original, source, executable)
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all grouped replay input retention unavailable:", err)
		return 2
	}
	result.RetainedInputs, result.RetentionStatus = &inputs, "incomplete"
	capture := &auditReplayCapture{binding: claim.Original.Binding}
	replay, err := runAuditReplayWithID(ctx, dir, claim.DiagnosticID, claim.Original,
		source, executable, capture)
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all grouped diagnostic unavailable:", err)
	}
	if replay.ID == "" {
		return 2
	}
	result.DiagnosticStatus, result.Diagnostic = replay.Status, &replay
	index, complete, err := retainAuditDiagnostic(dir, claim, inputs, replay, capture)
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all grouped diagnostic retention incomplete:", err)
	}
	result.RetainedDiagnostic = index
	if complete {
		result.RetentionStatus = "complete"
	}
	return 1
}

func retainAuditInputs(
	dir string, claim auditGroupClaim, original auditOriginalEvidence, source, executable []byte,
) (auditRetainedFile, error) {
	claimBytes, err := auditRead(filepath.Join(dir, "claim.json"), auditLogLimit)
	expected, marshalErr := json.Marshal(claim)
	if err != nil || marshalErr != nil || !bytes.Equal(claimBytes, append(expected, '\n')) {
		return auditRetainedFile{}, errors.New("durable audit claim missing or changed")
	}
	stored := filepath.Join(dir, auditRetentionDir)
	if err := os.Mkdir(stored, 0o700); err != nil {
		return auditRetainedFile{}, errors.New("cannot create exclusive audit retention directory")
	}
	if err := syncAuditRetentionDir(dir); err != nil {
		return auditRetainedFile{}, err
	}
	claimRef, err := writeAuditRetainedFile(stored, "claim.json", claimBytes)
	if err != nil {
		return auditRetainedFile{}, err
	}
	manifest := auditRetainedInputs{
		Schema:            "tetra.verify.audit-retained-inputs.v1",
		OriginalAttemptID: claim.Original.Binding.AttemptID,
		DiagnosticID:      claim.DiagnosticID, Claim: claimRef,
	}
	binding := claim.Original.Binding
	for _, file := range []struct {
		name, digest string
		data         []byte
	}{
		{"binding.json", claim.Original.BindingSHA256, original.binding},
		{"original-failure.json", binding.DiagnosticSHA256, original.failure},
		{"original.log", binding.OriginalSHA256, original.log},
		{"audit-input.md", binding.InputSHA256, source},
		{"validator.bin", binding.ExecutableSHA256, executable},
	} {
		if auditSHA(file.data) != file.digest {
			return auditRetainedFile{}, fmt.Errorf("verified bytes missing or changed: %s", file.name)
		}
		ref, err := writeAuditRetainedFile(stored, file.name, file.data)
		if err != nil {
			return auditRetainedFile{}, err
		}
		manifest.Files = append(manifest.Files, ref)
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		return auditRetainedFile{}, err
	}
	return writeAuditRetainedFile(stored, "inputs.json", raw)
}

func retainAuditDiagnostic(
	dir string, claim auditGroupClaim, inputs auditRetainedFile, replay auditReplay,
	capture *auditReplayCapture,
) (*auditRetainedFile, bool, error) {
	stored := filepath.Join(dir, auditRetentionDir)
	index := auditRetainedDiagnostic{
		Schema: "tetra.verify.audit-retained-diagnostic.v1", Inputs: inputs, Replay: replay,
		ExitStatus: "unavailable", TerminalStatus: "incomplete", StreamKind: "combined-stdout-stderr",
		StreamStatus: "unavailable",
	}
	if capture.exitCode != nil && *capture.exitCode >= 0 {
		index.ObservedExitCode, index.ExitStatus = capture.exitCode, "observed"
	}
	var retentionErr error
	ledger, err := auditRead(filepath.Join(dir, "diagnostic", "ledger.jsonl"), auditLogLimit)
	switch {
	case err != nil || !reflect.DeepEqual(decodeAuditReplayLedger(ledger, claim.Original), &replay):
		retentionErr = errors.New("settled diagnostic ledger unavailable")
	default:
		ref, err := writeAuditRetainedFile(stored, "diagnostic-ledger.jsonl", ledger)
		if err != nil {
			retentionErr = err
		} else {
			index.Ledger = &ref
		}
	}
	if index.Ledger != nil && index.ObservedExitCode != nil && replay.ExitCode != nil &&
		*index.ObservedExitCode == *replay.ExitCode {
		index.TerminalStatus = "settled"
	} else {
		retentionErr = errors.Join(retentionErr, errors.New("numeric diagnostic terminal not settled"))
	}
	stream := capture.stream.Bytes()
	exact := index.TerminalStatus == "settled" && capture.complete &&
		auditSHA(stream) == replay.OutputSHA256
	if len(stream) > 0 || exact {
		ref, err := writeAuditRetainedFile(stored, "combined.log", stream)
		if err != nil {
			retentionErr = errors.Join(retentionErr, err)
		} else {
			index.Stream, index.StreamStatus = &ref, "observed"
			if exact {
				index.StreamStatus = "exact"
			}
		}
	}
	if index.StreamStatus != "exact" {
		retentionErr = errors.Join(retentionErr, errors.New("exact diagnostic stream unavailable"))
	}
	raw, err := json.Marshal(index)
	if err != nil {
		return nil, false, errors.Join(retentionErr, err)
	}
	ref, err := writeAuditRetainedFile(stored, "diagnostic.json", raw)
	if err != nil {
		return nil, false, errors.Join(retentionErr, err)
	}
	return &ref, index.TerminalStatus == "settled" && index.StreamStatus == "exact", retentionErr
}

func writeAuditRetainedFile(dir, name string, data []byte) (auditRetainedFile, error) {
	var ref auditRetainedFile
	file, err := os.CreateTemp(dir, ".retain-")
	if err != nil {
		return ref, fmt.Errorf("cannot stage retained %s", name)
	}
	defer os.Remove(file.Name())
	n, writeErr := file.Write(data)
	if writeErr == nil && n == len(data) {
		writeErr = file.Chmod(0o400)
	}
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if closeErr := file.Close(); writeErr != nil || closeErr != nil || n != len(data) {
		return ref, fmt.Errorf("cannot write retained %s", name)
	}
	stored, err := auditRead(file.Name(), int64(len(data)))
	if err != nil || !bytes.Equal(stored, data) {
		return ref, fmt.Errorf("retained %s readback differs", name)
	}
	if err := os.Link(file.Name(), filepath.Join(dir, name)); err != nil {
		return ref, fmt.Errorf("cannot publish exclusive retained %s", name)
	}
	if err := syncAuditRetentionDir(dir); err != nil {
		return ref, err
	}
	return auditFileRef(name, data), nil
}

func auditFileRef(name string, data []byte) auditRetainedFile {
	return auditRetainedFile{Name: name, Size: len(data), SHA256: auditSHA(data)}
}

func syncAuditRetentionDir(dir string) error {
	file, err := os.Open(dir)
	if err != nil {
		return errors.New("cannot open audit retention directory")
	}
	defer file.Close()
	if err := file.Sync(); err != nil {
		return errors.New("cannot sync audit retention directory")
	}
	return nil
}
