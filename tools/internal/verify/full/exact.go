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
	"sync"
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

const (
	ExactGraphRefreshJob      = "exact.setup.graph-refresh"
	ExactCodeGraphCopyJob     = "exact.setup.codegraph-copy"
	ExactSetupTreeHashes      = "exact.setup.go-tree-hashes"
	ExactSetupLauncherHash    = "exact.setup.go-launcher-hash"
	ExactFinalTreeHashes      = "exact.final.go-tree-hashes"
	ExactFinalLauncherHash    = "exact.final.go-launcher-hash"
	ExactFinalCompilerLedgers = "exact.final.compiler-ledgers"
)

type ExactGraphProvider interface {
	PrepareExactGraph(context.Context) error
}

type ExactGraphLease interface {
	CopyExactCodeGraph(context.Context) (string, string, string, error)
}

type ExactCaptureRoster interface {
	ExactTrustPasses() int
}

func exactCaptureJobs(trustPasses int) ([]string, error) {
	if trustPasses < 1 || trustPasses > 2 {
		return nil, errors.New("exact capture has no verified trust fixed-point disposition")
	}
	ids := []string{"exact.setup.capture-populate"}
	for pass := 1; pass <= trustPasses; pass++ {
		for cmd := 1; cmd <= 5; cmd++ {
			ids = append(ids, fmt.Sprintf("exact.setup.trust-%d-%d", pass, cmd))
		}
		ids = append(ids, fmt.Sprintf("exact.setup.trust-observe-%d", pass))
	}
	return append(ids, "exact.setup.capture-finish", "exact.setup.verify-initial-image",
		"exact.setup.record-tree-manifest", "exact.final.verify-final-image"), nil
}

type exactProfile struct {
	Samples    map[string]uint64
	Unicode    map[string]int
	Controls   []string
	Unresolved []string
}

type ExactColdOptions struct {
	Started   time.Time
	RunKey    string
	Slots     int
	Placement *goshard.SealedPlacement
	// ResultPath holds the canonical run directory for the timed launcher.
	ResultPath                       string
	profile                          exactProfile
	raw                              []byte
	quiet                            *exactQuiet
	graphCopy, graphDigest, graphify string
}

func exactSHA256(digest string) bool {
	value, ok := strings.CutPrefix(digest, "sha256:")
	return ok && len(value) == 64 && strings.Trim(value, "0123456789abcdef") == ""
}

type ExactAdmission interface {
	verifyexec.Executor
	// CheckExactHost requires enforced CPU containment and measurement of
	// every compiler descendant from before setup, not a sampled process list.
	// It also verifies checkout-bound graph freshness before image capture.
	CheckExactHost(context.Context, string, *goshard.SealedPlacement) error
	BeginQuiet(context.Context) error
	// ExactEvidence returns the reconciliation for this run after slot release.
	ExactEvidence(context.Context, string, []string) (ExactAdmissionEvidence, error)
}

