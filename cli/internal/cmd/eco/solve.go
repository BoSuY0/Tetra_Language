package ecopm

import (
	"context"
	"fmt"
	"sort"
)

// Requirement identifies a capsule and the permitted versions.
type Requirement struct {
	ID, Constraint string
}

// Candidate describes a version. Load supplies its transitive requirements only when needed.
type Candidate struct {
	ID, Version string
	Load        func() ([]Requirement, error)
}

// Solve finds one version per ID. A conflict tries the next candidate of the earlier choice.
// The provider must distinguish an empty version list from a registry or integrity failure.
func Solve(
	ctx context.Context,
	roots []Requirement,
	list func(string) ([]Candidate, error),
) (map[string]Candidate, error) {
	selected := map[string]Candidate{}
	versions := map[string][]Candidate{}
	loaded := map[[2]string][]Requirement{}
	attempts := 0
	var search func([]Requirement) (conflict error, failure error)
	search = func(pending []Requirement) (error, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(pending) == 0 {
			return nil, nil
		}
		want := pending[0]
		if picked, found := selected[want.ID]; found {
			if !Matches(picked.Version, want.Constraint) {
				return fmt.Errorf("%s %s does not satisfy %s",
					want.ID, picked.Version, want.Constraint), nil
			}
			return search(pending[1:])
		}
		candidates, found := versions[want.ID]
		if !found {
			if len(versions) >= 2048 {
				return nil, fmt.Errorf("dependency graph exceeds 2048 capsule IDs")
			}
			var err error
			candidates, err = list(want.ID)
			if err != nil {
				return nil, err
			}
			sort.Slice(candidates, func(i, j int) bool {
				a, _ := parseVersion(candidates[i].Version)
				b, _ := parseVersion(candidates[j].Version)
				if n := compare(a, b); n != 0 {
					return n > 0
				}
				return candidates[i].Version < candidates[j].Version
			})
			versions[want.ID] = candidates
		}
		conflict := fmt.Errorf("no version of %s satisfies %s", want.ID, want.Constraint)
		for _, candidate := range candidates {
			if !Matches(candidate.Version, want.Constraint) {
				continue
			}
			attempts++
			if attempts > 10000 {
				return nil, fmt.Errorf("dependency resolution exceeds 10000 choices")
			}
			key := [2]string{want.ID, candidate.Version}
			reqs, found := loaded[key]
			if !found {
				var err error
				reqs, err = candidate.Load()
				if err != nil {
					return nil, err
				}
				loaded[key] = reqs
			}
			selected[want.ID] = candidate
			next := append(append([]Requirement(nil), pending[1:]...), reqs...)
			why, err := search(next)
			if err != nil || why == nil {
				return nil, err
			}
			conflict = why
			delete(selected, want.ID)
		}
		return conflict, nil
	}
	if conflict, err := search(roots); err != nil || conflict != nil {
		if err == nil {
			err = conflict
		}
		return nil, err
	}
	return selected, nil
}
