package full

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/goshard"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/liveonly"
)

const (
	exactProfilePath = "scripts/ci/test-exact-cold.json"
	exactShardLeg    = "cold.sharded-historical-soaks"
	exactSamples     = 240001304
	ExactColdLimit   = 300 * time.Second
)

type exactProfile struct {
	Samples    map[string]uint64
	Unicode    map[string]int
	Controls   []string
	Unresolved []string
}

type ExactColdOptions struct {
	Started time.Time
	Slots   int
	// ResultPath holds the canonical run directory for the timed launcher.
	ResultPath string
	// RunShards routes the named live-only tests to the outer live leg.
	// It must keep all four module patterns and reject every other omission.
	RunShards func(goshard.Options, []string) error
	profile   exactProfile
	raw       []byte
}

type ExactAdmission interface {
	verifyexec.Executor
	// CheckExactHost requires enforced CPU containment and measurement of
	// every compiler descendant from before setup, not a sampled process list.
	// It also verifies checkout-bound graph freshness before image capture.
	CheckExactHost(context.Context, string) error
	// ExactEvidence returns the reconciliation for this run after slot release.
	ExactEvidence(context.Context) (ExactAdmissionEvidence, error)
}

func exactEnvironment(env []string, scratch string) []string {
	bound := map[string]string{
		"TMPDIR":                  filepath.Join(scratch, "gotmp"),
		"XDG_CACHE_HOME":          filepath.Join(scratch, "xdg"),
		"TETRA_VERIFY_CACHE_ROOT": filepath.Join(scratch, "objects"),
	}
	result := make([]string, 0, len(env)+len(bound))
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if _, replace := bound[name]; !replace {
			result = append(result, entry)
		}
	}
	for name, value := range bound {
		result = append(result, name+"="+value)
	}
	sort.Strings(result)
	return result
}

type ExactAdmissionEvidence struct {
	Complete                bool   `json:"complete"`
	CPULeaks                uint64 `json:"cpu_leaks"`
	SwapPages               uint64 `json:"swap_pages"`
	CompilerPeak            int    `json:"compiler_peak"`
	LiveDescendants         uint64 `json:"live_descendants"`
	ScopeLedgerSHA256       string `json:"scope_ledger_sha256"`
	CompilerLedgerSHA256    string `json:"compiler_ledger_sha256"`
	CompilerInventorySHA256 string `json:"compiler_inventory_sha256"`
}

type exactNoSwap struct{ verifyexec.Executor }

func (e exactNoSwap) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	job.NoSwap = true
	out, err := e.Executor.Run(ctx, job)
	if err == nil && (!out.SwapAccounted || out.SwapInPages != 0 || out.SwapOutPages != 0) {
		err = fmt.Errorf("exact cold job %s has missing or nonzero scope swap counters", job.Name)
	}
	return out, err
}

func (e ExactAdmissionEvidence) validate() error {
	if !e.Complete || e.CPULeaks != 0 || e.SwapPages != 0 ||
		e.CompilerPeak < 1 || e.CompilerPeak > 4 || e.LiveDescendants != 0 {
		return fmt.Errorf("exact admission did not reconcile: %+v", e)
	}
	for _, digest := range []string{e.ScopeLedgerSHA256, e.CompilerLedgerSHA256,
		e.CompilerInventorySHA256} {
		raw, err := hex.DecodeString(digest)
		if err != nil || len(raw) != sha256.Size {
			return errors.New("missing scope ledger or independent compiler provenance")
		}
	}
	return nil
}

