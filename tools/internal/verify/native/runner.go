// Package native runs source selections through the native Tetra CLI.
// The frontend owns discovery and dependency resolution. Verify independently
// checks each result against that inventory and retains the exact source inputs.
package native

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testreport"
)

var roots = []string{"examples", "lib", "packages"}

type engine struct {
	binary, home, compiler string
	jobs                   int
	cache                  bool
	out, diag              io.Writer
}

type identity struct {
	Filename string `json:"filename"`
	Index    int    `json:"index"`
	Name     string `json:"name"`
}

type entry struct {
	identity
	Hash string `json:"inputs_sha256"`
}

func validDigest(d string) bool {
	_, err := hex.DecodeString(d)
	return len(d) == 64 && err == nil && strings.ToLower(d) == d
}

func validSource(path string) bool {
	base, _, ok := strings.Cut(path, "/")
	return ok && slices.Contains(roots, base) && filepath.IsLocal(path) &&
		filepath.Clean(path) == path &&
		(strings.HasSuffix(path, ".t4") || strings.HasSuffix(path, ".tetra"))
}

func validateEntries(items []entry) error {
	if len(items) == 0 {
		return errors.New("empty native inventory")
	}
	var prior entry
	names := map[string]bool{}
	for _, e := range items {
		if e.Filename != prior.Filename {
			clear(names)
		}
		if !validSource(e.Filename) || e.Name == "" || names[e.Name] ||
			e.Index < 0 || !validDigest(e.Hash) ||
			e.Filename < prior.Filename || e.Filename == prior.Filename &&
			(e.Index <= prior.Index || e.Hash != prior.Hash) {
			return fmt.Errorf("invalid native inventory row: %+v", e)
		}
		names[e.Name] = true
		prior = e
	}
	return nil
}

type compileError struct{ error }

func (v engine) invoke(dir string, list bool, paths []string) ([]byte, int, error) {
	if len(paths) == 0 {
		return nil, 0, errors.New("missing native selection")
	}
	args := []string{"test", "--target=linux-x64", "--jobs=" + strconv.Itoa(v.jobs),
		"--require-tests", "--report=json"}
	if list {
		args = append(args, "--list")
	} else if v.cache {
		args = append(args, "--test-cache")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, v.binary, append(args, paths...)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "TZ=UTC", "XDG_CACHE_HOME=" + v.home}
	cmd.WaitDelay = time.Second
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	raw, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	code := cmd.ProcessState.ExitCode()
	if list && code == 1 && len(raw) == 0 && diagnostic.Len() > 0 {
		return nil, code, &compileError{fmt.Errorf("native compile: %s", diagnostic.String())}
	}
	if err != nil && (list || code != 1 || len(raw) == 0) {
		return nil, code, fmt.Errorf("native CLI: %w: %s", err, diagnostic.String())
	}
	if diagnostic.Len() > 0 {
		fmt.Fprint(v.diag, diagnostic.String())
	}
	return raw, code, nil
}

func (v engine) inventory(dir string, paths []string) ([]entry, error) {
	raw, _, err := v.invoke(dir, true, paths)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Schema string `json:"schema"`
		Total  int    `json:"total"`
		Tests  []struct {
			Filename string `json:"filename"`
			Index    *int   `json:"index"`
			Name     string `json:"name"`
			Hash     string `json:"inputs_sha256"`
		} `json:"tests"`
	}
	if err := strictjson.Decode(raw, &doc, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	if doc.Schema != "tetra.test.inventory.v1" || doc.Total != len(doc.Tests) {
		return nil, errors.New("unexpected native inventory schema or count")
	}
	var entries []entry
	for _, t := range doc.Tests {
		if t.Index == nil {
			return nil, errors.New("missing test ordinal")
		}
		entries = append(entries, entry{identity{t.Filename, *t.Index, t.Name}, t.Hash})
	}
	return entries, validateEntries(entries)
}

func checkReport(raw []byte, want []entry) (testreport.Envelope, error) {
	var report testreport.Envelope
	if err := strictjson.Decode(raw, &report, strictjson.DefaultLimits()); err != nil {
		return report, err
	}
	if err := report.Validate(true); err != nil {
		return report, err
	}
	if report.Target != "linux-x64" || len(report.Results) != len(want) {
		return report, errors.New("native report disagrees with inventory")
	}
	for i, r := range report.Results {
		id := identity{r.Filename, *r.Index, r.Name}
		if id != want[i].identity || r.Passed != (r.Error == "") || r.Passed != (*r.ExitCode == 0) {
			return report, fmt.Errorf("native result mismatch: %+v, expected %+v", id, want[i].identity)
		}
	}
	return report, nil
}

func (v engine) test(dir string, paths []string, want []entry) (
	testreport.Envelope, []byte, error,
) {
	raw, code, err := v.invoke(dir, false, paths)
	if err != nil {
		return testreport.Envelope{}, nil, err
	}
	report, err := checkReport(raw, want)
	if err == nil && (code == 0) != (report.Failed == 0) {
		err = errors.New("native report disagrees with process status")
	}
	return report, raw, err
}

// A file is the native compilation unit. A deletion, a changed set of
// declarations, or an oversized command line requires a full selection.
func affected(before, now []entry) ([]string, []entry) {
	if len(before) != len(now) {
		return roots, now
	}
	var paths []string
	var selected []entry
	size := 0
	for i, e := range now {
		if before[i].identity != e.identity {
			return roots, now
		}
		if before[i].Hash == e.Hash {
			continue
		}
		if len(paths) == 0 || paths[len(paths)-1] != e.Filename {
			size += len(e.Filename) + 1
			paths = append(paths, e.Filename)
		}
		selected = append(selected, e)
	}
	if len(paths) > 1024 || size > 15000 {
		return roots, now
	}
	return paths, selected
}
