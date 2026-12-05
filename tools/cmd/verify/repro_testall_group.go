package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"tetra_language/internal/strictjson"
)

const testAllFailureSchema = "tetra.test-all.shadow-failure.v1"
const auditStatusMismatch = "validate-ownership-audit: audit status = not-achieved, want achieved\n"

var failureTarget = regexp.MustCompile(`^[a-z0-9][a-z0-9_/-]{0,63}$`)

type testAllFailureRecord struct {
	Schema string `json:"schema"`
	auditIdentity
	Target json.RawMessage `json:"target,omitempty"`
	First  auditFailure    `json:"first_required_failure"`
	Log    struct {
		Status string `json:"status"`
		SHA256 string `json:"sha256"`
	} `json:"log"`
}

type testAllFailureKey struct {
	Unit     string `json:"unit"`
	Target   string `json:"target,omitempty"`
	Symptom  string `json:"symptom"`
	ExitCode int    `json:"exit_code"`
}

type testAllTerminal struct {
	auditIdentity
	Original auditFailure `json:"original_failure"`
}

type testAllFailureAttempt struct {
	testAllTerminal
	Conflict      bool                  `json:"conflicting_terminal,omitempty"`
	Cause         string                `json:"cause"`
	CauseEvidence *testAllAuditEvidence `json:"cause_evidence,omitempty"`
	Deliveries    []testAllDelivery     `json:"deliveries"`
}

type testAllDelivery struct {
	ReportSHA256     string                `json:"report_sha256"`
	Target           string                `json:"target,omitempty"`
	TargetStatus     string                `json:"target_status"`
	LogStatus        string                `json:"log_status"`
	LogSHA256        string                `json:"log_sha256,omitempty"`
	VerifiedAudit    *testAllAuditEvidence `json:"verified_audit,omitempty"`
	DiagnosticStatus string                `json:"diagnostic_status"`
	Diagnostic       *auditReplay          `json:"diagnostic,omitempty"`
}

type testAllAuditEvidence struct {
	Target        string `json:"target"`
	BindingSHA256 string `json:"binding_sha256"`
	LogSHA256     string `json:"log_sha256"`
	ReportSHA256  string `json:"report_sha256"`
}

type testAllFailureGroup struct {
	testAllFailureKey
	Attempts []testAllFailureAttempt `json:"attempts"`
}

type testAllFailureGroups struct {
	Schema            string                `json:"schema"`
	OriginalVerdict   string                `json:"original_verdict"`
	UnavailableInputs []int                 `json:"unavailable_inputs,omitempty"`
	AuditEvidence     string                `json:"audit_evidence,omitempty"`
	Groups            []testAllFailureGroup `json:"groups"`
}

