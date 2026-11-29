package goshard

import (
	"fmt"
	"sort"
)

type testGroup struct {
	names   []string
	seconds float64
	known   bool
}

// shardGroups keeps pinned tests indivisible before balancing the shards.
// Moving them together after balancing can overload their destination shard.
func shardGroups(names []string, durations map[string]float64, cfg packageConfig,
	soaks, quiet map[string]bool, perTest bool,
) ([]testGroup, error) {
	available := make(map[string]bool, len(names))
	for _, name := range names {
		if available[name] {
			return nil, fmt.Errorf("duplicate listed test %s", name)
		}
		available[name] = true
	}
	seen := make(map[string]bool)
	var result []testGroup
	add := func(members []string) error {
		if len(members) == 0 {
			return nil
		}
		if perTest && len(members) > 1 {
			return fmt.Errorf("per-test coverage cannot split pin group %v", members)
		}
		group := testGroup{names: append([]string{}, members...), known: true}
		soak := cfg.MemorySoaks && soaks[members[0]]
		for _, name := range members {
			if !available[name] || seen[name] {
				return fmt.Errorf("pinned test is unlisted or duplicated: %s", name)
			}
			if soak != (cfg.MemorySoaks && soaks[name]) {
				return fmt.Errorf("pin group crosses the soak pool: %s", name)
			}
			if len(members) > 1 && (quiet[name] || soak && cfg.SoakWide[name] > 0) {
				return fmt.Errorf("pin group holds a dedicated quiet or wide soak test: %s", name)
			}
			seen[name] = true
			seconds, known := durations[name]
			group.seconds += seconds
			group.known = group.known && known
		}
		sort.Strings(group.names)
		result = append(result, group)
		return nil
	}
	for _, members := range cfg.PinGroups {
		if err := add(members); err != nil {
			return nil, err
		}
	}
	for _, name := range names {
		if !seen[name] {
			if err := add([]string{name}); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}
