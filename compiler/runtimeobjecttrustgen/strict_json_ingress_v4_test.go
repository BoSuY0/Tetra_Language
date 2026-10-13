package runtimeobjecttrustgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func legacyStandaloneStaticStreamV4[T any](t *testing.T, raw []byte) []T {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var values []T
	for {
		var value T
		if err := decoder.Decode(&value); err != nil {
			if err == io.EOF {
				return values
			}
			t.Fatalf("valid legacy stream: %v", err)
		}
		values = append(values, value)
	}
}

func marshalStandaloneStaticIngressV4(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestStandaloneStaticModulesStrictJSONIngressV4(t *testing.T) {
	root := t.TempDir()
	expected := map[string]string{"tetra_language": root}
	main := marshalStandaloneStaticIngressV4(t, map[string]any{
		"Path": "tetra_language", "Dir": root, "Main": true,
		"GoMod": filepath.Join(root, "go.mod"), "GoVersion": "1.26.0",
		"Query": `quoted } and " brace`, "Indirect": false,
	})
	external := marshalStandaloneStaticIngressV4(t, map[string]any{
		"Path": standaloneStaticModulePathV2, "Version": standaloneStaticModuleVersionV2,
		"GoMod": "/cache/xarch.mod", "GoVersion": "1.25.0", "Indirect": true,
		"Time": "2026-09-01T00:00:00Z", "GoModSum": "h1:opaque", "Sum": "h1:opaque",
		"Origin": map[string]any{"VCS": "git", "Hash": "opaque"}, "Reuse": false,
	})
	for _, separator := range []string{"\n\t ", ""} {
		valid := append(append(bytes.Clone(main), []byte(separator)...), external...)
		got, err := decodeStandaloneStaticModulesV2(valid, expected)
		want := legacyStandaloneStaticStreamV4[goListModuleV2](t, valid)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("valid module facts changed: got %#v, want %#v: %v", got, want, err)
		}
	}
	valid := append(append(bytes.Clone(main), '\n'), external...)
	for _, test := range []struct {
		name string
		raw  []byte
	}{
		{"duplicate-key", bytes.Replace(valid, []byte(`"Path":`),
			[]byte(`"Path":"tetra_language","Path":`), 1)},
		{"unknown-field", append([]byte(`{"UnknownIngressField":true,`), valid[1:]...)},
		{"trailing-value", append(bytes.Clone(valid), []byte(" 42")...)},
		{"truncated-object", bytes.Clone(valid[:len(valid)-1])},
		{"invalid-scalar", bytes.Replace(valid, []byte(`"1.26.0"`), []byte(`"\ud800"`), 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodeStandaloneStaticModulesV2(valid, expected); err != nil {
				t.Fatalf("unchanged module control refused: %v", err)
			}
			_, err := decodeStandaloneStaticModulesV2(test.raw, expected)
			if err == nil || !strings.HasPrefix(err.Error(),
				"standalone static V2: decode module graph:") {
				t.Fatalf("malformed module input did not refuse at strict ingress: %v", err)
			}
		})
	}
}

