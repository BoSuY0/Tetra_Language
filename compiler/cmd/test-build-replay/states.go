package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/compiler/internal/entryledger"
)

type changedInputError struct{ reason string }

func (e *changedInputError) Error() string { return e.reason }

func (p replayPaths) statePath(file entryledger.InputFile) (string, string, error) {
	switch file.Scope {
	case "image":
		rel := filepath.FromSlash(file.Path)
		if rel == "." || filepath.IsAbs(rel) || filepath.Clean(rel) != rel || rel == ".." ||
			strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || p.imageRoot == "" ||
			p.build.ImageRoot == "" {
			return "", "", fmt.Errorf("invalid image lookup path %q", file.Path)
		}
		return filepath.Join(p.imageRoot, rel), filepath.Join(p.build.ImageRoot, rel), nil
	case "captured":
		if !filepath.IsAbs(file.Path) || filepath.Clean(file.Path) != file.Path {
			return "", "", fmt.Errorf("invalid captured lookup path %q", file.Path)
		}
		return p.mapPath(file.Path), file.Path, nil
	default:
		return "", "", fmt.Errorf("invalid lookup scope %q", file.Scope)
	}
}

func (p replayPaths) checkLookupStates() error {
	for _, file := range p.build.Files {
		if file.Class != "present" && file.Class != "absent" && file.Class != "listing" &&
			file.Class != "glob-directory" {
			continue
		}
		path, original, err := p.statePath(file)
		if err != nil {
			return err
		}
		if file.Class == "listing" {
			if err := p.checkListing(file, path, original); err != nil {
				return err
			}
			continue
		}
		if file.Class == "glob-directory" {
			if file.Lookup != "directory" && file.Lookup != "regular" && file.Lookup != "absent" ||
				file.Digest != entryledger.Digest([]byte(file.Lookup)) {
				return fmt.Errorf("invalid directory lookup state: %s", file.Path)
			}
			state, lookupErr := entryledger.GlobDirectoryState(path)
			if lookupErr != nil || state != file.Lookup {
				if file.Scope == "captured" {
					return fmt.Errorf("captured directory lookup cannot be reconstructed: %s", file.Path)
				}
				return &changedInputError{reason: "directory lookup changed: " + file.Path}
			}
			continue
		}
		if file.Digest != entryledger.Digest([]byte(file.Class)) {
			return fmt.Errorf("invalid lookup digest: %s", file.Path)
		}
		_, err = os.Stat(path)
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("recheck lookup %s: %w", file.Path, err)
		}
		present := err == nil
		if present != (file.Class == "present") {
			if file.Scope == "captured" {
				return fmt.Errorf("captured lookup cannot be reconstructed: %s", file.Path)
			}
			return &changedInputError{reason: "lookup changed: " + file.Path}
		}
	}
	return nil
}

func (p replayPaths) checkListing(file entryledger.InputFile, path, original string) error {
	if strings.ContainsAny(filepath.Dir(path), "*?[\\") {
		return fmt.Errorf("unsupported directory listing pattern: %s", file.Path)
	}
	expected := append([]string{}, file.Matches...)
	if !sort.StringsAreSorted(expected) {
		return fmt.Errorf("unsorted directory listing: %s", file.Path)
	}
	raw, err := json.Marshal(expected)
	if err != nil || entryledger.Digest(raw) != file.Digest {
		return fmt.Errorf("invalid directory listing digest: %s", file.Path)
	}
	matches, err := filepath.Glob(path)
	if err != nil {
		return fmt.Errorf("recheck directory listing %s: %w", file.Path, err)
	}
	actual := make([]string, 0, len(matches))
	for _, match := range matches {
		if file.Scope == "image" {
			rel, ok := relativeWithin(p.imageRoot, match)
			if !ok {
				return fmt.Errorf("directory listing escapes image: %s", file.Path)
			}
			actual = append(actual, filepath.ToSlash(rel))
		} else {
			actual = append(actual, filepath.Join(filepath.Dir(original), filepath.Base(match)))
		}
	}
	sort.Strings(actual)
	raw, _ = json.Marshal(actual)
	if entryledger.Digest(raw) != file.Digest {
		if file.Scope == "captured" {
			return fmt.Errorf("captured listing cannot be reconstructed: %s", file.Path)
		}
		return &changedInputError{reason: "directory listing changed: " + file.Path}
	}
	return nil
}