func groupTestAll(root string, paths []string, out, diagnostic io.Writer) int {
	var evidence []string
	if len(paths) >= 5 && paths[0] == "--audit-evidence" {
		evidence, paths = paths[1:5], paths[5:]
	}
	if len(paths) == 0 || len(paths) > 256 || slices.Contains(paths, "--audit-evidence") {
		fmt.Fprintln(diagnostic, "usage: verify repro --test-all group "+
			"[--audit-evidence BINDING.json FAILURE.json ORIGINAL.log EXECUTABLE] FAILURE.json ...")
		return 4
	}
	report := testAllFailureGroups{
		Schema: "tetra.verify.test-all-failure-groups.v1", OriginalVerdict: "INCOMPLETE",
		Groups: []testAllFailureGroup{}}
	var verified auditBundle
	if evidence != nil {
		report.AuditEvidence = "unavailable"
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		if bundle, _, _, err := loadAuditBundle(ctx, root, evidence); err == nil {
			verified = bundle
		}
		cancel()
	}
	state, _ := auditState(root, false)
	terminals := make(map[testAllTerminal][]testAllDelivery)
	seen := make(map[string]bool)
	for i, path := range paths {
		raw, err := auditRead(path, auditLogLimit)
		if err != nil {
			report.UnavailableInputs = append(report.UnavailableInputs, i+1)
			continue
		}
		var failure testAllFailureRecord
		if strictjson.DecodeExtensible(raw, &failure, strictjson.DefaultLimits()) != nil ||
			failure.Schema != testAllFailureSchema ||
			!validFailureIdentity(failure.auditIdentity) ||
			failure.First.ExitCode < 1 || failure.First.ExitCode > 255 ||
			len(failure.First.Step) > 256 || strings.TrimSpace(failure.First.Step) == "" ||
			strings.ContainsFunc(failure.First.Step, unicode.IsControl) {
			report.UnavailableInputs = append(report.UnavailableInputs, i+1)
			continue
		}
		sum := auditSHA(raw)
		if seen[sum] {
			continue
		}
		seen[sum] = true
		target, targetStatus := failureTargetFact(failure.Target)
		delivery := testAllDelivery{ReportSHA256: sum, Target: target, TargetStatus: targetStatus,
			LogStatus: "unavailable", DiagnosticStatus: "unavailable"}
		if failure.Log.Status == "bound" && auditDigest.MatchString(failure.Log.SHA256) {
			delivery.LogStatus, delivery.LogSHA256 = "bound", failure.Log.SHA256
		}
		effectiveTarget := target
		if verified.Binding.DiagnosticSHA256 == sum &&
			verified.Binding.TestAllIdentity == failure.auditIdentity &&
			verified.Original == failure.First {
			report.AuditEvidence = "verified"
			delivery.VerifiedAudit = &testAllAuditEvidence{
				Target: verified.Binding.Target, BindingSHA256: verified.BindingSHA256,
				LogSHA256: verified.Binding.OriginalSHA256, ReportSHA256: sum,
			}
			effectiveTarget = delivery.VerifiedAudit.Target
		}
		if (effectiveTarget == "" || effectiveTarget == auditTarget) && delivery.LogStatus == "bound" {
			dir, bundle, ok := groupedAuditBundle(state, failure, sum)
			if ok {
				delivery.Diagnostic = groupedAuditReplay(dir, bundle)
			}
			if delivery.Diagnostic != nil {
				delivery.DiagnosticStatus = delivery.Diagnostic.Status
			}
		}
		terminal := testAllTerminal{failure.auditIdentity, failure.First}
		terminals[terminal] = append(terminals[terminal], delivery)
	}
	grouped := make(map[testAllFailureKey][]testAllFailureAttempt)
	counts := make(map[auditIdentity]int)
	for terminal, deliveries := range terminals {
		byTarget := make(map[string][]testAllDelivery)
		for _, delivery := range deliveries {
			target := delivery.Target
			if delivery.VerifiedAudit != nil {
				target = delivery.VerifiedAudit.Target
			}
			byTarget[target] = append(byTarget[target], delivery)
		}
		unknown := byTarget[""]
		delete(byTarget, "")
		switch len(byTarget) {
		case 0:
			byTarget[""] = unknown
			counts[terminal.auditIdentity]++
		case 1:
			for target := range byTarget {
				byTarget[target] = append(byTarget[target], unknown...)
			}
			counts[terminal.auditIdentity]++
		default:
			counts[terminal.auditIdentity] += len(byTarget)
			if len(unknown) > 0 {
				byTarget[""] = unknown
			}
		}
		for target, delivered := range byTarget {
			key := testAllFailureKey{Unit: terminal.Original.Step, Target: target,
				Symptom: "terminal-exit", ExitCode: terminal.Original.ExitCode}
			attempt := testAllFailureAttempt{testAllTerminal: terminal, Cause: "unknown",
				Deliveries: delivered}
			for _, delivery := range delivered {
				audit := delivery.VerifiedAudit
				if audit == nil {
					continue
				}
				if delivery.Target != "" && delivery.Target != audit.Target {
					attempt.Conflict = true
				}
				if audit.LogSHA256 == auditSHA([]byte(auditStatusMismatch)) {
					attempt.Cause = "product"
					attempt.CauseEvidence = audit
				}
			}
			slices.SortFunc(delivered, func(a, b testAllDelivery) int {
				return cmp.Compare(a.ReportSHA256, b.ReportSHA256)
			})
			grouped[key] = append(grouped[key], attempt)
		}
	}
	code := 2
	if len(grouped) > 0 {
		code, report.OriginalVerdict = 1, "FAIL"
	}
	for key, attempts := range grouped {
		for i := range attempts {
			attempts[i].Conflict = attempts[i].Conflict || counts[attempts[i].auditIdentity] > 1
		}
		slices.SortFunc(attempts, func(a, b testAllFailureAttempt) int {
			return cmp.Or(cmp.Compare(a.AttemptID, b.AttemptID),
				cmp.Compare(a.Deliveries[0].ReportSHA256, b.Deliveries[0].ReportSHA256))
		})
		report.Groups = append(report.Groups, testAllFailureGroup{key, attempts})
	}
	slices.SortFunc(report.Groups, func(a, b testAllFailureGroup) int {
		return cmp.Or(cmp.Compare(a.Unit, b.Unit), cmp.Compare(a.Target, b.Target),
			cmp.Compare(a.Symptom, b.Symptom), cmp.Compare(a.ExitCode, b.ExitCode))
	})
	if err := json.NewEncoder(out).Encode(report); err != nil {
		fmt.Fprintln(diagnostic, "test-all failure group output unavailable")
	}
	return code
}

