package releasefixture

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/internal/strictjson"
)

const historicalSchemaStorePath = "docs/contracts/release/archive/" +
	"v1-roadmap-historical-schema-store.v5.json"

const testAuthorityPublicationLockPath = ".workflow/" +
	"tetra-v1-roadmap-ultra-rearchitecture/.authority-publication.v1.lock"

var testAuthorityPublicationLockBytes = []byte("tetra.authority-publication-lock.v1\n")

func EnsureLock(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(testAuthorityPublicationLockPath))
	raw, err := os.ReadFile(path)
	if err == nil {
		if !bytes.Equal(raw, testAuthorityPublicationLockBytes) {
			t.Fatalf("authority publication lock bytes differ")
		}
		return
	}
	if !os.IsNotExist(err) {
		t.Fatalf("read authority publication lock: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create authority publication lock directory: %v", err)
	}
	if err := os.WriteFile(path, testAuthorityPublicationLockBytes, 0o600); err != nil {
		t.Fatalf("create authority publication lock: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Remove(path)
		_ = os.Remove(filepath.Dir(path))
		_ = os.Remove(filepath.Dir(filepath.Dir(path)))
	})
}

func roadmapManifest(t *testing.T, rootPath, relative string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(rootPath, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatalf("read %s: %v", relative, err)
	}
	return raw
}

