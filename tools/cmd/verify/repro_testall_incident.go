package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"time"

	"tetra_language/internal/strictjson"
)

type auditIncidentTime struct {
	Status     string `json:"status"`
	Basis      string `json:"basis,omitempty"`
	ObservedAt string `json:"observed_at,omitempty"`
	Cutoff     string `json:"cutoff,omitempty"`
}

type auditIncidentItem struct {
	Name     string             `json:"name"`
	Status   string             `json:"status"`
	Reason   string             `json:"reason,omitempty"`
	Retained *auditRetainedFile `json:"retained,omitempty"`
}

type auditIncidentView struct {
	Schema           string              `json:"schema"`
	ReceiptSHA256    string              `json:"receipt_sha256"`
	Group            auditReplayGroup    `json:"group"`
	OriginalVerdict  string              `json:"original_verdict"`
	OriginalAttempt  string              `json:"original_attempt_id"`
	Original         auditFailure        `json:"original_failure"`
	Cause            string              `json:"cause"`
	ScopeStatus      string              `json:"scope_status"`
	Scope            *auditIdentity      `json:"scope,omitempty"`
	Lifecycle        string              `json:"lifecycle"`
	Time             auditIncidentTime   `json:"time"`
	RetentionIntent  string              `json:"retention_intent"`
	DiagnosticStatus string              `json:"recorded_diagnostic_status"`
	DiagnosticStream string              `json:"recorded_diagnostic_stream_status,omitempty"`
	RetainedDir      string              `json:"retained_directory"`
	Evidence         []auditIncidentItem `json:"evidence"`
}

