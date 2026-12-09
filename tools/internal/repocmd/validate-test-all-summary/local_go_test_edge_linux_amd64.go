package command

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/sys/unix"
	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/gotestedge"
)

var localGoEdgeImport = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_./-]*$")
var localGoEdgeGitOID = regexp.MustCompile("^[0-9a-f]{40}$")

func runLocalGoTestEdge(args []string, out, diagnostic io.Writer) int {
	const usage = "usage: validate-test-all-summary read-local-go-test-edge " +
		"--role in-package|external-only|mixed-external|test-only-external|test-only-in-package-module " +
		"--owner-root ABS_DIR --expected-scope ABS_FILE --scope-sha256 SHA256"
	opts := map[string]string{"--role": "", "--owner-root": "", "--expected-scope": "",
		"--scope-sha256": ""}
	if len(args) != 2*len(opts) {
		fmt.Fprintln(diagnostic, usage)
		return 2
	}
	for i := 0; i < len(args); i += 2 {
		previous, known := opts[args[i]]
		if !known || previous != "" || args[i+1] == "" || len(args[i+1]) > 4096 {
			fmt.Fprintln(diagnostic, usage)
			return 2
		}
		opts[args[i]] = args[i+1]
	}
	role := opts["--role"]
	var verify func([]byte, string, gotestedge.Evidence) (gotestedge.VerifiedEdge, error)
	var scopeRole string
	switch role {
	case "in-package":
		verify = gotestedge.Verify
	case "external-only":
		verify, scopeRole = gotestedge.VerifyExternal, "external-test"
	case "mixed-external":
		verify, scopeRole = gotestedge.VerifyMixedExternal, "mixed-external-test"
	case "test-only-external":
		verify, scopeRole = gotestedge.VerifyTestOnlyExternal, "test-only-external-test"
	case moduleEdgeRole:
	default:
		fmt.Fprintln(diagnostic, usage)
		return 2
	}
	ownerPath, scopePath, scopeSHA := opts["--owner-root"], opts["--expected-scope"],
		opts["--scope-sha256"]
	if !validProtectedOwnerPath(ownerPath) || !validProtectedOwnerPath(scopePath) ||
		!protectedSHA256(scopeSHA) || protectedOwnerContains(ownerPath, scopePath) {
		fmt.Fprintln(diagnostic, usage)
		return 2
	}
	if role == moduleEdgeRole {
		return readLocalModuleTestEdge(ownerPath, scopePath, scopeSHA, out, diagnostic)
	}
	raw, pins, ok := readLocalGoEdgeScope(scopePath, scopeSHA, scopeRole)
	if !ok {
		fmt.Fprintln(diagnostic, "Go test edge unavailable: independent scope is absent or invalid")
		return 2
	}
	owner, err := openLocalDirectNamedGoDir(unix.AT_FDCWD, ownerPath, true)
	if err != nil {
		fmt.Fprintln(diagnostic,
			"Go test edge unavailable: evidence root is not a private owner directory")
		return 2
	}
	defer unix.Close(owner)
	var captured gotestedge.Evidence
	for _, record := range []struct {
		name  string
		limit int64
		pin   string
		into  *[]byte
	}{
		{"metadata.argv", 4096, pins["argv_sha256"], &captured.Argv},
		{"metadata.settings", 16 << 10, pins["settings_sha256"], &captured.Settings},
		{"metadata.exit", 2, "", &captured.Exit},
		{"metadata.stderr", 0, "", &captured.Stderr},
		{"package-closure.jsonl", 512 << 10, pins["stdout_sha256"], &captured.Stdout},
	} {
		data, err := readLocalDirectNamedGoLeaf(owner, record.name, record.limit)
		if err != nil || (record.pin != "" && (len(data) == 0 || providerWitnessDigest(data) !=
			record.pin)) ||
			(record.name == "metadata.exit" && string(data) != "0\n") {
			fmt.Fprintln(diagnostic,
				"Go test edge unavailable: retained metadata, digest, or recorded exit does not match")
			return 2
		}
		*record.into = data
	}
	edge, err := verify(raw, scopeSHA, captured)
	if err != nil {
		fmt.Fprintln(diagnostic,
			"Go test edge unavailable: scoped edge not verified from recorded metadata")
		return 2
	}
	report := struct {
		Role        string `json:"role"`
		Scope       string `json:"scope"`
		Status      string `json:"status"`
		Package     string `json:"package"`
		TestVariant string `json:"test_variant"`
		Dependency  string `json:"dependency"`
		ScopeSHA    string `json:"expected_scope_sha256"`
		ArgvSHA     string `json:"argv_sha256"`
		SettingsSHA string `json:"settings_sha256"`
		StdoutSHA   string `json:"stdout_sha256"`
	}{
		Role: role, Scope: "local-recorded-metadata-only", Status: "edge_verified",
		Package: edge.Package, TestVariant: edge.TestVariant, Dependency: edge.Dependency,
		ScopeSHA: scopeSHA, ArgvSHA: pins["argv_sha256"], SettingsSHA: pins["settings_sha256"],
		StdoutSHA: pins["stdout_sha256"],
	}
	if json.NewEncoder(out).Encode(report) != nil {
		fmt.Fprintln(diagnostic, "Go test edge result could not be written")
		return 2
	}
	return 0
}

