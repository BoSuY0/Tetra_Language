package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testreport"
)

type record struct {
	ID, Compiler, Image string
	Jobs                int
	Cache               bool
	Inventory           []entry
	Paths               []string
	Reports             []json.RawMessage
}

func (r record) selected() ([]entry, error) {
	if slices.Equal(r.Paths, roots) {
		return r.Inventory, nil
	}
	var items []entry
	var paths []string
	for _, e := range r.Inventory {
		if slices.Contains(r.Paths, e.Filename) {
			items = append(items, e)
			if len(paths) == 0 || paths[len(paths)-1] != e.Filename {
				paths = append(paths, e.Filename)
			}
		}
	}
	if len(items) == 0 || !slices.Equal(paths, r.Paths) {
		return nil, errors.New("invalid native receipt selection")
	}
	return items, nil
}

const (
	pass  = 1
	fail  = 2
	flaky = pass | fail
)

type outcomes map[identity]int

func (o outcomes) observe(report testreport.Envelope) {
	for _, row := range report.Results {
		state := fail
		if row.Passed {
			state = pass
		}
		o[identity{row.Filename, *row.Index, row.Name}] |= state
	}
}

func (o outcomes) status() string {
	state := "pass"
	for _, n := range o {
		if n == flaky {
			return "flaky"
		}
		if n == fail {
			state = "fail"
		}
	}
	return state
}

type run struct {
	record
	results outcomes
}

// Group observations by the code actually loaded for this test. Changes
// outside its import closure do not explain a change in its outcome.
type signature struct {
	test     entry
	compiler string
	jobs     int
	cache    bool
}

type observations map[signature]int

func (seen observations) add(r run) []entry {
	var unstable []entry
	for _, e := range r.Inventory {
		n := r.results[e.identity]
		if n == 0 {
			continue
		}
		key := signature{e, r.Compiler, r.Jobs, r.Cache}
		seen[key] |= n
		if seen[key] == flaky {
			unstable = append(unstable, e)
		}
	}
	return unstable
}

func (v engine) history() ([]run, error) {
	files, err := os.ReadDir(v.home)
	if err != nil {
		return nil, err
	}
	var runs []run
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		var r record
		path := filepath.Join(v.home, file.Name())
		if err := strictjson.DecodeFile(path, &r, strictjson.DefaultLimits()); err != nil {
			return nil, err
		}
		if r.ID+".json" != file.Name() || !validDigest(r.Compiler) || !validDigest(r.Image) ||
			r.Jobs < 1 || r.Jobs > 4 || len(r.Reports) < 1 || len(r.Reports) > 20 {
			return nil, fmt.Errorf("invalid receipt %s", path)
		}
		if err := validateEntries(r.Inventory); err != nil {
			return nil, err
		}
		selected, err := r.selected()
		if err != nil {
			return nil, err
		}
		result := outcomes{}
		for _, raw := range r.Reports {
			report, err := checkReport(raw, selected)
			if err != nil {
				return nil, err
			}
			result.observe(report)
		}
		runs = append(runs, run{r, result})
	}
	return runs, nil
}

func (v engine) save(r record) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(v.home, "receipt-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(v.home, r.ID+".json"))
}

