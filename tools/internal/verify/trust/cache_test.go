//go:build linux

package trust

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/evidence"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/maps"
)

type unconfinedGenerator struct{ calls int }

func (g *unconfinedGenerator) Run(_ context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	g.calls++
	for _, name := range outputs {
		if err := os.WriteFile(filepath.Join(job.Dir, name), []byte("derived"), 0o600); err != nil {
			return verifyexec.Outcome{}, err
		}
	}
	return verifyexec.Outcome{}, nil
}

func TestRealGeneratorRefusesUnprovedTrustCache(t *testing.T) {
	root, slot := fakeSlot(t)
	for _, name := range outputs {
		if err := os.WriteFile(filepath.Join(slot, name), []byte("derived"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	generator := &unconfinedGenerator{}
	var reports []Derivation
	d := Deriver{LiveRoot: root, GoBinary: "/bin/true", Executor: generator,
		OnResult: func(r Derivation) { reports = append(reports, r) }}
	for i := 0; i < 2; i++ {
		if err := d.Prepare(context.Background(), slot); err != nil {
			t.Fatal(err)
		}
	}
	if generator.calls != 10 || len(reports) != 2 {
		t.Fatalf("generator calls=%d reports=%d", generator.calls, len(reports))
	}
	for _, report := range reports {
		if report.CacheHit || report.CacheDisabled !=
			"no generator read trace proves a complete input closure" {
			t.Fatalf("unproved real generator cache was used: %+v", report)
		}
	}
}

func TestDerivedTrustCacheUsesBoundInputDigest(t *testing.T) {
	root, slot := fakeSlot(t)
	for _, name := range outputs {
		if err := os.WriteFile(filepath.Join(slot, name), []byte("derived"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	input := filepath.Join(slot, "compiler", "source.go")
	if err := os.WriteFile(input, []byte("source-a"), 0o600); err != nil {
		t.Fatal(err)
	}
	goRoot := filepath.Join(root, ".cache", "toolchain")
	module := filepath.Join(root, ".cache", "module")
	seed := filepath.Join(root, ".cache", "seed")
	goCache := filepath.Join(root, ".cache", "gocache")
	goTmp := filepath.Join(root, ".cache", "gotmp")
	for _, dir := range []string{filepath.Join(goRoot, "bin"), filepath.Join(goRoot, "pkg", "tool"),
		module, filepath.Join(seed, "cache", "download"), goCache, goTmp} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	goBinary := filepath.Join(goRoot, "bin", "go")
	if err := os.WriteFile(goBinary, []byte("fake-go"), 0o700); err != nil {
		t.Fatal(err)
	}
	seedFile := filepath.Join(seed, "cache", "download", "module.mod")
	if err := os.WriteFile(seedFile, []byte("module-a"), 0o600); err != nil {
		t.Fatal(err)
	}
	moduleLock := filepath.Join(module, "embedded.lock")
	if err := os.WriteFile(moduleLock, []byte("input-a"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(goBinary)+":/usr/bin:/bin")
	t.Setenv("GOMODCACHE", module)
	t.Setenv("TETRA_STANDALONE_STATIC_V2_SEED_CACHE", seed)
	t.Setenv("INVOCATION_ID", "first-scope")
	t.Setenv("CODEX_TOOL_CALL_ID", "first-tool-call")
	var calls int
	var reports []Derivation
	d := Deriver{LiveRoot: root, GoBinary: goBinary, GoCache: goCache, GoTmp: goTmp,
		OnResult: func(r Derivation) { reports = append(reports, r) }}
	d.run = func(_ context.Context, dir string, _ []string, _ []string) error {
		calls++
		for _, name := range outputs {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("derived"), 0o600); err != nil {
				return err
			}
		}
		return nil
	}
	prepare := func() {
		t.Helper()
		if err := d.Prepare(context.Background(), slot); err != nil {
			t.Fatal(err)
		}
	}
	prepare()
	output := filepath.Join(slot, outputs[0])
	stamp := time.Unix(20, 0)
	if err := os.Chtimes(output, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	t.Setenv("INVOCATION_ID", "second-scope")
	t.Setenv("CODEX_TOOL_CALL_ID", "second-tool-call")
	prepare()
	if calls != 5 || len(reports) != 2 || !reports[1].CacheHit ||
		reports[0].InputDigest != reports[1].InputDigest {
		t.Fatalf("calls=%d reports=%+v", calls, reports)
	}
	if info, err := os.Stat(output); err != nil || !info.ModTime().Equal(stamp) {
		t.Fatalf("restoring equal output changed its mtime: %v, %v", info, err)
	}
	if err := os.WriteFile(input, []byte("source-b"), 0o600); err != nil {
		t.Fatal(err)
	}
	prepare()
	if calls != 10 || reports[2].CacheHit || reports[2].InputDigest == reports[1].InputDigest {
		t.Fatalf("source edit did not invalidate cache: calls=%d reports=%+v", calls, reports)
	}
	if err := os.WriteFile(seedFile, []byte("module-b"), 0o600); err != nil {
		t.Fatal(err)
	}
	prepare()
	if calls != 15 || reports[3].CacheHit || reports[3].InputDigest == reports[2].InputDigest {
		t.Fatalf("module edit did not invalidate cache: calls=%d reports=%+v", calls, reports)
	}
	if err := os.WriteFile(moduleLock, []byte("input-b"), 0o600); err != nil {
		t.Fatal(err)
	}
	prepare()
	if calls != 20 || reports[4].CacheHit || reports[4].InputDigest == reports[3].InputDigest {
		t.Fatalf("module lockfile did not invalidate cache: calls=%d reports=%+v", calls, reports)
	}
	cacheDir := filepath.Join(root, ".cache", "verify", "trust-derived-v2")
	for _, tc := range []struct {
		name string
		file string
		data string
	}{
		{"metadata", "entry.json", `{"schema":`},
		{"output", "output-00", "forged!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := calls
			key := reports[len(reports)-1].InputDigest
			path := filepath.Join(cacheDir, key, tc.file)
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			prepare()
			report := reports[len(reports)-1]
			if calls != before+5 || report.CacheHit || report.CacheDisabled == "" {
				t.Fatalf("unproved cache did not derive fresh: calls=%d report=%+v", calls, report)
			}
			prepare()
			if !reports[len(reports)-1].CacheHit {
				t.Fatalf("repaired cache did not hit: %+v", reports[len(reports)-1])
			}
		})
	}
}

func TestObservedGeneratorInputsRejectChangedBytesAndNewFiles(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "input")
	newPath := filepath.Join(root, "absent")
	if err := os.WriteFile(input, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	states := []evidence.PathObservation{
		{Path: input, Operation: "open"},
		{Path: newPath, Operation: "lookup", Errno: int(syscall.ENOENT)},
	}
	for i, item := range states {
		snapshot, err := maps.SnapshotObserved(item.Path, item.Operation, item.Errno)
		if err != nil {
			t.Fatal(err)
		}
		states[i].Snapshot = snapshot
	}
	if err := checkObservedInputs(states); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, []byte("change"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkObservedInputs(states); err == nil || !strings.Contains(err.Error(), input) {
		t.Fatalf("changed input was accepted: %v", err)
	}
	if err := os.WriteFile(newPath, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkObservedInputs(states[1:]); err == nil || !strings.Contains(err.Error(), newPath) {
		t.Fatalf("new input was accepted: %v", err)
	}
}

func TestDerivedTrustCacheRetentionIsBounded(t *testing.T) {
	dir := t.TempDir()
	values := make([][]byte, len(outputs))
	for i := range values {
		values[i] = []byte("derived")
	}
	for i := 0; i < maxCacheEntries+3; i++ {
		key := fmt.Sprintf("%064x", i)
		if err := withCacheLock(dir, func() error { return writeCache(dir, key, values) }); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			count++
		}
	}
	if count != maxCacheEntries {
		t.Fatalf("retained %d entries, want %d", count, maxCacheEntries)
	}
}

func TestDerivedTrustCacheDisablesInconsistentDerivation(t *testing.T) {
	dir := t.TempDir()
	key := strings.Repeat("a", 64)
	values := make([][]byte, len(outputs))
	for i := range values {
		values[i] = []byte("first")
	}
	if err := withCacheLock(dir, func() error { return writeCache(dir, key, values) }); err != nil {
		t.Fatal(err)
	}
	values[0] = []byte("different")
	err := withCacheLock(dir, func() error { return writeCache(dir, key, values) })
	if !errors.Is(err, errCacheNondeterministic) {
		t.Fatalf("inconsistent derivation: %v", err)
	}
	_, hit, err := readCache(dir, key)
	if hit || !errors.Is(err, errCacheNondeterministic) {
		t.Fatalf("disabled cache: hit=%t err=%v", hit, err)
	}
}
