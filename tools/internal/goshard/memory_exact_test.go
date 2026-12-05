package goshard

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestExactMemoryKeepsSiblingThreadsOutOfRegularJobs(t *testing.T) {
	cores := []*cpuCore{
		{cpus: []int{0, 1}, freq: 50}, {cpus: []int{3}, freq: 50},
		{cpus: []int{4, 5}, freq: 60}, {cpus: []int{6}, freq: 40},
	}
	// CPU 2 is outside the parent affinity. The fast core's sibling is
	// allowed but cannot belong to any regular job while its observer runs.
	native, rest, err := exactMemoryCPUs(cores, 2, nil, nil)
	if err != nil || !slices.Equal(native, []int{4, 0}) || !slices.Equal(rest, []int{3, 6}) {
		t.Fatalf("native=%v regular=%v error=%v", native, rest, err)
	}
	for _, slots := range []int{0, len(cores)} {
		if _, _, err := exactMemoryCPUs(cores, slots, nil, nil); err == nil {
			t.Fatalf("accepted %d slots on %d cores", slots, len(cores))
		}
	}
	cores[0].unknownTopology = true
	if _, _, err := exactMemoryCPUs(cores, 1, nil, nil); err == nil {
		t.Fatal("accepted unproven sibling isolation")
	}
}

func TestExactMemoryAccountsForLoadOnBothThreads(t *testing.T) {
	cores := []*cpuCore{
		{cpus: []int{0, 1}, freq: 58}, {cpus: []int{2, 3}, freq: 56},
		{cpus: []int{5}, freq: 41}, {cpus: []int{7}, freq: 41},
	}
	// CPU 0 is busy; its idle sibling still shares execution resources with it.
	idle := map[int]float64{0: 0, 1: .98, 2: .74, 3: .95, 5: .99, 7: .60}
	native, rest, err := exactMemoryCPUs(cores, 2, idle, nil)
	if err != nil || !slices.Equal(native, []int{3, 5}) || !slices.Equal(rest, []int{0, 7, 1}) {
		t.Fatalf("native=%v regular=%v err=%v", native, rest, err)
	}
	delete(idle, 7)
	if native, _, _ := exactMemoryCPUs(cores, 2, idle, nil); !slices.Equal(native, []int{0, 2}) {
		t.Fatalf("partial observation changed the fallback ordering: %v", native)
	}
}

func TestExactMemoryRanksMaskedOutSiblingsWithoutAllocatingThem(t *testing.T) {
	cores := []*cpuCore{
		{cpus: []int{1}, siblings: []int{0, 1}, freq: 58},
		{cpus: []int{2, 3}, siblings: []int{2, 3}, freq: 56},
		{cpus: []int{4}, siblings: []int{4}, freq: 41},
	}
	idle := map[int]float64{0: 0, 1: 1, 2: .8, 3: .9, 4: 1}
	native, rest, err := exactMemoryCPUs(cores, 1, idle, nil)
	if err != nil || !slices.Equal(native, []int{3}) || !slices.Equal(rest, []int{4, 1}) {
		t.Fatalf("native=%v regular=%v err=%v", native, rest, err)
	}
	cores[2].siblings = []int{1, 4}
	if _, _, err := exactMemoryCPUs(cores, 1, idle, nil); err == nil {
		t.Fatal("accepted contradictory physical topology")
	}
}

func TestExactMemoryExplicitMixedMaskReservesWholeCores(t *testing.T) {
	var cores []*cpuCore
	for cpu := 0; cpu < 16; cpu += 2 {
		siblings := []int{cpu, cpu + 1}
		cores = append(cores, &cpuCore{cpus: siblings, siblings: siblings, freq: 56})
	}
	for cpu := 16; cpu < 32; cpu++ {
		cores = append(cores, &cpuCore{cpus: []int{cpu}, siblings: []int{cpu}, freq: 41})
	}
	fixed, err := parseCPUList("1,3,5,7,9,11,13,15,16-23")
	if err != nil {
		t.Fatal(err)
	}
	native, rest, err := exactMemoryCPUs(cores, len(fixed), map[int]float64{1: 0}, fixed)
	if err != nil || !slices.Equal(native, fixed) ||
		!slices.Equal(rest, []int{24, 25, 26, 27, 28, 29, 30, 31}) {
		t.Fatalf("explicit native=%v regular=%v err=%v", native, rest, err)
	}
	cores[0].cpus = []int{1}
	for _, row := range []struct {
		slot int
		cpus []int
		want string
	}{
		{1, []int{0}, "allowed affinity"},
		{1, []int{32}, "allowed affinity"},
		{2, []int{2, 3}, "already reserved physical core"},
		{2, []int{3, 3}, "already reserved physical core"},
		{1, []int{1, 3}, "expected 1 explicit exact CPUs"},
		{22, append(slices.Clone(fixed), 24, 25, 26, 27, 28, 29), "3 spare physical cores"},
	} {
		_, _, err := exactMemoryCPUs(cores, row.slot, nil, row.cpus)
		if err == nil || !strings.Contains(err.Error(), row.want) {
			t.Errorf("width=%d mask=%v error=%v; want %q", row.slot, row.cpus, err, row.want)
		}
	}
}

