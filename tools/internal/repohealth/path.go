package repohealth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func SplitCSV(raw string) []string {
	var values []string
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			values = append(values, trimmed)
		}
	}
	return values
}

func ExtensionSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		ext := strings.ToLower(strings.TrimSpace(value))
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		out[ext] = true
	}
	return out
}

func StringSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		if value != "" {
			out[value] = true
		}
	}
	return out
}

func NormalizePaths(values []string) []string {
	var out []string
	for _, value := range values {
		normalized := NormalizeRelativePath(value)
		if normalized != "" {
			out = append(out, normalized)
		}
	}
	sort.Strings(out)
	return out
}

func NormalizeRelativePath(path string) string {
	normalized := filepath.ToSlash(filepath.Clean(path))
	if normalized == "." {
		return "."
	}
	normalized = strings.TrimPrefix(normalized, "./")
	return strings.Trim(normalized, "/")
}

func HasPathPrefix(rel string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
			return true
		}
	}
	return false
}

func HashLine(line string) string {
	sum := sha256.Sum256([]byte(strings.TrimSuffix(line, "\r")))
	return "sha256:" + hex.EncodeToString(sum[:])
}

var textLikeExtensions = map[string]bool{
	".conf":         true,
	".config":       true,
	".dockerfile":   true,
	".dockerignore": true,
	".frag":         true,
	".fragment":     true,
	".inc":          true,
	".list":         true,
	".lock":         true,
	".s":            true,
	".scm":          true,
	".sha256":       true,
	".svg":          true,
	".t4src":        true,
	".tmpl":         true,
	".vert":         true,
	".workspace":    true,
	".zig":          true,
	"":              true,
	".bash":         true,
	".capsule":      true,
	".cpp":          true,
	".css":          true,
	".html":         true,
	".js":           true,
	".json":         true,
	".mjs":          true,
	".md":           true,
	".mod":          true,
	".ps1":          true,
	".py":           true,
	".rb":           true,
	".rs":           true,
	".sh":           true,
	".sql":          true,
	".sum":          true,
	".t4":           true,
	".tetra":        true,
	".toml":         true,
	".toon":         true,
	".ts":           true,
	".txt":          true,
	".work":         true,
	".yaml":         true,
	".yml":          true,
}

func IsTextLikePath(rel string) bool {
	name := filepath.Base(rel)
	switch name {
	case "Dockerfile", "LICENSE", ".gitignore", ".dockerignore", ".gitattributes", ".ignore":
		return true
	}
	ext := strings.ToLower(filepath.Ext(rel))
	return textLikeExtensions[ext]
}

func WriteJSONFile(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func HasOptInBuildTag(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(trimmed, "//") {
			return false
		}
		if strings.HasPrefix(trimmed, "//go:build ") {
			return BuildExprHasCustomTag(
				strings.TrimSpace(strings.TrimPrefix(trimmed, "//go:build ")),
			)
		}
	}
	return false
}

func BuildExprHasCustomTag(expr string) bool {
	for _, tag := range BuildExprTags(expr) {
		if !StandardBuildTag(tag) {
			return true
		}
	}
	return false
}

func BuildExprTags(expr string) []string {
	var tags []string
	for i := 0; i < len(expr); {
		ch := expr[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' {
			start := i
			i++
			for i < len(expr) {
				ch = expr[i]
				if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
					(ch >= '0' && ch <= '9') ||
					ch == '_' ||
					ch == '.' {
					i++
					continue
				}
				break
			}
			tags = append(tags, expr[start:i])
			continue
		}
		i++
	}
	return tags
}

func StandardBuildTag(tag string) bool {
	switch tag {
	case "aix",
		"android",
		"darwin",
		"dragonfly",
		"freebsd",
		"hurd",
		"illumos",
		"ios",
		"js",
		"linux",
		"netbsd",
		"openbsd",
		"plan9",
		"solaris",
		"wasip1",
		"windows":
		return true
	case "386",
		"amd64",
		"amd64p32",
		"arm",
		"arm64",
		"loong64",
		"mips",
		"mipsle",
		"mips64",
		"mips64le",
		"ppc64",
		"ppc64le",
		"riscv64",
		"s390x",
		"sparc64",
		"wasm":
		return true
	case "cgo", "race", "msan", "asan", "unix":
		return true
	default:
		return false
	}
}
