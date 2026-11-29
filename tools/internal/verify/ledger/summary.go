package ledger

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
)

const (
	summarySchema = "tetra.verify.history-summary.v1"
	summaryName   = "history-summary.json"
	// A larger event list stays in ledger.jsonl, which the summary still covers.
	summaryInlineEvents = 256
	summaryMaxBytes     = 4 << 20
)

// summaryFiles lists every run file whose validation a summary stands for.
var summaryFiles = [...]string{"receipt.json", "ledger.jsonl", "results.jsonl", "full.json",
	"scratch-files.jsonl", "quick-candidates.json"}

// summaryEventKinds are the ledger events that history walks consume.
var summaryEventKinds = map[string]bool{"recorded_pass": true, "record_environment_contract": true,
	"replay_measurement": true, "replay_estimate": true, "replay_worker": true}

type summaryIdentity struct {
	Name    string `json:"name"`
	Present bool   `json:"present"`
	Size    int64  `json:"size,omitempty"`
	Inode   uint64 `json:"inode,omitempty"`
	MtimeNs int64  `json:"mtime_ns,omitempty"`
	CtimeNs int64  `json:"ctime_ns,omitempty"`
}

type summaryBody struct {
	Schema         string  `json:"schema"`
	Run            string  `json:"run"`
	Receipt        Receipt `json:"receipt"`
	ResultCount    int     `json:"result_count"`
	Events         []Event `json:"events,omitempty"`
	EventsInLedger bool    `json:"events_in_ledger,omitempty"`
	FullResult     bool    `json:"full_result"`
	// Refused holds the full read's refusal of these exact file identities.
	Refused    string            `json:"refused,omitempty"`
	ProofAudit string            `json:"proof_audit_store,omitempty"`
	ProofRules []string          `json:"proof_rules,omitempty"`
	Files      []summaryIdentity `json:"files"`
}

// Summary is the history view of one run. For a sealed terminal run it is
// validated in full once and then stored; a later read trusts the stored copy
// only while every covered file still has the identity recorded with it.
type Summary struct {
	// Receipt is the validated receipt without Results and QuickCandidates.
	Receipt Receipt
	// ResultCount is the number of results in the receipt.
	ResultCount int
	// FullResult reports that full.json is a regular file.
	FullResult bool
	// Stored reports that this read used a stored summary instead of a full read.
	Stored bool

	dir         string
	receiptFile summaryIdentity
	ledgerFile  summaryIdentity
	events      []Event
	haveEvents  bool
	results     []Result
	haveResults bool
}

var summaryReads struct{ stored, full atomic.Uint64 }

// SummaryReads counts the reads in this process that used a stored summary and
// the reads that validated a run in full.
func SummaryReads() (stored, full uint64) {
	return summaryReads.stored.Load(), summaryReads.full.Load()
}

// ReadSummary validates a run like ReadReceipt and returns its history view.
// It never stores a summary for a run that is not sealed and terminal. A sealed
// terminal run that the full read refuses keeps that refusal the same way, so an
// invalid run is not validated again on every walk.
func ReadSummary(dir string) (Summary, error) {
	if s, refusal, ok := loadSummary(dir); ok {
		summaryReads.stored.Add(1)
		return s, refusal
	}
	summaryReads.full.Add(1)
	before, stable := summaryIdentities(dir)
	var use proofUse
	r, err := readValidatedReceipt(dir, &use)
	if err != nil {
		if stable && summarizable(r) && before[0].Present && storableRefusal(err) {
			if after, stable := summaryIdentities(dir); stable && after == before {
				_ = writeSummary(dir, summaryBody{Schema: summarySchema, Run: r.Run,
					Receipt: summaryHeader(r), Refused: err.Error(), Files: before[:]})
			}
		}
		return Summary{}, err
	}
	s := Summary{Receipt: summaryHeader(r), ResultCount: len(r.Results), dir: dir,
		results: r.Results, haveResults: true}
	s.Receipt.Results = nil
	if info, err := os.Lstat(filepath.Join(dir, "full.json")); err == nil {
		s.FullResult = info.Mode().IsRegular()
	}
	if !stable || !summarizable(r) || !before[0].Present || !before[1].Present {
		return s, nil
	}
	events, ledgerFile, err := scanSummaryEvents(dir)
	if err != nil || ledgerFile != before[1] {
		return s, nil
	}
	after, stable := summaryIdentities(dir)
	if !stable || after != before {
		return s, nil
	}
	s.events, s.haveEvents = events, true
	s.receiptFile, s.ledgerFile = before[0], before[1]
	body := summaryBody{Schema: summarySchema, Run: r.Run, Receipt: summaryHeader(r),
		ResultCount: len(r.Results), FullResult: s.FullResult, ProofAudit: use.store,
		ProofRules: use.rules, Files: before[:]}
	if len(events) > summaryInlineEvents {
		body.EventsInLedger = true
	} else {
		body.Events = events
	}
	// The summary only saves work. A failed write leaves the full read in place.
	_ = writeSummary(dir, body)
	return s, nil
}