func TestExactMemoryExplicitWidthKeepsOtherAdmissionLimits(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, root, "scripts/ci/test-tiers.json", `{"schema":"tetra.verify.test-tiers.v1",
	"state":"complete","legs":[{"id":"cold.sharded-historical-soaks",
	"cases":["./compiler/tests/memory/TestParent/exact"]}]}`)
	config := func() *configFile {
		return &configFile{Packages: map[string]packageConfig{
			tetraMemoryPackage: {MemorySoaks: true, SoakRSSMiB: 512},
		}}
	}
	opts := Options{PipelineExact: true, ExactMemorySlots: 16,
		Env: []string{"TETRA_MEMORY_SOAK_TIER=full"}}
	if err := configureExactMemory(root, opts, config()); err == nil {
		t.Fatal("automatic layout admitted more than eight slots")
	}
	opts.ExactMemoryMask = "1,3,5,7,9,11,13,15,16-23"
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		if err := configureExactMemory(root, opts, config()); err == nil {
			t.Fatal("explicit layout accepted an unsupported host")
		}
		return
	}
	cfg := config()
	if err := configureExactMemory(root, opts, cfg); err != nil {
		t.Fatal(err)
	}
	setting := cfg.Packages[tetraMemoryPackage]
	if len(cfg.exactCPUSet) != 16 || setting.SoakCPUs != 16 || setting.SoakRSSMiB != 1024 ||
		len(setting.exactMemory["TestParent"]) != 1 {
		t.Fatalf("explicit layout lost the width, reservation or inventory: %+v", setting)
	}
	opts.Env = append(opts.Env, "TETRA_MEMORY_SOAK_SLOTS=8")
	if err := configureExactMemory(root, opts, config()); err == nil ||
		!strings.Contains(err.Error(), "between 1 and 8") {
		t.Fatalf("ignored the operator's lower slot ceiling: %v", err)
	}
}

func TestExactMemoryCPUWindowRejectsUnreliableCounters(t *testing.T) {
	a := cpuTimeSample("cpu  0 0 0 0 0 0 0 0\ncpu0 1 2 3 10 2 3 4 5 700 900\ncpu1 0 0 0 20 0 0 0 0\n")
	b := cpuTimeSample(
		"cpu0 3 2 3 16 4 3 4 5 6000 7000\ncpu1 0 0 0 4 0 0 0 0\n" +
			"cpu2 0 0 0 900 0 0 0 0\ncpu3 0 0 0 X 0 0 0 0\n",
	)
	got := idleDuringPreparation(a, b)
	if len(got) != 1 || got[0] != .8 || a[0].total != 30 {
		t.Fatalf("initial=%v, final=%v, idle fractions=%v", a, b, got)
	}
	got = idleDuringPreparation(
		map[int]cpuTicks{0: {0, 5}, 1: {0, 20}}, map[int]cpuTicks{0: {5, 10}, 1: {20, 30}},
	)
	if len(got) != 0 {
		t.Fatalf("accepted short or inconsistent samples: %v", got)
	}
}

