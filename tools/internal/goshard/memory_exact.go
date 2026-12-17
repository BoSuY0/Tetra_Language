package goshard

import (
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

const tetraMemoryPackage = "tetra_language/compiler/tests/memory"
const exactAutoSlots = 8
const exactMaxCPU = 1023

func configureExactMemory(root string, opts Options, cfg *configFile) error {
	if opts.ExactReadyFirst && (!opts.PipelineExact || opts.ExactMemorySlots == 0) {
		return fmt.Errorf("--exact-ready-first requires --pipeline-exact and --exact-memory-slots")
	}
	if opts.BatchBuildOnly && (!opts.PipelineExact || opts.ExactMemorySlots == 0) {
		return fmt.Errorf("--batch-build-only requires --pipeline-exact and --exact-memory-slots")
	}
	if opts.ExactMemoryMask != "" && (!opts.PipelineExact || opts.ExactMemorySlots == 0) {
		return fmt.Errorf("--exact-memory-cpus requires --pipeline-exact and --exact-memory-slots")
	}
	if opts.ExactMemorySlots == 0 {
		if opts.PipelineExact {
			return fmt.Errorf("--pipeline-exact requires --exact-memory-slots")
		}
		return nil
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return fmt.Errorf("exact Tetra memory tests require Linux amd64")
	}
	limit := min(exactAutoSlots, max(1, runtime.NumCPU()/4))
	cfg.exactCores = opts.exactCores
	if opts.SealedPlacement != nil {
		limit = exactAutoSlots
	} else if opts.ExactMemoryMask != "" {
		cpus, err := parseCPUListLimited(opts.ExactMemoryMask, exactMaxCPU)
		if err != nil {
			return fmt.Errorf("--exact-memory-cpus: %w", err)
		}
		if len(cpus) != opts.ExactMemorySlots {
			return fmt.Errorf("--exact-memory-cpus must supply one CPU per --exact-memory-slots")
		}
		cfg.exactCPUSet, limit = cpus, len(cpus)
	}
	if raw, _ := lookupEnv(jobEnv(opts), "TETRA_MEMORY_SOAK_SLOTS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return fmt.Errorf("invalid TETRA_MEMORY_SOAK_SLOTS %q", raw)
		}
		limit = min(limit, n)
	}
	if opts.ExactMemorySlots < 1 || opts.ExactMemorySlots > limit {
		return fmt.Errorf("--exact-memory-slots must be between 1 and %d on this host", limit)
	}
	if tier, _ := lookupEnv(jobEnv(opts), "TETRA_MEMORY_SOAK_TIER"); tier != "full" {
		return fmt.Errorf("exact memory tests require TETRA_MEMORY_SOAK_TIER=full; got %q", tier)
	}
	if len(opts.Omit) != 0 || opts.PerTestCover || opts.MaxHeavy > 4 || opts.LightRSSMiB != 0 {
		return fmt.Errorf(
			"exact memory tests require fresh cases, shared fixture groups and at most four compiler jobs",
		)
	}
	settings := cfg.Packages[tetraMemoryPackage]
	if pin, _ := lookupEnv(jobEnv(opts), "TETRA_MEMORY_SOAK_PIN"); pin == "0" ||
		settings.Env["TETRA_MEMORY_SOAK_PIN"] == "0" {
		return fmt.Errorf("exact memory slots require native CPU pinning")
	}
	if !settings.MemorySoaks {
		return fmt.Errorf("exact memory tests require the Tetra memory shard configuration")
	}
	if len(cfg.exactCPUSet) > exactAutoSlots {
		factor := (len(cfg.exactCPUSet) + exactAutoSlots - 1) / exactAutoSlots
		rss := settings.SoakRSSMiB
		if rss <= 0 {
			rss = cfg.settings(tetraMemoryPackage).RSSMiB
		}
		if rss <= 0 {
			rss = 2048
		}
		if uint64(rss) > (^uint64(0)>>20)/uint64(factor) {
			return fmt.Errorf("exact memory RSS reservation is too large for %d slots", len(cfg.exactCPUSet))
		}
		settings.SoakRSSMiB = rss * factor
	}
	path := filepath.Join(root, "scripts", "ci", "test-tiers.json")
	cases, err := readExactMemoryCases(path, opts.exactCapture)
	if err != nil {
		return err
	}
	// Normal and historical soak groups take turns on the same CPU mask.
	// Regular test processes can run elsewhere. Quiet tests still run last.
	settings.SoakCPUs, settings.SoakShards, settings.SoakWide = opts.ExactMemorySlots, 1, nil
	settings.exactMemory = cases
	cfg.Packages[tetraMemoryPackage] = settings
	return nil
}

func readExactMemoryCases(path string, capture *exactMemoryCapture) (map[string][]string, error) {
	var inv struct {
		Schema string `json:"schema"`
		State  string `json:"state"`
		Legs   []struct {
			ID    string   `json:"id"`
			Cases []string `json:"cases"`
		} `json:"legs"`
	}
	if err := readShardInput(path, &inv, capture, "historical_inventory"); err != nil {
		return nil, err
	}
	if inv.Schema != "tetra.verify.test-tiers.v1" || inv.State != "complete" {
		return nil, fmt.Errorf("%s: expected a complete test tier inventory, got %q / %q",
			path, inv.Schema, inv.State)
	}
	const prefix = "./compiler/tests/memory/"
	byParent := make(map[string][]string)
	seen := make(map[string]bool)
	found := false
	for _, leg := range inv.Legs {
		if leg.ID != "cold.sharded-historical-soaks" {
			continue
		}
		if found {
			return nil, fmt.Errorf("%s: duplicate historical memory inventory", path)
		}
		found = true
		for _, entry := range leg.Cases {
			name, ok := strings.CutPrefix(entry, prefix)
			parent, _, _ := strings.Cut(name, "/")
			if !ok || !strings.HasPrefix(parent, "Test") || !listedName.MatchString(name) ||
				strings.Contains(name, "//") || strings.HasSuffix(name, "/") || seen[name] {
				return nil, fmt.Errorf("%s: invalid or duplicate exact memory case %q", path, entry)
			}
			seen[name] = true
			byParent[parent] = append(byParent[parent], name)
		}
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("%s: empty historical memory inventory", path)
	}
	return byParent, nil
}

const historicalMemoryMarker = ": soak tier=historical rounds=2000000 observer=exact"

var exactMemoryReading = regexp.MustCompile(`:\s+exact native smaps Rss=[1-9][0-9]* Pss=[0-9]+ ` +
	`AnonHugePages=[0-9]+ KiB \(([1-9][0-9]*) samples\)$`)

type exactMemoryProof struct {
	markers, readings int
	samples           uint64
}

func observeExactMemory(proofs map[string]*exactMemoryProof, name, line string) error {
	proof := proofs[name]
	if strings.HasSuffix(line, historicalMemoryMarker) {
		if proof == nil {
			return fmt.Errorf("historical memory case was not planned: %s", name)
		}
		proof.markers++
	}
	if proof != nil && strings.Contains(line, "exact native smaps Rss=") {
		fields := exactMemoryReading.FindStringSubmatch(line)
		if fields == nil {
			return fmt.Errorf("malformed exact memory reading: %s", name)
		}
		samples, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid exact memory sample count for %s: %w", name, err)
		}
		proof.readings++
		proof.samples = samples
	}
	return nil
}

func (p exactMemoryProof) passed(outcome string) bool {
	return outcome == "pass" && p.markers == 1 && p.readings == 1 && p.samples > 0
}
