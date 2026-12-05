package gotestedge

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"tetra_language/internal/strictjson"
)

const listingFields = "-json=ImportPath,Dir,ForTest,Standard,Module,GoFiles,TestGoFiles,XTe" +
	"stGoFiles," +
	"SFiles,CgoFiles,CFiles,CXXFiles,MFiles,FFiles,SwigFiles,SwigCXXFiles,SysoFiles,EmbedFiles," +
	"TestEmbedFiles,XTestEmbedFiles,Imports,TestImports,XTestImports,Deps,Incomplete"

var (
	digest     = regexp.MustCompile("^[0-9a-f]{64}$")
	gitOID     = regexp.MustCompile("^[0-9a-f]{40}$")
	importPath = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_./-]*$")
)

type scope struct {
	SubjectCommit        string `json:"subject_commit"`
	SubjectTree          string `json:"subject_tree"`
	TestSourceBlob       string `json:"test_source_blob"`
	EdgeRole             string `json:"edge_role,omitempty"`
	SourceManifestSHA256 string `json:"source_manifest_sha256,omitempty"`
	InPackageTestFile    string `json:"in_package_test_file,omitempty"`
	InPackageDependency  string `json:"in_package_dependency,omitempty"`
	Module               string `json:"module"`
	ModuleDir            string `json:"module_dir"`
	Target               string `json:"target"`
	TestFile             string `json:"test_file"`
	Dependency           string `json:"dependency"`
	GoRoot               string `json:"go_root"`
	ArgvSHA256           string `json:"argv_sha256"`
	SettingsSHA256       string `json:"settings_sha256"`
	StdoutSHA256         string `json:"stdout_sha256"`
}

type Evidence struct {
	Argv, Settings, Exit, Stdout, Stderr []byte
}

type VerifiedEdge struct {
	Package, TestVariant, Dependency string
}

type edgeRole string

const (
	inPackageTest        edgeRole = ""
	externalTest         edgeRole = "external-test"
	mixedExternalTest    edgeRole = "mixed-external-test"
	testOnlyExternalTest edgeRole = "test-only-external-test"
)

type listedPackage struct {
	ImportPath, Dir, ForTest string
	Standard, Incomplete     bool
	Module                   *struct {
		Path, Dir, GoMod, Version, GoVersion string
		Main                                 bool
		Replace                              json.RawMessage
	}
	GoFiles, TestGoFiles, XTestGoFiles       []string
	Imports, TestImports, XTestImports, Deps []string
	Error                                    json.RawMessage
	DepsErrors                               []json.RawMessage
}

func Verify(scopeRaw []byte, scopeSHA256 string, captured Evidence) (VerifiedEdge, error) {
	return verify(scopeRaw, scopeSHA256, captured, inPackageTest)
}

func VerifyExternal(scopeRaw []byte, scopeSHA256 string, captured Evidence) (VerifiedEdge, error) {
	return verify(scopeRaw, scopeSHA256, captured, externalTest)
}

func VerifyMixedExternal(scopeRaw []byte, scopeSHA256 string, captured Evidence) (VerifiedEdge,
	error) {
	return verify(scopeRaw, scopeSHA256, captured, mixedExternalTest)
}

func VerifyTestOnlyExternal(scopeRaw []byte, scopeSHA256 string, captured Evidence) (
	VerifiedEdge, error) {
	return verify(scopeRaw, scopeSHA256, captured, testOnlyExternalTest)
}