func loadExactProfile(root string, inventory tierInventory) (exactProfile, []byte, error) {
	var profile exactProfile
	var document struct {
		Schema     string                       `json:"schema"`
		Samples    map[string]map[string]uint64 `json:"sample_counts"`
		Unicode    map[string]int               `json:"unicode_rows"`
		Controls   []string                     `json:"controls"`
		Unresolved []string                     `json:"unresolved"`
	}
	raw, err := os.ReadFile(filepath.Join(root, exactProfilePath))
	if err != nil {
		return profile, nil, err
	}
	if err := strictjson.Decode(raw, &document, strictjson.UnlimitedLimits()); err != nil {
		return profile, nil, err
	}
	const memoryPkg = "./compiler/tests/memory/"
	const unicodePkg = "./compiler/tests/semantics/"
	profile = exactProfile{Samples: map[string]uint64{}, Unicode: map[string]int{},
		Unresolved: document.Unresolved}
	for parent, children := range document.Samples {
		if len(children) == 0 || strings.Contains(parent, "/") {
			return profile, nil, fmt.Errorf("invalid exact memory parent %q", parent)
		}
		for child, count := range children {
			id := memoryPkg + parent
			if child != "" {
				id += "/" + child
			}
			profile.Samples[id] = count
		}
	}
	for name, rows := range document.Unicode {
		profile.Unicode[unicodePkg+name] = rows
	}
	for _, name := range document.Controls {
		profile.Controls = append(profile.Controls, memoryPkg+name)
	}
	const schema = "tetra.verify.exact-cold.v1"
	if document.Schema != schema || len(profile.Samples) != 36 || len(profile.Unicode) != 2 ||
		len(profile.Controls) != 2 {
		return profile, nil, errors.New("invalid exact cold profile schema or inventory size")
	}
	var historical []string
	for _, leg := range inventory.Legs {
		if leg.Kind == "sharded" && leg.ID != exactShardLeg {
			return profile, nil, fmt.Errorf("unexpected sharded leg in exact plan: %s", leg.ID)
		}
		if leg.ID == exactShardLeg {
			if leg.Class != "cold" || leg.Kind != "sharded" ||
				!slices.Equal(leg.Patterns, []string{"./...", "./compiler/...", "./cli/...", "./tools/..."}) {
				return profile, nil, errors.New("exact plan must shard all four workspace modules")
			}
			historical = leg.Cases
		}
	}
	if len(inventory.LiveOnly) != 2 {
		return profile, nil, errors.New("exact cold profile requires both named live-only tests")
	}
	var liveIDs []string
	for _, entry := range inventory.LiveOnly {
		liveIDs = append(liveIDs, entry.Package+"/"+entry.Test)
	}
	slices.Sort(liveIDs)
	const release = "./tools/scriptstest/release_v10/"
	if !slices.Equal(liveIDs, []string{release + "TestRoadmapStagedValidatorTraversalLimitsFailClosed",
		release + "TestRoadmapStagedValidatorTreeV2"}) {
		return profile, nil, errors.New("exact plan changed the required live-only inventory")
	}
	var samples uint64
	seen := map[string]bool{}
	for _, id := range historical {
		count := profile.Samples[id]
		if seen[id] || count == 0 || count > exactSamples {
			return profile, nil, fmt.Errorf("invalid exact memory count for %s", id)
		}
		seen[id] = true
		samples += count
	}
	if len(seen) != len(profile.Samples) || samples != exactSamples {
		return profile, nil, errors.New("exact memory inventory differs from the historical profile")
	}
	const semantics = "./compiler/tests/semantics/TestSurfaceTextUnicode17Official"
	if profile.Unicode[semantics+"BidiCharacterExhaustiveRuntime"] != 91707 ||
		profile.Unicode[semantics+"LineBreakExhaustiveRuntime"] != 19338 {
		return profile, nil, errors.New("exact profile is missing the two whole Unicode 17 suites")
	}
	const memory = "./compiler/tests/memory/TestIsolatedNativeRSSProbe"
	controls := map[string]bool{}
	for _, id := range profile.Controls {
		controls[id] = true
	}
	if !controls[memory+"RefusesLowLimitV1"] || !controls[memory+"RejectsCapSetupFailureV1"] {
		return profile, nil, errors.New("exact profile is missing its native cap failure controls")
	}
	return profile, raw, nil
}

func checkExactPrerequisites(root string, profile exactProfile) error {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return errors.New("exact cold verification requires Linux amd64")
	}
	var err error
	var unavailable []string
	for _, name := range []string{"graphify-out/graph.json", ".codegraph", ".codegraph-tool"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			unavailable = append(unavailable, name)
		}
	}
	if len(unavailable) != 0 {
		err = fmt.Errorf("checkout-bound graph prerequisites missing: %s",
			strings.Join(unavailable, ", "))
	}
	if len(profile.Unresolved) != 0 {
		err = errors.Join(err, fmt.Errorf("unresolved exact profile: %s",
			strings.Join(profile.Unresolved, "; ")))
	}
	socket := filepath.Join(root, ".cache/v/1/.cache/a-1234567890/docs/socket")
	if len(socket) >= 108 {
		err = errors.Join(err, fmt.Errorf("sealed exact worktree socket path exceeds Unix limit: %s",
			socket))
	}
	return err
}

func (e *ExactColdOptions) bindImage(image string) error {
	raw, err := os.ReadFile(filepath.Join(image, exactProfilePath))
	if err != nil {
		return err
	}
	if sha256.Sum256(raw) != sha256.Sum256(e.raw) {
		return errors.New("sealed exact cold profile differs from the checked profile")
	}
	return nil
}

type exactTerminal struct {
	outcome string
	samples uint64
}

type exactExternalTest struct {
	ID          string `json:"id"`
	Disposition string `json:"disposition"`
}

func sameExternalTests(actual []exactExternalTest, expected []string) bool {
	if len(actual) != len(expected) {
		return false
	}
	seen := make(map[string]bool, len(actual))
	for _, row := range actual {
		if row.Disposition != "required_live" || seen[row.ID] || !slices.Contains(expected, row.ID) {
			return false
		}
		seen[row.ID] = true
	}
	return true
}

