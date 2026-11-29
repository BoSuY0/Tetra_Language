package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

const auditGroupClaimSchema = "tetra.verify.test-all-audit-group-claim.v1"
const auditGroupResultSchema = "tetra.verify.test-all-audit-group-result.v1"
const auditGroupSymptom = "audit-status-mismatch"

type auditReplayGroup struct {
	Unit    string `json:"unit"`
	Target  string `json:"target"`
	Symptom string `json:"symptom"`
}

func (g auditReplayGroup) claimName() string {
	return "audit-group-v1-" + auditSHA([]byte(g.Unit+"\x00"+g.Target+"\x00"+g.Symptom))
}

type auditGroupClaim struct {
	Schema          string           `json:"schema"`
	Group           auditReplayGroup `json:"group"`
	OriginalVerdict string           `json:"original_verdict"`
	Original        auditBundle      `json:"original"`
	DiagnosticID    string           `json:"diagnostic_id"`
}

type auditGroupResult struct {
	Schema             string             `json:"schema"`
	Group              auditReplayGroup   `json:"group"`
	OriginalVerdict    string             `json:"original_verdict"`
	OriginalAttemptID  string             `json:"original_attempt_id"`
	Original           auditFailure       `json:"original_failure"`
	DiagnosticStatus   string             `json:"diagnostic_status"`
	Diagnostic         *auditReplay       `json:"diagnostic,omitempty"`
	RetentionStatus    string             `json:"retention_status"`
	RetainedInputs     *auditRetainedFile `json:"retained_inputs,omitempty"`
	RetainedDiagnostic *auditRetainedFile `json:"retained_diagnostic,omitempty"`
}

func reproTestAllGroup(root string, args []string, out, diagnostic io.Writer) int {
	if len(args) != 5 {
		fmt.Fprintln(diagnostic, "usage: verify repro --test-all replay-group "+
			"INCIDENT_DIR BINDING.json FAILURE.json ORIGINAL.log EXECUTABLE")
		return 4
	}
	if runtime.GOOS+"/"+runtime.GOARCH != auditTarget {
		fmt.Fprintln(diagnostic, "test-all grouped repro unavailable: unsupported host target")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var evidence auditOriginalEvidence
	bundle, source, executable, err := loadAuditBundleWithEvidence(ctx, root, args[1:], &evidence)
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all grouped repro unavailable:", err)
		return 2
	}
	if bundle.Binding.OriginalSHA256 != auditSHA([]byte(auditStatusMismatch)) {
		fmt.Fprintln(diagnostic, "test-all grouped repro unavailable: unsupported audit symptom")
		return 2
	}
	group := auditReplayGroup{Unit: bundle.Original.Step, Target: bundle.Binding.Target,
		Symptom: auditGroupSymptom}
	result := auditGroupResult{Schema: auditGroupResultSchema, Group: group, OriginalVerdict: "FAIL",
		OriginalAttemptID: bundle.Binding.AttemptID, Original: bundle.Original,
		DiagnosticStatus: "unavailable", RetentionStatus: "unavailable"}
	id, err := newID()
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all grouped repro unavailable: cannot allocate diagnostic ID")
		return 2
	}
	if id == result.OriginalAttemptID {
		id = "diagnostic-" + id
	}
	claim := auditGroupClaim{Schema: auditGroupClaimSchema, Group: group,
		OriginalVerdict: result.OriginalVerdict, Original: bundle, DiagnosticID: id}
	code := 2
	var dir string
	err = validateAuditIncidentPlacement(root, args[0])
	if err == nil {
		dir, err = claimAuditGroup(args[0], claim)
	}
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all grouped repro unavailable:", err)
	} else {
		code = runRetainedAuditReplay(ctx, dir, claim, evidence, source, executable, &result, diagnostic)
	}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		fmt.Fprintln(diagnostic, "test-all grouped diagnostic output unavailable")
	}
	return code
}

func validateAuditIncidentPlacement(root, incident string) error {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root {
		return errors.New("cannot check incident placement without an absolute clean verify root")
	}
	for _, parent := range [...]string{
		slotTreeBase(root), retiredBase(root), retainedImageBase(root), mutationWorkBase(root),
	} {
		rel, err := filepath.Rel(parent, incident)
		if err == nil && filepath.IsLocal(rel) {
			return errors.New("incident directory must be outside verify-managed disposable trees")
		}
	}
	return nil
}

func claimAuditGroup(incident string, claim auditGroupClaim) (string, error) {
	if resolved, err := filepath.EvalSymlinks(incident); err != nil || resolved != incident ||
		!filepath.IsAbs(incident) {
		return "", errors.New("incident directory must be an existing canonical absolute path")
	}
	root, err := os.OpenRoot(incident)
	if err != nil {
		return "", errors.New("cannot open incident directory")
	}
	defer root.Close()
	state, err := root.Open(".")
	if err != nil {
		return "", errors.New("cannot open incident state")
	}
	defer state.Close()
	info, err := state.Stat()
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return "", errors.New("incident directory must have mode 0700")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
		return "", errors.New("incident directory must belong to the caller")
	}
	name := claim.Group.claimName()
	if err := root.Mkdir(name, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", errors.New("group diagnostic already claimed in this incident")
		}
		return "", errors.New("cannot claim group diagnostic")
	}
	if err := state.Sync(); err != nil {
		return "", errors.New("cannot retain group claim")
	}
	dir, err := root.Open(name)
	if err != nil {
		return "", errors.New("cannot open claimed group")
	}
	defer dir.Close()
	record, err := root.OpenFile(filepath.Join(name, "claim.json"),
		os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", errors.New("cannot create group claim record")
	}
	writeErr := json.NewEncoder(record).Encode(claim)
	if writeErr == nil {
		writeErr = record.Sync()
	}
	closeErr := record.Close()
	if writeErr != nil || closeErr != nil || dir.Sync() != nil {
		return "", errors.New("cannot retain group claim record")
	}
	return filepath.Join(incident, name), nil
}
