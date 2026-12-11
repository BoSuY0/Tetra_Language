package capsule

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"tetra_language/cli/internal/cmd/eco"
	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
	"tetra_language/internal/strictjson"
)

const Schema = "tetra.capsule.v1"

// ---- eco_manifest.go ----

type Manifest struct {
	ManifestSchema string
	Name           string
	ID             string
	Version        string
	Path           string
	Entry          string
	SourceRoots    []string
	Targets        []string
	Effects        []string
	Permissions    []string
	Dependencies   []Dependency
	Services       []Service
	Artifacts      []Artifact
	Policy         map[string]string
	Native         Native
}

type Dependency struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Path    string `json:"path,omitempty"`
}

type Service struct {
	ID, Version, Contract string
}

type Artifact struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	Path   string `json:"path"`
}

// ---- eco_manifest_parser.go ----

var knownCapsuleEffects = map[string]string{
	"actors":     "actors",
	"alloc":      "alloc",
	"cap.io":     "io",
	"cap.mem":    "mem",
	"capability": "capability",
	"control":    "control",
	"io":         "io",
	"islands":    "islands",
	"link":       "link",
	"mem":        "mem",
	"mmio":       "mmio",
	"privacy":    "privacy",
	"runtime":    "runtime",
	"surface":    "surface",
}

var knownCapsulePermissions = map[string]string{
	"actors":                "actors",
	"alloc":                 "alloc",
	"cap.io":                "io",
	"cap.mem":               "mem",
	"capability":            "capability",
	"control":               "control",
	"fs.read":               "fs.read",
	"fs.readWrite.userData": "fs.readWrite.userData",
	"fs.write":              "fs.write",
	"io":                    "io",
	"io.read":               "io",
	"io.write":              "io",
	"islands":               "islands",
	"link":                  "link",
	"mem":                   "mem",
	"mem.read":              "mem",
	"mem.write":             "mem",
	"mmio":                  "mmio",
	"privacy":               "privacy",
	"runtime":               "runtime",
	"runtime.exec":          "runtime",
	"surface":               "surface",
	"ui":                    "ui",
}

func Read(path string) (Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	return Parse(path, raw)
}

