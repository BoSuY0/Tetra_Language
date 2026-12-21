package native

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

func Run(root string, args []string, out, diag io.Writer) int {
	ok, err := command(root, args, out, diag)
	if err != nil {
		fmt.Fprintln(diag, "verify native:", err)
		return 2
	}
	if !ok {
		return 1
	}
	return 0
}

func command(root string, args []string, out, diag io.Writer) (bool, error) {
	if len(args) == 0 {
		return false, errors.New("expected run, history, repro, bisect, mutate or property")
	}
	action := args[0]
	opts := flag.NewFlagSet("native "+action, flag.ContinueOnError)
	opts.SetOutput(diag)
	v := engine{home: filepath.Join(root, ".cache", "verify", "native"), out: out, diag: diag, jobs: 1}
	var incremental bool
	var repeat, limit, count, bound int
	var seed int64
	var file string
	required := 0
	if action != "history" {
		opts.StringVar(&v.binary, "compiler", filepath.Join(root, "tetra"), "local native compiler")
	}
	if action == "run" || action == "mutate" || action == "property" {
		opts.IntVar(&v.jobs, "jobs", 1, "native worker limit (1..4)")
	}
	switch action {
	case "run":
		opts.BoolVar(&incremental, "affected", false, "only changed input closures")
		opts.BoolVar(&v.cache, "cache", false, "reuse compiled programs")
		opts.IntVar(&repeat, "repeat", 1, "attempts (1..20)")
	case "repro":
		required = 1
	case "bisect":
		required = 2
	case "history":
	case "mutate":
		opts.StringVar(&file, "file", "", "source under examples, lib or packages")
		opts.IntVar(&limit, "limit", 10, "mutation budget (1..100)")
	case "property":
		opts.StringVar(&file, "file", "", "standalone source defining invariant(value: Int) -> Bool")
		opts.IntVar(&count, "cases", 32, "input count (1..256)")
		opts.IntVar(&bound, "bound", 1000, "absolute integer bound (1..1000000000)")
		opts.Int64Var(&seed, "seed", 1, "random seed")
	default:
		return false, fmt.Errorf("unknown action %q", action)
	}
	if err := opts.Parse(args[1:]); err != nil {
		return false, err
	}
	if opts.NArg() != required || v.jobs < 1 || v.jobs > 4 ||
		action == "run" && (repeat < 1 || repeat > 20 || incremental && repeat > 1) ||
		action == "mutate" && (!validSource(file) || limit < 1 || limit > 100) ||
		action == "property" && (!filepath.IsLocal(file) || count < 1 || count > 256 ||
			bound < 1 || bound > 1e9) {
		opts.PrintDefaults()
		return false, errors.New("invalid arguments or limits")
	}
	if action != "history" {
		binary, err := filepath.Abs(v.binary)
		if err != nil {
			return false, err
		}
		v.binary = binary
		v.compiler, err = binaryDigest(binary)
		if err != nil {
			return false, err
		}
	}
	if err := os.MkdirAll(v.home, 0700); err != nil {
		return false, err
	}
	lock, err := os.Open(v.home)
	if err != nil {
		return false, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return false, fmt.Errorf("native verification busy: %w", err)
	}
	if action == "mutate" || action == "property" {
		files, err := readSources(root)
		if err != nil {
			return false, err
		}
		dir, err := os.MkdirTemp(v.home, "experiment-")
		if err != nil {
			return false, err
		}
		defer os.RemoveAll(dir)
		if err = files.write(dir); err != nil {
			return false, err
		}
		if action == "mutate" {
			return v.mutate(dir, file, files[file], limit)
		}
		source, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			return false, err
		}
		return v.property(dir, source, seed, count, bound)
	}
	history, err := v.history()
	if err != nil {
		return false, err
	}
	if action == "run" {
		return v.execute(root, incremental, repeat, history)
	}
	if action == "history" {
		seen := observations{}
		for _, r := range history {
			v.describe(r, seen)
		}
		return true, nil
	}
	locate := func(id string) int {
		return slices.IndexFunc(history, func(r run) bool { return r.ID == id })
	}
	a := locate(opts.Arg(0))
	if a < 0 {
		return false, errors.New("unknown native run")
	}
	if action == "bisect" {
		b := locate(opts.Arg(1))
		if b <= a {
			return false, errors.New("expected GOOD BAD in chronological order")
		}
		return v.bisect(history[a : b+1])
	}
	r := history[a]
	result, err := v.replay(r)
	if err != nil {
		return false, err
	}
	same := maps.Equal(r.results, result)
	fmt.Fprintf(out, "%s replay=%s same_outcomes=%t\n", r.ID, result.status(), same)
	return same && result.status() == "pass", nil
}