// Results returns the receipt results, read from the covered receipt file.
func (s Summary) Results() ([]Result, error) {
	if s.haveResults {
		return cloneReceiptSlice(s.results), nil
	}
	receiptBodies.Lock()
	r, path, identity, cacheable, err := readReceiptBody(s.dir)
	if err == nil && cacheable {
		cacheReceiptBody(path, identity, r)
	}
	receiptBodies.Unlock()
	if err != nil {
		return nil, err
	}
	if identity.inode != s.receiptFile.Inode || identity.size != s.receiptFile.Size ||
		identity.mtime.Nano() != s.receiptFile.MtimeNs ||
		identity.ctime.Nano() != s.receiptFile.CtimeNs || r.Run != s.Receipt.Run ||
		len(r.Results) != s.ResultCount {
		return nil, errors.New("receipt changed after its summary was read")
	}
	return r.Results, nil
}

// FullReceipt returns the receipt with Results. QuickCandidates stay unloaded.
func (s Summary) FullReceipt() (Receipt, error) {
	results, err := s.Results()
	if err != nil {
		return Receipt{}, err
	}
	r := cloneReceiptBody(s.Receipt)
	r.Results = results
	return r, nil
}

// Events returns the recorded-pass and replay-cost events in ledger order.
func (s Summary) Events() ([]Event, error) {
	if s.haveEvents {
		return s.events, nil
	}
	events, ledgerFile, err := scanSummaryEvents(s.dir)
	if err != nil {
		return nil, err
	}
	if s.Stored && ledgerFile != s.ledgerFile {
		return nil, errors.New("ledger changed after its summary was read")
	}
	return events, nil
}

// storableRefusal reports whether a refusal follows from the covered files
// alone. Audit state and operating-system errors are decided again each time.
func storableRefusal(err error) bool {
	var audit auditRefusal
	var path *os.PathError
	var link *os.LinkError
	var number syscall.Errno
	return err != nil && err.Error() != "" && !errors.As(err, &audit) &&
		!errors.As(err, &path) && !errors.As(err, &link) && !errors.As(err, &number) &&
		!errors.Is(err, os.ErrNotExist) && !errors.Is(err, os.ErrPermission)
}

func summaryHeader(r Receipt) Receipt {
	r = cloneReceiptBody(r)
	r.Results = []Result{}
	r.QuickCandidates = nil
	return r
}

func summarizable(r Receipt) bool {
	return r.Schema == "tetra.verify.receipt.v1" && r.Sealed && r.Run != "" &&
		(r.Status == "passed" || r.Status == "failed" || r.Status == "incomplete" ||
			r.Status == "refused" || r.Status == "superseded" || r.Status == "stale")
}

func summaryFileIdentity(dir, name string) (summaryIdentity, bool) {
	info, err := os.Lstat(filepath.Join(dir, name))
	if os.IsNotExist(err) {
		return summaryIdentity{Name: name}, true
	}
	if err != nil {
		return summaryIdentity{}, false
	}
	return summaryInfoIdentity(name, info)
}

func summaryInfoIdentity(name string, info os.FileInfo) (summaryIdentity, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() {
		return summaryIdentity{}, false
	}
	return summaryIdentity{Name: name, Present: true, Size: info.Size(), Inode: stat.Ino,
		MtimeNs: stat.Mtim.Nano(), CtimeNs: stat.Ctim.Nano()}, true
}

func summaryIdentities(dir string) ([len(summaryFiles)]summaryIdentity, bool) {
	var result [len(summaryFiles)]summaryIdentity
	for i, name := range summaryFiles {
		identity, ok := summaryFileIdentity(dir, name)
		if !ok {
			return result, false
		}
		result[i] = identity
	}
	return result, true
}

