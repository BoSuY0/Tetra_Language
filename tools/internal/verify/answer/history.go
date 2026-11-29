package answer

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"tetra_language/tools/internal/verify/ledger"
)

// History reads complete receipts. Issues names runs whose data is unavailable.
type History struct {
	Runs   []ledger.Receipt `json:"runs"`
	Issues []string         `json:"issues,omitempty"`
}

func ReadHistory(runsDir string) (History, error) {
	var h History
	entries, err := os.ReadDir(runsDir)
	if err != nil {
		return h, err
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// A sealed run that was validated once is read through its summary.
		var r ledger.Receipt
		summary, err := ledger.ReadSummary(filepath.Join(runsDir, entry.Name()))
		if err == nil {
			r, err = summary.FullReceipt()
		}
		if err != nil {
			h.Issues = append(h.Issues, fmt.Sprintf("%s: %v", entry.Name(), err))
			continue
		}
		if r.Run != entry.Name() || seen[r.Run] {
			h.Issues = append(h.Issues, fmt.Sprintf("%s: inconsistent run ID", entry.Name()))
			continue
		}
		seen[r.Run] = true
		h.Runs = append(h.Runs, r)
	}
	sort.Slice(h.Runs, func(i, j int) bool {
		if h.Runs[i].Ended.Equal(h.Runs[j].Ended) {
			return h.Runs[i].Run > h.Runs[j].Run
		}
		return h.Runs[i].Ended.After(h.Runs[j].Ended)
	})
	return h, nil
}

// Memory counts only completed executions with the same recorded image and
// environment. It excludes the current run and proof-based skips. Complete
// means every discovered run directory had a valid receipt.
type Memory struct {
	Test     string `json:"test"`
	Failures int    `json:"failures"`
	Runs     int    `json:"runs"`
	Limit    int    `json:"limit"`
	Known    bool   `json:"known"`
	Complete bool   `json:"history_complete"`
}

func FailureMemory(h History, current ledger.Receipt, test string, limit int) Memory {
	m := Memory{Test: test, Limit: limit, Complete: len(h.Issues) == 0}
	if limit <= 0 || test == "" || current.Run == "" || current.Started.IsZero() ||
		current.Image == "" || current.EnvironmentDigest == "" {
		return m
	}
	m.Known = true
	runs := append([]ledger.Receipt(nil), h.Runs...)
	sort.Slice(runs, func(i, j int) bool { return runs[i].Ended.After(runs[j].Ended) })
	seen := map[string]bool{}
	for _, r := range runs {
		if r.Run == "" || r.SharedRun != "" || seen[r.Run] || r.Run == current.Run || r.Ended.IsZero() ||
			!r.Ended.Before(current.Started) ||
			r.Image != current.Image || r.EnvironmentDigest != current.EnvironmentDigest {
			continue
		}
		seen[r.Run] = true
		for _, result := range r.Results {
			if result.ID != test || (result.Status != "passed" && result.Status != "failed") {
				continue
			}
			m.Runs++
			if result.Status == "failed" {
				m.Failures++
			}
			break
		}
		if m.Runs == limit {
			break
		}
	}
	return m
}

type Cost struct {
	Test         string  `json:"test"`
	Runs         int     `json:"runs"`
	TotalSeconds float64 `json:"total_seconds"`
	MeanSeconds  float64 `json:"mean_seconds"`
}

// Duplicate describes repeated executions, not permission to skip a test.
type Duplicate struct {
	Test         string  `json:"test"`
	Image        string  `json:"image"`
	Environment  string  `json:"environment"`
	Runs         int     `json:"runs"`
	TotalSeconds float64 `json:"total_seconds"`
}

type Ranking struct {
	Slow       []Cost      `json:"slow"`
	Duplicates []Duplicate `json:"duplicate_candidates"`
}

// Rank uses observed test durations. Parent and subtest durations can overlap.
func Rank(h History) Ranking {
	costs := map[string]*Cost{}
	type key struct{ test, image, env string }
	duplicates := map[key]*Duplicate{}
	for _, run := range h.Runs {
		if run.SharedRun != "" {
			continue
		}
		for _, result := range run.Results {
			if result.ID == "" || result.Seconds <= 0 ||
				(result.Status != "passed" && result.Status != "failed") {
				continue
			}
			c := costs[result.ID]
			if c == nil {
				c = &Cost{Test: result.ID}
				costs[result.ID] = c
			}
			c.Runs++
			c.TotalSeconds += result.Seconds
			if run.Image == "" || run.EnvironmentDigest == "" {
				continue
			}
			k := key{result.ID, run.Image, run.EnvironmentDigest}
			d := duplicates[k]
			if d == nil {
				d = &Duplicate{Test: k.test, Image: k.image, Environment: k.env}
				duplicates[k] = d
			}
			d.Runs++
			d.TotalSeconds += result.Seconds
		}
	}
	var ranking Ranking
	for _, c := range costs {
		c.MeanSeconds = c.TotalSeconds / float64(c.Runs)
		ranking.Slow = append(ranking.Slow, *c)
	}
	for _, d := range duplicates {
		if d.Runs > 1 {
			ranking.Duplicates = append(ranking.Duplicates, *d)
		}
	}
	sort.Slice(ranking.Slow, func(i, j int) bool {
		return ranking.Slow[i].MeanSeconds > ranking.Slow[j].MeanSeconds
	})
	sort.Slice(ranking.Duplicates, func(i, j int) bool {
		return ranking.Duplicates[i].TotalSeconds > ranking.Duplicates[j].TotalSeconds
	})
	return ranking
}

// NewestBefore is useful when selecting an explicit historical cutoff.
func NewestBefore(h History, cutoff time.Time) History {
	var out History
	out.Issues = append(out.Issues, h.Issues...)
	for _, r := range h.Runs {
		if !r.Ended.IsZero() && r.Ended.Before(cutoff) {
			out.Runs = append(out.Runs, r)
		}
	}
	return out
}
