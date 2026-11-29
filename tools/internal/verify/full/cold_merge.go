package full

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
)

// coldReplacesMerge requires the same command with only the timeout changed.
func coldReplacesMerge(inventory tierInventory) bool {
	var merge, cold inventoryLeg
	mergeIndex, coldIndex := -1, -1
	for index, leg := range inventory.Legs {
		switch leg.ID {
		case "merge.go":
			merge = leg
			mergeIndex = index
		case "cold.unsharded":
			cold = leg
			coldIndex = index
		}
	}
	if merge.Kind != "go" || merge.Class != "merge" || cold.Kind != "go" ||
		cold.Class != "cold" || mergeIndex < 0 || coldIndex <= mergeIndex ||
		len(merge.Cases) != 0 || len(cold.Cases) != 0 {
		return false
	}
	mergeCommand := strings.Join(strings.Fields(strings.Join(merge.CommandLines, " ")), " ")
	coldCommand := strings.Join(strings.Fields(strings.Join(cold.CommandLines, " ")), " ")
	return strings.Count(mergeCommand, "-timeout=45m") == 1 &&
		strings.Count(coldCommand, "-timeout=120m") == 1 &&
		strings.Replace(coldCommand, "-timeout=120m", "-timeout=45m", 1) == mergeCommand
}

// checkMergeTimeout requires a timed terminal event for every started package.
func checkMergeTimeout(source io.Reader) error {
	_, err := mergePackageDurations(source)
	return err
}

func mergePackageDurations(source io.Reader) (map[string]float64, error) {
	type packageState struct {
		started, noFiles bool
		terminal         string
		elapsed          *float64
	}
	packages := map[string]*packageState{}
	scanner := bufio.NewScanner(source)
	scanner.Buffer(make([]byte, 4096), 16<<20)
	for scanner.Scan() {
		var event struct {
			Action, Package, Test, Output string
			Elapsed                       *float64
		}
		if err := strictjson.DecodeExtensible(scanner.Bytes(), &event,
			strictjson.UnlimitedLimits()); err != nil {
			return nil, fmt.Errorf("invalid Go event: %w", err)
		}
		if event.Package == "" || event.Test != "" {
			continue
		}
		state := packages[event.Package]
		if state == nil {
			state = &packageState{}
			packages[event.Package] = state
		}
		switch event.Action {
		case "start":
			state.started = true
		case "output":
			state.noFiles = state.noFiles || strings.Contains(event.Output, "[no test files]")
		case "pass", "fail", "skip":
			if state.terminal != "" {
				return nil, fmt.Errorf("package %s has duplicate terminal events", event.Package)
			}
			state.terminal, state.elapsed = event.Action, event.Elapsed
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(packages) == 0 {
		return nil, fmt.Errorf("no packages recorded")
	}
	names := make([]string, 0, len(packages))
	for name := range packages {
		names = append(names, name)
	}
	sort.Strings(names)
	durations := map[string]float64{}
	for _, name := range names {
		state := packages[name]
		if !state.started || state.terminal == "" {
			return nil, fmt.Errorf("package %s did not finish", name)
		}
		if state.terminal == "skip" && state.noFiles {
			continue
		}
		if state.elapsed == nil || *state.elapsed < 0 {
			return nil, fmt.Errorf("package %s has no valid duration", name)
		}
		if *state.elapsed >= 45*60 {
			return nil, fmt.Errorf("package %s exceeded 45 minutes: %.3f seconds", name, *state.elapsed)
		}
		durations[name] = *state.elapsed
	}
	return durations, nil
}