func Parse(path string, raw []byte) (Manifest, error) {
	manifest := Manifest{
		Path:           path,
		ManifestSchema: Schema,
		Policy:         map[string]string{},
	}
	var (
		sawManifest bool
		sawName     bool
		sawID       bool
		sawVersion  bool
		section     string
	)
	for i, line := range strings.Split(string(raw), "\n") {
		content := strings.TrimSpace(line)
		if content == "" || strings.HasPrefix(content, "//") ||
			strings.HasPrefix(content, "#") {
			continue
		}
		if nextSection, ok := SectionHeader(content); ok {
			section = nextSection
			continue
		}
		if strings.HasPrefix(content, "manifest ") {
			section = ""
			if sawManifest {
				return Manifest{}, fmt.Errorf(
					"%s:%d: duplicate manifest field",
					path,
					i+1,
				)
			}
			value, err := ParseString(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "manifest ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			if value != Schema {
				return Manifest{}, fmt.Errorf(
					"%s:%d: unsupported manifest schema %s",
					path,
					i+1,
					value,
				)
			}
			manifest.ManifestSchema = value
			sawManifest = true
			continue
		}
		if strings.HasPrefix(content, "capsule ") {
			section = ""
			if sawName {
				return Manifest{}, fmt.Errorf(
					"%s:%d: duplicate capsule declaration",
					path,
					i+1,
				)
			}
			name := strings.TrimSpace(strings.TrimPrefix(content, "capsule "))
			name = strings.TrimSuffix(name, ":")
			if name == "" {
				return Manifest{}, fmt.Errorf(
					"%s:%d: capsule name is required",
					path,
					i+1,
				)
			}
			manifest.Name = name
			sawName = true
			continue
		}
		if strings.HasPrefix(content, "id ") {
			section = ""
			if sawID {
				return Manifest{}, fmt.Errorf(
					"%s:%d: duplicate id field",
					path,
					i+1,
				)
			}
			value, err := ParseString(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "id ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			if !strings.HasPrefix(value, "tetra://") {
				return Manifest{}, fmt.Errorf(
					"%s:%d: capsule id must use tetra:// prefix",
					path,
					i+1,
				)
			}
			manifest.ID = value
			sawID = true
			continue
		}
		if strings.HasPrefix(content, "version ") {
			section = ""
			if sawVersion {
				return Manifest{}, fmt.Errorf(
					"%s:%d: duplicate version field",
					path,
					i+1,
				)
			}
			value, err := ParseString(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "version ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			if !ValidVersion(value) {
				return Manifest{}, fmt.Errorf(
					"%s:%d: capsule version must use semver x.y.z",
					path,
					i+1,
				)
			}
			manifest.Version = value
			sawVersion = true
			continue
		}
		if strings.HasPrefix(content, "entry ") {
			section = ""
			value, err := ParseBareOrQuoted(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "entry ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			manifest.Entry = filepath.ToSlash(filepath.Clean(value))
			continue
		}
		if strings.HasPrefix(content, "source ") {
			section = ""
			value, err := ParseBareOrQuoted(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "source ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			manifest.SourceRoots = appendCapsuleSourceRoot(manifest.SourceRoots, value)
			continue
		}
		if strings.HasPrefix(content, "target ") {
			section = ""
			value, err := ParseBareOrQuoted(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "target ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			if err := appendCapsuleTarget(path, i+1, &manifest, value); err != nil {
				return Manifest{}, err
			}
			continue
		}
		if strings.HasPrefix(content, "effect ") {
			section = ""
			value, err := ParseString(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "effect ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			normalized, err := NormalizeEffect(value)
			if err != nil {
				return Manifest{}, fmt.Errorf("%s:%d: %v", path, i+1, err)
			}
			if containsString(manifest.Effects, normalized) {
				return Manifest{}, fmt.Errorf(
					"%s:%d: duplicate effect %s",
					path,
					i+1,
					normalized,
				)
			}
			manifest.Effects = append(manifest.Effects, normalized)
			manifest.Permissions = appendUniqueString(manifest.Permissions, normalized)
			continue
		}
		if strings.HasPrefix(content, "permission ") {
			section = ""
			value, err := ParseString(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "permission ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			normalized, err := NormalizePermission(value)
			if err != nil {
				return Manifest{}, fmt.Errorf("%s:%d: %v", path, i+1, err)
			}
			if containsString(manifest.Permissions, normalized) {
				return Manifest{}, fmt.Errorf(
					"%s:%d: duplicate permission %s",
					path,
					i+1,
					normalized,
				)
			}
			manifest.Permissions = append(manifest.Permissions, normalized)
			continue
		}
		if strings.HasPrefix(content, "dependency ") {
			section = ""
			dep, err := ParseDependency(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "dependency ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			manifest.Dependencies = append(manifest.Dependencies, dep)
			continue
		}
		if strings.HasPrefix(content, "artifact ") {
			section = ""
			artifact, err := parseCapsuleArtifact(
				path,
				i+1,
				strings.TrimSpace(strings.TrimPrefix(content, "artifact ")),
			)
			if err != nil {
				return Manifest{}, err
			}
			if err := appendCapsuleArtifact(path, i+1, &manifest, artifact); err != nil {
				return Manifest{}, err
			}
			continue
		}
		if section != "" {
			if err := parseCapsuleSectionLine(path, i+1, section, content, &manifest); err != nil {
				return Manifest{}, err
			}
			continue
		}
		return Manifest{}, fmt.Errorf("%s:%d: unknown capsule field", path, i+1)
	}
	if manifest.Name == "" {
		return Manifest{}, fmt.Errorf("%s: missing capsule declaration", path)
	}
	if manifest.ID == "" {
		return Manifest{}, fmt.Errorf("%s: missing capsule id", path)
	}
	if manifest.Version == "" {
		return Manifest{}, fmt.Errorf("%s: missing capsule version", path)
	}
	for _, effect := range manifest.Effects {
		manifest.Permissions = appendUniqueString(manifest.Permissions, effect)
	}
	sort.Strings(manifest.Permissions)
	if slices.Contains(manifest.Permissions, "ffi.deny") {
		for _, grant := range manifest.Permissions {
			if strings.HasPrefix(grant, "ffi.allow(") {
				return Manifest{}, fmt.Errorf("%s: ffi.deny conflicts with %s", path, grant)
			}
		}
	}
	sort.Strings(manifest.Effects)
	sort.Strings(manifest.SourceRoots)
	return manifest, nil
}

func SectionHeader(content string) (string, bool) {
	switch strings.TrimSuffix(content, ":") {
	case "targets":
		return "targets", true
	case "deps":
		return "deps", true
	case "services":
		return "services", true
	case "allow":
		return "allow", true
	case "policy":
		return "policy", true
	case "sources":
		return "sources", true
	case "artifacts":
		return "artifacts", true
	case "native", "[native]":
		return "native", true
	default:
		return "", false
	}
}

func parseCapsuleSectionLine(
	path string,
	line int,
	section string,
	content string,
	manifest *Manifest,
) error {
	switch section {
	case "targets":
		return appendCapsuleTarget(path, line, manifest, content)
	case "deps":
		dep, err := ParseDependencyLine(path, line, content)
		if err != nil {
			return err
		}
		manifest.Dependencies = append(manifest.Dependencies, dep)
		return nil
	case "services":
		fields := strings.Fields(content)
		if len(fields) != 3 || !strings.HasPrefix(fields[0], "tetra://") ||
			!servicePin.MatchString(fields[2]) {
			return fmt.Errorf("%s:%d: expected tetra://name ^x.y sha256:<contract>", path, line)
		}
		v := fields[1]
		if strings.HasPrefix(v, "^") && strings.Count(v, ".") == 1 {
			v += ".0"
		}
		if !ecopm.ValidConstraint(v) {
			return fmt.Errorf("%s:%d: invalid service constraint %q", path, line, v)
		}
		for _, s := range manifest.Services {
			if s.ID == fields[0] {
				return fmt.Errorf("%s:%d: duplicate service %s", path, line, s.ID)
			}
		}
		manifest.Services = append(manifest.Services, Service{fields[0], v, fields[2]})
		return nil
	case "allow":
		normalized, err := NormalizePermission(content)
		if err != nil {
			return fmt.Errorf("%s:%d: %v", path, line, err)
		}
		if containsString(manifest.Permissions, normalized) {
			return fmt.Errorf("%s:%d: duplicate permission %s", path, line, normalized)
		}
		manifest.Permissions = append(manifest.Permissions, normalized)
		return nil
	case "policy":
		fields := strings.Fields(content)
		if len(fields) != 2 {
			return fmt.Errorf("%s:%d: policy expects key and value", path, line)
		}
		return setCapsulePolicy(path, line, manifest, fields[0], fields[1])
	case "sources":
		manifest.SourceRoots = appendCapsuleSourceRoot(manifest.SourceRoots, content)
		return nil
	case "artifacts":
		artifact, err := parseCapsuleArtifact(path, line, content)
		if err != nil {
			return err
		}
		return appendCapsuleArtifact(path, line, manifest, artifact)
	case "native":
		return manifest.Native.parse(path, line, content)
	default:
		return fmt.Errorf("%s:%d: unknown capsule section %s", path, line, section)
	}
}

var servicePin = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func appendCapsuleTarget(
	path string,
	line int,
	manifest *Manifest,
	value string,
) error {
	normalized, err := NormalizeTarget(value)
	if err != nil {
		return fmt.Errorf("%s:%d: %v", path, line, err)
	}
	if containsString(manifest.Targets, normalized) {
		return fmt.Errorf("%s:%d: duplicate target %s", path, line, normalized)
	}
	manifest.Targets = append(manifest.Targets, normalized)
	return nil
}

func appendCapsuleSourceRoot(roots []string, value string) []string {
	clean := filepath.ToSlash(filepath.Clean(value))
	if clean == "." {
		clean = ""
	}
	if clean == "" || strings.HasPrefix(clean, "../") || clean == ".." ||
		filepath.IsAbs(clean) {
		return roots
	}
	return appendUniqueString(roots, clean)
}

func setCapsulePolicy(
	path string,
	line int,
	manifest *Manifest,
	key string,
	value string,
) error {
	if manifest.Policy == nil {
		manifest.Policy = map[string]string{}
	}
	if err := validateCapsulePolicyValue(key, value); err != nil {
		return fmt.Errorf("%s:%d: %v", path, line, err)
	}
	if _, exists := manifest.Policy[key]; exists {
		return fmt.Errorf("%s:%d: duplicate policy %s", path, line, key)
	}
	manifest.Policy[key] = value
	return nil
}

func ParseDependency(
	path string,
	line int,
	value string,
) (Dependency, error) {
	fields, err := splitQuotedFields(value)
	if err != nil {
		return Dependency{}, fmt.Errorf("%s:%d: %v", path, line, err)
	}
	return parseCapsuleDependencyFields(path, line, fields)
}

func ParseDependencyLine(path string, line int, value string) (Dependency, error) {
	fields, err := SplitFields(value)
	if err != nil {
		return Dependency{}, fmt.Errorf("%s:%d: %w", path, line, err)
	}
	return parseCapsuleDependencyFields(path, line, fields)
}

func SplitFields(value string) ([]string, error) {
	var fields []string
	for rest := strings.TrimSpace(value); rest != ""; rest = strings.TrimSpace(rest) {
		if rest[0] != '"' {
			end := strings.IndexAny(rest, " \t\r\n")
			if end < 0 {
				end = len(rest)
			}
			fields = append(fields, rest[:end])
			rest = rest[end:]
			continue
		}
		quoted, err := strconv.QuotedPrefix(rest)
		if err != nil {
			return nil, err
		}
		field, err := strconv.Unquote(quoted)
		if err != nil {
			return nil, err
		}
		rest = rest[len(quoted):]
		if rest != "" && !strings.ContainsRune(" \t\r\n", rune(rest[0])) {
			return nil, fmt.Errorf("expected whitespace after quoted field")
		}
		fields = append(fields, field)
	}
	return fields, nil
}

func parseCapsuleDependencyFields(
	path string,
	line int,
	fields []string,
) (Dependency, error) {
	if len(fields) != 2 && len(fields) != 3 {
		return Dependency{}, fmt.Errorf(
			"%s:%d: dependency expects id, version, and optional path",
			path,
			line,
		)
	}
	id := fields[0]
	if !strings.HasPrefix(id, "tetra://") {
		id = "tetra://" + id
	}
	if !ecopm.ValidConstraint(fields[1]) {
		return Dependency{}, fmt.Errorf(
			"%s:%d: invalid dependency SemVer constraint",
			path,
			line,
		)
	}
	dep := Dependency{ID: id, Version: fields[1]}
	if len(fields) == 3 {
		if strings.HasPrefix(fields[2], "git+") {
			if _, _, err := ecopm.ParseGit(fields[2]); err != nil {
				return Dependency{}, fmt.Errorf("%s:%d: %w", path, line, err)
			}
			dep.Path = fields[2]
		} else {
			dep.Path = filepath.ToSlash(filepath.Clean(fields[2]))
		}
	}
	return dep, nil
}

func parseCapsuleArtifact(
	path string,
	line int,
	value string,
) (Artifact, error) {
	fields, err := parseCapsuleArtifactFields(value)
	if err != nil {
		return Artifact{}, fmt.Errorf("%s:%d: %v", path, line, err)
	}
	if len(fields) != 2 && len(fields) != 3 {
		return Artifact{}, fmt.Errorf(
			"%s:%d: artifact expects kind, optional target, and path",
			path,
			line,
		)
	}
	kind, err := NormalizeArtifactKind(fields[0])
	if err != nil {
		return Artifact{}, fmt.Errorf("%s:%d: %v", path, line, err)
	}
	target := ""
	pathField := fields[1]
	if len(fields) == 3 {
		if kind != "object" {
			return Artifact{}, fmt.Errorf(
				"%s:%d: only object artifacts accept a target",
				path,
				line,
			)
		}
		target, err = NormalizeTarget(fields[1])
		if err != nil {
			return Artifact{}, fmt.Errorf("%s:%d: %v", path, line, err)
		}
		pathField = fields[2]
	}
	rel, err := CleanArtifactPath(pathField)
	if err != nil {
		return Artifact{}, fmt.Errorf("%s:%d: %v", path, line, err)
	}
	if err := ValidateArtifactExtension(kind, rel); err != nil {
		return Artifact{}, fmt.Errorf("%s:%d: %v", path, line, err)
	}
	return Artifact{Kind: kind, Target: target, Path: rel}, nil
}

func parseCapsuleArtifactFields(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, fmt.Errorf("artifact expects kind and path")
	}
	if strings.Contains(value, "\"") {
		return splitQuotedFields(value)
	}
	return strings.Fields(value), nil
}

func appendCapsuleArtifact(
	path string,
	line int,
	manifest *Manifest,
	artifact Artifact,
) error {
	for _, existing := range manifest.Artifacts {
		if existing.Kind == artifact.Kind && existing.Target == artifact.Target &&
			existing.Path == artifact.Path {
			return fmt.Errorf(
				"%s:%d: duplicate artifact %s %s",
				path,
				line,
				artifact.Kind,
				artifact.Path,
			)
		}
	}
	manifest.Artifacts = append(manifest.Artifacts, artifact)
	return nil
}

func splitQuotedFields(value string) ([]string, error) {
	var out []string
	rest := strings.TrimSpace(value)
	for rest != "" {
		if !strings.HasPrefix(rest, "\"") {
			return nil, fmt.Errorf("expected quoted string")
		}
		end := 1
		escaped := false
		for ; end < len(rest); end++ {
			ch := rest[end]
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				break
			}
		}
		if end >= len(rest) {
			return nil, fmt.Errorf("unterminated quoted string")
		}
		parsed, err := strconv.Unquote(rest[:end+1])
		if err != nil {
			return nil, fmt.Errorf("expected quoted string")
		}
		if parsed == "" {
			return nil, fmt.Errorf("string must not be empty")
		}
		out = append(out, parsed)
		rest = strings.TrimSpace(rest[end+1:])
	}
	return out, nil
}

func ValidateGraph(manifests []Manifest, target string) error {
	byID := make(map[string]Manifest, len(manifests))
	for _, manifest := range manifests {
		if _, exists := byID[manifest.ID]; exists {
			return fmt.Errorf("duplicate capsule id %q", manifest.ID)
		}
		if manifest.ManifestSchema != Schema {
			return fmt.Errorf(
				"%s: unsupported manifest schema %s",
				manifest.Path,
				manifest.ManifestSchema,
			)
		}
		if target != "" && len(manifest.Targets) > 0 &&
			!containsString(manifest.Targets, target) {
			return fmt.Errorf(
				"%s: target mismatch for %s: does not support %s",
				manifest.Path,
				manifest.ID,
				target,
			)
		}
		seenEffects := map[string]struct{}{}
		for _, effect := range manifest.Effects {
			if _, exists := seenEffects[effect]; exists {
				return fmt.Errorf("%s: duplicate effect %s", manifest.Path, effect)
			}
			seenEffects[effect] = struct{}{}
		}
		seenPermissions := map[string]struct{}{}
		for _, permission := range manifest.Permissions {
			if _, exists := seenPermissions[permission]; exists {
				return fmt.Errorf(
					"%s: duplicate permission %s",
					manifest.Path,
					permission,
				)
			}
			seenPermissions[permission] = struct{}{}
		}
		if err := ValidatePolicy(manifest.Policy); err != nil {
			return fmt.Errorf("%s: %v", manifest.Path, err)
		}
		seenDeps := map[string]struct{}{}
		for _, dep := range manifest.Dependencies {
			key := dep.ID + "\x00" + dep.Version
			if _, exists := seenDeps[key]; exists {
				return fmt.Errorf(
					"%s: duplicate dependency %s %s",
					manifest.Path,
					dep.ID,
					dep.Version,
				)
			}
			seenDeps[key] = struct{}{}
		}
		byID[manifest.ID] = manifest
	}
	for _, manifest := range manifests {
		for _, dep := range manifest.Dependencies {
			found, ok := byID[dep.ID]
			if !ok {
				return fmt.Errorf(
					"%s: missing dependency %s %s",
					manifest.Path,
					dep.ID,
					dep.Version,
				)
			}
			if !ecopm.Matches(found.Version, dep.Version) {
				return fmt.Errorf(
					"%s: dependency %s version mismatch: want %s, got %s",
					manifest.Path,
					dep.ID,
					dep.Version,
					found.Version,
				)
			}
			for _, effect := range found.Effects {
				if !containsString(manifest.Effects, effect) {
					return fmt.Errorf(
						"%s: missing required effect %s for dependency %s",
						manifest.Path,
						effect,
						dep.ID,
					)
				}
			}
			for _, permission := range found.Permissions {
				if !Covers(manifest.Permissions, permission) {
					return fmt.Errorf(
						"%s: missing required permission %s for dependency %s",
						manifest.Path,
						permission,
						dep.ID,
					)
				}
			}
		}
	}
	return nil
}

func ValidatePolicy(policy map[string]string) error {
	for key, value := range policy {
		if err := validateCapsulePolicyValue(key, value); err != nil {
			return err
		}
	}
	return nil
}

func validateCapsulePolicyValue(key string, value string) error {
	switch key {
	case "unsafe":
		if value != "deny" && value != "allow" {
			return fmt.Errorf("unsafe policy must be deny or allow")
		}
	case "reproducible":
		if value != "required" && value != "preferred" && value != "off" {
			return fmt.Errorf("reproducible policy must be required, preferred, or off")
		}
	default:
		return fmt.Errorf("unknown policy %s", key)
	}
	return nil
}

func NormalizeEffect(name string) (string, error) {
	normalized, ok := knownCapsuleEffects[name]
	if !ok {
		return "", fmt.Errorf("unknown effect %q", name)
	}
	return normalized, nil
}

func NormalizePermission(name string) (string, error) {
	if normalized, ok := knownCapsulePermissions[name]; ok {
		return normalized, nil
	}
	return compiler.ScopedPermission(name)
}

func Covers(grants []string, request string) bool {
	return compiler.CoversPermission(grants, request)
}

func NormalizeArtifactKind(kind string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "interface", "t4i":
		return "interface", nil
	case "object", "tobj":
		return "object", nil
	case "seed", "t4s":
		return "seed", nil
	default:
		return "", fmt.Errorf("unknown artifact kind %q", kind)
	}
}

func CleanArtifactPath(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("artifact path is empty")
	}
	if strings.Contains(value, "\\") {
		return "", fmt.Errorf("artifact path must use forward slashes")
	}
	if filepath.IsAbs(value) {
		return "", fmt.Errorf("artifact path must be relative")
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(value)))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("artifact path must stay inside capsule root")
	}
	return clean, nil
}

