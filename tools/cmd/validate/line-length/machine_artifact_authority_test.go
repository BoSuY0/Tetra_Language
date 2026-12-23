package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/releasefixture"
)

func machineArtifactRepoRoot(t *testing.T) string {
	t.Helper()
	return releasefixture.Root(t, "authority")
}

func TestMachineArtifactAuthorityLoadsClosedMetadata(t *testing.T) {
	root := releasefixture.Root(t, "authority", "roadmap", "roadmap-proof", "machine")
	authority, err := loadMachineArtifactAuthority(root)
	if err != nil {
		t.Fatalf("load machine-artifact authority: %v", err)
	}
	if authority.Count() != 39 ||
		authority.RoleCount("RENDERER_OUTPUT") != 12 ||
		authority.RoleCount("VERSIONED_MACHINE_CONTRACT") != 20 ||
		authority.RoleCount("HISTORICAL_IMMUTABLE") != 7 {
		t.Fatalf("unexpected authority partition: %+v", authority.RoleCounts())
	}
	if err := authority.VerifyCurrentFiles(root); err != nil {
		t.Fatalf("verify current machine artifacts: %v", err)
	}
	if authority.IsRegisteredPath("tools/cmd/validate/line-length/main.go") {
		t.Fatal("ordinary Go source received machine-artifact authority")
	}
}

