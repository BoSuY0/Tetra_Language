package repohealth

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

type DiscoveredFile struct {
	AbsPath string
	RelPath string
}

type DiscoverConfig struct {
	Roots        []string
	ExcludeDirs  map[string]bool
	ExcludePaths []string
	IncludeFile  func(absPath, relPath string) (bool, error)
}

func DiscoverFiles(cwd string, cfg DiscoverConfig) ([]DiscoveredFile, error) {
	var files []DiscoveredFile
	for _, root := range cfg.Roots {
		rootRel := NormalizeRelativePath(root)
		if rootRel == "" {
			continue
		}
		rootAbs := filepath.Join(cwd, filepath.FromSlash(rootRel))
		if _, err := os.Stat(rootAbs); err != nil {
			return nil, fmt.Errorf("scan root %s: %w", rootRel, err)
		}
		err := filepath.WalkDir(rootAbs, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(cwd, path)
			if err != nil {
				return err
			}
			rel = NormalizeRelativePath(rel)
			if entry.IsDir() {
				if shouldSkipDir(rel, entry.Name(), cfg) {
					return filepath.SkipDir
				}
				return nil
			}
			if HasPathPrefix(rel, cfg.ExcludePaths) {
				return nil
			}
			// WalkDir does not descend through links. Do not read a directory as a file.
			if entry.Type()&fs.ModeSymlink != 0 {
				target, err := os.Stat(path)
				if err != nil {
					return err
				}
				if target.IsDir() {
					return nil
				}
			}
			if cfg.IncludeFile != nil {
				include, err := cfg.IncludeFile(path, rel)
				if err != nil {
					return err
				}
				if !include {
					return nil
				}
			}
			files = append(files, DiscoveredFile{
				AbsPath: path,
				RelPath: rel,
			})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].RelPath < files[j].RelPath
	})
	return files, nil
}

func shouldSkipDir(rel, name string, cfg DiscoverConfig) bool {
	if rel == "." || rel == "" {
		return false
	}
	if cfg.ExcludeDirs[name] {
		return true
	}
	return HasPathPrefix(rel, cfg.ExcludePaths)
}