func showAuditIncident(args []string, out, diagnostic io.Writer) int {
	flags := flag.NewFlagSet("verify repro --test-all incident", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	var dir, receiptPath, pin, lifecycle, clock, observedAt, cutoff string
	flags.StringVar(&dir, "incident-dir", "", "Existing absolute incident root")
	flags.StringVar(&receiptPath, "receipt", "", "Existing grouped audit result receipt")
	flags.StringVar(&pin, "receipt-sha256", "",
		"Independent digest of the exact grouped result receipt")
	flags.StringVar(&lifecycle, "lifecycle", "",
		"Independently supplied open or closed incident state")
	flags.StringVar(&clock, "time-basis", "", "Independent time source identifier")
	flags.StringVar(&observedAt, "observed-at", "", "Time of observation on that basis (RFC3339)")
	flags.StringVar(&cutoff, "cutoff", "", "Delivery cutoff on that basis (RFC3339)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 4
	}
	if flags.NArg() != 0 || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir ||
		receiptPath == "" || !auditDigest.MatchString(pin) ||
		(lifecycle != "" && lifecycle != "open" && lifecycle != "closed") {
		flags.Usage()
		return 4
	}
	raw, err := auditRead(receiptPath, auditLogLimit)
	var result auditGroupResult
	group := auditReplayGroup{Unit: auditStep, Target: auditTarget, Symptom: auditGroupSymptom}
	if err != nil || auditSHA(raw) != pin ||
		strictjson.Decode(raw, &result, strictjson.DefaultLimits()) != nil ||
		result.Schema != auditGroupResultSchema || result.Group != group || result.OriginalVerdict !=
		"FAIL" ||
		result.Original != (auditFailure{Step: auditStep, ExitCode: 1}) ||
		!auditAttemptID.MatchString(result.OriginalAttemptID) {
		fmt.Fprintln(diagnostic,
			"test-all incident unavailable: grouped audit receipt does not match "+
				"its independent pin and scope")
		return 2
	}
	view := auditIncidentView{
		Schema: "tetra.verify.test-all-incident-view.v1", ReceiptSHA256: pin, Group: result.Group,
		OriginalVerdict: result.OriginalVerdict, OriginalAttempt: result.OriginalAttemptID,
		Original: result.Original, Cause: "unknown", ScopeStatus: "unavailable", Lifecycle: lifecycle,
		Time: auditIncidentTime{Status: "unavailable"}, RetentionIntent: "unavailable",
		DiagnosticStatus: "unavailable", RetainedDir: filepath.Join(group.claimName(), auditRetentionDir),
	}
	switch lifecycle {
	case "open":
		view.RetentionIntent = "hold-for-open-incident"
	case "closed":
		view.RetentionIntent = "not-requested"
	default:
		view.Lifecycle = "unavailable"
	}
	observed, observationErr := time.Parse(time.RFC3339Nano, observedAt)
	ends, cutoffErr := time.Parse(time.RFC3339Nano, cutoff)
	if auditAttemptID.MatchString(clock) && observationErr == nil && cutoffErr == nil {
		view.Time = auditIncidentTime{Status: "supplied", Basis: clock,
			ObservedAt: observed.UTC().Format(time.RFC3339Nano), Cutoff: ends.UTC().Format(time.RFC3339Nano)}
	}
	if replay := result.Diagnostic; replay != nil && replay.Schema == auditReplaySchema &&
		auditAttemptID.MatchString(replay.ID) && replay.ID != result.OriginalAttemptID &&
		replay.AttemptID == result.OriginalAttemptID && replay.Original == result.Original &&
		auditDigest.MatchString(replay.BindingSHA256) && replay.Status == result.DiagnosticStatus &&
		replay.Cause == auditUnknown {
		switch replay.Status {
		case "passed", "failed":
			if replay.ExitCode != nil && auditDigest.MatchString(replay.OutputSHA256) &&
				((replay.Status == "passed" && *replay.ExitCode == 0) || (replay.Status == "failed" &&
					*replay.ExitCode == 1)) {
				view.DiagnosticStatus = replay.Status
			}
		case "incomplete":
			if replay.ExitCode == nil && replay.OutputSHA256 == "" {
				view.DiagnosticStatus = replay.Status
			}
		}
	}
	root, openErr := os.OpenRoot(dir)
	var retained *os.Root
	if openErr == nil {
		defer root.Close()
		groupRoot, err := openAuditIncidentDir(root, group.claimName())
		if err != nil {
			openErr = err
		} else {
			defer groupRoot.Close()
			retained, openErr = openAuditIncidentDir(groupRoot, auditRetentionDir)
			if openErr == nil {
				defer retained.Close()
			}
		}
	}
	project := func(name string, ref *auditRetainedFile, limit int64, valid func([]byte) bool) {
		item := auditIncidentItem{Name: name, Status: "unavailable", Reason: "no-bound-reference"}
		defer func() { view.Evidence = append(view.Evidence, item) }()
		if ref == nil || ref.Name != name || !auditDigest.MatchString(ref.SHA256) ||
			ref.Size < 0 || int64(ref.Size) > limit {
			return
		}
		err := openErr
		var raw []byte
		if err == nil {
			raw, err = readAuditIncidentFile(retained, name, ref.Size)
		}
		switch {
		case errors.Is(err, os.ErrNotExist):
			item.Reason = "missing-without-cutoff-basis"
			if view.Time.Status == "supplied" {
				if observed.Before(ends) {
					item.Status, item.Reason = "pending", "missing-before-cutoff"
				} else {
					item.Reason = "missing-at-or-after-cutoff"
				}
			}
		case err != nil || auditSHA(raw) != ref.SHA256:
			item.Reason = "retained-bytes-unavailable-or-different"
		case valid != nil && !valid(raw):
			item.Reason = "retained-record-not-bound"
		default:
			item.Status, item.Reason, item.Retained = "retained", "", ref
		}
	}

	limits := strictjson.DefaultLimits()
	var inputs auditRetainedInputs
	var claim auditGroupClaim
	inputsBound, claimBound := false, false
	project("inputs.json", result.RetainedInputs, auditLogLimit, func(raw []byte) bool {
		inputsBound = strictjson.Decode(raw, &inputs, limits) == nil &&
			inputs.Schema == "tetra.verify.audit-retained-inputs.v1" &&
			inputs.OriginalAttemptID == result.OriginalAttemptID &&
			auditAttemptID.MatchString(inputs.DiagnosticID) && inputs.DiagnosticID !=
			result.OriginalAttemptID &&
			(result.Diagnostic == nil || inputs.DiagnosticID == result.Diagnostic.ID)
		return inputsBound
	})
	var claimRef *auditRetainedFile
	if inputsBound {
		claimRef = &inputs.Claim
	}
	project("claim.json", claimRef, auditLogLimit, func(raw []byte) bool {
		claimBound = strictjson.Decode(raw, &claim, limits) == nil && claim.Schema ==
			auditGroupClaimSchema &&
			claim.Group == result.Group && claim.OriginalVerdict == result.OriginalVerdict &&
			claim.Original.Original == result.Original && claim.DiagnosticID == inputs.DiagnosticID &&
			claim.Original.Binding.AttemptID == result.OriginalAttemptID &&
			claim.Original.Schema == auditBundleSchema && validAuditBinding(claim.Original.Binding) &&
			auditDigest.MatchString(claim.Original.BindingSHA256) &&
			claim.Original.InputPath == auditPath && auditOID.MatchString(claim.Original.InputBlob) &&
			(result.Diagnostic == nil || result.Diagnostic.BindingSHA256 == claim.Original.BindingSHA256)
		if claimBound {
			view.ScopeStatus, view.Scope = "bound", &claim.Original.Binding.TestAllIdentity
		}
		return claimBound
	})
	binding := claim.Original.Binding
	for _, want := range []struct {
		name, pin string
		limit     int64
	}{
		{"binding.json", claim.Original.BindingSHA256, auditLogLimit},
		{"original-failure.json", binding.DiagnosticSHA256, auditLogLimit},
		{"original.log", binding.OriginalSHA256, auditLogLimit},
		{"audit-input.md", binding.InputSHA256, auditLogLimit},
		{"validator.bin", binding.ExecutableSHA256, 32 << 20},
	} {
		var ref *auditRetainedFile
		if claimBound {
			for i := range inputs.Files {
				f := &inputs.Files[i]
				if f.Name == want.name {
					if ref != nil || f.SHA256 != want.pin {
						ref = nil
						break
					}
					ref = f
				}
			}
		}
		project(want.name, ref, want.limit, func(raw []byte) bool {
			if want.name == "original.log" && string(raw) == auditStatusMismatch {
				view.Cause = "product"
			}
			return true
		})
	}

	var index auditRetainedDiagnostic
	indexBound := false
	project("diagnostic.json", result.RetainedDiagnostic, auditLogLimit, func(raw []byte) bool {
		indexBound = strictjson.Decode(raw, &index, limits) == nil &&
			index.Schema == "tetra.verify.audit-retained-diagnostic.v1" &&
			result.RetainedInputs != nil && index.Inputs == *result.RetainedInputs &&
			view.DiagnosticStatus != "unavailable" && reflect.DeepEqual(index.Replay, *result.Diagnostic) &&
			index.StreamKind == "combined-stdout-stderr"
		if indexBound && index.StreamStatus == "exact" {
			indexBound = index.TerminalStatus == "settled" && index.ExitStatus == "observed" &&
				index.Ledger != nil && index.ObservedExitCode != nil && index.Replay.ExitCode != nil &&
				*index.ObservedExitCode == *index.Replay.ExitCode &&
				index.Stream != nil && index.Stream.SHA256 == index.Replay.OutputSHA256
		}
		return indexBound
	})
	var ledger, stream *auditRetainedFile
	if indexBound {
		ledger, stream = index.Ledger, index.Stream
		switch index.StreamStatus {
		case "exact", "observed", "unavailable":
			view.DiagnosticStream = index.StreamStatus
		}
	}
	project("diagnostic-ledger.jsonl", ledger, auditLogLimit, func(raw []byte) bool {
		return !claimBound || reflect.DeepEqual(decodeAuditReplayLedger(raw, claim.Original),
			&index.Replay)
	})
	project("combined.log", stream, auditLogLimit, nil)
	if err := json.NewEncoder(out).Encode(view); err != nil {
		fmt.Fprintln(diagnostic, "test-all incident view output unavailable")
		return 2
	}
	return 0
}

func openAuditIncidentDir(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("retention path is not a directory")
	}
	return root.OpenRoot(name)
}

func readAuditIncidentFile(root *os.Root, name string, size int) ([]byte, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(size) {
		return nil, errors.New("retained artifact is not a regular file of its pinned size")
	}
	raw, err := io.ReadAll(io.LimitReader(f, int64(size)+1))
	if err != nil || len(raw) != size {
		return nil, errors.New("retained artifact changed during read")
	}
	return raw, nil
}
