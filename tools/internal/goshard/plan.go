package goshard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
)

func slug(importPath string) string {
	return strings.NewReplacer("/", "_", ".", "_").Replace(importPath)
}

// soakTests follows references to native soak helpers, including helpers stored
// in tables and passed to t.Run. Only exact roster entries can also qualify
// through the original Parallel rule.
func soakTests(pkg goPackage, exact map[string][]string) (map[string]bool, error) {
	soak := map[string]bool{
		"parallelSoakV13": true, "nativeSoakV13": true,
		"runSoakRSSV13": true, "runTieredSoakRSSV19": true,
	}
	parallel := make(map[string]bool)
	calls := make(map[string]map[string]bool)
	files := append(append(append(append([]string{}, pkg.GoFiles...), pkg.CgoFiles...),
		pkg.TestGoFiles...), pkg.XTestGoFiles...)
	for _, name := range files {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(pkg.Dir, name), nil, 0)
		if err != nil {
			return nil, err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Recv != nil {
				continue
			}
			name := fn.Name.Name
			if calls[name] == nil {
				calls[name] = make(map[string]bool)
			}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if ident, ok := node.(*ast.Ident); ok {
					calls[name][ident.Name] = true
				}
				if call, ok := node.(*ast.CallExpr); len(exact) > 0 && ok {
					selector, ok := call.Fun.(*ast.SelectorExpr)
					if ok && selector.Sel.Name == "Parallel" {
						parallel[name] = true
					}
				}
				return true
			})
		}
	}
	includeCallers(soak, calls)
	if len(parallel) > 0 {
		includeCallers(parallel, calls)
		for name := range exact {
			if parallel[name] {
				soak[name] = true
			}
		}
	}
	result := make(map[string]bool)
	for name := range calls {
		if strings.HasPrefix(name, "Test") && soak[name] {
			result[name] = true
		}
	}
	return result, nil
}

func includeCallers(marked map[string]bool, calls map[string]map[string]bool) {
	changed := true
	for changed {
		changed = false
		for caller, edges := range calls {
			if marked[caller] {
				continue
			}
			for callee := range edges {
				if marked[callee] {
					marked[caller], changed = true, true
					break
				}
			}
		}
	}
}

// planShards assigns each listed test exactly once. Unknown durations go in a
// separate catch-all shard, so stale timing data cannot drop tests. A soak test
// named in soak_wide_cpus is a shard of its own, and so is each quiet test.
func planShards(pkg goPackage, names []string, durations map[string]float64,
	cfg packageConfig, soakNames map[string]bool, perTest bool,
) ([]shard, error) {
	if cfg.Shards <= 0 {
		cfg.Shards = 1
	}
	if cfg.RSSMiB <= 0 {
		cfg.RSSMiB = 2048
	}
	if cfg.SoakShards <= 0 {
		cfg.SoakShards = 1
	}
	if cfg.SoakRSSMiB <= 0 {
		cfg.SoakRSSMiB = cfg.RSSMiB
	}
	quiet := make(map[string]bool, len(cfg.QuietTests))
	for _, name := range cfg.QuietTests {
		if cfg.MemorySoaks && soakNames[name] {
			return nil, fmt.Errorf("quiet test %s is a soak; soaks have CPUs of their own", name)
		}
		quiet[name] = true
	}
	groups, err := shardGroups(names, durations, cfg, soakNames, quiet, perTest)
	if err != nil {
		return nil, err
	}
	if perTest && len(names) > 0 {
		jobs := make([]shard, 0, len(names))
		for _, name := range names {
			soak := cfg.MemorySoaks && soakNames[name]
			weight := cfg.RSSMiB
			if soak {
				weight = cfg.SoakRSSMiB
			}
			job := shard{Package: pkg, Names: []string{name},
				Seconds: durations[name], RSSMiB: weight, Soak: soak, Quiet: quiet[name],
				Env: cfg.Env}
			if soak {
				job.Width = cfg.SoakWide[name]
			}
			jobs = append(jobs, job)
		}
		for i := range jobs {
			jobs[i].Index = i
		}
		return jobs, checkUnion(names, jobs)
	}
	var known, unknown, soakKnown, soakUnknown, groupedQuiet []testGroup
	var wide, alone []string
	exact := shard{Package: pkg, Soak: true, RSSMiB: cfg.SoakRSSMiB, Env: cfg.Env}
	for _, group := range groups {
		name := group.names[0]
		soak := cfg.MemorySoaks && soakNames[name]
		var leaves []string
		for _, member := range group.names {
			leaves = append(leaves, cfg.exactMemory[member]...)
		}
		if len(leaves) > 0 {
			if !soak || quiet[name] {
				return nil, fmt.Errorf("exact memory fixture is not in the soak pool: %s", name)
			}
			// Keep the complete parent (and any pinned companions). Ordinary
			// sibling subtests must run too, exactly once with their Go parent.
			exact.Names = append(exact.Names, group.names...)
			exact.ExactMemory = append(exact.ExactMemory, leaves...)
			exact.Seconds += group.seconds
			continue
		}
		switch {
		case quiet[name] && cfg.groupParallelQuiet && containsName(cfg.ParallelQuietTests, name):
			groupedQuiet = append(groupedQuiet, group)
		case quiet[name]:
			alone = append(alone, name)
		case soak && cfg.SoakWide[name] > 0:
			wide = append(wide, name)
		case soak && group.known:
			soakKnown = append(soakKnown, group)
		case soak:
			soakUnknown = append(soakUnknown, group)
		case group.known:
			known = append(known, group)
		default:
			unknown = append(unknown, group)
		}
	}
	var jobs []shard
	if cfg.exactMemory != nil {
		if len(exact.Names) == 0 {
			return nil, fmt.Errorf("no historical Tetra memory case in the selected tests")
		}
		jobs = append(jobs, exact)
	}
	add := func(group []testGroup, count, weight int, soak, split bool) {
		if len(group) == 0 {
			return
		}
		if !split {
			count = 1
		}
		count = min(count, len(group))
		bins := make([]shard, count)
		for i := range bins {
			bins[i] = shard{Package: pkg, RSSMiB: weight, Soak: soak, Env: cfg.Env}
		}
		sort.Slice(group, func(i, j int) bool {
			if group[i].seconds == group[j].seconds {
				return group[i].names[0] < group[j].names[0]
			}
			return group[i].seconds > group[j].seconds
		})
		for _, unit := range group {
			shortest := 0
			for i := 1; i < count; i++ {
				if bins[i].Seconds < bins[shortest].Seconds ||
					(bins[i].Seconds == bins[shortest].Seconds &&
						len(bins[i].Names) < len(bins[shortest].Names)) {
					shortest = i
				}
			}
			bins[shortest].Names = append(bins[shortest].Names, unit.names...)
			bins[shortest].Seconds += unit.seconds
		}
		jobs = append(jobs, bins...)
	}
	// An unconfigured package stays one job, even if its durations are partial.
	if cfg.Shards == 1 && !cfg.MemorySoaks {
		all := append(known, unknown...)
		add(all, 1, cfg.RSSMiB, false, false)
	} else {
		add(known, cfg.Shards, cfg.RSSMiB, false, true)
		add(unknown, 1, cfg.RSSMiB, false, false)
		add(soakKnown, cfg.SoakShards, cfg.SoakRSSMiB, true, true)
		add(soakUnknown, 1, cfg.SoakRSSMiB, true, false)
	}
	for _, name := range wide {
		jobs = append(jobs, shard{Package: pkg, Names: []string{name}, Seconds: durations[name],
			RSSMiB: cfg.SoakRSSMiB, Soak: true, Width: cfg.SoakWide[name], Env: cfg.Env})
	}
	for _, name := range alone {
		jobs = append(jobs, shard{Package: pkg, Names: []string{name}, Seconds: durations[name],
			RSSMiB: cfg.RSSMiB, Quiet: true, Env: cfg.Env})
	}
	groupStart := len(jobs)
	add(groupedQuiet, 2, cfg.RSSMiB, false, true)
	for i := groupStart; i < len(jobs); i++ {
		jobs[i].Quiet = true
	}
	// A package with a TestMain but no listed tests still needs to execute it.
	if len(jobs) == 0 {
		jobs = append(jobs, shard{Package: pkg, RSSMiB: cfg.RSSMiB, Env: cfg.Env})
	}
	for i := range jobs {
		jobs[i].Index = i
	}
	return jobs, checkUnion(names, jobs)
}