func readLocalGoEdgeScope(path, sha, role string) ([]byte, map[string]string, bool) {
	fd, err := openLocalDirectNamedGoDir(unix.AT_FDCWD, filepath.Dir(path), false)
	if err != nil {
		return nil, nil, false
	}
	defer unix.Close(fd)
	const limit = 4096
	raw, err := readLocalDirectNamedGoLeaf(fd, filepath.Base(path), limit)
	if err != nil || providerWitnessDigest(raw) != sha {
		return nil, nil, false
	}
	var scope map[string]string
	limits := strictjson.Limits{MaxInputBytes: limit, MaxDepth: 2, MaxArrayItems: 1,
		MaxObjectKeys: 16, MaxValues: 20, MaxStringBytes: limit}
	if strictjson.Decode(raw, &scope, limits) != nil {
		return nil, nil, false
	}
	fields :=
		"module module_dir target test_file dependency go_root argv_sha256 settings_sha256 stdout_sha256"
	if role == "" {
		fields += " subject_commit subject_tree test_source_blob"
		for _, key := range []string{"subject_commit", "subject_tree", "test_source_blob"} {
			if !localGoEdgeGitOID.MatchString(scope[key]) {
				return nil, nil, false
			}
		}
	} else {
		fields += " edge_role source_manifest_sha256"
		if scope["edge_role"] != role || !protectedSHA256(scope["source_manifest_sha256"]) {
			return nil, nil, false
		}
	}
	if role == "mixed-external-test" {
		fields += " in_package_test_file in_package_dependency"
		if !localGoEdgeTestFile(scope["in_package_test_file"]) ||
			scope["in_package_test_file"] == scope["test_file"] ||
			!localGoEdgeImportPath(scope["in_package_dependency"]) ||
			scope["in_package_dependency"] == scope["dependency"] {
			return nil, nil, false
		}
	}
	keys := strings.Fields(fields)
	if len(scope) != len(keys) {
		return nil, nil, false
	}
	for _, key := range keys {
		if scope[key] == "" || (strings.HasSuffix(key, "_sha256") && !protectedSHA256(scope[key])) {
			return nil, nil, false
		}
	}
	for _, key := range []string{"module_dir", "go_root"} {
		label := scope[key]
		if !filepath.IsAbs(label) || filepath.Clean(label) != label || strings.ContainsAny(label,
			"\x00\r\n") {
			return nil, nil, false
		}
	}
	target, prefixed := strings.CutPrefix(scope["target"], "./")
	if !prefixed || !localGoEdgeImportPath(target) || !localGoEdgeImportPath(scope["module"]) ||
		!localGoEdgeImportPath(scope["dependency"]) || !localGoEdgeTestFile(scope["test_file"]) {
		return nil, nil, false
	}
	return raw, scope, true
}

func localGoEdgeImportPath(label string) bool {
	return localGoEdgeImport.MatchString(label) && filepath.Clean(label) == label
}

func localGoEdgeTestFile(label string) bool {
	return filepath.Base(label) == label && localGoEdgeImportPath(label) && strings.HasSuffix(label,
		"_test.go")
}