func TestStandaloneStaticPackagesStrictJSONIngressV4(t *testing.T) {
	root := t.TempDir()
	sources := map[string]struct {
		kind uint16
		raw  []byte
	}{
		"source.go": {1, []byte("package fixture\n")},
		"data.txt":  {3, []byte("embedded bytes\n")},
	}
	var wantRecords []SourceRecordV1
	for name, source := range sources {
		if err := os.WriteFile(filepath.Join(root, name), source.raw, 0600); err != nil {
			t.Fatal(err)
		}
		wantRecords = append(wantRecords, SourceRecordV1{
			Path: "repo/" + name, Kind: source.kind, Bytes: uint64(len(source.raw)),
			Digest: sha256.Sum256(source.raw),
		})
	}
	module := goListModuleV2{Path: "tetra_language", Dir: root,
		GoMod: filepath.Join(root, "go.mod"), Main: true}
	modules := map[string]goListModuleV2{module.Path: module}
	packageBytes := marshalStandaloneStaticIngressV4(t, map[string]any{
		"Dir": root, "ImportPath": "tetra_language/fixture", "Name": "fixture",
		"Module": map[string]any{"Path": module.Path, "Dir": root, "Main": true,
			"GoMod": module.GoMod, "GoVersion": "1.26.0"},
		"GoFiles": []string{"source.go"}, "EmbedFiles": []string{"data.txt"},
		"CgoFiles": []string{}, "SFiles": nil, "Match": []string{"./fixture"},
		"Doc": `quoted } and " brace`, "Imports": []string{"fmt"}, "Deps": []string{"fmt"},
		"DepOnly": true, "Stale": true, "StaleReason": "build cache",
		"IgnoredGoFiles": []string{"ignored.go"}, "EmbedPatterns": []string{"*.txt"},
	})
	standard := marshalStandaloneStaticIngressV4(t, map[string]any{
		"Dir": "/go/src/fmt", "ImportPath": "fmt", "Name": "fmt",
		"Goroot": true, "Standard": true, "GoFiles": nil, "Root": "/go",
	})
	for _, separator := range []string{"\n\t ", ""} {
		valid := append(append(bytes.Clone(packageBytes), []byte(separator)...), standard...)
		got, err := decodeStandaloneStaticPackageDocumentsV4(valid)
		want := legacyStandaloneStaticStreamV4[goListPackageV2](t, valid)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("valid package facts changed: got %#v, want %#v: %v", got, want, err)
		}
		records, err := standaloneStaticPackageRecordsV2(root, valid, modules, nil)
		if err != nil || !reflect.DeepEqual(records, standaloneStaticSortedRecordsV2(wantRecords)) {
			t.Fatalf("valid package source records changed: got %#v: %v", records, err)
		}
	}
	valid := append(append(bytes.Clone(packageBytes), '\n'), standard...)
	for _, test := range []struct {
		name string
		raw  []byte
	}{
		{"duplicate-key", bytes.Replace(valid, []byte(`"Name":`),
			[]byte(`"Name":"fixture","Name":`), 1)},
		{"unknown-package-field", append([]byte(`{"UnknownIngressField":true,`), valid[1:]...)},
		{"unknown-module-field", bytes.Replace(valid, []byte(`"Module":{`),
			[]byte(`"Module":{"UnknownIngressField":true,`), 1)},
		{"trailing-value", append(bytes.Clone(valid), []byte(" []")...)},
		{"truncated-object", bytes.Clone(valid[:len(valid)-1])},
		{"invalid-scalar", bytes.Replace(valid, []byte(`"fixture"`), []byte(`"\ud800"`), 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := standaloneStaticPackageRecordsV2(root, valid, modules, nil); err != nil {
				t.Fatalf("unchanged package control refused: %v", err)
			}
			_, err := standaloneStaticPackageRecordsV2(root, test.raw, modules, nil)
			if err == nil || !strings.HasPrefix(err.Error(), "standalone static V2: decode package:") {
				t.Fatalf("malformed package input did not refuse at strict ingress: %v", err)
			}
		})
	}
}

func TestRTMProjectionAuditSchemaStrictJSONIngressV4(t *testing.T) {
	valid := []byte(`"tetra.runtime-object-trust-manifest.standalone-static.v2"`)
	for _, raw := range [][]byte{valid, bytes.Replace(valid, []byte("tetra"),
		[]byte(`\u0074etra`), 1)} {
		var want string
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
		if got, err := decodeRTMProjectionAuditSchemaV4(raw); err != nil || got != want {
			t.Fatalf("valid schema changed: got %q, want %q: %v", got, want, err)
		}
	}
	for _, test := range []struct {
		name string
		raw  []byte
	}{
		{"trailing-document", append(bytes.Clone(valid), []byte(` "tail"`)...)},
		{"invalid-scalar", []byte(`"\ud800"`)},
		{"wrong-type", []byte(`{"schema":"unexpected"}`)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodeRTMProjectionAuditSchemaV4(valid); err != nil {
				t.Fatalf("unchanged schema control refused: %v", err)
			}
			if _, err := decodeRTMProjectionAuditSchemaV4(test.raw); err == nil {
				t.Fatal("malformed schema field accepted by strict ingress")
			}
		})
	}
}