func ValidateArtifactExtension(kind string, path string) error {
	switch kind {
	case "interface":
		if filepath.Ext(path) != compiler.T4InterfaceExtension {
			return fmt.Errorf(
				"interface artifact must use %s",
				compiler.T4InterfaceExtension,
			)
		}
	case "object":
		if filepath.Ext(path) != ".tobj" {
			return fmt.Errorf("object artifact must use .tobj")
		}
	case "seed":
		if filepath.Ext(path) != compiler.T4SeedExtension {
			return fmt.Errorf("seed artifact must use %s", compiler.T4SeedExtension)
		}
	default:
		return fmt.Errorf("unknown artifact kind %q", kind)
	}
	return nil
}

func ValidVersion(version string) bool {
	return ecopm.ValidVersion(version)
}

func NormalizeTarget(target string) (string, error) {
	switch strings.ToLower(target) {
	case "linux":
		target = "linux-x64"
	case "windows":
		target = "windows-x64"
	case "macos", "macosx":
		target = "macos-x64"
	case "web":
		target = "wasm32-web"
	case "wasi":
		target = "wasm32-wasi"
	}
	if !SupportedTarget(target) {
		return "", fmt.Errorf("unsupported target %s", target)
	}
	return target, nil
}

func ParseString(path string, line int, value string) (string, error) {
	out, err := strconv.Unquote(value)
	if err != nil {
		return "", fmt.Errorf("%s:%d: expected quoted string", path, line)
	}
	if out == "" {
		return "", fmt.Errorf("%s:%d: string must not be empty", path, line)
	}
	return out, nil
}