func executionLegs(legs []inventoryLeg, exact bool) []inventoryLeg {
	if !exact {
		return legs
	}
	compilerAt := slices.IndexFunc(legs, func(leg inventoryLeg) bool {
		return leg.ID == "cold.cache-free-compiler" && leg.Kind == "command"
	})
	nativeAt := slices.IndexFunc(legs, func(leg inventoryLeg) bool {
		return leg.ID == "merge.linux-native-build" && leg.Kind == "command"
	})
	reuseCompiler := compilerAt >= 0 && nativeAt >= 0
	result := make([]inventoryLeg, 0, len(legs))
	for i, leg := range legs {
		if reuseCompiler && i == compilerAt {
			continue
		}
		if reuseCompiler && i == nativeAt {
			compiler := legs[compilerAt]
			compiler.CommandLines = []string{
				"rm -f -- <run-dir>/tetra",
				"cache_parent=<new-empty-cache>",
				`compiler_cache="$(mktemp -d "$cache_parent/compiler.XXXXXXXX")"`,
				`GOCACHE="$compiler_cache" go build -buildvcs=false \`,
				"  -o <run-dir>/reference-tetra ./cli/cmd/tetra",
				"env -u TETRA_STAGE0 bash scripts/dev/bootstrap.sh --self-host -o <run-dir>/tetra",
			}
			result = append(result, compiler)
			leg.CommandLines = []string{
				"rm -f -- <report-dir>/tetra",
				"install -m 755 -- <run-dir>/tetra <report-dir>/tetra",
			}
			leg.CPUSeconds, leg.WallSeconds = 6, 6
			leg.ExpectedCPUSeconds, leg.ExpectedWallSeconds = 4, 4
			leg.Proof = "native evidence reuses this run's verified self-hosted compiler"
		}
		if leg.Kind != "sharded" {
			result = append(result, leg)
		}
	}
	for _, leg := range legs {
		if leg.Kind == "sharded" {
			result = append(result, leg)
		}
	}
	return result
}

func checkExactLanePlan(plan *goshard.SealedPlacement, slots int) error {
	if slots < 1 || slots > 8 || len(plan.Prep) == 0 || len(plan.Regular) == 0 ||
		len(plan.Quiet) != 3 ||
		len(plan.Exact.CPUs) != slots {
		return errors.New("exact placement requires setup, prep, native, regular and three quiet lanes")
	}
	physical := map[int]string{}
	ids := map[string]bool{}
	for _, group := range exactLaneGroups(plan) {
		for _, lane := range group {
			if lane.ID == "" || ids[lane.ID] || len(lane.CPUs) == 0 || len(lane.ReservedCPUs) == 0 {
				return fmt.Errorf("incomplete or duplicate exact lane %q", lane.ID)
			}
			ids[lane.ID] = true
			for _, cpu := range lane.CPUs {
				if !slices.Contains(lane.ReservedCPUs, cpu) {
					return fmt.Errorf("exact lane %q does not reserve its CPU %d", lane.ID, cpu)
				}
			}
			for _, cpu := range lane.ReservedCPUs {
				if owner, ok := physical[cpu]; ok || cpu < 0 {
					return fmt.Errorf("physical CPU %d assigned to %q and %q", cpu, owner, lane.ID)
				}
				physical[cpu] = lane.ID
			}
		}
	}
	return nil
}

func exactLaneGroups(plan *goshard.SealedPlacement) [][]goshard.SealedLane {
	return [][]goshard.SealedLane{{plan.Setup, plan.Exact}, plan.Prep, plan.Regular, plan.Quiet}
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
		switch name {
		case "DISPLAY", "WAYLAND_DISPLAY", "DBUS_SESSION_BUS_ADDRESS", "AT_SPI_BUS_ADDRESS",
			"XDG_RUNTIME_DIR":
			continue
		}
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
	if job.ExactLane == "" || job.MemoryMiB <= 0 {
		return verifyexec.Outcome{}, fmt.Errorf("exact job %s lacks lane or memory hint", job.Name)
	}
	job.NoSwap = true
	out, err := e.Executor.Run(ctx, job)
	if err == nil && (!out.SwapAccounted || out.SwapInPages != 0 || out.SwapOutPages != 0) {
		err = fmt.Errorf("exact cold job %s has missing or nonzero scope swap counters", job.Name)
	}
	if err == nil {
		scope := out.Exact
		if scope == nil || scope.Cgroup == "" || !scope.Removed || scope.EffectiveCPUs == "" ||
			scope.ReservedCPUs == "" || scope.SwapMaxBytes != 0 || scope.SwapPeakBytes != 0 {
			return out, fmt.Errorf("missing or invalid exact scope receipt for %s", job.Name)
		}
		for _, event := range []string{"high", "max", "fail"} {
			if n, ok := scope.SwapEvents[event]; !ok || n != 0 {
				return out, fmt.Errorf("unreconciled exact scope swap event %s for %s", event, job.Name)
			}
		}
		reservation := out.ExactMeter
		if reservation == nil || reservation.Job != job.Name || reservation.RunKey != job.RunKey ||
			reservation.Lane != job.ExactLane || reservation.Admitted == 0 ||
			reservation.Admitted >= reservation.Released || reservation.Weight != job.CompilerWeight ||
			reservation.MemoryHintBytes != uint64(job.MemoryMiB)<<20 ||
			reservation.JobCPUCapUsec != uint64(job.CPUBudgetSeconds*1e6) {
			return out, fmt.Errorf("exact meter did not account the requests for %s", job.Name)
		}
	}
	return out, err
}

type exactLane struct {
	verifyexec.Executor
	lane string
}

func (e exactLane) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	if job.ExactLane != "" || e.lane == "" {
		return verifyexec.Outcome{}, fmt.Errorf("unbound or duplicate outer lane for %s", job.Name)
	}
	job.ExactLane = e.lane
	return e.Executor.Run(ctx, job)
}

type exactQuiet struct {
	mu    sync.Mutex
	begin func(context.Context) error
	calls int
	err   error
}

func (q *exactQuiet) start(ctx context.Context) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls++
	if q.calls != 1 {
		q.err = errors.Join(q.err, errors.New("exact quiet transition called more than once"))
		return q.err
	}
	q.err = q.begin(ctx)
	return q.err
}

func (q *exactQuiet) complete() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.calls != 1 || q.err != nil {
		return errors.Join(errors.New("exact quiet transition did not complete exactly once"), q.err)
	}
	return nil
}

type exactFinalJobs struct {
	verifyexec.Executor
	done []string
}

var exactFinalControls = [...]struct {
	from, id string
	argv     []string
}{
	{"go toolchain path", "exact.final.go-toolchain-path", []string{"go", "env", "GOROOT"}},
	{"go launcher path", "exact.final.go-launcher-path",
		[]string{"bash", "-euo", "pipefail", "-c", "command -v go"}},
}

func (e *exactFinalJobs) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	if len(e.done) >= len(exactFinalControls) {
		return verifyexec.Outcome{}, fmt.Errorf("unexpected exact finalization job %s", job.Name)
	}
	want := exactFinalControls[len(e.done)]
	if job.Name != want.from || !slices.Equal(job.Argv, want.argv) {
		return verifyexec.Outcome{}, fmt.Errorf("unexpected exact finalization job %s", job.Name)
	}
	job.Name = want.id
	out, err := e.Executor.Run(ctx, job)
	if err == nil && out.ExitCode == 0 && !out.CPUBudgetExceeded {
		if out.ExactMeter == nil || out.ExactMeter.Phase != "quiet" {
			return out, fmt.Errorf("exact finalization control %s did not run after quiet", want.id)
		}
		e.done = append(e.done, want.id)
	}
	return out, err
}

func ExactFinalControlIDs() []string {
	return []string{exactFinalControls[0].id, exactFinalControls[1].id}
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
	for _, name := range []string{".codegraph-tool"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			unavailable = append(unavailable, name)
		}
	}
	if len(unavailable) != 0 {
		err = fmt.Errorf("checkout-bound graph prerequisites missing: %s",
			strings.Join(unavailable, ", "))
	}
	for _, name := range []string{"graphify-out", ".codegraph"} {
		if _, statErr := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(statErr) {
			err = errors.Join(err, fmt.Errorf("exact graph output must start absent: %s", name))
		}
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
