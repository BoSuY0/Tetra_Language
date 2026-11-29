// Package explain reports known test reach and recorded misses. It selects no tests.
package explain

import (
	"fmt"
	"sort"
	"time"
)

// Map is the adapter for the proofs lane's function map. known is false when
// the map cannot answer a particular query; an empty known result is different.
type Map interface {
	TestsFor(subject string) (tests []string, known bool, err error)
	ReachedBy(test, function string) (reached, known bool, err error)
}

type Test struct {
	ID                     string   `json:"id"`
	Seconds                float64  `json:"seconds,omitempty"`
	CostKnown              bool     `json:"cost_known"`
	Mapped                 bool     `json:"mapped"`
	MissRecords            int      `json:"miss_records,omitempty"`
	CoverageRuns           []string `json:"coverage_runs,omitempty"`
	HistoricalCoverageRuns []string `json:"historical_coverage_runs,omitempty"`
}

type Explanation struct {
	Subject  string          `json:"subject"`
	MapKnown bool            `json:"map_known"`
	Tests    []Test          `json:"tests"`
	Coverage *CoverageReport `json:"coverage,omitempty"`
}

// Explain returns observations, not a test plan. A recorded miss is a file
// correlation, not a claim that the file caused the failure.
func Explain(subject string, maps Map, misses []Miss,
	costs map[string]time.Duration) (Explanation, error) {
	result := Explanation{Subject: subject, Tests: []Test{}}
	if subject == "" {
		return result, fmt.Errorf("empty file or function")
	}
	byID := map[string]*Test{}
	if maps != nil {
		tests, known, err := maps.TestsFor(subject)
		if err != nil {
			return result, err
		}
		result.MapKnown = known
		if known {
			for _, id := range tests {
				if id != "" {
					byID[id] = &Test{ID: id, Mapped: true}
				}
			}
		}
	}
	return addHistory(result, byID, misses, costs), nil
}

func addHistory(result Explanation, byID map[string]*Test, misses []Miss,
	costs map[string]time.Duration) Explanation {
	for _, miss := range misses {
		for _, file := range miss.ChangedFiles {
			if file != result.Subject {
				continue
			}
			test := byID[miss.Test]
			if test == nil {
				test = &Test{ID: miss.Test}
				byID[miss.Test] = test
			}
			test.MissRecords++
			break
		}
	}
	for id, test := range byID {
		if cost, ok := costs[id]; ok {
			test.Seconds = cost.Seconds()
			test.CostKnown = true
		}
		result.Tests = append(result.Tests, *test)
	}
	sort.Slice(result.Tests, func(i, j int) bool { return result.Tests[i].ID < result.Tests[j].ID })
	return result
}

type Unchecked struct {
	Function string `json:"function"`
	Known    bool   `json:"known"`
	Tests    []Test `json:"tests_known_to_reach"`
}

// UncheckedChanges requires a reach record for every actually executed test.
// Unknown reach is reported as unknown, never as evidence of non-execution.
func UncheckedChanges(functions, executed []string, maps Map,
	misses []Miss, costs map[string]time.Duration) ([]Unchecked, error) {
	var result []Unchecked
	for _, function := range functions {
		explanation, err := Explain(function, maps, misses, costs)
		if err != nil {
			return nil, err
		}
		known, reached := explanation.MapKnown, false
		if known {
			for _, test := range executed {
				found, ok, err := maps.ReachedBy(test, function)
				if err != nil {
					return nil, err
				}
				known = known && ok
				reached = reached || (ok && found)
			}
		}
		if !known || !reached {
			result = append(result, Unchecked{
				Function: function, Known: known, Tests: explanation.Tests,
			})
		}
	}
	return result, nil
}
