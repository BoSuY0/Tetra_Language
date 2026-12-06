package compiler

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"

	"tetra_language/compiler/internal/ir"
)

// pruneReleaseExecutableFunctions preserves source order for deterministic output.
func pruneReleaseExecutableFunctions(program *ir.IRProgram) {
	reachable := releaseReachableFunctionNames(program)
	if program == nil || len(program.Funcs) == 0 {
		return
	}
	kept := filterReleaseReachableFunctions(program.Funcs, reachable)
	mainIndex := -1
	for i := range kept {
		if kept[i].Name == program.MainName {
			mainIndex = i
			break
		}
	}
	program.Funcs = kept
	if mainIndex >= 0 {
		program.MainIndex = mainIndex
	}
}

func releaseExecutableFunctionNames(
	program *ir.IRProgram, checked *CheckedProgram, opt BuildOptions,
) (map[string]bool, error) {
	if !opt.ReleaseOptimize || opt.Emit != EmitExe {
		return nil, nil
	}
	// Spawn lowers to a numbered entry. An ordinary IR call does not reference
	// that function, but the native actor dispatch table still references it.
	_, entries, _, err := collectActorEntries(checked)
	if err != nil {
		return nil, err
	}
	return releaseReachableFunctionNames(program, entries...), nil
}

// A pruned object's symbols depend on the whole executable, not just its module's IR.
func releaseReachabilityCacheTag(buildTag string, reachable map[string]bool) string {
	if reachable == nil {
		return buildTag
	}
	names := make([]string, 0, len(reachable))
	for name := range reachable {
		names = append(names, name)
	}
	slices.Sort(names)
	digest := sha256.New()
	for _, name := range names {
		_, _ = digest.Write([]byte(name))
		_, _ = digest.Write([]byte{0})
	}
	return buildTag + "+reachability=" + hex.EncodeToString(digest.Sum(nil))
}

func releaseReachableFunctionNames(
	program *ir.IRProgram, runtimeEntries ...string,
) map[string]bool {
	reachableNames := map[string]bool{}
	if program == nil || len(program.Funcs) == 0 {
		return reachableNames
	}
	byName := make(map[string]int, len(program.Funcs))
	for i := range program.Funcs {
		byName[program.Funcs[i].Name] = i
	}
	reachable := make([]bool, len(program.Funcs))
	queue := make([]int, 0, len(program.Funcs))
	mark := func(index int) {
		if index < 0 || index >= len(program.Funcs) || reachable[index] {
			return
		}
		reachable[index] = true
		reachableNames[program.Funcs[index].Name] = true
		queue = append(queue, index)
	}
	if index, ok := byName[program.MainName]; ok {
		mark(index)
	} else {
		mark(program.MainIndex)
	}
	for _, name := range runtimeEntries {
		if index, ok := byName[name]; ok {
			mark(index)
		}
	}
	for i := range program.Funcs {
		if program.Funcs[i].ExportName != "" {
			mark(i)
		}
	}
	for len(queue) > 0 {
		index := queue[0]
		queue = queue[1:]
		for _, instruction := range program.Funcs[index].Instrs {
			name := ""
			switch instruction.Kind {
			case ir.IRCall, ir.IRSymAddr:
				name = instruction.Name
			case ir.IRStrLit:
				name = string(instruction.Str)
			}
			if target, ok := byName[name]; ok {
				mark(target)
			}
		}
	}
	return reachableNames
}

func filterReleaseReachableFunctions(funcs []ir.IRFunc, reachable map[string]bool) []ir.IRFunc {
	if len(reachable) == 0 {
		return funcs
	}
	kept := make([]ir.IRFunc, 0, len(funcs))
	for i := range funcs {
		if reachable[funcs[i].Name] {
			kept = append(kept, funcs[i])
		}
	}
	return kept
}
