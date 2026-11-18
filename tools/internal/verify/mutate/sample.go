package mutate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type sampledMutant struct {
	mutant Mutant
	rank   [32]byte
}

func sampleLess(a, b sampledMutant) bool {
	if cmp := bytes.Compare(a.rank[:], b.rank[:]); cmp != 0 {
		return cmp < 0
	}
	if a.mutant.Path != b.mutant.Path {
		return a.mutant.Path < b.mutant.Path
	}
	return a.mutant.Line < b.mutant.Line
}

// Sample returns a reproducible sample from the sealed image, independent of
// filesystem enumeration order. Scratch, tests and generated Go are excluded.
func Sample(ctx context.Context, root, seed string, limit int) ([]Mutant, bool, error) {
	return sample(ctx, root, seed, "", limit)
}

func sample(ctx context.Context, root, seed, onlyDir string, limit int) ([]Mutant, bool, error) {
	if seed == "" || limit < 1 {
		return nil, false, fmt.Errorf("sample requires an image seed and positive limit")
	}
	if onlyDir != "" && !safeRelative(onlyDir) {
		return nil, false, fmt.Errorf("invalid sample package directory")
	}
	start := root
	if onlyDir != "" {
		start = filepath.Join(root, onlyDir)
	}
	var ranked []sampledMutant
	total := 0
	err := filepath.WalkDir(start, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if onlyDir != "" && rel != onlyDir {
				return filepath.SkipDir
			}
			if rel == ".git" || rel == ".cache" || rel == ".tetra_cache" {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !strings.HasSuffix(rel, ".go") ||
			strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), rel, data, parser.ParseComments)
		if err != nil || ast.IsGenerated(parsed) {
			return nil
		}
		lines := make([]int, bytes.Count(data, []byte{'\n'})+1)
		for i := range lines {
			lines[i] = i + 1
		}
		mutants, _, err := Candidates(root, []Change{{Path: rel, Lines: lines}},
			int(^uint(0)>>1))
		if err != nil {
			return err
		}
		variants := make(map[int]sampledMutant)
		for _, mutant := range mutants {
			key := fmt.Sprintf("%s\x00%s\x00%d\x00%d\x00%s\x00%s",
				seed, mutant.Path, mutant.start, mutant.end, mutant.Kind, mutant.After)
			value := sampledMutant{mutant: mutant, rank: sha256.Sum256([]byte(key))}
			if previous, found := variants[mutant.Line]; !found || sampleLess(value, previous) {
				variants[mutant.Line] = value
			}
		}
		for line, value := range variants {
			total++
			key := fmt.Sprintf("%s\x00%s\x00%d", seed, rel, line)
			value.rank = sha256.Sum256([]byte(key))
			ranked = append(ranked, value)
		}
		// Retain only the best ranks as the walk proceeds.
		if len(ranked) > 2*limit {
			sort.Slice(ranked, func(i, j int) bool { return sampleLess(ranked[i], ranked[j]) })
			ranked = ranked[:limit]
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	sort.Slice(ranked, func(i, j int) bool { return sampleLess(ranked[i], ranked[j]) })
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	result := make([]Mutant, len(ranked))
	for i := range ranked {
		result[i] = ranked[i].mutant
	}
	return result, total > limit, nil
}
