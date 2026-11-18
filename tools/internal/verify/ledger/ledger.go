// Package ledger stores durable run events and receipts.
package ledger

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/slot"
)

type Result struct {
	ID      string  `json:"id"`
	Status  string  `json:"status"`
	Proof   string  `json:"proof,omitempty"`
	Seconds float64 `json:"seconds,omitempty"`
	Detail  string  `json:"detail,omitempty"`
}

var skipOutput = regexp.MustCompile(`^\s*[^\n]*\.go:[0-9]+: (.*)\s*$`)
var errNoTestFailure = errors.New("no test failure recorded")

// SkipMessage extracts the message emitted by Go's test skip output.
func SkipMessage(output string) string {
	if match := skipOutput.FindStringSubmatch(output); len(match) == 2 {
		return match[1]
	}
	return ""
}

type CapturePhase struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
	Count   int     `json:"count,omitempty"`
	Error   string  `json:"error,omitempty"`
}

type Receipt struct {
	Schema                 string                         `json:"schema"`
	Run                    string                         `json:"run"`
	SharedRun              string                         `json:"shared_run,omitempty"`
	Status                 string                         `json:"status"`
	CheckClass             string                         `json:"check_class,omitempty"`
	Owner                  string                         `json:"owner,omitempty"`
	RetainedImage          string                         `json:"retained_image,omitempty"`
	PassImageOmitted       bool                           `json:"pass_image_omitted,omitempty"`
	QuickCandidatesDigest  string                         `json:"quick_candidates_digest,omitempty"`
	QuickCandidates        *[]string                      `json:"-"`
	Image                  string                         `json:"image,omitempty"`
	ImageKind              string                         `json:"image_kind,omitempty"`
	CaptureLevel           slot.Level                     `json:"capture_level,omitempty"`
	Sealed                 bool                           `json:"sealed"`
	FullCheckEligible      bool                           `json:"full_check_eligible"`
	GitTree                string                         `json:"git_tree,omitempty"`
	EnvironmentDigest      string                         `json:"environment_digest,omitempty"`
	SoakForm               string                         `json:"memory_soak_form,omitempty"`
	Exceptions             map[string]slot.ExceptionState `json:"writable_input_exceptions,omitempty"`
	CapturePhases          []CapturePhase                 `json:"capture_phases,omitempty"`
	RunPhases              []CapturePhase                 `json:"run_phases,omitempty"`
	ScratchInventory       string                         `json:"scratch_inventory,omitempty"`
	ScratchInventoryDigest string                         `json:"scratch_inventory_digest,omitempty"`
	Started                time.Time                      `json:"started"`
	Ended                  time.Time                      `json:"ended,omitempty"`
	Results                []Result                       `json:"results"`
	EnforcedRules          []string                       `json:"enforced_rules,omitempty"`
	Warnings               []string                       `json:"warnings,omitempty"`
	Unchecked              string                         `json:"unchecked"`
}

type Event struct {
	Time     time.Time `json:"time"`
	Kind     string    `json:"kind"`
	Test     string    `json:"test,omitempty"`
	SoakForm string    `json:"memory_soak_form,omitempty"`
	Status   string    `json:"status,omitempty"`
	Seconds  float64   `json:"seconds,omitempty"`
	// Present only for one passing top-level test in a successful process.
	ProcessSeconds   float64 `json:"process_seconds,omitempty"`
	Detail           string  `json:"detail,omitempty"`
	CPUSeconds       float64 `json:"cpu_seconds,omitempty"`
	QueueWaitSeconds float64 `json:"queue_wait_seconds,omitempty"`
	MemoryPeakBytes  int64   `json:"memory_peak_bytes,omitempty"`
	Load1            float64 `json:"load_1m,omitempty"`
}

// TimedEvent includes a duration even when a phase did not run.
type TimedEvent struct {
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"`
	Test    string    `json:"test,omitempty"`
	Status  string    `json:"status,omitempty"`
	Seconds float64   `json:"seconds"`
	Detail  string    `json:"detail,omitempty"`
}