func verify(scopeRaw []byte, scopeSHA256 string, captured Evidence, role edgeRole) (VerifiedEdge,
	error) {
	var none VerifiedEdge
	if !pinned(scopeRaw, scopeSHA256, 4096) {
		return none, errors.New("test edge scope pin mismatch")
	}
	var expected scope
	external := role != inPackageTest
	scopeFields :=
		"module module_dir target test_file dependency go_root argv_sha256 settings_sha256 stdout_sha256"
	if external {
		scopeFields += " edge_role source_manifest_sha256"
	} else {
		scopeFields += " subject_commit subject_tree test_source_blob"
	}
	if role == mixedExternalTest {
		scopeFields += " in_package_test_file in_package_dependency"
	}
	if !exactKeys(scopeRaw, strings.Fields(scopeFields)) ||
		strictjson.Decode(scopeRaw, &expected, strictjson.Limits{}) != nil {
		return none, errors.New("invalid test edge scope")
	}
	if external {
		if expected.EdgeRole != string(role) || !digest.MatchString(expected.SourceManifestSHA256) {
			return none, errors.New("unsupported external test edge scope")
		}
	} else if !gitOID.MatchString(expected.SubjectCommit) || !gitOID.MatchString(
		expected.SubjectTree) ||
		!gitOID.MatchString(expected.TestSourceBlob) {
		return none, errors.New("unsupported test edge scope")
	}
	target, ok := strings.CutPrefix(expected.Target, "./")
	if !ok || !importName(target) || !importName(expected.Module) || !importName(
		expected.Dependency) ||
		!testFileName(expected.TestFile) ||
		!absoluteLabel(expected.ModuleDir) || !absoluteLabel(expected.GoRoot) {
		return none, errors.New("unsupported test edge scope")
	}
	if role == mixedExternalTest &&
		(!testFileName(expected.InPackageTestFile) || expected.InPackageTestFile == expected.TestFile ||
			!importName(expected.InPackageDependency) || expected.InPackageDependency ==
			expected.Dependency) {
		return none, errors.New("unsupported mixed test edge scope")
	}
	if !pinned(captured.Argv, expected.ArgvSHA256, 4096) ||
		!pinned(captured.Settings, expected.SettingsSHA256, 16<<10) ||
		!pinned(captured.Stdout, expected.StdoutSHA256, 512<<10) ||
		!bytes.Equal(captured.Exit, []byte("0\n")) || len(captured.Stderr) != 0 {
		return none, errors.New("test listing evidence pin or recorded wait mismatch")
	}
	argv := []string{path.Join(expected.GoRoot, "bin/go"), "list", "-mod=readonly", "-deps", "-test",
		listingFields, expected.Target}
	if string(captured.Argv) != strings.Join(argv, "\n")+"\n" || !selectedSettings(
		captured.Settings, expected.GoRoot) {
		return none, errors.New("test listing argv or selected settings mismatch")
	}
	name := expected.Module + "/" + target
	rows := make(map[string]listedPackage)
	decoder := strictjson.NewStream(bytes.NewReader(captured.Stdout), strictjson.DefaultLimits())
	projection := strings.TrimPrefix(listingFields, "-json=")
	if !external {
		projection += ",Error,DepsErrors"
	}
	fields := strings.Split(projection, ",")
	for {
		raw, err := decoder.Next()
		if err == io.EOF {
			break
		}
		var row listedPackage
		if err != nil || !exactKeys(raw, fields) ||
			strictjson.DecodeExtensible(raw, &row, strictjson.Limits{}) != nil ||
			row.ImportPath == "" || row.Error != nil || len(row.DepsErrors) != 0 || row.Incomplete ||
			len(rows) >= 512 {
			return none, errors.New("invalid or incomplete test listing row")
		}
		if _, duplicate := rows[row.ImportPath]; duplicate {
			return none, errors.New("duplicate test listing row")
		}
		if role == testOnlyExternalTest && row.ImportPath == name &&
			!exactKeys(raw, strings.Fields("ImportPath Dir Module XTestGoFiles XTestImports Incomplete")) {
			return none, errors.New(
				"expected test-only owner without non-test or in-package source metadata")
		}
		rows[row.ImportPath] = row
	}
	testMain := name + ".test"
	inVariant := name + " [" + testMain + "]"
	variantBase := name
	if external {
		variantBase += "_test"
	}
	variant := variantBase + " [" + testMain + "]"
	ordinary, compiled, main := rows[name], rows[variant], rows[testMain]
	owners := []listedPackage{ordinary, compiled, main}
	internal := rows[inVariant]
	if role == mixedExternalTest {
		owners = append(owners, internal)
	}
	for _, row := range owners {
		m := row.Module
		if row.Standard || row.Dir != path.Join(expected.ModuleDir, target) || m == nil ||
			m.Path != expected.Module || !m.Main || m.Dir != expected.ModuleDir ||
			m.GoMod != path.Join(expected.ModuleDir, "go.mod") || m.Version != "" || m.Replace != nil {
			return none, errors.New("missing or foreign test listing owner")
		}
	}
	for key, row := range rows {
		selected := key == variant || role == mixedExternalTest && key == inVariant
		if (!selected && row.ForTest != "") ||
			(!selected && key != name && key != testMain && !slices.Contains(main.Deps, key)) {
			return none, errors.New("foreign row in scoped test listing")
		}
	}
	if role == mixedExternalTest || role == testOnlyExternalTest {
		declared, declaredOK := sourceNameSet(ordinary.XTestGoFiles)
		emitted, emittedOK := sourceNameSet(compiled.GoFiles)
		if !declaredOK || !emittedOK || !maps.Equal(declared, emitted) {
			return none, errors.New(
				"external variant sources differ from its owner's declared external sources")
		}
		if role == mixedExternalTest {
			if _, ok := sourceNameSet(ordinary.GoFiles, ordinary.TestGoFiles, ordinary.XTestGoFiles); !ok {
				return none, errors.New("ambiguous mixed owner source roles")
			}
			inSources, ok := sourceNameSet(internal.GoFiles)
			if !ok {
				return none, errors.New("ambiguous mixed in-package variant sources")
			}
			for name := range declared {
				if _, exists := inSources[name]; exists {
					return none, errors.New("external source also listed in mixed in-package variant")
				}
			}
		}
	}
	if role == mixedExternalTest {
		file, dep := expected.InPackageTestFile, expected.InPackageDependency
		if len(ordinary.GoFiles) == 0 || internal.ForTest != name ||
			!slices.Contains(main.Imports, inVariant) || !slices.Contains(compiled.Imports, inVariant) ||
			!slices.Contains(ordinary.TestGoFiles, file) || !slices.Contains(internal.GoFiles, file) ||
			!slices.Contains(ordinary.TestImports, dep) || slices.Contains(ordinary.Imports, dep) ||
			slices.Contains(ordinary.TestImports, expected.Dependency) ||
			!resolvedStandardImport(internal, rows[dep], expected.GoRoot, dep) ||
			slices.Contains(internal.Imports, expected.Dependency) ||
			slices.Contains(compiled.Imports, dep) || slices.Contains(ordinary.XTestImports, dep) {
			return none, errors.New("expected separate in-package edge and mixed test-main linkage")
		}
	}
	if role == testOnlyExternalTest {
		if _, exists := rows[inVariant]; exists || slices.Contains(main.Imports, name) ||
			slices.Contains(main.Imports, inVariant) || slices.Contains(compiled.Imports, name) ||
			slices.Contains(compiled.Imports, inVariant) {
			return none, errors.New("unexpected ordinary or in-package link in test-only metadata")
		}
	}
	dependency := expected.Dependency
	testFiles, testImports := ordinary.TestGoFiles, ordinary.TestImports
	edgeError := "expected direct in-package test import edge not established"
	if external {
		if role == externalTest &&
			(len(ordinary.GoFiles) == 0 || len(ordinary.TestGoFiles) != 0 || len(ordinary.TestImports) !=
				0) {
			return none, errors.New("expected ordinary owner with external-only tests")
		}
		testFiles, testImports = ordinary.XTestGoFiles, ordinary.XTestImports
		edgeError = "expected direct external test import edge not established"
	}
	if compiled.ForTest != name || !slices.Contains(main.Imports, variant) ||
		!slices.Contains(testFiles, expected.TestFile) ||
		!slices.Contains(compiled.GoFiles, expected.TestFile) ||
		!slices.Contains(testImports, dependency) ||
		slices.Contains(ordinary.Imports, dependency) ||
		!resolvedStandardImport(compiled, rows[dependency], expected.GoRoot, dependency) {
		return none, errors.New(edgeError)
	}
	return VerifiedEdge{Package: name, TestVariant: variant, Dependency: dependency}, nil
}

