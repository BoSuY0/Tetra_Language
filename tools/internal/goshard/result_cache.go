package goshard

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
)

const resultCacheVersion = "tetra.test.go-shard.result-cache.v1"
const resultCacheLimit = 32 << 20

type resultCache struct {
	path  string
	lock  *os.File
	input [sha256.Size]byte
	key   func(context.Context) ([sha256.Size]byte, error)
}

type cachedResults struct {
	Packages []packageResult
	Tests    testsFile
}

type resultCacheRecord struct {
	Schema  string
	Input   [sha256.Size]byte
	Digest  [sha256.Size]byte
	Results json.RawMessage
}

func openResultCache(ctx context.Context, root string, opts Options) (*resultCache, error) {
	dir := defaultFile(root, opts.ResultCache)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	lock, err := lockResultCache(dir)
	if err != nil {
		return nil, err
	}
	cache := &resultCache{path: filepath.Join(dir, "result.json"), lock: lock}
	if !opts.CacheResults {
		if err := cache.invalidate(); err != nil {
			lock.Close()
			return nil, err
		}
	}
	cache.key = func(ctx context.Context) ([sha256.Size]byte, error) {
		keyCtx, cancel := context.WithTimeout(ctx, min(opts.Timeout, 30*time.Second))
		defer cancel()
		return resultInputKey(keyCtx, root, opts)
	}
	cache.input, err = cache.key(ctx)
	if err != nil {
		err = errors.Join(err, cache.invalidate())
		lock.Close()
		return nil, err
	}
	return cache, nil
}

func (c *resultCache) restore(packages []goPackage, current *runResults, tests *testsFile) bool {
	info, err := os.Lstat(c.path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 ||
		info.Size() > resultCacheLimit {
		return false
	}
	var record resultCacheRecord
	if err := strictjson.DecodeFile(c.path, &record, strictjson.UnlimitedLimits()); err != nil ||
		record.Schema != resultCacheVersion || record.Input != c.input ||
		sha256.Sum256(record.Results) != record.Digest {
		return false
	}
	var prior cachedResults
	if err := strictjson.Decode(record.Results, &prior, strictjson.UnlimitedLimits()); err != nil ||
		prior.Tests.Schema != testsSchema || len(prior.Packages) != len(packages) ||
		len(prior.Tests.Packages) != len(packages) {
		return false
	}
	slices.SortFunc(prior.Packages, func(a, b packageResult) int {
		return strings.Compare(a.ImportPath, b.ImportPath)
	})
	for i, item := range prior.Packages {
		pkg := packages[i]
		if item.ImportPath != pkg.ImportPath || item.Dir != pkg.Dir || len(item.Failures) != 0 ||
			(item.Outcome != "pass" && item.Outcome != "skip") {
			return false
		}
		names, ok := prior.Tests.Packages[pkg.ImportPath]
		if !ok || item.Outcome == "skip" && (len(names)+len(pkg.TestGoFiles)+len(pkg.XTestGoFiles) > 0) {
			return false
		}
		if slices.ContainsFunc(item.Tests, func(test testResult) bool {
			return test.Outcome != "pass" && test.Outcome != "skip"
		}) {
			return false
		}
	}
	// Cache hits report results only. Do not report old timing or kernel evidence.
	for i := range prior.Packages {
		item := &prior.Packages[i]
		item.Seconds, item.CPUSeconds = 0, 0
		for j := range item.Tests {
			item.Tests[j].Seconds, item.Tests[j].ExactMemorySamples = 0, 0
		}
		fmt.Printf("%s %s (cached)\n", item.Outcome, item.ImportPath)
	}
	current.Cached, current.Packages, *tests = true, prior.Packages, prior.Tests
	return true
}

// Invalidate the last pass before executing anything. A failed or interrupted
// uncached run must not leave an older success available for the same inputs.
func (c *resultCache) invalidate() error {
	err := os.Remove(c.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (c *resultCache) save(ctx context.Context, results runResults, tests testsFile) error {
	input, err := c.key(ctx)
	if err != nil {
		return err
	}
	if input != c.input {
		return fmt.Errorf("inputs changed during the run")
	}
	payload, err := json.Marshal(cachedResults{Packages: results.Packages, Tests: tests})
	if err != nil {
		return err
	}
	record := resultCacheRecord{
		Schema: resultCacheVersion, Input: c.input, Results: payload, Digest: sha256.Sum256(payload),
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if len(data) > resultCacheLimit {
		return fmt.Errorf("result record exceeds %d bytes", resultCacheLimit)
	}
	file, err := os.CreateTemp(filepath.Dir(c.path), ".result-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), c.path)
}

// Read only the files selected by Go and the visible checkout files. The build
// and test scratch directories are outputs, so callers keep them out of Git.
func cacheOutput(ctx context.Context, root string, opts Options, name string,
	args ...string,
) ([]byte, error) {
	cmd := command(ctx, name, args...)
	cmd.Dir, cmd.Env, cmd.Stderr = root, jobEnv(opts), io.Discard
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", name, args[0], err)
	}
	return output, nil
}
