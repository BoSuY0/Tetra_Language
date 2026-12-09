package goshard

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestPlanShardsPreservesTests(t *testing.T) {
	tests := []struct {
		name      string
		names     []string
		durations map[string]float64
		config    packageConfig
		soaks     map[string]bool
		perTest   bool
		shards    int
	}{
		{"one package", []string{"TestA", "TestNew"}, map[string]float64{"TestA": 10},
			packageConfig{}, nil, false, 1},
		{"unknown catch-all", []string{"TestA", "TestB", "TestNew", "TestNew2"},
			map[string]float64{"TestA": 10, "TestB": 1}, packageConfig{Shards: 2}, nil, false, 3},
		{"soak and serial", []string{"TestA", "TestS", "TestNew"},
			map[string]float64{"TestA": 10, "TestS": 5},
			packageConfig{Shards: 2, MemorySoaks: true, SoakShards: 2},
			map[string]bool{"TestS": true, "TestNew": true}, false, 3},
		{"per test", []string{"TestA", "TestB"}, nil, packageConfig{}, nil, true, 2},
		{"empty TestMain", nil, nil, packageConfig{}, nil, true, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			jobs, err := planShards(goPackage{ImportPath: "example/p"}, test.names,
				test.durations, test.config, test.soaks, test.perTest)
			if err != nil || len(jobs) != test.shards {
				t.Fatalf("got %d shards, %v; want %d", len(jobs), err, test.shards)
			}
			if err := checkUnion(test.names, jobs); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWideSoakTestIsAShardOfItsOwn(t *testing.T) {
	names := []string{"TestA", "TestS", "TestWide", "TestT"}
	cfg := packageConfig{Shards: 2, MemorySoaks: true, SoakShards: 2,
		SoakWide: map[string]int{"TestWide": 6, "TestA": 4, "TestGone": 2}}
	soaks := map[string]bool{"TestS": true, "TestT": true, "TestWide": true}
	// TestWide has no duration: it must still not join the unknown soak shard.
	durations := map[string]float64{"TestA": 1, "TestS": 5, "TestT": 5}
	for _, perTest := range []bool{false, true} {
		jobs, err := planShards(goPackage{ImportPath: "example/p"}, names, durations, cfg,
			soaks, perTest)
		if err != nil {
			t.Fatal(err)
		}
		wide := 0
		for _, job := range jobs {
			if job.Width == 0 {
				continue
			}
			wide++
			if job.Width != 6 || !job.Soak || !reflect.DeepEqual(job.Names, []string{"TestWide"}) {
				t.Fatalf("perTest=%t wide shard = %+v", perTest, job)
			}
		}
		if wide != 1 || len(jobs) != 4 {
			t.Fatalf("perTest=%t: %d wide shards among %d", perTest, wide, len(jobs))
		}
	}
}

func TestPinGroupsKeepActiveTestsTogether(t *testing.T) {
	root := t.TempDir()
	pkg := goPackage{ImportPath: "example/p", Dir: filepath.Join(root, "p"),
		TestGoFiles: []string{"surface_a_test.go", "other_test.go"}}
	fixtureFile(t, root, "scripts/ci/verify-slot-manifest.json", `{
		"schema":"tetra.verify.slot-manifest.v1", "pin_groups":[{
		"package":"./p", "file_pattern":"p/surface_*_test.go"}]}`)
	fixtureFile(t, root, "p/surface_a_test.go", `package p
func TestA() {}
func TestB() {}
`)
	fixtureFile(t, root, "p/other_test.go", "package p\nfunc TestC() {}\n")
	names := []string{"TestA", "TestB", "TestC"}
	groups, err := loadPinGroups(root, pkg, names)
	if err != nil || !reflect.DeepEqual(groups, [][]string{{"TestA", "TestB"}}) {
		t.Fatalf("groups = %v, error = %v", groups, err)
	}
	jobs, err := planShards(pkg, names, map[string]float64{"TestA": 5, "TestB": 4,
		"TestC": 3}, packageConfig{Shards: 3, PinGroups: groups}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range jobs {
		if containsName(job.Names, "TestA") != containsName(job.Names, "TestB") {
			t.Fatalf("pin group split: %+v", jobs)
		}
	}
	if _, err := planShards(pkg, names, nil, packageConfig{PinGroups: groups}, nil, true); err == nil {
		t.Fatal("per-test coverage split a pin group")
	}
	if err := os.WriteFile(filepath.Join(root, "scripts/ci/verify-slot-manifest.json"),
		[]byte(`{"schema":"invalid"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPinGroups(root, pkg, names); err == nil {
		t.Fatal("accepted an invalid manifest")
	}
}

func TestPinGroupsAreBalancedAsWholeGroups(t *testing.T) {
	names := []string{"TestA", "TestB", "TestC", "TestD", "TestE", "TestF"}
	durations := map[string]float64{
		"TestA": 8, "TestB": 7, "TestC": 6, "TestD": 5, "TestE": 4, "TestF": 3,
	}
	group := []string{"TestD", "TestE", "TestF"}
	cfg := packageConfig{Shards: 3, PinGroups: [][]string{group}}
	jobs, err := planShards(goPackage{ImportPath: "example/p"}, names, durations, cfg, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 3 {
		t.Fatalf("got %d shards, want 3", len(jobs))
	}
	var longest float64
	for _, job := range jobs {
		longest = max(longest, job.Seconds)
		if containsName(job.Names, group[0]) {
			for _, name := range group {
				if !containsName(job.Names, name) {
					t.Fatalf("pin group split: %+v", jobs)
				}
			}
		}
	}
	if longest != 13 {
		t.Fatalf("longest shard = %g seconds, want 13: %+v", longest, jobs)
	}
	if err := checkUnion(names, jobs); err != nil {
		t.Fatal(err)
	}
}

func TestPinGroupsRejectInvalidMembershipAndDedicatedShards(t *testing.T) {
	for _, tc := range []struct {
		name   string
		groups [][]string
	}{
		{"duplicate", [][]string{{"TestA"}, {"TestA"}}},
		{"unlisted", [][]string{{"TestGone"}}},
		{"cross soak pool", [][]string{{"TestA", "TestSoak"}}},
		{"wide soak", [][]string{{"TestWide", "TestSoak"}}},
		{"quiet", [][]string{{"TestQuiet", "TestA"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, perTest := range []bool{false, true} {
				cfg := packageConfig{Shards: 2, MemorySoaks: true, PinGroups: tc.groups,
					SoakWide: map[string]int{"TestWide": 2}, QuietTests: []string{"TestQuiet"}}
				names := []string{"TestA", "TestSoak", "TestWide", "TestQuiet"}
				soaks := map[string]bool{"TestSoak": true, "TestWide": true}
				if _, err := planShards(goPackage{}, names, nil, cfg, soaks, perTest); err == nil {
					t.Fatalf("perTest=%t: invalid pin groups were accepted", perTest)
				}
			}
		})
	}
}

func TestPinGroupWithUnknownDurationStaysInCatchAll(t *testing.T) {
	names := []string{"TestKnown", "TestNew", "TestOther"}
	durations := map[string]float64{"TestKnown": 10, "TestOther": 8}
	cfg := packageConfig{Shards: 2, PinGroups: [][]string{{"TestKnown", "TestNew"}}}
	jobs, err := planShards(goPackage{}, names, durations, cfg, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 {
		t.Fatalf("got %d shards, want one known and one catch-all", len(jobs))
	}
	for _, job := range jobs {
		if containsName(job.Names, "TestNew") &&
			(!containsName(job.Names, "TestKnown") || containsName(job.Names, "TestOther")) {
			t.Fatalf("unknown pin group did not stay together: %+v", jobs)
		}
	}
	if err := checkUnion(names, jobs); err != nil {
		t.Fatal(err)
	}
}

func TestCanonicalSurfaceShardAcceptsPinnedTests(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{
		Config: "scripts/ci/test-shards.json", Durations: "scripts/ci/test-durations.json",
		Development: true, TestParallel: 4,
	}
	durations, config, _, err := loadInputs(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	packages, err := listPackages(t.Context(), root, []string{"./compiler/tests/semantics"}, opts)
	if err != nil {
		t.Fatal(err)
	}
	pkg := packages[0]
	names, err := developmentNames(pkg)
	if err != nil {
		t.Fatal(err)
	}
	settings := config.settings(pkg.ImportPath).withStandaloneParallel(opts)
	settings.PinGroups, err = loadPinGroups(root, pkg, names)
	if err != nil {
		t.Fatal(err)
	}
	const headless = "TestSurfaceRuntimeHeadlessTurnRoutesActions"
	if !slices.ContainsFunc(settings.PinGroups, func(names []string) bool {
		return len(names) > 1 && slices.Contains(names, headless)
	}) {
		t.Fatal("headless runtime test is no longer part of the Surface pin group")
	}
	if _, err := planShards(pkg, names, durations.Packages[pkg.ImportPath],
		settings, nil, false); err != nil {
		t.Fatal(err)
	}
}

func TestShardConfigCannotSetSoakTier(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, root, "config.json", `{
		"schema":"tetra.test.go-shard.config.v1",
		"packages":{"example/p":{"env":{"TETRA_MEMORY_SOAK_TIER":"light"}}}}`)
	if _, _, _, err := loadInputs(root, Options{Config: "config.json"}); err == nil {
		t.Fatal("shard config set the verify-owned soak tier")
	}
}

func TestSoakClassificationFollowsHelperCalls(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, root, "helper.go", `package p
func indirect() { helper() }
`)
	fixtureFile(t, root, "soak_test.go", `package p
func helper() { runTieredSoakRSSV19() }
func tableHelper() { runTieredSoakRSSV19() }
func TestIndirect() { indirect() }
func TestTable() { _ = []func(){tableHelper} }
func TestParallel() { anything.Parallel() }
func TestOtherParallel() { anything.Parallel() }
func TestOrdinary() {}
`)
	pkg := goPackage{Dir: root, GoFiles: []string{"helper.go"},
		TestGoFiles: []string{"soak_test.go"}}
	got, err := soakTests(pkg, nil)
	want := map[string]bool{"TestIndirect": true, "TestTable": true}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("soaks = %v, error = %v; want %v", got, err, want)
	}
	got, err = soakTests(pkg, map[string][]string{"TestParallel": nil, "TestOrdinary": nil})
	want["TestParallel"] = true
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("exact soaks = %v, error = %v; want %v", got, err, want)
	}
}

func TestPlanShardsUsesLongestProcessingTime(t *testing.T) {
	jobs, err := planShards(goPackage{}, []string{"TestA", "TestB", "TestC", "TestD"},
		map[string]float64{"TestA": 9, "TestB": 8, "TestC": 3, "TestD": 2},
		packageConfig{Shards: 2}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(jobs[0].Names, []string{"TestA", "TestD"}) ||
		!reflect.DeepEqual(jobs[1].Names, []string{"TestB", "TestC"}) {
		t.Fatalf("unexpected LPT plan: %#v", jobs)
	}
}

func TestShardTestParallelKeepsIsolatedTestCPUWidths(t *testing.T) {
	for _, row := range []struct {
		job  shard
		want int
	}{
		{shard{}, 4},
		{shard{Light: true}, 0},
		{shard{Quiet: true, Mask: []int{3}}, 1},
		{shard{Soak: true, Mask: []int{3, 5}}, 2},
	} {
		if got := shardTestParallel(Options{TestParallel: 4}, row.job); got != row.want {
			t.Errorf("shard %+v: parallel = %d, want %d", row.job, got, row.want)
		}
		if got := shardTestParallel(Options{}, row.job); got != 0 {
			t.Errorf("shard %+v: unset parallel = %d, want 0", row.job, got)
		}
	}
}

func TestCheckUnionRejectsMissingAndDuplicates(t *testing.T) {
	for _, jobs := range [][]shard{
		{{Names: []string{"TestA"}}},
		{{Names: []string{"TestA", "TestB"}}, {Names: []string{"TestA"}}},
		{{Names: []string{"TestA", "TestB", "TestC"}}},
	} {
		if err := checkUnion([]string{"TestA", "TestB"}, jobs); err == nil {
			t.Fatalf("accepted invalid shard union: %#v", jobs)
		}
	}
}

func TestParseCPUList(t *testing.T) {
	got, err := parseCPUList("0-2,4,8-9")
	if err != nil || !reflect.DeepEqual(got, []int{0, 1, 2, 4, 8, 9}) {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, invalid := range []string{"", "1-0", "-1", "1-2-3"} {
		if _, err := parseCPUList(invalid); err == nil {
			t.Errorf("accepted CPU list %q", invalid)
		}
	}
}

func TestQuietTestIsAShardOfItsOwn(t *testing.T) {
	names := []string{"TestA", "TestB", "TestQuiet", "TestS"}
	cfg := packageConfig{Shards: 2, MemorySoaks: true, QuietTests: []string{"TestQuiet", "TestGone"}}
	soaks := map[string]bool{"TestS": true}
	durations := map[string]float64{"TestA": 1, "TestB": 2, "TestQuiet": 90, "TestS": 5}
	pkg := goPackage{ImportPath: "example/p"}
	for _, perTest := range []bool{false, true} {
		jobs, err := planShards(pkg, names, durations, cfg, soaks, perTest)
		if err != nil {
			t.Fatal(err)
		}
		quiet := 0
		for _, job := range jobs {
			if !job.Quiet {
				continue
			}
			quiet++
			if job.Soak || job.Seconds != 90 || !reflect.DeepEqual(job.Names, []string{"TestQuiet"}) {
				t.Fatalf("perTest=%t quiet shard = %+v", perTest, job)
			}
		}
		if quiet != 1 || len(jobs) != 4 {
			t.Fatalf("perTest=%t: %d quiet shards among %d", perTest, quiet, len(jobs))
		}
	}
	cfg.QuietTests = []string{"TestS"}
	if _, err := planShards(pkg, names, durations, cfg, soaks, false); err == nil {
		t.Fatal("accepted a soak as a quiet test")
	}
	cfg.QuietTests, cfg.PinGroups = []string{"TestQuiet"}, [][]string{{"TestA", "TestQuiet"}}
	if _, err := planShards(pkg, names, durations, cfg, soaks, false); err == nil {
		t.Fatal("accepted a pin group that holds a quiet test")
	}
}

func TestDevelopmentGroupsParallelQuietTests(t *testing.T) {
	names := []string{"TestA", "TestB", "TestC", "TestStrict"}
	cfg := packageConfig{QuietTests: names, ParallelQuietTests: names[:3], groupParallelQuiet: true}
	results, err := planShards(goPackage{}, names, map[string]float64{
		"TestA": 3, "TestB": 2, "TestC": 1,
	}, cfg, nil, false)
	if err != nil || len(results) != 3 {
		t.Fatalf("quiet shards: %+v, %v", results, err)
	}
	strict, first, second := results[0], results[1], results[2]
	if !strict.Quiet || !reflect.DeepEqual(strict.Names, []string{"TestStrict"}) ||
		!first.Quiet || !second.Quiet || first.Seconds != second.Seconds ||
		shardTestParallel(Options{TestParallel: 6}, second) != 1 {
		t.Fatalf("unexpected quiet placement: %+v", results)
	}
}

func TestLightSoakTierReplacesSoakLayoutAndTimes(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, root, "config.json", `{"schema":"tetra.test.go-shard.config.v1","packages":{
		"example/p":{"memory_soaks":true,"soak_shards":3,"soak_cpus_per_shard":2,
			"soak_wide_cpus":{"TestWide":8},
			"light_soaks":{"soak_shards":1,"soak_cpus_per_shard":2,"seconds":{"TestWide":4}}}}}`)
	fixtureFile(t, root, "durations.json", `{"schema":"tetra.test.durations.v1",
		"packages":{"example/p":{"TestWide":900,"TestOther":7}}}`)
	opts := Options{Config: "config.json", Durations: "durations.json",
		Env: []string{"TETRA_MEMORY_SOAK_TIER=full"}}
	durations, config, _, err := loadInputs(root, opts)
	historical := config.Packages["example/p"]
	if err != nil || historical.SoakShards != 3 || historical.SoakWide["TestWide"] != 8 ||
		durations.Packages["example/p"]["TestWide"] != 900 {
		t.Fatalf("2M form: %+v %v err=%v", historical, durations.Packages, err)
	}
	for _, env := range [][]string{
		{}, {"TETRA_MEMORY_SOAK_TIER="},
		{"TETRA_MEMORY_SOAK_TIER=full", "TETRA_MEMORY_SOAK_TIER=light"},
	} {
		opts.Env = env
		durations, config, _, err = loadInputs(root, opts)
		light := config.Packages["example/p"]
		seconds := durations.Packages["example/p"]
		if err != nil || light.SoakShards != 1 || light.SoakCPUs != 2 || len(light.SoakWide) != 0 ||
			seconds["TestWide"] != 4 || seconds["TestOther"] != 7 {
			t.Fatalf("light form with %v: %+v %v err=%v", env, light, seconds, err)
		}
	}
	fixtureFile(t, root, "config.json", `{"schema":"tetra.test.go-shard.config.v1","packages":{
		"example/p":{"light_soaks":{"soak_shards":1}}}}`)
	if _, _, _, err := loadInputs(root, opts); err == nil {
		t.Fatal("accepted light_soaks without memory_soaks")
	}
}

func TestShardConfigRefusesBadQuietTestsAndLanes(t *testing.T) {
	for _, body := range []string{
		`"slot_lane_cpus":-1,"packages":{}`,
		`"packages":{"example/p":{"quiet_tests":["TestA/sub"]}}`,
		`"packages":{"example/p":{"memory_soaks":true,"quiet_tests":["TestA"],
			"soak_wide_cpus":{"TestA":2}}}`,
	} {
		root := t.TempDir()
		fixtureFile(t, root, "config.json",
			`{"schema":"tetra.test.go-shard.config.v1",`+body+`}`)
		if _, _, _, err := loadInputs(root, Options{Config: "config.json"}); err == nil {
			t.Fatalf("accepted %s", body)
		}
	}
}
