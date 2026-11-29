package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"

	"tetra_language/compiler/internal/entryledger"
)

func readRequestedTests(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var names []string
	seen := make(map[string]bool)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		name := strings.TrimSpace(scanner.Text())
		if name == "" || seen[name] {
			continue
		}
		if name == "unknown" {
			return nil, fmt.Errorf("unknown is not a test identity")
		}
		seen[name] = true
		names = append(names, name)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("requested-test manifest is empty")
	}
	return names, nil
}

func perTestVerdicts(
	entries []entryledger.Entry, results []result, expected []string,
) []testResult {
	byTest := make(map[string][]result)
	unknown := false
	for index, entry := range entries {
		name := entry.Test
		if name == "" || name == "unknown" {
			name = "unknown"
			unknown = true
		}
		byTest[name] = append(byTest[name], results[index])
	}
	requested := make(map[string]bool)
	for _, name := range expected {
		requested[name] = true
		if _, ok := byTest[name]; !ok {
			byTest[name] = nil
		}
	}
	names := make([]string, 0, len(byTest))
	for name := range byTest {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]testResult, 0, len(names))
	for _, name := range names {
		item := testResult{Test: name, Entries: byTest[name]}
		if item.Entries == nil {
			item.Entries = []result{}
		}
		if expected == nil {
			item.Reason = joinReason(item.Reason, "requested-test manifest missing")
		} else if !requested[name] {
			item.Reason = joinReason(item.Reason, "entry is not attributed to a requested test")
		}
		if unknown {
			item.Reason = joinReason(item.Reason, "unknown attribution")
		}
		if len(item.Entries) == 0 {
			item.Reason = joinReason(item.Reason, "missing entry")
		}
		for _, entry := range item.Entries {
			if entry.Unrecordable {
				reason := "unrecordable entry"
				if entry.Reason != "" {
					reason += ": " + entry.Reason
				}
				item.Reason = joinReason(item.Reason, reason)
				break
			}
		}
		for _, entry := range item.Entries {
			if entry.Status == "changed" {
				item.Reason = joinReason(item.Reason, "output digest changed")
				break
			}
		}
		// Shadow replay has no authority to establish a complete test record.
		item.Reason = joinReason(item.Reason, "shadow replay only")
		out = append(out, item)
	}
	return out
}
