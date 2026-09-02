package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/internal/strictjson"
)

func TestSupervisorABIGeneratedArtifactsV1(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	inputs, err := loadSupervisorAuthorityV1(root)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := generateSupervisorArtifactsV1(inputs)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{
		"SupervisorFactoryRegistryHeaderV1",
		"SupervisorFactoryInvocationV1",
		"SupervisorFactoryResultV1",
		"SupervisorSpecHeaderV1",
		"SupervisorChildSpecV1",
		"SupervisorRuntimeV1",
	} {
		if !bytes.Contains(artifacts.RuntimeABI, []byte(marker)) {
			t.Fatalf("generated runtime ABI omits %s", marker)
		}
	}
	for _, marker := range []string{
		"__tetra_supervisor_factory_dispatch_v1",
		"__tetra_supervisor_factory_drop_v1",
		"DirectRel32",
	} {
		if !bytes.Contains(artifacts.Dispatch, []byte(marker)) {
			t.Fatalf("generated dispatch source omits %s", marker)
		}
	}
	canonical, err := strictjson.Canonicalize(artifacts.Schema)
	if err != nil || !bytes.Equal(canonical, artifacts.Schema) {
		t.Fatalf("generated schema is not canonical: %v", err)
	}
	var schema struct {
		Schema       string         `json:"schema"`
		ActiveDigest string         `json:"active_physical_abi_sha256"`
		Records      []recordSpecV1 `json:"records"`
	}
	if err := json.Unmarshal(artifacts.Schema, &schema); err != nil {
		t.Fatal(err)
	}
	if schema.Schema != supervisorRegistrySchemaV1 ||
		schema.ActiveDigest != supervisorActiveSHA256V1 || len(schema.Records) != 9 {
		t.Fatalf("generated supervisor schema = %#v", schema)
	}
	for _, record := range schema.Records {
		var end uint64
		for _, field := range record.Fields {
			if field.Offset != end || field.Size == 0 {
				t.Fatalf("%s field %s begins at %d, want %d", record.Name, field.Name, field.Offset, end)
			}
			end += field.Size
		}
		if end != record.Size {
			t.Fatalf("%s fields end at %d, want %d", record.Name, end, record.Size)
		}
	}
}

func TestSupervisorABIGeneratorRejectsStaleAuthorityV1(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	inputs, err := loadSupervisorAuthorityV1(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*supervisorAuthorityInputsV1){
		func(value *supervisorAuthorityInputsV1) {
			value.Factory = bytes.Replace(
				value.Factory,
				[]byte("registry_header|size=192"),
				[]byte("registry_header|size=193"),
				1,
			)
		},
		func(value *supervisorAuthorityInputsV1) {
			value.Successor = bytes.Replace(
				value.Successor,
				[]byte(supervisorActiveSHA256V1),
				[]byte(strings.Repeat("0", 64)),
				1,
			)
		},
	} {
		stale := inputs
		mutate(&stale)
		if _, err := generateSupervisorArtifactsV1(stale); err == nil {
			t.Fatal("generator accepted stale supervisor authority")
		}
	}
}

func TestSupervisorABIGeneratedRepositoryArtifactsCurrentV1(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	inputs, err := loadSupervisorAuthorityV1(root)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := generateSupervisorArtifactsV1(inputs)
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		path string
		want []byte
	}{
		{
			filepath.Join(
				root,
				"compiler/internal/runtimeabi/supervisor_factory_registry_v1.go",
			),
			artifacts.RuntimeABI,
		},
		{
			filepath.Join(
				root,
				"compiler/internal/buildruntime/actors/supervisor_factory_dispatch_linux_x64.go",
			),
			artifacts.Dispatch,
		},
		{
			filepath.Join(
				root,
				"docs/contracts/actors/supervisor-factory-registry.v1.json",
			),
			artifacts.Schema,
		},
	}
	for _, check := range checks {
		got, readErr := os.ReadFile(check.path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if !bytes.Equal(got, check.want) {
			t.Fatalf("generated artifact %s is stale", check.path)
		}
	}
}
