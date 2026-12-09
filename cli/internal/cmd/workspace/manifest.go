package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/cli/internal/cmd/capsule"
)

const (
	FileName = "Tetra.workspace"
	Schema   = "tetra.workspace.v1"
)

type Manifest struct {
	Path    string
	Root    string
	Schema  string
	Members []string
}

func Load(start string) (Manifest, error) {
	path, root, err := Find(start)
	if err != nil {
		return Manifest{}, err
	}
	return Parse(path, root)
}

func Find(start string) (string, string, error) {
	if strings.TrimSpace(start) == "" {
		start = "."
	}
	abs, err := filepath.Abs(filepath.FromSlash(start))
	if err != nil {
		return "", "", err
	}
	info, err := os.Stat(abs)
	if err == nil && !info.IsDir() && filepath.Base(abs) == FileName {
		return abs, filepath.Dir(abs), nil
	}
	if err != nil && !os.IsNotExist(err) {
		return "", "", err
	}
	dir := abs
	if err == nil && !info.IsDir() {
		dir = filepath.Dir(abs)
	}
	for {
		path := filepath.Join(dir, FileName)
		if _, err := os.Stat(path); err == nil {
			return path, dir, nil
		} else if !os.IsNotExist(err) {
			return "", "", err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", fmt.Errorf("%s not found", FileName)
		}
		dir = parent
	}
}

func Parse(path string, root string) (Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	workspace := Manifest{Path: path, Root: root, Schema: Schema}
	seenMembers := map[string]struct{}{}
	sawWorkspace := false
	for i, line := range strings.Split(string(raw), "\n") {
		content := strings.TrimSpace(line)
		if content == "" || strings.HasPrefix(content, "#") || strings.HasPrefix(content, "//") {
			continue
		}
		if strings.HasPrefix(content, "workspace ") {
			if sawWorkspace {
				return Manifest{}, fmt.Errorf(
					"%s:%d: duplicate workspace declaration",
					path,
					i+1,
				)
			}
			value, err := capsule.ParseString(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "workspace ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			if value != Schema {
				return Manifest{}, fmt.Errorf(
					"%s:%d: unsupported workspace schema %s",
					path,
					i+1,
					value,
				)
			}
			workspace.Schema = value
			sawWorkspace = true
			continue
		}
		if strings.HasPrefix(content, "member ") {
			value, err := capsule.ParseBareOrQuoted(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "member ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			member, err := CleanMemberPath(value)
			if err != nil {
				return Manifest{}, fmt.Errorf("%s:%d: %v", path, i+1, err)
			}
			if _, ok := seenMembers[member]; ok {
				return Manifest{}, fmt.Errorf(
					"%s:%d: duplicate workspace member %s",
					path,
					i+1,
					member,
				)
			}
			seenMembers[member] = struct{}{}
			workspace.Members = append(workspace.Members, member)
			continue
		}
		return Manifest{}, fmt.Errorf("%s:%d: unknown workspace field", path, i+1)
	}
	if !sawWorkspace {
		return Manifest{}, fmt.Errorf("%s: missing workspace declaration", path)
	}
	return workspace, nil
}

func Write(workspace Manifest) error {
	lines := []string{fmt.Sprintf("workspace %q", workspace.Schema)}
	for _, member := range workspace.Members {
		lines = append(lines, fmt.Sprintf("member %q", member))
	}
	lines = append(lines, "")
	return os.WriteFile(workspace.Path, []byte(strings.Join(lines, "\n")), 0o644)
}

func MemberArgument(root string, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("workspace member path is required")
	}
	path := filepath.FromSlash(value)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	return CleanMemberPath(filepath.ToSlash(rel))
}

func CleanMemberPath(value string) (string, error) {
	if strings.Contains(value, "\\") {
		return "", fmt.Errorf("member path must use forward slashes")
	}
	if filepath.IsAbs(value) {
		return "", fmt.Errorf("member path must be relative")
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(value)))
	if clean == "." || clean == "" {
		return "", fmt.Errorf("member path must not be empty")
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("member path must stay inside workspace root")
	}
	if strings.ContainsAny(clean, "\r\n\t") {
		return "", fmt.Errorf("member path must not contain control whitespace")
	}
	return clean, nil
}
