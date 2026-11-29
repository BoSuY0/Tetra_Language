package main

import (
	"encoding/json"
	"fmt"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
)

type liveOnlyEntry struct {
	Package string   `json:"package"`
	Test    string   `json:"test"`
	Reason  string   `json:"reason"`
	Inputs  []string `json:"inputs"`
}

var liveOnlyPackagePattern = regexp.MustCompile(`^\./[A-Za-z0-9_./-]+$`)

// readLiveOnly accepts unrelated tier fields but rejects malformed live-only entries.
func readLiveOnly(root string) (map[string]liveOnlyEntry, error) {
	var tiers struct {
		Schema   string            `json:"schema"`
		LiveOnly []json.RawMessage `json:"live_only"`
	}
	path := filepath.Join(root, "scripts/ci/test-tiers.json")
	limits := strictjson.DefaultLimits()
	if err := strictjson.DecodeExtensibleFile(path, &tiers, limits); err != nil {
		return nil, err
	}
	if tiers.Schema != "tetra.verify.test-tiers.v1" {
		return nil, fmt.Errorf("invalid test tiers schema")
	}
	entries := make(map[string]liveOnlyEntry, len(tiers.LiveOnly))
	for _, raw := range tiers.LiveOnly {
		var entry liveOnlyEntry
		if err := strictjson.Decode(raw, &entry, limits); err != nil {
			return nil, fmt.Errorf("invalid live-only entry: %w", err)
		}
		if !strings.HasPrefix(entry.Package, "./") ||
			filepath.Clean(entry.Package) != strings.TrimPrefix(entry.Package, "./") ||
			strings.TrimPrefix(entry.Package, "./") == ".." ||
			strings.HasPrefix(strings.TrimPrefix(entry.Package, "./"), "../") ||
			!liveOnlyPackagePattern.MatchString(entry.Package) ||
			!token.IsIdentifier(entry.Test) ||
			strings.TrimSpace(entry.Reason) != entry.Reason || entry.Reason == "" ||
			strings.ContainsAny(entry.Reason, "\r\n") || entry.Inputs == nil {
			return nil, fmt.Errorf("invalid live-only entry for %q", entry.Test)
		}
		for _, input := range entry.Inputs {
			if input == "" || filepath.IsAbs(input) || filepath.Clean(input) != input ||
				input == ".." || strings.HasPrefix(input, "../") {
				return nil, fmt.Errorf("invalid live-only input %q", input)
			}
		}
		key := entry.Package + "/" + entry.Test
		if _, exists := entries[key]; exists {
			return nil, fmt.Errorf("duplicate live-only entry %q", key)
		}
		entries[key] = entry
	}
	return entries, nil
}

func excludeLiveOnly(tests []selector.Test, entries map[string]liveOnlyEntry) (
	[]selector.Test, []ledger.Result,
) {
	var runnable []selector.Test
	var incomplete []ledger.Result
	for _, test := range tests {
		top, _, _ := strings.Cut(test.Name, "/")
		entry, found := entries[test.Package+"/"+top]
		if !found {
			runnable = append(runnable, test)
			continue
		}
		parts := strings.Split(test.Name, "/")
		for i, part := range parts {
			parts[i] = "^" + regexp.QuoteMeta(part) + "$"
		}
		pattern := strings.ReplaceAll(strings.Join(parts, "/"), "'", "'\\''")
		command := fmt.Sprintf("go test -count=1 -run '%s' %s", pattern, entry.Package)
		incomplete = append(incomplete, ledger.Result{ID: test.ID(), Status: "incomplete",
			Detail: "live-only: " + entry.Reason + "; live command: " + command})
	}
	return runnable, incomplete
}

func includeLiveOnlyResults(status string, results, incomplete []ledger.Result) (
	string, []ledger.Result,
) {
	results = append(results, incomplete...)
	if len(incomplete) != 0 && status == "passed" {
		status = "incomplete"
	}
	return status, results
}
