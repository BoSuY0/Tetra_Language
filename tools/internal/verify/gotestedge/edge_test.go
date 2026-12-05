package gotestedge

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type edgeFixture struct {
	scope []byte
	pin   string
	good  Evidence
	edge  VerifiedEdge
}

var testFixture = newTestFixture()

func TestVerifyScopedTestEdge(t *testing.T) {
	f := testFixture
	got, err := Verify(f.scope, f.pin, f.good)
	if err != nil || got != f.edge {
		t.Fatalf("checked edge = %+v, %v; want %+v", got, err, f.edge)
	}
	t.Logf("verified scoped edge: %s -> %s", got.TestVariant, got.Dependency)
	var ordinary scope
	if err := json.Unmarshal(f.scope, &ordinary); err != nil {
		t.Fatal(err)
	}
	plain := f.good
	decoder := json.NewDecoder(bytes.NewReader(plain.Stdout))
	for {
		var raw json.RawMessage
		var row listedPackage
		if err := decoder.Decode(&raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		if row.ImportPath == f.edge.Package {
			plain.Stdout = raw
			break
		}
	}
	ordinary.StdoutSHA256 = hash(plain.Stdout)
	plainScope, err := json.Marshal(ordinary)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Verify(plainScope, hash(plainScope), plain); err == nil || got != (VerifiedEdge{}) {
		t.Fatalf("ordinary-only metadata established an edge: %+v, %v", got, err)
	}
	t.Log("ordinary-only metadata withheld despite matching pins and test filenames")
}

func newTestFixture() edgeFixture {
	const root, pkg, dependency = "/subject", "example.test/source/pkg", "math/rand"
	const goRoot = "/toolchain"
	variant := pkg + " [" + pkg + ".test]"
	module := map[string]any{"Path": "example.test/source", "Main": true, "Dir": root,
		"GoMod": root + "/go.mod"}
	owner := map[string]any{"ImportPath": pkg, "Dir": root + "/pkg", "Module": module,
		"GoFiles": []string{"pkg.go"}, "TestGoFiles": []string{"pkg_test.go"}, "TestImports": []string{
			dependency}}
	compiled := map[string]any{"ImportPath": variant, "ForTest": pkg, "Dir": root + "/pkg",
		"Module":  module,
		"GoFiles": []string{"pkg.go", "pkg_test.go"}, "Imports": []string{dependency},
		"Deps": []string{dependency}}
	main := map[string]any{"ImportPath": pkg + ".test", "Dir": root + "/pkg", "Module": module,
		"Imports": []string{variant}, "Deps": []string{variant, dependency}}
	resolved := map[string]any{"ImportPath": dependency, "Dir": goRoot + "/src/" + dependency,
		"Standard": true, "GoFiles": []string{"rand.go"}}
	var stdout bytes.Buffer
	for _, row := range []map[string]any{owner, compiled, main, resolved} {
		if err := json.NewEncoder(&stdout).Encode(row); err != nil {
			panic(err)
		}
	}
	capture := Evidence{
		Argv: []byte(goRoot + "/bin/go\nlist\n-mod=readonly\n-deps\n-test\n" + listingFields +
			"\n./pkg\n"),
		Settings: []byte("GOROOT=" + goRoot + "\nGOOS=linux\nGOARCH=amd64\nGOAMD64=v1\nCGO_ENABLED=0\n" +
			"GOWORK=off\nGOTOOLCHAIN=local\nGOENV=off\nGOPROXY=off\nGOSUMDB=off\nGOVCS=*:off\n" +
			"GOFLAGS=-mod=readonly\nGOEXPERIMENT=nodwarf5\n"),
		Stdout: stdout.Bytes(), Exit: []byte("0\n"),
	}
	oid := strings.Repeat("a", 40)
	data, err := json.Marshal(scope{
		SubjectCommit: oid, SubjectTree: oid, TestSourceBlob: oid, Module: "example.test/source",
		ModuleDir: root,
		Target:    "./pkg", TestFile: "pkg_test.go", Dependency: dependency, GoRoot: goRoot,
		ArgvSHA256:     hash(capture.Argv),
		SettingsSHA256: hash(capture.Settings), StdoutSHA256: hash(capture.Stdout),
	})
	if err != nil {
		panic(err)
	}
	return edgeFixture{data, hash(data), capture, VerifiedEdge{pkg, variant, dependency}}
}

func hash(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