func scanSummaryEvents(dir string) ([]Event, summaryIdentity, error) {
	file, err := os.OpenFile(filepath.Join(dir, "ledger.jsonl"),
		os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, summaryIdentity{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, summaryIdentity{}, err
	}
	before, ok := summaryInfoIdentity("ledger.jsonl", info)
	if !ok {
		return nil, summaryIdentity{}, errors.New("ledger is not a regular file")
	}
	var events []Event
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		var event Event
		if decodeJSON(scanner.Bytes(), &event) == nil && summaryEventKinds[event.Kind] {
			events = append(events, event)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, summaryIdentity{}, err
	}
	info, err = file.Stat()
	if err != nil {
		return nil, summaryIdentity{}, err
	}
	if after, ok := summaryInfoIdentity("ledger.jsonl", info); !ok || after != before {
		return nil, summaryIdentity{}, errors.New("ledger changed during the read")
	}
	return events, before, nil
}

// loadSummary reports false for a missing, corrupt, foreign or outdated summary.
// A stored refusal comes back as the error with an empty summary.
func loadSummary(dir string) (Summary, error, bool) {
	file, err := os.OpenFile(filepath.Join(dir, summaryName),
		os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return Summary{}, nil, false
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > summaryMaxBytes {
		_ = file.Close()
		return Summary{}, nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(file, summaryMaxBytes+1))
	_ = file.Close()
	if err != nil || len(raw) > summaryMaxBytes {
		return Summary{}, nil, false
	}
	data, digest, ok := bytes.Cut(raw, []byte("\n"))
	sum := sha256.Sum256(data)
	if !ok || string(digest) != "sha256:"+hex.EncodeToString(sum[:])+"\n" {
		return Summary{}, nil, false
	}
	var body summaryBody
	if decodeJSON(data, &body) != nil || body.Schema != summarySchema || body.Run == "" ||
		body.Receipt.Run != body.Run || !summarizable(body.Receipt) ||
		len(body.Receipt.Results) != 0 || len(body.Files) != len(summaryFiles) ||
		(body.EventsInLedger && len(body.Events) != 0) || body.ResultCount < 0 {
		return Summary{}, nil, false
	}
	for i, name := range summaryFiles {
		current, ok := summaryFileIdentity(dir, name)
		if !ok || body.Files[i].Name != name || current != body.Files[i] {
			return Summary{}, nil, false
		}
	}
	if body.Refused != "" {
		if !body.Files[0].Present || len(body.Events) != 0 || body.EventsInLedger ||
			body.ProofAudit != "" || len(body.ProofRules) != 0 || body.ResultCount != 0 ||
			body.FullResult {
			return Summary{}, nil, false
		}
		return Summary{}, errors.New(body.Refused), true
	}
	if !body.Files[0].Present || !body.Files[1].Present {
		return Summary{}, nil, false
	}
	for _, event := range body.Events {
		if !summaryEventKinds[event.Kind] {
			return Summary{}, nil, false
		}
	}
	if body.ProofAudit != "" || len(body.ProofRules) != 0 {
		rules := make(map[string]bool, len(body.ProofRules))
		for _, rule := range body.ProofRules {
			rules[rule] = true
		}
		// A disabled rule must reject the receipt on every read. On any audit
		// problem the full read decides.
		if !filepath.IsAbs(body.ProofAudit) ||
			checkProofAudit(body.ProofAudit, body.Run, rules) != nil {
			return Summary{}, nil, false
		}
	}
	s := Summary{Receipt: body.Receipt, ResultCount: body.ResultCount,
		FullResult: body.FullResult, Stored: true, dir: dir, receiptFile: body.Files[0],
		ledgerFile: body.Files[1]}
	s.Receipt.Results = nil
	if !body.EventsInLedger {
		s.events, s.haveEvents = body.Events, true
	}
	return s, nil, true
}

func writeSummary(dir string, body summaryBody) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	data = append(data, []byte("\nsha256:"+hex.EncodeToString(sum[:])+"\n")...)
	if len(data) > summaryMaxBytes {
		return fmt.Errorf("history summary is too large")
	}
	file, err := os.CreateTemp(dir, ".history-summary-*")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err = file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(dir, summaryName))
}