func sourceNameSet(groups ...[]string) (map[string]struct{}, bool) {
	names := make(map[string]struct{})
	for _, group := range groups {
		for _, name := range group {
			if _, duplicate := names[name]; duplicate ||
				path.Base(name) != name || !importName(name) || !strings.HasSuffix(name, ".go") {
				return nil, false
			}
			names[name] = struct{}{}
		}
	}
	return names, true
}

func resolvedStandardImport(from, resolved listedPackage, goRoot, dependency string) bool {
	return slices.Contains(from.Imports, dependency) && slices.Contains(from.Deps, dependency) &&
		resolved.Standard && resolved.Module == nil && len(resolved.GoFiles) != 0 &&
		resolved.Dir == path.Join(goRoot, "src", dependency)
}

func pinned(raw []byte, want string, limit int) bool {
	return len(raw) > 0 && len(raw) <= limit && digest.MatchString(want) &&
		fmt.Sprintf("%x", sha256.Sum256(raw)) == want
}

func exactKeys(raw []byte, fields []string) bool {
	var obj map[string]json.RawMessage
	if strictjson.Decode(raw, &obj, strictjson.DefaultLimits()) != nil || obj == nil {
		return false
	}
	for key := range obj {
		if !slices.Contains(fields, key) {
			return false
		}
	}
	if module := obj["Module"]; module != nil &&
		!exactKeys(module, strings.Fields("Path Main Dir GoMod GoVersion Version Replace")) {
		return false
	}
	return true
}

func importName(label string) bool {
	return importPath.MatchString(label) && path.Clean(label) == label
}

func testFileName(label string) bool {
	return path.Base(label) == label && importName(label) && strings.HasSuffix(label, "_test.go")
}

func absoluteLabel(label string) bool {
	return path.IsAbs(label) && path.Clean(label) == label && !strings.ContainsAny(label, "\x00\r\n")
}

func selectedSettings(raw []byte, goRoot string) bool {
	text, ok := strings.CutSuffix(string(raw), "\n")
	if !ok || strings.ContainsAny(text, "\x00\r") {
		return false
	}
	settings := make(map[string]string)
	for line := range strings.SplitSeq(text, "\n") {
		key, value, found := strings.Cut(line, "=")
		if !found || key == "" {
			return false
		}
		if _, duplicate := settings[key]; duplicate {
			return false
		}
		settings[key] = value
	}
	for key, want := range map[string]string{
		"GOROOT": goRoot, "GOOS": "linux", "GOARCH": "amd64", "GOAMD64": "v1", "CGO_ENABLED": "0",
		"GOWORK": "off", "GOTOOLCHAIN": "local", "GOENV": "off", "GOPROXY": "off",
		"GOSUMDB": "off", "GOVCS": "*:off", "GOFLAGS": "-mod=readonly", "GOEXPERIMENT": "nodwarf5",
	} {
		if settings[key] != want {
			return false
		}
	}
	return true
}