// RequireFullImage rejects quick and live-tree receipts for full checks and anchors.
// A caller must also establish that its complete test plan passed.
func (r Receipt) RequireFullImage() error {
	return (slot.Image{Level: r.CaptureLevel, Sealed: r.Sealed,
		Digest: r.Image, GitTree: r.GitTree}).RequireFull()
}

// RequireFullCheck rejects incomplete or non-full receipts for commit acceptance.
func (r Receipt) RequireFullCheck() error {
	if err := r.RequireFullImage(); err != nil {
		return err
	}
	if !r.FullCheckEligible || r.Status != "passed" {
		return fmt.Errorf("a passed full-check receipt is required")
	}
	return nil
}

type Writer struct {
	mu  sync.Mutex
	f   *os.File
	err error
}

func Open(path string) (*Writer, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return &Writer{f: f}, nil
}

func (w *Writer) Append(value any) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return w.err
	}
	b, err := json.Marshal(value)
	if err != nil {
		w.err = err
		return err
	}
	b = append(b, '\n')
	if _, err = w.f.Write(b); err != nil {
		w.err = err
		return err
	}
	w.err = w.f.Sync()
	return w.err
}

func (w *Writer) Close() error { return w.f.Close() }

// WriteReceipt atomically publishes a complete JSON receipt.
func WriteReceipt(dir string, r Receipt) error {
	if r.QuickCandidates != nil {
		raw, err := json.Marshal(*r.QuickCandidates)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		r.QuickCandidatesDigest = "sha256:" + hex.EncodeToString(sum[:])
		if err := writeCandidateFile(dir, raw); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".receipt-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(append(b, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(dir, "receipt.json"))
}

func writeCandidateFile(dir string, raw []byte) error {
	path := filepath.Join(dir, "quick-candidates.json")
	if old, err := os.ReadFile(path); err == nil {
		if string(old) != string(raw) {
			return fmt.Errorf("captured candidate list changed")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(dir, ".quick-candidates-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Link(name, path); err != nil {
		return err
	}
	return nil
}

// ReadReceipt treats a missing, malformed or nonterminal receipt as incomplete.
func ReadReceipt(dir string) (Receipt, error) {
	return readValidatedReceipt(dir, nil)
}

// proofUse names the audit state that a proof-using receipt depends on.
// auditRefusal marks a refusal that depends on the audit state, which lives
// outside the run directory and can change while the run files stay the same.
type auditRefusal struct{ error }

func (e auditRefusal) Unwrap() error { return e.error }

type proofUse struct {
	store string
	rules []string
}

func readValidatedReceipt(dir string, use *proofUse) (Receipt, error) {
	receiptBodies.Lock()
	defer receiptBodies.Unlock()
	r, path, identity, cacheable, err := readReceiptBody(dir)
	if err != nil {
		return r, err
	}
	if r.Schema != "tetra.verify.receipt.v1" || r.Status == "" || r.Status == "running" {
		return r, fmt.Errorf("receipt is incomplete")
	}
	if r.PassImageOmitted && (r.Status != "passed" || !r.Sealed || r.Image == "" ||
		r.CaptureLevel != slot.Quick ||
		r.CheckClass != "quick" || r.RetainedImage != "" || r.SharedRun != "") {
		return r, fmt.Errorf("invalid passing image omission")
	}
	if r.ScratchInventory != "" || r.ScratchInventoryDigest != "" {
		if r.ScratchInventory != "scratch-files.jsonl" {
			return r, fmt.Errorf("scratch inventory reference is invalid")
		}
		file, err := os.OpenFile(filepath.Join(dir, r.ScratchInventory),
			os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return r, fmt.Errorf("scratch inventory is unavailable: %w", err)
		}
		info, statErr := file.Stat()
		if statErr != nil || !info.Mode().IsRegular() {
			_ = file.Close()
			return r, fmt.Errorf("scratch inventory is not a regular file")
		}
		hash := sha256.New()
		_, readErr := io.Copy(hash, file)
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || (r.ScratchInventoryDigest != "" &&
			r.ScratchInventoryDigest != "sha256:"+hex.EncodeToString(hash.Sum(nil))) {
			return r, fmt.Errorf("scratch inventory differs from receipt")
		}
	}
	if r.QuickCandidatesDigest != "" {
		raw, err := os.ReadFile(filepath.Join(dir, "quick-candidates.json"))
		if err != nil || len(raw) > 8<<20 {
			return r, fmt.Errorf("quick candidates are unavailable")
		}
		sum := sha256.Sum256(raw)
		if r.QuickCandidatesDigest != "sha256:"+hex.EncodeToString(sum[:]) {
			return r, fmt.Errorf("quick candidate digest differs")
		}
		var candidates []string
		if err := decodeJSON(raw, &candidates); err != nil || candidates == nil {
			return r, fmt.Errorf("quick candidates are invalid")
		}
		r.QuickCandidates = &candidates
	}
	if err = validateJSONL(filepath.Join(dir, "ledger.jsonl"), r.Status); err != nil {
		return r, fmt.Errorf("partial ledger: %w", err)
	}
	results := filepath.Join(dir, "results.jsonl")
	validationErr := validateResults(results, r)
	// Full runs record leg outcomes separately and can fail in a command leg.
	var full struct {
		Schema, Run, Anchor string
		AuditStore          string `json:"audit_store"`
		Complete            bool
		AuditSeed           *uint64 `json:"audit_seed"`
		AuditTests          []struct {
			TestID, Rule string
		} `json:"audit_tests"`
		Legs []struct {
			ID, Kind, Status string
			Tests            []Result
		}
	}
	fullData, fullErr := os.ReadFile(filepath.Join(dir, "full.json"))
	if fullErr == nil {
		if err := decodeJSON(fullData, &full); err != nil ||
			full.Schema != "tetra.verify.full-result.v1" || full.Run != r.Run {
			return r, fmt.Errorf("invalid full result")
		}
	} else if !os.IsNotExist(fullErr) {
		return r, fullErr
	}
	var usedProof bool
	proofRules := map[string]bool{}
	provenTests := map[string]bool{}
	for _, result := range r.Results {
		if result.Status != "skipped" || result.Proof == "" {
			continue
		}
		if fullErr != nil {
			if r.CheckClass != "quick" {
				continue
			}
			found := false
			for _, rule := range r.EnforcedRules {
				found = found || rule == result.Proof
			}
			if !found {
				return r, fmt.Errorf("quick proof has no enforced rule: %s", result.ID)
			}
			usedProof = true
			proofRules[result.Proof] = true
			full.AuditStore = filepath.Clean(filepath.Join(dir, "../..", "full-audit"))
			continue
		}
		usedProof = true
		rule, anchor, ok := strings.Cut(result.Proof, " since cold run ")
		if !ok || rule != "N3 equal output" || anchor == "" || anchor != full.Anchor {
			return r, fmt.Errorf("invalid full proof for %s", result.ID)
		}
		found := false
		for _, leg := range full.Legs {
			for _, entry := range leg.Tests {
				if entry.ID == result.ID && entry.Status == result.Status &&
					entry.Proof == result.Proof && entry.Detail == result.Detail &&
					(leg.Kind == "go" || leg.Kind == "sharded") {
					found = true
				}
			}
		}
		if !found {
			return r, fmt.Errorf("proof has no matching Go leg for %s", result.ID)
		}
		proofRules[rule] = true
		provenTests[result.ID+"\x00"+rule] = true
	}
	if usedProof {
		if !filepath.IsAbs(full.AuditStore) || (fullErr == nil && (full.AuditSeed == nil ||
			(r.Status == "passed" && (!full.Complete || len(full.AuditTests) == 0)))) {
			return r, fmt.Errorf("full proof audit is incomplete")
		}
		for _, test := range full.AuditTests {
			if !provenTests[test.TestID+"\x00"+test.Rule] {
				return r, fmt.Errorf("audit sampled an unproven test")
			}
		}
		if use != nil {
			use.store = full.AuditStore
			for rule := range proofRules {
				use.rules = append(use.rules, rule)
			}
			sort.Strings(use.rules)
		}
		if err := checkProofAudit(full.AuditStore, r.Run, proofRules); err != nil {
			return r, auditRefusal{err}
		}
	}
	if validationErr != nil && fullErr == nil {
		// Keep the per-test terminal checks, but allow a failed command leg
		// to supply the missing overall outcome.
		failedCommand, failedGo, failedTest := false, false, false
		for _, leg := range full.Legs {
			if leg.Status == "failed" {
				failedCommand = failedCommand || leg.Kind == "command"
				failedGo = failedGo || leg.Kind == "go" || leg.Kind == "sharded"
			}
		}
		for _, result := range r.Results {
			failedTest = failedTest || result.Status == "failed"
			if r.Status == "passed" && result.Status != "passed" && result.Status != "skipped" &&
				result.Status != "approved-skip" {
				return r, fmt.Errorf("nonterminal result in passed receipt: %s", result.ID)
			}
		}
		allow := r.Status == "failed" && failedCommand && (!failedGo || failedTest)
		// Only the final overall failure check depends on the change from
		// failed to incomplete. A damaged log or missing per-test result
		// remains an error; do not read it again to reach the same check.
		if allow && errors.Is(validationErr, errNoTestFailure) {
			probe := r
			probe.Status = "incomplete"
			validationErr = validateResults(results, probe)
		}
	}
	hasApprovedSkip := false
	for _, result := range r.Results {
		hasApprovedSkip = hasApprovedSkip || result.Status == "approved-skip"
	}
	if validationErr != nil && (!os.IsNotExist(validationErr) || hasApprovedSkip ||
		r.Status == "passed" || r.Status == "failed") {
		return r, fmt.Errorf("partial results: %w", validationErr)
	}
	if cacheable {
		cacheReceiptBody(path, identity, r)
	}
	return r, nil
}

// checkProofAudit rejects a proof-using receipt whose rule was disabled or
// whose use was never registered. It consumes the names in proofRules.
func checkProofAudit(store, run string, proofRules map[string]bool) error {
	// Read under the same lock as AuditStore.Affected, so a disabled rule
	// cannot be displayed as an accepted receipt after its mark is published.
	lock, err := os.Open(filepath.Join(store, "audit.lock"))
	if err != nil {
		return fmt.Errorf("proof audit state unavailable: %w", err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	data, err := os.ReadFile(filepath.Join(store, "audit-state.json"))
	var state struct {
		Schema      string              `json:"schema"`
		Disabled    map[string]bool     `json:"disabled"`
		Uses        map[string][]string `json:"uses"`
		Affected    map[string][]string `json:"affected_receipts"`
		Regressions []struct {
			Rule     string    `json:"rule"`
			RunID    string    `json:"run_id"`
			AnchorID string    `json:"anchor_id"`
			TestID   string    `json:"test_id"`
			Detail   string    `json:"detail"`
			Time     time.Time `json:"time"`
		} `json:"regressions"`
	}
	if err != nil || decodeJSON(data, &state) != nil ||
		state.Schema != "tetra.verify.audit-state.v1" || state.Disabled == nil ||
		state.Uses == nil || state.Affected == nil {
		return fmt.Errorf("invalid proof audit state")
	}
	valid := func(rule string) bool {
		return rule == "N1 exact repeat" || rule == "N2 changed code not reached" ||
			rule == "N3 equal output"
	}
	regressed := map[string]bool{}
	for _, regression := range state.Regressions {
		if !valid(regression.Rule) || !state.Disabled[regression.Rule] ||
			regression.RunID == "" || regression.AnchorID == "" || regression.TestID == "" ||
			regression.Detail == "" || regression.Time.IsZero() {
			return fmt.Errorf("invalid proof audit regression")
		}
		regressed[regression.Rule] = true
	}
	for rule, disabled := range state.Disabled {
		if !valid(rule) || !disabled || !regressed[rule] {
			return fmt.Errorf("invalid disabled proof rule")
		}
	}
	for run, rules := range state.Uses {
		if run == "" || len(rules) == 0 {
			return fmt.Errorf("invalid registered proof use")
		}
		for _, rule := range rules {
			marked := false
			for _, affected := range state.Affected[run] {
				marked = marked || affected == rule
			}
			if !valid(rule) || (state.Disabled[rule] && !marked) {
				return fmt.Errorf("invalid or unmarked proof use")
			}
		}
	}
	for run, rules := range state.Affected {
		for _, rule := range rules {
			found := false
			for _, used := range state.Uses[run] {
				found = found || used == rule
			}
			if !found || !state.Disabled[rule] {
				return fmt.Errorf("invalid affected proof receipt")
			}
		}
	}
	if len(state.Affected[run]) != 0 {
		return fmt.Errorf("proof receipt affected by disabled rules: %v", state.Affected[run])
	}
	for _, rule := range state.Uses[run] {
		if state.Disabled[rule] {
			return fmt.Errorf("proof receipt uses disabled rule %s", rule)
		}
		delete(proofRules, rule)
	}
	if len(proofRules) != 0 {
		return fmt.Errorf("proof use was not registered")
	}
	return nil
}

func validateJSONL(path, terminalStatus string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	lastKind, lastStatus := "", ""
	for {
		line, err := reader.ReadBytes('\n')
		if err == io.EOF && len(line) == 0 {
			break
		}
		if err != nil {
			return fmt.Errorf("truncated JSON line: %w", err)
		}
		var event struct {
			Kind   string `json:"kind"`
			Status string `json:"status"`
		}
		if !json.Valid(line) || decodeJSON(line, &event) != nil {
			return fmt.Errorf("invalid JSON line")
		}
		lastKind, lastStatus = event.Kind, event.Status
	}
	if lastKind != "end" || lastStatus != terminalStatus {
		return fmt.Errorf("terminal event missing")
	}
	return nil
}

func validateResults(path string, receipt Receipt) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	type observedTerminal struct{ action, message string }
	terminal := map[string]observedTerminal{}
	messages := map[string]string{}
	// A full run appends one result stream per leg, so one test can end more than once.
	skipped := map[string][]string{}
	for {
		line, err := reader.ReadBytes('\n')
		if err == io.EOF && len(line) == 0 {
			break
		}
		if err != nil {
			return fmt.Errorf("truncated JSON line: %w", err)
		}
		var event struct {
			Action, Package, Test, Output string
		}
		if err = decodeJSON(line, &event); err != nil {
			return fmt.Errorf("invalid result JSON: %w", err)
		}
		if event.Test == "" {
			continue
		}
		pkg := strings.TrimPrefix(event.Package, "tetra_language/")
		if pkg == "tetra_language" {
			pkg = "."
		} else {
			pkg = "./" + pkg
		}
		id := pkg + "/" + event.Test
		if event.Action == "output" {
			if message := SkipMessage(event.Output); message != "" {
				messages[id] = message
			}
		} else if event.Action == "pass" || event.Action == "fail" || event.Action == "skip" {
			terminal[id] = observedTerminal{action: event.Action, message: messages[id]}
			if event.Action == "skip" && messages[id] != "" {
				skipped[id] = append(skipped[id], messages[id])
			}
			delete(messages, id)
		}
	}
	// An exact terminal failure needs no index. On the first fallback, sort
	// only the final failed IDs so a parent can find its descendants by prefix.
	var failedIDs []string
	hasFailure := func(id string) bool {
		if terminal[id].action == "fail" {
			return true
		}
		if failedIDs == nil {
			failedIDs = []string{}
			for id, event := range terminal {
				if event.action == "fail" {
					failedIDs = append(failedIDs, id)
				}
			}
			sort.Strings(failedIDs)
		}
		prefix := id + "/"
		n := sort.SearchStrings(failedIDs, prefix)
		return n < len(failedIDs) && strings.HasPrefix(failedIDs[n], prefix)
	}
	ran, failed := false, false
	for _, result := range receipt.Results {
		switch result.Status {
		case "passed":
			ran = true
			if terminal[result.ID].action != "pass" {
				return fmt.Errorf("terminal pass missing for %s", result.ID)
			}
		case "failed":
			ran = true
			failed = true
			if !hasFailure(result.ID) {
				return fmt.Errorf("terminal failure missing for %s", result.ID)
			}
		case "skipped":
			if result.Proof == "" {
				return fmt.Errorf("skip proof missing for %s", result.ID)
			}
		case "approved-skip":
			observed := skipped[result.ID]
			if event := terminal[result.ID]; receipt.CheckClass == "quick" {
				observed = nil
				if event.action == "skip" && event.message != "" {
					observed = []string{event.message}
				}
			}
			found := false
			for _, message := range observed {
				reason, ok := strings.CutPrefix(result.Detail, message+" (")
				kind, fact, separated := strings.Cut(strings.TrimSuffix(reason, ")"), ": ")
				found = found || (ok && strings.HasSuffix(reason, ")") && separated &&
					kind != "" && fact != "")
			}
			if !found || result.Proof != "" {
				return fmt.Errorf("observed approved skip missing or different for %s", result.ID)
			}
		default:
			if receipt.Status == "passed" {
				return fmt.Errorf("nonterminal result in passed receipt: %s", result.ID)
			}
		}
	}
	if receipt.Status == "passed" && !ran {
		if len(receipt.Results) == 0 {
			return fmt.Errorf("no test ran or was proven")
		}
		enforced := make(map[string]bool, len(receipt.EnforcedRules))
		for _, rule := range receipt.EnforcedRules {
			switch rule {
			case "N1 exact repeat", "N2 changed code not reached", "N3 equal output":
				enforced[rule] = true
			default:
				return fmt.Errorf("unknown enforced rule %q", rule)
			}
		}
		proven := false
		for _, result := range receipt.Results {
			if result.Status == "approved-skip" {
				continue
			}
			rule, _, _ := strings.Cut(result.Proof, " since cold run ")
			if result.Status != "skipped" || !enforced[rule] {
				return fmt.Errorf("no enforced proof for %s", result.ID)
			}
			proven = true
		}
		if !proven {
			return fmt.Errorf("no test ran or was proven")
		}
	}
	if receipt.Status == "failed" && !failed {
		return errNoTestFailure
	}
	return nil
}

// RecordHistory appends a test duration while holding the history lock.
func RecordHistory(path string, e Event) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// Costs reads complete history records for one form. Older records are historical.
// A truncated trailing line is ignored.
func Costs(path, form string) (map[string]time.Duration, time.Duration, error) {
	h, err := ReadTimings(path, form)
	return h.Tests, h.Largest, err
}

type Timings struct {
	Tests    map[string]time.Duration
	Largest  time.Duration
	Overhead map[string]time.Duration
}

// ReadTimings separates reported test time from time spent starting and
// finishing a process. Admission queue time is outside the process interval.
func ReadTimings(path, form string) (Timings, error) {
	h := Timings{Tests: make(map[string]time.Duration), Overhead: make(map[string]time.Duration)}
	recent := make(map[string][]time.Duration)
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		h.Largest = 30 * time.Second
		return h, nil
	}
	if err != nil {
		return Timings{}, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		var event Event
		if decodeJSON(scanner.Bytes(), &event) != nil || event.Kind != "test_end" ||
			event.Test == "" || event.Seconds < 0 || strings.Contains(event.Status, "incomplete") {
			continue
		}
		if event.SoakForm != form {
			continue
		}
		d := time.Duration(event.Seconds * float64(time.Second))
		// The Go runner can report a pass at zero timer resolution. Event's
		// omitempty tag omits seconds for those rows; an untimed failure is not a sample.
		prior, known := h.Tests[event.Test]
		if d > prior || (!known && d == 0 && event.Status == "passed") {
			h.Tests[event.Test] = d
		}
		h.Largest = max(h.Largest, d)
		if event.Status == "passed" && event.ProcessSeconds > 0 {
			if i := strings.LastIndexByte(event.Test, '/'); i >= 0 {
				pkg := event.Test[:i]
				extra := max(time.Duration(event.ProcessSeconds*float64(time.Second))-d, 0)
				samples := append(recent[pkg], extra)
				recent[pkg] = samples[max(0, len(samples)-5):]
			}
		}
	}
	for pkg, samples := range recent {
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		h.Overhead[pkg] = samples[len(samples)/2]
	}
	if h.Largest == 0 {
		h.Largest = 30 * time.Second
	}
	return h, scanner.Err()
}
