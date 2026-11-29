package proof

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestTypedProcessLongDurations(t *testing.T) {
	root, indexPath := os.Getenv("TETRA_PROCESS_SCAN_ROOT"), os.Getenv("TETRA_PROCESS_LONG_LIST_INDEX")
	if root == "" || indexPath == "" {
		t.Skip("set process scan root and long-duration listing index")
	}
	data, err := os.ReadFile(filepath.Join(root, "scripts/ci/test-durations.json"))
	if err != nil {
		t.Fatal(err)
	}
	var durations struct {
		Packages map[string]map[string]float64 `json:"packages"`
	}
	if err := json.Unmarshal(data, &durations); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	var listings map[string]string
	if err := json.Unmarshal(data, &listings); err != nil {
		t.Fatal(err)
	}
	var packages []string
	for pkg, tests := range durations.Packages {
		for _, seconds := range tests {
			if seconds >= 10 {
				packages = append(packages, pkg)
				break
			}
		}
	}
	sort.Strings(packages)
	count := 0
	for _, pkg := range packages {
		var names []string
		for name, seconds := range durations.Packages[pkg] {
			if seconds >= 10 {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		var scan *TypedProcessClassifier
		var listErr error
		if listing := listings[pkg]; listing != "" {
			data, listErr = os.ReadFile(listing)
			if listErr == nil {
				scan, listErr = NewTypedProcessClassifier(root, data)
			}
		} else {
			listErr = os.ErrNotExist
		}
		for _, name := range names {
			id := "./" + strings.TrimPrefix(pkg, "tetra_language/") + "/" + name
			got := TestClassification{}
			if listErr != nil {
				got.Reason = "package listing: " + listErr.Error()
			} else {
				got = scan.Classify(id)
			}
			t.Logf("LONG %s %.2f class=%s process=%t complete=%t reason=%q", id,
				durations.Packages[pkg][name], got.Class, got.ProcessBehavior, got.Complete, got.Reason)
			count++
		}
	}
	if count == 0 {
		t.Fatal("no tests have durations of at least 10 seconds")
	}
	t.Logf("long-duration tests: %d", count)
}
