package full

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/proof"
)

const auditStateSchema = "tetra.verify.audit-state.v1"

// AuditRegression is durable evidence that an audit contradicted a proof.
type AuditRegression struct {
	Rule     proof.Rule `json:"rule"`
	RunID    string     `json:"run_id"`
	AnchorID string     `json:"anchor_id"`
	TestID   string     `json:"test_id"`
	Seed     uint64     `json:"seed"`
	Detail   string     `json:"detail"`
	Time     time.Time  `json:"time"`
}

type auditState struct {
	Schema      string                  `json:"schema"`
	Disabled    map[proof.Rule]bool     `json:"disabled"`
	Uses        map[string][]proof.Rule `json:"uses"`
	Affected    map[string][]proof.Rule `json:"affected_receipts"`
	Regressions []AuditRegression       `json:"regressions"`
}

// AuditStore holds rule disablements and receipt marks under .cache/verify.
// RegisterUse must succeed before publishing any receipt that uses a proof.
type AuditStore struct{ Dir string }

func validAuditRule(rule proof.Rule) bool {
	return rule == proof.ExactRepeat || rule == proof.Unreached || rule == proof.EqualOutput
}

// RegisterUse records proof rules before the corresponding receipt is published.
// It refuses disabled rules, including when an audit disabled one concurrently.
func (s AuditStore) RegisterUse(runID string, rules []proof.Rule) error {
	if runID == "" || len(rules) == 0 {
		return errors.New("proof use needs a run ID and at least one rule")
	}
	return s.withState(true, func(state *auditState) error {
		unique := make(map[proof.Rule]bool)
		for _, rule := range rules {
			if !validAuditRule(rule) || state.Disabled[rule] {
				return fmt.Errorf("proof rule is invalid or disabled: %s", rule)
			}
			unique[rule] = true
		}
		for _, rule := range state.Uses[runID] {
			if !validAuditRule(rule) || state.Disabled[rule] {
				return fmt.Errorf("previous proof rule is invalid or disabled: %s", rule)
			}
			unique[rule] = true
		}
		state.Uses[runID] = sortedRules(unique)
		return nil
	})
}

// Disable records a mismatch, switches the rule off and marks registered receipts.
// All three updates are published in one durable state file.
func (s AuditStore) Disable(regression AuditRegression) error {
	if !validAuditRule(regression.Rule) || regression.RunID == "" || regression.AnchorID == "" ||
		regression.TestID == "" || regression.Detail == "" {
		return errors.New("incomplete audit regression")
	}
	if regression.Time.IsZero() {
		regression.Time = time.Now().UTC()
	}
	return s.withState(true, func(state *auditState) error {
		state.Disabled[regression.Rule] = true
		state.Regressions = append(state.Regressions, regression)
		for run, rules := range state.Uses {
			for _, rule := range rules {
				if rule == regression.Rule {
					marked := make(map[proof.Rule]bool)
					for _, old := range state.Affected[run] {
						marked[old] = true
					}
					marked[rule] = true
					state.Affected[run] = sortedRules(marked)
				}
			}
		}
		return nil
	})
}

// Disabled returns the map accepted by proof.Config.Disabled.
func (s AuditStore) Disabled() (map[proof.Rule]bool, error) {
	var disabled map[proof.Rule]bool
	err := s.withState(false, func(state *auditState) error {
		disabled = state.Disabled
		return nil
	})
	return disabled, err
}

// Affected returns disabled rules that invalidate a registered receipt.
func (s AuditStore) Affected(runID string) ([]proof.Rule, error) {
	var rules []proof.Rule
	err := s.withState(false, func(state *auditState) error {
		rules = append(rules, state.Affected[runID]...)
		return nil
	})
	return rules, err
}

func sortedRules(set map[proof.Rule]bool) []proof.Rule {
	result := make([]proof.Rule, 0, len(set))
	for rule := range set {
		result = append(result, rule)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func (s AuditStore) withState(write bool, fn func(*auditState) error) error {
	if s.Dir == "" || !filepath.IsAbs(s.Dir) {
		return errors.New("audit state directory must be absolute")
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(s.Dir, "audit.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	path := filepath.Join(s.Dir, "audit-state.json")
	state := auditState{Schema: auditStateSchema, Disabled: map[proof.Rule]bool{},
		Uses: map[string][]proof.Rule{}, Affected: map[string][]proof.Rule{}}
	if data, err := os.ReadFile(path); err == nil {
		var stored auditState
		if err := strictjson.Decode(data, &stored, strictjson.UnlimitedLimits()); err != nil {
			return fmt.Errorf("invalid audit state: %w", err)
		}
		state = stored
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if state.Schema != auditStateSchema || state.Disabled == nil || state.Uses == nil ||
		state.Affected == nil {
		return errors.New("invalid audit state schema or maps")
	}
	regressionRules := make(map[proof.Rule]bool)
	for _, regression := range state.Regressions {
		if !validAuditRule(regression.Rule) || !state.Disabled[regression.Rule] ||
			regression.RunID == "" || regression.AnchorID == "" || regression.TestID == "" ||
			regression.Detail == "" || regression.Time.IsZero() {
			return errors.New("invalid regression in audit state")
		}
		regressionRules[regression.Rule] = true
	}
	for rule, disabled := range state.Disabled {
		if !validAuditRule(rule) || !disabled {
			return errors.New("invalid disabled rule in audit state")
		}
		if !regressionRules[rule] {
			return errors.New("disabled rule has no audit regression")
		}
	}
	for run, rules := range state.Uses {
		if run == "" || len(rules) == 0 {
			return errors.New("invalid receipt use in audit state")
		}
		marked := make(map[proof.Rule]bool)
		for _, rule := range state.Affected[run] {
			marked[rule] = true
		}
		for _, rule := range rules {
			if !validAuditRule(rule) || (state.Disabled[rule] && !marked[rule]) {
				return errors.New("invalid or unmarked receipt use in audit state")
			}
		}
	}
	for run, rules := range state.Affected {
		used := make(map[proof.Rule]bool)
		for _, rule := range state.Uses[run] {
			used[rule] = true
		}
		for _, rule := range rules {
			if !used[rule] || !state.Disabled[rule] {
				return errors.New("invalid receipt mark in audit state")
			}
		}
	}
	if err := fn(&state); err != nil || !write {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Dir, ".audit-state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(append(data, '\n')); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(s.Dir)
	if err != nil {
		return err
	}
	err = dir.Sync()
	if closeErr := dir.Close(); err == nil {
		err = closeErr
	}
	return err
}