func validFailureIdentity(id auditIdentity) bool {
	return auditOID.MatchString(id.CandidateSHA) && auditOID.MatchString(id.CandidateTree) &&
		len(id.CandidateSHA) == len(id.CandidateTree) && auditAttemptID.MatchString(id.AttemptID) &&
		auditDigest.MatchString(id.PlanSHA256) && id.Profile == "separate.test-all-"+id.Mode &&
		(id.Mode == "quick" || id.Mode == "full" || id.Mode == "stabilization")
}

func failureTargetFact(raw json.RawMessage) (target, status string) {
	if len(raw) == 0 {
		return "", "absent"
	}
	if strictjson.Decode(raw, &target, strictjson.DefaultLimits()) != nil ||
		!failureTarget.MatchString(target) {
		return "", "invalid"
	}
	if target == "unknown" {
		return "", "unknown"
	}
	return target, "known"
}

func groupedAuditBundle(
	state string, failure testAllFailureRecord, sum string,
) (string, auditBundle, bool) {
	var bundle auditBundle
	if state == "" || failure.First != (auditFailure{Step: auditStep, ExitCode: 1}) ||
		failure.Log.Status != "bound" {
		return "", bundle, false
	}
	dir := filepath.Join(state, auditSHA([]byte(failure.AttemptID)))
	if resolved, err := filepath.EvalSymlinks(dir); err != nil || resolved != dir {
		return "", bundle, false
	}
	raw, err := auditRead(filepath.Join(dir, "bundle.json"), auditLogLimit)
	if err != nil || strictjson.Decode(raw, &bundle, strictjson.DefaultLimits()) != nil ||
		bundle.Schema != auditBundleSchema || !auditDigest.MatchString(bundle.BindingSHA256) ||
		!validAuditBinding(bundle.Binding) || bundle.Binding.TestAllIdentity != failure.auditIdentity ||
		bundle.Binding.DiagnosticSHA256 != sum || bundle.Binding.OriginalSHA256 != failure.Log.SHA256 ||
		bundle.Original != failure.First || bundle.InputPath != auditPath ||
		!auditOID.MatchString(bundle.InputBlob) || len(bundle.InputBlob) != len(failure.CandidateTree) {
		return "", auditBundle{}, false
	}
	return dir, bundle, true
}

func groupedAuditReplay(dir string, bundle auditBundle) *auditReplay {
	dir = filepath.Join(dir, "diagnostic")
	if resolved, err := filepath.EvalSymlinks(dir); err != nil || resolved != dir {
		return nil
	}
	raw, err := auditRead(filepath.Join(dir, "ledger.jsonl"), auditLogLimit)
	if err != nil {
		return nil
	}
	return decodeAuditReplayLedger(raw, bundle)
}

func decodeAuditReplayLedger(raw []byte, bundle auditBundle) *auditReplay {
	records := bytes.Split(raw, []byte{'\n'})
	var start, end auditReplay
	if len(records) != 3 || len(records[2]) != 0 ||
		strictjson.Decode(records[0], &start, strictjson.DefaultLimits()) != nil ||
		strictjson.Decode(records[1], &end, strictjson.DefaultLimits()) != nil {
		return nil
	}
	expected := auditReplay{Schema: auditReplaySchema, ID: start.ID,
		AttemptID: bundle.Binding.AttemptID, BindingSHA256: bundle.BindingSHA256,
		Original: bundle.Original, Cause: auditUnknown, Status: "started"}
	if start != expected || !auditAttemptID.MatchString(start.ID) || start.ID == start.AttemptID {
		return nil
	}
	switch end.Status {
	case "passed", "failed":
		if end.ExitCode == nil || !auditDigest.MatchString(end.OutputSHA256) ||
			(end.Status == "passed" && *end.ExitCode != 0) ||
			(end.Status == "failed" && *end.ExitCode != 1) {
			return nil
		}
	case "incomplete":
		if end.ExitCode != nil || end.OutputSHA256 != "" {
			return nil
		}
	default:
		return nil
	}
	expected.Status, expected.ExitCode = end.Status, end.ExitCode
	expected.OutputSHA256 = end.OutputSHA256
	if end != expected {
		return nil
	}
	return &end
}
