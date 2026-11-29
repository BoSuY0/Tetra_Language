package goshard

import (
	"fmt"
	"path/filepath"
	"strings"

	"tetra_language/tools/internal/verify/liveonly"
)

const sealedExactLiveCount = 2

type sealedLiveTest struct {
	id, name string
}

// RunSealedExact routes the manifest's live-only tests outside a sealed exact
// shard run. The caller must authenticate the sealed executor and reconcile
// the required_live dispositions against fresh live results.
func RunSealedExact(opts Options, liveIDs []string) error {
	return runSealedExact(opts, liveIDs, "/sys/devices/system/cpu")
}

func runSealedExact(opts Options, liveIDs []string, sysfs string) error {
	if opts.ExactMemorySlots <= 0 || opts.Executor == nil || opts.Class != "cold" {
		return fmt.Errorf("sealed exact runs require exact slots and a supplied cold executor")
	}
	if opts.Select != "" || len(opts.Omit) != 0 {
		return fmt.Errorf("sealed exact runs do not permit selection or proof omissions")
	}
	if opts.ExactMemoryMask != "" || opts.ExactReadyFirst || opts.BatchBuildOnly {
		return fmt.Errorf("sealed exact runs do not permit standalone scheduling overrides")
	}
	if len(liveIDs) != sealedExactLiveCount {
		return fmt.Errorf("sealed exact runs require exactly %d live-only IDs", sealedExactLiveCount)
	}
	if opts.SealedPlacement == nil || !opts.PipelineExact {
		return fmt.Errorf("sealed exact runs require an explicit placement plan and the exact pipeline")
	}
	if opts.BeforeSealedQuiet == nil {
		return fmt.Errorf("sealed exact runs require the outer pre-quiet callback")
	}
	plan, err := bindSealedPlacement(*opts.SealedPlacement, opts.ExactMemorySlots, sysfs)
	if err != nil {
		return err
	}
	opts.SealedPlacement = &plan
	return run(opts, liveIDs)
}

func sealedLiveTests(root string, ids []string) (map[string][]sealedLiveTest, error) {
	entries, err := liveonly.Load(filepath.Join(root, "scripts", "ci", "test-tiers.json"))
	if err != nil {
		return nil, fmt.Errorf("read sealed live-only inventory: %w", err)
	}
	if len(entries) != sealedExactLiveCount || len(ids) != len(entries) {
		return nil, fmt.Errorf("sealed exact runs require the two manifest live-only IDs")
	}
	allowed := make(map[string]liveonly.Entry, len(entries))
	const memoryDir = "./compiler/tests/memory"
	for _, entry := range entries {
		id := entry.Package + "/" + entry.Test
		if entry.Package == memoryDir || strings.HasPrefix(entry.Package, memoryDir+"/") {
			return nil, fmt.Errorf("memory tests cannot be routed to the live leg: %s", id)
		}
		allowed[id] = entry
	}
	byDir := make(map[string][]sealedLiveTest)
	for _, id := range ids {
		entry, ok := allowed[id]
		if !ok {
			return nil, fmt.Errorf("unknown or duplicate sealed live-only ID %q", id)
		}
		delete(allowed, id)
		dir := filepath.Join(root, entry.Package)
		byDir[dir] = append(byDir[dir], sealedLiveTest{id: id, name: entry.Test})
	}
	return byDir, nil
}

func checkSealedLivePackages(expected map[string][]sealedLiveTest, packages []goPackage) error {
	if len(expected) == 0 {
		return nil
	}
	found := make(map[string]bool, len(expected))
	for _, pkg := range packages {
		dir := filepath.Clean(pkg.Dir)
		if entries := expected[dir]; len(entries) > 0 {
			if found[dir] || pkg.ImportPath == tetraMemoryPackage {
				return fmt.Errorf("invalid package for sealed live-only ID %s", entries[0].id)
			}
			found[dir] = true
		}
	}
	for dir, entries := range expected {
		if !found[dir] {
			return fmt.Errorf("no discovered package for sealed live-only ID %s", entries[0].id)
		}
	}
	return nil
}

func bindSealedLiveNames(listed []string, entries []sealedLiveTest) ([]string, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	counts := make(map[string]int, len(listed))
	for _, name := range listed {
		counts[name]++
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if n := counts[entry.name]; n != 1 {
			return nil, fmt.Errorf("sealed live-only ID %s must appear once in the binary; found %d",
				entry.id, n)
		}
		names = append(names, entry.name)
	}
	return names, nil
}