func TestMachineArtifactAuthorityActivatesOnlyVersionedV3Successor(t *testing.T) {
	root := machineArtifactRepoRoot(t)
	authority, err := loadMachineArtifactAuthority(root)
	if err != nil {
		t.Fatal(err)
	}
	v3Path := "docs/contracts/actors/remote-semantic-ir-causal-sources.v3.json"
	v4Path := "docs/contracts/actors/remote-semantic-ir-causal-sources.v4.json"
	v5Path := "docs/contracts/actors/remote-semantic-ir-causal-sources.v5.json"
	v3, ok := authority.byPath[v3Path]
	if !ok || v3.Role != "VERSIONED_MACHINE_CONTRACT" {
		t.Fatalf("V3 is not immutable history: %+v", v3)
	}
	v4, ok := authority.byPath[v4Path]
	if !ok || v4.Role != "VERSIONED_MACHINE_CONTRACT" {
		t.Fatalf("V4 is not immutable history: %+v", v4)
	}
	v5, ok := authority.byPath[v5Path]
	if !ok || v5.Role != "VERSIONED_MACHINE_CONTRACT" ||
		v5.ContentContractID != "tetra.actor.remote-semantic-ir-causal-sources.v5" {
		t.Fatalf("V5 is not the active versioned contract: %+v", v5)
	}
	v1Schema, err := os.ReadFile(filepath.Join(
		root, "docs/contracts/release/v1-line-length-machine-artifacts.v1.schema.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	v1Instance, err := os.ReadFile(filepath.Join(
		root, "docs/contracts/release/v1-line-length-machine-artifacts.v1.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeMachineArtifactAuthorityMetadata(v1Schema, v1Instance); err == nil {
		t.Fatal("historical V1 authority was accepted as active")
	}
	v2Schema, err := os.ReadFile(filepath.Join(
		root, "docs/contracts/release/v1-line-length-machine-artifacts.v2.schema.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	v2Instance, err := os.ReadFile(filepath.Join(
		root, "docs/contracts/release/v1-line-length-machine-artifacts.v2.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeMachineArtifactAuthorityMetadata(v2Schema, v2Instance); err == nil {
		t.Fatal("historical V2 authority was accepted as active")
	}
	observed := make([]machineArtifactSnapshotRow, 0, authority.Count())
	for _, row := range authority.Rows() {
		observed = append(observed, machineArtifactSnapshotRow{
			Path: row.Path, SHA256: row.FileSHA256, Bytes: row.Bytes,
		})
	}
	withoutV5 := make([]machineArtifactSnapshotRow, 0, len(observed)-1)
	for _, row := range observed {
		if row.Path != v5Path {
			withoutV5 = append(withoutV5, row)
		}
	}
	if err := authority.VerifySnapshot([]string{"docs", "tools"}, withoutV5); err == nil {
		t.Fatal("V5 omission was accepted")
	}
	rollback := append([]machineArtifactSnapshotRow{}, observed...)
	for index := range rollback {
		if rollback[index].Path == v5Path {
			rollback[index].SHA256 = v4.FileSHA256
			rollback[index].Bytes = v4.Bytes
		}
	}
	if err := authority.VerifySnapshot([]string{"docs", "tools"}, rollback); err == nil {
		t.Fatal("V5-to-V4 rollback substitution was accepted")
	}
}

func TestMachineArtifactAuthorityAllowsOnlyExactCompletedDigest(t *testing.T) {
	root := machineArtifactRepoRoot(t)
	authority, err := loadMachineArtifactAuthority(root)
	if err != nil {
		t.Fatal(err)
	}
	row := authority.Rows()[0]
	if !authority.Allows(row.Path, row.FileSHA256, row.Bytes) {
		t.Fatal("exact file digest was rejected")
	}
	if authority.Allows(row.Path+"x", row.FileSHA256, row.Bytes) ||
		authority.Allows(row.Path, strings.Repeat("0", 64), row.Bytes) ||
		authority.Allows(row.Path, row.FileSHA256, row.Bytes+1) {
		t.Fatal("substituted file metadata received authority")
	}
}

func TestMachineArtifactAuthorityRequiresCompleteSelectedRootSet(t *testing.T) {
	root := machineArtifactRepoRoot(t)
	authority, err := loadMachineArtifactAuthority(root)
	if err != nil {
		t.Fatal(err)
	}
	observed := make([]machineArtifactSnapshotRow, 0, authority.Count())
	for _, row := range authority.Rows() {
		observed = append(observed, machineArtifactSnapshotRow{
			Path: row.Path, SHA256: row.FileSHA256, Bytes: row.Bytes,
		})
	}
	if err := authority.VerifySnapshot([]string{"docs", "tools"}, observed); err != nil {
		t.Fatalf("verify complete selected-root set: %v", err)
	}
	if err := authority.VerifySnapshot(
		[]string{"docs", "tools"},
		observed[:len(observed)-1],
	); err == nil {
		t.Fatal("deleted selected-root row was accepted")
	}
	duplicate := append(append([]machineArtifactSnapshotRow{}, observed...), observed[0])
	if err := authority.VerifySnapshot([]string{"docs", "tools"}, duplicate); err == nil {
		t.Fatal("duplicate selected-root row was accepted")
	}
	extra := append(append([]machineArtifactSnapshotRow{}, observed...),
		machineArtifactSnapshotRow{
			Path: "docs/not-registered.json", SHA256: strings.Repeat("0", 64), Bytes: 1,
		})
	if err := authority.VerifySnapshot([]string{"docs", "tools"}, extra); err == nil {
		t.Fatal("extra selected-root row was accepted")
	}
	mutated := append([]machineArtifactSnapshotRow{}, observed...)
	mutated[0].SHA256 = strings.Repeat("0", 64)
	if err := authority.VerifySnapshot([]string{"docs", "tools"}, mutated); err == nil {
		t.Fatal("digest substitution was accepted")
	}
	if err := authority.VerifySnapshot([]string{"docs/*"}, nil); err == nil {
		t.Fatal("wildcard selected root was accepted")
	}
}

func TestMachineArtifactMetadataDecodeNeedsNoSourceBytes(t *testing.T) {
	root := machineArtifactRepoRoot(t)
	schemaRaw, err := os.ReadFile(filepath.Join(root, machineArtifactSchemaPath))
	if err != nil {
		t.Fatal(err)
	}
	instanceRaw, err := os.ReadFile(filepath.Join(root, machineArtifactInstancePath))
	if err != nil {
		t.Fatal(err)
	}
	authority, err := decodeMachineArtifactAuthorityMetadata(schemaRaw, instanceRaw)
	if err != nil || authority.Count() != 39 {
		t.Fatalf("decode metadata: count=%d err=%v", authority.Count(), err)
	}
	wrongSchema := append([]byte{}, schemaRaw...)
	wrongSchema[0] ^= 1
	if _, err := decodeMachineArtifactAuthorityMetadata(wrongSchema, instanceRaw); err == nil {
		t.Fatal("schema substitution was accepted")
	}
	wrongInstance := append([]byte{}, instanceRaw...)
	wrongInstance[len(wrongInstance)-1] ^= 1
	if _, err := decodeMachineArtifactAuthorityMetadata(schemaRaw, wrongInstance); err == nil {
		t.Fatal("instance substitution was accepted")
	}
}
