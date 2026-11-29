package main

import (
	"strings"

	"tetra_language/tools/internal/verify/ledger"
)

// approvedSkipBranches identifies skipped tests and their containing tests.
func approvedSkipBranches(results []ledger.Result) map[string]bool {
	var branches map[string]bool
	for _, result := range results {
		if result.Status != "approved-skip" {
			continue
		}
		if branches == nil {
			branches = make(map[string]bool)
		}
		for id := result.ID; id != ""; {
			branches[id] = true
			index := strings.LastIndexByte(id, '/')
			if index <= 1 {
				break
			}
			id = id[:index]
		}
	}
	return branches
}