func (v engine) execute(root string, incremental bool, repeat int, prior []run) (bool, error) {
	dir, hash, err := v.snapshot(root)
	if err != nil {
		return false, err
	}
	all, err := v.inventory(dir, roots)
	if err != nil {
		return false, err
	}
	paths, want := roots, all
	if incremental && len(prior) > 0 {
		prev := prior[len(prior)-1]
		if prev.Compiler == v.compiler && prev.Jobs == v.jobs && prev.results.status() == "pass" {
			paths, want = affected(prev.Inventory, all)
		}
	}
	if len(want) == 0 {
		fmt.Fprintln(v.out, "skipped: no affected native tests; no pass recorded")
		return false, nil
	}
	id := time.Now().UTC().Format("20060102T150405.000000000Z")
	r := record{ID: id, Compiler: v.compiler, Image: hash, Jobs: v.jobs,
		Cache: v.cache, Inventory: all, Paths: paths}
	result := outcomes{}
	for i := 0; i < repeat; i++ {
		report, raw, err := v.test(dir, paths, want)
		if err != nil {
			return false, err
		}
		result.observe(report)
		r.Reports = append(r.Reports, raw)
	}
	if err := v.verifyImage(dir, hash); err != nil {
		return false, err
	}
	if err := v.save(r); err != nil {
		return false, err
	}
	current := run{r, result}
	seen := observations{}
	for _, previous := range prior {
		seen.add(previous)
	}
	v.describe(current, seen)
	return result.status() == "pass", nil
}

func (v engine) describe(r run, seen observations) {
	fmt.Fprintf(v.out, "%s %s tests=%d/%d repeats=%d image=%.12s\n",
		r.ID, r.results.status(), len(r.results), len(r.Inventory), len(r.Reports), r.Image)
	for _, e := range seen.add(r) {
		fmt.Fprintf(v.out, "flaky: %s:%d %s\n", e.Filename, e.Index, e.Name)
	}
}

// Replay the saved inputs, never the live tree or a command from a receipt.
func (v engine) replay(r run) (outcomes, error) {
	if v.compiler != r.Compiler {
		return nil, errors.New("native compiler digest changed")
	}
	dir := filepath.Join(v.home, r.Image)
	if err := v.verifyImage(dir, r.Image); err != nil {
		return nil, err
	}
	v.jobs, v.cache = r.Jobs, r.Cache
	entries, err := v.inventory(dir, roots)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(entries, r.Inventory) {
		return nil, errors.New("replay inventory changed")
	}
	selected, err := r.selected()
	if err != nil {
		return nil, err
	}
	result := outcomes{}
	for range r.Reports {
		report, _, err := v.test(dir, r.Paths, selected)
		if err != nil {
			return nil, err
		}
		result.observe(report)
	}
	return result, v.verifyImage(dir, r.Image)
}

func (v engine) bisect(runs []run) (bool, error) {
	good, bad := runs[0], runs[len(runs)-1]
	var target identity
	for _, e := range bad.Inventory {
		if bad.results[e.identity] == fail && good.results[e.identity] == pass {
			target = e.identity
			break
		}
	}
	if target.Name == "" {
		return false, errors.New("no common passing then failing case")
	}
	var points []run
	seen := observations{}
	broken := false
	for _, r := range runs {
		state := r.results[target]
		if state == 0 {
			continue
		}
		if r.Compiler != good.Compiler || r.Jobs != good.Jobs || r.Cache != good.Cache {
			return false, errors.New("incompatible compiler or execution settings")
		}
		for _, e := range seen.add(r) {
			if e.identity == target {
				return false, errors.New("inconsistent outcomes for identical test inputs")
			}
		}
		if broken && state == pass {
			return false, errors.New("flaky or non-monotonic history")
		}
		broken = state == fail
		points = append(points, r)
	}
	probe := func(i int) error {
		got, err := v.replay(points[i])
		if err != nil {
			return err
		}
		if got[target] != points[i].results[target] {
			return fmt.Errorf("unstable result at %s", points[i].ID)
		}
		return nil
	}
	lo, hi := 0, len(points)-1
	if err := probe(lo); err != nil {
		return false, err
	}
	if err := probe(hi); err != nil {
		return false, err
	}
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if err := probe(mid); err != nil {
			return false, err
		}
		if points[mid].results[target] == pass {
			lo = mid
		} else {
			hi = mid
		}
	}
	fmt.Fprintf(v.out, "%s:%d %s last-pass=%s first-fail=%s\n",
		target.Filename, target.Index, target.Name, points[lo].ID, points[hi].ID)
	return true, nil
}
