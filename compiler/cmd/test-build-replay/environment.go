package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/entryledger"
)

// replayEnvironment reconstructs the process snapshot, not the replay tool's environment.
func replayEnvironment(
	entry entryledger.Entry, snapshot entryledger.EnvironmentSnapshot,
) ([]string, error) {
	if entry.Build == nil || entry.EnvDigest == "" {
		return nil, fmt.Errorf("original environment digest unavailable")
	}
	if snapshot.Schema != entryledger.EnvironmentSchema {
		return nil, fmt.Errorf("environment snapshot is incomplete or unavailable")
	}
	var values []string
	byName := make(map[string]string)
	for _, item := range snapshot.Values {
		name, value, ok := strings.Cut(item, "=")
		if !ok || !entryledger.EnvironmentAllowed(name) || entryledger.RecorderControl(name) {
			return nil, fmt.Errorf("invalid or disallowed environment snapshot name")
		}
		if _, exists := byName[name]; exists {
			return nil, fmt.Errorf("duplicate environment snapshot name: %s", name)
		}
		byName[name] = value
		values = append(values, item)
	}
	sort.Strings(values)
	raw, err := json.Marshal(values)
	if err != nil || entryledger.Digest(raw) != entry.EnvDigest {
		return nil, fmt.Errorf("environment snapshot aggregate differs")
	}
	seen := make(map[string]bool)
	for _, read := range entry.Build.EnvironmentReads {
		if !entryledger.EnvironmentAllowed(read.Name) || entryledger.RecorderControl(read.Name) {
			return nil, fmt.Errorf("invalid or reserved recorded environment name")
		}
		if seen[read.Name] {
			return nil, fmt.Errorf("duplicate recorded environment name: %s", read.Name)
		}
		seen[read.Name] = true
		value, present := byName[read.Name]
		if entryledger.EnvironmentValueDigest(value, present) != read.Digest {
			return nil, fmt.Errorf("recorded environment value differs: %s", read.Name)
		}
	}
	return values, nil
}