func checkExactRoster(out string, packages map[string]bool, tests map[string]exactTerminal,
	external map[string][]string,
) error {
	var listed struct {
		Schema   string              `json:"schema"`
		Packages map[string][]string `json:"packages"`
	}
	err := strictjson.DecodeExtensibleFile(filepath.Join(out, "tests.json"),
		&listed, strictjson.UnlimitedLimits())
	if err != nil || listed.Schema != "tetra.test.go-shard.tests.v1" ||
		len(listed.Packages) == 0 || len(listed.Packages) != len(packages) {
		return errors.Join(errors.New("missing or mismatched exact package enumeration"), err)
	}
	routed := make(map[string]bool)
	for pkg, names := range external {
		for _, name := range names {
			id, err := canonicalTest(pkg, name)
			if err != nil || routed[id] || strings.Contains(name, "/") {
				return fmt.Errorf("invalid duplicate or nested external test %s/%s", pkg, name)
			}
			routed[id] = true
		}
	}
	top := make(map[string]bool)
	for pkg, names := range listed.Packages {
		if !packages[pkg] {
			return fmt.Errorf("missing exact package result for %s", pkg)
		}
		for _, name := range names {
			id, err := canonicalTest(pkg, name)
			if err != nil || top[id] || strings.Contains(name, "/") {
				return fmt.Errorf("invalid binary enumeration: %s/%s", pkg, name)
			}
			top[id] = true
			_, ran := tests[id]
			if ran == routed[id] {
				return fmt.Errorf("test %s lacks its unique shard or external disposition", id)
			}
		}
	}
	for id := range routed {
		if !top[id] {
			return fmt.Errorf("external test was not enumerated: %s", id)
		}
	}
	for id := range tests {
		if root := topLevelID(id); !top[root] || routed[root] {
			return fmt.Errorf("unexpected exact shard result: %s", id)
		}
	}
	return nil
}

func requireExactLive(entries []liveonly.Entry, tests []ledger.Result) error {
	want := make(map[string]bool, len(entries))
	for _, entry := range entries {
		want[entry.Package+"/"+entry.Test] = true
	}
	for _, test := range tests {
		if !want[topLevelID(test.ID)] || test.Status != "passed" {
			return fmt.Errorf("unplanned or nonpassing live-only result %s", test.ID)
		}
	}
	for id := range want {
		count := 0
		for _, test := range tests {
			if test.ID == id {
				count++
			}
		}
		if count != 1 {
			return fmt.Errorf("expected one fresh live-only pass for %s, got %d", id, count)
		}
	}
	return nil
}

func appendExactShardLogs(out, runPath string, count int) error {
	dir := filepath.Join(out, "shards")
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != count || count == 0 {
		return errors.Join(errors.New("exact sharded event logs do not match scope count"), err)
	}
	for _, entry := range files {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			return fmt.Errorf("invalid exact sharded event log %s", entry.Name())
		}
		file, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			return err
		}
		if err := errors.Join(appendResults(runPath, file), file.Close()); err != nil {
			return err
		}
	}
	return nil
}

func (p exactProfile) reconcile(tests map[string]exactTerminal) error {
	for id, want := range p.Samples {
		got := tests[id]
		if got.outcome != "pass" || got.samples != want {
			return fmt.Errorf("exact memory %s: outcome %q samples %d, want pass and %d",
				id, got.outcome, got.samples, want)
		}
	}
	for id, got := range tests {
		if got.samples != 0 && p.Samples[id] == 0 {
			return fmt.Errorf("unexpected exact memory evidence: %s", id)
		}
	}
	for _, id := range p.Controls {
		if tests[id].outcome != "pass" {
			return fmt.Errorf("native cap control did not pass: %s", id)
		}
	}
	for id, want := range p.Unicode {
		if tests[id].outcome != "pass" || tests[id+"/failure-status"].outcome != "pass" {
			return fmt.Errorf("Unicode suite or failure-status control did not pass: %s", id)
		}
		rows := make([]bool, want)
		for subtest, got := range tests {
			label, ok := strings.CutPrefix(subtest, id+"/")
			if !ok || label == "failure-status" {
				continue
			}
			a, b, ok := strings.Cut(label, "-")
			first, firstErr := strconv.Atoi(a)
			last, lastErr := strconv.Atoi(b)
			const batchRows = 4096
			if !ok || len(a) != 5 || len(b) != 5 || firstErr != nil || lastErr != nil ||
				first < 0 || first >= want || first%batchRows != 0 ||
				last != min(want, first+batchRows)-1 || got.outcome != "pass" {
				return fmt.Errorf("invalid Unicode batch %s", subtest)
			}
			for row := first; row <= last; row++ {
				if rows[row] {
					return fmt.Errorf("overlapping Unicode batch %s at row %d", subtest, row)
				}
				rows[row] = true
			}
		}
		for row, ok := range rows {
			if !ok {
				return fmt.Errorf("Unicode suite %s is missing row %d", id, row)
			}
		}
	}
	return nil
}
