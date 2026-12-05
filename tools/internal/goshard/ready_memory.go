package goshard

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
)

//go:embed ready_memory.json
var archivedReadyMemory []byte

const readyMemoryEnv = "TETRA_MEMORY_EXACT_READY"
const readyMemoryAdmitted = ": exact ready-first body admitted"
const readyMemoryFixtureSHA = "79b2276575fb02584ce6d3abe24098c40f3347216394a58cdd917705dd5aed92"

type readyLeafEvidence struct {
	millis  int
	samples uint64
}

func bindReadyMemory(job shard, env []string) (map[string]readyLeafEvidence, error) {
	if goEnv, _ := lookupEnv(env, "GOENV"); goEnv != "off" {
		return nil, fmt.Errorf("--exact-ready-first requires GOENV=off for source-bound builds")
	}
	goFlags, _ := lookupEnv(env, "GOFLAGS")
	for _, flag := range strings.Fields(goFlags) {
		arg, parallel := strings.CutPrefix(flag, "-p=")
		n, err := strconv.Atoi(arg)
		if flag != "-buildvcs=false" && (!parallel || err != nil || n < 1) {
			return nil, fmt.Errorf("--exact-ready-first does not accept GOFLAGS flag %q", flag)
		}
	}
	if err := checkReadyMemorySources(job.Package.Dir, readyMemoryFixtureSHA,
		"parallel_slots_v13_test.go", "exact_ready_v20_test.go"); err != nil {
		return nil, err
	}
	return readyMemoryLeaves(job)
}

func checkReadyMemorySources(dir, expected string, exceptions ...string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	hash := sha256.New()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || slices.Contains(exceptions, name) {
			continue
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("--exact-ready-first requires regular source %s", name)
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		digest := sha256.Sum256(raw)
		_, _ = hash.Write([]byte(name + "\x00"))
		_, _ = hash.Write(digest[:])
	}
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return fmt.Errorf("--exact-ready-first sources differ from the audited shape: %s", dir)
	}
	return nil
}

func readyMemoryLeaves(job shard) (map[string]readyLeafEvidence, error) {
	var groups map[string]map[string][2]uint64
	if err := strictjson.Decode(archivedReadyMemory, &groups, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	var roots, exact []string
	leaves := make(map[string]readyLeafEvidence)
	var totalSamples uint64
	for parent, group := range groups {
		if parent != "" {
			roots = append(roots, parent)
		}
		for child, evidence := range group {
			name := child
			if parent == "" {
				roots = append(roots, child)
			} else {
				name = parent + "/" + child
			}
			ms, samples := evidence[0], evidence[1]
			if ms > math.MaxInt || (samples == 0) != (ms == 0) {
				return nil, fmt.Errorf("invalid archived ready-first evidence for %s", name)
			}
			leaves[name] = readyLeafEvidence{millis: int(ms), samples: samples}
			totalSamples += samples
			if samples > 0 {
				exact = append(exact, name)
			}
		}
	}
	if len(roots) != 14 || len(leaves) != 93 || len(exact) != 36 || totalSamples != 240001304 ||
		!slices.Equal(slices.Sorted(slices.Values(roots)), slices.Sorted(slices.Values(job.Names))) ||
		!slices.Equal(slices.Sorted(slices.Values(exact)),
			slices.Sorted(slices.Values(job.ExactMemory))) {
		return nil, fmt.Errorf("--exact-ready-first requires the complete archived exact shard")
	}
	return leaves, nil
}