func ParseBareOrQuoted(path string, line int, value string) (string, error) {
	if strings.HasPrefix(value, "\"") {
		return ParseString(path, line, value)
	}
	if value == "" {
		return "", fmt.Errorf("%s:%d: string must not be empty", path, line)
	}
	return value, nil
}

func SupportedTarget(target string) bool {
	for _, triple := range ctarget.SupportedTriples() {
		if triple == target {
			return true
		}
	}
	for _, triple := range ctarget.BuildOnlyTriples() {
		if triple == target {
			return true
		}
	}
	return false
}

type Native struct {
	Libraries, Packages, Includes, Sources []string
}

func (n Native) Empty() bool {
	return len(n.Libraries)+len(n.Packages)+len(n.Includes)+len(n.Sources) == 0
}

var ValidNativeName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`)

func (n *Native) parse(path string, line int, content string) error {
	key, raw, ok := strings.Cut(content, "=")
	key = strings.TrimSpace(key)
	var values []string
	var err error
	if ok {
		decoder := strictjson.NewDecoder([]byte(strings.TrimSpace(raw)), strictjson.DefaultLimits())
		err = decoder.Decode(&values)
	} else if fields := strings.Fields(content); len(fields) > 1 {
		key, values = fields[0], fields[1:]
	} else {
		err = fmt.Errorf("expected a native field and a string list")
	}
	if err != nil {
		return fmt.Errorf("%s:%d: %w", path, line, err)
	}
	var dest *[]string
	switch key {
	case "libs":
		dest = &n.Libraries
	case "pkg_config":
		dest = &n.Packages
	case "include_dirs":
		dest = &n.Includes
	case "c_sources":
		dest = &n.Sources
	default:
		return fmt.Errorf("%s:%d: unknown native field %q", path, line, key)
	}
	for _, v := range values {
		if key == "libs" || key == "pkg_config" {
			if !ValidNativeName.MatchString(v) {
				return fmt.Errorf("%s:%d: invalid native name %q", path, line, v)
			}
		} else {
			v, err = CleanRelativePath(v)
			if err != nil || (key == "c_sources" && filepath.Ext(v) != ".c") {
				return fmt.Errorf("%s:%d: invalid local path for %s", path, line, key)
			}
		}
		if !containsString(*dest, v) {
			*dest = append(*dest, v)
		}
	}
	return nil
}

func containsString(values []string, value string) bool {
	return slices.Contains(values, value)
}

func appendUniqueString(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}
func CleanRelativePath(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("path is empty")
	}
	if strings.Contains(value, "\\") {
		return "", fmt.Errorf("path must use forward slashes")
	}
	if filepath.IsAbs(value) {
		return "", fmt.Errorf("path must be relative")
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(value)))
	if clean == "." {
		return ".", nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("path must stay inside project root")
	}
	return clean, nil
}