func TestExactMemoryCombinedBuildStillRunsVet(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := fixtureModule(t)
	out := t.TempDir()
	if err := os.Mkdir(filepath.Join(out, "build"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ok", "badvet"} {
		t.Run(name, func(t *testing.T) {
			path := "example.test/fixture/" + name
			rec := &weightRecorder{weights: map[string]int{}}
			job := shard{Package: goPackage{ImportPath: path, Dir: filepath.Join(root, name),
				TestGoFiles: []string{"fixture_test.go"}}, RSSMiB: 4096}
			res := prepare(
				t.Context(), root, out, out, Options{Timeout: 2 * time.Minute, Executor: rec}, job, false, 2,
			)
			if (res.Err != nil) != (name == "badvet") || rec.weights["build"] != 2 {
				t.Fatalf("build=%v, jobs=%v", res.Err, rec.calls)
			}
			if name == "badvet" {
				log, err := os.ReadFile(filepath.Join(out, "build", slug(path)+".log"))
				if err != nil || !strings.Contains(string(log), "fmt.Printf format %d") || len(rec.calls) != 1 {
					t.Fatalf("vet diagnostic=%q; jobs %v; err=%v", log, rec.calls, err)
				}
			} else if !slices.Contains(res.Listed, "TestPassing") || rec.weights["list"] != 1 ||
				len(rec.calls) != 2 {
				t.Fatalf("listed=%v jobs=%v", res.Listed, rec.calls)
			}
		})
	}
}

func TestExactMemoryPlansWholeParentsBeforeOrdinaryWork(t *testing.T) {
	pkg := goPackage{ImportPath: tetraMemoryPackage}
	names := []string{"TestSlow", "TestKnown", "TestNew", "TestPinned", "TestOtherSoak", "TestQuiet"}
	cfg := packageConfig{
		Shards: 2, MemorySoaks: true, SoakCPUs: 2, SoakShards: 1, RSSMiB: 1,
		QuietTests: []string{"TestQuiet"}, PinGroups: [][]string{{"TestNew", "TestPinned"}},
		exactMemory: map[string][]string{
			"TestKnown": {"TestKnown"}, "TestNew": {"TestNew/one", "TestNew/two"},
		},
	}
	soaks := map[string]bool{
		"TestKnown": true, "TestNew": true, "TestPinned": true, "TestOtherSoak": true,
	}
	times := map[string]float64{"TestSlow": 100, "TestQuiet": 200, "TestKnown": 2}
	jobs, err := planShards(pkg, names, times, cfg, soaks, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkUnion(names, jobs); err != nil {
		t.Fatal(err)
	}
	order := []shard{}
	_, err = schedule(t.Context(), jobs, 1, 10<<20,
		func() (memoryState, error) { return memoryState{Available: reserveBytes + 10<<20}, nil },
		func(_ context.Context, job shard) jobResult {
			order = append(order, job)
			return jobResult{Job: job}
		})
	if err != nil || len(order) != 4 {
		t.Fatalf("scheduled %d groups: %v", len(order), err)
	}
	parents := slices.Sorted(slices.Values(order[0].Names))
	leaves := slices.Sorted(slices.Values(order[0].ExactMemory))
	if !order[0].Soak || !slices.Equal(parents, []string{"TestKnown", "TestNew", "TestPinned"}) ||
		!slices.Equal(leaves, []string{"TestKnown", "TestNew/one", "TestNew/two"}) || !order[3].Quiet {
		t.Fatalf("wrong first or last group: %+v / %+v", order[0], order[3])
	}
	if _, err := planShards(pkg, []string{"TestSlow"}, times, packageConfig{
		MemorySoaks: true, exactMemory: cfg.exactMemory,
	}, nil, false); err == nil {
		t.Fatal("accepted a selection without an exact case")
	}
}

func TestExactMemoryRequiresEvidenceFromEachLeaf(t *testing.T) {
	const name = "TestParent/child"
	const marker = "memory_test.go:123" + historicalMemoryMarker
	const reading = "probe_test.go:33: exact native smaps Rss=360 Pss=360 " +
		"AnonHugePages=0 KiB (12000038 samples)"
	type event struct{ name, line string }
	for _, c := range []struct {
		label, outcome string
		events         []event
		want           bool
	}{
		{"complete", "pass", []event{{name, marker}, {name, reading}}, true},
		{"short tier", "pass", []event{
			{name, "probe: soak tier=short rounds=200000 observer=exact"}, {name, reading},
		}, false},
		{"undeclared leaf", "pass", []event{{"TestParent", marker}, {name, reading}}, false},
		{"sibling reading", "pass", []event{{name, marker}, {"TestOther", reading}}, false},
		{"no terminal", "", []event{{name, marker}, {name, reading}}, false},
		{"skipped", "skip", []event{{name, marker}, {name, reading}}, false},
		{"duplicate marker", "pass", []event{{name, marker}, {name, reading}, {name, marker}}, false},
		{"duplicate reading", "pass", []event{{name, marker}, {name, reading}, {name, reading}}, false},
		{"zero samples", "pass", []event{
			{name, marker}, {name, strings.ReplaceAll(reading, "12000038", "0")},
		}, false},
	} {
		t.Run(c.label, func(t *testing.T) {
			proof := &exactMemoryProof{}
			var failed bool
			for _, e := range c.events {
				if err := observeExactMemory(
					map[string]*exactMemoryProof{name: proof}, e.name, e.line,
				); err != nil {
					failed = true
				}
			}
			if got := !failed && proof.passed(c.outcome); got != c.want || got && proof.samples != 12000038 {
				t.Fatalf("accepted=%t evidence=%+v; want accepted=%t", got, proof, c.want)
			}
		})
	}
}

func TestExactMemoryInventoryRejectsWrongCases(t *testing.T) {
	const valid = `{"schema":"tetra.verify.test-tiers.v1","state":"complete","legs":[
		{"id":"cold.sharded-historical-soaks","cases":["./compiler/tests/memory/TestA/one"]}]}`
	for _, c := range []struct{ from, to string }{
		{"complete", "draft"},
		{"cold.sharded-historical-soaks", "other"},
		{"compiler/tests/memory", "tools/other"},
		{"TestA/one", "TestA/"},
		{"TestA/one\"", "TestA/one\",\"./compiler/tests/memory/TestA/one\""},
		{"valid-case", "unchanged"},
	} {
		path := filepath.Join(t.TempDir(), "tiers.json")
		if err := os.WriteFile(path, []byte(strings.Replace(valid, c.from, c.to, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		cases, err := readExactMemoryCases(path, nil)
		if c.from == "valid-case" {
			if err != nil || !slices.Equal(cases["TestA"], []string{"TestA/one"}) {
				t.Fatalf("valid inventory: %v / %v", cases, err)
			}
		} else if err == nil {
			t.Fatalf("accepted invalid inventory: %s -> %s", c.from, c.to)
		}
	}
}

func TestExactMemoryRefusesShortcutsAndHigherLimits(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		if err := configureExactMemory(
			t.TempDir(), Options{ExactMemorySlots: 1}, &configFile{},
		); err == nil {
			t.Fatal("accepted an unsupported host")
		}
		return
	}
	for _, c := range []struct {
		name string
		opts Options
		want string
	}{
		{"default light tier",
			Options{ExactMemorySlots: 1, Env: []string{}},
			"TETRA_MEMORY_SOAK_TIER=full",
		},
		{"short tier",
			Options{ExactMemorySlots: 1, Env: []string{"TETRA_MEMORY_SOAK_TIER=short"}},
			"TETRA_MEMORY_SOAK_TIER=full",
		},
		{"explicit ceiling",
			Options{ExactMemorySlots: 2, Env: []string{"TETRA_MEMORY_SOAK_SLOTS=1"}},
			"between 1 and 1",
		},
		{"proof skip",
			Options{ExactMemorySlots: 1, Omit: map[string][]string{tetraMemoryPackage: {"TestX"}}},
			"fresh",
		},
		{"pipeline without exact", Options{PipelineExact: true}, "--pipeline-exact requires"},
		{
			"explicit mask without pipeline",
			Options{ExactMemorySlots: 1, ExactMemoryMask: "0"},
			"--exact-memory-cpus requires",
		},
		{
			"explicit count mismatch",
			Options{ExactMemorySlots: 1, ExactMemoryMask: "0-1", PipelineExact: true},
			"must supply one CPU",
		},
		{
			"unrepresentable explicit CPU",
			Options{ExactMemorySlots: 1, ExactMemoryMask: "9223372036854775807", PipelineExact: true},
			"exceeds the native affinity mask",
		},
		{
			"unrepresentable explicit range",
			Options{ExactMemorySlots: 1, ExactMemoryMask: "0-65535", PipelineExact: true},
			"exceeds the native affinity mask",
		},
		{
			"overlong explicit list",
			Options{ExactMemorySlots: 1, ExactMemoryMask: "0-1023,0", PipelineExact: true},
			"more entries than the native affinity mask",
		},
		{"batch without pipeline", Options{BatchBuildOnly: true}, "--batch-build-only requires"},
		{"unpinned", Options{ExactMemorySlots: 1, Env: []string{"TETRA_MEMORY_SOAK_PIN=0"}}, "pinning"},
		{"too many workers", Options{ExactMemorySlots: 1, MaxHeavy: 5}, "four compiler jobs"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.opts.Env == nil {
				c.opts.Env = []string{"TETRA_MEMORY_SOAK_TIER=full"}
			} else if _, present := lookupEnv(c.opts.Env, "TETRA_MEMORY_SOAK_TIER"); len(c.opts.Env) != 0 &&
				!present {
				c.opts.Env = append(c.opts.Env, "TETRA_MEMORY_SOAK_TIER=full")
			}
			if err := configureExactMemory(t.TempDir(), c.opts, &configFile{}); err == nil ||
				!strings.Contains(err.Error(), c.want) {
				t.Fatalf("error = %v, want %q", err, c.want)
			}
		})
	}
}