// RoadmapStore rebuilds the filesystem-bound v5 store in a private root.
func RoadmapStore(t *testing.T) (string, []byte) {
	t.Helper()
	sourceRoot := Root(t, "roadmap")
	destinationRoot := t.TempDir()
	paths := []string{
		"docs/contracts/release/v1-roadmap-execution-kernel.v1.schema.json",
		"docs/contracts/release/v1-roadmap-execution-receipts.v1.schema.json",
		"docs/contracts/release/v1-roadmap-json-resolution.v1.schema.json",
		"docs/contracts/release/v1-roadmap-output-content-registry.v1.schema.json",
		"docs/contracts/release/v1-roadmap-proof-cases.v1.schema.json",
		"docs/contracts/release/v1-roadmap-proof-registry.v1.schema.json",
		"docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json",
		"docs/contracts/release/v1-roadmap-execution-receipts.v2.schema.json",
		"docs/contracts/release/v1-roadmap-json-resolution.v2.schema.json",
		"docs/contracts/release/v1-roadmap-output-content-registry.v2.schema.json",
		"docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json",
		"docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json",
		"docs/contracts/release/v1-roadmap-json-resolution.v1.json",
		"docs/contracts/release/v1-roadmap-json-resolution.v2.json",
		"docs/contracts/release/v1-roadmap-current-schema-store.v1.json",
		"docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v1.json",
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v2.json",
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v2.schema.json",
		"scripts/release/v1_0/build-roadmap-schema-closure-v4.py",
		"scripts/release/v1_0/build-roadmap-schema-closure-v5.py",
		"scripts/release/v1_0/build-roadmap-schema-closure-v3.py",
		"scripts/release/v1_0/roadmap_schema_stores_v2.py",
		"scripts/release/v1_0/build-roadmap-schema-closure-v2.py",
		"scripts/release/v1_0/p74_exact_draft202012_v1.py",
	}
	for _, relative := range paths {
		source := filepath.Join(sourceRoot, filepath.FromSlash(relative))
		destination := filepath.Join(destinationRoot, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			t.Fatalf("mkdir fixture: %v", err)
		}
		payload, err := os.ReadFile(source)
		if err != nil {
			t.Fatalf("read fixture input: %v", err)
		}
		mode := os.FileMode(0o644)
		if relative == "docs/contracts/release/archive/"+
			"v1-roadmap-historical-capture-receipt.v1.json" {
			mode = 0o444
		} else if relative == "docs/contracts/release/archive/"+
			"v1-roadmap-historical-schema-store.v2.json" {
			mode = 0o600
		}
		if err := os.WriteFile(destination, payload, mode); err != nil {
			t.Fatalf("write fixture input: %v", err)
		}
		if err := os.Chmod(destination, mode); err != nil {
			t.Fatal(err)
		}
	}
	EnsureLock(t, destinationRoot)
	lockPath := filepath.Join(
		destinationRoot,
		filepath.FromSlash(testAuthorityPublicationLockPath),
	)
	if err := os.Chmod(lockPath, 0o644); err != nil {
		t.Fatalf("set historical fixture lock mode: %v", err)
	}
	runBuilder := func(relative string) {
		t.Helper()
		builder := filepath.Join(destinationRoot, filepath.FromSlash(relative))
		command := exec.Command(
			"python3", "-B", builder, "--root", destinationRoot, "--write",
		)
		command.Dir = destinationRoot
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("materialize %s fixture: %v\n%s", relative, err, output)
		}
	}
	runBuilder("scripts/release/v1_0/build-roadmap-schema-closure-v3.py")
	dynamicReceipt := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v2.json",
	)
	dynamicManifest := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v3.json",
	)
	receiptDigest := sha256.Sum256(dynamicReceipt)
	manifestDigest := sha256.Sum256(dynamicManifest)
	v4Path := filepath.Join(
		destinationRoot,
		"scripts/release/v1_0/build-roadmap-schema-closure-v4.py",
	)
	v4Raw, err := os.ReadFile(v4Path)
	if err != nil {
		t.Fatal(err)
	}
	v4Raw = bytes.ReplaceAll(
		v4Raw,
		[]byte("c39900d20a186db74361210e803103ac04e08ff7cb2973011c9b9ed34b53e522"),
		[]byte(hex.EncodeToString(receiptDigest[:])),
	)
	v4Raw = bytes.ReplaceAll(
		v4Raw,
		[]byte("36f91061b0fb0d35f74f3b8f74d7cc1a0347dc51d9e95afe44e2392547aeb2fb"),
		[]byte(hex.EncodeToString(manifestDigest[:])),
	)
	if err := os.WriteFile(v4Path, v4Raw, 0o644); err != nil {
		t.Fatal(err)
	}
	runBuilder("scripts/release/v1_0/build-roadmap-schema-closure-v4.py")
	predecessorReceipt := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v3.json",
	)
	predecessorManifest := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v4.json",
	)
	var predecessorReceiptIdentity struct {
		CaptureReceiptID string `json:"capture_receipt_id"`
	}
	var predecessorManifestIdentity struct {
		StoreID string `json:"store_id"`
	}
	if err := strictjson.DecodeExtensible(
		predecessorReceipt, &predecessorReceiptIdentity, strictjson.DefaultLimits(),
	); err != nil {
		t.Fatal(err)
	}
	if err := strictjson.DecodeExtensible(
		predecessorManifest, &predecessorManifestIdentity, strictjson.DefaultLimits(),
	); err != nil {
		t.Fatal(err)
	}
	predecessorReceiptDigest := sha256.Sum256(predecessorReceipt)
	predecessorManifestDigest := sha256.Sum256(predecessorManifest)
	predecessorReceiptSchema := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v3.schema.json",
	)
	predecessorManifestSchema := roadmapManifest(
		t, destinationRoot,
		"docs/contracts/release/archive/v1-roadmap-historical-schema-store.v4.schema.json",
	)
	predecessorReceiptSchemaDigest := sha256.Sum256(predecessorReceiptSchema)
	predecessorManifestSchemaDigest := sha256.Sum256(predecessorManifestSchema)
	v5Path := filepath.Join(
		destinationRoot,
		"scripts/release/v1_0/build-roadmap-schema-closure-v5.py",
	)
	v5Raw, err := os.ReadFile(v5Path)
	if err != nil {
		t.Fatal(err)
	}
	replacements := []struct{ oldValue, newValue string }{
		{
			"12b3cccbffae2f016f0371817880ec4d" +
				"a0d8208027be54f23d373888aa31aaa8",
			hex.EncodeToString(predecessorReceiptSchemaDigest[:]),
		},
		{
			"a009a31d26da93955a1f27b4f422b51f" +
				"4fdef9bc2bf4ea3fb3d0a2c5f7dbba48",
			hex.EncodeToString(predecessorReceiptDigest[:]),
		},
		{
			"39f8d06f230a7c3c9a53d1288a089c34" +
				"535ee2828d988a5fbc555b782b2949a1",
			hex.EncodeToString(predecessorManifestSchemaDigest[:]),
		},
		{
			"03f7802446ea9252649268c782fbc1166" +
				"ae20a6c6e973f2a715eecf3e86561a3",
			hex.EncodeToString(predecessorManifestDigest[:]),
		},
		{
			"07f89f92feb3abe4817d3ad12e281336" +
				"9a942040f8cdb71f2fabfa2a4a415c4d",
			predecessorReceiptIdentity.CaptureReceiptID,
		},
		{
			"940029d7cb58eb48b6a45c11746e3fd1d" +
				"a7a09106ef2144c02e43a0827a2ff6b",
			predecessorManifestIdentity.StoreID,
		},
	}
	for _, replacement := range replacements {
		v5Raw = bytes.ReplaceAll(
			v5Raw,
			[]byte(replacement.oldValue),
			[]byte(replacement.newValue),
		)
	}
	if err := os.WriteFile(v5Path, v5Raw, 0o644); err != nil {
		t.Fatal(err)
	}
	v5Digest := sha256.Sum256(v5Raw)
	v5Command := exec.Command(
		"/usr/bin/python3.14", "-I", "-S", "-B", v5Path,
		"--root", destinationRoot,
		"--entrypoint-sha256", hex.EncodeToString(v5Digest[:]), "--write",
	)
	v5Command.Dir = destinationRoot
	if output, err := v5Command.CombinedOutput(); err != nil {
		t.Fatalf("materialize v5 fixture: %v\n%s", err, output)
	}
	raw := roadmapManifest(t, destinationRoot, historicalSchemaStorePath)
	return destinationRoot, raw
}
