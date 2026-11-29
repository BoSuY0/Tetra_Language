package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/explain"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
)

type testProofExplanation struct {
	Run       string           `json:"run"`
	Test      string           `json:"test"`
	Decisions []proof.Decision `json:"decisions"`
}

// latestTestProof reports recorded decisions; it does not choose tests or grant proofs.
func latestTestProof(root, subject string) (*testProofExplanation, error) {
	if !strings.HasPrefix(subject, "Test") && !strings.Contains(subject, "/Test") {
		return nil, nil
	}
	dir := filepath.Join(root, ".cache/verify/runs")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() > entries[j].Name() })
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path, err := runDir(root, entry.Name())
		if err != nil {
			continue
		}
		if summary, err := ledger.ReadSummary(path); err != nil ||
			summary.Receipt.Run != entry.Name() {
			continue
		}
		file, err := os.Open(filepath.Join(path, "ledger.jsonl"))
		if err != nil {
			continue
		}
		var found *testProofExplanation
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 4096), 8<<20)
		for scanner.Scan() {
			var event ledger.Event
			if decodeJSON(scanner.Bytes(), &event) != nil || event.Kind != "shadow_decision" ||
				(event.Test != subject && filepath.Base(event.Test) != subject) {
				continue
			}
			var decisions []proof.Decision
			if decodeJSON([]byte(event.Detail), &decisions) == nil && len(decisions) != 0 {
				found = &testProofExplanation{Run: entry.Name(), Test: event.Test, Decisions: decisions}
			}
		}
		scanErr := scanner.Err()
		_ = file.Close()
		if scanErr == nil && found != nil {
			return found, nil
		}
	}
	return nil, nil
}

func explainSubject(root string, args []string) int {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(os.Stderr, "usage: verify explain <file-or-function>")
		return 4
	}
	misses, err := explain.ReadMisses(filepath.Join(root, ".cache/verify/misses.jsonl"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "explain:", err)
		return 2
	}
	costs, _, err := ledger.Costs(filepath.Join(root, ".cache/verify/history.jsonl"),
		runSoakTier())
	if err != nil {
		fmt.Fprintln(os.Stderr, "explain:", err)
		return 2
	}
	result, err := explainRecordedCoverage(root, args[0], misses, costs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "explain:", err)
		return 2
	}
	proofDecision, err := latestTestProof(root, args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "explain proof:", err)
		return 2
	}
	tools, _, pathErr := pathToolsInventory(context.Background(), os.Getenv("PATH"))
	var metadataOnly []string
	for _, tool := range tools {
		if tool.metadataOnly {
			metadataOnly = append(metadataOnly, tool.candidate)
		}
	}
	answer := struct {
		explain.Explanation
		MetadataOnlyTools []string              `json:"metadata_only_tools,omitempty"`
		PathToolsError    string                `json:"path_tools_error,omitempty"`
		ProofDecision     *testProofExplanation `json:"proof_decision,omitempty"`
	}{Explanation: result, MetadataOnlyTools: metadataOnly, ProofDecision: proofDecision}
	if pathErr != nil {
		answer.PathToolsError = pathErr.Error()
	}
	return printJSON(answer)
}

func failureMemory(root string, args []string) int {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: verify memory <run> <test-id>")
		return 4
	}
	dir, err := runDir(root, args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	r, err := ledger.ReadReceipt(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "memory:", err)
		return 2
	}
	history, err := answer.ReadHistory(filepath.Join(root, ".cache/verify/runs"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "memory:", err)
		return 2
	}
	return printJSON(answer.FailureMemory(history, r, args[1], 20))
}

func rankHistory(root string, args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(os.Stderr, "usage: verify rank")
		return 4
	}
	history, err := answer.ReadHistory(filepath.Join(root, ".cache/verify/runs"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "rank:", err)
		return 2
	}
	return printJSON(struct {
		Ranking answer.Ranking `json:"ranking"`
		Issues  []string       `json:"incomplete_history,omitempty"`
	}{answer.Rank(history), history.Issues})
}

func printJSON(value any) int {
	if err := json.NewEncoder(os.Stdout).Encode(value); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return 0
}