// loadPinGroups binds the slot manifest's file groups to the active test files.
func loadPinGroups(root string, pkg goPackage, selected []string) ([][]string, error) {
	path := filepath.Join(root, "scripts/ci/verify-slot-manifest.json")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Schema    string `json:"schema"`
		PinGroups []struct {
			Package     string `json:"package"`
			File        string `json:"file"`
			FilePattern string `json:"file_pattern"`
		} `json:"pin_groups"`
	}
	if err := strictjson.DecodeExtensible(raw, &manifest, strictjson.UnlimitedLimits()); err != nil {
		return nil, err
	}
	if manifest.Schema != "tetra.verify.slot-manifest.v1" {
		return nil, fmt.Errorf("invalid slot manifest schema")
	}
	rel, err := filepath.Rel(root, pkg.Dir)
	if err != nil {
		return nil, err
	}
	available := make(map[string]bool, len(selected))
	for _, name := range selected {
		available[name] = true
	}
	files := append(append([]string{}, pkg.TestGoFiles...), pkg.XTestGoFiles...)
	var groups [][]string
	for _, pin := range manifest.PinGroups {
		if pin.Package != "./"+filepath.ToSlash(rel) {
			continue
		}
		var group []string
		for _, name := range files {
			path := filepath.ToSlash(filepath.Join(rel, name))
			matched := path == pin.File && pin.File != ""
			if pin.FilePattern != "" {
				patternMatch, err := filepath.Match(pin.FilePattern, path)
				if err != nil {
					return nil, err
				}
				matched = matched || patternMatch
			}
			if !matched {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(pkg.Dir, name), nil, 0)
			if err != nil {
				return nil, err
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if ok && fn.Recv == nil && available[fn.Name.Name] {
					group = append(group, fn.Name.Name)
				}
			}
		}
		if len(group) > 0 {
			groups = append(groups, group)
		}
	}
	return groups, nil
}

func checkUnion(names []string, jobs []shard) error {
	want, got := make(map[string]int), make(map[string]int)
	for _, name := range names {
		want[name]++
	}
	for _, job := range jobs {
		for _, name := range job.Names {
			got[name]++
		}
	}
	for name, count := range want {
		if count != 1 || got[name] != 1 {
			return fmt.Errorf("test %s occurs %d times in list and %d in shards", name, count, got[name])
		}
	}
	for name := range got {
		if want[name] != 1 {
			return fmt.Errorf("shards contain unlisted test %s", name)
		}
	}
	return nil
}
