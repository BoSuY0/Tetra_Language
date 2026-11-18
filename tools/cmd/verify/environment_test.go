package main

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/envpolicy"
)

func TestJobEnvironmentPolicyMatchesRecorder(t *testing.T) {
	paths := []string{filepath.Join("..", "..", "internal", "verify", "envpolicy", "policy.go"),
		filepath.Join("..", "..", "..", "compiler", "internal", "entryledger", "environment.go")}
	var sets []map[string]bool
	var functions []map[string]string
	for _, path := range paths {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		var names map[string]bool
		funcs := map[string]string{}
		for _, declaration := range file.Decls {
			switch declaration := declaration.(type) {
			case *ast.GenDecl:
				for _, spec := range declaration.Specs {
					value, ok := spec.(*ast.ValueSpec)
					if !ok || len(value.Names) != 1 || value.Names[0].Name != "environmentNames" {
						continue
					}
					call, ok := value.Values[0].(*ast.CallExpr)
					if !ok || len(call.Args) != 1 {
						t.Fatalf("invalid policy declaration in %s", path)
					}
					literal, ok := call.Args[0].(*ast.BasicLit)
					if !ok {
						t.Fatalf("policy is not a literal in %s", path)
					}
					list, err := strconv.Unquote(literal.Value)
					if err != nil {
						t.Fatal(err)
					}
					names = map[string]bool{}
					for _, name := range strings.Fields(list) {
						names[name] = true
					}
				}
			case *ast.FuncDecl:
				if declaration.Name.Name == "makeNameSet" ||
					declaration.Name.Name == "EnvironmentAllowed" {
					var out bytes.Buffer
					if err := format.Node(&out, fset, declaration); err != nil {
						t.Fatal(err)
					}
					funcs[declaration.Name.Name] = out.String()
				}
			}
		}
		if names == nil || len(funcs) != 2 {
			t.Fatalf("missing environment policy in %s", path)
		}
		sets = append(sets, names)
		functions = append(functions, funcs)
	}
	if !reflect.DeepEqual(sets[0], sets[1]) || !reflect.DeepEqual(functions[0], functions[1]) {
		t.Fatal("runner environment policy differs from recorder")
	}
}

func TestJobEnvironmentExcludesSecretsAndGuardVariables(t *testing.T) {
	for name, value := range map[string]string{
		"PATH": "/usr/bin:/bin", "LANG": "C", "LC_ALL": "C", "GOPATH": "/test/go",
		"TETRA_MEMORY_SOAK_TIER": "light", "TETRA_UNKNOWN_TOKEN": "secret",
		"AWS_SECRET_ACCESS_KEY": "secret", "HEAVY_SLOTS": "4", "W3_SESSION": "caller",
		"TETRA_TEST_ENTRY_LEDGER": "/outside/ledger", "TETRA_TEST_ENTRY_TEST": "foreign",
	} {
		t.Setenv(name, value)
	}
	root := t.TempDir()
	if err := prepareJobHome(root); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, item := range jobEnvironment(root, 2) {
		name, value, ok := strings.Cut(item, "=")
		if !ok || !envpolicy.EnvironmentAllowed(name) {
			t.Fatalf("unallowed variable %q", item)
		}
		values[name] = value
	}
	for _, name := range []string{"AWS_SECRET_ACCESS_KEY", "TETRA_UNKNOWN_TOKEN", "HEAVY_SLOTS",
		"W3_SESSION", "TEST_TELEMETRY_DIR", "TETRA_TEST_ENTRY_LEDGER", "TETRA_TEST_ENTRY_TEST"} {
		if _, ok := values[name]; ok {
			t.Fatalf("unexpected variable %s", name)
		}
	}
	if values["TETRA_MEMORY_SOAK_TIER"] != "light" || values["LC_ALL"] != "C" ||
		values["GOPATH"] != "/test/go" || values["HOME"] != jobHome(root) ||
		values["PWD"] != filepath.Join(root, ".cache", "v", "2") {
		t.Fatalf("unexpected sanitized environment: %+v", values)
	}
	mode, err := os.ReadFile(filepath.Join(jobHome(root), ".config", "go", "telemetry", "mode"))
	if err != nil || string(mode) != "off\n" {
		t.Fatalf("private telemetry mode: %q %v", mode, err)
	}
}
