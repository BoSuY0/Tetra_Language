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

func TestActorRelationGeneratedArtifactsV1(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	inputs, err := loadAuthorityInputsV1(root)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := generateArtifactsV1(inputs)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(artifacts.RuntimeABI, []byte(
		"ActorRelationsPhysicalABISHA256V1",
	)) || !bytes.Contains(artifacts.RuntimeABI, []byte(
		"ValidRelationTransitionV1",
	)) || !bytes.Contains(artifacts.RuntimeABI, []byte(
		"ValidateSystemEventV1",
	)) {
		t.Fatal("generated relation runtime ABI omits its digest or validators")
	}
	var contract struct {
		Active  string         `json:"active_physical_abi_sha256"`
		Records []recordSpecV1 `json:"records"`
		Schema  string         `json:"schema"`
	}
	if err := json.Unmarshal(artifacts.Schema, &contract); err != nil {
		t.Fatal(err)
	}
	canonical, err := strictjson.Canonicalize(artifacts.Schema)
	if err != nil || !bytes.Equal(canonical, artifacts.Schema) {
		t.Fatalf("generated schema is not RFC 8785 canonical: %v", err)
	}
	if contract.Schema != "tetra.actor.system-message-schema.v1" ||
		contract.Active != relationActiveSHA256V1 ||
		len(contract.Records) != len(recordSpecsV1) {
		t.Fatalf("generated system-message contract = %#v", contract)
	}
	for _, record := range contract.Records {
		var next uint64
		for _, field := range record.Fields {
			if field.Offset != next || field.Size == 0 {
				t.Fatalf("%s field %s starts at %d, want %d", record.Name, field.Name, field.Offset, next)
			}
			next += field.Size
		}
		if next != record.Size {
			t.Fatalf("%s fields end at %d, want %d", record.Name, next, record.Size)
		}
	}
}

func TestActorRelationGeneratorRejectsStaleAuthorityV1(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	inputs, err := loadAuthorityInputsV1(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*authorityInputsV1){
		func(value *authorityInputsV1) {
			value.Relations = bytes.Replace(
				value.Relations,
				[]byte("relation_handle|size=8"),
				[]byte("relation_handle|size=9"),
				1,
			)
		},
		func(value *authorityInputsV1) {
			value.Successor = bytes.Replace(
				value.Successor,
				[]byte(relationActiveSHA256V1),
				[]byte(strings.Repeat("0", 64)),
				1,
			)
		},
	} {
		stale := inputs
		mutate(&stale)
		if _, err := generateArtifactsV1(stale); err == nil {
			t.Fatal("generator accepted stale relation authority")
		}
	}
}

func TestActorRelationGeneratedRepositoryArtifactsCurrentV1(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	inputs, err := loadAuthorityInputsV1(root)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := generateArtifactsV1(inputs)
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		path string
		want []byte
	}{
		{
			filepath.Join(root, "compiler/internal/runtimeabi/actor_relations_v1.go"),
			artifacts.RuntimeABI,
		},
		{
			filepath.Join(root, "docs/contracts/actors/system-message-schema.v1.json"),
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
